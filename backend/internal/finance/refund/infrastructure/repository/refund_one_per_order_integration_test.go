//go:build integration

package repository

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/finance/refund/entity"
	refundRepo "github.com/hishumi/backend/internal/finance/refund/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// S-1 acceptance: one refund decision per order, enforced by
// ux_refunds_one_per_order + INSERT ... ON CONFLICT (order_id) DO NOTHING.

func setupOnePerOrderOrder(t *testing.T, ctx context.Context, tdb *testdb.TestDB, orderID, buyerID, sellerID uuid.UUID) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1,$2,$3),($4,$5,$6)
		ON CONFLICT (id) DO NOTHING
	`, buyerID, buyerID.String(), buyerID.String()+"@s1.test",
		sellerID, sellerID.String(), sellerID.String()+"@s1.test")
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount, total_payable_amount,
			buyer_funded_base_amount, status, payment_expires_at,
			seller_store_name_snapshot, preparation_time_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		) VALUES (
			$1,$2,$3,'for_sale',$1,
			1,1000,1000,0,
			0,0,1000,
			1000,'shipped',NOW()+INTERVAL '1 hour',
			'S1 Store','1_3_days',
			'Seller','081200000001','Buyer','081200000002'
		)
		ON CONFLICT (id) DO NOTHING
	`, orderID, buyerID, sellerID)
	require.NoError(t, err)
}

func TestRefundOnePerOrder_ConstraintExists(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	var name string
	err := tdb.Pool().QueryRow(ctx, `
		SELECT conname FROM pg_constraint
		WHERE conname = 'ux_refunds_one_per_order' AND contype = 'u'
	`).Scan(&name)
	require.NoError(t, err, "ux_refunds_one_per_order must exist after migrations")
	assert.Equal(t, "ux_refunds_one_per_order", name)

	// The constraint must be unconditional: no predicate (no partial index
	// limited to certain statuses).
	var condef string
	err = tdb.Pool().QueryRow(ctx, `
		SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = 'ux_refunds_one_per_order'
	`).Scan(&condef)
	require.NoError(t, err)
	assert.Contains(t, condef, "order_id")
	assert.NotContains(t, condef, "WHERE", "one-per-order must be unconditional, not a partial unique")
}

func TestRefundOnePerOrder_FirstCreatedSecondConflict(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	repo := NewRefundRepository()

	buyerID, sellerID, orderID := uuid.New(), uuid.New(), uuid.New()
	setupOnePerOrderOrder(t, ctx, tdb, orderID, buyerID, sellerID)

	// 1. First refund for the order succeeds.
	first := entity.NewRefund(orderID, buyerID, sellerID, entity.RefundReasonItemDamaged, nil, 1000)
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		created, authoritative, err := repo.Create(ctx, tx, first)
		require.NoError(t, err)
		require.True(t, created, "first decision must be created")
		require.NotNil(t, authoritative)
		require.Equal(t, first.ID, authoritative.ID)
		return nil
	}))

	// 2. A different second decision for the same order is rejected with the
	// typed conflict error — and the transaction stays healthy afterwards.
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		second := entity.NewRefund(orderID, buyerID, sellerID, entity.RefundReasonDeliveryDelay, nil, 500)
		created, winner, err := repo.Create(ctx, tx, second)
		require.Error(t, err, "second decision must be rejected")
		require.False(t, created)
		require.Nil(t, winner)
		var conflict *refundRepo.RefundDecisionConflictError
		require.True(t, errors.As(err, &conflict), "must be the typed domain conflict, got %T: %v", err, err)
		assert.Equal(t, orderID, conflict.OrderID)
		assert.Equal(t, first.ID, conflict.WinnerID)
		// Negative proof: the aborted-transaction poison must not be present.
		// A follow-up statement in the SAME tx still works.
		var count int64
		require.NoError(t, tx.QueryRow(ctx, "SELECT COUNT(*) FROM refunds WHERE order_id = $1", orderID).Scan(&count))
		assert.Equal(t, int64(1), count)
		return nil
	}))

	// Table still holds exactly the first row.
	var count int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM refunds WHERE order_id = $1", orderID).Scan(&count))
	assert.Equal(t, int64(1), count)
}

func TestRefundOnePerOrder_ReplayReturnsWinner(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	repo := NewRefundRepository()

	buyerID, sellerID, orderID := uuid.New(), uuid.New(), uuid.New()
	setupOnePerOrderOrder(t, ctx, tdb, orderID, buyerID, sellerID)

	first := entity.NewRefund(orderID, buyerID, sellerID, entity.RefundReasonItemDamaged, nil, 1000)
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		created, _, err := repo.Create(ctx, tx, first)
		require.NoError(t, err)
		require.True(t, created)
		return nil
	}))

	// Same decision, new UUID (retry-shaped): no new row, winner returned,
	// and it must NOT surface as a conflict.
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		retry := entity.NewRefund(orderID, buyerID, sellerID, entity.RefundReasonItemDamaged, nil, 1000)
		require.NotEqual(t, first.ID, retry.ID)
		created, winner, err := repo.Create(ctx, tx, retry)
		require.NoError(t, err, "same-decision replay must not conflict")
		require.False(t, created)
		require.NotNil(t, winner)
		assert.Equal(t, first.ID, winner.ID, "replay must return the existing decision")
		return nil
	}))

	var count int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM refunds WHERE order_id = $1", orderID).Scan(&count))
	assert.Equal(t, int64(1), count, "replay must not create a second row")
}

func TestRefundOnePerOrder_ConcurrentInsertsOneRow(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	repo := NewRefundRepository()

	buyerID, sellerID, orderID := uuid.New(), uuid.New(), uuid.New()
	setupOnePerOrderOrder(t, ctx, tdb, orderID, buyerID, sellerID)

	const racers = 8
	var createdCount atomic.Int64
	var conflictCount atomic.Int64
	var replayCount atomic.Int64
	var txFailures atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			// Distinct decisions (different amounts) racing the same order.
			candidate := entity.NewRefund(orderID, buyerID, sellerID, entity.RefundReasonItemDamaged, nil, int64(100+i))
			err := database.WithTx(ctx, func(tx db.Tx) error {
				created, _, err := repo.Create(ctx, tx, candidate)
				if err != nil {
					var conflict *refundRepo.RefundDecisionConflictError
					if errors.As(err, &conflict) {
						conflictCount.Add(1)
						return nil
					}
					return err
				}
				if created {
					createdCount.Add(1)
				} else {
					replayCount.Add(1)
				}
				// Tx-health probe inside the racing transaction.
				var one int
				if qerr := tx.QueryRow(ctx, "SELECT 1").Scan(&one); qerr != nil {
					return qerr
				}
				return nil
			})
			if err != nil {
				txFailures.Add(1)
			}
		}(i)
	}
	wg.Wait()

	assert.Equal(t, int64(1), createdCount.Load(), "exactly one racer must create the row")
	assert.Equal(t, int64(racers-1), conflictCount.Load(), "all other distinct decisions must conflict, not duplicate")
	assert.Equal(t, int64(0), txFailures.Load(), "no transaction may fail (no aborted-tx poison)")
	var count int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM refunds WHERE order_id = $1", orderID).Scan(&count))
	assert.Equal(t, int64(1), count)
}

func TestRefundOnePerOrder_ScopeIsPerOrder(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	repo := NewRefundRepository()

	buyerID, sellerID := uuid.New(), uuid.New()
	orderA, orderB := uuid.New(), uuid.New()
	setupOnePerOrderOrder(t, ctx, tdb, orderA, buyerID, sellerID)
	setupOnePerOrderOrder(t, ctx, tdb, orderB, buyerID, sellerID)

	// Identical payload on two different orders: both create (per-order scope).
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		a := entity.NewRefund(orderA, buyerID, sellerID, entity.RefundReasonItemDamaged, nil, 1000)
		created, _, err := repo.Create(ctx, tx, a)
		require.NoError(t, err)
		require.True(t, created)
		return nil
	}))
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		b := entity.NewRefund(orderB, buyerID, sellerID, entity.RefundReasonItemDamaged, nil, 1000)
		created, _, err := repo.Create(ctx, tx, b)
		require.NoError(t, err)
		require.True(t, created, "same payload on a different order must create")
		return nil
	}))

	var count int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM refunds WHERE order_id IN ($1,$2)", orderA, orderB).Scan(&count))
	assert.Equal(t, int64(2), count)
}
