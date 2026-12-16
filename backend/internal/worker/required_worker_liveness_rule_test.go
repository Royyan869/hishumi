package worker

import (
	"context"
	"testing"

	"github.com/google/uuid"
	alertentity "github.com/hishumi/backend/internal/platform/alert/entity"
	"github.com/hishumi/backend/internal/monitoring"
	"go.uber.org/zap/zaptest"
)

// fakeLivenessResolver records ResolveActiveByGroupKey calls without a DB.
type fakeLivenessResolver struct {
	calls    []string
	resolved int
	err      error
}

func (f *fakeLivenessResolver) ResolveActiveByGroupKey(ctx context.Context, groupKey string, resolvedBy uuid.UUID) (int, error) {
	f.calls = append(f.calls, groupKey)
	return f.resolved, f.err
}

// TestRequiredWorkerLivenessRule_StoppedAlerts verifies Owner D2: a
// required worker that is intended but stopped raises a warning alert with
// worker identity, without touching readiness.
func TestRequiredWorkerLivenessRule_StoppedAlerts(t *testing.T) {
	provider := WorkerLivenessProvider(func() []monitoring.RequiredWorkerStatus {
		return SnapshotRequiredWorkers([]RequiredWorkerSpec{
			{Name: "OrderOverdueCancelWorker", IntendedEnabled: true, Check: func() bool { return false }},
		})
	})
	rule := NewRequiredWorkerLivenessRule(provider, &fakeLivenessResolver{}, zaptest.NewLogger(t))

	detected, finding, err := rule.Detect(context.Background(), nil)
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if !detected {
		t.Fatal("expected anomaly for intended-but-stopped worker")
	}
	if finding == nil {
		t.Fatal("expected non-nil finding")
	}
	if finding.AlertType != alertentity.AlertTypeRequiredWorkerNotRunning {
		t.Errorf("AlertType = %q, want %q", finding.AlertType, alertentity.AlertTypeRequiredWorkerNotRunning)
	}
	if finding.Severity != alertentity.SeverityWarning {
		t.Errorf("Severity = %q, want warning (display-only, no escalation)", finding.Severity)
	}
	if finding.GroupKey == nil || *finding.GroupKey != RequiredWorkerLivenessGroupKey {
		t.Errorf("GroupKey = %v, want %q", finding.GroupKey, RequiredWorkerLivenessGroupKey)
	}
	names, ok := finding.Metadata["stopped_workers"].([]string)
	if !ok || len(names) != 1 || names[0] != "OrderOverdueCancelWorker" {
		t.Errorf("metadata.stopped_workers = %v, want [OrderOverdueCancelWorker]", finding.Metadata["stopped_workers"])
	}
}

// TestRequiredWorkerLivenessRule_RunningNoAlert verifies the converged case:
// required + enabled + running → no alert.
func TestRequiredWorkerLivenessRule_RunningNoAlert(t *testing.T) {
	provider := WorkerLivenessProvider(func() []monitoring.RequiredWorkerStatus {
		return SnapshotRequiredWorkers([]RequiredWorkerSpec{
			{Name: "PaymentExpiryWorker", IntendedEnabled: true, Check: func() bool { return true }},
			{Name: "Rec6RefundDispatchWorker", IntendedEnabled: true, Check: func() bool { return true }},
		})
	})
	rule := NewRequiredWorkerLivenessRule(provider, &fakeLivenessResolver{}, zaptest.NewLogger(t))

	detected, _, err := rule.Detect(context.Background(), nil)
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if detected {
		t.Error("healthy fleet must not raise a liveness alert")
	}
}

// TestRequiredWorkerLivenessRule_DisabledNoAlert verifies opt-in workers
// left disabled are normal: no alert.
func TestRequiredWorkerLivenessRule_DisabledNoAlert(t *testing.T) {
	provider := WorkerLivenessProvider(func() []monitoring.RequiredWorkerStatus {
		return SnapshotRequiredWorkers([]RequiredWorkerSpec{
			{Name: "PayoutWorker", IntendedEnabled: false, Check: func() bool { return false }},
		})
	})
	rule := NewRequiredWorkerLivenessRule(provider, &fakeLivenessResolver{}, zaptest.NewLogger(t))

	detected, _, err := rule.Detect(context.Background(), nil)
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if detected {
		t.Error("intentionally disabled worker must not raise an alert")
	}
}

// TestRequiredWorkerLivenessRule_UnknownNoAlert verifies ambiguous shutdown
// state does not spam the alert pipeline (degraded display only).
func TestRequiredWorkerLivenessRule_UnknownNoAlert(t *testing.T) {
	provider := WorkerLivenessProvider(func() []monitoring.RequiredWorkerStatus {
		return []monitoring.RequiredWorkerStatus{{
			Name:     "AuctionSettlementWorker",
			Intended: true,
			Actual:   monitoring.WorkerActualUnknown,
			Degraded: true,
		}}
	})
	rule := NewRequiredWorkerLivenessRule(provider, &fakeLivenessResolver{}, zaptest.NewLogger(t))

	detected, _, err := rule.Detect(context.Background(), nil)
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if detected {
		t.Error("unknown (shutdown-ambiguous) state must not raise an alert")
	}
}

// TestRequiredWorkerLivenessRule_NilProviderSafe verifies a missing provider
// never alerts and never errors.
func TestRequiredWorkerLivenessRule_NilProviderSafe(t *testing.T) {
	rule := NewRequiredWorkerLivenessRule(nil, &fakeLivenessResolver{}, zaptest.NewLogger(t))
	detected, _, err := rule.Detect(context.Background(), nil)
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if detected {
		t.Error("nil provider must not detect")
	}
}

// TestRequiredWorkerLivenessRule_ResolveRecovered verifies the alert
// lifecycle: recovery resolves the aggregate alert; a still-stopped worker
// blocks resolution (no silent clear while degraded).
func TestRequiredWorkerLivenessRule_ResolveRecovered(t *testing.T) {
	resolver := &fakeLivenessResolver{resolved: 1}
	provider := WorkerLivenessProvider(func() []monitoring.RequiredWorkerStatus {
		return SnapshotRequiredWorkers([]RequiredWorkerSpec{
			{Name: "PaymentDiscoveryWorker", IntendedEnabled: true, Check: func() bool { return true }},
		})
	})
	rule := NewRequiredWorkerLivenessRule(provider, resolver, zaptest.NewLogger(t))

	n, err := rule.ResolveRecovered(context.Background())
	if err != nil {
		t.Fatalf("ResolveRecovered error: %v", err)
	}
	if n != 1 {
		t.Errorf("resolved = %d, want 1", n)
	}
	if len(resolver.calls) != 1 || resolver.calls[0] != RequiredWorkerLivenessGroupKey {
		t.Errorf("resolve calls = %v, want [%q]", resolver.calls, RequiredWorkerLivenessGroupKey)
	}
}

func TestRequiredWorkerLivenessRule_ResolveBlockedWhileStopped(t *testing.T) {
	resolver := &fakeLivenessResolver{}
	provider := WorkerLivenessProvider(func() []monitoring.RequiredWorkerStatus {
		return SnapshotRequiredWorkers([]RequiredWorkerSpec{
			{Name: "PaymentDiscoveryWorker", IntendedEnabled: true, Check: func() bool { return false }},
		})
	})
	rule := NewRequiredWorkerLivenessRule(provider, resolver, zaptest.NewLogger(t))

	n, err := rule.ResolveRecovered(context.Background())
	if err != nil {
		t.Fatalf("ResolveRecovered error: %v", err)
	}
	if n != 0 {
		t.Errorf("resolved = %d, want 0 while a worker is still stopped", n)
	}
	if len(resolver.calls) != 0 {
		t.Errorf("resolver must not be called while stopped, got %v", resolver.calls)
	}
}
