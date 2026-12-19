package tests

import (
	"os"
	"strings"
	"testing"
)

func readAP04PromotionSource(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// TestAP04_PromotionFundingTransactionBoundaryShape locks the structural
// boundary for Promotion approval, funding settlement, finalization and
// release: no cross-domain DB transaction, no direct ledger repository access
// from Promotion, and no billing-side finalizer mutation inside a shared tx.
func TestAP04_PromotionFundingTransactionBoundaryShape(t *testing.T) {
	promotionFiles := []string{
		"../internal/pricing/promotion/contract/application/contract_service.go",
		"../internal/pricing/promotion/contract/application/promotion_orchestration.go",
		"../internal/pricing/promotion/contract/application/promotion_settlement_orchestration.go",
		"../internal/pricing/promotion/contract/application/pause_service.go",
	}
	for _, rel := range promotionFiles {
		src := readAP04PromotionSource(t, rel)
		for _, forbidden := range []string{
			"ledgerRepoImpl",
			"LedgerRepository",
			"GetAccountBalanceForUpdate(",
			"GetOrCreateHolderAccount(",
			"finance.RecordPromotion",
			"finance.ApplyPromotionCredit",
			"finance.RecordQualified",
		} {
			if strings.Contains(src, forbidden) {
				t.Errorf("%s still contains forbidden direct ledger/cross-domain primitive %q", rel, forbidden)
			}
		}
	}

	contract := readAP04PromotionSource(t, "../internal/pricing/promotion/contract/application/contract_service.go")
	for _, forbidden := range []string{
		"billing.CreatePromotionFundingBilling(",
		"billing.LockFundingByContract(",
		"billing.MarkFailed(",
		"billing.GetFundingByContract(ctx, tx",
		"s.finance.",
		"s.ledger.",
	} {
		if strings.Contains(contract, forbidden) {
			t.Errorf("contract service still uses cross-domain tx primitive %q", forbidden)
		}
	}

	orchestration := readAP04PromotionSource(t, "../internal/pricing/promotion/contract/application/promotion_orchestration.go")
	for _, required := range []string{
		"ApplyPromotionCreditToBudgetLocal(",
		"EnsurePromotionFundingBillingLocal(",
		"RecordPromotionAllocationReleaseSplitLocal(",
		"MarkPromotionFundingBillingFailedLocal(",
		"promotion_lifecycle_processes",
		"promotion_contract_locks",
	} {
		if !strings.Contains(orchestration, required) {
			t.Errorf("promotion orchestration missing required local command/process primitive %q", required)
		}
	}

	settlement := readAP04PromotionSource(t, "../internal/pricing/promotion/contract/application/promotion_settlement_orchestration.go")
	for _, required := range []string{
		"SettlePromotionFunding(",
		"RecordPromotionContractFundingLocal(",
		"RecordPromotionLateCaptureRefundLocal(",
		"MarkPromotionFundingBillingPaidLocal(",
		"RecordBillingPaymentFeeRevenueLocal(",
		"ProcessDuePromotionProcesses(",
		"ResumePromotionProcess(",
	} {
		if !strings.Contains(settlement, required) {
			t.Errorf("promotion settlement orchestration missing required local command %q", required)
		}
	}

	billingSettlement := readAP04PromotionSource(t, "../internal/finance/billing/application/billing_settlement.go")
	for _, forbidden := range []string{
		"FinalizePromotionContractFunding",
		"RecordPromotionLateCapture(",
		"fundingFinalizer",
	} {
		if strings.Contains(billingSettlement, forbidden) {
			t.Errorf("billing settlement still invokes cross-domain finalizer %q", forbidden)
		}
	}
	for _, required := range []string{
		"EnsurePromotionFundingBillingLocal(",
		"MarkPromotionFundingBillingPaidLocal(",
		"MarkPromotionFundingBillingFailedLocal(",
		"fundingOrchestrator.SettlePromotionFunding(",
	} {
		if !strings.Contains(billingSettlement, required) {
			t.Errorf("billing settlement missing domain-local orchestrator command %q", required)
		}
	}

	delivery := readAP04PromotionSource(t, "../internal/pricing/promotion/delivery/application/delivery_service.go")
	if strings.Contains(delivery, "ledgerRepoImpl") || strings.Contains(delivery, "LedgerRepository") {
		t.Error("delivery service must read allocation balance through Finance query contract, not ledger repository")
	}

	migration := readAP04PromotionSource(t, "../migrations/000001_canonical_schema.up.sql")
	for _, required := range []string{
		"CREATE TABLE public.promotion_lifecycle_processes",
		"CREATE TABLE public.promotion_contract_locks",
	} {
		if !strings.Contains(migration, required) {
			t.Errorf("canonical schema missing %q", required)
		}
	}
	if strings.Contains(migration, "promotion_contracts_allocation_account_id_fkey") {
		t.Error("cross-domain FK promotion_contracts -> financial_accounts must stay removed")
	}
}
