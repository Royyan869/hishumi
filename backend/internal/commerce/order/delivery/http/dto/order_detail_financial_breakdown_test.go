package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/require"
)

// financial-order fixture:
//
//	P  (Subtotal)          = 520_000
//	D  (discount)          =  20_000
//	PD (P − D)             = 500_000
//	S  (ShippingTotal)     =  25_000
//	base (PD + S)          = 525_000
//	C  (CommissionAmount)  =  25_000
//	F  (ServiceFeeAmount)  =   5_000
//	total (base + F)       = 530_000
//	net (base − C)         = 500_000
func financialBreakdownOrder() *entity.Order {
	return &entity.Order{
		ID:                    uuid.New(),
		BuyerID:               uuid.New(),
		SellerID:              uuid.New(),
		Status:                entity.StatusCompleted,
		Subtotal:              money.New(520_000),
		ShippingTotal:         money.New(25_000),
		CommissionPercent:     5,
		CommissionAmount:      money.New(25_000),
		ServiceFeeAmount:      money.New(5_000),
		BuyerFundedBaseAmount: money.New(525_000),
		TotalPayableAmount:    money.New(530_000),
		CreatedAt:             time.Now().Add(-time.Hour),
		UpdatedAt:             time.Now(),
	}
}

func buildFinancialDetail(order *entity.Order, callerID uuid.UUID) *OrderDetailResponse {
	return OrderToDetailResponseWithIdentity(
		order, callerID,
		"", "", "", "", "", "",
		nil, nil, false, nil, nil, nil, nil, nil,
	)
}

func TestOrderDetailFinancialBreakdown_SellerGetsFullDeductions(t *testing.T) {
	order := financialBreakdownOrder()
	resp := buildFinancialDetail(order, order.SellerID)

	require.Equal(t, int64(20_000), resp.DiscountAmount)
	require.Equal(t, int64(500_000), resp.DiscountedProductAmount)
	require.Equal(t, int64(5), resp.CommissionPercent)
	require.Equal(t, int64(25_000), resp.CommissionAmount)
	require.Equal(t, int64(500_000), resp.SellerNetAmount)
	require.Equal(t, int64(5_000), resp.ServiceFeeAmount)
	require.Equal(t, int64(530_000), resp.TotalPayableAmount)
	require.Equal(t, int64(525_000), resp.BuyerFundedBaseAmount)

	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"commission_amount":25000`)
	require.Contains(t, string(raw), `"seller_net_amount":500000`)
}

func TestOrderDetailFinancialBreakdown_BuyerNeverReceivesSellerDeductions(t *testing.T) {
	order := financialBreakdownOrder()
	resp := buildFinancialDetail(order, order.BuyerID)

	// Buyer still sees the buyer-side story, including the seller-funded
	// discount that reduces what they pay.
	require.Equal(t, int64(20_000), resp.DiscountAmount)
	require.Equal(t, int64(500_000), resp.DiscountedProductAmount)
	require.Equal(t, int64(5_000), resp.ServiceFeeAmount)
	require.Equal(t, int64(530_000), resp.TotalPayableAmount)

	// Seller deductions are withheld in the payload itself — not merely hidden
	// by the UI.
	require.Zero(t, resp.CommissionPercent)
	require.Zero(t, resp.CommissionAmount)
	require.Zero(t, resp.SellerNetAmount)

	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "commission_amount")
	require.NotContains(t, string(raw), "commission_percent")
	require.NotContains(t, string(raw), "seller_net_amount")
}

func TestOrderDetailFinancialBreakdown_NoDiscountKeepsZero(t *testing.T) {
	order := financialBreakdownOrder()
	order.Subtotal = money.New(500_000)
	order.BuyerFundedBaseAmount = money.New(525_000)

	resp := buildFinancialDetail(order, order.SellerID)

	require.Zero(t, resp.DiscountAmount)
	require.Equal(t, int64(500_000), resp.DiscountedProductAmount)
}
