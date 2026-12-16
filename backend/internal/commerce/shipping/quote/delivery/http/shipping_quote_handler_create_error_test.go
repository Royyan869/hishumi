package http

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	shippingQuoteApp "github.com/hishumi/backend/internal/commerce/shipping/quote/application"
	"github.com/hishumi/backend/internal/platform/response"
)

// Create-quote business rejections must be machine-readable 4xx responses.
// Unknown/internal errors must keep the handler's 5xx fallback.
func TestShippingQuoteCreateErrorResponse_BusinessRejections(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{
			name:       "invalid input",
			err:        fmt.Errorf("%w: transport type", shippingQuoteApp.ErrShippingQuoteInvalid),
			wantStatus: http.StatusBadRequest,
			wantCode:   "BAD_REQUEST",
		},
		{
			name:       "not authorized",
			err:        fmt.Errorf("%w: product ownership", shippingQuoteApp.ErrShippingQuoteForbidden),
			wantStatus: http.StatusForbidden,
			wantCode:   response.ErrCodeForbidden,
		},
		{
			name:       "listing not found",
			err:        fmt.Errorf("%w: product id", shippingQuoteApp.ErrShippingQuoteForSaleNotFound),
			wantStatus: http.StatusNotFound,
			wantCode:   shippingQuoteApp.CodeShippingQuoteForSaleNotFound,
		},
		{
			name:       "for sale not active",
			err:        fmt.Errorf("%w: status=sold", shippingQuoteApp.ErrShippingQuoteForSaleNotEligible),
			wantStatus: http.StatusConflict,
			wantCode:   shippingQuoteApp.CodeShippingQuoteForSaleNotEligible,
		},
		{
			name:       "auction not waiting settlement",
			err:        fmt.Errorf("%w: status=active", shippingQuoteApp.ErrShippingQuoteAuctionNotEligible),
			wantStatus: http.StatusConflict,
			wantCode:   shippingQuoteApp.CodeShippingQuoteAuctionNotEligible,
		},
		{
			name:       "chat recipient is not the auction winner",
			err:        fmt.Errorf("%w: auction id", shippingQuoteApp.ErrShippingQuoteRecipientMismatch),
			wantStatus: http.StatusConflict,
			wantCode:   shippingQuoteApp.CodeShippingQuoteRecipientMismatch,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, code, message, ok := shippingQuoteCreateErrorResponse(tc.err)
			if !ok {
				t.Fatal("expected a mapped business rejection")
			}
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d", status, tc.wantStatus)
			}
			if code != tc.wantCode {
				t.Fatalf("code = %q, want %q", code, tc.wantCode)
			}
			if message == "" {
				t.Fatal("mapped response must carry a user-safe message")
			}
		})
	}
}

func TestShippingQuoteCreateErrorResponse_InternalStays5xx(t *testing.T) {
	internal := errors.New("database connection refused")
	status, code, message, ok := shippingQuoteCreateErrorResponse(internal)
	if ok {
		t.Fatalf("internal error must not be mapped as a business rejection: status=%d code=%q message=%q", status, code, message)
	}
}
