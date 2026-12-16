package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/alert/entity"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestResolveActiveByGroupKey_ResolvesAndSkipsResolved verifies the
// TASK11 recovery path: active liveness alerts resolve by group key, while
// already-resolved rows are left untouched (ResolveRecovered is idempotent
// across consecutive healthy cycles).
func TestResolveActiveByGroupKey_ResolvesAndSkipsResolved(t *testing.T) {
	repo := newFakeAlertAppRepo()
	svc := NewAlertService(fakeAlertAppTransactor{}, repo, zap.NewNop())
	ctx := context.Background()

	groupKey := "required_worker_not_running:active"
	active := entity.NewAlert(
		entity.AlertTypeRequiredWorkerNotRunning,
		entity.SeverityWarning,
		"worker", uuid.NewSHA1(uuid.NameSpaceOID, []byte("required-worker-liveness")),
		"1 required worker(s) intended but not running",
		entity.AlertMetadata{"stopped_workers": []string{"OrderOverdueCancelWorker"}},
		&groupKey,
	)
	repo.alerts[active.ID] = active

	stale := entity.NewAlert(
		entity.AlertTypeRequiredWorkerNotRunning,
		entity.SeverityWarning,
		"worker", uuid.New(),
		"older occurrence",
		nil, &groupKey,
	)
	stale.Resolve(uuid.Nil)
	repo.alerts[stale.ID] = stale

	resolved, err := svc.ResolveActiveByGroupKey(ctx, groupKey, uuid.Nil)
	require.NoError(t, err)
	require.Equal(t, 1, resolved, "only the active alert must resolve")

	require.Equal(t, entity.StatusResolved, repo.alerts[active.ID].Status)
	require.Equal(t, entity.StatusResolved, repo.alerts[stale.ID].Status)

	// Second healthy cycle: nothing left to resolve, no error, no dup write.
	resolved, err = svc.ResolveActiveByGroupKey(ctx, groupKey, uuid.Nil)
	require.NoError(t, err)
	require.Equal(t, 0, resolved)
}

// TestResolveActiveByGroupKey_NoActiveIsNoop verifies resolution is a safe
// no-op when no alert exists (e.g. first healthy cycle after deploy).
func TestResolveActiveByGroupKey_NoActiveIsNoop(t *testing.T) {
	repo := newFakeAlertAppRepo()
	svc := NewAlertService(fakeAlertAppTransactor{}, repo, zap.NewNop())

	resolved, err := svc.ResolveActiveByGroupKey(context.Background(), "required_worker_not_running:active", uuid.Nil)
	require.NoError(t, err)
	require.Equal(t, 0, resolved)
}
