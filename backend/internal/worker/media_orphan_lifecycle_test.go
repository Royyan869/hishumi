package worker

// TASK09 — MediaOrphanReconciliationWorker lifecycle regression test.
//
// Defect (extended F-C1): no mutex / running flag / IsRunning; Start
// unconditionally spawned a loop; Stop on a never-started instance blocked
// forever; any restart panicked (close of closed channel). DB-free: the
// enabled-path loop only sweeps on a 6h ticker, so Start/Stop never touch
// storage.

import (
	"testing"
	"time"

	"github.com/hishumi/backend/internal/platform/mediastaging"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

func stopMustReturn(t *testing.T, w *MediaOrphanReconciliationWorker) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		w.Stop()
		w.Stop() // double stop must also be safe
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Stop did not return within 10s")
	}
}

func TestMediaOrphanStopWhenDisabled(t *testing.T) {
	// Empty presign config + nil staging => Enabled() == false.
	w := NewMediaOrphanReconciliationWorker(nil, MediaReferenceSources{}, s3presign.Config{}, zap.NewNop())
	w.Start() // must be a no-op
	if w.IsRunning() {
		t.Fatal("disabled worker must not report running")
	}
	// Pre-fix this hung forever (close + wait on channels no loop drains).
	stopMustReturn(t, w)
}

func TestMediaOrphanStartStopRestart(t *testing.T) {
	// Enabled (AccessKey set, non-nil staging handle) but the 6h ticker never
	// fires during the test, so no storage is touched.
	w := NewMediaOrphanReconciliationWorker(
		mediastaging.NewStore(&db.DB{}),
		MediaReferenceSources{},
		s3presign.Config{AccessKey: "test"},
		zap.NewNop(),
	)
	if w.IsRunning() {
		t.Fatal("new worker must not report running")
	}
	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must report running after Start")
	}
	stopMustReturn(t, w)
	if w.IsRunning() {
		t.Fatal("worker must not report running after Stop")
	}

	// Restart must recreate channels instead of panicking.
	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must actually restart after Stop")
	}
	stopMustReturn(t, w)
}
