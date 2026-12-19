package worker

// Partial-fanout retry contract (Task06A-3, Owner Option 1).
//
//   - All succeed or all validly skipped → nil (ACK).
//   - Any insertion failure → error (outbox retry).
//   - Retry replays the whole fanout; committed recipients are protected by
//     the notification dedup key, the notification.created idempotency key,
//     and the push-obligation unique key — no second durable effects.
//
// Scenarios: A (partial → error, success stored once), B (replay: no
// duplicates, failed recipient recovered), C (all success → nil), D (all
// validly skipped → nil), E (skip + failure → error), F (zero → nil),
// G (all fail → error).

import (
	"context"
	"encoding/json"
	"errors"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap/zaptest"

	notificationrepository "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	dbpkg "github.com/hishumi/backend/pkg/db"
)

// fanoutInsert is one committed notification row observed by the fake.
type fanoutInsert struct {
	recipient uuid.UUID
	typ       string
	entity    uuid.UUID
}

// recordingFanoutDB simulates the notification table including ON CONFLICT
// DO NOTHING dedup: replayed (recipient,type,entity) tuples return
// pgx.ErrNoRows instead of inserting. Configured recipients can fail
// insertion (once or always) to simulate partial fanout failure.
type recordingFanoutDB struct {
	seen       map[string]bool
	inserts    []fanoutInsert
	fail       map[uuid.UUID]bool
	failOnce   bool
	failedOnce map[uuid.UUID]bool
}

func newRecordingFanoutDB() *recordingFanoutDB {
	return &recordingFanoutDB{seen: map[string]bool{}, failedOnce: map[uuid.UUID]bool{}}
}

func (db *recordingFanoutDB) tx() *mockTxForNotification {
	return &mockTxForNotification{
		QueryRowFunc: func(_ context.Context, sql string, args ...any) pgx.Row {
			if !strings.Contains(sql, "INSERT INTO notifications") {
				return &mockRowForNotification{}
			}
			view := insertArg(args)
			if db.fail[view.Recipient] && !(db.failOnce && db.failedOnce[view.Recipient]) {
				db.failedOnce[view.Recipient] = true
				return &mockRowForNotification{err: errors.New("transient insert error")}
			}
			key := view.Recipient.String() + "|" + view.TypeString() + "|" + view.EntityID.String()
			if db.seen[key] {
				return &mockRowForNotification{err: pgx.ErrNoRows}
			}
			db.seen[key] = true
			db.inserts = append(db.inserts, fanoutInsert{recipient: view.Recipient, typ: view.TypeString(), entity: view.EntityID})
			return &mockRowForNotification{scanValue: uuid.New()}
		},
	}
}

func (db *recordingFanoutDB) withTx() func(context.Context, func(dbpkg.Tx) error) error {
	return func(ctx context.Context, fn func(dbpkg.Tx) error) error {
		return fn(db.tx())
	}
}

func (db *recordingFanoutDB) countFor(recipient uuid.UUID) int {
	n := 0
	for _, in := range db.inserts {
		if in.recipient == recipient {
			n++
		}
	}
	return n
}

// recordingRealtimeOutbox records notification.created emissions.
type recordingRealtimeOutbox struct {
	keys []string
}

func (f *recordingRealtimeOutbox) Append(ctx context.Context, tx dbpkg.Tx, env outboxpkg.Envelope) error {
	idempotencyKey := env.IdempotencyKey
	f.keys = append(f.keys, idempotencyKey)
	return nil
}

// recordingPushDispatch records durable push obligations.
type recordingPushDispatch struct {
	pairs [][2]uuid.UUID
}

func (f *recordingPushDispatch) EnqueueTokenObligationsTx(_ context.Context, _ dbpkg.Tx, notificationID, recipientID uuid.UUID, _ string, _ string, _ map[string]interface{}) error {
	f.pairs = append(f.pairs, [2]uuid.UUID{notificationID, recipientID})
	return nil
}

func withdrawalEvent(withdrawalID, sellerID uuid.UUID) platformevent.OutboxEvent {
	payload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: withdrawalID.String(), SellerID: sellerID.String(), Amount: 100000,
	})
	return platformevent.OutboxEvent{ID: uuid.New(), EventType: "withdrawal.requested", Payload: payload}
}

func buildPartialFanoutHandler(t *testing.T, db *recordingFanoutDB, realtime *recordingRealtimeOutbox, push *recordingPushDispatch, admins []uuid.UUID) *NotificationEventHandler {
	t.Helper()
	h := NewNotificationEventHandler(
		&mockDBForNotification{WithTxFunc: db.withTx()},
		&mockBlockCheckerForNotification{},
		notificationrepository.NewNotificationRepository(),
		&mockPushSenderForNotification{},
		&mockAccountStatusControlled{},
		zaptest.NewLogger(t),
	)
	h.SetRealtimeOutboxInserter(realtime)
	h.SetPushDispatchQueue(push)
	h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.read":   admins,
		"finance.withdraw.review": admins,
	}})
	return h
}

// A: recipient A succeeds, B fails → handler error; A stored exactly once.
func TestPartialFanout_PartialFailureErrorsAndStoresSuccessOnce(t *testing.T) {
	sellerID, adminA, adminB := uuid.New(), uuid.New(), uuid.New()
	withdrawalID := uuid.New()
	db := newRecordingFanoutDB()
	db.fail = map[uuid.UUID]bool{adminB: true}
	h := buildPartialFanoutHandler(t, db, &recordingRealtimeOutbox{}, &recordingPushDispatch{}, []uuid.UUID{adminA, adminB})

	if err := h.Handle(context.Background(), withdrawalEvent(withdrawalID, sellerID)); err == nil {
		t.Fatal("partial fanout failure must return error for outbox retry, got nil")
	}
	if got := db.countFor(sellerID); got != 1 {
		t.Errorf("seller inserts = %d, want 1", got)
	}
	if got := db.countFor(adminA); got != 1 {
		t.Errorf("adminA inserts = %d, want 1", got)
	}
	if got := db.countFor(adminB); got != 0 {
		t.Errorf("adminB inserts = %d, want 0 (failed)", got)
	}
}

// B: retry after partial success — A stays single, B recovers, no second
// realtime event or push obligation for A.
func TestPartialFanout_RetryDoesNotDuplicateCommittedRecipients(t *testing.T) {
	sellerID, adminA, adminB := uuid.New(), uuid.New(), uuid.New()
	withdrawalID := uuid.New()
	ev := withdrawalEvent(withdrawalID, sellerID)

	db := newRecordingFanoutDB()
	db.fail = map[uuid.UUID]bool{adminB: true}
	db.failOnce = true
	realtime := &recordingRealtimeOutbox{}
	push := &recordingPushDispatch{}
	h := buildPartialFanoutHandler(t, db, realtime, push, []uuid.UUID{adminA, adminB})

	if err := h.Handle(context.Background(), ev); err == nil {
		t.Fatal("first attempt must error (adminB fails), got nil")
	}
	// Retry: adminB now succeeds.
	if err := h.Handle(context.Background(), ev); err != nil {
		t.Fatalf("retry must succeed, got %v", err)
	}

	for _, id := range []uuid.UUID{sellerID, adminA, adminB} {
		if got := db.countFor(id); got != 1 {
			t.Errorf("recipient %s inserts = %d, want exactly 1", id, got)
		}
	}
	// Realtime: one notification.created per committed row, keys unique.
	if len(realtime.keys) != 3 {
		t.Fatalf("realtime emissions = %d, want 3 (seller + 2 admins, no duplicates)", len(realtime.keys))
	}
	seen := map[string]bool{}
	for _, k := range realtime.keys {
		if seen[k] {
			t.Errorf("duplicate realtime idempotency key %q", k)
		}
		seen[k] = true
	}
	// Push obligations: one per recipient, no duplicates.
	if len(push.pairs) != 3 {
		t.Fatalf("push obligations = %d, want 3", len(push.pairs))
	}
	byRecipient := map[uuid.UUID]int{}
	for _, p := range push.pairs {
		byRecipient[p[1]]++
	}
	for _, id := range []uuid.UUID{sellerID, adminA, adminB} {
		if byRecipient[id] != 1 {
			t.Errorf("push obligations for %s = %d, want 1", id, byRecipient[id])
		}
	}
}

// C: all succeed → nil.
func TestPartialFanout_AllSucceedAcks(t *testing.T) {
	sellerID, adminA := uuid.New(), uuid.New()
	db := newRecordingFanoutDB()
	h := buildPartialFanoutHandler(t, db, &recordingRealtimeOutbox{}, &recordingPushDispatch{}, []uuid.UUID{adminA})
	if err := h.Handle(context.Background(), withdrawalEvent(uuid.New(), sellerID)); err != nil {
		t.Fatalf("all-success fanout must ACK, got %v", err)
	}
	if len(db.inserts) != 2 {
		t.Errorf("inserts = %d, want 2 (seller + admin)", len(db.inserts))
	}
}

// D: all validly skipped → nil. A removed recipient is skipped by policy;
// the fanout still ACKs without retry.
func TestPartialFanout_AllSkippedAcks(t *testing.T) {
	sellerID, adminA, adminB := uuid.New(), uuid.New(), uuid.New()
	db := newRecordingFanoutDB()
	h := NewNotificationEventHandler(
		&mockDBForNotification{WithTxFunc: db.withTx()},
		&mockBlockCheckerForNotification{},
		notificationrepository.NewNotificationRepository(),
		nil,
		&selectiveStatusChecker{status: "removed"},
		zaptest.NewLogger(t),
	)
	h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.read":   {adminA, adminB},
		"finance.withdraw.review": {adminA, adminB},
	}})
	if err := h.Handle(context.Background(), withdrawalEvent(uuid.New(), sellerID)); err != nil {
		t.Fatalf("all-skipped fanout must ACK, got %v", err)
	}
	if len(db.inserts) != 0 {
		t.Errorf("inserts = %d, want 0 (all recipients policy-skipped)", len(db.inserts))
	}
}

// E: mixed valid skip + insertion failure → error (skip stays success,
// failure drives retry).
func TestPartialFanout_SkipPlusFailureErrors(t *testing.T) {
	sellerID, adminA, adminB := uuid.New(), uuid.New(), uuid.New()
	db := newRecordingFanoutDB()
	db.fail = map[uuid.UUID]bool{adminB: true}
	// adminA removed → policy skip (success); adminB insert fails.
	h := NewNotificationEventHandler(
		&mockDBForNotification{WithTxFunc: db.withTx()},
		&mockBlockCheckerForNotification{},
		notificationrepository.NewNotificationRepository(),
		nil,
		&selectiveRemovedStatusChecker{removed: map[uuid.UUID]bool{sellerID: true, adminA: true}},
		zaptest.NewLogger(t),
	)
	h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.read":   {adminA, adminB},
		"finance.withdraw.review": {adminA, adminB},
	}})
	if err := h.Handle(context.Background(), withdrawalEvent(uuid.New(), sellerID)); err == nil {
		t.Fatal("skip + failure mix must return error for outbox retry, got nil")
	}
	if got := db.countFor(adminB); got != 0 {
		t.Errorf("failed recipient inserts = %d, want 0", got)
	}
}

// selectiveRemovedStatusChecker reports removed for configured IDs.
type selectiveRemovedStatusChecker struct {
	removed map[uuid.UUID]bool
}

func (s *selectiveRemovedStatusChecker) GetStatus(_ context.Context, id uuid.UUID) (string, error) {
	if s.removed[id] {
		return "removed", nil
	}
	return "active", nil
}

// F: zero recipients → nil, no insertion.
func TestPartialFanout_ZeroRecipientsAcks(t *testing.T) {
	db := newRecordingFanoutDB()
	calls := 0
	mockDB := &mockDBForNotification{
		WithTxFunc: func(ctx context.Context, fn func(dbpkg.Tx) error) error {
			calls++
			return fn(db.tx())
		},
	}
	h := NewNotificationEventHandler(
		mockDB,
		&mockBlockCheckerForNotification{},
		notificationrepository.NewNotificationRepository(),
		nil,
		&mockAccountStatusControlled{},
		zaptest.NewLogger(t),
	)
	h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{}})
	if err := h.Handle(context.Background(), withdrawalEvent(uuid.New(), uuid.New())); err != nil {
		t.Fatalf("zero-recipient fanout must ACK, got %v", err)
	}
	if calls != 1 {
		t.Errorf("WithTx calls = %d, want 1 (seller only, no admin attempts)", calls)
	}
}

// G: all recipients fail → error.
func TestPartialFanout_AllFailErrors(t *testing.T) {
	sellerID, adminA, adminB := uuid.New(), uuid.New(), uuid.New()
	db := newRecordingFanoutDB()
	db.fail = map[uuid.UUID]bool{sellerID: true, adminA: true, adminB: true}
	h := buildPartialFanoutHandler(t, db, &recordingRealtimeOutbox{}, &recordingPushDispatch{}, []uuid.UUID{adminA, adminB})
	if err := h.Handle(context.Background(), withdrawalEvent(uuid.New(), sellerID)); err == nil {
		t.Fatal("all-fail fanout must return error for outbox retry, got nil")
	}
	if len(db.inserts) != 0 {
		t.Errorf("inserts = %d, want 0", len(db.inserts))
	}
}
