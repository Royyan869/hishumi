package application

import (
	"sync"
	"time"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
)

// happyPathAuctionObligationRepo is a test-only holder for the auction fixture.
// OrderCreationService no longer owns or mutates Auction state; the Auction
// domain owns that obligation.
type happyPathAuctionObligationRepo struct {
	auction *auctionentity.Auction
}

var happyPathAuctions sync.Map

func registerHappyPathAuction(svc *OrderCreationService, repo *happyPathAuctionObligationRepo) {
	happyPathAuctions.Store(svc, repo)
}

func happyPathAuction(svc *OrderCreationService) *auctionentity.Auction {
	v, ok := happyPathAuctions.Load(svc)
	if !ok {
		panic("happyPathAuction: service not registered")
	}
	return v.(*happyPathAuctionObligationRepo).auction
}

func happyPathAuctionFacts(auction *auctionentity.Auction, buyerID uuid.UUID, settlementType orderentity.AuctionSettlementType, effectivePrice int64) *AuctionCheckoutFacts {
	now := time.Now()
	return &AuctionCheckoutFacts{
		AuctionID:              auction.ID,
		ProductID:              auction.ProductID,
		BuyerID:                buyerID,
		SellerID:               auction.SellerID,
		SettlementType:         settlementType,
		EffectivePrice:         effectivePrice,
		ShippingResolvedAt:     &now,
		WinningBidRecordedAt:   &now,
		WinningBidProofPresent: settlementType == orderentity.AuctionSettlementBidWin,
	}
}
