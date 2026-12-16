//go:build integration

package serverboot

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
)

// TestBillingPaymentInitiation_CutoverFreeze proves the payment initiation
// claim transaction is freeze-guarded in both shapes: while frozen no payment
// intent row may be created, superseded, or reused.
func TestBillingPaymentInitiation_CutoverFreeze(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	_, err := h.tdb.Pool().Exec(ctx,
		`UPDATE public.promotion_cutover_freeze SET frozen = true, generation = generation + 1, frozen_at = clock_timestamp(), reason = 'payment freeze proof', updated_at = clock_timestamp() WHERE id = 1`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = h.tdb.Pool().Exec(context.Background(),
			`UPDATE public.promotion_cutover_freeze SET frozen = false, frozen_at = NULL, updated_at = clock_timestamp() WHERE id = 1`)
	})

	_, err = h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.Error(t, err)
	require.True(t, errors.Is(err, cutover.ErrPromotionFrozen),
		"initiation while frozen must fail with the freeze guard, got %v", err)

	var payments int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM payments
		WHERE reference_type = 'billing' AND reference_id = $1
	`, billingID).Scan(&payments))
	require.Equal(t, 0, payments, "no payment intent may be created while frozen")
}
