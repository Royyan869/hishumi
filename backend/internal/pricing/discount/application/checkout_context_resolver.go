// Package application owns discount validation and the authoritative checkout
// context used to resolve a promo code before shipping is known.
package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepoImpl "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forSaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	discountEntity "github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
)

// DiscountContextUnavailableError means the sale surface exists but cannot be
// used for this checkout (not active, out of stock, self-purchase, auction not
// eligible, or already settled). The delivery layer maps it to a safe business
// response instead of exposing the internal reason.
type DiscountContextUnavailableError struct {
	Reason string
}

func (e *DiscountContextUnavailableError) Error() string {
	return fmt.Sprintf("discount checkout context unavailable: %s", e.Reason)
}

// CheckoutContext is the authoritative product/seller/price context resolved by
// the backend for promo validation. The client never supplies seller or money.
type CheckoutContext struct {
	SourceType discountEntity.DiscountContextType
	SourceID   uuid.UUID
	ProductID  uuid.UUID
	SellerID   uuid.UUID
	UnitPrice  int64
	Quantity   int
	Subtotal   int64
}

// CheckoutContextResolver resolves the sale surface from the SAME commerce
// repositories the pricing token uses. It deliberately does NOT require an
// address or shipping option: promo eligibility is a product-price concern.
type CheckoutContextResolver struct {
	forSaleRepo forSalerepo.ForSaleRepository
	auctionRepo *auctionRepoImpl.AuctionRepository
}

func NewCheckoutContextResolver() *CheckoutContextResolver {
	return &CheckoutContextResolver{
		forSaleRepo: forSaleRepoImpl.NewForSaleRepository(),
		auctionRepo: auctionRepoImpl.NewAuctionRepository(),
	}
}

// Resolve resolves source_type + source_id into the seller, product, unit price,
// and product-only subtotal. Auction checkout quantity is authoritative 1.
func (r *CheckoutContextResolver) Resolve(
	ctx context.Context,
	tx db.Tx,
	requesterID uuid.UUID,
	sourceType string,
	sourceID uuid.UUID,
	quantity int,
	now time.Time,
) (*CheckoutContext, error) {
	switch sourceType {
	case string(discountEntity.DiscountContextForSale):
		if quantity <= 0 {
			return nil, &DiscountContextUnavailableError{Reason: "quantity must be positive"}
		}
		sale, err := r.forSaleRepo.GetByID(ctx, tx, sourceID)
		if err != nil || sale == nil {
			return nil, &DiscountContextUnavailableError{Reason: "for_sale not found"}
		}
		return resolveForSaleDiscountContext(sale, requesterID, quantity)
	case string(discountEntity.DiscountContextAuction):
		auction, err := r.auctionRepo.GetByID(ctx, tx, sourceID)
		if err != nil || auction == nil {
			return nil, &DiscountContextUnavailableError{Reason: "auction not found"}
		}
		return resolveAuctionDiscountContext(auction, requesterID, now)
	default:
		return nil, &DiscountContextUnavailableError{Reason: "unsupported source_type"}
	}
}

func resolveForSaleDiscountContext(
	sale *forSaleentity.ForSale,
	requesterID uuid.UUID,
	quantity int,
) (*CheckoutContext, error) {
	if sale.Status != forSaleentity.ForSaleStatusActive {
		return nil, &DiscountContextUnavailableError{Reason: "for_sale is not active"}
	}
	if sale.QuantityAvailable < quantity {
		return nil, &DiscountContextUnavailableError{Reason: "insufficient stock"}
	}
	if sale.SellerID == requesterID {
		return nil, &DiscountContextUnavailableError{Reason: "cannot purchase own for_sale"}
	}
	unitPrice := sale.PricePerUnit.Int64()
	return &CheckoutContext{
		SourceType: discountEntity.DiscountContextForSale,
		SourceID:   sale.ID,
		ProductID:  sale.ProductID,
		SellerID:   sale.SellerID,
		UnitPrice:  unitPrice,
		Quantity:   quantity,
		Subtotal:   unitPrice * int64(quantity),
	}, nil
}

// resolveAuctionDiscountContext mirrors the checkout eligibility of
// PricingTokenService.GenerateForAuction. The final authority for money remains
// the pricing token; this resolver only proves the same surface is buyable now.
func resolveAuctionDiscountContext(
	auction *auctionentity.Auction,
	requesterID uuid.UUID,
	now time.Time,
) (*CheckoutContext, error) {
	if auction.OrderID != nil {
		return nil, &DiscountContextUnavailableError{Reason: "auction already settled"}
	}

	var unitPrice int64
	switch {
	case auction.Status == auctionentity.StatusActive && auction.BuyNowPrice != nil:
		unitPrice = *auction.BuyNowPrice
	case (auction.Status == auctionentity.StatusEnded || auction.Status == auctionentity.StatusWaitingSettlement) && auction.HasWinner():
		if auction.WinnerID() == nil || *auction.WinnerID() != requesterID {
			return nil, &DiscountContextUnavailableError{Reason: "caller is not the auction winner"}
		}
		if auction.SettlementDeadlinePassed(now) {
			return nil, &DiscountContextUnavailableError{Reason: "auction settlement deadline passed"}
		}
		winningBid := auction.WinningBid()
		if winningBid == nil {
			return nil, &DiscountContextUnavailableError{Reason: "auction has no winning bid"}
		}
		unitPrice = *winningBid
	default:
		return nil, &DiscountContextUnavailableError{Reason: "auction is not eligible for checkout"}
	}

	if auction.SellerID == requesterID {
		return nil, &DiscountContextUnavailableError{Reason: "cannot purchase own auction"}
	}

	// Auction checkout is single-quantity in the canonical order flow.
	const quantity = 1
	return &CheckoutContext{
		SourceType: discountEntity.DiscountContextAuction,
		SourceID:   auction.ID,
		ProductID:  auction.ProductID,
		SellerID:   auction.SellerID,
		UnitPrice:  unitPrice,
		Quantity:   quantity,
		Subtotal:   unitPrice * int64(quantity),
	}, nil
}
