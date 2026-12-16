package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ErrDuplicatePricingToken is returned when an order with the same pricing_token_id already exists.
// This is the canonical duplicate signal for retrying the same checkout attempt.
var ErrDuplicatePricingToken = errors.New("order with this pricing_token_id already exists")

// ErrDuplicateIdempotencyKey is returned when an order with the same (buyer_id, idempotency_key)
// already exists. The buyer-scoped idempotency key has been reused for a different request payload
// (e.g. different pricing token). Callers should surface a 409 to the client.
var ErrDuplicateIdempotencyKey = errors.New("order with this buyer_id and idempotency_key already exists")

// OrderRepository handles order persistence.
type OrderRepository interface {
	// CreateOrderTx persists a new order within a transaction.
	CreateOrderTx(ctx context.Context, tx db.Tx, order *entity.Order) error

	// CreateOrderItemTx persists an order item within a transaction.
	CreateOrderItemTx(ctx context.Context, tx db.Tx, orderItem *entity.OrderItem) error

	// GetByID retrieves an order without locking (for read-only operations).
	GetByID(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Order, error)

	// GetForUpdate retrieves an order with FOR UPDATE lock.
	// This prevents concurrent modifications and must be used within a transaction.
	GetForUpdate(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Order, error)

	// UpdateStatusTx persists order status and escrow status changes.
	UpdateStatusTx(ctx context.Context, tx db.Tx, order *entity.Order) error

	// GetByPricingTokenID retrieves an order by its pricing token ID.
	// Returns nil if no order found with the given pricing token.
	GetByPricingTokenID(ctx context.Context, tx db.Tx, pricingTokenID uuid.UUID) (*entity.Order, error)

	// GetByIdempotencyKey retrieves an order by buyer_id and idempotency key.
	// Idempotency is scoped per-buyer, so both buyer_id and key are required.
	// Returns nil if no order found with the given buyer and key.
	GetByIdempotencyKey(ctx context.Context, tx db.Tx, buyerID uuid.UUID, idempotencyKey string) (*entity.Order, error)

	// GetByShippingQuoteID retrieves an order by its shipping quote ID.
	// SCENARIO 6 FIX: Prevents double-order attacks from same shipping quote.
	// Returns nil if no order found with the given shipping quote.
	GetByShippingQuoteID(ctx context.Context, tx db.Tx, shippingQuoteID uuid.UUID) (*entity.Order, error)

	// GetBlockingOrderByShippingQuoteID retrieves an order by shipping quote ID
	// only when the order is in a quote-blocking status.
	GetBlockingOrderByShippingQuoteID(ctx context.Context, tx db.Tx, shippingQuoteID uuid.UUID) (*entity.Order, error)

	// CountValidOrdersByShippingQuoteID counts orders with valid statuses for a shipping quote.
	// Valid statuses are quote-blocking statuses.
	// Used for shipping quote reactivation validation to prevent duplicate orders.
	CountValidOrdersByShippingQuoteID(ctx context.Context, tx db.Tx, shippingQuoteID uuid.UUID) (int64, error)

	// GetOrderItems retrieves all order items for a given order.
	GetOrderItems(ctx context.Context, tx db.Tx, orderID uuid.UUID) ([]*entity.OrderItem, error)

	// FindOrdersForAutoComplete returns IDs of orders that are due for auto-completion.
	// Uses FOR UPDATE SKIP LOCKED to support concurrent workers.
	// Query conditions: status = 'shipped', a holding escrow row
	// exists (canonical escrow authority), auto_release_at <= NOW()
	FindOrdersForAutoComplete(ctx context.Context, tx db.Tx, limit int) ([]uuid.UUID, error)

	// FindOverdueOrdersForCancel returns IDs of orders that are overdue for shipment.
	// Uses FOR UPDATE SKIP LOCKED to support concurrent workers.
	// Query conditions: status = 'paid', a holding escrow row exists, ready_to_ship_by + grace_period < NOW()
	FindOverdueOrdersForCancel(ctx context.Context, tx db.Tx, limit int) ([]uuid.UUID, error)

	// CreateShippingProofTx creates a shipping proof within a transaction.
	CreateShippingProofTx(ctx context.Context, tx db.Tx, proof *entity.ShippingProof) error

	// GetShippingProofsByOrderID retrieves all shipping proofs for an order.
	GetShippingProofsByOrderID(ctx context.Context, tx db.Tx, orderID uuid.UUID) ([]*entity.ShippingProof, error)

	// GetOrderStats retrieves order statistics for a given user and role.
	GetOrderStats(ctx context.Context, tx db.Tx, userID uuid.UUID, isSeller bool) (*OrderStats, error)

	// CountActiveOrdersByProduct counts active orders for a product.
	// Active orders are those with status: pending, paid, shipped.
	CountActiveOrdersByProduct(ctx context.Context, tx db.Tx, productID uuid.UUID) (int64, error)

	// CountAnyOrdersByProduct counts any orders for a product.
	CountAnyOrdersByProduct(ctx context.Context, tx db.Tx, productID uuid.UUID) (int64, error)

	// SumCompletedBuyerFundedBaseTx returns the buyer's lifetime accumulated
	// NET canonical purchase value: SUM over every order of this buyer that
	// has reached completion (completed_at IS NOT NULL) of
	// max(buyer_funded_base_amount - gateway-succeeded refund cash, 0),
	// excluding excludeOrderID.
	//
	// CANONICAL AMOUNT: buyer_funded_base_amount = (product after discount) +
	// shipping, platform fee excluded. Never recompute it from client input.
	//
	// REFUND NETTING: only gateway-settled refunds (refunds.gateway_status =
	// 'succeeded' on a buyer-owing decision) reduce an order's contribution,
	// exactly once per order (ux_refunds_one_per_order), floored at zero per
	// order so a refund can never exceed its order and accumulation can never
	// go negative. Pending/failed refunds change nothing.
	//
	// COMPLETION MARKER: completed_at, not status.
	//
	// CONCURRENCY: this read is only correct when the caller holds the
	// per-buyer accumulation lock in the same transaction (see
	// OrderCompletionService.enforcePurchaseKYC). The lock serializes concurrent
	// completions for one buyer so two orders cannot both observe the same
	// pre-completion total.
	SumCompletedBuyerFundedBaseTx(ctx context.Context, tx db.Tx, buyerID, excludeOrderID uuid.UUID) (int64, error)
}

// OrderStats represents order statistics grouped by status.
type OrderStats struct {
	TotalOrders    int64
	PendingPayment int64
	Paid           int64
	Shipped        int64
	Completed      int64
	Cancelled      int64
}

// OrderListSummary represents a simplified order for listing.
type OrderListSummary struct {
	OrderID     uuid.UUID
	OrderNumber string
	Status      string
	BuyerID     uuid.UUID
	Subtotal    int64
	Total       int64
	CreatedAt   time.Time
}
