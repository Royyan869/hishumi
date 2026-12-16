//go:build integration

package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	negotiationApp "github.com/hishumi/backend/internal/commerce/negotiation/application"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationrepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	"github.com/hishumi/backend/pkg/db"
)

// ACCEPT-TURN AUTHORITY (P0).
//
// Acceptance is the counterparty's decision. The participant who made the
// last price change owns the current proposal and may not accept it. These
// proofs run the REAL NegotiationService against the real PostgreSQL fixture
// already used by the negotiation integration suite, so the guard is proven
// on the transaction path production uses — not only as a pure helper.

type acceptTurnFixture struct {
	t        *testing.T
	ctx      context.Context
	h        *negotiationLinkageTestHarness
	repo     negotiationrepo.Repository
	buyerID  uuid.UUID
	sellerID uuid.UUID
	saleID   uuid.UUID
	roomID   uuid.UUID
}

func newAcceptTurnFixture(t *testing.T) (*acceptTurnFixture, func()) {
	t.Helper()
	ctx := context.Background()
	h, cleanup := setupNegotiationLinkageHarness(t)

	buyerID := insertLinkageTestUser(t, ctx, h.tdb)
	sellerID := insertLinkageTestUser(t, ctx, h.tdb)

	var saleID, roomID uuid.UUID
	err := h.tdb.WithTx(ctx, func(tx db.Tx) error {
		saleID = insertLinkageTestForSale(t, ctx, tx, h.forSaleRepo, sellerID)
		roomID = insertLinkageTestDirectRoom(t, ctx, tx, buyerID, sellerID)
		return nil
	})
	if err != nil {
		cleanup()
		t.Fatalf("accept-turn fixture setup failed: %v", err)
	}

	return &acceptTurnFixture{
		t:        t,
		ctx:      ctx,
		h:        h,
		repo:     negotiationImpl.NewNegotiationRepository(),
		buyerID:  buyerID,
		sellerID: sellerID,
		saleID:   saleID,
		roomID:   roomID,
	}, cleanup
}

func (f *acceptTurnFixture) start(price int64) *negotiationEntity.NegotiationSession {
	f.t.Helper()
	session, err := f.h.svc.StartNegotiation(f.ctx, negotiationApp.StartNegotiationRequest{
		ResourceType:           negotiationEntity.NegotiationResourceForSale,
		ForSaleID:              f.saleID,
		BuyerID:                f.buyerID,
		InitialPrice:           price,
		RoomID:                 f.roomID,
		RoomOtherParticipantID: f.sellerID,
	})
	if err != nil {
		f.t.Fatalf("StartNegotiation failed: %v", err)
	}
	return session
}

func (f *acceptTurnFixture) counter(
	sessionID uuid.UUID,
	actorID uuid.UUID,
	price int64,
) *negotiationEntity.NegotiationSession {
	f.t.Helper()
	session, err := f.h.svc.SendCounterOffer(f.ctx, negotiationApp.SendCounterOfferRequest{
		SessionID: sessionID,
		RoomID:    f.roomID,
		SenderID:  actorID,
		Price:     price,
	})
	if err != nil {
		f.t.Fatalf("SendCounterOffer failed: %v", err)
	}
	return session
}

func (f *acceptTurnFixture) accept(
	sessionID uuid.UUID,
	actorID uuid.UUID,
) (*negotiationEntity.NegotiationSession, error) {
	f.t.Helper()
	return f.h.svc.AcceptNegotiation(f.ctx, negotiationApp.AcceptNegotiationRequest{
		SessionID: sessionID,
		RoomID:    f.roomID,
		ActorID:   actorID,
	})
}

func (f *acceptTurnFixture) load(sessionID uuid.UUID) *negotiationEntity.NegotiationSession {
	f.t.Helper()
	var session *negotiationEntity.NegotiationSession
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var loadErr error
		session, loadErr = f.repo.GetSession(f.ctx, tx, sessionID)
		return loadErr
	})
	if err != nil {
		f.t.Fatalf("load negotiation session failed: %v", err)
	}
	return session
}

func (f *acceptTurnFixture) priceHistoryCount(sessionID uuid.UUID) int {
	f.t.Helper()
	var count int
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		return tx.QueryRow(f.ctx, `
			SELECT COUNT(*)
			FROM negotiation_price_history
			WHERE session_id = $1
		`, sessionID).Scan(&count)
	})
	if err != nil {
		f.t.Fatalf("count price history failed: %v", err)
	}
	return count
}

func (f *acceptTurnFixture) acceptedOutboxCount(sessionID uuid.UUID) int {
	f.t.Helper()
	var count int
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		return tx.QueryRow(f.ctx, `
			SELECT COUNT(*)
			FROM outbox
			WHERE event_type = 'negotiation.accepted'
			  AND aggregate_id = $1
		`, sessionID).Scan(&count)
	})
	if err != nil {
		f.t.Fatalf("count accepted outbox events failed: %v", err)
	}
	return count
}

func assertAcceptedDeal(
	t *testing.T,
	session *negotiationEntity.NegotiationSession,
	wantPrice int64,
) {
	t.Helper()
	if session.Status != negotiationEntity.NegotiationStatusAccepted {
		t.Fatalf("status = %s, want accepted", session.Status)
	}
	if session.AcceptedPrice == nil {
		t.Fatal("accepted_price is nil after a legal acceptance")
	}
	if *session.AcceptedPrice != wantPrice {
		t.Fatalf("accepted_price = %d, want %d", *session.AcceptedPrice, wantPrice)
	}
	if session.AcceptedAt == nil {
		t.Fatal("accepted_at is nil after a legal acceptance")
	}
	if session.ExpiresAt == nil {
		t.Fatal("expires_at is nil after a legal acceptance")
	}
	remaining := time.Until(*session.ExpiresAt)
	if remaining < 23*time.Hour || remaining > 25*time.Hour {
		t.Fatalf("deal expiry remaining = %v, want about 24h", remaining)
	}
}

func assertRejectedStateUnchanged(
	t *testing.T,
	before *negotiationEntity.NegotiationSession,
	after *negotiationEntity.NegotiationSession,
) {
	t.Helper()
	if after.Status != before.Status {
		t.Fatalf("status changed on rejected accept: %s -> %s", before.Status, after.Status)
	}
	if after.Status != negotiationEntity.NegotiationStatusActive {
		t.Fatalf("status = %s, want active", after.Status)
	}
	if !optionalInt64Equal(before.CurrentPrice, after.CurrentPrice) {
		t.Fatalf("current_price changed on rejected accept: %v -> %v", before.CurrentPrice, after.CurrentPrice)
	}
	if !optionalInt64Equal(before.AcceptedPrice, after.AcceptedPrice) {
		t.Fatalf("accepted_price changed on rejected accept: %v -> %v", before.AcceptedPrice, after.AcceptedPrice)
	}
	if after.AcceptedPrice != nil {
		t.Fatalf("accepted_price = %d after rejected accept, want nil", *after.AcceptedPrice)
	}
	if !optionalTimeEqual(before.ExpiresAt, after.ExpiresAt) {
		t.Fatalf("expires_at changed on rejected accept: %v -> %v", before.ExpiresAt, after.ExpiresAt)
	}
	if before.ProposalSequence != after.ProposalSequence {
		t.Fatalf("proposal_sequence changed on rejected accept: %d -> %d", before.ProposalSequence, after.ProposalSequence)
	}
	if !optionalUUIDEqual(before.OrderID, after.OrderID) {
		t.Fatalf("order_id changed on rejected accept: %v -> %v", before.OrderID, after.OrderID)
	}
	if !before.UpdatedAt.Equal(after.UpdatedAt) {
		t.Fatalf("updated_at changed on rejected accept: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
}

func optionalInt64Equal(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func optionalTimeEqual(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func optionalUUIDEqual(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func assertNotYourTurn(t *testing.T, err error) {
	t.Helper()
	var turnErr *negotiationApp.ErrNotYourTurn
	if !errors.As(err, &turnErr) {
		t.Fatalf("expected *ErrNotYourTurn, got %T: %v", err, err)
	}
}

// TestAcceptNegotiation_RejectsBuyerAcceptingOwnInitialOffer proves scenario 1:
// buyer creates the initial offer, buyer cannot accept it.
func TestAcceptNegotiation_RejectsBuyerAcceptingOwnInitialOffer(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	before := f.load(session.ID)
	historyBefore := f.priceHistoryCount(session.ID)
	outboxBefore := f.acceptedOutboxCount(session.ID)

	_, err := f.accept(session.ID, f.buyerID)
	assertNotYourTurn(t, err)

	after := f.load(session.ID)
	assertRejectedStateUnchanged(t, before, after)
	if got := f.priceHistoryCount(session.ID); got != historyBefore {
		t.Fatalf("price_history rows = %d after rejected accept, want %d", got, historyBefore)
	}
	if got := f.acceptedOutboxCount(session.ID); got != outboxBefore {
		t.Fatalf("negotiation.accepted outbox events = %d after rejected accept, want %d", got, outboxBefore)
	}
}

// TestAcceptNegotiation_RejectsSellerAcceptingOwnCounterOffer proves scenario 3:
// seller counters, seller cannot accept their own counter.
func TestAcceptNegotiation_RejectsSellerAcceptingOwnCounterOffer(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	f.counter(session.ID, f.sellerID, 450000)
	before := f.load(session.ID)
	historyBefore := f.priceHistoryCount(session.ID)
	outboxBefore := f.acceptedOutboxCount(session.ID)

	_, err := f.accept(session.ID, f.sellerID)
	assertNotYourTurn(t, err)

	after := f.load(session.ID)
	assertRejectedStateUnchanged(t, before, after)
	if after.CurrentPrice == nil || *after.CurrentPrice != 450000 {
		t.Fatalf("current_price = %v after rejected accept, want 450000", after.CurrentPrice)
	}
	if got := f.priceHistoryCount(session.ID); got != historyBefore {
		t.Fatalf("price_history rows = %d after rejected accept, want %d", got, historyBefore)
	}
	if got := f.acceptedOutboxCount(session.ID); got != outboxBefore {
		t.Fatalf("negotiation.accepted outbox events = %d after rejected accept, want %d", got, outboxBefore)
	}
}

// TestAcceptNegotiation_SellerAcceptsBuyerInitialOffer proves scenario 2: the
// counterparty of the last proposal may accept, and the legal acceptance keeps
// the existing 24h deal contract.
func TestAcceptNegotiation_SellerAcceptsBuyerInitialOffer(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	accepted, err := f.accept(session.ID, f.sellerID)
	if err != nil {
		t.Fatalf("seller AcceptNegotiation failed: %v", err)
	}
	assertAcceptedDeal(t, accepted, 400000)

	persisted := f.load(session.ID)
	assertAcceptedDeal(t, persisted, 400000)
	if got := f.acceptedOutboxCount(session.ID); got != 1 {
		t.Fatalf("negotiation.accepted outbox events = %d, want 1", got)
	}
}

// TestAcceptNegotiation_BuyerAcceptsSellerCounterOffer proves scenario 4: after
// the seller counters, the buyer may accept the seller's proposal.
func TestAcceptNegotiation_BuyerAcceptsSellerCounterOffer(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	f.counter(session.ID, f.sellerID, 450000)

	accepted, err := f.accept(session.ID, f.buyerID)
	if err != nil {
		t.Fatalf("buyer AcceptNegotiation failed: %v", err)
	}
	assertAcceptedDeal(t, accepted, 450000)

	persisted := f.load(session.ID)
	assertAcceptedDeal(t, persisted, 450000)
	if got := f.acceptedOutboxCount(session.ID); got != 1 {
		t.Fatalf("negotiation.accepted outbox events = %d, want 1", got)
	}
}
