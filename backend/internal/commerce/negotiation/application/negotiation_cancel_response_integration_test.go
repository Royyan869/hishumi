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

// CANCEL RESPONSE CONTRACT (Step 3).
//
// Cancel is a mutation like accept: the committed session is the command's
// result. Returning only an error forced the HTTP layer to answer with a
// message-only envelope that mobile could not parse into a session, so a
// successful cancellation was reported as a failure. These proofs run the real
// service against PostgreSQL.

func (f *acceptTurnFixture) cancel(
	sessionID uuid.UUID,
	actorID uuid.UUID,
) (*negotiationEntity.NegotiationSession, error) {
	f.t.Helper()
	return f.h.svc.CancelNegotiation(f.ctx, negotiationApp.CancelNegotiationRequest{
		SessionID: sessionID,
		RoomID:    f.roomID,
		ActorID:   actorID,
	})
}

func (f *acceptTurnFixture) cancelledOutboxCount(sessionID uuid.UUID) int {
	f.t.Helper()
	var count int
	err := f.h.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		return tx.QueryRow(f.ctx, `
			SELECT COUNT(*)
			FROM outbox
			WHERE event_type = 'negotiation.cancelled'
			  AND aggregate_id = $1
		`, sessionID).Scan(&count)
	})
	if err != nil {
		f.t.Fatalf("count negotiation.cancelled outbox events failed: %v", err)
	}
	return count
}

func TestCancelNegotiation_ReturnsCancelledSessionAndPersists(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	historyBefore := f.priceHistoryCount(session.ID)

	cancelled, err := f.cancel(session.ID, f.sellerID)
	if err != nil {
		t.Fatalf("CancelNegotiation failed: %v", err)
	}
	if cancelled == nil {
		t.Fatal("CancelNegotiation returned nil session — the response contract cannot be built")
	}
	if cancelled.Status != negotiationEntity.NegotiationStatusCancelled {
		t.Fatalf("returned status = %s, want cancelled", cancelled.Status)
	}
	if cancelled.ID != session.ID {
		t.Fatalf("returned session id = %s, want %s", cancelled.ID, session.ID)
	}
	if cancelled.CurrentPrice == nil || *cancelled.CurrentPrice != 400000 {
		t.Fatalf("returned current_price = %v, want 400000", cancelled.CurrentPrice)
	}
	if cancelled.AcceptedPrice != nil {
		t.Fatalf("returned accepted_price = %v after cancel, want nil", cancelled.AcceptedPrice)
	}

	persisted := f.load(session.ID)
	if persisted.Status != negotiationEntity.NegotiationStatusCancelled {
		t.Fatalf("persisted status = %s, want cancelled", persisted.Status)
	}
	if got := f.priceHistoryCount(session.ID); got != historyBefore {
		t.Fatalf("price_history rows = %d after cancel, want %d (cancel must not add price history)", got, historyBefore)
	}
	if got := f.cancelledOutboxCount(session.ID); got != 1 {
		t.Fatalf("negotiation.cancelled outbox events = %d, want 1", got)
	}
}

func TestCancelNegotiation_FailureRemainsFailureAndDoesNotEmitAgain(t *testing.T) {
	f, cleanup := newAcceptTurnFixture(t)
	defer cleanup()

	session := f.start(400000)
	if _, err := f.cancel(session.ID, f.sellerID); err != nil {
		t.Fatalf("first CancelNegotiation failed: %v", err)
	}

	before := f.load(session.ID)
	outboxBefore := f.cancelledOutboxCount(session.ID)

	_, err := f.cancel(session.ID, f.sellerID)
	var notActive *negotiationEntity.SessionNotActiveError
	if !errors.As(err, &notActive) {
		t.Fatalf("second cancel error = %T: %v, want *SessionNotActiveError", err, err)
	}

	after := f.load(session.ID)
	if after.Status != before.Status || after.Status != negotiationEntity.NegotiationStatusCancelled {
		t.Fatalf("status changed on failed cancel: %s -> %s", before.Status, after.Status)
	}
	if !optionalInt64Equal(before.CurrentPrice, after.CurrentPrice) {
		t.Fatalf("current_price changed on failed cancel: %v -> %v", before.CurrentPrice, after.CurrentPrice)
	}
	if !optionalInt64Equal(before.AcceptedPrice, after.AcceptedPrice) {
		t.Fatalf("accepted_price changed on failed cancel: %v -> %v", before.AcceptedPrice, after.AcceptedPrice)
	}
	if !before.UpdatedAt.Equal(after.UpdatedAt) {
		t.Fatalf("updated_at changed on failed cancel: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
	if got := f.cancelledOutboxCount(session.ID); got != outboxBefore {
		t.Fatalf("negotiation.cancelled outbox events = %d after failed cancel, want %d", got, outboxBefore)
	}
}
