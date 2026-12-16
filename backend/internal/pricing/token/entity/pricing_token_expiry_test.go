package entity

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A pre-order quote is carried by the pricing token. An expired token must be
// rejected by the same validation POST /orders uses before any fee/order write.
func TestPricingTokenValidateForOrder_ExpiredQuoteIsRejected(t *testing.T) {
	token := &PricingToken{
		ExpiresAt: time.Now().Add(-time.Minute),
	}
	err := token.ValidateForOrder(
		uuid.New(),
		uuid.New(),
		"for_sale",
		uuid.New(),
		1,
		uuid.New(),
		uuid.Nil,
	)
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	if validationErr.Code != CodeTokenExpired {
		t.Fatalf("code = %s, want %s", validationErr.Code, CodeTokenExpired)
	}
}
