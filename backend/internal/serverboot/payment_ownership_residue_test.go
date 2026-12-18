package serverboot

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestPaymentOwnershipResidue_ServerbootIsCompositionOnly proves the ARC-BE-001
// extraction boundary: serverboot owns payment composition only, not payment
// HTTP delivery, request DTOs, payment-intent lifecycle, billing claim/locking,
// or promotion funding eligibility.
func TestPaymentOwnershipResidue_ServerbootIsCompositionOnly(t *testing.T) {
	if _, err := os.Stat("payment_intent_lifecycle.go"); err == nil {
		t.Fatal("serverboot/payment_intent_lifecycle.go must be purged; lifecycle helpers belong to payment application")
	}
	if _, err := os.Stat("payment_billing_intent.go"); err == nil {
		t.Fatal("serverboot/payment_billing_intent.go must be purged; billing intent belongs to billing application")
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read serverboot dir: %v", err)
	}

	forbidden := []string{
		"CorePaymentHandler",
		"type CreatePaymentRequest struct",
		"type CreateBillingPaymentRequest struct",
		"PaymentDiscoverySyncer",
		"type BillingPaymentResult struct",
		"paymentIntentReuseDecision",
		"decidePaymentIntentReuse(",
		"hasUsablePaymentURL(",
		"isSnapExistingTransactionPossible(",
		"waitForPersistedPayment(",
		"func resolveOrderPaymentAmounts(",
		"func buildCanonicalPaymentMethodOptions(",
		"func loadOrderPricingTokenSnapshot(",
		"ClaimBillingPaymentIntent(",
		"FindActiveBillingPayment(",
		"FindPendingBillingPayment(",
		"GetByIDForUpdate(",
	}

	var dependenciesSrc string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(".", entry.Name())
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		code := string(raw)
		if entry.Name() == "dependencies.go" {
			dependenciesSrc = code
		}
		for _, token := range forbidden {
			if strings.Contains(code, token) {
				t.Fatalf("serverboot production source %s still contains payment residue %q", entry.Name(), token)
			}
		}
	}

	for _, want := range []string{
		"paymentApp.NewPaymentInitiationService(",
		"paymentApp.NewPaymentQueryService(",
		"paymentHTTP.NewPaymentHandler(",
	} {
		if !strings.Contains(dependenciesSrc, want) {
			t.Fatalf("serverboot must only construct/wire the canonical payment services and handler (%q missing)", want)
		}
	}
	if !regexp.MustCompile(`(?m)^[ \t]*PaymentHandler:[ \t]+paymentHandler,[ \t]*$`).MatchString(dependenciesSrc) {
		t.Fatal("serverboot must inject the canonical payment handler into Dependencies")
	}
}
