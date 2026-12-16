// Package cutover_test — static guard-coverage tripwire (no database).
//
// Every inventoried Promotion mutating path must reference the freeze guard.
// This test fails the build if a writer is added (or refactored) without it.
// Runtime behaviour (locking, rollback, concurrency) is proven by the
// integration tests; this file only pins coverage so it cannot rot silently.
package cutover_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	require.True(t, ok)
	dir := filepath.Dir(thisFile)
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			// backend/go.mod -> repo root is the parent.
			return filepath.Dir(dir)
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("repo root not found")
	return ""
}

func TestFreezeGuardCoverage_AllWritersGuarded(t *testing.T) {
	root := repoRoot(t)
	read := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, rel))
		require.NoError(t, err, rel)
		return string(raw)
	}

	guarded := []string{
		"backend/internal/pricing/promotion/contract/application/contract_service.go",
		"backend/internal/pricing/promotion/contract/application/creative_service.go",
		"backend/internal/pricing/promotion/contract/application/pause_service.go",
		"backend/internal/pricing/promotion/delivery/application/delivery_service.go",
		"backend/internal/pricing/promotion/delivery/application/qualification_service.go",
		"backend/internal/pricing/promotion/delivery/application/measurement.go",
		"backend/internal/finance/billing/application/billing_payment_initiation_service.go",
		"backend/internal/finance/billing/application/billing_settlement.go",
		"backend/internal/integration/payment/application/payment_webhook.go",
		"backend/internal/worker/payment_discovery_worker.go",
	}
	for _, rel := range guarded {
		require.Contains(t, read(rel), "cutover.AssertWritable",
			"%s must call the freeze guard (no bypass writer)", rel)
	}

	// Worker sweep behaviour is structural (no direct tx guard): the
	// finalization worker consults the freeze flag, the orphan worker holds a
	// session shared lock for the whole sweep.
	require.Contains(t,
		read("backend/internal/worker/promotion_planned_finish_worker.go"),
		"frozen",
		"finalization worker must consult the freeze flag")
	require.Contains(t,
		read("backend/internal/worker/media_orphan_reconciliation_worker.go"),
		"AcquireSharedSession",
		"orphan worker must hold the session shared lock for the whole sweep")

	// Bootstrap artifact: single source, idempotent seed, no unfreeze path.
	snippet := read("ops/promotion-cutover/freeze-bootstrap-v1.sql")
	require.Contains(t, snippet, "CREATE TABLE IF NOT EXISTS public.promotion_cutover_freeze")
	require.Contains(t, snippet, "ON CONFLICT (id) DO NOTHING")
	require.NotContains(t, strings.ToLower(snippet), "frozen = false",
		"bootstrap must never flip an existing row back to unfrozen")
}
