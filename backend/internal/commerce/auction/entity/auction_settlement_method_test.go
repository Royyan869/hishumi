package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// newActiveAuctionForBuyNow builds an ACTIVE auction with a Buy Now price.
func newActiveAuctionForBuyNow(t *testing.T, buyNow int64, endAt time.Time) (*Auction, uuid.UUID) {
	t.Helper()
	sellerID := uuid.New()
	auction := NewScheduled(
		sellerID, uuid.New(),
		100000, 10000, &buyNow,
		endAt.Add(-1*time.Hour), endAt,
	)
	if err := auction.Activate(); err != nil {
		t.Fatalf("activate: %v", err)
	}
	return auction, sellerID
}

// TestBeginBuyNowCommitment_ReservesAndRecordsMethod proves Buy Now reserves an
// active auction (waiting_settlement) and records settlement_method = buy_now,
// WITHOUT recording the purchaser as a current winner (no public buyer UUID).
func TestBeginBuyNowCommitment_ReservesAndRecordsMethod(t *testing.T) {
	auction, _ := newActiveAuctionForBuyNow(t, 500000, time.Now().Add(time.Hour))

	if err := auction.BeginBuyNowCommitment(); err != nil {
		t.Fatalf("BeginBuyNowCommitment: %v", err)
	}
	if auction.Status != StatusWaitingSettlement {
		t.Fatalf("status = %s, want waiting_settlement", auction.Status)
	}
	if auction.SettlementMethod != SettlementMethodBuyNow {
		t.Fatalf("settlement_method = %q, want buy_now", auction.SettlementMethod)
	}
	if auction.CurrentWinnerID != nil {
		t.Fatalf("current_winner_id = %v, want nil (buyer must never be a public winner)", auction.CurrentWinnerID)
	}
}

// TestBeginBuyNowCommitment_ClearsPriorBidWinner proves a Buy Now purchase on
// an auction that already has a bidder clears the prior bid-winner, so the sale
// is never attributed to an earlier bidder.
func TestBeginBuyNowCommitment_ClearsPriorBidWinner(t *testing.T) {
	auction, sellerID := newActiveAuctionForBuyNow(t, 900000, time.Now().Add(time.Hour))

	priorBidder := uuid.New()
	if priorBidder == sellerID {
		priorBidder = uuid.New()
	}
	if err := auction.PlaceBid(priorBidder, 150000, time.Now()); err != nil {
		t.Fatalf("place bid: %v", err)
	}
	if auction.CurrentWinnerID == nil || *auction.CurrentWinnerID != priorBidder {
		t.Fatalf("precondition: winner should be prior bidder, got %v", auction.CurrentWinnerID)
	}

	if err := auction.BeginBuyNowCommitment(); err != nil {
		t.Fatalf("BeginBuyNowCommitment: %v", err)
	}
	if auction.CurrentWinnerID != nil {
		t.Fatalf("current_winner_id = %v, want nil (prior bidder must be cleared)", auction.CurrentWinnerID)
	}
	if auction.SettlementMethod != SettlementMethodBuyNow {
		t.Fatalf("settlement_method = %q, want buy_now", auction.SettlementMethod)
	}
	if auction.HasWinner() {
		t.Fatalf("HasWinner() = true, want false for a Buy Now reservation")
	}
}

// TestBeginBuyNowCommitment_RejectedWhenNotActive rejects a Buy Now commitment
// unless the auction is active.
func TestBeginBuyNowCommitment_RejectedWhenNotActive(t *testing.T) {
	auction, _ := newActiveAuctionForBuyNow(t, 500000, time.Now().Add(time.Hour))
	if err := auction.BeginBuyNowCommitment(); err != nil {
		t.Fatalf("BeginBuyNowCommitment: %v", err)
	}
	// Already waiting_settlement: a second commitment must fail.
	if err := auction.BeginBuyNowCommitment(); err == nil {
		t.Fatalf("second BeginBuyNowCommitment unexpectedly succeeded")
	}
}

// TestPlaceBid_RecordsBidWinMethod proves a winning bid records bid_win.
func TestPlaceBid_RecordsBidWinMethod(t *testing.T) {
	auction, sellerID := newActiveAuctionForBuyNow(t, 500000, time.Now().Add(time.Hour))
	bidder := uuid.New()
	if bidder == sellerID {
		bidder = uuid.New()
	}
	if err := auction.PlaceBid(bidder, 150000, time.Now()); err != nil {
		t.Fatalf("place bid: %v", err)
	}
	if auction.SettlementMethod != SettlementMethodBidWin {
		t.Fatalf("settlement_method = %q, want bid_win", auction.SettlementMethod)
	}
}

// TestSettle_PreservesBuyNowMethod proves payment success concludes a Buy Now
// reservation as a sale: waiting_settlement -> ended, method preserved, still no
// public winner UUID.
func TestSettle_PreservesBuyNowMethod(t *testing.T) {
	auction, _ := newActiveAuctionForBuyNow(t, 500000, time.Now().Add(time.Hour))
	if err := auction.BeginBuyNowCommitment(); err != nil {
		t.Fatalf("BeginBuyNowCommitment: %v", err)
	}
	if err := auction.Settle(); err != nil {
		t.Fatalf("Settle: %v", err)
	}
	if auction.Status != StatusEnded {
		t.Fatalf("status = %s, want ended", auction.Status)
	}
	if auction.SettlementMethod != SettlementMethodBuyNow {
		t.Fatalf("settlement_method = %q, want buy_now", auction.SettlementMethod)
	}
	if auction.CurrentWinnerID != nil {
		t.Fatalf("current_winner_id = %v, want nil", auction.CurrentWinnerID)
	}
}

// TestRescheduleAfterSettlementFailure_ClearsSettlementMethod proves a failed
// Buy Now returns the auction to the market with no stale outcome.
func TestRescheduleAfterSettlementFailure_ClearsSettlementMethod(t *testing.T) {
	auction, _ := newActiveAuctionForBuyNow(t, 500000, time.Now().Add(time.Hour))
	if err := auction.BeginBuyNowCommitment(); err != nil {
		t.Fatalf("BeginBuyNowCommitment: %v", err)
	}
	if err := auction.RescheduleAfterSettlementFailure(); err != nil {
		t.Fatalf("RescheduleAfterSettlementFailure: %v", err)
	}
	if auction.Status != StatusScheduled {
		t.Fatalf("status = %s, want scheduled", auction.Status)
	}
	if auction.SettlementMethod != "" {
		t.Fatalf("settlement_method = %q, want empty after release", auction.SettlementMethod)
	}
}

// TestCancel_ClearsSettlementMethod proves a cancelled auction carries no
// settled outcome.
func TestCancel_ClearsSettlementMethod(t *testing.T) {
	auction, _ := newActiveAuctionForBuyNow(t, 500000, time.Now().Add(time.Hour))
	if err := auction.BeginBuyNowCommitment(); err != nil {
		t.Fatalf("BeginBuyNowCommitment: %v", err)
	}
	if err := auction.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if auction.SettlementMethod != "" {
		t.Fatalf("settlement_method = %q, want empty after cancel", auction.SettlementMethod)
	}
}

// TestBuyNowReservation_DiscoveryVisibility proves a reserved (pending) Buy Now
// auction is hidden from public discovery, while a released run (scheduled)
// becomes discoverable again — the marketplace returns the item only under a
// valid condition.
func TestBuyNowReservation_DiscoveryVisibility(t *testing.T) {
	if StatusWaitingSettlement.IsPublicDiscoverable() {
		t.Fatalf("waiting_settlement must NOT be public-discoverable")
	}
	if !StatusScheduled.IsPublicDiscoverable() {
		t.Fatalf("scheduled must be public-discoverable")
	}
	if !StatusActive.IsPublicDiscoverable() {
		t.Fatalf("active must be public-discoverable")
	}
	if StatusEnded.IsPublicDiscoverable() {
		t.Fatalf("ended must NOT be public-discoverable")
	}
}

// TestPublicLifecycle_ReservedIsNotActive proves a reserved run
// (waiting_settlement) is NOT coarsened to the buyable "active" lifecycle, so a
// coarse card consumer never claims availability for an already-claimed item.
func TestPublicLifecycle_ReservedIsNotActive(t *testing.T) {
	if got := StatusWaitingSettlement.PublicLifecycle(); got != "unavailable" {
		t.Fatalf("waiting_settlement lifecycle = %q, want unavailable", got)
	}
	if got := StatusActive.PublicLifecycle(); got != "active" {
		t.Fatalf("active lifecycle = %q, want active", got)
	}
	if got := StatusEnded.PublicLifecycle(); got != "unavailable" {
		t.Fatalf("ended lifecycle = %q, want unavailable", got)
	}
}
