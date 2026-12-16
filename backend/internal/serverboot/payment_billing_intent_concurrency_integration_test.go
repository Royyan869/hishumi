//go:build integration

package serverboot

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	paymentapp "github.com/hishumi/backend/internal/integration/payment/application"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func waitForLockWait(t *testing.T, tdb *testdb.TestDB, tableFragment string) {
	t.Helper()
	require.Eventually(t, func() bool {
		var n int
		err := tdb.Pool().QueryRow(context.Background(), `
			SELECT COUNT(*)
			FROM pg_stat_activity
			WHERE datname = current_database()
			  AND wait_event_type = 'Lock'
			  AND query ILIKE $1
		`, "%FROM "+tableFragment+"%").Scan(&n)
		return err == nil && n > 0
	}, 10*time.Second, 25*time.Millisecond, "expected a transaction waiting on %s", tableFragment)
}

func countActiveBillingPayments(t *testing.T, tdb *testdb.TestDB, billingID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM payments
		WHERE reference_type = 'billing' AND reference_id = $1
		  AND status IN ('pending','capture','challenge')
	`, billingID).Scan(&n))
	return n
}

// TestPaymentIntent_DiscoveredAfterBillingRestarts proves the exact race:
// A's hint sees no payment, B commits a pending payment before A obtains the
// billing lock, A must roll back without locking B, then restart payment-first.
func TestPaymentIntent_DiscoveredAfterBillingRestarts(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	lockTx, err := h.tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	_, err = lockTx.Exec(ctx, `SELECT 1 FROM billing_transactions WHERE id = $1 FOR UPDATE`, billingID)
	require.NoError(t, err)

	resultCh := make(chan *paymentapp.BillingPaymentResult, 1)
	errCh := make(chan error, 1)
	go func() {
		res, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
		if err != nil {
			errCh <- err
			return
		}
		resultCh <- res
	}()

	waitForLockWait(t, h.tdb, "billing_transactions")

	// B commits a pending payment while A is blocked on billing.
	method := "bank_transfer"
	referenceID := billingID
	var b *paymentrepo.Payment
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		b, err = h.paymentRepo.CreatePayment(ctx, tx, paymentrepo.CreatePaymentInput{
			UserID:            h.buyerID,
			PaymentNumber:     "PAY-" + uuid.NewString(),
			MidtransOrderID:   "MID-" + uuid.NewString(),
			GrossAmount:       money.New(20_000),
			ServiceFeeAmount:  money.Zero(),
			ReferenceType:     paymentrepo.ReferenceTypeBilling,
			ReferenceID:       &referenceID,
			ExpiredAt:         time.Now().Add(time.Hour),
			PaymentMethodCode: &method,
		})
		return err
	}))

	require.NoError(t, lockTx.Rollback(ctx))

	select {
	case err := <-errCh:
		t.Fatalf("initiation failed: %v", err)
	case res := <-resultCh:
		require.Equal(t, b.ID, res.PaymentID, "restart must reuse the payment discovered after billing")
	case <-time.After(15 * time.Second):
		t.Fatal("initiation did not finish after lock release")
	}

	require.Equal(t, 1, countActiveBillingPayments(t, h.tdb, billingID))
}

// TestPaymentIntent_ConcurrentFirstInitiation proves two no-hint requests
// converge to exactly one active payment.
func TestPaymentIntent_ConcurrentFirstInitiation(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan *paymentapp.BillingPaymentResult, 2)
	errs := make(chan error, 2)
	run := func() {
		defer wg.Done()
		<-start
		res, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
		if err != nil {
			errs <- err
			return
		}
		results <- res
	}
	wg.Add(2)
	go run()
	go run()
	close(start)
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		t.Fatalf("concurrent initiation failed: %v", err)
	}
	var ids []uuid.UUID
	for res := range results {
		ids = append(ids, res.PaymentID)
	}
	require.Len(t, ids, 2)
	require.Equal(t, ids[0], ids[1], "both callers must converge on the same active payment")
	require.Equal(t, 1, countActiveBillingPayments(t, h.tdb, billingID))
}

// TestPaymentIntent_CaptureAndChallengeBlockReplacement proves capture and
// challenge are active slots, never replacement opportunities.
func TestPaymentIntent_CaptureAndChallengeBlockReplacement(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	method := "bank_transfer"
	referenceID := billingID
	var p *paymentrepo.Payment
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		p, err = h.paymentRepo.CreatePayment(ctx, tx, paymentrepo.CreatePaymentInput{
			UserID:            h.buyerID,
			PaymentNumber:     "PAY-" + uuid.NewString(),
			MidtransOrderID:   "MID-" + uuid.NewString(),
			GrossAmount:       money.New(20_000),
			ServiceFeeAmount:  money.Zero(),
			ReferenceType:     paymentrepo.ReferenceTypeBilling,
			ReferenceID:       &referenceID,
			ExpiredAt:         time.Now().Add(time.Hour),
			PaymentMethodCode: &method,
		})
		return err
	}))

	setStatus := func(status string) {
		require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE payments SET status = $1::payment_status_enum WHERE id = $2`, status, p.ID)
			return err
		}))
	}

	setStatus(paymentrepo.PaymentStatusCapture)
	_, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "qris")
	require.True(t, errors.Is(err, billingapp.ErrPaymentIntentProcessing), "capture must block replacement, got %v", err)

	setStatus(paymentrepo.PaymentStatusChallenge)
	_, err = h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "qris")
	require.True(t, errors.Is(err, billingapp.ErrPaymentIntentUnderReview), "challenge must block replacement, got %v", err)

	require.Equal(t, 1, countActiveBillingPayments(t, h.tdb, billingID))
}

// TestPaymentIntent_CancellationWinsInitiation proves cancellation/Admin Stop
// (billing closed + contract finalized) prevents any payment intent creation.
func TestPaymentIntent_CancellationWinsInitiation(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	lockTx, err := h.tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	_, err = lockTx.Exec(ctx, `SELECT 1 FROM billing_transactions WHERE id = $1 FOR UPDATE`, billingID)
	require.NoError(t, err)

	errCh := make(chan error, 1)
	go func() {
		_, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
		errCh <- err
	}()
	waitForLockWait(t, h.tdb, "billing_transactions")

	_, err = lockTx.Exec(ctx, `UPDATE billing_transactions SET status = 'failed'::billing_status_enum WHERE id = $1`, billingID)
	require.NoError(t, err)
	_, err = lockTx.Exec(ctx, `
		UPDATE promotion_contracts
		SET status = 'finalized', finalized_at = NOW(), updated_at = NOW()
		WHERE id = (SELECT target_id FROM billing_transactions WHERE id = $1)
	`, billingID)
	require.NoError(t, err)
	require.NoError(t, lockTx.Commit(ctx))

	select {
	case err := <-errCh:
		require.Error(t, err, "initiation must fail after cancellation/stop")
	case <-time.After(15 * time.Second):
		t.Fatal("initiation did not finish after cancellation commit")
	}
	var count int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM payments WHERE reference_type = 'billing' AND reference_id = $1`, billingID).Scan(&count))
	require.Equal(t, 0, count, "no payment intent may be created after cancellation/stop")
}

// TestPaymentIntent_WebhookWinsMethodSwitch proves a payment locked by a
// settlement path is never canceled: the switch observes billing paid and
// returns, leaving exactly one payment.
func TestPaymentIntent_WebhookWinsMethodSwitch(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	first, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.NoError(t, err)

	lockTx, err := h.tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	_, err = lockTx.Exec(ctx, `SELECT 1 FROM payments WHERE id = $1 FOR UPDATE`, first.PaymentID)
	require.NoError(t, err)

	errCh := make(chan error, 1)
	go func() {
		_, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "qris")
		errCh <- err
	}()

	waitForLockWait(t, h.tdb, "payments")

	// Simulate the webhook winning: settle P1 and mark billing paid while holding
	// the payment lock.
	_, err = lockTx.Exec(ctx, `UPDATE payments SET status = 'settlement'::payment_status_enum, paid_at = NOW() WHERE id = $1`, first.PaymentID)
	require.NoError(t, err)
	_, err = lockTx.Exec(ctx, `UPDATE billing_transactions SET status = 'paid'::billing_status_enum WHERE id = $1`, billingID)
	require.NoError(t, err)
	require.NoError(t, lockTx.Commit(ctx))

	select {
	case err := <-errCh:
		require.Error(t, err, "switch must not proceed after webhook-funded billing")
	case <-time.After(15 * time.Second):
		t.Fatal("method switch did not finish after webhook commit")
	}

	require.Equal(t, 0, countActiveBillingPayments(t, h.tdb, billingID), "funded settlement must not remain active")
	var count int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM payments WHERE reference_type = 'billing' AND reference_id = $1`, billingID).Scan(&count))
	require.Equal(t, 1, count, "method switch must not create a replacement after webhook wins")
}
