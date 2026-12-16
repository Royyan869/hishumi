package http

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
)

// decodeAuctionWire renders an auction through the canonical detail serializer
// and decodes it into a generic map.
func decodeAuctionWire(t *testing.T, auction *entity.Auction) map[string]interface{} {
	t.Helper()
	sellerCard := publiccard.SellerCard{
		Lifecycle: ptrString("active"),
		User:      publiccard.UserCard{ID: auction.SellerID, Username: "seller_user"},
	}
	sellerInfo := sellerdisplay.Info{
		Username:           "seller_user",
		AccountStatus:      "active",
		SubscriptionStatus: "active",
	}
	resp := auctionToDetailResponseWithSeller(auction, sellerCard, sellerInfo, nil, "", nil, nil)
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	return decoded
}

func newWireAuction(status entity.Status, method entity.SettlementMethod) *entity.Auction {
	return &entity.Auction{
		ID:               uuid.New(),
		SellerID:         uuid.New(),
		ProductID:        uuid.New(),
		StartPrice:       50000,
		BidIncrement:     5000,
		StartAt:          time.Now().UTC(),
		EndAt:            time.Now().UTC().Add(24 * time.Hour),
		Status:           status,
		SettlementMethod: method,
		CreatedAt:        time.Now().UTC(),
		UpdatedAt:        time.Now().UTC(),
	}
}

// TestAuctionWire_SettlementMethodDistinguishesOutcomes proves the public
// contract can tell a Buy Now sale apart from a bid-win and from an auction
// that ended without a sale.
func TestAuctionWire_SettlementMethodDistinguishesOutcomes(t *testing.T) {
	cases := []struct {
		name   string
		status entity.Status
		method entity.SettlementMethod
		want   interface{}
	}{
		{"buy_now_sold", entity.StatusEnded, entity.SettlementMethodBuyNow, "buy_now"},
		{"buy_now_pending", entity.StatusWaitingSettlement, entity.SettlementMethodBuyNow, "buy_now"},
		{"bid_win_sold", entity.StatusEnded, entity.SettlementMethodBidWin, "bid_win"},
		{"ended_without_sale", entity.StatusEnded, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decoded := decodeAuctionWire(t, newWireAuction(tc.status, tc.method))
			if decoded["settlement_method"] != tc.want {
				t.Fatalf("settlement_method = %#v, want %#v", decoded["settlement_method"], tc.want)
			}
		})
	}
}

// TestAuctionWire_BuyNowDoesNotExposeBuyerUUID proves a Buy Now outcome never
// emits a buyer UUID (a buyer is not a public bidder identity).
func TestAuctionWire_BuyNowDoesNotExposeBuyerUUID(t *testing.T) {
	decoded := decodeAuctionWire(t, newWireAuction(entity.StatusEnded, entity.SettlementMethodBuyNow))
	if decoded["current_winner_id"] != nil {
		t.Fatalf("current_winner_id = %#v, want null for a Buy Now sale", decoded["current_winner_id"])
	}
}
