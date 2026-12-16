package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ============================================================================
// SYNC REFUND SETTLEMENT — ENTITY AUTHORITY ENFORCEMENT
// ============================================================================
//
// SyncRefundSettlementFromGatewayAck is the sole production writer of the
// refunded / partially_refunded order statuses. Both branches must go through
// the entity transition authority (MarkRefunded / MarkPartiallyRefunded):
// - valid from-states persist the target status via UpdateStatusTx,
// - invalid from-states return an InvalidTransitionError and persist nothing,
// - an already-target status is a no-op (idempotent retry).
//
// These tests isolate the writer with the stub repo: they prove the writer's
// own contract without weakening production intake guards.

// newSyncRefundTestService wires a completion service whose only functional
// dependency is a stub order repo preloaded with the given order.
func newSyncRefundTestService(order *entity.Order, stub *stubOrderRepo) *OrderCompletionService {
	stub.getForUpdateFn = func(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
		return order, nil
	}
	return &OrderCompletionService{repo: stub}
}

func TestSyncRefundSettlement_TransitionMatrix(t *testing.T) {
	tests := []struct {
		name          string
		from          entity.Status
		fullyRefunded bool
		wantErr       bool
		wantState     entity.Status
		wantPersisted bool
	}{
		{"paid full refund (valid)", entity.StatusPaid, true, false, entity.StatusRefunded, true},
		{"shipped full refund (valid)", entity.StatusShipped, true, false, entity.StatusRefunded, true},
		{"shipped partial refund (valid)", entity.StatusShipped, false, false, entity.StatusPartiallyRefunded, true},
		{"pending full refund (rejected)", entity.StatusPending, true, true, entity.StatusPending, false},
		{"pending partial refund (rejected)", entity.StatusPending, false, true, entity.StatusPending, false},
		{"paid partial refund (rejected)", entity.StatusPaid, false, true, entity.StatusPaid, false},
		{"completed full refund (rejected)", entity.StatusCompleted, true, true, entity.StatusCompleted, false},
		{"cancelled full refund (rejected)", entity.StatusCancelled, true, true, entity.StatusCancelled, false},
		{"cancelled_timeout full refund (rejected)", entity.StatusCancelledTimeout, true, true, entity.StatusCancelledTimeout, false},
		{"expired full refund (rejected)", entity.StatusExpired, true, true, entity.StatusExpired, false},
		{"refunded full refund (idempotent no-op)", entity.StatusRefunded, true, false, entity.StatusRefunded, false},
		{"partially_refunded partial refund (idempotent no-op)", entity.StatusPartiallyRefunded, false, false, entity.StatusPartiallyRefunded, false},
		{"partially_refunded full refund (rejected: one submission per order)", entity.StatusPartiallyRefunded, true, true, entity.StatusPartiallyRefunded, false},
		{"refunded partial refund (rejected: terminal)", entity.StatusRefunded, false, true, entity.StatusRefunded, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := &entity.Order{ID: uuid.New(), Status: tt.from}
			stub := &stubOrderRepo{}
			svc := newSyncRefundTestService(order, stub)

			err := svc.SyncRefundSettlementFromGatewayAck(
				context.Background(), &refundGuardNoopTx{}, order.ID, tt.fullyRefunded, time.Now(),
			)

			if tt.wantErr {
				require.Error(t, err, "from-state %q must be rejected", tt.from)
				var invalidTransition *entity.InvalidTransitionError
				require.ErrorAs(t, err, &invalidTransition, "rejection must be an InvalidTransitionError")
				assert.Equal(t, tt.wantState, order.Status, "order status must not mutate on rejection")
			} else {
				require.NoError(t, err, "from-state %q must be accepted", tt.from)
				assert.Equal(t, tt.wantState, order.Status)
			}
			if tt.wantPersisted {
				assert.Equal(t, 1, stub.updateStatusCalls, "valid transition must persist exactly once")
				require.NotNil(t, stub.lastUpdated)
				assert.Equal(t, tt.wantState, stub.lastUpdated.Status)
			} else {
				assert.Equal(t, 0, stub.updateStatusCalls, "rejected or idempotent sync must not persist")
			}
		})
	}
}
