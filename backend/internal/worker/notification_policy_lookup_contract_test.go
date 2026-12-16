package worker

// Policy-lookup failure propagation contract (Task06A-2).
//
// Lookup infrastructure errors must propagate as handler errors so the
// outbox retries the event. Valid policy decisions (allow or deny) remain
// successful handler outcomes that ACK without retry.
//
//   - Social/Marketing block lookup error → handler error, no notification.
//   - Commerce block lookup error → handler error, no notification.
//   - Recipient status lookup error → handler error, no notification.
//   - Social actor status lookup error → handler error, no notification.
//   - Chat mute lookup error → handler error, no notification.
//   - Handler errors reach the outbox dispatcher as errors (retry path);
//     successful denials ACK without retry.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/interaction/notification/policy"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap/zaptest"
)

// selectiveStatusChecker fails GetStatus only for configured user IDs.
type selectiveStatusChecker struct {
	errIDs map[uuid.UUID]bool
	status string
}

func (s *selectiveStatusChecker) GetStatus(_ context.Context, id uuid.UUID) (string, error) {
	if s.errIDs[id] {
		return "", errors.New("db timeout")
	}
	if s.status != "" {
		return s.status, nil
	}
	return "active", nil
}

func followEvent(actorID, recipientID uuid.UUID) platformevent.OutboxEvent {
	payload, _ := json.Marshal(NotificationPayload{
		ActorID:     actorID.String(),
		RecipientID: recipientID.String(),
	})
	return platformevent.OutboxEvent{
		ID: uuid.New(), AggregateType: "user", AggregateID: recipientID,
		EventType: events.EventUserFollowed, Payload: payload,
	}
}

func countingHandler(t *testing.T, block BlockChecker, status AccountStatusChecker, mute *policy.MutePolicy, dbCalls *int) *NotificationEventHandler {
	t.Helper()
	h := NewNotificationEventHandler(
		&mockDBForNotification{
			WithTxFunc: func(ctx context.Context, fn func(dbpkg.Tx) error) error {
				*dbCalls++
				return fn(&mockTxForNotification{})
			},
		},
		block,
		nil,
		nil,
		status,
		zaptest.NewLogger(t),
	)
	h.SetMutePolicy(mute)
	return h
}

// Block lookup error on a Social event → handler error, no notification.
func TestPolicyLookup_SocialBlockError_ErrorsWithoutInsert(t *testing.T) {
	actorID, recipientID := uuid.New(), uuid.New()
	dbCalls := 0
	h := countingHandler(t, &mockBlockCheckerError{}, &mockAccountStatusControlled{}, nil, &dbCalls)
	if err := h.Handle(context.Background(), followEvent(actorID, recipientID)); err == nil {
		t.Fatal("block lookup error must propagate as handler error, got nil")
	}
	if dbCalls != 0 {
		t.Errorf("WithTx called %d times, want 0 (no insert after failed lookup)", dbCalls)
	}
}

// Block lookup error on a Commerce event → handler error, no notification
// (no fail-open anonymized substitute).
func TestPolicyLookup_CommerceBlockError_ErrorsWithoutInsert(t *testing.T) {
	sellerID := uuid.New()
	payload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: uuid.New().String(), SellerID: sellerID.String(), Amount: 100000,
	})
	dbCalls := 0
	h := countingHandler(t, &mockBlockCheckerError{}, &mockAccountStatusControlled{}, nil, &dbCalls)
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "withdrawal.requested", Payload: payload,
	}); err == nil {
		t.Fatal("commerce block lookup error must propagate as handler error, got nil")
	}
	if dbCalls != 0 {
		t.Errorf("WithTx called %d times, want 0 (no insert after failed lookup)", dbCalls)
	}
}

// Recipient status lookup error → handler error, no notification
// (no fail-safe DB-only substitute).
func TestPolicyLookup_RecipientStatusError_ErrorsWithoutInsert(t *testing.T) {
	actorID, recipientID := uuid.New(), uuid.New()
	dbCalls := 0
	h := countingHandler(t,
		&mockBlockCheckerForNotification{},
		&selectiveStatusChecker{errIDs: map[uuid.UUID]bool{recipientID: true}},
		nil, &dbCalls)
	if err := h.Handle(context.Background(), followEvent(actorID, recipientID)); err == nil {
		t.Fatal("recipient status lookup error must propagate as handler error, got nil")
	}
	if dbCalls != 0 {
		t.Errorf("WithTx called %d times, want 0 (no insert after failed lookup)", dbCalls)
	}
}

// Social actor status lookup error → handler error, no notification
// (no silent actor drop substitute).
func TestPolicyLookup_SocialActorStatusError_ErrorsWithoutInsert(t *testing.T) {
	actorID, recipientID := uuid.New(), uuid.New()
	dbCalls := 0
	h := countingHandler(t,
		&mockBlockCheckerForNotification{},
		&selectiveStatusChecker{errIDs: map[uuid.UUID]bool{actorID: true}},
		nil, &dbCalls)
	if err := h.Handle(context.Background(), followEvent(actorID, recipientID)); err == nil {
		t.Fatal("actor status lookup error must propagate as handler error, got nil")
	}
	if dbCalls != 0 {
		t.Errorf("WithTx called %d times, want 0 (no insert after failed lookup)", dbCalls)
	}
}

// lookupStatusStub is a minimal AccountStatusChecker for contract tests.
type lookupStatusStub struct {
	status string
	err    error
}

func (s *lookupStatusStub) GetStatus(_ context.Context, _ uuid.UUID) (string, error) {
	return s.status, s.err
}

// Unknown but successfully returned status stays a decision (no error),
// distinguishable from a lookup failure. Conservative policy: in-app
// delivery allowed, push blocked — not a denial, not an error.
func TestPolicyLookup_UnknownStatusIsDecisionNotError(t *testing.T) {
	f := policy.NewAccountStatusFilter(&lookupStatusStub{status: "weird_future_state"})
	d, err := f.ShouldDeliver(context.Background(), uuid.New(), policy.Social, "post.liked")
	if err != nil {
		t.Fatalf("unknown status must be a decision, not an error: %v", err)
	}
	if !d.AllowDB {
		t.Error("unknown status must allow DB delivery per conservative policy")
	}
	if d.AllowPush {
		t.Error("unknown status must block push per conservative policy")
	}
}

// Handler errors reach the outbox dispatcher as errors (retry path);
// successful denials ACK without retry.
func TestPolicyLookup_OutboxPropagationContract(t *testing.T) {
	ctx := context.Background()

	deniedDispatcher := NewOutboxDispatcher(zaptest.NewLogger(t))
	deniedDispatcher.Register("test.policy.denied", &mockEventHandler{})
	if _, err := deniedDispatcher.DispatchWithResult(ctx, repository.Event{
		ID: uuid.New(), EventType: "test.policy.denied", Payload: []byte(`{}`),
	}); err != nil {
		t.Fatalf("successful denial must ACK without error, got %v", err)
	}

	failingDispatcher := NewOutboxDispatcher(zaptest.NewLogger(t))
	failingDispatcher.Register("test.policy.error", &mockEventHandler{err: errors.New("block check failed: db timeout")})
	if _, err := failingDispatcher.DispatchWithResult(ctx, repository.Event{
		ID: uuid.New(), EventType: "test.policy.error", Payload: []byte(`{}`),
	}); err == nil {
		t.Fatal("handler error must reach the dispatcher as an error (retry path), got nil")
	}
}
