package application

import (
	"os"
	"strings"
	"testing"
)

// TestBillingPaymentIntent_CanonicalOwnership proves the billing payment-intent
// claim/locking protocol and promotion funding guard live in their canonical
// application owners, not in serverboot.
func TestBillingPaymentIntent_CanonicalOwnership(t *testing.T) {
	if _, err := os.Stat("../../../serverboot/payment_billing_intent.go"); err == nil {
		t.Fatal("serverboot/payment_billing_intent.go must be purged; billing intent belongs to finance/billing/application")
	}

	depsSrc, err := os.ReadFile("../../../serverboot/dependencies.go")
	if err != nil {
		t.Fatalf("read serverboot dependencies: %v", err)
	}
	for _, forbidden := range []string{
		"lockPromotionContractForPayment",
		"claimBillingPaymentIntent",
		"claimBillingPaymentWithActive",
		"claimBillingPaymentWithoutActive",
		"runBoundedPaymentIntent",
		"errPaymentIntentRestart",
		"FROM promotion_contracts",
		"promotion_contract_creatives",
	} {
		if strings.Contains(string(depsSrc), forbidden) {
			t.Fatalf("serverboot must not own billing intent or promotion eligibility logic (%q)", forbidden)
		}
	}

	serviceSrc, err := os.ReadFile("billing_payment_initiation_service.go")
	if err != nil {
		t.Fatalf("read billing payment initiation service: %v", err)
	}
	for _, want := range []string{
		"func (s *BillingPaymentInitiationService) ClaimBillingPaymentIntent(",
		"func (s *BillingPaymentInitiationService) claimBillingPaymentWithActive(",
		"func (s *BillingPaymentInitiationService) claimBillingPaymentWithoutActive(",
		"cutover.AssertWritable(ctx, tx)",
		"SELECT clock_timestamp()",
		"PromotionFundingPaymentGuard",
	} {
		if !strings.Contains(string(serviceSrc), want) {
			t.Fatalf("billing application service is missing canonical billing intent contract %q", want)
		}
	}

	guardSrc, err := os.ReadFile("../../../pricing/promotion/contract/application/payment_funding_guard.go")
	if err != nil {
		t.Fatalf("read promotion payment funding guard: %v", err)
	}
	for _, want := range []string{
		"func (s *PromotionContractService) LockPromotionContractForPayment(",
		"s.repo.GetForUpdate(ctx, tx, billing.TargetID)",
		"contractEntity.StatusPrepared",
		"contract.ApprovedAt == nil || !contract.ApprovalSource.IsValid()",
		"contract.FundingExpiresAt",
		"contractEntity.KindExternal",
		"contractEntity.CreativeStatusActive",
		"NormalizedDestinationURL",
		"CreativeHasActiveMedia",
	} {
		if !strings.Contains(string(guardSrc), want) {
			t.Fatalf("promotion contract application is missing canonical payment funding predicate %q", want)
		}
	}
}
