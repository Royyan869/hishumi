//go:build integration

// Package consumer_test proves the WIRED canonical sold/withdrawn consumer
// against a real database.
//
// Owner truth (Step 7A): when a listing becomes unavailable, the SAME closure
// rule applies to SOLD and WITHDRAWN:
//   - active                            -> cancelled
//   - accepted AND order_id IS NULL     -> cancelled
//   - accepted AND order_id IS NOT NULL -> preserved
//   - terminal (cancelled/expired)      -> preserved
//
// The consumer is exercised through its registered entry point
// (ForSaleLifecycleEventHandler.Handle with the real event type), not through a
// private helper.
//
// Run: go test -tags integration ./internal/commerce/negotiation/consumer/
package consumer_test

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsaleImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	negotiationConsumer "github.com/hishumi/backend/internal/commerce/negotiation/consumer"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationRepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productInfraRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	chatInfraApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatImpl "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/realtime"
	socialInfraRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/hishumi/backend/pkg/testdb"
	"go.uber.org/zap"
)

func strPtr(s string) *string { return &s }

// lifecycleHarness bundles the real, DB-backed dependencies of the wired
// sold/withdrawn consumer.
type lifecycleHarness struct {
	tdb         *testdb.TestDB
	appDB       *db.DB
	handler     *negotiationConsumer.ForSaleLifecycleEventHandler
	chatService *chatInfraApp.Service
	negotiation negotiationRepo.Repository
	chat        chatRepo.Repository
	forSale     *forsaleImpl.ForSaleRepositoryImpl
}

func setupLifecycleHarness(t *testing.T) (*lifecycleHarness, func()) {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	appDB := db.NewFromPool(tdb.Pool())

	chatService := chatInfraApp.NewService(
		appDB,
		chatImpl.NewChatRepository(),
		socialInfraRepo.NewSocialRepository(),
		outboxRepo.NewOutboxRepository(appDB),
		rate.NewRateLimiter(),
		nil,
		nil,
		nil,
		zap.NewNop(),
	)

	handler := negotiationConsumer.NewForSaleLifecycleEventHandler(appDB, zap.NewNop())

	return &lifecycleHarness{
		tdb:         tdb,
		appDB:       appDB,
		handler:     handler,
		chatService: chatService,
		negotiation: negotiationImpl.NewNegotiationRepository(),
		chat:        chatImpl.NewChatRepository(),
		forSale:     forsaleImpl.NewForSaleRepository(),
	}, cleanup
}

func insertLifecycleUser(t *testing.T, ctx context.Context, h *lifecycleHarness) uuid.UUID {
	t.Helper()
	uid := uuid.New()
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, 'active', NOW(), NOW())
	`, uid, uid.String(), uid.String()+"@test.invalid")
	require.NoError(t, err)
	return uid
}

func insertLifecycleDirectRoom(t *testing.T, ctx context.Context, h *lifecycleHarness, a, b uuid.UUID) uuid.UUID {
	t.Helper()
	room := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, a, b)
	require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
		return h.chat.CreateRoom(ctx, tx, room)
	}))
	return room.ID
}

func insertLifecycleForSale(t *testing.T, ctx context.Context, h *lifecycleHarness, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	product := &productEntity.Product{
		Gender:          strPtr("unknown"),
		SellerID:        sellerID,
		Title:           "Lifecycle Fixture Koi",
		Description:     "for_sale lifecycle consumer fixture",
		MediaURLs:       []productEntity.ProductMedia{{URL: "https://picsum.photos/seed/lifecycle-fixture/800/600"}},
		VarietyCustom:   strPtr("Kohaku"),
		PreparationTime: string(forsaleEntity.PreparationTime1To3Days),
		SellingSurface:  productEntity.SellingSurfaceForSale,
	}
	var saleID uuid.UUID
	require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
		if err := productInfraRepo.NewProductRepository().Create(ctx, tx, product); err != nil {
			return err
		}
		sale, err := forsaleEntity.NewForSaleSurface(
			sellerID, money.New(500000), forsaleEntity.InventoryModelUnique, 1, true,
		)
		if err != nil {
			return err
		}
		sale.ProductID = product.ID
		sale.Product = product
		if err := h.forSale.Create(ctx, tx, sale); err != nil {
			return err
		}
		saleID = sale.ID
		return nil
	}))
	return saleID
}

// markForSaleUnavailable mirrors the canonical producer transition so the
// consumer fixture is not "sold/withdrawn" only by event name.
func markForSaleUnavailable(t *testing.T, ctx context.Context, h *lifecycleHarness, forSaleID uuid.UUID, eventType string) {
	t.Helper()
	switch eventType {
	case platformevents.EventForSaleSold:
		require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				UPDATE for_sales
				SET status='sold', quantity_available=0, sold_at=NOW(),
				    lifecycle_seq = lifecycle_seq + 1, updated_at=NOW()
				WHERE id=$1
			`, forSaleID)
			return err
		}))
	case platformevents.EventForSaleWithdrawn:
		require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
			sale, err := h.forSale.GetForUpdate(ctx, tx, forSaleID)
			if err != nil {
				return err
			}
			if err := sale.MarkWithdrawn(); err != nil {
				return err
			}
			return h.forSale.UpdateStatus(ctx, tx, sale)
		}))
	default:
		t.Fatalf("unsupported fixture event type: %s", eventType)
	}
}

func insertLifecycleOrder(t *testing.T, ctx context.Context, h *lifecycleHarness, buyerID, sellerID, forSaleID uuid.UUID) uuid.UUID {
	t.Helper()
	orderID := uuid.New()
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id, quantity, unit_price,
			subtotal, shipping_total, commission_percent, commission_amount, status,
			created_at, updated_at, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		)
		VALUES ($1, $2, $3, 'for_sale', $4, 1, 400000, 400000, 0, 5, 20000, 'pending_payment', NOW(), NOW(), 'Lifecycle Seed Store',
			'Lifecycle Seller', '081234567890', 'Lifecycle Buyer', '081298765432')
	`, orderID, buyerID, sellerID, forSaleID)
	require.NoError(t, err)
	return orderID
}

func insertLifecycleSession(
	t *testing.T,
	ctx context.Context,
	h *lifecycleHarness,
	forSaleID, buyerID, sellerID, roomID uuid.UUID,
	status negotiationEntity.NegotiationStatus,
	orderID *uuid.UUID,
) *negotiationEntity.NegotiationSession {
	t.Helper()
	session := negotiationEntity.NewNegotiationSession(
		negotiationEntity.NegotiationResourceForSale, forSaleID, buyerID, sellerID,
	)
	session.SetChatRoomID(roomID)
	require.NoError(t, session.SetCurrentPrice(400000))

	switch status {
	case negotiationEntity.NegotiationStatusAccepted:
		require.NoError(t, session.AcceptWithPrice())
	case negotiationEntity.NegotiationStatusCancelled:
		require.NoError(t, session.Cancel())
	case negotiationEntity.NegotiationStatusExpired:
		require.NoError(t, session.Expire())
	case negotiationEntity.NegotiationStatusActive:
		// no transition
	default:
		t.Fatalf("unsupported fixture session status: %s", status)
	}

	if orderID != nil {
		session.OrderID = orderID
	}

	require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
		return h.negotiation.CreateSession(ctx, tx, session)
	}))
	if orderID != nil {
		require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
			return h.negotiation.UpdateSession(ctx, tx, session)
		}))
	}
	return session
}

func countLifecycleSystemMessages(t *testing.T, ctx context.Context, h *lifecycleHarness, roomID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
		messages, err := h.chat.ListMessagesByRoom(ctx, tx, roomID, nil, nil, 100)
		if err != nil {
			return err
		}
		for _, m := range messages {
			if m.MessageType == chatEntity.MessageTypeSystem {
				count++
			}
		}
		return nil
	}))
	return count
}

type forSaleClosedObligation struct {
	ID         uuid.UUID
	SessionID  uuid.UUID
	Status     string
	RetryCount int
	Payload    []byte
}

func listForSaleClosedObligations(t *testing.T, ctx context.Context, h *lifecycleHarness) []forSaleClosedObligation {
	t.Helper()

	rows, err := h.tdb.Pool().Query(ctx, `
		SELECT id, aggregate_id, status::text, retry_count, payload
		FROM outbox
		WHERE event_type = 'negotiation.for_sale_closed_message'
		ORDER BY created_at, id
	`)
	require.NoError(t, err)
	defer rows.Close()

	var obligations []forSaleClosedObligation
	for rows.Next() {
		var o forSaleClosedObligation
		require.NoError(t, rows.Scan(&o.ID, &o.SessionID, &o.Status, &o.RetryCount, &o.Payload))
		obligations = append(obligations, o)
	}
	require.NoError(t, rows.Err())
	return obligations
}

func countObligationsForSession(t *testing.T, obligations []forSaleClosedObligation, sessionID uuid.UUID) int {
	t.Helper()
	count := 0
	for _, o := range obligations {
		if o.SessionID == sessionID {
			count++
		}
	}
	return count
}

type recordedPush struct {
	Notification map[string]interface{}
	Title        string
	Body         string
}

// recordingPushSender captures canonical push dispatches without contacting
// FCM. It is safe for the notification handler's async push goroutine.
type recordingPushSender struct {
	mu    sync.Mutex
	calls []recordedPush
}

func (s *recordingPushSender) SendNotification(
	_ context.Context,
	_ interface{},
	notification interface{},
	title, body string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, _ := notification.(map[string]interface{})
	s.calls = append(s.calls, recordedPush{Notification: n, Title: title, Body: body})
	return nil
}

func (s *recordingPushSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func (s *recordingPushSender) last() recordedPush {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.calls) == 0 {
		return recordedPush{}
	}
	return s.calls[len(s.calls)-1]
}

func runClosedMessageWorker(
	t *testing.T,
	ctx context.Context,
	h *lifecycleHarness,
	sender negotiationConsumer.ForSaleClosedMessageSender,
) {
	t.Helper()
	runClosedMessageWorkerWithPush(t, ctx, h, sender, &recordingPushSender{})
}

func runClosedMessageWorkerWithPush(
	t *testing.T,
	ctx context.Context,
	h *lifecycleHarness,
	sender negotiationConsumer.ForSaleClosedMessageSender,
	pushSender worker.PushSender,
) {
	t.Helper()

	cfg := worker.DefaultOutboxWorkerConfig()
	// Long base backoff keeps a failed obligation out of the second helper pass
	// (which exists to deliver fanout events). Retry proofs reset
	// next_attempt_at explicitly.
	cfg.BaseBackoff = time.Hour
	cfg.MaxAttempts = 3
	w := worker.NewOutboxWorker(h.appDB, zap.NewNop(), cfg)
	w.SetupNegotiationClosedMessageHandler(sender)
	w.SetupNotificationHandlers(h.appDB, nil, pushSender, nil, nil)
	// The canonical worker also owns the WebSocket effect. Without this, the
	// realtime rows created by the first pass would be claimed by the same
	// consumer and fail as unhandled — there is no second worker to rescue them.
	realtimeHub := realtime.NewHub(zap.NewNop())
	w.SetupRealtimeHandler(realtime.NewDispatcher(
		realtimeHub,
		auth.NewAccountStatusCheckerDB(h.appDB),
		zap.NewNop(),
	))
	// First pass: deliver the closure obligation, which writes the message and
	// its fanout events. Second pass: deliver the fanout events created by the
	// first pass.
	require.NoError(t, w.ManualProcess(ctx))
	require.NoError(t, w.ManualProcess(ctx))
}

func getLifecycleSessionByRoom(t *testing.T, ctx context.Context, h *lifecycleHarness, roomID uuid.UUID) *negotiationEntity.NegotiationSession {
	t.Helper()
	var session *negotiationEntity.NegotiationSession
	require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		session, err = h.negotiation.GetLatestSessionByChatRoomID(ctx, tx, roomID)
		return err
	}))
	return session
}

func lifecyclePayload(forSaleID, sellerID, buyerID, status string, seq ...int64) []byte {
	lifecycleSeq := int64(1)
	if len(seq) > 0 {
		lifecycleSeq = seq[0]
	}
	payload := `{"for_sale_id":"` + forSaleID + `","seller_id":"` + sellerID + `","status":"` + status + `","lifecycle_seq":` + strconv.FormatInt(lifecycleSeq, 10)
	if buyerID != "" {
		payload += `,"buyer_id":"` + buyerID + `"`
	}
	return []byte(payload + `}`)
}

// handleLifecycleEvent invokes the SAME entry point the outbox dispatcher uses.
func handleLifecycleEvent(
	t *testing.T,
	ctx context.Context,
	h *lifecycleHarness,
	eventType string,
	payload []byte,
) {
	t.Helper()
	require.NoError(t, h.handler.Handle(ctx, platformevent.OutboxEvent{
		EventType: eventType,
		Payload:   payload,
	}))
}

// TestForSaleLifecycle_WiredConsumer_ClosesOnlyUnavailableSessions is the
// canonical matrix for BOTH event types. It also proves idempotent re-delivery.
func TestForSaleLifecycle_WiredConsumer_ClosesOnlyUnavailableSessions(t *testing.T) {
	cases := []struct {
		name      string
		eventType string
		status    string
	}{
		{name: "SOLD", eventType: platformevents.EventForSaleSold, status: "sold"},
		{name: "WITHDRAWN", eventType: platformevents.EventForSaleWithdrawn, status: "withdrawn"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			h, cleanup := setupLifecycleHarness(t)
			defer cleanup()

			seller := insertLifecycleUser(t, ctx, h)
			activeBuyer := insertLifecycleUser(t, ctx, h)
			acceptedBuyer := insertLifecycleUser(t, ctx, h)
			orderedBuyer := insertLifecycleUser(t, ctx, h)
			cancelledBuyer := insertLifecycleUser(t, ctx, h)
			expiredBuyer := insertLifecycleUser(t, ctx, h)
			otherListingBuyer := insertLifecycleUser(t, ctx, h)

			forSaleID := insertLifecycleForSale(t, ctx, h, seller)
			otherForSaleID := insertLifecycleForSale(t, ctx, h, seller)
			markForSaleUnavailable(t, ctx, h, forSaleID, tc.eventType)

			activeRoom := insertLifecycleDirectRoom(t, ctx, h, activeBuyer, seller)
			acceptedRoom := insertLifecycleDirectRoom(t, ctx, h, acceptedBuyer, seller)
			orderedRoom := insertLifecycleDirectRoom(t, ctx, h, orderedBuyer, seller)
			cancelledRoom := insertLifecycleDirectRoom(t, ctx, h, cancelledBuyer, seller)
			expiredRoom := insertLifecycleDirectRoom(t, ctx, h, expiredBuyer, seller)
			otherRoom := insertLifecycleDirectRoom(t, ctx, h, otherListingBuyer, seller)

			activeSession := insertLifecycleSession(t, ctx, h, forSaleID, activeBuyer, seller, activeRoom,
				negotiationEntity.NegotiationStatusActive, nil)
			acceptedSession := insertLifecycleSession(t, ctx, h, forSaleID, acceptedBuyer, seller, acceptedRoom,
				negotiationEntity.NegotiationStatusAccepted, nil)

			orderID := insertLifecycleOrder(t, ctx, h, orderedBuyer, seller, forSaleID)
			orderedSession := insertLifecycleSession(t, ctx, h, forSaleID, orderedBuyer, seller, orderedRoom,
				negotiationEntity.NegotiationStatusAccepted, &orderID)

			cancelledSession := insertLifecycleSession(t, ctx, h, forSaleID, cancelledBuyer, seller, cancelledRoom,
				negotiationEntity.NegotiationStatusCancelled, nil)
			expiredSession := insertLifecycleSession(t, ctx, h, forSaleID, expiredBuyer, seller, expiredRoom,
				negotiationEntity.NegotiationStatusExpired, nil)
			otherSession := insertLifecycleSession(t, ctx, h, otherForSaleID, otherListingBuyer, seller, otherRoom,
				negotiationEntity.NegotiationStatusActive, nil)

			buyerID := ""
			if tc.eventType == platformevents.EventForSaleSold {
				buyerID = orderedBuyer.String()
			}
			payload := lifecyclePayload(forSaleID.String(), seller.String(), buyerID, tc.status)

			handleLifecycleEvent(t, ctx, h, tc.eventType, payload)

			// Step 7C: closure committed the durable delivery obligations in the
			// SAME transaction, but no message exists until the outbox consumer
			// runs. This is the crash-safe boundary.
			require.Zero(t, countLifecycleSystemMessages(t, ctx, h, activeRoom))
			obligations := listForSaleClosedObligations(t, ctx, h)
			require.Equal(t, 2, len(obligations),
				"only the two actually-closed sessions may produce obligations")
			for _, o := range obligations {
				require.Equal(t, "pending", o.Status)
			}
			require.Equal(t, 1, countObligationsForSession(t, obligations, activeSession.ID))
			require.Equal(t, 1, countObligationsForSession(t, obligations, acceptedSession.ID))
			require.Equal(t, 0, countObligationsForSession(t, obligations, orderedSession.ID))
			require.Equal(t, 0, countObligationsForSession(t, obligations, cancelledSession.ID))
			require.Equal(t, 0, countObligationsForSession(t, obligations, expiredSession.ID))
			require.Equal(t, 0, countObligationsForSession(t, obligations, otherSession.ID))

			runClosedMessageWorker(t, ctx, h, h.chatService)

			require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
				getLifecycleSessionByRoom(t, ctx, h, activeRoom).Status,
				"active session must be closed")
			require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
				getLifecycleSessionByRoom(t, ctx, h, acceptedRoom).Status,
				"accepted session without order must be closed")

			afterOrdered := getLifecycleSessionByRoom(t, ctx, h, orderedRoom)
			require.Equal(t, negotiationEntity.NegotiationStatusAccepted, afterOrdered.Status,
				"accepted session with order must be preserved")
			require.NotNil(t, afterOrdered.OrderID)
			require.Equal(t, orderID, *afterOrdered.OrderID)
			require.WithinDuration(t, orderedSession.UpdatedAt, afterOrdered.UpdatedAt, time.Second,
				"ordered session must not be mutated")

			afterCancelled := getLifecycleSessionByRoom(t, ctx, h, cancelledRoom)
			require.Equal(t, negotiationEntity.NegotiationStatusCancelled, afterCancelled.Status)
			require.WithinDuration(t, cancelledSession.UpdatedAt, afterCancelled.UpdatedAt, time.Second,
				"terminal cancelled session must not be mutated")

			afterExpired := getLifecycleSessionByRoom(t, ctx, h, expiredRoom)
			require.Equal(t, negotiationEntity.NegotiationStatusExpired, afterExpired.Status)
			require.WithinDuration(t, expiredSession.UpdatedAt, afterExpired.UpdatedAt, time.Second,
				"terminal expired session must not be mutated")

			afterOther := getLifecycleSessionByRoom(t, ctx, h, otherRoom)
			require.Equal(t, negotiationEntity.NegotiationStatusActive, afterOther.Status,
				"session for another listing must not be affected")
			require.WithinDuration(t, otherSession.UpdatedAt, afterOther.UpdatedAt, time.Second)

			require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, activeRoom))
			require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, acceptedRoom))
			require.Equal(t, 0, countLifecycleSystemMessages(t, ctx, h, orderedRoom),
				"a preserved ordered session must not receive a closure message")
			require.Equal(t, 0, countLifecycleSystemMessages(t, ctx, h, cancelledRoom))
			require.Equal(t, 0, countLifecycleSystemMessages(t, ctx, h, expiredRoom))
			require.Equal(t, 0, countLifecycleSystemMessages(t, ctx, h, otherRoom))

			// IDEMPOTENCY: process the exact same event again. No status may
			// change, no new obligation, and no duplicate "closed" message.
			obligationsBeforeRedelivery := len(listForSaleClosedObligations(t, ctx, h))
			handleLifecycleEvent(t, ctx, h, tc.eventType, payload)
			require.Equal(t, obligationsBeforeRedelivery, len(listForSaleClosedObligations(t, ctx, h)),
				"event redelivery must not create a duplicate delivery obligation")

			// Replaying the already-succeeded obligations must still not create a
			// second chat message (deterministic chat idempotency key).
			runClosedMessageWorker(t, ctx, h, h.chatService)

			require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
				getLifecycleSessionByRoom(t, ctx, h, activeRoom).Status)
			require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
				getLifecycleSessionByRoom(t, ctx, h, acceptedRoom).Status)
			require.Equal(t, negotiationEntity.NegotiationStatusAccepted,
				getLifecycleSessionByRoom(t, ctx, h, orderedRoom).Status)
			require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
				getLifecycleSessionByRoom(t, ctx, h, cancelledRoom).Status)
			require.Equal(t, negotiationEntity.NegotiationStatusExpired,
				getLifecycleSessionByRoom(t, ctx, h, expiredRoom).Status)
			require.Equal(t, negotiationEntity.NegotiationStatusActive,
				getLifecycleSessionByRoom(t, ctx, h, otherRoom).Status)

			require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, activeRoom),
				"re-delivery must not duplicate closure messages")
			require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, acceptedRoom),
				"re-delivery must not duplicate closure messages")
			require.Equal(t, 0, countLifecycleSystemMessages(t, ctx, h, orderedRoom))
		})
	}
}

// TestForSaleWithdrawn_RestoreDoesNotReactivateClosedSessions proves the
// moderation restore path cannot resurrect a closed negotiation. The listing
// returns to active, but the old session stays terminal.
func TestForSaleWithdrawn_RestoreDoesNotReactivateClosedSessions(t *testing.T) {
	ctx := context.Background()
	h, cleanup := setupLifecycleHarness(t)
	defer cleanup()

	seller := insertLifecycleUser(t, ctx, h)
	buyer := insertLifecycleUser(t, ctx, h)
	forSaleID := insertLifecycleForSale(t, ctx, h, seller)
	roomID := insertLifecycleDirectRoom(t, ctx, h, buyer, seller)

	markForSaleUnavailable(t, ctx, h, forSaleID, platformevents.EventForSaleWithdrawn)
	insertLifecycleSession(t, ctx, h, forSaleID, buyer, seller, roomID,
		negotiationEntity.NegotiationStatusActive, nil)

	payload := lifecyclePayload(forSaleID.String(), seller.String(), "", "withdrawn")
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn, payload)
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		getLifecycleSessionByRoom(t, ctx, h, roomID).Status)
	require.Equal(t, 1, len(listForSaleClosedObligations(t, ctx, h)))

	runClosedMessageWorker(t, ctx, h, h.chatService)
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomID))

	// Canonical moderation restore: withdrawn -> active.
	require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
		sale, err := h.forSale.GetForUpdate(ctx, tx, forSaleID)
		if err != nil {
			return err
		}
		if err := sale.MarkActiveFromModeration(); err != nil {
			return err
		}
		return h.forSale.UpdateStatus(ctx, tx, sale)
	}))

	var listingStatus string
	require.NoError(t, h.appDB.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT status FROM for_sales WHERE id=$1`, forSaleID).Scan(&listingStatus)
	}))
	require.Equal(t, string(forsaleEntity.ForSaleStatusActive), listingStatus)

	afterRestore := getLifecycleSessionByRoom(t, ctx, h, roomID)
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled, afterRestore.Status,
		"restore must not reactivate the old terminal session")

	// Re-delivery after restore must remain a no-op.
	handleLifecycleEvent(t, ctx, h, platformevents.EventForSaleWithdrawn, payload)
	require.Equal(t, negotiationEntity.NegotiationStatusCancelled,
		getLifecycleSessionByRoom(t, ctx, h, roomID).Status)
	require.Equal(t, 1, len(listForSaleClosedObligations(t, ctx, h)))
	runClosedMessageWorker(t, ctx, h, h.chatService)
	require.Equal(t, 1, countLifecycleSystemMessages(t, ctx, h, roomID))
}
