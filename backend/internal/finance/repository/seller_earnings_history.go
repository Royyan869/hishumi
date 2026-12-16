package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// SellerEarningsHistoryRow is one order-level movement of the seller's
// SELLER_PAYABLE earnings account, joined with the immutable order snapshot
// needed to explain it.
//
// The row is deliberately order-scoped: ledger_transactions may contain several
// earnings movements for the same order (order_release, partial_refund_release,
// and — for historical rows only — refund_reversal; SELLER EARNINGS FINALITY
// forbids new post-release reversals), and the seller history must never show
// the same order twice.
type SellerEarningsHistoryRow struct {
	OrderID     uuid.UUID
	OrderNumber *string
	SourceType  string
	OrderStatus string

	// CreditedAt is the first SELLER_PAYABLE credit for this order (the moment
	// the order's earnings were recognised). Zero when a defensive debit-only
	// history exists.
	CreditedAt int64

	// NetAmount is the sum of SELLER_PAYABLE earnings credits minus
	// refund_reversal debits for this order (historical rows only: SELLER
	// EARNINGS FINALITY forbids new post-release reversals).
	// Withdrawal movements are never included.
	NetAmount int64

	// ServiceFee is the net commission retained by PLATFORM_REVENUE for this
	// order. It is the seller-side service fee, not the buyer payment fee.
	ServiceFee int64

	HasRefundAdjustment bool

	Subtotal              int64
	ShippingTotal         int64
	BuyerFundedBaseAmount int64
}

// SellerEarningsHistoryRepository is the read surface for the seller earnings
// history. It is separate from LedgerRepository so existing ledger fakes do not
// need to grow a read method they never exercise.
type SellerEarningsHistoryRepository interface {
	// ListSellerEarningsByOrder returns one row per order that has a
	// SELLER_PAYABLE earnings movement, newest credited order first.
	ListSellerEarningsByOrder(
		ctx context.Context,
		tx db.Tx,
		sellerID uuid.UUID,
		limit int,
		offset int,
	) ([]SellerEarningsHistoryRow, error)

	// GetSellerEarningByOrder returns one order row owned by sellerID.
	// It returns nil, nil when the order has no seller earnings movement.
	GetSellerEarningByOrder(
		ctx context.Context,
		tx db.Tx,
		sellerID uuid.UUID,
		orderID uuid.UUID,
	) (*SellerEarningsHistoryRow, error)
}
