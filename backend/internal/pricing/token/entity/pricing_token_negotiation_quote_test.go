package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/money"
)

func TestNewPricingTokenFromNegotiation_WithQuote(t *testing.T) {
	userID := uuid.New()
	productID := uuid.New()
	negotiationID := uuid.New()
	forSaleID := uuid.New()
	addressID := uuid.New()
	quoteID := uuid.New()
	addrSnap := []byte(`{"city":"Jakarta"}`)

	token := NewPricingTokenFromNegotiation(
		userID, productID, negotiationID, forSaleID, 1,
		money.New(5_000_000), money.New(200_000),
		5, money.New(250_000), money.New(5_200_000), money.Zero(),
		uuid.Nil, "Bus Kencana", "train",
		addressID, addrSnap,
		nil, nil, nil, nil, money.Zero(),
		5_000_000,
		&quoteID,
	)

	if token.ShippingQuoteID == nil || *token.ShippingQuoteID != quoteID {
		t.Fatalf("ShippingQuoteID = %v, want %s", token.ShippingQuoteID, quoteID)
	}
	if token.ShippingSetupID != uuid.Nil {
		t.Fatalf("ShippingSetupID = %s, want Nil for quote", token.ShippingSetupID)
	}
	if token.NegotiationID == nil || *token.NegotiationID != negotiationID {
		t.Fatalf("NegotiationID mismatch")
	}
	if token.UnitPrice.Int64() != 5_000_000 {
		t.Fatalf("UnitPrice = %d, want 5000000", token.UnitPrice.Int64())
	}
	if token.ShippingTotal.Int64() != 200_000 {
		t.Fatalf("ShippingTotal = %d, want 200000", token.ShippingTotal.Int64())
	}
	// CANONICAL IDENTITY: source is the ForSale sale surface, not the negotiation.
	if token.SourceType != "for_sale" || token.SourceID != forSaleID {
		t.Fatalf("SourceType/ID = %s/%s, want for_sale/%s", token.SourceType, token.SourceID, forSaleID)
	}
}

func TestNewPricingTokenFromNegotiation_WithOption(t *testing.T) {
	userID := uuid.New()
	productID := uuid.New()
	negotiationID := uuid.New()
	forSaleID := uuid.New()
	addressID := uuid.New()
	setupID := uuid.New()

	token := NewPricingTokenFromNegotiation(
		userID, productID, negotiationID, forSaleID, 1,
		money.New(5_000_000), money.New(15000),
		5, money.New(250_000), money.New(5_015_000), money.Zero(),
		setupID, "Regular", "train",
		addressID, []byte(`{}`),
		nil, nil, nil, nil, money.Zero(),
		5_000_000,
		nil,
	)

	if token.ShippingQuoteID != nil {
		t.Fatalf("ShippingQuoteID = %v, want nil for option", token.ShippingQuoteID)
	}
	if token.ShippingSetupID != setupID {
		t.Fatalf("ShippingSetupID = %s, want %s", token.ShippingSetupID, setupID)
	}
	if token.SourceType != "for_sale" || token.SourceID != forSaleID {
		t.Fatalf("SourceType/ID = %s/%s, want for_sale/%s", token.SourceType, token.SourceID, forSaleID)
	}
}

// TestNewPricingTokenFromNegotiation_PriceIsPerUnitTimesQuantity locks the
// owner truth that a negotiated price is PER UNIT: subtotal = accepted × qty
// for qty 1, 3 and 5. The unit price is never scaled — only the subtotal is.
func TestNewPricingTokenFromNegotiation_PriceIsPerUnitTimesQuantity(t *testing.T) {
	const accepted int64 = 50_000 // Rp 50.000 per unit

	for _, qty := range []int{1, 3, 5} {
		token := NewPricingTokenFromNegotiation(
			uuid.New(), uuid.New(), uuid.New(), uuid.New(), qty,
			money.New(accepted), money.New(15_000),
			5, money.New(accepted), money.New(accepted*int64(qty)), money.Zero(),
			uuid.New(), "Bus Kencana", "train",
			uuid.New(), []byte(`{}`),
			nil, nil, nil, nil, money.Zero(),
			accepted*int64(qty),
			nil,
		)

		if token.Quantity != qty {
			t.Fatalf("qty=%d: Quantity = %d, want %d", qty, token.Quantity, qty)
		}
		if got := token.UnitPrice.Int64(); got != accepted {
			t.Fatalf("qty=%d: UnitPrice = %d, want %d (per unit)", qty, got, accepted)
		}
		if got := token.Subtotal.Int64(); got != accepted*int64(qty) {
			t.Fatalf("qty=%d: Subtotal = %d, want %d", qty, got, accepted*int64(qty))
		}
	}
}

func TestPricingToken_ValidateForOrder_NegotiationUsesSaleSurfaceIdentity(t *testing.T) {
	userID := uuid.New()
	productID := uuid.New()
	negotiationID := uuid.New()
	forSaleID := uuid.New()
	quoteID := uuid.New()
	addressID := uuid.New()
	token := &PricingToken{
		UserID:          userID,
		ProductID:       productID,
		SourceType:      "for_sale",
		SourceID:        forSaleID,
		NegotiationID:   &negotiationID,
		Quantity:        1,
		AddressID:       addressID,
		ShippingQuoteID: &quoteID,
		ShippingSetupID: uuid.Nil,
		ExpiresAt:       time.Now().Add(10 * time.Minute),
		IsUsed:          false,
	}

	// CANONICAL: a negotiation checkout token validates against the ForSale sale
	// surface (the purchase identity), with negotiation_id as the price context.
	if err := token.ValidateForOrder(userID, productID, "for_sale", forSaleID, 1, addressID, uuid.Nil); err != nil {
		t.Fatalf("ValidateForOrder canonical negotiation identity failed: %v", err)
	}
	// NEGATIVE: the rejected negotiation-as-source identity must NOT validate.
	if err := token.ValidateForOrder(userID, productID, "negotiation", negotiationID, 1, addressID, uuid.Nil); err == nil {
		t.Fatal("expected the rejected negotiation source identity to be rejected")
	}
	// Quote mode: shippingSetupID must be Nil — valid
	if err := token.ValidateForOrder(userID, productID, "for_sale", forSaleID, 1, addressID, uuid.New()); err == nil {
		t.Fatal("expected error for quote mode with setup id")
	}
}
