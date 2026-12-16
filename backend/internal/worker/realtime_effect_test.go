package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/realtime"
	"go.uber.org/zap"
)

type activeStatusChecker struct{}

func (activeStatusChecker) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (activeStatusChecker) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (activeStatusChecker) IsBanned(context.Context, uuid.UUID) (bool, error) { return false, nil }

var _ auth.AccountStatusChecker = activeStatusChecker{}

func TestSetupRealtimeHandler_RegistersExactlyTheCanonicalRealtimeEffects(t *testing.T) {
	w := NewOutboxWorker(nil, zap.NewNop(), DefaultOutboxWorkerConfig())
	hub := realtime.NewHub(zap.NewNop())
	dispatcher := realtime.NewDispatcher(hub, activeStatusChecker{}, zap.NewNop())

	w.SetupRealtimeHandler(dispatcher)

	for _, eventType := range realtime.DeliveredEventTypes {
		if _, ok := w.dispatcher.handlers[eventType]; !ok {
			t.Errorf("realtime effect not registered for %q", eventType)
		}
	}
	// NEGATIVE PROOF: the message-level contract must stay dead. It has no
	// consumer and duplicates the per-viewer chat.room.updated summary.
	if _, ok := w.dispatcher.handlers["chat.message.sent"]; ok {
		t.Fatal("regression: chat.message.sent must not be registered")
	}
}

func TestSetupRealtimeHandler_ComposesOrderPaidRealtimeFirst(t *testing.T) {
	w := NewOutboxWorker(nil, zap.NewNop(), DefaultOutboxWorkerConfig())
	notificationHandler := &mockEventHandler{label: "notification"}
	w.dispatcher.Register(platformevents.EventOrderPaid, notificationHandler)

	hub := realtime.NewHub(zap.NewNop())
	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	buyerConn := &realtime.Connection{
		ID: "buyer", UserID: buyerID, Send: make(chan []byte, 2),
		Rooms: make(map[uuid.UUID]struct{}),
	}
	hub.Register(buyerConn)
	dispatcher := realtime.NewDispatcher(hub, activeStatusChecker{}, zap.NewNop())

	w.SetupRealtimeHandler(dispatcher)

	handler, ok := w.dispatcher.handlers[platformevents.EventOrderPaid]
	if !ok {
		t.Fatal("order.paid handler missing")
	}
	fanout, ok := handler.(*fanoutHandler)
	if !ok {
		t.Fatalf("order.paid handler = %T, want *fanoutHandler", handler)
	}
	if len(fanout.handlers) != 2 {
		t.Fatalf("order.paid fanout handlers = %d, want 2", len(fanout.handlers))
	}
	if _, ok := fanout.handlers[0].(*RealtimeEffect); !ok {
		t.Fatalf("first order.paid effect = %T, want *RealtimeEffect", fanout.handlers[0])
	}
	if fanout.handlers[1] != notificationHandler {
		t.Fatalf("second order.paid effect = %T, want existing notification handler", fanout.handlers[1])
	}

	payload, err := json.Marshal(map[string]any{
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": sellerID.String(),
		"status":    "paid",
	})
	if err != nil {
		t.Fatalf("marshal order.paid payload: %v", err)
	}
	eventID := uuid.New()
	if err := handler.Handle(context.Background(), event.OutboxEvent{
		ID:        eventID,
		EventType: platformevents.EventOrderPaid,
		Payload:   payload,
	}); err != nil {
		t.Fatalf("order.paid fanout failed: %v", err)
	}
	if len(notificationHandler.calls) != 1 {
		t.Fatalf("notification effect calls = %d, want 1", len(notificationHandler.calls))
	}
	var envelope realtime.WSEnvelope
	if err := json.Unmarshal(<-buyerConn.Send, &envelope); err != nil {
		t.Fatalf("decode order.paid frame: %v", err)
	}
	if envelope.ID != eventID.String() || envelope.Type != realtime.EventTypeOrderUpdated {
		t.Fatalf("frame = %+v, want stable order.updated event", envelope)
	}
}

func TestSetupRealtimeHandler_ComposesOrderShippedRealtimeFirst(t *testing.T) {
	w := NewOutboxWorker(nil, zap.NewNop(), DefaultOutboxWorkerConfig())
	notificationHandler := &mockEventHandler{label: "notification"}
	w.dispatcher.Register(platformevents.EventOrderShipped, notificationHandler)

	hub := realtime.NewHub(zap.NewNop())
	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	buyerConn := &realtime.Connection{
		ID: "buyer", UserID: buyerID, Send: make(chan []byte, 2),
		Rooms: make(map[uuid.UUID]struct{}),
	}
	hub.Register(buyerConn)
	dispatcher := realtime.NewDispatcher(hub, activeStatusChecker{}, zap.NewNop())

	w.SetupRealtimeHandler(dispatcher)

	handler, ok := w.dispatcher.handlers[platformevents.EventOrderShipped]
	if !ok {
		t.Fatal("order.shipped handler missing")
	}
	fanout, ok := handler.(*fanoutHandler)
	if !ok {
		t.Fatalf("order.shipped handler = %T, want *fanoutHandler", handler)
	}
	if len(fanout.handlers) != 2 {
		t.Fatalf("order.shipped fanout handlers = %d, want 2", len(fanout.handlers))
	}
	if _, ok := fanout.handlers[0].(*RealtimeEffect); !ok {
		t.Fatalf("first order.shipped effect = %T, want *RealtimeEffect", fanout.handlers[0])
	}
	if fanout.handlers[1] != notificationHandler {
		t.Fatalf("second order.shipped effect = %T, want existing notification handler", fanout.handlers[1])
	}

	payload, err := json.Marshal(map[string]any{
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": sellerID.String(),
		"status":    "shipped",
		// Private shipping data must never reach the frame.
		"tracking_number":      "JNE-SECRET-123",
		"shipping_proof_media": "s3://private/proof.jpg",
	})
	if err != nil {
		t.Fatalf("marshal order.shipped payload: %v", err)
	}
	eventID := uuid.New()
	if err := handler.Handle(context.Background(), event.OutboxEvent{
		ID:        eventID,
		EventType: platformevents.EventOrderShipped,
		Payload:   payload,
	}); err != nil {
		t.Fatalf("order.shipped fanout failed: %v", err)
	}
	if len(notificationHandler.calls) != 1 {
		t.Fatalf("notification effect calls = %d, want 1", len(notificationHandler.calls))
	}
	var envelope realtime.WSEnvelope
	if err := json.Unmarshal(<-buyerConn.Send, &envelope); err != nil {
		t.Fatalf("decode order.shipped frame: %v", err)
	}
	if envelope.ID != eventID.String() || envelope.Type != realtime.EventTypeOrderUpdated {
		t.Fatalf("frame = %+v, want stable order.updated event", envelope)
	}
	if envelope.Data["status"] != "shipped" {
		t.Fatalf("status = %v, want shipped", envelope.Data["status"])
	}
	if _, leaked := envelope.Data["tracking_number"]; leaked {
		t.Fatal("order.shipped frame must not expose tracking_number")
	}
	if _, leaked := envelope.Data["shipping_proof_media"]; leaked {
		t.Fatal("order.shipped frame must not expose shipping_proof_media")
	}
}

func TestSetupRealtimeHandler_ComposesOrderCompletedRealtimeFirst(t *testing.T) {
	w := NewOutboxWorker(nil, zap.NewNop(), DefaultOutboxWorkerConfig())
	notificationHandler := &mockEventHandler{label: "notification"}
	w.dispatcher.Register(platformevents.EventOrderCompleted, notificationHandler)

	hub := realtime.NewHub(zap.NewNop())
	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	buyerConn := &realtime.Connection{
		ID: "buyer", UserID: buyerID, Send: make(chan []byte, 2),
		Rooms: make(map[uuid.UUID]struct{}),
	}
	hub.Register(buyerConn)
	dispatcher := realtime.NewDispatcher(hub, activeStatusChecker{}, zap.NewNop())

	w.SetupRealtimeHandler(dispatcher)

	handler, ok := w.dispatcher.handlers[platformevents.EventOrderCompleted]
	if !ok {
		t.Fatal("order.completed handler missing")
	}
	fanout, ok := handler.(*fanoutHandler)
	if !ok {
		t.Fatalf("order.completed handler = %T, want *fanoutHandler", handler)
	}
	if len(fanout.handlers) != 2 {
		t.Fatalf("order.completed fanout handlers = %d, want 2", len(fanout.handlers))
	}
	if _, ok := fanout.handlers[0].(*RealtimeEffect); !ok {
		t.Fatalf("first order.completed effect = %T, want *RealtimeEffect", fanout.handlers[0])
	}
	if fanout.handlers[1] != notificationHandler {
		t.Fatalf("second order.completed effect = %T, want existing notification handler", fanout.handlers[1])
	}

	payload, err := json.Marshal(map[string]any{
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": sellerID.String(),
		"status":    "completed",
		// Private financial data must never reach the frame.
		"gross":      123456,
		"seller_net": 119135,
	})
	if err != nil {
		t.Fatalf("marshal order.completed payload: %v", err)
	}
	eventID := uuid.New()
	if err := handler.Handle(context.Background(), event.OutboxEvent{
		ID:        eventID,
		EventType: platformevents.EventOrderCompleted,
		Payload:   payload,
	}); err != nil {
		t.Fatalf("order.completed fanout failed: %v", err)
	}
	if len(notificationHandler.calls) != 1 {
		t.Fatalf("notification effect calls = %d, want 1", len(notificationHandler.calls))
	}
	var envelope realtime.WSEnvelope
	if err := json.Unmarshal(<-buyerConn.Send, &envelope); err != nil {
		t.Fatalf("decode order.completed frame: %v", err)
	}
	if envelope.ID != eventID.String() || envelope.Type != realtime.EventTypeOrderUpdated {
		t.Fatalf("frame = %+v, want stable order.updated event", envelope)
	}
	if envelope.Data["status"] != "completed" {
		t.Fatalf("status = %v, want completed", envelope.Data["status"])
	}
	for _, private := range []string{"gross", "seller_net", "commission_amount"} {
		if _, leaked := envelope.Data[private]; leaked {
			t.Fatalf("order.completed frame must not expose %s", private)
		}
	}
}

func TestRealtimeEffect_UsesStableOutboxEventID(t *testing.T) {
	hub := realtime.NewHub(zap.NewNop())
	userID := uuid.New()
	conn := &realtime.Connection{
		ID:     uuid.NewString(),
		UserID: userID,
		Send:   make(chan []byte, 4),
		Rooms:  make(map[uuid.UUID]struct{}),
	}
	hub.Register(conn)

	dispatcher := realtime.NewDispatcher(hub, activeStatusChecker{}, zap.NewNop())
	effect := NewRealtimeEffect(dispatcher, zap.NewNop())
	eventID := uuid.New()
	payload, err := json.Marshal(map[string]any{
		"recipient_id":    userID.String(),
		"notification_id": uuid.NewString(),
		"type":            "chat_message",
		"unread_count":    1,
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	ev := event.OutboxEvent{
		ID:        eventID,
		EventType: realtime.EventTypeNotificationCreated,
		Payload:   payload,
	}

	for i := 0; i < 2; i++ {
		if err := effect.Handle(context.Background(), ev); err != nil {
			t.Fatalf("handle attempt %d: %v", i, err)
		}
	}

	for i := 0; i < 2; i++ {
		var envelope realtime.WSEnvelope
		if err := json.Unmarshal(<-conn.Send, &envelope); err != nil {
			t.Fatalf("decode frame %d: %v", i, err)
		}
		if envelope.ID != eventID.String() {
			t.Fatalf("frame %d id = %q, want stable outbox id %q", i, envelope.ID, eventID)
		}
	}
}

func TestRealtimeEffect_MalformedPayloadReturnsErrorForRetry(t *testing.T) {
	hub := realtime.NewHub(zap.NewNop())
	dispatcher := realtime.NewDispatcher(hub, activeStatusChecker{}, zap.NewNop())
	effect := NewRealtimeEffect(dispatcher, zap.NewNop())

	err := effect.Handle(context.Background(), event.OutboxEvent{
		ID:        uuid.New(),
		EventType: realtime.EventTypeNotificationCreated,
		Payload:   []byte(`{not-json`),
	})
	if err == nil {
		t.Fatal("malformed realtime payload must return an error so the outbox retries")
	}
}
