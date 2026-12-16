//go:build integration

package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// seedUpdateLockingFixture inserts the rows RecordUsage/UpdateDiscount need on
// the real schema (000141/000142 contact columns included). It is local to this
// file and does not touch the stale fixture in discount_usage_integration_test.go.
func seedUpdateLockingFixture(t *testing.T, tdb *testdb.TestDB, sellerID, buyerID, discountID, orderID uuid.UUID, usageCount int) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		for _, id := range []uuid.UUID{sellerID, buyerID} {
			if _, err := tx.Exec(ctx,
				`INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`,
				id, "fb-"+id.String()[:8], id.String()+"@test.local"); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO discounts (id, code, type, value, min_purchase, applies_to, seller_id, valid_until, total_usage_limit, current_usage_count, is_active) VALUES ($1, $2, 'percentage', 10, 0, 'for_sale', $3, $4, 0, $5, true)`,
			discountID, "SAVE10", sellerID, time.Now().Add(time.Hour), usageCount); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO orders (id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total, commission_percent, commission_amount, status, seller_store_name_snapshot, sender_name, sender_phone, recipient_name, recipient_phone) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100, 100, 0, 0, 0, 'pending_payment', 'Store', 'Seller', '08123', 'Buyer', '08124')`,
			orderID, buyerID, sellerID, uuid.New())
		return err
	}))
}

func immutableCodeChangeInput(discountID, sellerID uuid.UUID) UpdateDiscountInput {
	return UpdateDiscountInput{
		ID:              discountID,
		Code:            "RENAMED",
		Description:     "",
		Type:            entity.DiscountTypePercentage,
		Value:           decimal.NewFromInt(10),
		MinPurchase:     decimal.Zero,
		AppliesTo:       entity.DiscountAppliesToForSale,
		SellerID:        &sellerID,
		ValidUntil:      time.Now().Add(time.Hour),
		TotalUsageLimit: 0,
	}
}

// TestUpdateDiscountIntegration_UsageRecordedThenImmutableChangeRejected proves
// the locked read observes the persisted usage count on the real schema.
func TestUpdateDiscountIntegration_UsageRecordedThenImmutableChangeRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID, buyerID, discountID, orderID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	seedUpdateLockingFixture(t, tdb, sellerID, buyerID, discountID, orderID, 0)
	service := NewDiscountService()

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return service.RecordUsage(ctx, tx, discountID, buyerID, orderID)
	}))

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := service.UpdateDiscount(ctx, tx, immutableCodeChangeInput(discountID, sellerID))
		return err
	})

	var immErr *entity.DiscountImmutableFieldError
	require.Error(t, err)
	require.True(t, errors.As(err, &immErr))
	require.Equal(t, "code", immErr.Field)

	var count int
	var code string
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT current_usage_count, code FROM discounts WHERE id = $1`, discountID).Scan(&count, &code)
	}))
	require.Equal(t, 1, count, "rejected update must not change usage")
	require.Equal(t, "SAVE10", code, "rejected update must not change the code")
}

// TestUpdateDiscountIntegration_ConcurrentUsageDefeatsImmutableChange holds an
// uncommitted usage write (row locked) while an update attempts to change the
// code. The update must block on the lock and then reject once the usage
// commits — the exact race the FOR UPDATE read exists to prevent.
func TestUpdateDiscountIntegration_ConcurrentUsageDefeatsImmutableChange(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID, buyerID, discountID, orderID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	seedUpdateLockingFixture(t, tdb, sellerID, buyerID, discountID, orderID, 0)
	service := NewDiscountService()

	// tx1 holds the discount row lock with an in-flight, uncommitted usage.
	tx1, err := db.NewFromPool(tdb.Pool()).BeginTx(ctx)
	require.NoError(t, err)
	require.NoError(t, service.RecordUsage(ctx, tx1, discountID, buyerID, orderID))

	updateErr := make(chan error, 1)
	go func() {
		updateErr <- tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := service.UpdateDiscount(ctx, tx, immutableCodeChangeInput(discountID, sellerID))
			return err
		})
	}()

	// Give the update a moment to reach the row lock, then release the usage.
	time.Sleep(200 * time.Millisecond)
	require.NoError(t, tx1.Commit(ctx))

	updateResult := <-updateErr
	var immErr *entity.DiscountImmutableFieldError
	require.Error(t, updateResult)
	require.True(t, errors.As(updateResult, &immErr),
		"update must reject after the concurrent usage commits, got %v", updateResult)

	var count int
	var code string
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT current_usage_count, code FROM discounts WHERE id = $1`, discountID).Scan(&count, &code)
	}))
	require.Equal(t, 1, count)
	require.Equal(t, "SAVE10", code)
}
