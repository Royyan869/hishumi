package worker

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type recordingRetentionRepo struct {
	*MockReconciliationRepository
	calls   int
	cutoff  time.Time
	deleted int
}

func (r *recordingRetentionRepo) DeleteOlderThan(
	_ context.Context,
	_ interface{},
	cutoff time.Time,
) (int, error) {
	r.calls++
	r.cutoff = cutoff
	return r.deleted, nil
}

type blockingRetentionRepo struct {
	*MockReconciliationRepository
	started chan struct{}
	once    sync.Once
}

func (r *blockingRetentionRepo) DeleteOlderThan(
	ctx context.Context,
	_ interface{},
	_ time.Time,
) (int, error) {
	r.once.Do(func() { close(r.started) })
	<-ctx.Done()
	return 0, ctx.Err()
}

// TestReconciliationWorker_RetentionScheduleDefaults pins the owner-locked
// schedule: 90 days retention, daily cleanup, and the existing 5-minute
// reconciliation interval unchanged.
func TestReconciliationWorker_RetentionScheduleDefaults(t *testing.T) {
	w := NewReconciliationWorkerV2(&mockDB{}, zap.NewNop(), nil, nil, DefaultReconciliationConfigV2())

	require.Equal(t, 90*24*time.Hour, w.retention)
	require.Equal(t, 24*time.Hour, w.cleanupInterval)
	require.Equal(t, DefaultReconciliationIntervalV2, w.interval)
}

// TestReconciliationWorker_CleanupUsesUTC90DayCutoff proves the worker computes
// its retention cutoff from the canonical 90-day window in UTC.
func TestReconciliationWorker_CleanupUsesUTC90DayCutoff(t *testing.T) {
	w := newTestWorker(t)
	repo := &recordingRetentionRepo{
		MockReconciliationRepository: NewMockReconciliationRepository(),
		deleted:                      3,
	}
	w.reconcileRepo = repo
	w.shutdownCtx = context.Background()

	before := time.Now().UTC().Add(-DefaultReconciliationRetention)
	w.runRetentionCleanup()
	after := time.Now().UTC().Add(-DefaultReconciliationRetention)

	require.Equal(t, 1, repo.calls)
	require.False(t, repo.cutoff.Before(before), "cutoff must not be older than now-90d")
	require.False(t, repo.cutoff.After(after), "cutoff must not be newer than now-90d")
}

// TestReconciliationWorker_ShutdownCancelsInFlightCleanup proves Stop cancels
// the context used by the retention DELETE and the worker loop exits cleanly.
func TestReconciliationWorker_ShutdownCancelsInFlightCleanup(t *testing.T) {
	w := newTestWorker(t)
	repo := &blockingRetentionRepo{
		MockReconciliationRepository: NewMockReconciliationRepository(),
		started:                      make(chan struct{}),
	}
	w.reconcileRepo = repo

	w.Start()
	select {
	case <-repo.started:
	case <-time.After(3 * time.Second):
		t.Fatal("retention cleanup did not start")
	}

	stopped := make(chan struct{})
	go func() {
		w.Stop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not cancel in-flight retention cleanup")
	}

	require.False(t, w.IsRunning())
}
