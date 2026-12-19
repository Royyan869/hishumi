package tests

import (
	"os"
	"strings"
	"testing"
)

func readAP04QviSource(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// TestAP04_QVITransactionBoundaryShape locks the structural boundary for QVI
// qualification/charging: Pricing/Promotion owns QVI state + durable process +
// outbox + audit in its own local transaction; Finance owns the ledger charge
// through its local command port; no direct ledger/repository access or
// cross-domain transaction remains in the qualification path.
func TestAP04_QVITransactionBoundaryShape(t *testing.T) {
	qualification := readAP04QviSource(t, "../internal/pricing/promotion/delivery/application/qualification_service.go")
	delivery := readAP04QviSource(t, "../internal/pricing/promotion/delivery/application/delivery_service.go")

	for _, rel := range []struct {
		name string
		src  string
	}{
		{"qualification_service.go", qualification},
		{"delivery_service.go", delivery},
	} {
		for _, forbidden := range []string{
			"LedgerRepository",
			"ledgerRepo",
			"ledger_transactions",
			"ledger_entries",
			"financial_accounts",
			"RecordQualifiedImpression(ctx, tx",
		} {
			if strings.Contains(rel.src, forbidden) {
				t.Errorf("%s still contains forbidden cross-domain ledger/tx primitive %q", rel.name, forbidden)
			}
		}
	}

	for _, required := range []string{
		"RecordQualifiedImpressionLocal(",
		"promotion_qualification_processes",
		"ProcessDueQualificationProcesses",
		"promotionlock.Acquire(",
		"auditPort.RecordTx(",
		"outbox.Append(",
	} {
		if !strings.Contains(qualification, required) {
			t.Errorf("qualification_service.go missing required AP-04 QVI primitive %q", required)
		}
	}
	for _, required := range []string{
		"type QualificationFinancePort interface",
		"type OutboxInserter interface",
		"RecordQualifiedImpressionLocal(",
		"SetOutbox(",
		"SetAuditPort(",
	} {
		if !strings.Contains(delivery, required) {
			t.Errorf("delivery_service.go missing required explicit Finance/outbox/audit port %q", required)
		}
	}

	guard := readAP04QviSource(t, "../internal/pricing/promotion/contract/application/promotion_qualification_guard.go")
	for _, required := range []string{
		"promotion_qualification_processes",
		"status = 'pending'",
	} {
		if !strings.Contains(guard, required) {
			t.Errorf("promotion_qualification_guard.go missing pending-charge guard primitive %q", required)
		}
	}
	orchestration := readAP04QviSource(t, "../internal/pricing/promotion/contract/application/promotion_orchestration.go")
	if !strings.Contains(orchestration, "ensureNoPendingQualificationChargesTx(") {
		t.Error("promotion finalization must call ensureNoPendingQualificationChargesTx")
	}

	financeCommands := readAP04QviSource(t, "../internal/finance/application/promotion_commands.go")
	if !strings.Contains(financeCommands, "func (s *FinanceService) RecordQualifiedImpressionLocal(") {
		t.Error("Finance must expose RecordQualifiedImpressionLocal local transaction command")
	}
	if !strings.Contains(financeCommands, "s.db.WithTx(ctx, func(tx db.Tx) error {") {
		t.Error("Finance local QVI command must own its local transaction")
	}

	migration := readAP04QviSource(t, "../migrations/000001_canonical_schema.up.sql")
	const startMarker = "CREATE TABLE public.promotion_qualification_processes ("
	start := strings.Index(migration, startMarker)
	if start < 0 {
		t.Fatal("canonical schema missing promotion_qualification_processes")
	}
	end := strings.Index(migration[start:], ");")
	if end < 0 {
		t.Fatal("canonical schema promotion_qualification_processes has no statement end")
	}
	tableDDL := migration[start : start+end]
	for _, required := range []string{
		"qualified_impression_id uuid NOT NULL",
		"contract_id uuid NOT NULL",
		"idempotency_key text NOT NULL",
		"status text DEFAULT 'pending'::text NOT NULL",
		"UNIQUE (qualified_impression_id)",
		"UNIQUE (ticket_id)",
		"status = ANY (ARRAY['pending'::text, 'completed'::text])",
	} {
		if !strings.Contains(tableDDL, required) {
			t.Errorf("promotion_qualification_processes DDL missing %q", required)
		}
	}
	for _, forbidden := range []string{"financial_accounts", "ledger_", "billing_", "REFERENCES public.promotion_contracts"} {
		if strings.Contains(tableDDL, forbidden) {
			t.Errorf("promotion_qualification_processes must not create cross-domain FK/dependency %q", forbidden)
		}
	}

	worker := readAP04QviSource(t, "../internal/worker/promotion_qualification_recovery_worker.go")
	for _, required := range []string{
		"PromotionQualificationRecoveryWorker",
		"ProcessDueQualificationProcesses",
	} {
		if !strings.Contains(worker, required) {
			t.Errorf("qualification recovery worker missing %q", required)
		}
	}
}
