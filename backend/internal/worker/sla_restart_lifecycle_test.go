package worker

// TASK09 — SLAEscalationWorker restart regression test.
//
// Defect (extended F-C1): Start never recreated stopCh, so Start→Stop→
// Start→Stop panicked (close of closed channel) and the restarted run loop
// exited immediately on the stale channel. DB-free: Transactor, repository
// and outbox are all interfaces backed by stubs; the sweep finds no tickets.

import (
	"context"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"testing"

	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

type stubSLARepo struct{}

func (stubSLARepo) FindTicketsForSLACheck(ctx context.Context, tx db.Tx, limit int) ([]supportRepo.TicketSLARow, error) {
	return nil, nil
}

type stubSLAOutbox struct{}

func (stubSLAOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	return nil
}

func newTestSLAWorker() *SLAEscalationWorker {
	return NewSLAEscalationWorker(&mockDB{}, stubSLARepo{}, stubSLAOutbox{}, zap.NewNop())
}

func TestSLAStopWhenIdle(t *testing.T) {
	w := newTestSLAWorker()
	if w.IsRunning() {
		t.Fatal("new worker must not report running")
	}
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must still report not running after idle Stop")
	}
}

func TestSLARestartAfterStop(t *testing.T) {
	w := newTestSLAWorker()
	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must report running after Start")
	}
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must not report running after Stop")
	}

	// Regression: the second Stop previously panicked with
	// "close of closed channel" because Start never recreated stopCh.
	w.Start()
	if !w.IsRunning() {
		t.Fatal("worker must actually restart after Stop")
	}
	w.Stop()
	if w.IsRunning() {
		t.Fatal("worker must not report running after second Stop")
	}
	w.Stop()
}
