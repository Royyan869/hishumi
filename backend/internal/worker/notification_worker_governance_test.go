package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap/zaptest"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepository "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	dbpkg "github.com/hishumi/backend/pkg/db"
)

// =============================================================================
// MONEY.REFUND_FAILED ADMIN FANOUT
// =============================================================================

func makeRefundFailedPayload(refundID, orderID uuid.UUID, amount int64) []byte {
	b, _ := json.Marshal(map[string]interface{}{
		"refund_id":      refundID,
		"order_id":       orderID,
		"gateway_status": "failed",
		"amount":         amount,
		"error":          "gateway timeout",
	})
	return b
}

func TestMoneyRefundFailed_AdminFanout(t *testing.T) {
	refundID := uuid.New()
	orderID := uuid.New()
	admin1 := uuid.New()
	admin2 := uuid.New()

	var recipients []uuid.UUID
	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			tx := &mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, args ...any) pgx.Row {
					if len(args) >= 6 {
						recipients = append(recipients, insertArg(args).Recipient)
					}
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(tx)
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{
		users: map[string][]uuid.UUID{
			"governance.alert.read": {admin1, admin2},
		},
	})

	err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "money.refund_failed", Payload: makeRefundFailedPayload(refundID, orderID, 150000),
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	// 2 admins (no user notification — admin-only)
	if len(recipients) != 2 {
		t.Fatalf("insert count = %d, want 2 admins", len(recipients))
	}
	adminSet := map[uuid.UUID]bool{admin1: true, admin2: true}
	for _, r := range recipients {
		if !adminSet[r] {
			t.Errorf("unexpected recipient %s", r)
		}
	}
}

func TestMoneyRefundFailed_ZeroReviewers_NoError(t *testing.T) {
	refundID := uuid.New()
	orderID := uuid.New()

	dbCalls := 0
	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			dbCalls++
			tx := &mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, _ ...any) pgx.Row {
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(tx)
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{
		users: map[string][]uuid.UUID{}, // no reviewers
	})

	err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "money.refund_failed", Payload: makeRefundFailedPayload(refundID, orderID, 50000),
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if dbCalls != 0 {
		t.Errorf("WithTx called %d times, want 0 (no reviewers = no inserts)", dbCalls)
	}
}

func TestMoneyRefundFailed_CapabilityLookupError_ReturnsError(t *testing.T) {
	refundID := uuid.New()
	orderID := uuid.New()

	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			tx := &mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, _ ...any) pgx.Row {
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(tx)
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{
		err: fmt.Errorf("connection refused"),
	})

	err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "money.refund_failed", Payload: makeRefundFailedPayload(refundID, orderID, 100000),
	})
	if err == nil {
		t.Fatal("expected error for capability lookup failure, got nil")
	}
	if !strings.Contains(err.Error(), "list admins by capability") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestMoneyRefundFailed_TotalFanoutFailure_ReturnsError(t *testing.T) {
	refundID := uuid.New()
	orderID := uuid.New()
	admin1 := uuid.New()

	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, _ func(dbpkg.Tx) error) error {
			return fmt.Errorf("db connection lost")
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{
		users: map[string][]uuid.UUID{
			"governance.alert.read": {admin1},
		},
	})

	err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "money.refund_failed", Payload: makeRefundFailedPayload(refundID, orderID, 100000),
	})
	if err == nil {
		t.Fatal("expected error for total admin fanout failure, got nil")
	}
	if !strings.Contains(err.Error(), "1 of 1 admin fanout inserts failed") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestMoneyRefundFailed_PartialFanoutFailure_Retries(t *testing.T) {
	refundID := uuid.New()
	orderID := uuid.New()
	admin1 := uuid.New()
	admin2 := uuid.New()

	callCount := 0
	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			callCount++
			if callCount == 1 {
				// First admin insert fails
				return fmt.Errorf("transient error")
			}
			// Second admin succeeds
			tx := &mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, _ ...any) pgx.Row {
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(tx)
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{
		users: map[string][]uuid.UUID{
			"governance.alert.read": {admin1, admin2},
		},
	})

	err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "money.refund_failed", Payload: makeRefundFailedPayload(refundID, orderID, 75000),
	})
	if err == nil {
		t.Fatal("partial fanout failure must return error for outbox retry, got nil")
	}
	if callCount != 2 {
		t.Errorf("WithTx calls = %d, want 2", callCount)
	}
}

func TestMoneyRefundFailed_ReplayIdempotent(t *testing.T) {
	refundID := uuid.New()
	orderID := uuid.New()
	admin1 := uuid.New()

	insertCount := 0
	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			tx := &mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, _ ...any) pgx.Row {
					insertCount++
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(tx)
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{
		users: map[string][]uuid.UUID{
			"governance.alert.read": {admin1},
		},
	})

	event := platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "money.refund_failed", Payload: makeRefundFailedPayload(refundID, orderID, 30000),
	}

	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("first Handle() error = %v", err)
	}
	if err := h.Handle(context.Background(), event); err != nil {
		t.Fatalf("replay Handle() error = %v", err)
	}

	// 2 deliveries × 1 admin = 2 inserts. DB dedup handles actual duplicates.
	if insertCount != 2 {
		t.Errorf("insertCount = %d, want 2", insertCount)
	}
}

func TestMoneyRefundFailed_OtherMoneyEventsNoFanout(t *testing.T) {
	// Proves that other money.* events (money.released, money.refund_pending,
	// money.refund_succeeded) are NOT handled by the notification handler.
	// Only money.refund_failed gets admin fanout.
	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			t.Fatal("should not attempt DB insert for unhandled money.* event")
			return nil
		},
	}

	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{
		users: map[string][]uuid.UUID{
			"governance.alert.read": {uuid.New()},
		},
	})

	otherPayload, _ := json.Marshal(map[string]interface{}{
		"order_id": uuid.New(),
		"amount":   100000,
	})

	for _, eventType := range []string{"money.released", "money.refund_pending", "money.refund_succeeded"} {
		err := h.Handle(context.Background(), platformevent.OutboxEvent{
			ID: uuid.New(), EventType: eventType, Payload: otherPayload,
		})
		if err != nil {
			t.Fatalf("Handle(%s) error = %v", eventType, err)
		}
	}
}

func TestInsert_DedupReturnsNil(t *testing.T) {
	// Verify that ON CONFLICT DO NOTHING (ErrNoRows from Scan) is treated as
	// success, not as an error. This is the dedup safety net for outbox replay.
	inserter := notificationrepository.NewNotificationRepository()

	dedupTx := &mockTxForNotification{
		QueryRowFunc: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return &mockRowForNotification{err: pgx.ErrNoRows}
		},
	}

	id, inserted, err := inserter.Insert(
		context.Background(), dedupTx,
		notificationentity.NewNotification(uuid.New(), notificationentity.SystemActor(), "withdrawal.requested", uuid.New(), map[string]interface{}{"test": true}),
	)
	if err != nil {
		t.Fatalf("dedup insert should return nil error, got: %v", err)
	}
	if inserted {
		t.Error("dedup insert must report inserted=false")
	}
	if id != uuid.Nil {
		t.Errorf("dedup insert should return uuid.Nil, got: %v", id)
	}
}

// =============================================================================
// MISSING CRITICAL NOTIFICATIONS: auction.bid.placed
// =============================================================================

func TestNotificationEventHandler_HandleRefundApproved(t *testing.T) {
	log := zaptest.NewLogger(t)

	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	refundID := uuid.New()

	payload, _ := json.Marshal(map[string]interface{}{
		"refund_id": refundID.String(),
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": sellerID.String(),
		"status":    "seller_approved",
	})

	var insertedRecipientID, insertedActorID uuid.UUID
	var insertedType string
	var insertedEntityID uuid.UUID

	mockDB := &mockDBForNotification{
		WithTxFunc: func(ctx context.Context, fn func(tx dbpkg.Tx) error) error {
			mockTx := &mockTxForNotification{
				QueryRowFunc: func(ctx context.Context, sql string, args ...any) pgx.Row {
					if len(args) >= 6 {
						insertedRecipientID = insertArg(args).Recipient
						insertedActorID = insertArg(args).ActorIDValue()
						insertedType = insertArg(args).TypeString()
						insertedEntityID = insertArg(args).EntityID
					}
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(mockTx)
		},
	}

	inserter := notificationrepository.NewNotificationRepository()
	handler := NewNotificationEventHandler(mockDB, &mockBlockCheckerForNotification{}, inserter, &mockPushSenderForNotification{}, &mockAccountStatusCheckerForNotification{}, log)

	err := handler.Handle(context.Background(), platformevent.OutboxEvent{
		ID:            uuid.New(),
		AggregateType: "refund",
		AggregateID:   refundID,
		EventType:     "refund.approved",
		Payload:       payload,
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	if insertedRecipientID != buyerID {
		t.Errorf("recipient_id = %s, want buyer %s", insertedRecipientID, buyerID)
	}
	if insertedActorID != sellerID {
		t.Errorf("actor_id = %s, want seller %s", insertedActorID, sellerID)
	}
	if insertedType != "refund.approved" {
		t.Errorf("type = %s, want refund.approved", insertedType)
	}
	if insertedEntityID != orderID {
		t.Errorf("entity_id = %s, want order %s", insertedEntityID, orderID)
	}
}

// TestNotificationEventHandler_HandleRefundRejected tests handling refund.rejected events.
// Seller rejects refund → buyer gets notified.
func TestNotificationEventHandler_HandleRefundRejected(t *testing.T) {
	log := zaptest.NewLogger(t)

	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	refundID := uuid.New()

	payload, _ := json.Marshal(map[string]interface{}{
		"refund_id": refundID.String(),
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": sellerID.String(),
		"status":    "seller_rejected",
	})

	var insertedRecipientID, insertedActorID uuid.UUID
	var insertedType string
	var insertedEntityID uuid.UUID

	mockDB := &mockDBForNotification{
		WithTxFunc: func(ctx context.Context, fn func(tx dbpkg.Tx) error) error {
			mockTx := &mockTxForNotification{
				QueryRowFunc: func(ctx context.Context, sql string, args ...any) pgx.Row {
					if len(args) >= 6 {
						insertedRecipientID = insertArg(args).Recipient
						insertedActorID = insertArg(args).ActorIDValue()
						insertedType = insertArg(args).TypeString()
						insertedEntityID = insertArg(args).EntityID
					}
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			}
			return fn(mockTx)
		},
	}

	inserter := notificationrepository.NewNotificationRepository()
	handler := NewNotificationEventHandler(mockDB, &mockBlockCheckerForNotification{}, inserter, &mockPushSenderForNotification{}, &mockAccountStatusCheckerForNotification{}, log)

	err := handler.Handle(context.Background(), platformevent.OutboxEvent{
		ID:            uuid.New(),
		AggregateType: "refund",
		AggregateID:   refundID,
		EventType:     "refund.rejected",
		Payload:       payload,
	})
	if err != nil {
		t.Fatalf("Handle() error = %v", err)
	}

	if insertedRecipientID != buyerID {
		t.Errorf("recipient_id = %s, want buyer %s", insertedRecipientID, buyerID)
	}
	if insertedActorID != sellerID {
		t.Errorf("actor_id = %s, want seller %s", insertedActorID, sellerID)
	}
	if insertedType != "refund.rejected" {
		t.Errorf("type = %s, want refund.rejected", insertedType)
	}
	if insertedEntityID != orderID {
		t.Errorf("entity_id = %s, want order %s", insertedEntityID, orderID)
	}
}

// TestNotificationEventHandler_RefundApproved_InvalidPayload tests invalid JSON.
func TestNotificationEventHandler_RefundApproved_InvalidPayload(t *testing.T) {
	log := zaptest.NewLogger(t)

	mockDB := &mockDBForNotification{}
	inserter := notificationrepository.NewNotificationRepository()
	handler := NewNotificationEventHandler(mockDB, &mockBlockCheckerForNotification{}, inserter, nil, &mockAccountStatusCheckerForNotification{}, log)

	err := handler.Handle(context.Background(), platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "refund.approved",
		Payload:   []byte(`{invalid json`),
	})
	if err == nil {
		t.Fatal("expected error for invalid JSON, got nil")
	}
}

// TestNotificationEventHandler_RefundRejected_InvalidOrderID tests invalid order_id.
func TestNotificationEventHandler_RefundRejected_InvalidOrderID(t *testing.T) {
	log := zaptest.NewLogger(t)

	payload, _ := json.Marshal(map[string]interface{}{
		"refund_id": uuid.New().String(),
		"order_id":  "not-a-uuid",
		"buyer_id":  uuid.New().String(),
		"seller_id": uuid.New().String(),
		"status":    "seller_rejected",
	})

	mockDB := &mockDBForNotification{}
	inserter := notificationrepository.NewNotificationRepository()
	handler := NewNotificationEventHandler(mockDB, &mockBlockCheckerForNotification{}, inserter, nil, &mockAccountStatusCheckerForNotification{}, log)

	err := handler.Handle(context.Background(), platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: "refund.rejected",
		Payload:   payload,
	})
	if err == nil {
		t.Fatal("expected error for invalid order_id, got nil")
	}
}

// =============================================================================
// N4-A1: ORDER LIFECYCLE BYPASS MIGRATION TESTS
// Proves that migrated handlers correctly use insertNotificationWithPolicy:
//   - dual-notification handlers still notify both parties
//   - dual-push for order.created and order.completed (buyer push was missing pre-N4)
//   - blocked actor relationship anonymizes actorID (CommerceCritical)
//   - unblocked actor preserved
//   - delivery log invoked
//   - support.ticket.user_responded routes to admin recipient
// =============================================================================

// multiInsertDB captures every notifications INSERT, in order, for multi-recipient handlers.
type multiInsertDB struct {
	mu      sync.Mutex
	records []n4InsertRecord
}

type n4InsertRecord struct {
	recipient    uuid.UUID
	actor        uuid.UUID // uuid.Nil for system/anonymized actors
	actorKind    notificationentity.ActorKind
	actorDisplay string
	notifType    string
	data         map[string]any
}

func (d *multiInsertDB) WithTx(_ context.Context, fn func(dbpkg.Tx) error) error {
	tx := &mockTxForNotification{
		QueryRowFunc: func(_ context.Context, _ string, args ...any) pgx.Row {
			if arg := insertArg(args); arg.ID != uuid.Nil {
				d.mu.Lock()
				d.records = append(d.records, n4InsertRecord{
					recipient:    arg.Recipient,
					actor:        arg.ActorIDValue(),
					actorKind:    arg.ActorKind,
					actorDisplay: arg.Display,
					notifType:    arg.TypeString(),
					data:         arg.Data,
				})
				d.mu.Unlock()
			}
			return &mockRowForNotification{scanValue: uuid.New()}
		},
	}
	return fn(tx)
}

func (d *multiInsertDB) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.records)
}

func (d *multiInsertDB) at(i int) n4InsertRecord {
	d.mu.Lock()
	defer d.mu.Unlock()
	if i >= len(d.records) {
		return n4InsertRecord{}
	}
	return d.records[i]
}

// pushCountSender counts SendNotification calls. Uses WaitGroup for synchronisation
// because order.created / order.completed fire the buyer push in a goroutine.
type pushCountSender struct {
	mu    sync.Mutex
	wg    sync.WaitGroup
	count int
}

func (p *pushCountSender) SendNotification(_ context.Context, _ interface{}, _ interface{}, _, _ string) error {
	p.mu.Lock()
	p.count++
	p.mu.Unlock()
	p.wg.Done()
	return nil
}

func (p *pushCountSender) pushCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}

// buildN4Handler constructs a handler with active account status and configurable block/push/logger.
func buildN4Handler(t *testing.T, db *multiInsertDB, block BlockChecker, push PushSender, logger DeliveryLogger) *NotificationEventHandler {
	t.Helper()
	h := NewNotificationEventHandler(db, block, notificationrepository.NewNotificationRepository(), push, &mockAccountStatusCheckerForNotification{}, zaptest.NewLogger(t))
	if logger != nil {
		h.SetDeliveryLogger(logger)
	}
	return h
}

func makeOrderPayloadN4(orderID, buyerID, sellerID uuid.UUID) []byte {
	b, _ := json.Marshal(OrderPayload{
		OrderID:  orderID.String(),
		BuyerID:  buyerID.String(),
		SellerID: sellerID.String(),
	})
	return b
}

// =============================================================================
// B1: SELLER TIER + NEGOTIATION.CANCELLED HANDLER TESTS
// =============================================================================

func makeSellerTierPayload(sellerID uuid.UUID, previousTier, newTier string) []byte {
	b, _ := json.Marshal(SellerTierChangedPayload{
		SellerID:     sellerID.String(),
		PreviousTier: previousTier,
		NewTier:      newTier,
		EvaluatedAt:  "2026-05-28T00:00:00Z",
		WindowDays:   90,
	})
	return b
}

func makeNegotiationCancelledPayload(sessionID, buyerID, sellerID, chatRoomID, actorID uuid.UUID) []byte {
	b, _ := json.Marshal(NegotiationPayload{
		SessionID:  sessionID.String(),
		ChatRoomID: chatRoomID.String(),
		BuyerID:    buyerID.String(),
		SellerID:   sellerID.String(),
		ActorID:    actorID.String(),
	})
	return b
}
