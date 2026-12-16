//go:build integration

package serverboot

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// TestBillingPaymentURLPersist_FrozenDocumentedException locks the documented
// cutover exception for UpdatePendingPaymentURL.
//
// The persist transaction writes ONLY payments.payment_url/updated_at on an
// already-existing pending row, conditional on status='pending'. It creates
// no intent, mutates no billing/contract/ledger/ticket state, and is never
// read by 000211, the billing settlement, or the funding finalizer. The
// intent row itself was authorized by the freeze-guarded claim transaction
// before the freeze. While frozen:
//   - persisting the URL on a still-pending pre-freeze intent succeeds
//     (completes pre-freeze-authorized work; the buyer can still reach the
//     gateway, and settlement is deferred to the guarded paths post-unfreeze);
//   - a non-pending row is refused (ErrPaymentNotPending) — no resurrection;
//   - billing, contract, and ledger state are provably untouched.
func TestBillingPaymentURLPersist_FrozenDocumentedException(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	claimed, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.NoError(t, err)
	require.NotNil(t, claimed)

	_, err = h.tdb.Pool().Exec(ctx,
		`UPDATE public.promotion_cutover_freeze SET frozen = true, generation = generation + 1, frozen_at = clock_timestamp(), reason = 'url persist exception proof', updated_at = clock_timestamp() WHERE id = 1`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = h.tdb.Pool().Exec(context.Background(),
			`UPDATE public.promotion_cutover_freeze SET frozen = false, frozen_at = NULL, updated_at = clock_timestamp() WHERE id = 1`)
	})

	var billingBefore string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status::text FROM billing_transactions WHERE id = $1`, billingID).Scan(&billingBefore))
	var ledgerBefore int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions`).Scan(&ledgerBefore))

	// Exception path: URL completion on the still-pending pre-freeze intent.
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return h.paymentRepo.UpdatePendingPaymentURL(ctx, tx, claimed.PaymentID, "https://snap.test/frozen-intent")
	}))

	var url string
	var status string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT payment_url, status::text FROM payments WHERE id = $1`, claimed.PaymentID).Scan(&url, &status))
	require.Equal(t, "https://snap.test/frozen-intent", url)
	require.Equal(t, "pending", status)

	var billingAfter string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status::text FROM billing_transactions WHERE id = $1`, billingID).Scan(&billingAfter))
	require.Equal(t, billingBefore, billingAfter, "billing untouched")
	var ledgerAfter int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions`).Scan(&ledgerAfter))
	require.Equal(t, ledgerBefore, ledgerAfter, "no ledger movement")

	// Non-pending rows stay refused even with the exception: force-expire the
	// payment (test-only state setup) and prove the conditional UPDATE no-ops.
	_, err = h.tdb.Pool().Exec(ctx,
		`UPDATE payments SET status = 'expire', updated_at = NOW() WHERE id = $1`, claimed.PaymentID)
	require.NoError(t, err)
	err = h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return h.paymentRepo.UpdatePendingPaymentURL(ctx, tx, claimed.PaymentID, "https://snap.test/too-late")
	})
	require.True(t, errors.Is(err, paymentrepo.ErrPaymentNotPending),
		"expired intent must refuse URL persist, got %v", err)
}
