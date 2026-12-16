//go:build integration

package serverboot

import (
	"context"
	"errors"
	"testing"

	contractapp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/stretchr/testify/require"
)

// TestBillingPaymentInitiation_RequiresCampaignApproval proves the payment
// initiation guard reads the contract approval authority, not only billing
// state. A pending_review campaign (even with a forced billing row) can never
// start a payment intent.
func TestBillingPaymentInitiation_RequiresCampaignApproval(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	// Force the impossible shape: a pending_review campaign with a billing.
	_, err := h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts
		SET status = 'pending_review',
		    credit_applied_rupiah = 0,
		    amount_due_rupiah = 0,
		    funding_expires_at = NULL,
		    approved_at = NULL,
		    approved_by = NULL,
		    reviewed_at = NULL,
		    approval_source = NULL,
		    planned_start = NULL,
		    planned_finish = NULL
		WHERE id = (SELECT target_id FROM billing_transactions WHERE id = $1)
	`, billingID)
	require.NoError(t, err)

	_, err = h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.Error(t, err)
	require.True(t, errors.Is(err, contractapp.ErrPromotionNotPayable), "want PROMOTION_NOT_PAYABLE, got %v", err)

	var payments int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM payments
		WHERE reference_type = 'billing' AND reference_id = $1
	`, billingID).Scan(&payments))
	require.Equal(t, 0, payments, "no payment intent may exist before approval")
}
