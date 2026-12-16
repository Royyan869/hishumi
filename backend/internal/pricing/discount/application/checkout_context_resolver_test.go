package application

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forSaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	discountEntity "github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/money"
)

func activeSale(t *testing.T, sellerID uuid.UUID, price int64, stock int) *forSaleentity.ForSale {
	t.Helper()
	return &forSaleentity.ForSale{
		ID:                uuid.New(),
		ProductID:         uuid.New(),
		SellerID:          sellerID,
		PricePerUnit:      money.New(price),
		QuantityAvailable: stock,
		Status:            forSaleentity.ForSaleStatusActive,
	}
}

func TestResolveForSaleDiscountContextUsesProductPriceAndSeller(t *testing.T) {
	sellerID := uuid.New()
	sale := activeSale(t, sellerID, 125000, 5)

	ctx, err := resolveForSaleDiscountContext(sale, uuid.New(), 3)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ctx.SellerID != sellerID {
		t.Fatalf("seller = %s, want %s", ctx.SellerID, sellerID)
	}
	if ctx.UnitPrice != 125000 {
		t.Fatalf("unit price = %d, want 125000", ctx.UnitPrice)
	}
	if ctx.Quantity != 3 {
		t.Fatalf("quantity = %d, want 3", ctx.Quantity)
	}
	if ctx.Subtotal != 375000 {
		t.Fatalf("subtotal = %d, want 375000", ctx.Subtotal)
	}
	if ctx.SourceType != discountEntity.DiscountContextForSale {
		t.Fatalf("source type = %s, want for_sale", ctx.SourceType)
	}
}

func TestResolveForSaleDiscountContextRejectsUnbuyableState(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()

	tests := []struct {
		name string
		edit func(*forSaleentity.ForSale)
	}{
		{
			name: "inactive",
			edit: func(s *forSaleentity.ForSale) {
				s.Status = forSaleentity.ForSaleStatusWithdrawn
			},
		},
		{
			name: "insufficient stock",
			edit: func(s *forSaleentity.ForSale) {
				s.QuantityAvailable = 1
			},
		},
		{
			name: "self purchase",
			edit: func(s *forSaleentity.ForSale) {},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sale := activeSale(t, sellerID, 100000, 5)
			tc.edit(sale)
			requester := buyerID
			if tc.name == "self purchase" {
				requester = sellerID
			}
			_, err := resolveForSaleDiscountContext(sale, requester, 2)
			if err == nil {
				t.Fatal("expected context rejection")
			}
			var unavailable *DiscountContextUnavailableError
			if !errors.As(err, &unavailable) {
				t.Fatalf("error type = %T, want DiscountContextUnavailableError", err)
			}
		})
	}
}

func TestResolveAuctionDiscountContextBuyNowUsesBuyNowPrice(t *testing.T) {
	sellerID := uuid.New()
	buyNow := int64(500000)
	auction := &auctionentity.Auction{
		ID:          uuid.New(),
		ProductID:   uuid.New(),
		SellerID:    sellerID,
		Status:      auctionentity.StatusActive,
		BuyNowPrice: &buyNow,
	}

	ctx, err := resolveAuctionDiscountContext(auction, uuid.New(), time.Now())
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ctx.UnitPrice != buyNow {
		t.Fatalf("unit price = %d, want %d", ctx.UnitPrice, buyNow)
	}
	if ctx.Quantity != 1 || ctx.Subtotal != buyNow {
		t.Fatalf("quantity/subtotal = %d/%d, want 1/%d", ctx.Quantity, ctx.Subtotal, buyNow)
	}
	if ctx.SourceType != discountEntity.DiscountContextAuction {
		t.Fatalf("source type = %s, want auction", ctx.SourceType)
	}
}

func TestResolveAuctionDiscountContextBidWinRequiresWinnerAndWindow(t *testing.T) {
	sellerID := uuid.New()
	winnerID := uuid.New()
	winningBid := int64(700000)
	auction := &auctionentity.Auction{
		ID:              uuid.New(),
		ProductID:       uuid.New(),
		SellerID:        sellerID,
		Status:          auctionentity.StatusWaitingSettlement,
		CurrentBid:      &winningBid,
		CurrentWinnerID: &winnerID,
		EndAt:           time.Now().Add(-time.Hour),
	}

	ctx, err := resolveAuctionDiscountContext(auction, winnerID, time.Now())
	if err != nil {
		t.Fatalf("resolve winner: %v", err)
	}
	if ctx.UnitPrice != winningBid {
		t.Fatalf("unit price = %d, want %d", ctx.UnitPrice, winningBid)
	}

	if _, err := resolveAuctionDiscountContext(auction, uuid.New(), time.Now()); err == nil {
		t.Fatal("non-winner must be rejected")
	}

	expired := auction
	expired.EndAt = time.Now().Add(-25 * time.Hour)
	if _, err := resolveAuctionDiscountContext(expired, winnerID, time.Now()); err == nil {
		t.Fatal("passed settlement window must be rejected")
	}
}

func TestResolveAuctionDiscountContextRejectsSettledAuction(t *testing.T) {
	orderID := uuid.New()
	buyNow := int64(500000)
	auction := &auctionentity.Auction{
		ID:          uuid.New(),
		SellerID:    uuid.New(),
		Status:      auctionentity.StatusActive,
		BuyNowPrice: &buyNow,
		OrderID:     &orderID,
	}
	if _, err := resolveAuctionDiscountContext(auction, uuid.New(), time.Now()); err == nil {
		t.Fatal("already-settled auction must be rejected")
	}
}
