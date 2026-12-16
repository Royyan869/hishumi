package entity

// AuctionSettlementType represents how an auction order was settled.
//
// BUSINESS RULE (Owner canonical 2026-06-16):
// - buy_now: Fixed-price checkout path, eligible for promo discounts
// - bid_win: Competitive bidding path, eligible for promo discounts
type AuctionSettlementType string

const (
	// AuctionSettlementBuyNow indicates the auction was settled via Buy Now option.
	// Treated as fixed-price checkout.
	AuctionSettlementBuyNow AuctionSettlementType = "buy_now"

	// AuctionSettlementBidWin indicates the auction was settled via the winner completing checkout.
	// Treated as competitive final price.
	AuctionSettlementBidWin AuctionSettlementType = "bid_win"
)

// IsValid checks if the auction settlement type is valid.
func (a AuctionSettlementType) IsValid() bool {
	switch a {
	case AuctionSettlementBuyNow, AuctionSettlementBidWin:
		return true
	default:
		return false
	}
}

// String returns the string representation of the auction settlement type.
func (a AuctionSettlementType) String() string {
	return string(a)
}
