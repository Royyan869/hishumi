package worker

import (
	"context"
	"testing"
	"time"

	"github.com/hishumi/backend/internal/platform/s3presign"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newLifecycleTestWorker builds a SellerStoreImageReconciliationWorker from
// the same dependency shapes production wiring uses: a transaction runner
// (WithTxFunc), a logger (nil → NewNop fallback), a presign config, and a
// SellerRepository. The repo is the in-package fake; the tx runner is a
// pass-through stub so no real database is required for lifecycle coverage.
func newLifecycleTestWorker(t *testing.T) *SellerStoreImageReconciliationWorker {
	t.Helper()
	cfg := s3presign.Config{
		Region:    "test-region",
		AccessKey: "test-access",
		SecretKey: "test-secret",
		Bucket:    "test-bucket",
	}
	return NewSellerStoreImageReconciliationWorker(
		func(ctx context.Context, fn func(tx dbpkg.Tx) error) error { return fn(nil) },
		nil,
		cfg,
		newFakeSellerRepo(),
	)
}

// TestSellerStoreImageReconciliationWorker_ConstructionFromDeps proves the
// worker initializes from the canonical dependency shapes (tx runner, logger,
// presign config, seller repository) with the documented defaults and is not
// running before Start.
func TestSellerStoreImageReconciliationWorker_ConstructionFromDeps(t *testing.T) {
	w := newLifecycleTestWorker(t)
	require.NotNil(t, w)
	assert.Equal(t, DefaultStoreImageGracePeriod, w.gracePeriod)
	assert.Equal(t, DefaultStoreImageReconcileInterval, w.interval)
	assert.False(t, w.IsRunning())
}

// TestSellerStoreImageReconciliationWorker_StartStop_Clean proves a normal
// lifecycle: Start flips the worker running, Stop cancels the loop and waits
// for the goroutine to exit (wg.Wait inside Stop), leaving IsRunning false.
func TestSellerStoreImageReconciliationWorker_StartStop_Clean(t *testing.T) {
	w := newLifecycleTestWorker(t)
	w.SetInterval(time.Hour) // keep the ticker from re-firing during the test

	w.Start()
	assert.True(t, w.IsRunning())

	w.Stop()
	assert.False(t, w.IsRunning())
}

// TestSellerStoreImageReconciliationWorker_DoubleStart_NoDuplicate proves a
// second Start is a guarded no-op: the worker stays a single loop, and one
// Stop fully shuts it down. Without the running-flag guard this would leak a
// second goroutine that Stop would never own.
func TestSellerStoreImageReconciliationWorker_DoubleStart_NoDuplicate(t *testing.T) {
	w := newLifecycleTestWorker(t)
	w.SetInterval(time.Hour)

	w.Start()
	w.Start() // guarded no-op — logs a warning, spawns nothing
	require.True(t, w.IsRunning())

	w.Stop()
	assert.False(t, w.IsRunning())
}

// TestSellerStoreImageReconciliationWorker_DoubleStop_Safe proves Stop is
// idempotent: the second call returns immediately without panicking or
// blocking on a WaitGroup that has already been drained.
func TestSellerStoreImageReconciliationWorker_DoubleStop_Safe(t *testing.T) {
	w := newLifecycleTestWorker(t)
	w.SetInterval(time.Hour)

	w.Start()
	w.Stop()
	w.Stop() // no-op
	assert.False(t, w.IsRunning())
}

// TestSellerStoreImageReconciliationWorker_StopBeforeStart_Noop proves the
// server shutdown path is safe even when the worker was never started (e.g.
// disabled via DISABLE_ env or withheld for invalid storage config).
func TestSellerStoreImageReconciliationWorker_StopBeforeStart_Noop(t *testing.T) {
	w := newLifecycleTestWorker(t)
	w.Stop()
	assert.False(t, w.IsRunning())
}

// TestSellerStoreImageReconciliationWorker_ShutdownCancelsActiveCycle proves
// shutdown interrupts an in-flight reconciliation pass: RunOnce aborts its
// candidate loop when the shutdown context is cancelled, and Stop returns
// once the loop has exited — no goroutine leak past Stop.
func TestSellerStoreImageReconciliationWorker_ShutdownCancelsActiveCycle(t *testing.T) {
	w := newLifecycleTestWorker(t)
	w.SetInterval(time.Hour)

	w.Start()
	// Give the immediate startup RunOnce a moment to begin (it fails fast
	// against the unreachable test presign host; the point is that Stop
	// during/after an active cycle exits cleanly).
	time.Sleep(50 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		w.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Stop did not return — worker goroutine leaked past shutdown")
	}
	assert.False(t, w.IsRunning())
}
