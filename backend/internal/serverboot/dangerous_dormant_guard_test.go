package serverboot

import (
	"os"
	"testing"
)

// TestCheckDangerousDormantGuard_EmptyRegistry verifies the registry is
// intentionally empty: no dormant worker with irreversible side effects
// remains. The ban-coupled order processor was removed (owner decision,
// Task 06: a ban carries no transaction authority) and PAYMENT_EXPIRY_WORKER
// was promoted to a default-ON lifecycle mechanism. Removed names must pass
// through without error.
func TestCheckDangerousDormantGuard_EmptyRegistry(t *testing.T) {
	if got := len(dangerousDormantWorkers); got != 0 {
		t.Fatalf("dangerousDormantWorkers has %d entries, want 0 (no dormant dangerous workers remain)", got)
	}
	if prereq, err := CheckDangerousDormantGuard("USER_BAN_EVENT_HANDLER"); err != nil || prereq != "" {
		t.Fatalf("removed worker should pass through, got prereq=%q err=%v", prereq, err)
	}
}

// TestCheckDangerousDormantGuard_UnknownWorker verifies that workers NOT in
// the dangerous registry pass through without error (no false positives).
func TestCheckDangerousDormantGuard_UnknownWorker(t *testing.T) {
	prereq, err := CheckDangerousDormantGuard("SOME_SAFE_WORKER")
	if err != nil {
		t.Fatalf("unknown worker should pass, got error: %v", err)
	}
	if prereq != "" {
		t.Errorf("prerequisite should be empty for unknown worker, got %q", prereq)
	}
}

// TestCheckDangerousDormantGuard_IdempotencyCleanupWorkerNotDangerous verifies
// that IDEMPOTENCY_CLEANUP_WORKER is NOT in the dangerous dormant registry.
// It only deletes response-cache rows (idempotency_records) — no money risk.
func TestCheckDangerousDormantGuard_IdempotencyCleanupWorkerNotDangerous(t *testing.T) {
	prereq, err := CheckDangerousDormantGuard("IDEMPOTENCY_CLEANUP_WORKER")
	if err != nil {
		t.Fatalf("IDEMPOTENCY_CLEANUP_WORKER should not be in dangerous registry, got error: %v", err)
	}
	if prereq != "" {
		t.Errorf("prerequisite should be empty, got %q", prereq)
	}
}

// TestCheckDangerousDormantGuard_PaymentExpiryWorkerNotDangerous verifies
// PAYMENT_EXPIRY_WORKER is NOT in the dangerous dormant registry. It is a
// default-ON lifecycle mechanism scoped to unpaid pending payments only
// (no settlement, no escrow, no ledger, no gateway refund).
func TestCheckDangerousDormantGuard_PaymentExpiryWorkerNotDangerous(t *testing.T) {
	prereq, err := CheckDangerousDormantGuard("PAYMENT_EXPIRY_WORKER")
	if err != nil {
		t.Fatalf("PAYMENT_EXPIRY_WORKER should not be in dangerous registry, got error: %v", err)
	}
	if prereq != "" {
		t.Errorf("prerequisite should be empty, got %q", prereq)
	}
}

// TestCheckDangerousDormantGuard_AckValueMustBeExactTrue verifies partial or
// wrong ack values are rejected. It uses a temporary registry entry because
// the production registry is intentionally empty.
func TestCheckDangerousDormantGuard_AckValueMustBeExactTrue(t *testing.T) {
	const name = "TEMP_DANGEROUS_WORKER_FOR_TEST"
	dangerousDormantWorkers[name] = "test prerequisite"
	defer delete(dangerousDormantWorkers, name)
	ackKey := "ACK_DANGEROUS_" + name

	badValues := []string{"yes", "1", "TRUE", "True", "on", ""}
	for _, val := range badValues {
		os.Setenv(ackKey, val)
		_, err := CheckDangerousDormantGuard(name)
		if err == nil {
			t.Errorf("ack value %q should be rejected, but got nil error", val)
		}
		os.Unsetenv(ackKey)
	}

	// Only exact "true" (lowercase) is accepted.
	os.Setenv(ackKey, "true")
	defer os.Unsetenv(ackKey)
	_, err := CheckDangerousDormantGuard(name)
	if err != nil {
		t.Errorf("ack value \"true\" should be accepted, got: %v", err)
	}
}
