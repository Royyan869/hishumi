package http

import (
	"strings"
	"testing"
)

// TestCreatePayment_PersistsCanonicalPaymentMethodOnPayment proves the buyer's
// selected method is persisted on the payment record, not on an orders shadow
// field.
func TestCreatePayment_PersistsCanonicalPaymentMethodOnPayment(t *testing.T) {
	handlerCode := readSourceFile(t, "payment_handler.go")
	appCode := readSourceFile(t, "../../application/payment_initiation_service.go")
	body := funcBodyFrom(t, appCode, "func (s *PaymentInitiationService) CreatePayment(")

	methodResolved := strings.Index(body, "s.paymentMethodRepo.GetByCode(")
	if methodResolved < 0 {
		t.Fatal("MISSING: CreatePayment must resolve the buyer-selected method via paymentMethodRepo.GetByCode")
	}

	createInput := strings.Index(body, "PaymentMethodCode: &methodCode,")
	if createInput < 0 {
		t.Fatal("MISSING: CreatePayment must persist the canonical method on the payment record")
	}

	paymentInsert := strings.Index(body, "s.paymentRepo.CreatePayment(")
	if paymentInsert < 0 {
		t.Fatal("paymentRepo.CreatePayment call not found in CreatePayment")
	}

	if methodResolved >= paymentInsert {
		t.Errorf("REGRESSION: method resolution (pos %d) must happen BEFORE the payment INSERT (pos %d) - gross_amount depends on it", methodResolved, paymentInsert)
	}
	if createInput > paymentInsert {
		t.Errorf("REGRESSION: payment method persistence (pos %d) must appear in the CreatePayment input before the payment INSERT call site (pos %d)", createInput, paymentInsert)
	}

	if !strings.Contains(handlerCode, `json:"payment_method_code" binding:"required"`) {
		t.Fatal("MISSING: CreatePaymentRequest must require payment_method_code from the client")
	}

	reqStart := strings.Index(handlerCode, "type CreatePaymentRequest struct {")
	reqEnd := strings.Index(handlerCode[reqStart:], "\n}")
	reqBody := handlerCode[reqStart : reqStart+reqEnd]
	if strings.Contains(reqBody, "GrossAmount") {
		t.Fatal("REGRESSION: CreatePaymentRequest must not accept a client-supplied GrossAmount field")
	}
}

// TestCreatePayment_RejectsDisabledMethod proves CreatePayment checks
// method.Enabled and rejects before the payment INSERT.
func TestCreatePayment_RejectsDisabledMethod(t *testing.T) {
	appCode := readSourceFile(t, "../../application/payment_initiation_service.go")
	body := funcBodyFrom(t, appCode, "func (s *PaymentInitiationService) CreatePayment(")

	disabledGuard := strings.Index(body, "!method.Enabled")
	if disabledGuard < 0 {
		t.Fatal("MISSING: CreatePayment must reject a disabled method (!method.Enabled)")
	}

	paymentInsert := strings.Index(body, "s.paymentRepo.CreatePayment(")
	if paymentInsert < 0 {
		t.Fatal("paymentRepo.CreatePayment call not found in CreatePayment")
	}
	if disabledGuard >= paymentInsert {
		t.Errorf("REGRESSION: disabled-method guard (pos %d) must appear BEFORE the payment INSERT (pos %d)", disabledGuard, paymentInsert)
	}
}

// TestCreatePayment_UsesCanonicalBuyerBaseSnapshot proves CreatePayment and
// ListPaymentMethods read the immutable total_before_coins snapshot rather than
// the mutable total_payable_amount field.
func TestCreatePayment_UsesCanonicalBuyerBaseSnapshot(t *testing.T) {
	appInitCode := readSourceFile(t, "../../application/payment_initiation_service.go")
	appQueryCode := readSourceFile(t, "../../application/payment_query_service.go")
	code := appInitCode + appQueryCode

	if !strings.Contains(code, "baseAmount := order.BuyerFundedBaseAmount") {
		t.Fatal("MISSING: payment flow must read order.BuyerFundedBaseAmount as the buyer base snapshot")
	}
	if strings.Contains(code, "baseAmount := order.TotalPayableAmount") {
		t.Fatal("REGRESSION: payment flow must not derive the buyer base from order.TotalPayableAmount")
	}
	if !strings.Contains(code, "BuyerFundedBaseAmount") {
		t.Fatal("MISSING: payment flow source should reference the canonical total_before_coins snapshot")
	}
}

// TestUpdatePaymentSelection_DoesNotTouchStaleOrderPaymentMethod proves the
// order repository update no longer writes a nonexistent orders.payment_method
// column while still persisting the buyer-facing fee projection.
func TestUpdatePaymentSelection_DoesNotTouchStaleOrderPaymentMethod(t *testing.T) {
	code := readSourceFile(t, "../../../../commerce/order/infrastructure/repository/order_repository.go")

	body := funcBodyFrom(t, code, "func (r *OrderRepository) UpdatePaymentSelectionTx(")

	if strings.Contains(body, "payment_method =") {
		t.Fatal("REGRESSION: UpdatePaymentSelectionTx must not write the stale orders.payment_method field")
	}
	if strings.Contains(body, "buyer_funded_base_amount =") {
		t.Fatal("REGRESSION: UpdatePaymentSelectionTx must not write buyer_funded_base_amount")
	}
	if !strings.Contains(body, "service_fee_amount = $2") {
		t.Fatal("MISSING: UpdatePaymentSelectionTx must still persist the buyer payment fee projection")
	}
	if !strings.Contains(body, "total_payable_amount = $3") {
		t.Fatal("MISSING: UpdatePaymentSelectionTx must still persist the buyer gross projection")
	}
}

// TestListPaymentMethods_ExposesOneCanonicalAmountKey proves the payment method
// presentation contract converges on exactly ONE order amount key:
// base_amount = order.BuyerFundedBaseAmount (PD+S buyer base) — FIN-R01E-C.
// The obsolete escrow_amount alias and a duplicate buyer_funded_base_amount
// key must never reappear on GET /payments/methods.
func TestListPaymentMethods_ExposesOneCanonicalAmountKey(t *testing.T) {
	handlerCode := readSourceFile(t, "payment_handler.go")
	handlerBody := funcBodyFrom(t, handlerCode, "func (h *PaymentHandler) ListPaymentMethods(")
	appCode := readSourceFile(t, "../../application/payment_query_service.go")
	appBody := funcBodyFrom(t, appCode, "func (s *PaymentQueryService) ListPaymentMethods(")

	if got := strings.Count(handlerBody, `"base_amount":`); got != 1 {
		t.Fatalf("CANONICAL CONTRACT: ListPaymentMethods must emit exactly one base_amount key, found %d", got)
	}
	if !strings.Contains(appBody, "baseAmount := order.BuyerFundedBaseAmount") {
		t.Fatal("MISSING: base_amount must be derived from order.BuyerFundedBaseAmount (PD+S)")
	}
	for _, banned := range []string{`"escrow_amount"`, `"buyer_funded_base_amount"`} {
		if strings.Contains(handlerBody, banned) {
			t.Fatalf("REGRESSION: ListPaymentMethods must not emit %s — base_amount is the single presentation key", banned)
		}
	}
}
