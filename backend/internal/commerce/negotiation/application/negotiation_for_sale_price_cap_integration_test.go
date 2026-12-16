//go:build integration

package application_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	negotiationApp "github.com/hishumi/backend/internal/commerce/negotiation/application"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// FOR SALE PRICE CAP — the offer may never exceed the current For Sale price.
// These proofs run the real service against the real PostgreSQL fixture
// (same harness as the accept-turn suite) and cover all three mutation paths:
// initial offer, counteroffer, and acceptance of an existing proposal.

func (f *acceptTurnFixture) tryStart(price int64) (*negotiationEntity.NegotiationSession, error) {
	f.t.Helper()
	return f.h.svc.StartNegotiation(f.ctx, negotiationApp.StartNegotiationRequest{
		ResourceType:           negotiationEntity.NegotiationResourceForSale,
		ForSaleID:              f.saleID,
		BuyerID:                f.buyerID,
		InitialPrice:           price,
		RoomID:                 f.roomID,
		RoomOtherParticipantID: f.sellerID,
	})
}

func (f *acceptTurnFixture) updateForSalePrice(price int64) {
	f.t.Helper()
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		sale, loadErr := f.h.forSaleRepo.GetForUpdate(f.ctx, tx, f.saleID)
		if loadErr != nil {
			return loadErr
		}
		sale.PricePerUnit = money.New(price)
		return f.h.forSaleRepo.Update(f.ctx, tx, sale)
	})
	if err != nil {
		f.t.Fatalf("update for sale price failed: %v", err)
	}
}

func (f *acceptTurnFixture) sessionCount() int {
	f.t.Helper()
	var count int
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		return tx.QueryRow(f.ctx, `
			SELECT COUNT(*)
			FROM negotiation_sessions
			WHERE for_sale_id = $1
			  AND buyer_id = $2
		`, f.saleID, f.buyerID).Scan(&count)
	})
	if err != nil {
		f.t.Fatalf("count negotiation sessions failed: %v", err)
	}
	return count
}

func (f *acceptTurnFixture) messageSentOutboxCount(sessionID uuid.UUID) int {
	f.t.Helper()
	var count int
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		return tx.QueryRow(f.ctx, `
			SELECT COUNT(*)
			FROM outbox
			WHERE event_type = 'negotiation.message_sent'
			  AND aggregate_id = $1
		`, sessionID).Scan(&count)
	})
	if err != nil {
		f.t.Fatalf("count message_sent outbox events failed: %v", err)
	}
	return count
}

func assertOfferAboveForSale(
	t *testing.T,
	err error,
	wantForSalePrice int64,
) *negotiationApp.ErrOfferAboveForSale {
	t.Helper()
	var above *negotiationApp.ErrOfferAboveForSale
	if !errors.As(err, &above) {
		t.Fatalf("expected *ErrOfferAboveForSale, got %T: %v", err, err)
	}
	if above.ForSalePrice != wantForSalePrice {
		t.Fatalf("ForSalePrice = %d, want %d", above.ForSalePrice, wantForSalePrice)
	}
	return above
}

func TestStartNegotiation_ForSalePriceCap(t *testing.T) {
	cases := []struct {
		name    string
		offer   int64
		wantErr bool
	}{
		{name: "below for sale price is accepted", offer: 400000, wantErr: false},
		{name: "equal to for sale price is accepted", offer: 500000, wantErr: false},
		{name: "above for sale price is rejected", offer: 500001, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, cleanup := newAcceptTurnFixture(t)
			defer cleanup()

			session, err := f.tryStart(tc.offer)
			if tc.wantErr {
				above := assertOfferAboveForSale(t, err, 500000)
				if above.OfferPrice != tc.offer {
					t.Fatalf("OfferPrice = %d, want %d", above.OfferPrice, tc.offer)
				}
				if got := f.sessionCount(); got != 0 {
					t.Fatalf("negotiation sessions created = %d, want 0", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("StartNegotiation failed: %v", err)
			}

			persisted := f.load(session.ID)
			if persisted.Status != negotiationEntity.NegotiationStatusActive {
				t.Fatalf("status = %s, want active", persisted.Status)
			}
			if persisted.CurrentPrice == nil || *persisted.CurrentPrice != tc.offer {
				t.Fatalf("current_price = %v, want %d", persisted.CurrentPrice, tc.offer)
			}
			if got := f.sessionCount(); got != 1 {
				t.Fatalf("negotiation sessions created = %d, want 1", got)
			}
		})
	}
}

func TestSendCounterOffer_ForSalePriceCap(t *testing.T) {
	cases := []struct {
		name    string
		counter int64
		wantErr bool
	}{
		{name: "below for sale price is accepted", counter: 450000, wantErr: false},
		{name: "equal to for sale price is accepted", counter: 500000, wantErr: false},
		{name: "above for sale price is rejected", counter: 500001, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, cleanup := newAcceptTurnFixture(t)
			defer cleanup()

			session := f.start(400000)
			before := f.load(session.ID)
			historyBefore := f.priceHistoryCount(session.ID)
			messageBefore := f.messageSentOutboxCount(session.ID)

			countered, err := f.h.svc.SendCounterOffer(f.ctx, negotiationApp.SendCounterOfferRequest{
				SessionID: session.ID,
				RoomID:    f.roomID,
				SenderID:  f.sellerID,
				Price:     tc.counter,
			})
			if tc.wantErr {
				assertOfferAboveForSale(t, err, 500000)

				after := f.load(session.ID)
				assertRejectedStateUnchanged(t, before, after)
				if got := f.priceHistoryCount(session.ID); got != historyBefore {
					t.Fatalf("price_history rows = %d after rejected counter, want %d", got, historyBefore)
				}
				if got := f.messageSentOutboxCount(session.ID); got != messageBefore {
					t.Fatalf("message_sent outbox events = %d after rejected counter, want %d", got, messageBefore)
				}
				return
			}
			if err != nil {
				t.Fatalf("SendCounterOffer failed: %v", err)
			}
			if countered.CurrentPrice == nil || *countered.CurrentPrice != tc.counter {
				t.Fatalf("current_price = %v, want %d", countered.CurrentPrice, tc.counter)
			}
			persisted := f.load(session.ID)
			if persisted.CurrentPrice == nil || *persisted.CurrentPrice != tc.counter {
				t.Fatalf("persisted current_price = %v, want %d", persisted.CurrentPrice, tc.counter)
			}
			if got := f.messageSentOutboxCount(session.ID); got != 1 {
				t.Fatalf("message_sent outbox events = %d, want 1", got)
			}
		})
	}
}

func TestAcceptNegotiation_ForSalePriceCap(t *testing.T) {
	t.Run("acceptance at the listing boundary succeeds", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		f.counter(session.ID, f.sellerID, 500000)

		accepted, err := f.accept(session.ID, f.buyerID)
		if err != nil {
			t.Fatalf("AcceptNegotiation at listing boundary failed: %v", err)
		}
		assertAcceptedDeal(t, accepted, 500000)
	})

	t.Run("acceptance above the current listing price is rejected", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(450000)
		f.counter(session.ID, f.sellerID, 500000)

		before := f.load(session.ID)
		historyBefore := f.priceHistoryCount(session.ID)
		acceptedOutboxBefore := f.acceptedOutboxCount(session.ID)

		// The listing drops after the seller's proposal. Acceptance must use
		// the CURRENT locked for_sale price, not the price at proposal time.
		f.updateForSalePrice(400000)

		_, err := f.accept(session.ID, f.buyerID)
		assertOfferAboveForSale(t, err, 400000)

		after := f.load(session.ID)
		assertRejectedStateUnchanged(t, before, after)
		if got := f.priceHistoryCount(session.ID); got != historyBefore {
			t.Fatalf("price_history rows = %d after rejected accept, want %d", got, historyBefore)
		}
		if got := f.acceptedOutboxCount(session.ID); got != acceptedOutboxBefore {
			t.Fatalf("negotiation.accepted outbox events = %d after rejected accept, want %d", got, acceptedOutboxBefore)
		}
	})

	t.Run("accepted price survives a later listing change", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		f.counter(session.ID, f.sellerID, 450000)
		accepted, err := f.accept(session.ID, f.buyerID)
		if err != nil {
			t.Fatalf("AcceptNegotiation failed: %v", err)
		}
		assertAcceptedDeal(t, accepted, 450000)

		// Rule 6: a later listing change must not rewrite the agreed deal.
		f.updateForSalePrice(300000)

		persisted := f.load(session.ID)
		assertAcceptedDeal(t, persisted, 450000)
	})
}
