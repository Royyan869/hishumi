//go:build integration

// Step 7D proofs: canonical realtime + notification/push fanout for the
// negotiation closure system message.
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
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/realtime"
	"go.uber.org/zap"
)

type failingPushSender struct {
	mu    sync.Mutex
	calls int
}

func (s *failingPushSender) SendNotification(
	_ context.Context,
	_ interface{},
	_ interface{},
	_, _ string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return errors.New("injected push provider failure")
}

func (s *failingPushSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func countOutboxEvents(t *testing.T, ctx context.Context, h *lifecycleHarness, eventType string) int {
	t.Helper()
	var count int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox WHERE event_type = $1
	`, eventType).Scan(&count))
	return count
}

func countOutboxEventsWithStatus(t *testing.T, ctx context.Context, h *lifecycleHarness, eventType, status string) int {
	t.Helper()
	var count int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox WHERE event_type = $1 AND status = $2
	`, eventType, status).Scan(&count))
	return count
}

func countNotifications(t *testing.T, ctx context.Context, h *lifecycleHarness, recipientID uuid.UUID, notifyType string, entityID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM notifications
		WHERE recipient_id = $1 AND type = $2 AND entity_id = $3
	`, recipientID, notifyType, entityID).Scan(&count))
	return count
}

func TestForSaleClosedMessage_CreatesRealtimeNotificationAndPush(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyer := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
	session := insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
		negotiationEntity.NegotiationStatusActive, nil)

	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn,
		lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn"))

	push := &recordingPushSender{}
	runClosedMessageWorkerWithPush(t, ctx, h, h.chatService, push)

	require.Eventually(t, func() bool { return push.count() == 1 }, 5*time.Second, 20*time.Millisecond)
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomID))

	// Push is addressed to the BUYER only, with the existing canonical
	// negotiation.cancelled notification identity.
	last := push.last()
	require.Equal(t, buyer.String(), last.Notification["recipient_id"])
	require.Equal(t, "negotiation.cancelled", last.Notification["type"])
	require.NotEqual(t, seller.String(), last.Notification["recipient_id"])

	require.Equal(t, 1, countNotifications(t, ctx, h, buyer, "negotiation.cancelled", session.ID))
	require.Zero(t, countNotifications(t, ctx, h, seller, "negotiation.cancelled", session.ID),
		"the seller/actor must not receive a closure notification")

	// The same canonical consumer processes both effects for the message
	// transition: notification/push and WebSocket delivery. There is no second
	// worker that could claim the realtime rows instead.
	require.Equal(t, 2, countOutboxEventsWithStatus(t, ctx, h, realtime.EventTypeChatRoomUpdated, "succeeded"))
	require.Equal(t, 1, countOutboxEventsWithStatus(t, ctx, h, "negotiation.cancelled", "succeeded"))
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomID))
}

func TestForSaleClosedMessage_MessageFailureEmitsNoFanout(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	notification := &chatApp.SystemMessageNotification{
		EventType:      "negotiation.cancelled",
		Payload:        map[string]string{"session_id": uuid.NewString(), "buyer_id": uuid.NewString()},
		IdempotencyKey: uuid.NewString(),
	}

	err := h.chatService.SendSystemMessage(
		ctx,
		uuid.New(), // no such room
		seller,
		"closure body",
		"system.for_sale_closed.failure-proof",
		notification,
	)
	require.Error(t, err, "message persistence must fail for a missing room")

	require.Zero(t, countOutboxEvents(t, ctx, h, realtime.EventTypeChatRoomUpdated))
	require.Zero(t, countOutboxEvents(t, ctx, h, "negotiation.cancelled"))
}

func TestForSaleClosedMessage_PushFailureKeepsMessageAndNotification(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyer := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
	session := insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
		negotiationEntity.NegotiationStatusActive, nil)

	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn,
		lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn"))

	push := &failingPushSender{}
	runClosedMessageWorkerWithPush(t, ctx, h, h.chatService, push)

	require.Eventually(t, func() bool { return push.count() == 1 }, 5*time.Second, 20*time.Millisecond)
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomID),
		"push failure must not delete the persisted message")
	require.Equal(t, 1, countNotifications(t, ctx, h, buyer, "negotiation.cancelled", session.ID),
		"push failure must not delete the persisted notification")
	require.Equal(t, 1, countOutboxEventsWithStatus(t, ctx, h, "negotiation.cancelled", "succeeded"))
}

func TestForSaleClosedMessage_ReplayDoesNotDuplicateFanout(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyer := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)
	session := insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
		negotiationEntity.NegotiationStatusActive, nil)

	payload := lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn")

	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn, payload)

	push := &recordingPushSender{}
	runClosedMessageWorkerWithPush(t, ctx, h, h.chatService, push)
	require.Eventually(t, func() bool { return push.count() == 1 }, 5*time.Second, 20*time.Millisecond)

	obligations := listForSaleClosedObligations(t, ctx, h)
	require.Len(t, obligations, 1)
	replay := negotiationConsumer.NewNegotiationClosedMessageHandler(h.chatService, zap.NewNop())

	// Replay the same delivery obligation multiple times.
	for i := 0; i < 3; i++ {
		require.NoError(t, replay.Handle(ctx, obligationEvent(t, obligations[0])))
	}

	// Lifecycle event redelivery too.
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn, payload)

	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomID))
	require.Equal(t, 1, countNotifications(t, ctx, h, buyer, "negotiation.cancelled", session.ID))
	require.Eventually(t, func() bool { return push.count() == 1 }, 5*time.Second, 20*time.Millisecond,
		"replay must not dispatch a duplicate push")
	require.Equal(t, 1, countOutboxEventsWithStatus(t, ctx, h, "negotiation.cancelled", "succeeded"))
}
