package http

import (
	"strings"
	"testing"
)

// TestGetPayment_AuthGuards verifies that the payment detail handler fails
// closed for unauthenticated and unauthorized access before returning data.
func TestGetPayment_AuthGuards(t *testing.T) {
	code := readSourceFile(t, "payment_handler.go")

	body := funcBodyFrom(t, code, "func (h *PaymentHandler) GetPayment(")

	if !strings.Contains(body, "response.Unauthorized(c, \"User not authenticated\")") {
		t.Fatal("GetPayment must reject unauthenticated requests with response.Unauthorized")
	}
	if !strings.Contains(body, "response.Forbidden(c, \"You can only view your own payments\")") {
		t.Fatal("GetPayment must reject non-owner access with response.Forbidden")
	}
	// Behavior-preserving extraction: GetPayment still reads with the
	// background context rather than the request context.
	if !strings.Contains(body, "ctx := context.Background()") {
		t.Fatal("GetPayment must preserve its existing context.Background() behavior")
	}

	appCode := readSourceFile(t, "../../application/payment_query_service.go")
	appBody := funcBodyFrom(t, appCode, "func (s *PaymentQueryService) GetPayment(")
	if !strings.Contains(appBody, "payment.UserID != userID") {
		t.Fatal("GetPayment must compare payment.UserID with the authenticated userID")
	}
	if !strings.Contains(appBody, "ErrPaymentAccessForbidden") {
		t.Fatal("GetPayment must fail closed for non-owner access")
	}
}
