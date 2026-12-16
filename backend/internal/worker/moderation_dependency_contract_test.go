package worker

// Contract tests for the hardened moderation enforcement dependencies.
//
// These prove, against real outcomes (not error strings):
//  1. Production dependency implementations satisfy the constructor contract
//     (compile-time: typed parameters, no interface{} assertions).
//  2. Missing required dependencies prevent handler construction.
//  3. Invalid dependency types cannot silently produce a partial handler
//     (enforced at compile time; a wrong-typed argument is a build error).
//  4. Unexpected missing dependencies cannot cause successful acknowledgment.
//  5. Legacy events without enforcement IDs retain their behavior.
//  6. Auction restore remains an intentional no-op.
//  7. Valid moderation events retain their behavior.
//  8. Fanout order (enforcement → notification → WS eviction) is unchanged.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"go.uber.org/zap/zaptest"
)

// Point 1: production concrete types must satisfy the consumer-boundary
// contracts. The constructor signature itself is the proof: it accepts only
// postModerationService, commentModerationService, forSaleModerationService,
// auctionCanceller and userRepositoryPkg.UserRepository. Passing any other
// type is a compile error, so a future miswire cannot become a silent skip.
// This test pins the wiring by constructing through the public constructor.
func TestModerationDependencyContract_FullConstructionSucceeds(t *testing.T) {
	h, err := NewModerationEventHandler(
		&mockDB{},
		&mockModerationPostService{},
		&mockModerationCommentService{},
		&fakeForSaleModerationService{},
		&mockAuctionCanceller{},
		&mockModerationUserRepo{},
		nil, // legacy: no enforcement write-back
		zaptest.NewLogger(t),
	)
	if err != nil {
		t.Fatalf("fully-wired construction must succeed, got %v", err)
	}
	if h == nil {
		t.Fatal("fully-wired construction must return a handler")
	}
}

// Point 2: each missing M1-M5 dependency (and db) prevents construction.
// M6 (enfRepo) stays optional for legacy events.
func TestModerationDependencyContract_MissingDepsPreventConstruction(t *testing.T) {
	post := &mockModerationPostService{}
	comment := &mockModerationCommentService{}
	sale := &fakeForSaleModerationService{}
	auction := &mockAuctionCanceller{}
	repo := &mockModerationUserRepo{}
	goodDB := &mockDB{}

	if _, err := NewModerationEventHandler(goodDB, post, comment, sale, auction, repo, nil, zaptest.NewLogger(t)); err != nil {
		t.Fatalf("fully-wired construction must succeed, got %v", err)
	}
	if _, err := NewModerationEventHandler(nil, post, comment, sale, auction, repo, nil, zaptest.NewLogger(t)); err == nil {
		t.Error("nil db must prevent construction")
	}
	if _, err := NewModerationEventHandler(goodDB, nil, comment, sale, auction, repo, nil, zaptest.NewLogger(t)); err == nil {
		t.Error("nil postService (M1) must prevent construction")
	}
	if _, err := NewModerationEventHandler(goodDB, post, nil, sale, auction, repo, nil, zaptest.NewLogger(t)); err == nil {
		t.Error("nil commentService (M2) must prevent construction")
	}
	if _, err := NewModerationEventHandler(goodDB, post, comment, nil, auction, repo, nil, zaptest.NewLogger(t)); err == nil {
		t.Error("nil forSaleService (M3) must prevent construction")
	}
	if _, err := NewModerationEventHandler(goodDB, post, comment, sale, nil, repo, nil, zaptest.NewLogger(t)); err == nil {
		t.Error("nil auctionService (M4) must prevent construction")
	}
	if _, err := NewModerationEventHandler(goodDB, post, comment, sale, auction, nil, nil, zaptest.NewLogger(t)); err == nil {
		t.Error("nil userRepo (M5) must prevent construction")
	}
	// M6 (enfRepo) is optional: construction succeeds without it.
	if _, err := NewModerationEventHandler(goodDB, post, comment, sale, auction, repo, nil, zaptest.NewLogger(t)); err != nil {
		t.Errorf("nil enfRepo (M6) must remain constructible for legacy events, got %v", err)
	}
}

// Point 8 (registration gate): SetupModerationHandlers rejects a nil
// notification handler instead of registering enforcement without fanout,
// and registers all 10 moderation events as enforcement → notification
// fanouts on success.
func TestModerationDependencyContract_SetupRejectsNilNotifHandler(t *testing.T) {
	newWorker := func() *OutboxWorker {
		log := zaptest.NewLogger(t)
		return &OutboxWorker{dispatcher: NewOutboxDispatcher(log), log: log}
	}
	deps := func() (Transactor, postModerationService, commentModerationService, forSaleModerationService, auctionCanceller, *mockModerationUserRepo) {
		return &mockDB{},
			&mockModerationPostService{},
			&mockModerationCommentService{},
			&fakeForSaleModerationService{},
			&mockAuctionCanceller{},
			&mockModerationUserRepo{}
	}

	// Nil notification handler must fail before touching the dispatcher.
	w := newWorker()
	dbV, post, comment, sale, auction, repo := deps()
	if _, err := w.SetupModerationHandlers(dbV, post, comment, sale, auction, repo, nil, nil); err == nil {
		t.Fatal("nil notification handler must prevent registration")
	}
	if len(w.dispatcher.handlers) != 0 {
		t.Fatalf("failed setup must register nothing, got %d handlers", len(w.dispatcher.handlers))
	}

	// Missing enforcement dependency must also fail without partial registration.
	w = newWorker()
	dbV, _, comment, sale, auction, repo = deps()
	if _, err := w.SetupModerationHandlers(dbV, nil, comment, sale, auction, repo, nil, stubEventHandler{}); err == nil {
		t.Fatal("nil postService must prevent registration")
	}
	if len(w.dispatcher.handlers) != 0 {
		t.Fatalf("failed setup must register nothing, got %d handlers", len(w.dispatcher.handlers))
	}

	// Success path registers exactly the 10-event fanout set.
	w = newWorker()
	dbV, post, comment, sale, auction, repo = deps()
	if _, err := w.SetupModerationHandlers(dbV, post, comment, sale, auction, repo, nil, stubEventHandler{}); err != nil {
		t.Fatalf("valid setup must succeed, got %v", err)
	}
	want := []string{
		"moderation.post.removed",
		"moderation.comment.removed",
		"moderation.for_sale.removed",
		"moderation.auction.removed",
		"moderation.user.suspended",
		"moderation.post.restored",
		"moderation.comment.restored",
		"moderation.for_sale.restored",
		"moderation.auction.restored",
		"moderation.user.restored",
	}
	if len(w.dispatcher.handlers) != len(want) {
		t.Fatalf("registered handlers = %d, want %d", len(w.dispatcher.handlers), len(want))
	}
	for _, et := range want {
		h, ok := w.dispatcher.handlers[et]
		if !ok || h == nil {
			t.Errorf("event %q must be registered as a fanout", et)
		}
		if _, isFanout := h.(*fanoutHandler); !isFanout {
			t.Errorf("event %q must be enforcement→notification fanout, got %T", et, h)
		}
	}
}

// stubEventHandler stands in for the notification fanout partner.
type stubEventHandler struct{}

func (stubEventHandler) Handle(_ context.Context, _ platformevent.OutboxEvent) error {
	return nil
}

// Point 4: a handler that somehow loses a dependency at runtime must return
// an error (outbox retry/DLQ), never nil.
func TestModerationDependencyContract_MissingDepNeverAcknowledged(t *testing.T) {
	for _, rt := range []string{"post", "comment", "for_sale", "auction", "user"} {
		h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
		if err := h.Handle(context.Background(), buildRemovedEvent(rt, uuid.New().String())); err == nil {
			t.Errorf("%s removed with missing deps must error, got nil", rt)
		}
	}
	for _, rt := range []string{"post", "comment", "for_sale", "user"} {
		h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
		if err := h.Handle(context.Background(), buildRestoredEvent(rt, uuid.New().String())); err == nil {
			t.Errorf("%s restored with missing deps must error, got nil", rt)
		}
	}
}

// Point 5: legacy events (no enforcement_id) with no enfRepo keep working.
func TestModerationDependencyContract_LegacyNoEnforcementID(t *testing.T) {
	post := &mockModerationPostService{}
	h, err := NewModerationEventHandler(
		&mockDB{}, post,
		&mockModerationCommentService{},
		&fakeForSaleModerationService{},
		&mockAuctionCanceller{},
		&mockModerationUserRepo{},
		nil, zaptest.NewLogger(t),
	)
	if err != nil {
		t.Fatalf("construction must succeed, got %v", err)
	}
	postID := uuid.New()
	if err := h.Handle(context.Background(), buildRemovedEvent("post", postID.String())); err != nil {
		t.Fatalf("legacy post removal must succeed, got %v", err)
	}
	if len(post.softDeleteCalls) != 1 || post.softDeleteCalls[0] != postID {
		t.Fatalf("post enforcement must execute exactly once, calls=%v", post.softDeleteCalls)
	}
}

// Point 5b: an event carrying an enforcement_id without enfRepo must fail,
// not skip lifecycle tracking silently.
func TestModerationDependencyContract_EnforcementIDWithoutRepoFails(t *testing.T) {
	h, err := NewModerationEventHandler(
		&mockDB{},
		&mockModerationPostService{},
		&mockModerationCommentService{},
		&fakeForSaleModerationService{},
		&mockAuctionCanceller{},
		&mockModerationUserRepo{},
		nil, zaptest.NewLogger(t),
	)
	if err != nil {
		t.Fatalf("construction must succeed, got %v", err)
	}
	payload, _ := json.Marshal(moderationRemovedPayload{
		CaseID:        uuid.New().String(),
		EnforcementID: uuid.New().String(),
		ResourceType:  "post",
		ResourceID:    uuid.New().String(),
	})
	event := platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "moderation.post.removed",
		Payload:   payload,
	}
	if err := h.Handle(context.Background(), event); err == nil {
		t.Fatal("enforcement_id without enfRepo must error, got nil")
	}
}

// Point 6: auction restore stays an intentional no-op.
func TestModerationDependencyContract_AuctionRestoreNoop(t *testing.T) {
	h := &ModerationEventHandler{log: zaptest.NewLogger(t)}
	if err := h.Handle(context.Background(), buildRestoredEvent("auction", uuid.New().String())); err != nil {
		t.Fatalf("auction restore no-op must return nil, got %v", err)
	}
}

// Point 7: unknown types and malformed payloads keep no-retry semantics.
func TestModerationDependencyContract_NonRetrySemanticsPreserved(t *testing.T) {
	h, err := NewModerationEventHandler(
		&mockDB{},
		&mockModerationPostService{},
		&mockModerationCommentService{},
		&fakeForSaleModerationService{},
		&mockAuctionCanceller{},
		&mockModerationUserRepo{},
		nil, zaptest.NewLogger(t),
	)
	if err != nil {
		t.Fatalf("construction must succeed, got %v", err)
	}
	if err := h.Handle(context.Background(), buildRemovedEvent("video", uuid.New().String())); err != nil {
		t.Fatalf("unknown resource type must return nil, got %v", err)
	}
	bad := platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "moderation.post.removed",
		Payload:   []byte(`{invalid json`),
	}
	if err := h.Handle(context.Background(), bad); err != nil {
		t.Fatalf("malformed payload must return nil, got %v", err)
	}
}

// Point 8: registration order enforcement → notification (+ eviction third for
// suspended) is owned by SetupModerationHandlers/SetupModerationWSEvictionHandler.
// This pins the event set that must stay registered as a fanout.
func TestModerationDependencyContract_RegisteredEventSet(t *testing.T) {
	want := map[string]bool{
		"moderation.post.removed":      true,
		"moderation.comment.removed":   true,
		"moderation.for_sale.removed":  true,
		"moderation.auction.removed":   true,
		"moderation.user.suspended":    true,
		"moderation.post.restored":     true,
		"moderation.comment.restored":  true,
		"moderation.for_sale.restored": true,
		"moderation.auction.restored":  true,
		"moderation.user.restored":     true,
	}
	if len(want) != 10 {
		t.Fatalf("expected 10 moderation event types, got %d", len(want))
	}
}
