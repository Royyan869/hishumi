//go:build integration

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	forsaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsalerepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	orderapp "github.com/hishumi/backend/internal/commerce/order/application"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepo "github.com/hishumi/backend/internal/commerce/order/infrastructure/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productInfraRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	escrowapp "github.com/hishumi/backend/internal/core/escrow/application"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"go.uber.org/zap/zaptest"
)

// GEO-2.2A F1: cancelling a sold order restores stock AND stamps the latest
// valid primary origin onto the reactivated row.
func seedGeoF1Seller(t *testing.T, ctx context.Context, tdb *testdb.TestDB, withAddress bool) (sellerID, buyerID uuid.UUID) {
	t.Helper()
	sellerID, buyerID = uuid.New(), uuid.New()
	insertOrderTestUsers(t, ctx, tdb, sellerID, buyerID)
	if withAddress {
		addr, err := addressEntity.NewAddress(
			sellerID, "Home",
			"34", "Daerah Istimewa Yogyakarta",
			"3404", "Kabupaten Sleman",
			"340401", "Gamping",
			"3404012001", "Balecatur",
			"Jl. Geo 1", "55200",
			nil, nil, "", true, false,
		)
		require.NoError(t, err)
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			return addressRepoImpl.NewAddressRepository().Create(ctx, tx, addr)
		}))
	}
	return sellerID, buyerID
}

func seedGeoF1SoldOrder(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID, buyerID uuid.UUID) (orderID, listingID uuid.UUID) {
	t.Helper()
	listingRepo := forsalerepo.NewForSaleRepository()
	orderRepo := orderrepo.NewOrderRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		product := &productEntity.Product{
			SellerID:        sellerID,
			Title:           "Geo Restore",
			Description:     "F1 geo restoration fixture",
			MediaURLs:       []productEntity.ProductMedia{},
			VarietyCustom:   strPtr("Kohaku"),
			Gender:          strPtr("unknown"),
			PreparationTime: string(forsaleentity.PreparationTime1To3Days),
			SellingSurface:  productEntity.SellingSurfaceForSale,
		}
		if err := productInfraRepo.NewProductRepository().Create(ctx, tx, product); err != nil {
			return err
		}
		listing, err := forsaleentity.NewForSaleSurface(sellerID, money.New(50000), forsaleentity.InventoryModelUnique, 1, false)
		if err != nil {
			return err
		}
		listing.ProductID = product.ID
		listing.Product = product
		if err := listingRepo.Create(ctx, tx, listing); err != nil {
			return err
		}
		if err := listing.ReduceQuantity(1); err != nil {
			return err
		}
		if err := listingRepo.UpdateStock(ctx, tx, listing); err != nil {
			return err
		}
		listingID = listing.ID
		order := orderentity.NewOrderFromSource(buyerID, sellerID, orderentity.OrderSourceForSale, listingID, nil, 1, money.New(50000), money.New(50000), money.New(0), 0, money.New(0), money.New(0), money.New(50000), nil, "", "", "1_3_days", nil, nil, nil, nil, time.Now())
		if err := orderRepo.CreateOrderTx(ctx, tx, order); err != nil {
			return err
		}
		item := orderentity.NewOrderItem(order.ID, listing.ProductID, money.New(50000), 1, "Geo Restore", "", nil, nil)
		if err := orderRepo.CreateOrderItemTx(ctx, tx, item); err != nil {
			return err
		}
		orderID = order.ID
		return nil
	}))
	return orderID, listingID
}

func readF1Listing(t *testing.T, ctx context.Context, tdb *testdb.TestDB, listingID uuid.UUID) (status string, qty int, prov, city string) {
	t.Helper()
	var p, c *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, quantity_available, province_id, city_id FROM for_sales WHERE id = $1`, listingID).Scan(&status, &qty, &p, &c))
	prov, city = "<nil>", "<nil>"
	if p != nil {
		prov = *p
	}
	if c != nil {
		city = *c
	}
	return status, qty, prov, city
}

func TestIntegration_F1Cancel_RestoresStockAndStampsLatestGeo(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID, buyerID := seedGeoF1Seller(t, ctx, tdb, true)
	orderID, listingID := seedGeoF1SoldOrder(t, ctx, tdb, sellerID, buyerID)

	svc := newTestOrderCompletionService(t)
	svc.SetAddressRepo(addressRepoImpl.NewAddressRepository())

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.Cancel(ctx, tx, orderID, "geo-f1-cancel", buyerID, "")
	}))

	status, qty, prov, city := readF1Listing(t, ctx, tdb, listingID)
	assert.Equal(t, "active", status, "cancel must reactivate the sold listing")
	assert.Equal(t, 1, qty, "cancel must restore the stock")
	assert.Equal(t, "34", prov, "cancel must stamp the latest primary province")
	assert.Equal(t, "3404", city, "cancel must stamp the latest primary city")

	var orderStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM orders WHERE id = $1`, orderID).Scan(&orderStatus))
	assert.Equal(t, string(orderentity.StatusCancelled), orderStatus, "order completion must succeed")
}

// GEO-2.2A F1 fail-closed: without a valid primary, order completion and
// stock restoration still succeed, but the row parks in deferred with its
// geo untouched instead of reactivating.
func TestIntegration_F1Cancel_WithoutPrimaryAddress_DefersWithStockRestored(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID, buyerID := seedGeoF1Seller(t, ctx, tdb, false)
	orderID, listingID := seedGeoF1SoldOrder(t, ctx, tdb, sellerID, buyerID)

	svc := newTestOrderCompletionService(t)
	svc.SetAddressRepo(addressRepoImpl.NewAddressRepository())

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.Cancel(ctx, tx, orderID, "geo-f1-cancel-noaddr", buyerID, "")
	}))

	status, qty, prov, city := readF1Listing(t, ctx, tdb, listingID)
	assert.Equal(t, "deferred", status, "missing origin must park the listing as deferred, not reactivate")
	assert.Equal(t, 1, qty, "stock restoration must succeed despite missing origin")
	assert.Equal(t, "<nil>", prov, "geo must be left untouched when no valid primary exists")
	assert.Equal(t, "<nil>", city, "geo must be left untouched when no valid primary exists")

	var orderStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM orders WHERE id = $1`, orderID).Scan(&orderStatus))
	assert.Equal(t, string(orderentity.StatusCancelled), orderStatus, "order completion must succeed")
}

// stubGeoGatewayRefundInitiator records gateway refund dispatches so the
// overdue-cancel test can assert the deterministic refund key without
// reaching a real gateway.
type stubGeoGatewayRefundInitiator struct {
	keys []string
}

func (s *stubGeoGatewayRefundInitiator) CreateAndDispatchSystemRefundFlat(_ context.Context, _ db.Tx, orderID, _, _, _ uuid.UUID, _, _, _, _, _ int64, _ string, idempotencyKey string) error {
	s.keys = append(s.keys, idempotencyKey)
	_ = orderID
	return nil
}

// GEO-2.2A F1 fail-closed on the overdue path: a paid, overdue order whose
// seller has no valid primary still completes cancellation (gateway refund
// dispatched, escrow flipped, order cancelled_timeout), restores stock, and
// parks the listing as deferred with geo untouched.
func TestIntegration_F1CancelOverdue_WithoutPrimaryAddress_DefersWithStockRestored(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID, buyerID := seedGeoF1Seller(t, ctx, tdb, false)

	productID := uuid.New()
	listingID := uuid.New()
	orderID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
			VALUES ($1, $2, 'Geo Overdue', 'overdue defer fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())`, productID, sellerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO for_sales
			(id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, lifecycle_seq, created_at, updated_at)
			VALUES ($1, $2, $3, 100000, 'sold', 'public', 'unique', 0, 1, NOW(), NOW())`, listingID, productID, sellerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount, buyer_funded_base_amount, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone, media_snapshot,
			status, ready_to_ship_by, created_at, updated_at)
			VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0, 100000, 'Geo Store',
			'B', '+620000000001', 'S', '+620000000002', '[]',
			'paid', NOW() - INTERVAL '5 days', NOW() - INTERVAL '6 days', NOW() - INTERVAL '6 days')`,
			orderID, buyerID, sellerID, listingID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO order_items (id, order_id, unit_price_snapshot, quantity, name, product_id, variety, created_at)
			VALUES ($1, $2, 100000, 1, 'Geo Overdue', $3, 'Kohaku', NOW())`, uuid.New(), orderID, productID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO escrows (id, order_id, amount, status, created_at)
			VALUES ($1, $2, 100000, 'holding', NOW())`, uuid.New(), orderID)
		return err
	}))

	appDB := db.NewFromPool(tdb.Pool())
	escrowSvc := escrowapp.NewEscrowService(appDB, zaptest.NewLogger(t))
	paySvc := orderapp.NewOrderPaymentService(escrowSvc)
	gateway := &stubGeoGatewayRefundInitiator{}
	paySvc.SetGatewayRefundInitiator(gateway)
	svc := orderapp.NewOrderCompletionService(
		nil,
		outboxrepo.NewOutboxRepository(appDB),
		paySvc,
		nil,
		escrowSvc,
		zaptest.NewLogger(t),
	)
	svc.SetAddressRepo(addressRepoImpl.NewAddressRepository())

	overdueKey := "worker_overdue_cancel_" + orderID.String()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CancelOverdue(ctx, tx, orderID, overdueKey, auth.SystemCallerID, "")
	}))

	status, qty, prov, city := readF1Listing(t, ctx, tdb, listingID)
	assert.Equal(t, "deferred", status, "overdue cancel without origin must park the listing as deferred")
	assert.Equal(t, 1, qty, "stock must be restored exactly once")
	assert.Equal(t, "<nil>", prov, "geo must be preserved untouched")
	assert.Equal(t, "<nil>", city, "geo must be preserved untouched")

	var orderStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM orders WHERE id = $1`, orderID).Scan(&orderStatus))
	assert.Equal(t, string(orderentity.StatusCancelledTimeout), orderStatus)

	require.Len(t, gateway.keys, 1, "exactly one gateway refund dispatch (deterministic key, no duplicate)")
	assert.Equal(t, "system_refund_buyer_overdue_"+orderID.String(), gateway.keys[0])

	var outboxCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1 AND event_type = 'order.cancelled_timeout'`, orderID).Scan(&outboxCount))
	assert.Equal(t, 1, outboxCount, "exactly one cancelled_timeout outbox event")
}
