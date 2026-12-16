//go:build integration

// Step 7C proofs: durable system-message delivery.
//
// These tests use the real outbox worker + real outbox table. They prove:
//   - closure and delivery obligation commit together;
//   - a rollback leaves neither a closed session nor an obligation;
//   - a committed obligation survives before any message is created;
//   - a message failure leaves the obligation retryable;
//   - a restarted worker finishes only the unfinished obligations;
//   - repeated delivery produces exactly one chat message;
//   - two workers cannot deliver the same obligation twice;
//   - event redelivery creates no duplicate obligation.
package consumer_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	negotiationConsumer "github.com/hishumi/backend/internal/commerce/negotiation/consumer"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	chatInfraApp "github.com/hishumi/backend/internal/interaction/chat/application"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/realtime"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

type failingObligationRecorder struct{}

func (failingObligationRecorder) RecordForSaleClosedMessage(
	context.Context,
	db.Tx,
	*negotiationEntity.NegotiationSession,
	string,
) error {
	return errors.New("injected obligation failure")
}

// controlledSender wraps the real chat service and injects per-room failures.
// It records calls so tests can prove exactly-once delivery attempts.
type controlledSender struct {
	inner    *chatInfraApp.Service
	mu       sync.Mutex
	failures map[uuid.UUID]int
	calls    map[uuid.UUID]int
	delay    time.Duration
}

func newControlledSender(inner *chatInfraApp.Service) *controlledSender {
	return &controlledSender{
		inner:    inner,
		failures: map[uuid.UUID]int{},
		calls:    map[uuid.UUID]int{},
	}
}

func (s *controlledSender) failOnce(roomID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[roomID]++
}

func (s *controlledSender) SendSystemMessage(
	ctx context.Context,
	roomID uuid.UUID,
	senderID uuid.UUID,
	body string,
	idempotencyKey string,
	notification *chatInfraApp.SystemMessageNotification,
) error {
	s.mu.Lock()
	s.calls[roomID]++
	if s.failures[roomID] > 0 {
		s.failures[roomID]--
		s.mu.Unlock()
		return errors.New("injected system message failure")
	}
	delay := s.delay
	s.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}
	return s.inner.SendSystemMessage(ctx, roomID, senderID, body, idempotencyKey, notification)
}

func (s *controlledSender) callCount(roomID uuid.UUID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[roomID]
}

type obligationPayload struct {
	NegotiationID string `json:"negotiation_id"`
	ChatRoomID    string `json:"chat_room_id"`
	SellerID      string `json:"seller_id"`
	ForSaleID     string `json:"for_sale_id"`
	Reason        string `json:"reason"`
	Body          string `json:"body"`
}

func obligationForSession(t *testing.T, obligations []forSaleClosedObligation, sessionID uuid.UUID) forSaleClosedObligation {
	t.Helper()
	for _, o := range obligations {
		if o.SessionID == sessionID {
			return o
		}
	}
	t.Fatalf("no obligation found for session %s", sessionID)
	return forSaleClosedObligation{}
}

func obligationEvent(t *testing.T, o forSaleClosedObligation) platformevent.OutboxEvent {
	t.Helper()
	return platformevent.OutboxEvent{
		ID:        o.ID,
		EventType: platformevents.EventNegotiationForSaleClosedMessage,
		Payload:   o.Payload,
	}
}

func TestForSaleLifecycle_ClosureRollbackLeavesNoDeliveryObligation(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyer := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
	insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
		negotiationEntity.NegotiationStatusActive, nil)

	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	handler := negotiationConsumer.NewForSaleLifecycleEventHandlerWithRecorder(
		h.appDB,
		failingObligationRecorder{},
		zap.NewNop(),
	)
	err := handler.Handle(ctx, platformevent.OutboxEvent{
		EventType: platformevents.EventForSaleWithdrawn,
		Payload:   lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn"),
	})
	require.Error(t, err, "obligation failure must fail the closure transaction")

	require.Equal(t, negotiationEntity.NegotiationStatusActive,
		getLifecycleSessionByRoom(t, ctx, h, roomID).Status,
		"closure must roll back when obligation recording fails")
	require.Zero(t, len(listForSaleClosedObligations(t, ctx, h)),
		"rollback must not leave an obligation row")
	require.Zero(t, countLifecycleSystemMessages(t, ctx, h, roomID))
}

func TestForSaleClosedMessage_DurableRetryPartialDeliveryAndIdempotency(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyerA := insertLifecycleUser(t, ctx, h)
	buyerB := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomA := insertLifecycleDirectRoom(t, ctx, h, buyerA, seller)
	roomB := insertLifecycleDirectRoom(t, ctx, h, buyerB, seller)
	sessionA := insertLifecycleSession(t, ctx, h, forSaleID, buyerA, seller, roomA,
		negotiationEntity.NegotiationStatusActive, nil)
	sessionB := insertLifecycleSession(t, ctx, h, forSaleID, buyerB, seller, roomB,
		negotiationEntity.NegotiationStatusActive, nil)

	payload := lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn")

	// 1) Closure commits the obligations. No message exists yet: equivalent to
	// a crash after the closure commit and before message creation.
	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn, payload)
	obligations := listForSaleClosedObligations(t, ctx, h)
	require.Len(t, obligations, 2)
	for _, o := range obligations {
		require.Equal(t, "pending", o.Status)
	}
	require.Zero(t, countLifecycleSystemMessages(t, ctx, h, roomA))
	require.Zero(t, countLifecycleSystemMessages(t, ctx, h, roomB))

	// 2) First worker run: room A fails, room B succeeds. Partial delivery must
	// leave exactly the unfinished obligation retryable.
	sender := newControlledSender(h.chatService)
	sender.failOnce(roomA)
	runClosedMessageWorker(t, ctx, h, sender)

	require.Zero(t, countLifecycleSystemMessages(t, ctx, h, roomA))
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomB))

	// The persisted message carries the canonical For Sale closure key.
	var storedKey string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT idempotency_key FROM chat_messages
		WHERE room_id = $1 AND idempotency_key LIKE 'system.for_sale_closed.%'
		ORDER BY created_at DESC
		LIMIT 1
	`, roomB).Scan(&storedKey))
	require.Equal(t, "system.for_sale_closed."+sessionB.ID.String(), storedKey)

	obligations = listForSaleClosedObligations(t, ctx, h)
	obligationA := obligationForSession(t, obligations, sessionA.ID)
	obligationB := obligationForSession(t, obligations, sessionB.ID)
	require.Equal(t, "failed", obligationA.Status)
	require.Equal(t, 1, obligationA.RetryCount)
	require.Equal(t, "succeeded", obligationB.Status)

	// 3) A new worker (restart) after the backoff finishes only the unfinished
	// obligation. The succeeded one must not be delivered again.
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE outbox SET next_attempt_at = NOW()
			WHERE id = $1
		`, obligationA.ID)
		return err
	}))
	restartedSender := newControlledSender(h.chatService)
	runClosedMessageWorker(t, ctx, h, restartedSender)

	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomA))
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomB))
	require.Zero(t, restartedSender.callCount(roomB),
		"an already-succeeded obligation must not be claimed again")

	// 4) Lifecycle redelivery after closure returns zero rows: no new obligation.
	obligationsBefore := len(listForSaleClosedObligations(t, ctx, h))
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn, payload)
	require.Equal(t, obligationsBefore, len(listForSaleClosedObligations(t, ctx, h)))

	// 5) Repeated handler delivery of the same succeeded obligation is a no-op
	// because the chat idempotency key is deterministic.
	obligations = listForSaleClosedObligations(t, ctx, h)
	obligationA = obligationForSession(t, obligations, sessionA.ID)
	replay := negotiationConsumer.NewNegotiationClosedMessageHandler(h.chatService, zap.NewNop())
	for i := 0; i < 3; i++ {
		require.NoError(t, replay.Handle(ctx, obligationEvent(t, obligationA)))
	}
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomA),
		"repeated delivery must produce exactly one persisted system message")
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomB))
}

func TestForSaleClosedMessage_TwoWorkersDeliverExactlyOnce(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyer := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
	insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
		negotiationEntity.NegotiationStatusActive, nil)

	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn,
		lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn"))

	sender := newControlledSender(h.chatService)
	sender.delay = 50 * time.Millisecond

	cfg := worker.DefaultOutboxWorkerConfig()
	cfg.BaseBackoff = time.Millisecond
	cfg.MaxAttempts = 3

	setupCanonicalRealtime := func(w *worker.OutboxWorker) {
		w.SetupRealtimeHandler(realtime.NewDispatcher(
			realtime.NewHub(zap.NewNop()),
			auth.NewAccountStatusCheckerDB(h.appDB),
			zap.NewNop(),
		))
	}
	workerA := worker.NewOutboxWorker(h.appDB, zap.NewNop(), cfg)
	workerA.SetupNegotiationClosedMessageHandler(sender)
	setupCanonicalRealtime(workerA)
	workerB := worker.NewOutboxWorker(h.appDB, zap.NewNop(), cfg)
	workerB.SetupNegotiationClosedMessageHandler(sender)
	setupCanonicalRealtime(workerB)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = workerA.ManualProcess(ctx)
	}()
	go func() {
		defer wg.Done()
		_ = workerB.ManualProcess(ctx)
	}()
	wg.Wait()

	require.Equal(t, 1, sender.callCount(roomID),
		"only one worker may invoke the sender for a single obligation")
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomID))
}
