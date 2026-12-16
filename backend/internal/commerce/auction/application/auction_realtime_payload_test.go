package application

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
)

func TestAuctionRealtimePayloads_CarryServerResolvedTransitionAndAudience(t *testing.T) {
	auctionID := uuid.New()
	sellerID := uuid.New()
	previousLeaderID := uuid.New()
	currentLeaderID := uuid.New()
	productID := uuid.New()
	bidID := uuid.New()
	amount := int64(150000)

	auction := &entity.Auction{
		ID:              auctionID,
		SellerID:        sellerID,
		ProductID:       productID,
		Status:          entity.StatusActive,
		StartPrice:      100000,
		CurrentBid:      &amount,
		CurrentWinnerID: &currentLeaderID,
		EndAt:           time.Now().Add(time.Hour),
	}
	bid := &entity.AuctionBid{
		ID:        bidID,
		AuctionID: auctionID,
		BidderID:  currentLeaderID,
		Amount:    amount,
	}

	decode := func(raw []byte) map[string]any {
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		return out
	}

	placed := decode(buildAuctionBidPayload(bid, &previousLeaderID))
	if placed["previous_winner_id"] != previousLeaderID.String() {
		t.Fatalf("placed previous_winner_id = %v, want %s", placed["previous_winner_id"], previousLeaderID)
	}

	updated := decode(buildAuctionBidUpdatedPayload(auction, []uuid.UUID{previousLeaderID, currentLeaderID}))
	if updated["seller_id"] != sellerID.String() {
		t.Fatalf("updated seller_id = %v, want %s", updated["seller_id"], sellerID)
	}
	if updated["current_winner"] != currentLeaderID.String() {
		t.Fatalf("updated current_winner = %v, want %s", updated["current_winner"], currentLeaderID)
	}
	audience, ok := updated["audience_user_ids"].([]any)
	if !ok || len(audience) != 2 ||
		audience[0] != previousLeaderID.String() ||
		audience[1] != currentLeaderID.String() {
		t.Fatalf("updated audience = %v, want [%s %s]", updated["audience_user_ids"], previousLeaderID, currentLeaderID)
	}

	extended := decode(buildAuctionExtendedPayload(auction, 5*time.Minute))
	if extended["auction_id"] != auctionID.String() {
		t.Fatalf("extended auction_id = %v, want %s", extended["auction_id"], auctionID)
	}
	if _, ok := extended["audience_user_ids"]; ok {
		t.Fatal("auction.extended is audit-only and must not carry realtime audience")
	}
	if _, ok := extended["seller_id"]; ok {
		t.Fatal("auction.extended is audit-only and must not carry realtime recipient fields")
	}

	ended := decode(buildAuctionEndPayload(auction, []uuid.UUID{currentLeaderID}))
	if ended["seller_id"] != sellerID.String() {
		t.Fatalf("end seller_id = %v, want %s", ended["seller_id"], sellerID)
	}
	if ended["current_winner"] != currentLeaderID.String() {
		t.Fatalf("end current_winner = %v, want %s", ended["current_winner"], currentLeaderID)
	}
	audience, ok = ended["audience_user_ids"].([]any)
	if !ok || len(audience) != 1 || audience[0] != currentLeaderID.String() {
		t.Fatalf("end audience = %v, want [%s]", ended["audience_user_ids"], currentLeaderID)
	}
}
