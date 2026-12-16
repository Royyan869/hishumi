package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin/binding"
	"github.com/shopspring/decimal"
)

func TestCreateDiscountRequestAcceptsNumericValue(t *testing.T) {
	var req CreateDiscountRequest
	if err := json.Unmarshal([]byte(`{"code":"SAVE10","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2099-01-01T00:00:00Z"}`), &req); err != nil {
		t.Fatalf("numeric value rejected: %v", err)
	}
	value, err := decimal.NewFromString(req.Value.String())
	if err != nil || !value.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("value = %q, want decimal 10", req.Value.String())
	}
}

func TestCreateDiscountRequestRejectsInvalidValue(t *testing.T) {
	var req CreateDiscountRequest
	if err := json.Unmarshal([]byte(`{"code":"SAVE10","type":"percentage","value":"not-a-number","applies_to":"for_sale","valid_until":"2099-01-01T00:00:00Z"}`), &req); err == nil {
		t.Fatal("invalid numeric value accepted")
	}
}

func TestCreateDiscountRequestAllowsEmptyDescription(t *testing.T) {
	var req CreateDiscountRequest
	if err := json.Unmarshal([]byte(`{"code":"SAVE10","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2099-01-01T00:00:00Z"}`), &req); err != nil {
		t.Fatalf("empty description rejected: %v", err)
	}
	if req.Description != "" {
		t.Fatalf("description = %q, want empty", req.Description)
	}
}

// valid_until wire contract.
//
// The Flutter Create form seeds validUntil from DateTime.now() and the date
// picker (both LOCAL DateTimes). Dart's DateTime.toIso8601String() omits the
// timezone designator for local times, e.g. "2026-11-13T00:00:00.000", which
// Go's time.Parse(time.RFC3339) rejects. The runtime symptom was the error
// "Invalid valid_until: must be ISO8601 timestamp".
//
// The backend contract is RFC3339: a zone designator ("Z" or "±HH:MM") is
// mandatory. The mobile payload must therefore serialize valid_until in UTC
// (validUntil.toUtc().toIso8601String()).
func TestCreateDiscountValidUntilRejectsOffsetlessLocalTimestamp(t *testing.T) {
	offsetless := "2026-11-13T00:00:00.000" // pre-fix Flutter local payload
	if _, err := time.Parse(time.RFC3339, offsetless); err == nil {
		t.Fatalf("offsetless timestamp %q accepted; backend parser drifted from RFC3339", offsetless)
	}
}

func TestCreateDiscountValidUntilAcceptsMobileUTCISO8601(t *testing.T) {
	// Post-fix Flutter payload for a locally picked date, serialized as
	// validUntil.toUtc().toIso8601String().
	payload := []byte(`{"code":"SAVE10","description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z"}`)
	var req CreateDiscountRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatalf("fixed mobile payload rejected at bind: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, req.ValidUntil); err != nil {
		t.Fatalf("backend rejected fixed mobile valid_until %q: %v", req.ValidUntil, err)
	}
}

// Update uses the same unslotted valid_until contract as Create: the field is a
// string parsed with time.Parse(time.RFC3339, ...) in UpdateDiscount. This locks
// the accepted wire shape for the PUT /discounts/{id} payload.
func TestUpdateDiscountRequestAcceptsMobileUTCISO8601(t *testing.T) {
	payload := []byte(`{"code":"SAVE10","description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z","is_active":true}`)
	var req UpdateDiscountRequest
	if err := json.Unmarshal(payload, &req); err != nil {
		t.Fatalf("fixed mobile update payload rejected at bind: %v", err)
	}
	if _, err := time.Parse(time.RFC3339, req.ValidUntil); err != nil {
		t.Fatalf("backend rejected fixed mobile update valid_until %q: %v", req.ValidUntil, err)
	}
}

// TestUpdateDiscountRequestRequiresCode locks the DISCOUNT-004 contract: the
// update endpoint requires `code`. The mobile DTO must therefore always emit it
// (a payload without code is rejected at binding, before any service call).
func TestUpdateDiscountRequestRequiresCode(t *testing.T) {
	body := `{"description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z"}`
	req, err := http.NewRequest(http.MethodPut, "/api/v1/discounts/x", strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	var parsed UpdateDiscountRequest
	if err := binding.JSON.Bind(req, &parsed); err == nil {
		t.Fatal("update request without code must fail binding (code is required)")
	}
}

// TestUpdateDiscountRequestIsActiveIsTriState locks the DISCOUNT-008 contract:
// an omitted is_active must bind to nil (backend preserves the stored status),
// while an explicit value binds to a non-nil pointer (explicit action).
func TestUpdateDiscountRequestIsActiveIsTriState(t *testing.T) {
	var omitted UpdateDiscountRequest
	if err := json.Unmarshal([]byte(`{"code":"SAVE10","description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z"}`), &omitted); err != nil {
		t.Fatalf("omitted is_active payload rejected: %v", err)
	}
	if omitted.IsActive != nil {
		t.Fatal("is_active must be nil when omitted (regular edit preserves stored status)")
	}

	var explicit UpdateDiscountRequest
	if err := json.Unmarshal([]byte(`{"code":"SAVE10","description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z","is_active":false}`), &explicit); err != nil {
		t.Fatalf("explicit is_active payload rejected: %v", err)
	}
	if explicit.IsActive == nil || *explicit.IsActive != false {
		t.Fatal("is_active must bind explicit false to a non-nil pointer")
	}
}
