//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/realtime"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type orderTransitionActiveStatusChecker struct{}

func (orderTransitionActiveStatusChecker) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (orderTransitionActiveStatusChecker) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (orderTransitionActiveStatusChecker) IsBanned(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

var _ auth.AccountStatusChecker = orderTransitionActiveStatusChecker{}

func orderTransitionIntegrationConn(userID uuid.UUID) *realtime.Connection {
	return &realtime.Connection{
		ID:     uuid.NewString(),
		UserID: userID,
		Send:   make(chan []byte, 8),
		Rooms:  make(map[uuid.UUID]struct{}),
	}
}

func drainOrderTransitionFrames(t *testing.T, conn *realtime.Connection) []realtime.WSEnvelope {
	t.Helper()
	var frames []realtime.WSEnvelope
	for {
		select {
		case raw := <-conn.Send:
			var env realtime.WSEnvelope
			require.NoError(t, json.Unmarshal(raw, &env))
			frames = append(frames, env)
		default:
			return frames
		}
	}
}

// Phase 2B.1 — the canonical outbox consumer delivers order.paid to the buyer
// and seller only, with the outbox row ID as the stable envelope ID.
func TestOrderPaidRealtime_DeliversToBuyerAndSellerOnly(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := dbpkg.NewFromPool(tdb.Pool())
	hub := realtime.NewHub(zap.NewNop())
	dispatcher := realtime.NewDispatcher(hub, orderTransitionActiveStatusChecker{}, zap.NewNop())
	canonicalWorker := NewOutboxWorker(appDB, zap.NewNop(), DefaultOutboxWorkerConfig())
	canonicalWorker.SetupRealtimeHandler(dispatcher)

	orderID := uuid.New()
	buyerID := uuid.New()
	sellerID := uuid.New()
	unrelatedID := uuid.New()
	buyerConn := orderTransitionIntegrationConn(buyerID)
	sellerConn := orderTransitionIntegrationConn(sellerID)
	unrelatedConn := orderTransitionIntegrationConn(unrelatedID)
	hub.Register(buyerConn)
	hub.Register(sellerConn)
	hub.Register(unrelatedConn)

	payload, err := json.Marshal(map[string]any{
		"order_id":          orderID.String(),
		"buyer_id":          buyerID.String(),
		"seller_id":         sellerID.String(),
		"status":            "paid",
		"subtotal":          123456,
		"shipping_total":    7890,
		"commission_amount": 4321,
	})
	require.NoError(t, err)

	eventID := uuid.New()
	_, err = appDB.Pool().Exec(ctx, `
		INSERT INTO outbox (id, aggregate_type, aggregate_id, event_type, event_version, producer, payload, status, retry_count, next_attempt_at, created_at, updated_at, idempotency_key)
		VALUES ($1, 'order', $2, 'order.paid', 1, 'order', $3, 'pending', 0, NOW(), NOW(), NOW(), $4)
	`, eventID, orderID, payload, "phase2b1.order.paid."+eventID.String())
	require.NoError(t, err)

	require.NoError(t, canonicalWorker.ManualProcess(ctx))

	var status string
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status::text FROM outbox WHERE id = $1`, eventID,
	).Scan(&status))
	require.Equal(t, "succeeded", status)

	for name, conn := range map[string]*realtime.Connection{"buyer": buyerConn, "seller": sellerConn} {
		frames := drainOrderTransitionFrames(t, conn)
		require.Len(t, frames, 1, "%s must receive exactly one order.paid frame", name)
		require.Equal(t, realtime.EventTypeOrderUpdated, frames[0].Type)
		require.Equal(t, eventID.String(), frames[0].ID)
		require.Equal(t, orderID.String(), frames[0].Data["order_id"])
		require.Equal(t, "paid", frames[0].Data["status"])
		require.NotContains(t, frames[0].Data, "buyer_id")
		require.NotContains(t, frames[0].Data, "seller_id")
		require.NotContains(t, frames[0].Data, "subtotal")
		require.NotContains(t, frames[0].Data, "shipping_total")
		require.NotContains(t, frames[0].Data, "commission_amount")
	}
	require.Empty(t, drainOrderTransitionFrames(t, unrelatedConn))

	// A second pass must not resurrect a succeeded event.
	require.NoError(t, canonicalWorker.ManualProcess(ctx))
	require.Empty(t, drainOrderTransitionFrames(t, buyerConn))
	require.Empty(t, drainOrderTransitionFrames(t, sellerConn))
}

// Phase 2B.1 — duplicate order.paid delivery with the same outbox row keeps
// the same envelope identity.
func TestOrderPaidRealtime_RetryKeepsStableEnvelopeID(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := dbpkg.NewFromPool(tdb.Pool())
	hub := realtime.NewHub(zap.NewNop())
	dispatcher := realtime.NewDispatcher(hub, orderTransitionActiveStatusChecker{}, zap.NewNop())
	canonicalWorker := NewOutboxWorker(appDB, zap.NewNop(), DefaultOutboxWorkerConfig())
	canonicalWorker.SetupRealtimeHandler(dispatcher)

	orderID := uuid.New()
	buyerID := uuid.New()
	sellerID := uuid.New()
	buyerConn := orderTransitionIntegrationConn(buyerID)
	hub.Register(buyerConn)

	payload, err := json.Marshal(map[string]any{
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": sellerID.String(),
		"status":    "paid",
	})
	require.NoError(t, err)

	eventID := uuid.New()
	eventType := events.EventOrderPaid
	realtimeEffect := NewRealtimeEffect(dispatcher, zap.NewNop())
	for i := 0; i < 2; i++ {
		require.NoError(t, realtimeEffect.Handle(ctx, platformevent.OutboxEvent{
			ID:        eventID,
			EventType: eventType,
			Payload:   payload,
		}))
	}

	frames := drainOrderTransitionFrames(t, buyerConn)
	require.Len(t, frames, 2)
	require.Equal(t, eventID.String(), frames[0].ID)
	require.Equal(t, eventID.String(), frames[1].ID)
}
