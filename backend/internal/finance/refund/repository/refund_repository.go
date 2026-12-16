// Package repository defines the refund repository interface.
package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/refund/entity"
	"github.com/hishumi/backend/pkg/db"
)

// RefundDecisionConflictError reports that a refund decision already exists
// for the order and the attempted insert is a different decision.
//
// J-3 / S-1: one order owns at most one refunds row, ever. The repository
// converges concurrent inserts on ux_refunds_one_per_order; the winner is
// re-selected in the same (still healthy) transaction. When the attempt
// replays the same decision (same reason, amount, buyer, seller) the winner
// row is returned with a nil error instead. A genuinely different second
// decision surfaces here — it must never be swallowed as a success.
type RefundDecisionConflictError struct {
	OrderID  uuid.UUID
	WinnerID uuid.UUID
}

func (e *RefundDecisionConflictError) Error() string {
	return fmt.Sprintf("refund decision conflict: order %s already has refund %s", e.OrderID.String(), e.WinnerID.String())
}

// RefundRepository defines the interface for refund persistence.
type RefundRepository interface {
	// Create inserts a new refund within a transaction under the
	// one-refund-per-order rule (ux_refunds_one_per_order).
	//
	// It uses INSERT ... ON CONFLICT (order_id) DO NOTHING, so a raced
	// insert never raises 23505 and never aborts the caller's transaction.
	// Returns (true, row, nil) when this call created the decision, and
	// (false, winner, nil) when the attempt replays the same decision.
	// A different second decision returns (false, nil,
	// *RefundDecisionConflictError).
	Create(ctx context.Context, tx db.Tx, refund *entity.Refund) (created bool, authoritative *entity.Refund, err error)

	// GetByID retrieves a refund by ID without locking.
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Refund, error)

	// GetByOrderID retrieves a refund by order ID without locking.
	GetByOrderID(ctx context.Context, tx db.Tx, orderID uuid.UUID) (*entity.Refund, error)

	// GetForUpdate retrieves a refund with FOR UPDATE lock.
	// This must be used within a transaction for state changes.
	GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Refund, error)

	// Update updates an existing refund within a transaction.
	Update(ctx context.Context, tx db.Tx, refund *entity.Refund) error

	// GetByGatewayIdempotencyKey looks up a refund by the idempotency key
	// we sent to the payment gateway. Used for duplicate-request detection
	// in the gateway refund orchestration. Returns nil if not found.
	GetByGatewayIdempotencyKey(ctx context.Context, tx db.Tx, key string) (*entity.Refund, error)

	// GetByGatewayRefundID looks up a refund by the gateway-side refund id
	// (Midtrans transaction id returned by the refund webhook). Returns nil
	// if not found. Used by the refund webhook handler.
	GetByGatewayRefundID(ctx context.Context, tx db.Tx, gatewayRefundID string) (*entity.Refund, error)

	// HasRefundBlockingRelease reports whether the order has a refund that must
	// be respected before the order lifecycle may release money to the seller:
	// either money owed to the buyer has not settled at the gateway yet, or the
	// refund decision is still open while the order's own refund window is still
	// open (refundWindowOpen is owned by the order domain — see
	// Order.IsRefundWindowOpen).
	//
	// This is the canonical predicate for that question and the SQL mirror of
	// entity.Refund.BlocksOrderRelease. Used by OrderCompletionService (buyer
	// acceptance + auto-complete guard) and the order read path (CTA gating).
	HasRefundBlockingRelease(ctx context.Context, tx db.Tx, orderID uuid.UUID, refundWindowOpen bool) (bool, error)

	// CreateEvidence creates an evidence attachment for a refund.
	CreateEvidence(ctx context.Context, tx db.Tx, refundID uuid.UUID, mediaURL string) error

	// ListEvidence retrieves all evidence URLs for a refund.
	ListEvidence(ctx context.Context, tx db.Tx, refundID uuid.UUID) ([]string, error)

	// ListByOrderID retrieves refunds for a specific order in deterministic
	// newest-first order using an opaque keyset cursor.
	ListByOrderID(ctx context.Context, tx db.Tx, orderID uuid.UUID, limit int, cursor *OrderRefundCursor) ([]*entity.Refund, error)

	// S2C2: Cumulative product/shipping/commission queries.
	// Each SUMs across all succeeded gateway refunds for the order,
	// excluding the given refundID (the in-flight row being processed).

	GetCumulativeProductRefundByOrder(ctx context.Context, tx db.Tx, orderID uuid.UUID, excludeRefundID *uuid.UUID) (int64, error)
	GetCumulativeShippingRefundByOrder(ctx context.Context, tx db.Tx, orderID uuid.UUID, excludeRefundID *uuid.UUID) (int64, error)
	// NOTE: commission reversal is NOT stored per refund row; it is derived
	// from GetCumulativeProductRefundByOrder + proportionalFloor(C, cumProduct, PD)
	// at the application layer (refund_math.go / refund_gateway.go).
}

// OrderRefundCursor is the canonical cursor for order-scoped refund history.
type OrderRefundCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func (c OrderRefundCursor) Encode() string {
	return fmt.Sprintf("%s|%s", c.CreatedAt.UTC().Format(time.RFC3339Nano), c.ID.String())
}

func DecodeOrderRefundCursor(raw string) (OrderRefundCursor, error) {
	parts := strings.SplitN(raw, "|", 2)
	if len(parts) != 2 {
		return OrderRefundCursor{}, fmt.Errorf("malformed cursor")
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return OrderRefundCursor{}, fmt.Errorf("malformed cursor timestamp: %w", err)
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return OrderRefundCursor{}, fmt.Errorf("malformed cursor id: %w", err)
	}
	return OrderRefundCursor{CreatedAt: ts, ID: id}, nil
}
