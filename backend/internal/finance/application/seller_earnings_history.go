package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	ledgerrepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
)

// Seller earnings history is a READ projection over the canonical ledger.
// It owns no formula: the amounts are the SELLER_PAYABLE movements already
// booked by RecordOrderRelease / RecordPartialRefundRelease / RecordRefundReversal.
//
// SELLER EARNINGS FINALITY (Owner decision, final): released earnings are
// FINAL — RecordRefundReversal with AfterRelease=true must never be invoked
// by production callers, so history rows only ever reflect pre-release
// movements plus releases.
var (
	// ErrSellerEarningNotFound means the order has no seller earnings movement
	// for this seller (not released yet, or not the seller's order).
	ErrSellerEarningNotFound = errors.New("seller earning not found")
)

// SellerEarningHistoryItem is the canonical seller-earnings history row.
type SellerEarningHistoryItem struct {
	OrderID         uuid.UUID
	OrderNumber     *string
	SourceType      string
	OrderStatus     string
	FinancialStatus string
	CreditedAt      int64
	NetAmount       int64

	// Detail breakdown (order snapshot + ledger commission retained).
	ProductPrice            int64
	DiscountAmount          int64
	DiscountedProductAmount int64
	ShippingTotal           int64
	SellerServiceFee        int64
	HasRefundAdjustment     bool
}

// SellerEarningsHistoryPage is a cursor-free offset page of seller earnings.
type SellerEarningsHistoryPage struct {
	Items      []SellerEarningHistoryItem
	NextOffset *int
}

// ListSellerEarningsHistory returns one row per order whose earnings were
// actually credited to SELLER_PAYABLE. Withdrawals are not earnings and are
// excluded by the ledger reference-type whitelist.
func (s *FinanceService) ListSellerEarningsHistory(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	limit int,
	offset int,
) (*SellerEarningsHistoryPage, error) {
	if sellerID == uuid.Nil {
		return nil, fmt.Errorf("ListSellerEarningsHistory: seller_id required")
	}
	if s.earningsHistoryRepo == nil {
		return nil, fmt.Errorf("ListSellerEarningsHistory: history reader not configured")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	// Fetch one extra row so "has more" is proven without a second COUNT.
	rows, err := s.earningsHistoryRepo.ListSellerEarningsByOrder(ctx, tx, sellerID, limit+1, offset)
	if err != nil {
		return nil, err
	}

	page := &SellerEarningsHistoryPage{
		Items: make([]SellerEarningHistoryItem, 0, limit),
	}
	for i, row := range rows {
		if i == limit {
			next := offset + limit
			page.NextOffset = &next
			break
		}
		page.Items = append(page.Items, mapSellerEarningHistoryItem(row))
	}
	return page, nil
}

// GetSellerEarningDetail returns the seller-facing detail for one order.
func (s *FinanceService) GetSellerEarningDetail(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	orderID uuid.UUID,
) (*SellerEarningHistoryItem, error) {
	if sellerID == uuid.Nil || orderID == uuid.Nil {
		return nil, fmt.Errorf("GetSellerEarningDetail: seller_id and order_id required")
	}
	if s.earningsHistoryRepo == nil {
		return nil, fmt.Errorf("GetSellerEarningDetail: history reader not configured")
	}

	row, err := s.earningsHistoryRepo.GetSellerEarningByOrder(ctx, tx, sellerID, orderID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, ErrSellerEarningNotFound
	}
	item := mapSellerEarningHistoryItem(*row)
	return &item, nil
}

func mapSellerEarningHistoryItem(row ledgerrepo.SellerEarningsHistoryRow) SellerEarningHistoryItem {
	productPrice := row.Subtotal
	discountedProductAmount := int64(0)
	discountAmount := int64(0)
	if row.BuyerFundedBaseAmount > 0 {
		discountedProductAmount = row.BuyerFundedBaseAmount - row.ShippingTotal
		if discountedProductAmount < 0 {
			discountedProductAmount = 0
		}
		discountAmount = productPrice - discountedProductAmount
		if discountAmount < 0 {
			discountAmount = 0
		}
	}

	return SellerEarningHistoryItem{
		OrderID:                 row.OrderID,
		OrderNumber:             row.OrderNumber,
		SourceType:              row.SourceType,
		OrderStatus:             row.OrderStatus,
		FinancialStatus:         sellerEarningFinancialStatus(row.NetAmount, row.HasRefundAdjustment),
		CreditedAt:              row.CreditedAt,
		NetAmount:               row.NetAmount,
		ProductPrice:            productPrice,
		DiscountAmount:          discountAmount,
		DiscountedProductAmount: discountedProductAmount,
		ShippingTotal:           row.ShippingTotal,
		SellerServiceFee:        row.ServiceFee,
		HasRefundAdjustment:     row.HasRefundAdjustment,
	}
}

func sellerEarningFinancialStatus(netAmount int64, hasRefundAdjustment bool) string {
	if netAmount <= 0 {
		return "refunded"
	}
	if hasRefundAdjustment {
		return "refund_adjusted"
	}
	return "released"
}
