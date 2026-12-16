//go:build integration

package worker

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	escrowApp "github.com/hishumi/backend/internal/core/escrow/application"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// stubGatewayRefundInitiator records dispatches and can fail the first N
// calls to simulate a transient gateway outage (Test D).
type stubGatewayRefundInitiator struct {
	mu        sync.Mutex
	calls     []uuid.UUID
	failFirst atomic.Int32
	err       error
}

func (s *stubGatewayRefundInitiator) CreateAndDispatchSystemRefundFlat(
	_ context.Context, _ db.Tx,
	orderID, _, _, _ uuid.UUID,
	_, _, _, _, _ int64,
	_ string, _ string,
) error {
	s.mu.Lock()
	s.calls = append(s.calls, orderID)
	s.mu.Unlock()
	if s.failFirst.Add(-1) >= 0 {
		if s.err != nil {
			return s.err
		}
		return assert.AnError
	}
	return nil
}

func (s *stubGatewayRefundInitiator) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func buildOverdueCancelHarness(t *testing.T, tdb *testdb.TestDB, gateway *stubGatewayRefundInitiator) (*OrderOverdueCancelWorker, *db.DB) {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	escrowService := escrowApp.NewEscrowService(database, zaptest.NewLogger(t))
	orderService := orderApp.NewOrderService(
		nil, // accountStatusChecker — unused by CancelOverdue
		nil, // shippingService — creation only
		outboxRepo.NewOutboxRepository(database),
		nil, // configService — creation only
		nil, // roleChecker — unused by CancelOverdue
		nil, // actorResolver — unused by CancelOverdue (system caller)
		nil, // auditService — unused by CancelOverdue
		nil, // productShippingRepo — unused by CancelOverdue
		escrowService,
		nil, // shippingQuoteService — no-op when order has no ShippingQuoteID
	)
	orderService.PaymentService().SetGatewayRefundInitiator(gateway)
	// GEO-2.2A F1 fail-closed contract: CancelOverdue resolves the origin
	// advisory-first inside the transaction. The P0 tests prove per-order
	// idempotency on the valid-origin path, so the harness wires the real
	// address repository and every fixture seeds a valid primary address.
	orderService.SetAddressRepo(addressRepoImpl.NewAddressRepository())
	w := NewOrderOverdueCancelWorker(database, orderService, zaptest.NewLogger(t), DefaultOrderOverdueCancelConfig())
	return w, database
}

// seedOverduePaidOrder creates a paid, overdue for-sale order with a holding
// escrow and a sold-out listing: the exact population the overdue worker
// owns. Returns order + listing IDs.
func seedOverduePaidOrder(t *testing.T, ctx context.Context, tdb *testdb.TestDB) (orderID, listingID, sellerID, buyerID uuid.UUID) {
	t.Helper()
	sellerID, buyerID = uuid.New(), uuid.New()
	_, err := tdb.Pool().Exec(ctx,
		`INSERT INTO users (id, firebase_uid, email, role) VALUES ($1,$2,$3,'user'), ($4,$5,$6,'user')`,
		sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@p0.test",
		buyerID, "fb-"+buyerID.String()[:8], buyerID.String()+"@p0.test",
	)
	require.NoError(t, err)

	productID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
		VALUES ($1, $2, 'P0 Koi', 'overdue fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())`,
		productID, sellerID)
	require.NoError(t, err)

	// Valid primary address (GEO-2.2A fail-closed contract): the P0 tests
	// assert reactivation, which requires a resolvable origin.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO addresses (id, user_id, nickname, province_id, province_name, city_id, city_name,
			district_id, district_name, village_id, village_name, street_address, postal_code, notes,
			is_primary, is_available_for_checkout, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'P0 Home', '31', 'DKI Jakarta', '3171', 'Jakarta Pusat',
			'317101', 'Gambir', '3171011001', 'Gambir', 'Jl. P0 No. 1', '10110', '',
			true, true, NOW(), NOW())`, sellerID)
	require.NoError(t, err)

	listingID = uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, lifecycle_seq, created_at, updated_at)
		VALUES ($1, $2, $3, 50000, 'sold', 'public', 'unique', 0, 1, NOW(), NOW())`,
		listingID, productID, sellerID)
	require.NoError(t, err)

	orderID = uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount,
			buyer_funded_base_amount, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone, media_snapshot,
			status, ready_to_ship_by, created_at, updated_at
		) VALUES (
			$1, $2, $3, 'for_sale', $4,
			1, 50000, 50000, 0,
			0, 0,
			50000, 'P0 Store',
			'B', '+620000000001', 'S', '+620000000002', '[]',
			'paid', NOW() - INTERVAL '5 days', NOW() - INTERVAL '6 days', NOW() - INTERVAL '6 days'
		)`, orderID, buyerID, sellerID, listingID)
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO order_items (id, order_id, unit_price_snapshot, quantity, name, product_id, variety, created_at)
		VALUES ($1, $2, 50000, 1, 'P0 Koi', $3, 'Kohaku', NOW())`, uuid.New(), orderID, productID)
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO escrows (id, order_id, amount, status, created_at)
		VALUES ($1, $2, 50000, 'holding', NOW())`, uuid.New(), orderID)
	require.NoError(t, err)
	return orderID, listingID, sellerID, buyerID
}

func readOverdueOutcome(t *testing.T, ctx context.Context, tdb *testdb.TestDB, orderID, listingID uuid.UUID) (orderStatus string, qty int, listingStatus string, prov, city *string) {
	t.Helper()
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status FROM orders WHERE id = $1`, orderID).Scan(&orderStatus))
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, quantity_available, province_id, city_id FROM for_sales WHERE id = $1`, listingID).Scan(&listingStatus, &qty, &prov, &city))
	return orderStatus, qty, listingStatus, prov, city
}

func countOutboxEvents(t *testing.T, ctx context.Context, tdb *testdb.TestDB, orderID uuid.UUID, eventType string) int {
	t.Helper()
	var n int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1 AND event_type = $2`, orderID, eventType).Scan(&n))
	return n
}

// Test A — two distinct overdue orders in one worker run are BOTH cancelled.
// With the old constant key the second order was silently skipped.
func TestIntegration_OverdueCancel_TwoOrdersBothCancelled(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	gateway := &stubGatewayRefundInitiator{}
	w, _ := buildOverdueCancelHarness(t, tdb, gateway)

	order1, listing1, _, _ := seedOverduePaidOrder(t, ctx, tdb)
	order2, listing2, _, _ := seedOverduePaidOrder(t, ctx, tdb)

	result1, err := w.processOrder(ctx, order1)
	require.NoError(t, err)
	assert.Equal(t, "success", result1)
	result2, err := w.processOrder(ctx, order2)
	require.NoError(t, err)
	assert.Equal(t, "success", result2, "second order must be processed, not skipped as duplicate")

	for i, tc := range []struct{ order, listing uuid.UUID }{{order1, listing1}, {order2, listing2}} {
		status, qty, lstatus, _, _ := readOverdueOutcome(t, ctx, tdb, tc.order, tc.listing)
		assert.Equal(t, string(orderentity.StatusCancelledTimeout), status, "order %d must be cancelled_timeout", i+1)
		assert.Equal(t, "active", lstatus, "listing %d must be reactivated", i+1)
		assert.Equal(t, 1, qty, "listing %d stock must be restored exactly once", i+1)
		assert.Equal(t, 1, countOutboxEvents(t, ctx, tdb, tc.order, "order.cancelled_timeout"), "exactly one event for order %d", i+1)
	}
	assert.Equal(t, 2, gateway.callCount(), "gateway refund must be dispatched once per order")
}

// Test B — processing the same order twice: second is a safe no-op with
// exactly-once committed side effects.
func TestIntegration_OverdueCancel_SameOrderTwice_Idempotent(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	gateway := &stubGatewayRefundInitiator{}
	w, _ := buildOverdueCancelHarness(t, tdb, gateway)

	orderID, listingID, _, _ := seedOverduePaidOrder(t, ctx, tdb)

	result, err := w.processOrder(ctx, orderID)
	require.NoError(t, err)
	assert.Equal(t, "success", result)

	// Repeat: order is no longer paid → "skip", nil.
	result, err = w.processOrder(ctx, orderID)
	require.NoError(t, err)
	assert.Equal(t, "skip", result)

	status, qty, lstatus, _, _ := readOverdueOutcome(t, ctx, tdb, orderID, listingID)
	assert.Equal(t, string(orderentity.StatusCancelledTimeout), status)
	assert.Equal(t, 1, qty, "stock must be restored exactly once, not twice")
	assert.Equal(t, "active", lstatus)
	assert.Equal(t, 1, countOutboxEvents(t, ctx, tdb, orderID, "order.cancelled_timeout"), "exactly one cancellation event")
	assert.Equal(t, 1, gateway.callCount(), "gateway refund must be dispatched exactly once")
}

// Test D — transient failure then retry completes without duplicated
// committed side effects.
func TestIntegration_OverdueCancel_FailureThenRetry_NoDuplication(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	gateway := &stubGatewayRefundInitiator{}
	gateway.failFirst.Store(1)
	w, _ := buildOverdueCancelHarness(t, tdb, gateway)

	orderID, listingID, _, _ := seedOverduePaidOrder(t, ctx, tdb)

	_, err := w.processOrder(ctx, orderID)
	require.Error(t, err, "first attempt must surface the gateway failure")

	result, err := w.processOrder(ctx, orderID)
	require.NoError(t, err, "retry after rollback must succeed")
	assert.Equal(t, "success", result)

	status, qty, lstatus, _, _ := readOverdueOutcome(t, ctx, tdb, orderID, listingID)
	assert.Equal(t, string(orderentity.StatusCancelledTimeout), status)
	assert.Equal(t, 1, qty, "only the retried transaction may commit stock")
	assert.Equal(t, "active", lstatus)
	assert.Equal(t, 1, countOutboxEvents(t, ctx, tdb, orderID, "order.cancelled_timeout"), "exactly one cancellation event after retry")
}

// Test E — worker restart: a new worker (new workerID) replays the same
// deterministic key; an already-cancelled order is skipped without
// duplication, and the key carries no worker identity.
func TestIntegration_OverdueCancel_WorkerRestart_SameOrderSkipped(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	gateway := &stubGatewayRefundInitiator{}
	w1, _ := buildOverdueCancelHarness(t, tdb, gateway)

	orderID, listingID, _, _ := seedOverduePaidOrder(t, ctx, tdb)

	result, err := w1.processOrder(ctx, orderID)
	require.NoError(t, err)
	assert.Equal(t, "success", result)

	// Recreate the worker (new workerID, as after a restart).
	w2, _ := buildOverdueCancelHarness(t, tdb, gateway)
	require.NotEqual(t, w1.workerID, w2.workerID, "test requires distinct worker IDs")

	result, err = w2.processOrder(ctx, orderID)
	require.NoError(t, err, "restarted worker must not error on an already-cancelled order")
	assert.Equal(t, "skip", result)

	status, qty, _, _, _ := readOverdueOutcome(t, ctx, tdb, orderID, listingID)
	assert.Equal(t, string(orderentity.StatusCancelledTimeout), status)
	assert.Equal(t, 1, qty)
	assert.Equal(t, 1, countOutboxEvents(t, ctx, tdb, orderID, "order.cancelled_timeout"))
	assert.Equal(t, 1, gateway.callCount())
}
