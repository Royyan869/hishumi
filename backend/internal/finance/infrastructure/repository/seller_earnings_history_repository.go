package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerrepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
)

// sellerEarningsHistoryQuery is the ONE read shape for seller earnings history.
//
// Order-level grouping is the double-count guard: a ledger transaction is
// counted once per order even when the order has several earnings movements
// (full release, partial refund release, and — for historical rows only —
// pre-policy refund reversal). SELLER EARNINGS FINALITY (Owner decision,
// final) forbids new post-release reversals.
//
// seller_moves only reads the seller's SELLER_PAYABLE account, so withdrawal
// movements (which also touch SELLER_PAYABLE) are excluded by the reference-type
// whitelist. fee_moves only reads PLATFORM_REVENUE, so the buyer payment fee
// (payment_fee_revenue) is never misreported as a seller deduction.
const sellerEarningsHistoryQuery = `
WITH seller_moves AS (
    SELECT
        lt.order_id,
        SUM(CASE WHEN le.entry_type = 'credit' THEN le.amount ELSE -le.amount END) AS net_amount,
        MIN(CASE WHEN le.entry_type = 'credit' THEN lt.created_at END) AS credited_at,
        BOOL_OR(lt.reference_type IN ('partial_refund_release', 'refund_reversal')) AS has_refund_adjustment
    FROM ledger_entries le
    JOIN ledger_transactions lt ON lt.id = le.transaction_id
    JOIN financial_accounts fa ON fa.id = le.account_id
    WHERE fa.account_type = $1
      AND fa.user_id = $2
      AND lt.reference_type = ANY($3::text[])
      AND lt.order_id IS NOT NULL
    GROUP BY lt.order_id
),
fee_moves AS (
    SELECT
        lt.order_id,
        SUM(CASE WHEN le.entry_type = 'credit' THEN le.amount ELSE -le.amount END) AS service_fee
    FROM ledger_entries le
    JOIN ledger_transactions lt ON lt.id = le.transaction_id
    JOIN financial_accounts fa ON fa.id = le.account_id
    WHERE fa.account_type = $4
      AND lt.reference_type = ANY($3::text[])
      AND lt.order_id IS NOT NULL
    GROUP BY lt.order_id
)
SELECT
    sm.order_id,
    o.order_number,
    o.source_type::text,
    o.status::text,
    COALESCE(sm.credited_at, 0),
    COALESCE(sm.net_amount, 0),
    COALESCE(fm.service_fee, 0),
    COALESCE(sm.has_refund_adjustment, false),
    o.subtotal,
    o.shipping_total,
    o.buyer_funded_base_amount
FROM seller_moves sm
JOIN orders o ON o.id = sm.order_id
LEFT JOIN fee_moves fm ON fm.order_id = sm.order_id
WHERE o.seller_id = $2
  AND ($5::uuid IS NULL OR o.id = $5)
ORDER BY COALESCE(sm.credited_at, 0) DESC, sm.order_id DESC
LIMIT $6 OFFSET $7
`

func sellerEarningsReferenceTypes() []string {
	types := append(
		finance.SellerPayableEarningsCreditReferenceTypes(),
		finance.SellerPayableEarningsDebitReferenceTypes()...,
	)
	return types
}

// ListSellerEarningsByOrder returns one row per order with a seller earnings
// movement, newest credited order first.
func (r *LedgerRepository) ListSellerEarningsByOrder(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	limit int,
	offset int,
) ([]ledgerrepo.SellerEarningsHistoryRow, error) {
	if sellerID == uuid.Nil {
		return nil, fmt.Errorf("list seller earnings: seller_id required")
	}
	if limit <= 0 {
		return nil, fmt.Errorf("list seller earnings: limit must be positive")
	}
	if offset < 0 {
		return nil, fmt.Errorf("list seller earnings: offset must not be negative")
	}

	rows, err := tx.Query(ctx, sellerEarningsHistoryQuery,
		finance.AccountSellerPayable,
		sellerID,
		sellerEarningsReferenceTypes(),
		finance.AccountPlatformRevenue,
		nil,
		limit,
		offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list seller earnings: query failed: %w", err)
	}
	defer rows.Close()

	out := make([]ledgerrepo.SellerEarningsHistoryRow, 0, limit)
	for rows.Next() {
		row, err := scanSellerEarningsHistoryRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list seller earnings: iterate failed: %w", err)
	}
	return out, nil
}

// GetSellerEarningByOrder returns one order row, or nil when the order has no
// seller earnings movement or does not belong to the seller.
func (r *LedgerRepository) GetSellerEarningByOrder(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	orderID uuid.UUID,
) (*ledgerrepo.SellerEarningsHistoryRow, error) {
	if sellerID == uuid.Nil {
		return nil, fmt.Errorf("get seller earning: seller_id required")
	}
	if orderID == uuid.Nil {
		return nil, fmt.Errorf("get seller earning: order_id required")
	}

	rows, err := tx.Query(ctx, sellerEarningsHistoryQuery,
		finance.AccountSellerPayable,
		sellerID,
		sellerEarningsReferenceTypes(),
		finance.AccountPlatformRevenue,
		&orderID,
		1,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("get seller earning: query failed: %w", err)
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("get seller earning: iterate failed: %w", err)
		}
		return nil, nil
	}

	row, err := scanSellerEarningsHistoryRow(rows)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func scanSellerEarningsHistoryRow(rows interface {
	Scan(dest ...any) error
}) (ledgerrepo.SellerEarningsHistoryRow, error) {
	var row ledgerrepo.SellerEarningsHistoryRow
	err := rows.Scan(
		&row.OrderID,
		&row.OrderNumber,
		&row.SourceType,
		&row.OrderStatus,
		&row.CreditedAt,
		&row.NetAmount,
		&row.ServiceFee,
		&row.HasRefundAdjustment,
		&row.Subtotal,
		&row.ShippingTotal,
		&row.BuyerFundedBaseAmount,
	)
	if err != nil {
		return ledgerrepo.SellerEarningsHistoryRow{}, fmt.Errorf("scan seller earnings row: %w", err)
	}
	return row, nil
}
