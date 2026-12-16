package http

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
)

// TestPricingTokenValidationResponse proves that a pricing-token contract
// violation from the order-creation boundary maps to a truthful 4xx carrying
// the token's own machine-readable code — never a generic 500. This is exactly
// the error class that a source-identity mismatch (the negotiation-checkout
// defect this scope fixes) would otherwise hide behind "Failed to create order".
func TestPricingTokenValidationResponse(t *testing.T) {
	tests := []struct {
		name     string
		code     pricingtokenentity.ValidationErrorCode
		wantCode string
	}{
		{"source mismatch", pricingtokenentity.CodeShippingMismatch, "SHIPPING_MISMATCH"},
		{"expired", pricingtokenentity.CodeTokenExpired, "TOKEN_EXPIRED"},
		{"not found", pricingtokenentity.CodeTokenNotFound, "TOKEN_NOT_FOUND"},
		{"product mismatch", pricingtokenentity.CodeProductMismatch, "PRODUCT_MISMATCH"},
		{"address mismatch", pricingtokenentity.CodeAddressMismatch, "ADDRESS_MISMATCH"},
		{"quantity mismatch", pricingtokenentity.CodeQuantityMismatch, "QUANTITY_MISMATCH"},
		{"user mismatch", pricingtokenentity.CodeUserMismatch, "USER_MISMATCH"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := fmt.Errorf("pricing token validation failed: %w",
				pricingtokenentity.NewValidationError(tt.code, "contract "+tt.name))
			mapping, ok := pricingTokenValidationResponse(err)
			require.True(t, ok, "a validation error must be claimed by the mapper")
			require.Equal(t, http.StatusBadRequest, mapping.StatusCode,
				"a contract violation must be a 4xx, never a 500")
			require.Equal(t, tt.wantCode, mapping.Code)
			require.Contains(t, mapping.Message, "contract")
		})
	}

	// A non-validation error is not claimed: the caller keeps its own mapping.
	_, ok := pricingTokenValidationResponse(errors.New("database unavailable"))
	require.False(t, ok, "a non-contract error must not be mapped as a token violation")
}
