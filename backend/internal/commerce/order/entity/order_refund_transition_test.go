package entity_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
)

// ============================================================================
// REFUND TRANSITION AUTHORITY — MarkRefunded / MarkPartiallyRefunded
// ============================================================================
//
// Authority: the transition map in order_status.go is the single rule set.
// MarkRefunded (paid/shipped -> refunded) and MarkPartiallyRefunded
// (shipped -> partially_refunded) are the ONLY entity methods that may write
// refund statuses. No production direct assignment may exist.
//
// These tests pin the full from-state matrix, including the owner-locked rule
// that partially_refunded -> refunded is NOT a legal edge: one order has one
// refund submission, and the admin product-only refund is final.

// TestMarkRefunded_TransitionMatrix pins every allowed and rejected from-state.
func TestMarkRefunded_TransitionMatrix(t *testing.T) {
	tests := []struct {
		name      string
		from      orderentity.Status
		wantErr   bool
		wantState orderentity.Status
	}{
		{"pending -> refunded (rejected: payment never settled)", orderentity.StatusPending, true, orderentity.StatusPending},
		{"paid -> refunded (valid: escrow-funded, pre-ship exit)", orderentity.StatusPaid, false, orderentity.StatusRefunded},
		{"shipped -> refunded (valid: canonical full-refund exit)", orderentity.StatusShipped, false, orderentity.StatusRefunded},
		{"completed -> refunded (rejected: terminal)", orderentity.StatusCompleted, true, orderentity.StatusCompleted},
		{"cancelled -> refunded (rejected: terminal)", orderentity.StatusCancelled, true, orderentity.StatusCancelled},
		{"cancelled_timeout -> refunded (rejected: terminal)", orderentity.StatusCancelledTimeout, true, orderentity.StatusCancelledTimeout},
		{"expired -> refunded (rejected: terminal, no funds held)", orderentity.StatusExpired, true, orderentity.StatusExpired},
		{"refunded -> refunded (rejected: terminal, idempotent at service layer)", orderentity.StatusRefunded, true, orderentity.StatusRefunded},
		{"partially_refunded -> refunded (rejected: one refund submission per order)", orderentity.StatusPartiallyRefunded, true, orderentity.StatusPartiallyRefunded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := createTestOrder(tt.from)

			err := order.MarkRefunded()

			if tt.wantErr {
				require.Error(t, err, "from-state %q must be rejected", tt.from)
				var invalidTransition *orderentity.InvalidTransitionError
				require.ErrorAs(t, err, &invalidTransition, "rejection must be an InvalidTransitionError")
				assert.Equal(t, tt.from, invalidTransition.CurrentStatus)
				assert.Equal(t, orderentity.StatusRefunded, invalidTransition.TargetStatus)
				assert.Equal(t, tt.wantState, order.Status, "status must not mutate when transition is rejected")
			} else {
				require.NoError(t, err, "from-state %q must be accepted", tt.from)
				assert.Equal(t, tt.wantState, order.Status)
			}
		})
	}
}

// TestMarkPartiallyRefunded_TransitionMatrix pins every allowed and rejected from-state.
func TestMarkPartiallyRefunded_TransitionMatrix(t *testing.T) {
	tests := []struct {
		name      string
		from      orderentity.Status
		wantErr   bool
		wantState orderentity.Status
	}{
		{"pending -> partially_refunded (rejected)", orderentity.StatusPending, true, orderentity.StatusPending},
		{"paid -> partially_refunded (rejected: partials settle post-ship only)", orderentity.StatusPaid, true, orderentity.StatusPaid},
		{"shipped -> partially_refunded (valid: sole partial edge)", orderentity.StatusShipped, false, orderentity.StatusPartiallyRefunded},
		{"completed -> partially_refunded (rejected: terminal)", orderentity.StatusCompleted, true, orderentity.StatusCompleted},
		{"cancelled -> partially_refunded (rejected: terminal)", orderentity.StatusCancelled, true, orderentity.StatusCancelled},
		{"cancelled_timeout -> partially_refunded (rejected: terminal)", orderentity.StatusCancelledTimeout, true, orderentity.StatusCancelledTimeout},
		{"expired -> partially_refunded (rejected: terminal)", orderentity.StatusExpired, true, orderentity.StatusExpired},
		{"refunded -> partially_refunded (rejected: terminal)", orderentity.StatusRefunded, true, orderentity.StatusRefunded},
		{"partially_refunded -> partially_refunded (rejected: terminal)", orderentity.StatusPartiallyRefunded, true, orderentity.StatusPartiallyRefunded},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := createTestOrder(tt.from)

			err := order.MarkPartiallyRefunded()

			if tt.wantErr {
				require.Error(t, err, "from-state %q must be rejected", tt.from)
				var invalidTransition *orderentity.InvalidTransitionError
				require.ErrorAs(t, err, &invalidTransition, "rejection must be an InvalidTransitionError")
				assert.Equal(t, tt.wantState, order.Status, "status must not mutate when transition is rejected")
			} else {
				require.NoError(t, err, "from-state %q must be accepted", tt.from)
				assert.Equal(t, tt.wantState, order.Status)
			}
		})
	}
}
