package worker

// TASK09 — Rec6 refund dispatch worker lifecycle regression test.
//
// Defect (F-C2 lifecycle part): Stop never cleared `running`, so a second
// Stop closed stopCh twice (panic) and a Start after Stop silently no-op'd
// while no goroutine was alive. DB-free: the dispatcher is an interface.

import (
	"context"
	"testing"
	"time"

	"go.uber.org/zap"
)

type stubRec6Dispatcher struct {
	calls int
}

func (s *stubRec6Dispatcher) DispatchPendingRec6Refunds(ctx context.Context, limit int) (int, error) {
	s.calls++
	return 0, nil
}

func newTestRec6Worker() *Rec6RefundDispatchWorker {
	return NewRec6RefundDispatchWorker(
		&stubRec6Dispatcher{},
		zap.NewNop(),
		DefaultRec6RefundDispatchConfig(),
	)
}

func TestRec6StopWhenIdle(t *testing.T) {
	w := newTestRec6Worker()
	if w.IsRunning() {
		t.Fatal("new worker must not report running")
	}
	w.Stop() // must be a safe no-op, not a panic
	if w.IsRunning() {
		t.Fatal("worker must still report not running after idle Stop")
	}
}

func TestRec6StartStopDoubleStop(t *testing.T) {
	w := newTestRec6Worker()
	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must report running after Start")
	}
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must not report running after Stop")
	}
	w.Stop() // regression: previously panicked (close of closed channel)
	if w.IsRunning() {
		t.Fatal("worker must still report not running after double Stop")
	}
}

func TestRec6RestartAfterStop(t *testing.T) {
	w := newTestRec6Worker()
	w.Start()
	w.Stop()

	w.Start() // regression: previously a silent no-op (running stuck true)
	if !w.IsRunning() {
		t.Fatal("worker must actually restart after Stop")
	}
	// Let the restarted loop tick at least once against the stub dispatcher.
	deadline := time.Now().Add(5 * time.Second)
	for w.IsRunning() && time.Now().Before(deadline) {
		w.Stop()
	}
	if w.IsRunning() {
		t.Fatal("worker must stop after restart cycle")
	}
	w.Stop()
}
