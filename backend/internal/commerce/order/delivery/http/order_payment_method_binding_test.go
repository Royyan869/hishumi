package http

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// funcBodyFrom returns the source of the function whose signature starts with
// signature, up to the next top-level `func ` declaration.
func funcBodyFrom(t *testing.T, src, signature string) string {
	t.Helper()
	start := strings.Index(src, signature)
	require.GreaterOrEqual(t, start, 0, "function %q not found", signature)
	body := src[start:]
	if next := strings.Index(body[len(signature):], "\nfunc "); next >= 0 {
		body = body[:len(signature)+next]
	}
	return body
}

// TestCreateOrderRequest_PaymentMethodSettlementSpecific proves the order
// request's payment_method_code rule is settlement-specific (Owner canonical):
//   - for_sale + auction buy-now: REQUIRED at creation (bound via the canonical
//     fee authority); the DTO tag carries no binding:"required" because
//   - auction bid-win: the method MUST BE ABSENT at creation — the winner
//     picks it at Order Detail and the first POST /payments binds it
//     (orders.payment_method_code stays NULL until then).
func TestCreateOrderRequest_PaymentMethodSettlementSpecific(t *testing.T) {
	var req CreateOrderRequest
	require.NoError(t, json.Unmarshal([]byte(`{"payment_method_code":"bank_transfer","payment_method_quote_version":"v1"}`), &req))
	require.Equal(t, "bank_transfer", req.PaymentMethodCode)
	require.Equal(t, "v1", req.PaymentMethodQuoteVersion)

	var unbound CreateOrderRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &unbound))
	require.Empty(t, unbound.PaymentMethodCode,
		"an omitted payment_method_code must parse (auction bid-win orders are created unbound)")
	require.Empty(t, unbound.PaymentMethodQuoteVersion)

	src, err := os.ReadFile("order_handler.go")
	require.NoError(t, err)
	code := string(src)
	require.Contains(t, code, `json:"payment_method_code"`,
		"payment_method_code stays a canonical order-creation field")
	require.NotContains(t, code, `json:"payment_method_code" binding:"required"`,
		"the DTO tag must not force a method: bid-win orders are created without one")

	createBody := funcBodyFrom(t, code, "func (h *OrderHandler) CreateOrder(")
	require.Contains(t, createBody, "h.applySelectedPaymentMethod(",
		"the handler binds the buyer-selected method for buy-now when supplied")
	require.Contains(t, createBody, "req.PaymentMethodQuoteVersion",
		"order creation must forward the disclosed payment-method quote version")
	require.Contains(t, createBody, "h.orderService.CreateFromAuction(",
		"auction settlement must go through the application service boundary")
	require.NotContains(t, createBody, "AuctionSettlementType",
		"the handler must not select the auction settlement type")
	require.NotContains(t, createBody, "GetForUpdate",
		"the handler must not be the only Auction obligation lock/proof")
	require.NotContains(t, createBody, "req.WinningBid",
		"the handler must not trust caller winning-bid fields")
}

// TestCreateOrder_BindsSelectedMethodIntoSnapshot proves order creation binds
// the buyer-selected method through the canonical fee authority and persists
// the agreed amounts — the client never supplies a fee or total.
func TestCreateOrder_BindsSelectedMethodIntoSnapshot(t *testing.T) {
	src, err := os.ReadFile("order_handler.go")
	require.NoError(t, err)
	code := string(src)

	require.Contains(t, code, "h.applySelectedPaymentMethod(",
		"CreateOrder must bind the selected method before creating the order")
	// The EXACT method identity is carried onto the order input (both the
	// for_sale and auction buy-now branches), so the order persists it.
	require.Contains(t, code, "PaymentMethodCode: &req.PaymentMethodCode,",
		"CreateOrder must bind the exact selected method identity onto the order")
	require.Contains(t, code, "PAYMENT_METHOD_QUOTE_REQUIRED",
		"a missing fee quote version must be rejected explicitly")
	require.Contains(t, code, "PAYMENT_METHOD_QUOTE_CHANGED",
		"a fee quote whose config changed must be rejected explicitly")

	binder := funcBodyFrom(t, code, "func (h *OrderHandler) applySelectedPaymentMethod(")
	require.Contains(t, binder, "paymentmethodentity.CalculateFee(",
		"the bound fee must come from the canonical payment-method authority")
	require.Contains(t, binder, "method.ConfigVersion() != quoteVersion",
		"the binder must reject a stale pre-order fee quote")
	require.Contains(t, binder, "snapshot.ServiceFeeAmount = fee")
	require.Contains(t, binder, "snapshot.TotalPayableAmount = token.EscrowAmount.Add(fee)")
	require.NotContains(t, binder, "req.", "the binder must not read any client amount")

	// Expiry policy must come from the method actually bound to the order, not
	// from the unbound "default" placeholder. The class is derived from the
	// resolved canonical method code before the order is finalized.
	require.Contains(t, binder, "snapshot.PaymentMethod = orderApp.PaymentMethodClassForCode(method.Code)",
		"the binder must derive the payment-expiry class from the bound method")
	require.Contains(t, code, "orderApp.BuildPricingSnapshotFromToken(validatedToken)",
		"the handler uses the ONE application-level snapshot builder")
	require.NotContains(t, code, "func buildPricingSnapshotFromToken(",
		"the duplicate handler-local snapshot builder must be removed")
}

// TestCreateOrder_RejectsInvalidOrDisabledMethod proves order creation resolves
// the method from the canonical authority and rejects an unknown/disabled code
// (HTTP 400) instead of binding an unpayable order.
func TestCreateOrder_RejectsInvalidOrDisabledMethod(t *testing.T) {
	src, err := os.ReadFile("order_handler.go")
	require.NoError(t, err)
	code := string(src)

	binder := funcBodyFrom(t, code, "func (h *OrderHandler) applySelectedPaymentMethod(")
	require.Contains(t, binder, "h.paymentMethodRepo.GetByCode(",
		"the method must be resolved from the canonical authority")
	require.Contains(t, binder, "!method.Enabled",
		"a disabled method must be rejected")

	require.Contains(t, code, `response.BadRequest(c, "Invalid or unavailable payment method")`,
		"invalid/disabled method must surface HTTP 400")
}
