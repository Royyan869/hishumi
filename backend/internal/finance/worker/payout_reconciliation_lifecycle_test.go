package worker

// TASK09 — PayoutReconciliationWorker safe-stop regression test (F-C3).
//
// Defect: Start/Stop/IsRunning had no mutex, Stop closed stopCh without
// joining the run goroutine, and a second Stop panicked (close of closed
// channel). DB-free: the Transactor stub fails every transaction, so the
// immediate first cycle takes the log-and-continue path without touching a
// repository, gateway, or webhook handler.

import (
	"context"
	"errors"
	"testing"

	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

type stubReconTransactor struct{}

func (stubReconTransactor) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	return errors.New("test: no database")
}

func newTestPayoutReconWorker() *PayoutReconciliationWorker {
	svc := NewPayoutReconciliationService(
		nil, // withdrawRepo: never reached, Transactor fails first
		&stubReconTransactor{},
		zap.NewNop(),
		DefaultPayoutReconciliationConfig(),
		nil, // gateway: never reached, no candidates
		nil, // webhookHandler: never reached, no candidates
	)
	return NewPayoutReconciliationWorker(svc, zap.NewNop())
}

func TestPayoutReconStopWhenIdle(t *testing.T) {
	w := newTestPayoutReconWorker()
	if w.IsRunning() {
		t.Fatal("new worker must not report running")
	}
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must still report not running after idle Stop")
	}
}

func TestPayoutReconStartStopDoubleStop(t *testing.T) {
	w := newTestPayoutReconWorker()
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

func TestPayoutReconRestartAfterStop(t *testing.T) {
	w := newTestPayoutReconWorker()
	w.Start()
	w.Stop()

	w.Start() // regression: previously reused a closed stopCh
	if !w.IsRunning() {
		t.Fatal("worker must actually restart after Stop")
	}
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must not report running after second Stop")
	}
	w.Stop()
}
