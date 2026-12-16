package worker

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestOverdueCancelIdempotencyKey_DeterministicPerOrder proves the P0 fix:
// the key identifies the ORDER, not the worker.
func TestOverdueCancelIdempotencyKey_DeterministicPerOrder(t *testing.T) {
	a, b := uuid.New(), uuid.New()

	// Stability: same order always yields the same key (retries, restarts,
	// different worker instances).
	if got, want := overdueCancelIdempotencyKey(a), overdueCancelIdempotencyKey(a); got != want {
		t.Fatalf("same order produced different keys: %q vs %q", got, want)
	}

	// Uniqueness: different orders never share a key.
	if overdueCancelIdempotencyKey(a) == overdueCancelIdempotencyKey(b) {
		t.Fatal("different orders produced the same idempotency key — second order would be silently skipped")
	}

	// Prefix preserved for audit traceability.
	if !strings.HasPrefix(overdueCancelIdempotencyKey(a), "worker_overdue_cancel_") {
		t.Fatal("key must keep the 'worker_overdue_cancel_' prefix for audit traceability")
	}

	// Worker independence: the key carries no worker identity, so a restart
	// (new workerID) replays the identical key for the same order.
	if !strings.Contains(overdueCancelIdempotencyKey(a), a.String()) {
		t.Fatal("key must embed the full order ID")
	}
}
