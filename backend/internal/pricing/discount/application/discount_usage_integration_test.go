//go:build integration

package application

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func insertUsageFixtures(t *testing.T, tdb *testdb.TestDB, sellerID, buyerID, discountID, orderID uuid.UUID, limit int) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		for _, id := range []uuid.UUID{sellerID, buyerID} {
			if _, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`, id, "fb-"+id.String()[:8], id.String()+"@test.local"); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO discounts (id, code, type, value, min_purchase, applies_to, seller_id, valid_until, total_usage_limit, current_usage_count, is_active) VALUES ($1, $2, 'percentage', 10, 0, 'for_sale', $3, $4, $5, 0, true)`, discountID, "USAGE"+strings.ToUpper(discountID.String()[:8]), sellerID, time.Now().Add(time.Hour), limit)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO orders (id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total, commission_percent, commission_amount, status, seller_store_name_snapshot, sender_name, sender_phone, recipient_name, recipient_phone) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100, 100, 0, 0, 0, 'pending_payment', 'Discount Seed Store', 'Sender', '0800000000', 'Recipient', '0811111111')`, orderID, buyerID, sellerID, uuid.New())
		return err
	}))
}

func usageCounts(t *testing.T, tdb *testdb.TestDB, discountID, userID, orderID uuid.UUID) (int, int) {
	t.Helper()
	var count, usage int
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		if err := tx.QueryRow(context.Background(), `SELECT current_usage_count FROM discounts WHERE id = $1`, discountID).Scan(&count); err != nil {
			return err
		}
		return tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM discount_usages WHERE user_id = $1 AND order_id = $2`, userID, orderID).Scan(&usage)
	}))
	return count, usage
}

func TestRecordUsageIntegration_OrderSuccessAndRetryAreIdempotent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	sellerID, buyerID, discountID, orderID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insertUsageFixtures(t, tdb, sellerID, buyerID, discountID, orderID, 0)
	service := NewDiscountService()

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error { return service.RecordUsage(ctx, tx, discountID, buyerID, orderID) }))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error { return service.RecordUsage(ctx, tx, discountID, buyerID, orderID) }))
	count, usage := usageCounts(t, tdb, discountID, buyerID, orderID)
	require.Equal(t, 1, count)
	require.Equal(t, 1, usage)
}

func TestRecordUsageIntegration_RollbackLeavesNoPartialUsage(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	sellerID, buyerID, discountID, orderID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insertUsageFixtures(t, tdb, sellerID, buyerID, discountID, orderID, 0)
	service := NewDiscountService()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		require.NoError(t, service.RecordUsage(ctx, tx, discountID, buyerID, orderID))
		return errors.New("force rollback after usage")
	})
	require.Error(t, err)
	count, usage := usageCounts(t, tdb, discountID, buyerID, orderID)
	require.Equal(t, 0, count)
	require.Equal(t, 0, usage)
}

// TestRecordUsageLimitErrorCarriesDiscountCode proves the usage-limit error
// reports the discount code, never the discount UUID, in a field named Code.
func TestRecordUsageLimitErrorCarriesDiscountCode(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	sellerID, discountID := uuid.New(), uuid.New()
	buyer1, buyer2, order1, order2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insertUsageFixtures(t, tdb, sellerID, buyer1, discountID, order1, 1)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`, buyer2, "fb-"+buyer2.String()[:8], buyer2.String()+"@test.local"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO orders (id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total, commission_percent, commission_amount, status, seller_store_name_snapshot, sender_name, sender_phone, recipient_name, recipient_phone) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100, 100, 0, 0, 0, 'pending_payment', 'Discount Seed Store', 'Sender', '0800000000', 'Recipient', '0811111111')`, order2, buyer2, sellerID, uuid.New())
		return err
	}))

	service := NewDiscountService()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return service.RecordUsage(ctx, tx, discountID, buyer1, order1)
	}))

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return service.RecordUsage(ctx, tx, discountID, buyer2, order2)
	})
	require.Error(t, err)

	var limitErr *entity.DiscountUsageLimitExceededError
	require.True(t, errors.As(err, &limitErr), "expected DiscountUsageLimitExceededError, got %v", err)
	require.Equal(t, "USAGE"+strings.ToUpper(discountID.String()[:8]), limitErr.Code,
		"the Code field must carry the discount code")
	require.NotContains(t, err.Error(), discountID.String(),
		"the user-facing message must not expose the discount UUID as a code")
}

func TestRecordUsageIntegration_LastQuotaAllowsOneConcurrentUsage(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	sellerID, discountID := uuid.New(), uuid.New()
	buyer1, buyer2, order1, order2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insertUsageFixtures(t, tdb, sellerID, buyer1, discountID, order1, 1)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`, buyer2, "fb-"+buyer2.String()[:8], buyer2.String()+"@test.local"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO orders (id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total, commission_percent, commission_amount, status, seller_store_name_snapshot, sender_name, sender_phone, recipient_name, recipient_phone) VALUES ($1, $2, $3, 'for_sale', $4, 1, 100, 100, 0, 0, 0, 'pending_payment', 'Discount Seed Store', 'Sender', '0800000000', 'Recipient', '0811111111')`, order2, buyer2, sellerID, uuid.New())
		return err
	}))

	service := NewDiscountService()
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, pair := range [][2]uuid.UUID{{buyer1, order1}, {buyer2, order2}} {
		wg.Add(1)
		go func(userID, orderID uuid.UUID) {
			defer wg.Done()
			<-start
			results <- tdb.WithTx(ctx, func(tx db.Tx) error { return service.RecordUsage(ctx, tx, discountID, userID, orderID) })
		}(pair[0], pair[1])
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		}
	}
	count, _ := usageCounts(t, tdb, discountID, buyer1, order1)
	require.Equal(t, 1, successes)
	require.Equal(t, 1, count)
}

func TestRecordUsageIntegration_RejectsInactiveDiscountAtConsumption(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	sellerID, buyerID, discountID, orderID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insertUsageFixtures(t, tdb, sellerID, buyerID, discountID, orderID, 0)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE discounts SET is_active = false WHERE id = $1`, discountID)
		return err
	}))

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return NewDiscountService().RecordUsage(ctx, tx, discountID, buyerID, orderID)
	})
	require.Error(t, err)
	var notActive *entity.DiscountNotActiveError
	require.True(t, errors.As(err, &notActive), "expected DiscountNotActiveError, got %v", err)
	count, usage := usageCounts(t, tdb, discountID, buyerID, orderID)
	require.Equal(t, 0, count)
	require.Equal(t, 0, usage)
}

func TestRecordUsageIntegration_RejectsExpiredDiscountAtConsumption(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	sellerID, buyerID, discountID, orderID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insertUsageFixtures(t, tdb, sellerID, buyerID, discountID, orderID, 0)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE discounts SET valid_until = $2 WHERE id = $1`, discountID, time.Now().Add(-time.Minute))
		return err
	}))

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return NewDiscountService().RecordUsage(ctx, tx, discountID, buyerID, orderID)
	})
	require.Error(t, err)
	var expired *entity.DiscountExpiredError
	require.True(t, errors.As(err, &expired), "expected DiscountExpiredError, got %v", err)
	count, usage := usageCounts(t, tdb, discountID, buyerID, orderID)
	require.Equal(t, 0, count)
	require.Equal(t, 0, usage)
}
