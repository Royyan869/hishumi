//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

// TestPaymentFundingGuard_LocksContractRowInCallerTransaction proves the guard
// uses the caller's transaction and holds FOR UPDATE on the contract row until
// that transaction ends.
func TestPaymentFundingGuard_LocksContractRowInCallerTransaction(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 0)
	target := h.newTarget(t, seller)
	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, contract.Status)

	ctx := context.Background()
	pgxDB := db.NewFromPool(h.tdb.Pool())
	tx, err := pgxDB.BeginTx(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	billing := &billingentity.BillingTransaction{
		ID:       uuid.New(),
		TargetID: contract.ID,
		Type:     billingentity.TypePromotionContractFunding,
	}
	deadline, err := h.svc.LockPromotionContractForPayment(ctx, tx, billing, now)
	require.NoError(t, err)
	require.True(t, deadline.After(now))

	var lockedID uuid.UUID
	err = h.tdb.Pool().QueryRow(ctx,
		`SELECT id FROM promotion_contracts WHERE id = $1 FOR UPDATE NOWAIT`,
		contract.ID,
	).Scan(&lockedID)
	require.Error(t, err, "contract row must be locked by the caller's transaction")
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "55P03", pgErr.Code)
}
