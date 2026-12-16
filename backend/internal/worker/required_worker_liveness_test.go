package worker

import (
	"testing"
	"time"

	"github.com/hishumi/backend/internal/monitoring"
)

// TestSnapshotRequiredWorkers_RequiredRunning verifies the converged case:
// intended + IsRunning true → running, no degradation, no healthy overclaim
// beyond lifecycle state.
func TestSnapshotRequiredWorkers_RequiredRunning(t *testing.T) {
	statuses := SnapshotRequiredWorkers([]RequiredWorkerSpec{
		{Name: "PaymentExpiryWorker", IntendedEnabled: true, Check: func() bool { return true }},
	})

	if len(statuses) != 1 {
		t.Fatalf("len(statuses) = %d, want 1", len(statuses))
	}
	s := statuses[0]
	if s.Actual != monitoring.WorkerActualRunning {
		t.Errorf("Actual = %q, want %q", s.Actual, monitoring.WorkerActualRunning)
	}
	if !s.Intended {
		t.Error("Intended = false, want true")
	}
	if s.Degraded {
		t.Error("Degraded = true, want false for a running required worker")
	}
	if monitoring.AnyRequiredWorkerDegraded(statuses) {
		t.Error("AnyRequiredWorkerDegraded = true, want false")
	}
}

// TestSnapshotRequiredWorkers_RequiredStopped verifies Owner D2: intended
// but not running → stopped + degraded (alert is the rule's job).
func TestSnapshotRequiredWorkers_RequiredStopped(t *testing.T) {
	statuses := SnapshotRequiredWorkers([]RequiredWorkerSpec{
		{Name: "OrderOverdueCancelWorker", IntendedEnabled: true, Check: func() bool { return false }},
	})

	s := statuses[0]
	if s.Actual != monitoring.WorkerActualStopped {
		t.Errorf("Actual = %q, want %q", s.Actual, monitoring.WorkerActualStopped)
	}
	if !s.Degraded {
		t.Error("Degraded = false, want true for intended-but-stopped worker")
	}
	if !monitoring.AnyRequiredWorkerDegraded(statuses) {
		t.Error("AnyRequiredWorkerDegraded = false, want true")
	}
}

// TestSnapshotRequiredWorkers_OptInDisabled verifies Owner D2: an opt-in
// worker left disabled is normal — never degraded, never a failure.
func TestSnapshotRequiredWorkers_OptInDisabled(t *testing.T) {
	statuses := SnapshotRequiredWorkers([]RequiredWorkerSpec{
		{Name: "PayoutWorker", IntendedEnabled: false, Check: func() bool { return false }},
	})

	s := statuses[0]
	if s.Actual != monitoring.WorkerActualDisabled {
		t.Errorf("Actual = %q, want %q", s.Actual, monitoring.WorkerActualDisabled)
	}
	if s.Degraded {
		t.Error("Degraded = true, want false for intentionally disabled worker")
	}
	if monitoring.AnyRequiredWorkerDegraded(statuses) {
		t.Error("AnyRequiredWorkerDegraded = true, want false")
	}
}

// TestSnapshotRequiredWorkers_DormantNotReported documents that dormant
// workers are excluded by construction: the snapshot only covers specs it
// is given, and never invents entries.
func TestSnapshotRequiredWorkers_DormantNotReported(t *testing.T) {
	statuses := SnapshotRequiredWorkers([]RequiredWorkerSpec{
		{Name: "PaymentExpiryWorker", IntendedEnabled: true, Check: func() bool { return true }},
	})
	for _, s := range statuses {
		if s.Name == "SLAEscalationWorker" {
			t.Error("dormant worker must not appear in the snapshot")
		}
	}
}

// TestSnapshotRequiredWorkers_UnknownOnBlockedProbe verifies the
// concurrency requirement: a Check that blocks (simulating IsRunning held
// behind Stop's lifecycle lock) is reported honestly as unknown within the
// probe timeout — never as healthy, never stalling the caller.
func TestSnapshotRequiredWorkers_UnknownOnBlockedProbe(t *testing.T) {
	blockForever := func() bool {
		select {} // blocks until process exit; probe timeout must win
	}
	start := time.Now()
	statuses := SnapshotRequiredWorkers([]RequiredWorkerSpec{
		{Name: "AuctionSettlementWorker", IntendedEnabled: true, Check: blockForever},
	})
	elapsed := time.Since(start)

	s := statuses[0]
	if s.Actual != monitoring.WorkerActualUnknown {
		t.Errorf("Actual = %q, want %q", s.Actual, monitoring.WorkerActualUnknown)
	}
	if !s.Degraded {
		t.Error("Degraded = false, want true: unknown must never read as healthy")
	}
	// Generous bound: probe timeout is 250ms; the snapshot must return
	// orders of magnitude before any 10s Stop wait it is shadowing.
	if elapsed > 5*time.Second {
		t.Errorf("snapshot took %v, want well under the worker Stop wait", elapsed)
	}
}

// TestSnapshotRequiredWorkers_NilCheckIsUnknown verifies a missing probe is
// unknown, not silently healthy.
func TestSnapshotRequiredWorkers_NilCheckIsUnknown(t *testing.T) {
	statuses := SnapshotRequiredWorkers([]RequiredWorkerSpec{
		{Name: "Rec6RefundDispatchWorker", IntendedEnabled: true, Check: nil},
	})
	if statuses[0].Actual != monitoring.WorkerActualUnknown {
		t.Errorf("Actual = %q, want %q", statuses[0].Actual, monitoring.WorkerActualUnknown)
	}
}

// TestSnapshotRequiredWorkers_MixedAggregation verifies degraded aggregation
// across a realistic mixed fleet.
func TestSnapshotRequiredWorkers_MixedAggregation(t *testing.T) {
	running := func() bool { return true }
	stopped := func() bool { return false }
	statuses := SnapshotRequiredWorkers([]RequiredWorkerSpec{
		{Name: "PaymentExpiryWorker", IntendedEnabled: true, Check: running},
		{Name: "PaymentDiscoveryWorker", IntendedEnabled: true, Check: stopped},
		{Name: "OrderOverdueCancelWorker", IntendedEnabled: false, Check: stopped},
	})

	byName := map[string]monitoring.RequiredWorkerStatus{}
	for _, s := range statuses {
		byName[s.Name] = s
	}
	if byName["PaymentExpiryWorker"].Actual != monitoring.WorkerActualRunning {
		t.Error("running worker misreported")
	}
	if byName["PaymentDiscoveryWorker"].Actual != monitoring.WorkerActualStopped {
		t.Error("stopped worker misreported")
	}
	if byName["OrderOverdueCancelWorker"].Actual != monitoring.WorkerActualDisabled {
		t.Error("disabled worker misreported")
	}
	if !monitoring.AnyRequiredWorkerDegraded(statuses) {
		t.Error("fleet with a stopped required worker must be degraded")
	}
}
