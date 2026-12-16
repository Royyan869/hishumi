package realtime

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

func auctionConn(userID uuid.UUID) *Connection {
	return &Connection{
		ID:     uuid.NewString(),
		UserID: userID,
		Send:   make(chan []byte, 4),
		Rooms:  make(map[uuid.UUID]struct{}),
	}
}

func auctionPayload(t *testing.T, values map[string]any) []byte {
	t.Helper()
	payload, err := json.Marshal(values)
	if err != nil {
		t.Fatalf("marshal auction payload: %v", err)
	}
	return payload
}

func TestDispatcher_AuctionBidUpdated_TargetsSellerAndEveryParticipant(t *testing.T) {
	hub := NewHub(zap.NewNop())
	auctionID := uuid.New()
	sellerID := uuid.New()
	rankOneID := uuid.New()
	rankTwoID := uuid.New()
	rankThreeID := uuid.New()
	unrelatedID := uuid.New()

	sellerConn := auctionConn(sellerID)
	rankOneConn := auctionConn(rankOneID)
	rankTwoConn := auctionConn(rankTwoID)
	rankThreeConn := auctionConn(rankThreeID)
	unrelatedConn := auctionConn(unrelatedID)
	hub.Register(sellerConn)
	hub.Register(rankOneConn)
	hub.Register(rankTwoConn)
	hub.Register(rankThreeConn)
	hub.Register(unrelatedConn)

	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	eventID := uuid.New()
	payload := auctionPayload(t, map[string]any{
		"auction_id":     auctionID.String(),
		"seller_id":      sellerID.String(),
		"status":         "active",
		"current_bid":    int64(150000),
		"current_winner": rankOneID.String(),
		// Seller and rankOne are intentionally duplicated: recipient dedupe must
		// still deliver exactly one frame per user.
		"audience_user_ids": []string{
			sellerID.String(),
			rankOneID.String(),
			rankOneID.String(),
			rankTwoID.String(),
			rankThreeID.String(),
		},
	})

	if err := dispatcher.Dispatch(context.Background(), eventID, EventTypeAuctionBidUpdated, payload); err != nil {
		t.Fatalf("dispatch auction.bid.updated: %v", err)
	}

	for name, conn := range map[string]*Connection{
		"seller":     sellerConn,
		"rank one":   rankOneConn,
		"rank two":   rankTwoConn,
		"rank three": rankThreeConn,
	} {
		var env WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &env); err != nil {
			t.Fatalf("%s frame decode: %v", name, err)
		}
		if env.ID != eventID.String() || env.Type != EventTypeAuctionBidUpdated {
			t.Fatalf("%s frame = %+v, want stable auction.bid.updated event", name, env)
		}
		if env.Data["auction_id"] != auctionID.String() {
			t.Fatalf("%s auction_id = %v, want %s", name, env.Data["auction_id"], auctionID)
		}
		for _, leaked := range []string{
			"seller_id", "current_winner", "audience_user_ids", "current_bid",
		} {
			if _, ok := env.Data[leaked]; ok {
				t.Fatalf("%s frame must not expose %s", name, leaked)
			}
		}
	}

	for _, conn := range map[string]*Connection{
		"seller":     sellerConn,
		"rank one":   rankOneConn,
		"rank two":   rankTwoConn,
		"rank three": rankThreeConn,
	} {
		assertNoEnvelope(t, conn.Send)
	}
	assertNoEnvelope(t, unrelatedConn.Send)
}

func TestDispatcher_AuctionEnd_TargetsSellerAndAllBidders(t *testing.T) {
	for _, eventType := range []string{EventTypeAuctionEnded, EventTypeAuctionWaitingSettlement} {
		t.Run(eventType, func(t *testing.T) {
			hub := NewHub(zap.NewNop())
			auctionID := uuid.New()
			sellerID := uuid.New()
			winnerID := uuid.New()
			loserID := uuid.New()
			unrelatedID := uuid.New()

			sellerConn := auctionConn(sellerID)
			winnerConn := auctionConn(winnerID)
			loserConn := auctionConn(loserID)
			unrelatedConn := auctionConn(unrelatedID)
			hub.Register(sellerConn)
			hub.Register(winnerConn)
			hub.Register(loserConn)
			hub.Register(unrelatedConn)

			dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
			eventID := uuid.New()
			payload := auctionPayload(t, map[string]any{
				"auction_id":        auctionID.String(),
				"seller_id":         sellerID.String(),
				"status":            "waiting_settlement",
				"current_winner":    winnerID.String(),
				"audience_user_ids": []string{winnerID.String(), loserID.String()},
			})

			if err := dispatcher.Dispatch(context.Background(), eventID, eventType, payload); err != nil {
				t.Fatalf("dispatch %s: %v", eventType, err)
			}

			for name, conn := range map[string]*Connection{
				"seller": sellerConn,
				"winner": winnerConn,
				"loser":  loserConn,
			} {
				var env WSEnvelope
				if err := json.Unmarshal(<-conn.Send, &env); err != nil {
					t.Fatalf("%s frame decode: %v", name, err)
				}
				if env.ID != eventID.String() || env.Type != eventType {
					t.Fatalf("%s frame = %+v, want %s", name, env, eventType)
				}
				for _, leaked := range []string{"current_winner", "audience_user_ids", "status"} {
					if _, ok := env.Data[leaked]; ok {
						t.Fatalf("%s frame must not expose %s", name, leaked)
					}
				}
			}
			assertNoEnvelope(t, unrelatedConn.Send)
		})
	}
}

func TestDispatcher_AuctionEvent_MissingSellerFailsClosed(t *testing.T) {
	hub := NewHub(zap.NewNop())
	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	payload := auctionPayload(t, map[string]any{
		"auction_id": uuid.NewString(),
	})
	if err := dispatcher.Dispatch(context.Background(), uuid.New(), EventTypeAuctionBidUpdated, payload); err == nil {
		t.Fatal("auction event without seller must fail so the outbox retries")
	}
}

func TestDispatcher_AuctionEvent_MalformedPayloadFailsClosed(t *testing.T) {
	hub := NewHub(zap.NewNop())
	dispatcher := NewDispatcher(hub, testStatusChecker{}, zap.NewNop())
	if err := dispatcher.Dispatch(context.Background(), uuid.New(), EventTypeAuctionBidUpdated, []byte(`{`)); err == nil {
		t.Fatal("malformed auction payload must fail so the outbox retries")
	}
}
