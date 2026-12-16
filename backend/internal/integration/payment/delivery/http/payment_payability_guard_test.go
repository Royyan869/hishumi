package http

import (
	"strings"
	"testing"
)

// TestPaymentPayabilityGuard_PositionedBeforeMidtrans proves that the
// CreatePayment application service rejects non-payable orders BEFORE any
// payment row INSERT or Midtrans Snap API call, and the HTTP handler maps those
// rejections to the existing response contract.
func TestPaymentPayabilityGuard_PositionedBeforeMidtrans(t *testing.T) {
	appCode := readSourceFile(t, "../../application/payment_initiation_service.go")
	body := funcBodyFrom(t, appCode, "func (s *PaymentInitiationService) CreatePayment(")

	// --- Guard 1: order status must be pending_payment ---
	statusGuard := strings.Index(body, "order.Status != orderentity.StatusPending")
	if statusGuard < 0 {
		t.Fatal("MISSING: order status guard (order.Status != orderentity.StatusPending) not found in CreatePayment")
	}

	// --- Guard 2: payment window must not be expired ---
	expiryGuard := strings.Index(body, "time.Now().After(order.PaymentExpiresAt)")
	if expiryGuard < 0 {
		t.Fatal("MISSING: expiry guard (time.Now().After(order.PaymentExpiresAt)) not found in CreatePayment")
	}

	// --- Payment row INSERT site ---
	paymentInsert := strings.Index(body, "s.paymentRepo.CreatePayment(")
	if paymentInsert < 0 {
		t.Fatal("paymentRepo.CreatePayment call not found in CreatePayment (structure changed?)")
	}

	// --- Midtrans call site ---
	midtransCall := strings.Index(body, "s.createMidtransTransaction(")
	if midtransCall < 0 {
		t.Fatal("createMidtransTransaction call not found in CreatePayment (structure changed?)")
	}

	// --- Position assertions: guards must precede both payment write sites ---
	if statusGuard >= paymentInsert {
		t.Errorf("REGRESSION: status guard (pos %d) appears AFTER paymentRepo.CreatePayment (pos %d); "+
			"non-payable orders can reach payment INSERT", statusGuard, paymentInsert)
	}
	if statusGuard >= midtransCall {
		t.Errorf("REGRESSION: status guard (pos %d) appears AFTER createMidtransTransaction (pos %d); "+
			"non-payable orders can reach Midtrans", statusGuard, midtransCall)
	}
	if expiryGuard >= paymentInsert {
		t.Errorf("REGRESSION: expiry guard (pos %d) appears AFTER paymentRepo.CreatePayment (pos %d); "+
			"expired orders can reach payment INSERT", expiryGuard, paymentInsert)
	}
	if expiryGuard >= midtransCall {
		t.Errorf("REGRESSION: expiry guard (pos %d) appears AFTER createMidtransTransaction (pos %d); "+
			"expired orders can reach Midtrans", expiryGuard, midtransCall)
	}

	// --- Verify rejection semantics across the application/delivery boundary ---
	if !strings.Contains(body, "return nil, &OrderNotPayableError{Status: string(order.Status)}") {
		t.Fatal("MISSING: status guard must fail closed with OrderNotPayableError")
	}
	if !strings.Contains(body, "return nil, ErrPaymentWindowExpired") {
		t.Fatal("MISSING: expiry guard must fail closed with ErrPaymentWindowExpired")
	}

	handlerCode := readSourceFile(t, "payment_handler.go")
	handlerBody := funcBodyFrom(t, handlerCode, "func (h *PaymentHandler) CreatePayment(")
	if !strings.Contains(handlerBody, `"Order is not payable. Current status: %s"`) ||
		!strings.Contains(handlerBody, "response.Conflict(c,") {
		t.Fatal("MISSING: handler must map OrderNotPayableError to the existing conflict response")
	}
	if !strings.Contains(handlerBody, `response.Gone(c, "Payment window has expired for this order")`) {
		t.Fatal("MISSING: handler must map ErrPaymentWindowExpired to the existing gone response")
	}
}

// TestPaymentReuseGuard_HandlesLookupErrors verifies that the existing-payment
// lookup fails closed on real DB errors but still allows the no-rows case to
// proceed to a fresh payment creation.
func TestPaymentReuseGuard_HandlesLookupErrors(t *testing.T) {
	appCode := readSourceFile(t, "../../application/payment_initiation_service.go")
	body := funcBodyFrom(t, appCode, "func (s *PaymentInitiationService) CreatePayment(")

	if !strings.Contains(body, `.Error() != "no rows in result set"`) {
		t.Fatal("reuse guard must treat no rows in result set as a non-fatal miss")
	}
	// The reuse lookup runs inside the canonical payment transaction; a real
	// lookup failure propagates and the application fails closed with
	// ErrCreatePaymentFailed, which the handler maps to an internal error.
	if !strings.Contains(body, "return nil, ErrCreatePaymentFailed") {
		t.Fatal("reuse guard must fail closed with ErrCreatePaymentFailed when the existing payment lookup fails")
	}
	if strings.Contains(body, "existingPayment.IsPending()") {
		t.Fatal("reuse guard must not require existingPayment.IsPending(); non-expired active payments should be reused regardless of status")
	}

	handlerCode := readSourceFile(t, "payment_handler.go")
	handlerBody := funcBodyFrom(t, handlerCode, "func (h *PaymentHandler) CreatePayment(")
	if !strings.Contains(handlerBody, `response.InternalServerError(c, "Failed to create payment")`) {
		t.Fatal("handler must map failing payment creation to the existing internal error response")
	}
	if !strings.Contains(handlerBody, `"status":`) {
		t.Fatal("reuse response must include the existing payment status")
	}
}
