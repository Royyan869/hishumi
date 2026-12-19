//go:build integration

package worker

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/realtime"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type laneRecorder struct {
	mu    sync.Mutex
	order []string
}

func (r *laneRecorder) Handle(_ context.Context, event platformevent.OutboxEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.order = append(r.order, event.EventType)
	return nil
}

func insertLaneEvent(
	t *testing.T,
	ctx context.Context,
	appDB *db.DB,
	eventType string,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, event_version, producer, payload,
			status, retry_count, next_attempt_at, created_at, updated_at, idempotency_key
		) VALUES ($1, 'lane', $2, $3, 1, 'lane', $4, $5, 0, $6, $6, $6, $7)
	`, id, uuid.New(), eventType, `{"test":"lane"}`, repository.StatusPending, createdAt, eventType+"."+id.String())
	require.NoError(t, err)
	return id
}

func laneStatus(t *testing.T, ctx context.Context, appDB *db.DB, id uuid.UUID) repository.EventStatus {
	t.Helper()
	var status repository.EventStatus
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT status FROM outbox WHERE id = $1`, id).Scan(&status))
	return status
}

// TestOutboxRealtimeLane_ProcessesRealtimeBeforeBusiness proves the priority
// lane: a realtime event is delivered before a business event that is OLDER in
// the same pending queue. FIFO alone would invert the order.
//
// It also proves the business lane EXCLUDES realtime types, so no event is
// claimed twice.
func TestOutboxRealtimeLane_ProcessesRealtimeBeforeBusiness(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	now := time.Now().UTC()
	businessID := insertLaneEvent(t, ctx, appDB, "payment.completed", now.Add(-2*time.Minute))
	realtimeID := insertLaneEvent(t, ctx, appDB, realtime.EventTypeNotificationCreated, now.Add(-1*time.Minute))

	cfg := DefaultOutboxWorkerConfig()
	worker := NewOutboxWorker(appDB, zap.NewNop(), cfg)

	recorder := &laneRecorder{}
	worker.dispatcher.Register("payment.completed", recorder)
	worker.dispatcher.Register(realtime.EventTypeNotificationCreated, recorder)

	worker.processOutboxBatch()

	recorder.mu.Lock()
	order := append([]string(nil), recorder.order...)
	recorder.mu.Unlock()

	require.Equal(t,
		[]string{realtime.EventTypeNotificationCreated, "payment.completed"},
		order,
		"realtime lane must run before the older business event",
	)
	require.Equal(t, repository.StatusSucceeded, laneStatus(t, ctx, appDB, realtimeID))
	require.Equal(t, repository.StatusSucceeded, laneStatus(t, ctx, appDB, businessID))
}
