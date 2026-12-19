//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/realtime"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// Phase 2B.3 — the canonical outbox consumer delivers order.completed to the
// buyer and seller only, with the outbox row ID as the stable envelope ID and
// no private financial/escrow/release data in the frame.
func TestOrderCompletedRealtime_DeliversToBuyerAndSellerOnly(t *testing.T) {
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
		"status":            "completed",
		"subtotal":          123456,
		"commission_amount": 4321,
		"gross":             123456,
		"commission":        4321,
		"seller_net":        119135,
		"newly_released":    true,
	})
	require.NoError(t, err)

	eventID := uuid.New()
	_, err = appDB.Pool().Exec(ctx, `
		INSERT INTO outbox (id, aggregate_type, aggregate_id, event_type, event_version, producer, payload, status, retry_count, next_attempt_at, created_at, updated_at, idempotency_key)
		VALUES ($1, 'order', $2, 'order.completed', 1, 'order', $3, 'pending', 0, NOW(), NOW(), NOW(), $4)
	`, eventID, orderID, payload, "phase2b3.order.completed."+eventID.String())
	require.NoError(t, err)

	require.NoError(t, canonicalWorker.ManualProcess(ctx))

	var status string
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status::text FROM outbox WHERE id = $1`, eventID,
	).Scan(&status))
	require.Equal(t, "succeeded", status)

	for name, conn := range map[string]*realtime.Connection{"buyer": buyerConn, "seller": sellerConn} {
		frames := drainOrderTransitionFrames(t, conn)
		require.Len(t, frames, 1, "%s must receive exactly one order.completed frame", name)
		require.Equal(t, realtime.EventTypeOrderUpdated, frames[0].Type)
		require.Equal(t, eventID.String(), frames[0].ID)
		require.Equal(t, orderID.String(), frames[0].Data["order_id"])
		require.Equal(t, "completed", frames[0].Data["status"])
		for _, private := range []string{
			"buyer_id", "seller_id", "subtotal", "commission_amount",
			"gross", "commission", "seller_net", "newly_released",
		} {
			require.NotContains(t, frames[0].Data, private)
		}
	}
	require.Empty(t, drainOrderTransitionFrames(t, unrelatedConn))

	// A second pass must not resurrect a succeeded event.
	require.NoError(t, canonicalWorker.ManualProcess(ctx))
	require.Empty(t, drainOrderTransitionFrames(t, buyerConn))
	require.Empty(t, drainOrderTransitionFrames(t, sellerConn))
}

// Phase 2B.3 — repeated delivery of the same outbox row keeps the stable
// envelope identity; consumers deduplicate by that ID.
func TestOrderCompletedRealtime_RetryKeepsStableEnvelopeID(t *testing.T) {
	hub := realtime.NewHub(zap.NewNop())
	buyerID := uuid.New()
	orderID := uuid.New()
	buyerConn := orderTransitionIntegrationConn(buyerID)
	hub.Register(buyerConn)

	dispatcher := realtime.NewDispatcher(hub, orderTransitionActiveStatusChecker{}, zap.NewNop())
	payload, err := json.Marshal(map[string]any{
		"order_id":  orderID.String(),
		"buyer_id":  buyerID.String(),
		"seller_id": uuid.NewString(),
		"status":    "completed",
	})
	require.NoError(t, err)

	eventID := uuid.New()
	effect := NewRealtimeEffect(dispatcher, zap.NewNop())
	for i := 0; i < 2; i++ {
		require.NoError(t, effect.Handle(context.Background(), platformevent.OutboxEvent{
			ID:        eventID,
			EventType: "order.completed",
			Payload:   payload,
		}))
	}

	frames := drainOrderTransitionFrames(t, buyerConn)
	require.Len(t, frames, 2)
	require.Equal(t, eventID.String(), frames[0].ID)
	require.Equal(t, eventID.String(), frames[1].ID)
}
