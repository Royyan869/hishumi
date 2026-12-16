package application

import (
	"os"
	"strings"
	"testing"
)

// TestInitiateBillingPayment_MethodAwareReuse is a source contract for F1.
//
// The canonical billing payment engine must never silently reuse a pending
// billing payment created for a DIFFERENT payment method: a method switch
// terminalizes the superseded attempt and creates a fresh canonical payment,
// mirroring the canonical seller-subscription lifecycle. The reuse candidate
// must come from the deterministic, active-only lookup (F2), never the
// unscoped GetPaymentByReference.
func TestInitiateBillingPayment_MethodAwareReuse(t *testing.T) {
	src, err := os.ReadFile("payment_initiation_service.go")
	if err != nil {
		t.Fatalf("read payment initiation service: %v", err)
	}
	intentSrc, err := os.ReadFile("../../../finance/billing/application/billing_payment_initiation_service.go")
	if err != nil {
		t.Fatalf("read billing payment initiation service: %v", err)
	}
	body := funcBodyFrom(t, string(src), "func (s *PaymentInitiationService) InitiateBillingPayment(")
	withActive := funcBodyFrom(t, string(intentSrc), "func (s *BillingPaymentInitiationService) claimBillingPaymentWithActive(")
	withoutActive := funcBodyFrom(t, string(intentSrc), "func (s *BillingPaymentInitiationService) claimBillingPaymentWithoutActive(")
	hint := funcBodyFrom(t, string(intentSrc), "func (s *BillingPaymentInitiationService) findActiveBillingPaymentHint(")
	all := body + withActive + withoutActive + hint

	// The endpoint delegates to the one canonical two-shape intent claim
	// owned by the billing application service.
	if !strings.Contains(body, "ClaimBillingPaymentIntent(") {
		t.Fatal("InitiateBillingPayment must delegate to the canonical billing payment initiation service")
	}
	// Shape 1's hint and Shape 2's re-read both use the active-only lookup.
	if !strings.Contains(hint, "FindActiveBillingPayment(") ||
		!strings.Contains(withoutActive, "FindActiveBillingPayment(") {
		t.Fatal("the active hint and Shape 2 re-read must use FindActiveBillingPayment")
	}
	if !strings.Contains(withActive, "GetByIDForUpdate(") {
		t.Fatal("Shape 1 must lock the active payment first")
	}
	if !strings.Contains(withActive, "FindPendingBillingPayment(") {
		t.Fatal("Shape 1 must retain the pending continuation query")
	}
	// F1: reuse must never use the unscoped reference lookup.
	if strings.Contains(all, "GetPaymentByReference(") {
		t.Fatal("billing initiation must not use the unscoped GetPaymentByReference for reuse")
	}
	// F1: method identity is compared before any reuse.
	if !strings.Contains(withActive, "*payment.PaymentMethodCode == method.Code") {
		t.Fatal("Shape 1 must compare the requested method identity before reuse")
	}
	// F1: a different method supersedes the stale pending payment.
	for _, want := range []string{
		"MarkAsFailed(ctx, tx, payment.ID, paymentrepo.PaymentStatusCancel)",
	} {
		if !strings.Contains(withActive, want) {
			t.Fatalf("Shape 1 must supersede a stale pending payment (%q)", want)
		}
	}
}

// TestInitiateBillingPayment_URLCannotFailSilently is the source contract for
// the billing URL-persistence lifecycle: the Snap URL must be persisted through
// the pending-only conditional update, a persistence failure must be returned
// (never logged and swallowed), and the ambiguous "transaction may already
// exist" gateway answer must be resolved through the bounded durable-URL lookup.
func TestInitiateBillingPayment_URLCannotFailSilently(t *testing.T) {
	src, err := os.ReadFile("payment_initiation_service.go")
	if err != nil {
		t.Fatalf("read payment initiation service: %v", err)
	}
	handlerSrc, err := os.ReadFile("../delivery/http/payment_handler.go")
	if err != nil {
		t.Fatalf("read payment handler: %v", err)
	}

	initiate := funcBodyFrom(t, string(src), "func (s *PaymentInitiationService) InitiateBillingPayment(")
	for _, want := range []string{
		"UpdatePendingPaymentURL(",
		"persist billing payment URL",
		"isSnapExistingTransactionPossible(",
		"waitForPersistedPayment(",
	} {
		if !strings.Contains(initiate, want) {
			t.Fatalf("InitiateBillingPayment must persist the URL safely (%q missing)", want)
		}
	}
	if strings.Contains(initiate, "Failed to update billing payment URL") {
		t.Fatal("InitiateBillingPayment must not log-and-continue when the URL persistence fails")
	}

	create := funcBodyFrom(t, string(handlerSrc), "func (h *PaymentHandler) CreateBillingPayment(")
	for _, want := range []string{
		"IsPaymentNotPending(err)",
		"Failed to persist billing payment URL",
	} {
		if !strings.Contains(create, want) {
			t.Fatalf("CreateBillingPayment must surface URL-persistence failures clearly (%q missing)", want)
		}
	}
}
