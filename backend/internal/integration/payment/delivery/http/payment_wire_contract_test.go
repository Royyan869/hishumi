package http

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
)

// paymentWireContractFixture is the SINGLE cross-language definition of the
// payment wire contract. It lives with the mobile test suite that consumes it
// and is read from here so the backend half proves the canonical handler still
// emits exactly those keys. There is deliberately no second copy of the shape.
//
// Dart half:
//
//	apps/mobile/test/domains/finance/transaction/payment/data/dto/payment_wire_contract_test.dart
const paymentWireContractFixture = "../../../../../../apps/mobile/test/fixtures/payment_wire_contract.json"

type paymentWireBlock struct {
	Handler       string                     `json:"handler"`
	ForbiddenKeys []string                   `json:"forbidden_response_keys"`
	Response      map[string]json.RawMessage `json:"response"`
}

type paymentWireFixture struct {
	CreatePaymentRequest       map[string]json.RawMessage `json:"create_payment_request"`
	CreatePayment              paymentWireBlock           `json:"create_payment"`
	ListPaymentMethods         paymentWireBlock           `json:"list_payment_methods"`
	GetPayment                 paymentWireBlock           `json:"get_payment"`
	GetPaymentNoVerdict        paymentWireBlock           `json:"get_payment_no_verdict"`
	ListPreOrderPaymentMethods paymentWireBlock           `json:"list_pre_order_payment_methods"`
	SyncPayment                paymentWireBlock           `json:"sync_payment"`
	CreateBillingPayment       paymentWireBlock           `json:"create_billing_payment"`
}

func loadPaymentWireFixture(t *testing.T) paymentWireFixture {
	t.Helper()

	raw, err := os.ReadFile(filepath.FromSlash(paymentWireContractFixture))
	if err != nil {
		t.Fatalf("read payment wire fixture %s: %v", paymentWireContractFixture, err)
	}

	var fixture paymentWireFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode payment wire fixture: %v", err)
	}
	for name, block := range map[string]paymentWireBlock{
		"create_payment":                 fixture.CreatePayment,
		"list_payment_methods":           fixture.ListPaymentMethods,
		"get_payment":                    fixture.GetPayment,
		"get_payment_no_verdict":         fixture.GetPaymentNoVerdict,
		"list_pre_order_payment_methods": fixture.ListPreOrderPaymentMethods,
		"sync_payment":                   fixture.SyncPayment,
		"create_billing_payment":         fixture.CreateBillingPayment,
	} {
		if len(block.Response) == 0 {
			t.Fatalf("payment wire fixture must declare non-empty %s response block", name)
		}
	}
	return fixture
}

// ginHKeysInFunc returns every top-level key of every `gin.H{...}` literal
// inside the function whose signature starts with signature.
//
// Only depth-1 keys are collected, so nested literals (e.g. the inline
// func() *string closures used for nullable response fields) cannot leak keys
// into the set. String literals are skipped while scanning, so braces inside
// strings never affect brace depth.
func ginHKeysInFunc(t *testing.T, src, signature string) map[string]bool {
	t.Helper()

	body := funcBodyFrom(t, src, signature)

	keys := make(map[string]bool)
	const marker = "gin.H{"

	for offset := 0; ; {
		idx := strings.Index(body[offset:], marker)
		if idx < 0 {
			break
		}
		i := offset + idx + len(marker)
		depth := 1

		for i < len(body) && depth > 0 {
			ch := body[i]
			switch {
			case ch == '"':
				// Read the whole string literal; capture it if it sits at
				// depth 1 and is immediately followed by a key separator.
				j := i + 1
				for j < len(body) {
					if body[j] == '\\' {
						j += 2
						continue
					}
					if body[j] == '"' {
						break
					}
					j++
				}
				if j >= len(body) {
					i = j
					break
				}
				literal := body[i+1 : j]
				rest := strings.TrimLeft(body[j+1:], " \t")
				if depth == 1 && strings.HasPrefix(rest, ":") {
					keys[literal] = true
				}
				i = j + 1
			case ch == '{':
				depth++
				i++
			case ch == '}':
				depth--
				i++
			default:
				i++
			}
		}
		offset = i
	}

	if len(keys) == 0 {
		t.Fatalf("no gin.H keys found in %q", signature)
	}
	return keys
}

// TestPaymentWireContract_BackendEmitsFixtureKeys proves the canonical payment
// handlers still emit every response key the shared fixture (and therefore the
// mobile parsers) relies on, and none of the keys that were purged.
//
// This fails if the backend renames payment_id, drops payment_url, or
// re-introduces a dropped or renamed key.
func TestPaymentWireContract_BackendEmitsFixtureKeys(t *testing.T) {
	fixture := loadPaymentWireFixture(t)

	code := readSourceFile(t, "payment_handler.go")

	if len(fixture.CreatePaymentRequest) == 0 {
		t.Fatal("fixture must declare the canonical create-payment request body")
	}

	blocks := []struct {
		name string
		wire paymentWireBlock
	}{
		{"create_payment", fixture.CreatePayment},
		{"list_payment_methods", fixture.ListPaymentMethods},
		{"get_payment", fixture.GetPayment},
		{"get_payment_no_verdict", fixture.GetPaymentNoVerdict},
		{"list_pre_order_payment_methods", fixture.ListPreOrderPaymentMethods},
		{"sync_payment", fixture.SyncPayment},
		{"create_billing_payment", fixture.CreateBillingPayment},
	}

	for _, block := range blocks {
		emitted := ginHKeysInFunc(t, code, block.wire.Handler)

		// Positive proof: every declared key must actually be emitted.
		declared := make([]string, 0, len(block.wire.Response))
		for key := range block.wire.Response {
			declared = append(declared, key)
		}
		for _, key := range declared {
			if !emitted[key] {
				t.Errorf("%s: fixture declares %q but %s never emits it (wire contract drift)",
					block.name, key, block.wire.Handler)
			}
		}

		// Negative proof: purged / stale keys must not come back.
		for _, forbidden := range block.wire.ForbiddenKeys {
			if emitted[forbidden] {
				t.Errorf("%s: %s must not emit %q (purged or renamed wire key)",
					block.name, block.wire.Handler, forbidden)
			}
		}
	}

	// The request body is backend-bound by CreatePaymentRequest; assert the
	// canonical keys are the ones the struct declares.
	for _, key := range []string{"order_id", "payment_method_code", "price_snapshot_id"} {
		if _, ok := fixture.CreatePaymentRequest[key]; !ok {
			t.Errorf("fixture request body is missing canonical key %q", key)
		}
	}
	for _, key := range []string{`json:"order_id"`, `json:"payment_method_code"`, `json:"price_snapshot_id"`} {
		if !strings.Contains(code, key) {
			t.Errorf("CreatePaymentRequest binding is missing %s", key)
		}
	}
}

// TestPaymentWireContract_NoDroppedMoneyColumnOnPaymentReads pins the reason
// net_amount must stay absent: migration 000037 dropped payments.net_amount, so
// no payment response may re-emit it.
func TestPaymentWireContract_NoDroppedMoneyColumnOnPaymentReads(t *testing.T) {
	code := readSourceFile(t, "payment_handler.go")

	for _, signature := range []string{
		"func (h *PaymentHandler) CreatePayment(",
		"func (h *PaymentHandler) GetPayment(",
		"func (h *PaymentHandler) ListPaymentMethods(",
		"func (h *PaymentHandler) ListPreOrderPaymentMethods(",
		"func (h *PaymentHandler) SyncPayment(",
		"func (h *PaymentHandler) CreateBillingPayment(",
	} {
		emitted := ginHKeysInFunc(t, code, signature)
		if emitted["net_amount"] {
			t.Errorf("%s must not emit net_amount (payments.net_amount dropped in migration 000037)", signature)
		}
	}
}

// TestPaymentWireContract_CanonicalStatusNormalization locks the canonical
// status wire vocabulary at runtime: raw gateway/legacy statuses must never
// leak onto the payment wire, cancel/challenge/unknown collapse to the
// intentional no-verdict value, and the fixture no-verdict response stays "".
func TestPaymentWireContract_CanonicalStatusNormalization(t *testing.T) {
	fixture := loadPaymentWireFixture(t)
	var noVerdictStatus string
	if err := json.Unmarshal(fixture.GetPaymentNoVerdict.Response["status"], &noVerdictStatus); err != nil {
		t.Fatalf("decode get_payment_no_verdict status: %v", err)
	}
	if noVerdictStatus != "" {
		t.Fatalf("get_payment_no_verdict status = %q, want empty no-verdict", noVerdictStatus)
	}

	allowedWireValues := map[string]bool{
		"pending": true,
		"paid":    true,
		"failed":  true,
		"expired": true,
		"":        true,
	}
	cases := []struct {
		raw  string
		want string
	}{
		{paymentrepo.PaymentStatusPending, "pending"},
		{paymentrepo.PaymentStatusSettlement, "paid"},
		{paymentrepo.PaymentStatusCapture, "paid"},
		{paymentrepo.PaymentStatusDeny, "failed"},
		{paymentrepo.PaymentStatusExpire, "expired"},
		{paymentrepo.PaymentStatusCancel, ""},
		{paymentrepo.PaymentStatusChallenge, ""},
		{"future_gateway_status", ""},
	}
	for _, tc := range cases {
		got := paymentrepo.CanonicalWireStatus(tc.raw)
		if got != tc.want {
			t.Errorf("CanonicalWireStatus(%q) = %q, want %q", tc.raw, got, tc.want)
		}
		if !allowedWireValues[got] {
			t.Errorf("CanonicalWireStatus(%q) = %q, outside canonical wire vocabulary", tc.raw, got)
		}
		if tc.raw != paymentrepo.PaymentStatusPending && tc.raw != "future_gateway_status" && got == tc.raw {
			t.Errorf("CanonicalWireStatus(%q) leaked raw gateway/legacy vocabulary", tc.raw)
		}
	}

	cancel := paymentrepo.PaymentStatusCancel
	if got := paymentrepo.CanonicalWireStatusPtr(&cancel); got != nil {
		t.Errorf("CanonicalWireStatusPtr(cancel) = %q, want nil no-verdict", *got)
	}
	challenge := paymentrepo.PaymentStatusChallenge
	if got := paymentrepo.CanonicalWireStatusPtr(&challenge); got != nil {
		t.Errorf("CanonicalWireStatusPtr(challenge) = %q, want nil no-verdict", *got)
	}
	pending := paymentrepo.PaymentStatusPending
	if got := paymentrepo.CanonicalWireStatusPtr(&pending); got == nil || *got != "pending" {
		t.Errorf("CanonicalWireStatusPtr(pending) = %v, want pointer to pending", got)
	}
	if got := paymentrepo.CanonicalWireStatusPtr(nil); got != nil {
		t.Errorf("CanonicalWireStatusPtr(nil) = %q, want nil", *got)
	}
}
