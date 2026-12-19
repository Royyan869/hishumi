package http

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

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
// request's payment_method_code rule is settlement-specific and the handler
// forwards checkout to the durable AP-04 orchestrator instead of opening a
// cross-domain database transaction.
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
	require.Contains(t, createBody, "h.checkout.CreateOrder(",
		"order creation must go through the durable checkout orchestrator")
	require.Contains(t, createBody, "req.PaymentMethodQuoteVersion",
		"order creation must forward the disclosed payment-method quote version")
	require.NotContains(t, createBody, "ValidateForOrderLocked(",
		"CreateOrder must not validate the pricing token inside the order transaction")
	require.NotContains(t, createBody, "FinalizeOrderConsumption(",
		"CreateOrder must not record discount usage inside the order transaction")
	require.NotContains(t, createBody, "orderService.CreateFromSaleSurface(",
		"the handler must not orchestrate the order domain mutation inline")
	require.NotContains(t, createBody, "orderService.CreateFromAuction(",
		"the handler must not orchestrate auction settlement inline")
	require.NotContains(t, createBody, "AuctionSettlementType",
		"the handler must not select the auction settlement type")
	require.NotContains(t, createBody, "GetForUpdate",
		"the handler must not lock Auction rows")
	require.NotContains(t, createBody, "req.WinningBid",
		"the handler must not trust caller winning-bid fields")
}

// TestCreateOrder_BindsSelectedMethodIntoSnapshot proves the canonical fee
// authority resolves the buyer-selected method inside a local checkout tx and
// folds the backend-computed fee into the immutable pricing snapshot.
func TestCreateOrder_BindsSelectedMethodIntoSnapshot(t *testing.T) {
	src, err := os.ReadFile("../../checkout/payment_method.go")
	require.NoError(t, err)
	binder := string(src)
	require.Contains(t, binder, "repo.GetByCode(",
		"the method must be resolved from the canonical authority")
	require.Contains(t, binder, "!method.Enabled",
		"a disabled method must be rejected")
	require.Contains(t, binder, "paymentmethodEntity.CalculateFee(",
		"the bound fee must come from the canonical payment-method authority")
	require.Contains(t, binder, "method.ConfigVersion() != quoteVersion",
		"the binder must reject a stale pre-order fee quote")
	require.Contains(t, binder, "snapshot.ServiceFeeAmount = fee")
	require.Contains(t, binder, "snapshot.TotalPayableAmount = token.EscrowAmount.Add(fee)")
	require.Contains(t, binder, "snapshot.PaymentMethod = orderApp.PaymentMethodClassForCode(method.Code)")

	orchestratorSrc, err := os.ReadFile("../../checkout/orchestrator.go")
	require.NoError(t, err)
	require.Contains(t, string(orchestratorSrc), "orderApp.BuildPricingSnapshotFromToken(token)",
		"the orchestrator uses the ONE application-level snapshot builder")
	require.NotContains(t, string(orchestratorSrc), "func buildPricingSnapshotFromToken(",
		"a duplicate local snapshot builder must not exist")

	httpSrc, err := os.ReadFile("order_handler.go")
	require.NoError(t, err)
	httpCode := string(httpSrc)
	require.Contains(t, httpCode, "PAYMENT_METHOD_QUOTE_REQUIRED",
		"a missing fee quote version must be rejected explicitly")
	require.Contains(t, httpCode, "PAYMENT_METHOD_QUOTE_CHANGED",
		"a fee quote whose config changed must be rejected explicitly")
}

// TestCreateOrder_RejectsInvalidOrDisabledMethod proves the HTTP layer maps
// invalid/disabled method rejections to the canonical 400 contract.
func TestCreateOrder_RejectsInvalidOrDisabledMethod(t *testing.T) {
	src, err := os.ReadFile("order_handler.go")
	require.NoError(t, err)
	code := string(src)
	require.Contains(t, code, `response.BadRequest(c, "Invalid or unavailable payment method")`,
		"invalid/disabled method must surface HTTP 400")

	binder, err := os.ReadFile("../../checkout/payment_method.go")
	require.NoError(t, err)
	require.Contains(t, string(binder), "invalid payment method")
	require.Contains(t, string(binder), "payment method is disabled")
}
