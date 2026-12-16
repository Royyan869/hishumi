//go:build integration

package application_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	negotiationApp "github.com/hishumi/backend/internal/commerce/negotiation/application"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ROOM-SESSION BINDING (Step 5A).
//
// A mutation must be addressed through the room the session is bound to. These
// proofs deliberately make the actor a participant of BOTH the session and a
// second room, so the rejection can only come from the session-room binding —
// not from the existing participant check.

func (f *acceptTurnFixture) otherRoomWithSeller() uuid.UUID {
	f.t.Helper()
	otherUserID := insertLinkageTestUser(f.t, f.ctx, f.h.tdb)
	var roomID uuid.UUID
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		roomID = insertLinkageTestDirectRoom(f.t, f.ctx, tx, f.sellerID, otherUserID)
		return nil
	})
	if err != nil {
		f.t.Fatalf("create other room failed: %v", err)
	}
	return roomID
}

func (f *acceptTurnFixture) outboxCount(eventType string, sessionID uuid.UUID) int {
	f.t.Helper()
	var count int
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		return tx.QueryRow(f.ctx, `
			SELECT COUNT(*)
			FROM outbox
			WHERE event_type = $1
			  AND aggregate_id = $2
		`, eventType, sessionID).Scan(&count)
	})
	if err != nil {
		f.t.Fatalf("count %s outbox events failed: %v", eventType, err)
	}
	return count
}

func assertSessionRoomMismatch(
	t *testing.T,
	err error,
	wantRequestRoom uuid.UUID,
	wantSessionRoom uuid.UUID,
) {
	t.Helper()
	var mismatch *negotiationApp.ErrSessionRoomMismatch
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected *ErrSessionRoomMismatch, got %T: %v", err, err)
	}
	if mismatch.RequestRoomID != wantRequestRoom {
		t.Fatalf("RequestRoomID = %s, want %s", mismatch.RequestRoomID, wantRequestRoom)
	}
	if mismatch.SessionRoomID == nil || *mismatch.SessionRoomID != wantSessionRoom {
		t.Fatalf("SessionRoomID = %v, want %s", mismatch.SessionRoomID, wantSessionRoom)
	}
}

func assertSessionRoomMissing(
	t *testing.T,
	err error,
	wantRequestRoom uuid.UUID,
) {
	t.Helper()
	var mismatch *negotiationApp.ErrSessionRoomMismatch
	if !errors.As(err, &mismatch) {
		t.Fatalf("expected *ErrSessionRoomMismatch, got %T: %v", err, err)
	}
	if mismatch.RequestRoomID != wantRequestRoom {
		t.Fatalf("RequestRoomID = %s, want %s", mismatch.RequestRoomID, wantRequestRoom)
	}
	if mismatch.SessionRoomID != nil {
		t.Fatalf("SessionRoomID = %v, want nil", mismatch.SessionRoomID)
	}
}

func assertBindingRejectionStateUnchanged(
	t *testing.T,
	before *negotiationEntity.NegotiationSession,
	after *negotiationEntity.NegotiationSession,
) {
	t.Helper()
	if after.Status != before.Status {
		t.Fatalf("status changed on binding rejection: %s -> %s", before.Status, after.Status)
	}
	if !optionalInt64Equal(before.CurrentPrice, after.CurrentPrice) {
		t.Fatalf("current_price changed on binding rejection: %v -> %v", before.CurrentPrice, after.CurrentPrice)
	}
	if !optionalInt64Equal(before.AcceptedPrice, after.AcceptedPrice) {
		t.Fatalf("accepted_price changed on binding rejection: %v -> %v", before.AcceptedPrice, after.AcceptedPrice)
	}
	if !optionalTimeEqual(before.AcceptedAt, after.AcceptedAt) {
		t.Fatalf("accepted_at changed on binding rejection: %v -> %v", before.AcceptedAt, after.AcceptedAt)
	}
	if !optionalTimeEqual(before.ExpiresAt, after.ExpiresAt) {
		t.Fatalf("expires_at changed on binding rejection: %v -> %v", before.ExpiresAt, after.ExpiresAt)
	}
	if before.ProposalSequence != after.ProposalSequence {
		t.Fatalf("proposal_sequence changed on binding rejection: %d -> %d", before.ProposalSequence, after.ProposalSequence)
	}
	if !optionalUUIDEqual(before.OrderID, after.OrderID) {
		t.Fatalf("order_id changed on binding rejection: %v -> %v", before.OrderID, after.OrderID)
	}
	if !before.UpdatedAt.Equal(after.UpdatedAt) {
		t.Fatalf("updated_at changed on binding rejection: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
	if !optionalUUIDEqual(before.ChatRoomID, after.ChatRoomID) {
		t.Fatalf("chat_room_id changed on binding rejection: %v -> %v", before.ChatRoomID, after.ChatRoomID)
	}
}

func TestSendCounterOffer_RejectsMismatchedRoom(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	otherRoomID := f.otherRoomWithSeller()
	before := f.load(session.ID)
	historyBefore := f.priceHistoryCount(session.ID)
	messageBefore := f.outboxCount("negotiation.message_sent", session.ID)

	_, err := f.h.svc.SendCounterOffer(f.ctx, negotiationApp.SendCounterOfferRequest{
		SessionID: session.ID,
		RoomID:    otherRoomID,
		SenderID:  f.sellerID,
		Price:     450000,
	})
	assertSessionRoomMismatch(t, err, otherRoomID, f.roomID)

	after := f.load(session.ID)
	assertBindingRejectionStateUnchanged(t, before, after)
	if after.Status != negotiationEntity.NegotiationStatusActive {
		t.Fatalf("status = %s, want active", after.Status)
	}
	if got := f.priceHistoryCount(session.ID); got != historyBefore {
		t.Fatalf("price_history rows = %d after rejected counter, want %d", got, historyBefore)
	}
	if got := f.outboxCount("negotiation.message_sent", session.ID); got != messageBefore {
		t.Fatalf("negotiation.message_sent outbox events = %d after rejected counter, want %d", got, messageBefore)
	}
}

func TestAcceptNegotiation_RejectsMismatchedRoom(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	otherRoomID := f.otherRoomWithSeller()
	before := f.load(session.ID)
	historyBefore := f.priceHistoryCount(session.ID)
	acceptedOutboxBefore := f.outboxCount("negotiation.accepted", session.ID)

	_, err := f.h.svc.AcceptNegotiation(f.ctx, negotiationApp.AcceptNegotiationRequest{
		SessionID: session.ID,
		RoomID:    otherRoomID,
		ActorID:   f.sellerID,
	})
	assertSessionRoomMismatch(t, err, otherRoomID, f.roomID)

	after := f.load(session.ID)
	assertBindingRejectionStateUnchanged(t, before, after)
	if after.Status != negotiationEntity.NegotiationStatusActive {
		t.Fatalf("status = %s, want active", after.Status)
	}
	if after.AcceptedPrice != nil {
		t.Fatalf("accepted_price = %d after rejected accept, want nil", *after.AcceptedPrice)
	}
	if after.AcceptedAt != nil {
		t.Fatalf("accepted_at = %v after rejected accept, want nil", after.AcceptedAt)
	}
	if got := f.priceHistoryCount(session.ID); got != historyBefore {
		t.Fatalf("price_history rows = %d after rejected accept, want %d", got, historyBefore)
	}
	if got := f.outboxCount("negotiation.accepted", session.ID); got != acceptedOutboxBefore {
		t.Fatalf("negotiation.accepted outbox events = %d after rejected accept, want %d", got, acceptedOutboxBefore)
	}
}

func TestCancelNegotiation_RejectsMismatchedRoom(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	otherRoomID := f.otherRoomWithSeller()
	before := f.load(session.ID)
	historyBefore := f.priceHistoryCount(session.ID)
	cancelledOutboxBefore := f.outboxCount("negotiation.cancelled", session.ID)

	_, err := f.h.svc.CancelNegotiation(f.ctx, negotiationApp.CancelNegotiationRequest{
		SessionID: session.ID,
		RoomID:    otherRoomID,
		ActorID:   f.sellerID,
	})
	assertSessionRoomMismatch(t, err, otherRoomID, f.roomID)

	after := f.load(session.ID)
	assertBindingRejectionStateUnchanged(t, before, after)
	if after.Status != negotiationEntity.NegotiationStatusActive {
		t.Fatalf("status = %s, want active", after.Status)
	}
	if got := f.priceHistoryCount(session.ID); got != historyBefore {
		t.Fatalf("price_history rows = %d after rejected cancel, want %d", got, historyBefore)
	}
	if got := f.outboxCount("negotiation.cancelled", session.ID); got != cancelledOutboxBefore {
		t.Fatalf("negotiation.cancelled outbox events = %d after rejected cancel, want %d", got, cancelledOutboxBefore)
	}
}

func TestNegotiationMutations_RejectSessionWithoutRoom(t *testing.T) {
	t.Run("counter", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		if err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			_, err := tx.Exec(f.ctx, `UPDATE negotiation_sessions SET chat_room_id = NULL WHERE id = $1`, session.ID)
			return err
		}); err != nil {
			t.Fatalf("clear chat_room_id failed: %v", err)
		}
		before := f.load(session.ID)
		historyBefore := f.priceHistoryCount(session.ID)
		messageBefore := f.outboxCount("negotiation.message_sent", session.ID)

		_, err := f.h.svc.SendCounterOffer(f.ctx, negotiationApp.SendCounterOfferRequest{
			SessionID: session.ID,
			RoomID:    f.roomID,
			SenderID:  f.sellerID,
			Price:     450000,
		})
		assertSessionRoomMissing(t, err, f.roomID)

		after := f.load(session.ID)
		assertBindingRejectionStateUnchanged(t, before, after)
		if got := f.priceHistoryCount(session.ID); got != historyBefore {
			t.Fatalf("price_history rows = %d, want %d", got, historyBefore)
		}
		if got := f.outboxCount("negotiation.message_sent", session.ID); got != messageBefore {
			t.Fatalf("message_sent outbox events = %d, want %d", got, messageBefore)
		}
	})

	t.Run("accept", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		if err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			_, err := tx.Exec(f.ctx, `UPDATE negotiation_sessions SET chat_room_id = NULL WHERE id = $1`, session.ID)
			return err
		}); err != nil {
			t.Fatalf("clear chat_room_id failed: %v", err)
		}
		before := f.load(session.ID)
		acceptedOutboxBefore := f.outboxCount("negotiation.accepted", session.ID)

		_, err := f.h.svc.AcceptNegotiation(f.ctx, negotiationApp.AcceptNegotiationRequest{
			SessionID: session.ID,
			RoomID:    f.roomID,
			ActorID:   f.sellerID,
		})
		assertSessionRoomMissing(t, err, f.roomID)

		after := f.load(session.ID)
		assertBindingRejectionStateUnchanged(t, before, after)
		if after.AcceptedPrice != nil || after.AcceptedAt != nil {
			t.Fatalf("accept side effects present after roomless rejection: price=%v at=%v", after.AcceptedPrice, after.AcceptedAt)
		}
		if got := f.outboxCount("negotiation.accepted", session.ID); got != acceptedOutboxBefore {
			t.Fatalf("negotiation.accepted outbox events = %d, want %d", got, acceptedOutboxBefore)
		}
	})

	t.Run("cancel", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		if err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
			_, err := tx.Exec(f.ctx, `UPDATE negotiation_sessions SET chat_room_id = NULL WHERE id = $1`, session.ID)
			return err
		}); err != nil {
			t.Fatalf("clear chat_room_id failed: %v", err)
		}
		before := f.load(session.ID)
		cancelledOutboxBefore := f.outboxCount("negotiation.cancelled", session.ID)

		_, err := f.h.svc.CancelNegotiation(f.ctx, negotiationApp.CancelNegotiationRequest{
			SessionID: session.ID,
			RoomID:    f.roomID,
			ActorID:   f.sellerID,
		})
		assertSessionRoomMissing(t, err, f.roomID)

		after := f.load(session.ID)
		assertBindingRejectionStateUnchanged(t, before, after)
		if after.Status != negotiationEntity.NegotiationStatusActive {
			t.Fatalf("status = %s, want active", after.Status)
		}
		if got := f.outboxCount("negotiation.cancelled", session.ID); got != cancelledOutboxBefore {
			t.Fatalf("negotiation.cancelled outbox events = %d, want %d", got, cancelledOutboxBefore)
		}
	})
}

func TestNegotiationMutations_BoundRoomStillWorks(t *testing.T) {
	t.Run("counter", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		countered, err := f.h.svc.SendCounterOffer(f.ctx, negotiationApp.SendCounterOfferRequest{
			SessionID: session.ID,
			RoomID:    f.roomID,
			SenderID:  f.sellerID,
			Price:     450000,
		})
		if err != nil {
			t.Fatalf("counter through bound room failed: %v", err)
		}
		if countered.CurrentPrice == nil || *countered.CurrentPrice != 450000 {
			t.Fatalf("current_price = %v, want 450000", countered.CurrentPrice)
		}
	})

	t.Run("accept", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		accepted, err := f.h.svc.AcceptNegotiation(f.ctx, negotiationApp.AcceptNegotiationRequest{
			SessionID: session.ID,
			RoomID:    f.roomID,
			ActorID:   f.sellerID,
		})
		if err != nil {
			t.Fatalf("accept through bound room failed: %v", err)
		}
		assertAcceptedDeal(t, accepted, 400000)
	})

	t.Run("cancel", func(t *testing.T) {
		f, cleanup := newAcceptTurnFixture(t)
		defer cleanup()

		session := f.start(400000)
		cancelled, err := f.h.svc.CancelNegotiation(f.ctx, negotiationApp.CancelNegotiationRequest{
			SessionID: session.ID,
			RoomID:    f.roomID,
			ActorID:   f.sellerID,
		})
		if err != nil {
			t.Fatalf("cancel through bound room failed: %v", err)
		}
		if cancelled.Status != negotiationEntity.NegotiationStatusCancelled {
			t.Fatalf("status = %s, want cancelled", cancelled.Status)
		}
	})
}
