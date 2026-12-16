package serverboot

import (
	"os"
	"strings"
	"testing"

	"go.uber.org/zap/zaptest"
)

// TestReconciliationWorker_DefaultOn verifies the financial reconciliation
// worker remains enabled when no off-switch is set.
func TestReconciliationWorker_DefaultOn(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Unsetenv("DISABLE_RECONCILIATION_WORKER")

	if !workerEnabled("RECONCILIATION_WORKER", true, log) {
		t.Fatal("RECONCILIATION_WORKER should be enabled by default")
	}
}

// TestReconciliationWorker_DisabledByEnv verifies the documented off-switch.
func TestReconciliationWorker_DisabledByEnv(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Setenv("DISABLE_RECONCILIATION_WORKER", "true")
	defer os.Unsetenv("DISABLE_RECONCILIATION_WORKER")

	if workerEnabled("RECONCILIATION_WORKER", true, log) {
		t.Fatal("RECONCILIATION_WORKER should be disabled when DISABLE_RECONCILIATION_WORKER=true")
	}
}

// TestReconciliationWorker_EnabledByEnv verifies explicit enable works.
func TestReconciliationWorker_EnabledByEnv(t *testing.T) {
	log := zaptest.NewLogger(t)
	os.Setenv("DISABLE_RECONCILIATION_WORKER", "false")
	defer os.Unsetenv("DISABLE_RECONCILIATION_WORKER")

	if !workerEnabled("RECONCILIATION_WORKER", true, log) {
		t.Fatal("RECONCILIATION_WORKER should be enabled when DISABLE_RECONCILIATION_WORKER=false")
	}
}

// TestReconciliationWorker_NotInDangerousRegistry verifies this read-only
// integrity monitor does not require an ACK_DANGEROUS_* key.
func TestReconciliationWorker_NotInDangerousRegistry(t *testing.T) {
	if _, err := CheckDangerousDormantGuard("RECONCILIATION_WORKER"); err != nil {
		t.Fatalf("RECONCILIATION_WORKER should not be in dangerous registry, got error: %v", err)
	}
}

// TestReconciliationWorker_StartIsGatedInDependencies pins the wiring: there
// is exactly one reconciliationWorker.Start() call and it sits inside the
// workerEnabled gate. Without this, a disabled worker would still run and
// persist a reconciliation_results row on every boot.
func TestReconciliationWorker_StartIsGatedInDependencies(t *testing.T) {
	src, err := os.ReadFile("dependencies.go")
	if err != nil {
		t.Fatalf("read dependencies.go: %v", err)
	}

	normalized := strings.Join(strings.Fields(string(src)), " ")

	if got := strings.Count(normalized, "reconciliationWorker.Start()"); got != 1 {
		t.Fatalf("expected exactly 1 reconciliationWorker.Start() call, got %d", got)
	}

	const gatedStart = `if workerEnabled("RECONCILIATION_WORKER", true, log.Logger) { addWorkerLifecycle(&workerLifecycle, reconciliationWorker, 4, func() { reconciliationWorker.Start()`
	if !strings.Contains(normalized, gatedStart) {
		t.Fatal("reconciliationWorker.Start() must be registered inside the workerEnabled(\"RECONCILIATION_WORKER\") gate")
	}
}
