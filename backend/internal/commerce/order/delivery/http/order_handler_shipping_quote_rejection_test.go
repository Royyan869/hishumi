package http

import (
	"net/http"
	"testing"
)

// The quote authority's typed rejection fields must produce honest HTTP
// statuses. Only true infrastructure failures may remain 500.
func TestShippingQuoteRejectionResponse(t *testing.T) {
	cases := []struct {
		field      string
		wantStatus int
		wantCode   string
		wantOK     bool
	}{
		{"not_found", http.StatusNotFound, "SHIPPING_QUOTE_NOT_FOUND", true},
		{"expired", http.StatusGone, "SHIPPING_QUOTE_EXPIRED", true},
		{"superseded", http.StatusConflict, "SHIPPING_QUOTE_UNAVAILABLE", true},
		{"invalid_status", http.StatusConflict, "SHIPPING_QUOTE_UNAVAILABLE", true},
		{"address_mismatch", http.StatusBadRequest, "SHIPPING_QUOTE_ADDRESS_MISMATCH", true},
		{"chat_mismatch", http.StatusConflict, "SHIPPING_QUOTE_MISMATCH", true},
		{"chat_required", http.StatusConflict, "SHIPPING_QUOTE_MISMATCH", true},
		{"buyer_mismatch", http.StatusConflict, "SHIPPING_QUOTE_MISMATCH", true},
		{"seller_mismatch", http.StatusConflict, "SHIPPING_QUOTE_MISMATCH", true},
		{"product_mismatch", http.StatusConflict, "SHIPPING_QUOTE_MISMATCH", true},
		{"source_mismatch", http.StatusConflict, "SHIPPING_QUOTE_MISMATCH", true},
		{"auction_mismatch", http.StatusConflict, "SHIPPING_QUOTE_MISMATCH", true},
		// Internal failures keep the generic 500 path.
		{"fetch_failed", 0, "", false},
		{"mark_used_failed", 0, "", false},
		{"unknown", 0, "", false},
	}

	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			status, code, message, ok := shippingQuoteRejectionResponse(tc.field)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if status != tc.wantStatus || code != tc.wantCode {
				t.Fatalf("got (%d, %q), want (%d, %q)", status, code, tc.wantStatus, tc.wantCode)
			}
			if ok && message == "" {
				t.Fatal("mapped rejection must carry a user-facing message")
			}
		})
	}
}
