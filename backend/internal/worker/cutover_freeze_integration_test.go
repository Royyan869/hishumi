//go:build integration

package worker

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	billingrepo "github.com/hishumi/backend/internal/finance/billing/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

func setCutoverFrozen(t *testing.T, tdb *testdb.TestDB, frozen bool) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(),
		`UPDATE public.promotion_cutover_freeze SET frozen = $1, generation = generation + 1, frozen_at = CASE WHEN $1 THEN clock_timestamp() ELSE NULL END, updated_at = clock_timestamp() WHERE id = 1`,
		frozen,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = tdb.Pool().Exec(context.Background(),
			`UPDATE public.promotion_cutover_freeze SET frozen = false, frozen_at = NULL, updated_at = clock_timestamp() WHERE id = 1`,
		)
	})
}

// The media orphan sweep must be a full no-op while the freeze is active:
// no S3 listing, no staging mutation, no delete. Frozen short-circuits before
// any S3 call, so no fake S3 server is needed.
func TestMediaOrphanSweep_SkippedWhenFrozen(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	w := NewMediaOrphanReconciliationWorker(
		db.NewFromPool(tdb.Pool()),
		// Zero config: Enabled() is false, but runOnce is invoked directly
		// to prove the freeze gate, not the storage gate.
		s3presign.Config{},
		zap.NewNop(),
	)
	setCutoverFrozen(t, tdb, true)

	deleted, err := w.runOnce(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, deleted, "frozen sweep must delete nothing")
}

// The planned-finish worker skips its cycle while frozen; the per-contract
// boundaries remain the enforcement backstop.
type countingFinalizer struct{ calls int }

func (f *countingFinalizer) FinalizeDueContracts(_ context.Context, _ int) (int, error) {
	f.calls++
	return 0, nil
}

func (f *countingFinalizer) FinalizeContractsWithoutOperableTargets(_ context.Context, _ int) (int, error) {
	f.calls++
	return 0, nil
}

func TestPromotionFinalizationWorker_SkippedWhenFrozen(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	_ = tdb

	fin := &countingFinalizer{}
	w := NewPromotionFinalizationWorker(fin, zap.NewNop())
	w.SetFrozenCheck(func(context.Context) (bool, error) { return true, nil })
	w.Start()
	defer w.Stop()
	w.runOnce()
	require.Equal(t, 0, fin.calls, "frozen worker must not delegate")

	w2 := NewPromotionFinalizationWorker(fin, zap.NewNop())
	w2.SetFrozenCheck(func(context.Context) (bool, error) { return false, nil })
	w2.Start()
	defer w2.Stop()
	w2.runOnce()
	require.Equal(t, 2, fin.calls, "unfrozen worker must run both sweeps")
}

// PaymentExpiryWorker keeps running through freeze by design (clock truth),
// but a billing payment expiry must not touch billing, contract, or ledger
// state. Late capture after such an expiry stays refund-only by the
// canonical settlement authority, independent of the freeze.
func TestPaymentExpiryWorker_BillingPaymentLeavesPromotionStateUntouched(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	w := buildUnpaidExpiryWorker(t, tdb)

	buyerID, sellerID, contractID := uuid.New(), uuid.New(), uuid.New()
	_, err := tdb.Pool().Exec(ctx, `INSERT INTO users (id,firebase_uid,email) VALUES ($1,$2,$3),($4,$5,$6)`,
		buyerID, buyerID.String(), buyerID.String()+"@freeze-expiry.test",
		sellerID, sellerID.String(), sellerID.String()+"@freeze-expiry.test")
	require.NoError(t, err)
	var billingID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		bt, err := billingentity.NewBillingTransaction(
			buyerID, contractID, billingentity.TypePromotionContractFunding, money.New(20000), 0,
		)
		if err != nil {
			return err
		}
		if err := billingrepo.NewBillingRepository().CreateBillingTransaction(ctx, tx, bt); err != nil {
			return err
		}
		billingID = bt.ID
		return nil
	}))
	paymentID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO payments (
			id, user_id, payment_number, midtrans_order_id, gross_amount,
			status, reference_type, reference_id, expired_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,20000,'pending','billing',$5,
		          NOW() - INTERVAL '1 hour', NOW() - INTERVAL '2 hour', NOW() - INTERVAL '2 hour')`,
		paymentID, buyerID, "PAY-FREEZE-EXPIRY-"+paymentID.String()[:8], "LAB-FREEZE-"+paymentID.String()[:8], billingID)
	require.NoError(t, err)

	var billingBefore string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM billing_transactions WHERE id = $1`, billingID).Scan(&billingBefore))
	var ledgerBefore int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions`).Scan(&ledgerBefore))

	require.NoError(t, w.expirePayment(ctx, paymentID))

	var paymentStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM payments WHERE id = $1`, paymentID).Scan(&paymentStatus))
	require.Equal(t, "expire", paymentStatus, "only the payment row flips")
	var billingAfter string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM billing_transactions WHERE id = $1`, billingID).Scan(&billingAfter))
	require.Equal(t, billingBefore, billingAfter, "billing row untouched")
	var ledgerAfter int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions`).Scan(&ledgerAfter))
	require.Equal(t, ledgerBefore, ledgerAfter, "no ledger movement")
}
