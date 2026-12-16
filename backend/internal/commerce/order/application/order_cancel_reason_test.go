package application

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/order/entity"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ============================================================================
// OWNER CANONICAL 3C-2: the buyer's optional cancellation reason is persisted
// on orders.cancel_reason in the SAME transaction as the status transition.
//   * trimmed non-empty input → stored trimmed;
//   * empty/whitespace input  → NULL (never a fabricated fallback);
//   * automatic/system paths pass "" → NULL.
// ============================================================================

func newCancelReasonTestOrder(t *testing.T) *entity.Order {
	t.Helper()
	return &entity.Order{
		ID:         uuid.New(),
		BuyerID:    uuid.New(),
		SellerID:   uuid.New(),
		Status:     entity.StatusPending,
		SourceType: entity.OrderSourceForSale,
		SourceID:   uuid.New(),
	}
}

func newCancelReasonSvc(repo *stubOrderRepo) *OrderCompletionService {
	return &OrderCompletionService{
		repo:            repo,
		ownership:       auth.NewOwnershipValidator(),
		idempotencyRepo: idempotencyRepo.NewRepository(),
		outboxRepo:      &outboxRepo.OutboxRepository{},
		// GEO-2.2A: advisory-first origin resolution is mandatory on Cancel.
		addressRepo: &f1AddressRepo{
			primary: &addressEntity.Address{ProvinceID: "31", CityID: "3171", IsPrimary: true, IsAvailableForCheckout: true},
		},
	}
}

func TestCancel_PersistsTrimmedBuyerReason(t *testing.T) {
	order := newCancelReasonTestOrder(t)
	repo := &stubOrderRepo{
		getByIDFn: func(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
			return order, nil
		},
		getForUpdateFn: func(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
			return order, nil
		},
	}
	svc := newCancelReasonSvc(repo)

	err := svc.Cancel(
		context.Background(), &cancelRejectTx{}, order.ID,
		"cancel-reason-trimmed", order.BuyerID,
		"  beli di tempat lain  ",
	)

	require.NoError(t, err)
	require.Equal(t, 1, repo.updateStatusCalls)
	require.NotNil(t, order.CancelReason)
	assert.Equal(t, "beli di tempat lain", *order.CancelReason,
		"reason must be stored trimmed, exactly as the buyer typed it")
	assert.Equal(t, entity.StatusCancelled, order.Status)
}

func TestCancel_EmptyReasonStoresNull(t *testing.T) {
	for name, reason := range map[string]string{
		"empty":        "",
		"whitespace":   "   \t ",
		"newline only": "\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			order := newCancelReasonTestOrder(t)
			repo := &stubOrderRepo{
				getByIDFn: func(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
					return order, nil
				},
				getForUpdateFn: func(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.Order, error) {
					return order, nil
				},
			}
			svc := newCancelReasonSvc(repo)

			err := svc.Cancel(
				context.Background(), &cancelRejectTx{}, order.ID,
				"cancel-reason-"+name, order.BuyerID,
				reason,
			)

			require.NoError(t, err)
			require.Equal(t, 1, repo.updateStatusCalls)
			assert.Nil(t, order.CancelReason,
				"empty input must store NULL — never a fabricated fallback")
		})
	}
}

func TestCancelReasonPtr_Normalization(t *testing.T) {
	assert.Nil(t, cancelReasonPtr(""))
	assert.Nil(t, cancelReasonPtr("   "))

	got := cancelReasonPtr("  spaced  ")
	require.NotNil(t, got)
	assert.Equal(t, "spaced", *got)

	// Exactly at the bound stays intact (the HTTP layer rejects overflow;
	// the helper only normalizes).
	atBound := strings.Repeat("a", entity.MaxCancelReasonLength)
	gotBound := cancelReasonPtr(atBound)
	require.NotNil(t, gotBound)
	assert.Equal(t, entity.MaxCancelReasonLength, len([]rune(*gotBound)))
}

// TestCancelOverdue_PersistsReason locks the source contract of the overdue
// self-cancel path: it assigns order.CancelReason from the caller-supplied
// reason immediately before the same UpdateStatusTx as the status change.
// (The full happy path dispatches a gateway refund and is covered by
// integration tests; this regression lock pins the atomic reason write.)
func TestCancelOverdue_PersistsReason(t *testing.T) {
	raw, err := os.ReadFile("order_completion_service.go")
	require.NoError(t, err)
	source := string(raw)

	overdueIdx := strings.Index(source, "func (s *OrderCompletionService) CancelOverdue(")
	require.Greater(t, overdueIdx, 0, "CancelOverdue must exist")

	next := strings.Index(source[overdueIdx:], "func (s *OrderCompletionService) Expire(")
	require.Greater(t, next, 0, "Expire follows CancelOverdue")
	body := source[overdueIdx : overdueIdx+next]

	assert.Contains(t, body, "order.CancelReason = cancelReasonPtr(reason)",
		"CancelOverdue must persist the buyer-supplied reason in the same "+
			"UpdateStatusTx as the cancelled_timeout transition")
	assert.Contains(t, body, "s.repo.UpdateStatusTx(ctx, tx, order)",
		"CancelOverdue must persist through UpdateStatusTx")
}
