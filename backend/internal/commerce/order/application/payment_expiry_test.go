package application

import (
	"testing"
	"time"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/stretchr/testify/require"
)

func TestPaymentMethodClassForCode(t *testing.T) {
	tests := []struct {
		methodCode string
		want       string
	}{
		{methodCode: "bank_transfer", want: PaymentMethodVA},
		{methodCode: "convenience_store", want: PaymentMethodRetail},
		{methodCode: "qris", want: PaymentMethodInstant},
		{methodCode: "credit_card", want: PaymentMethodInstant},
		{methodCode: "dana", want: PaymentMethodInstant},
		{methodCode: "gopay", want: PaymentMethodInstant},
		{methodCode: "ovo", want: PaymentMethodInstant},
		{methodCode: "shopeepay", want: PaymentMethodInstant},
		{methodCode: "unknown_future_method", want: PaymentMethodDefault},
		{methodCode: "", want: PaymentMethodDefault},
	}

	for _, tt := range tests {
		t.Run(tt.methodCode, func(t *testing.T) {
			require.Equal(t, tt.want, PaymentMethodClassForCode(tt.methodCode))
		})
	}
}

func TestAuctionOrderPaymentExpiry(t *testing.T) {
	t.Run("buy_now_uses_the_bound_method_class", func(t *testing.T) {
		before := time.Now()
		got := auctionOrderPaymentExpiry(
			CreateFromAuctionInput{AuctionSettlementType: orderentity.AuctionSettlementBuyNow},
			&PricingSnapshot{PaymentMethod: PaymentMethodVA},
		)
		require.WithinDuration(t, before.Add(time.Hour), got, 2*time.Second)
	})

	t.Run("bid_win_keeps_the_auction_owned_window", func(t *testing.T) {
		anchor := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
		got := auctionOrderPaymentExpiry(
			CreateFromAuctionInput{
				AuctionSettlementType: orderentity.AuctionSettlementBidWin,
				ShippingResolvedAt:    anchor,
			},
			&PricingSnapshot{PaymentMethod: PaymentMethodVA},
		)
		require.Equal(t, anchor.Add(24*time.Hour), got)
	})
}

func TestCalculatePaymentExpiry_Classes(t *testing.T) {
	base := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		paymentClass string
		want         time.Duration
	}{
		{paymentClass: PaymentMethodInstant, want: 15 * time.Minute},
		{paymentClass: PaymentMethodVA, want: time.Hour},
		{paymentClass: PaymentMethodRetail, want: 6 * time.Hour},
		{paymentClass: PaymentMethodDefault, want: 30 * time.Minute},
		{paymentClass: "unrecognized", want: 30 * time.Minute},
	}

	for _, tt := range tests {
		t.Run(tt.paymentClass, func(t *testing.T) {
			require.Equal(t, base.Add(tt.want), calculatePaymentExpiry(tt.paymentClass, base))
		})
	}
}
