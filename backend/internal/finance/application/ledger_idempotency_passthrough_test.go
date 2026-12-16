package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// conflictLedgerRepo is a LedgerRepository stub with programmable
// CreateTransaction behavior for idempotency propagation tests.
type conflictLedgerRepo struct {
	createFn func(ctx context.Context, tx db.Tx, key, refType string, refID uuid.UUID, orderID, paymentID *uuid.UUID, entries []ledgerepo.Entry) (bool, uuid.UUID, error)
}

func (r *conflictLedgerRepo) CreateTransaction(ctx context.Context, tx db.Tx, key, refType string, refID uuid.UUID, orderID, paymentID *uuid.UUID, entries []ledgerepo.Entry) (bool, uuid.UUID, error) {
	return r.createFn(ctx, tx, key, refType, refID, orderID, paymentID, entries)
}

func (r *conflictLedgerRepo) GetAccountBalance(context.Context, db.Tx, uuid.UUID) (money.Money, error) {
	return money.Zero(), nil
}

func (r *conflictLedgerRepo) GetAccountBalanceForUpdate(context.Context, db.Tx, uuid.UUID) (money.Money, error) {
	return money.Zero(), nil
}

func (r *conflictLedgerRepo) GetSystemAccountID(context.Context, db.Tx, string) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (r *conflictLedgerRepo) GetUserAccountID(context.Context, db.Tx, string, uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (r *conflictLedgerRepo) GetOrCreateUserAccount(context.Context, db.Tx, string, uuid.UUID) (uuid.UUID, error) {
	return uuid.New(), nil
}

func (r *conflictLedgerRepo) CountTransactionsByEntityID(context.Context, db.Tx, uuid.UUID) (int, error) {
	return 0, nil
}

func (r *conflictLedgerRepo) GetSellerEarningsLedger(context.Context, db.Tx, uuid.UUID) (int64, int64, error) {
	return 0, 0, nil
}

// FinanceService must propagate the typed ledger conflict unchanged
// (errors.As across the wrap boundary) so callers can distinguish a
// divergent payload from a successful replay.
func TestFinanceService_PropagatesLedgerIdempotencyConflict(t *testing.T) {
	conflictErr := &ledgerepo.IdempotencyConflictError{
		IdempotencyKey:  "order_release_test-order",
		ReferenceType:   "order_release",
		ReferenceID:     uuid.New(),
		DifferingFields: []string{"totals", "entries"},
	}
	repo := &conflictLedgerRepo{
		createFn: func(context.Context, db.Tx, string, string, uuid.UUID, *uuid.UUID, *uuid.UUID, []ledgerepo.Entry) (bool, uuid.UUID, error) {
			return false, uuid.Nil, conflictErr
		},
	}
	core, observed := observer.New(zapcore.WarnLevel)
	svc := &FinanceService{ledgerRepo: repo, logger: zap.New(core)}

	err := svc.RecordOrderRelease(context.Background(), nil, uuid.New(), uuid.New(), 1000, 100, 900)
	require.Error(t, err)
	var asConflict *ledgerepo.IdempotencyConflictError
	require.True(t, errors.As(err, &asConflict), "typed conflict must survive FinanceService wrapping, got: %v", err)
	assert.Equal(t, "order_release_test-order", asConflict.IdempotencyKey)

	require.Equal(t, 1, observed.Len(), "divergent payload must emit exactly one warn log")
	entry := observed.All()[0]
	assert.Equal(t, "finance_ledger_idempotency_conflict", entry.Message)
	assert.Equal(t, "RecordOrderRelease", entry.ContextMap()["op"])
}

// A replay (created=false, nil) must flow through as success without error.
func TestFinanceService_ReplayPassesThroughAsSuccess(t *testing.T) {
	authoritativeID := uuid.New()
	repo := &conflictLedgerRepo{
		createFn: func(context.Context, db.Tx, string, string, uuid.UUID, *uuid.UUID, *uuid.UUID, []ledgerepo.Entry) (bool, uuid.UUID, error) {
			return false, authoritativeID, nil
		},
	}
	svc := &FinanceService{ledgerRepo: repo, logger: zap.NewNop()}

	err := svc.RecordOrderRelease(context.Background(), nil, uuid.New(), uuid.New(), 1000, 100, 900)
	require.NoError(t, err, "replay must succeed")
}
