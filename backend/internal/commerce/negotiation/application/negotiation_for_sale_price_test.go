package application

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

// FOR SALE PRICE CAP — pure helper proof.
//
// The service calls validateOfferWithinForSale with prices read from the SAME
// locked for_sale row. This test pins the boundary semantics: below and equal
// pass, above returns the canonical business error.
func TestValidateOfferWithinForSale(t *testing.T) {
	forSaleID := uuid.New()

	cases := []struct {
		name         string
		offerPrice   int64
		forSalePrice int64
		wantErr      bool
	}{
		{name: "below for sale price", offerPrice: 400000, forSalePrice: 500000, wantErr: false},
		{name: "equal to for sale price", offerPrice: 500000, forSalePrice: 500000, wantErr: false},
		{name: "above for sale price", offerPrice: 500001, forSalePrice: 500000, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateOfferWithinForSale(forSaleID, tc.offerPrice, tc.forSalePrice)
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("validateOfferWithinForSale() = %v, want nil", err)
				}
				return
			}

			var above *ErrOfferAboveForSale
			if !errors.As(err, &above) {
				t.Fatalf("expected *ErrOfferAboveForSale, got %T: %v", err, err)
			}
			if above.ForSaleID != forSaleID {
				t.Fatalf("ForSaleID = %s, want %s", above.ForSaleID, forSaleID)
			}
			if above.OfferPrice != tc.offerPrice {
				t.Fatalf("OfferPrice = %d, want %d", above.OfferPrice, tc.offerPrice)
			}
			if above.ForSalePrice != tc.forSalePrice {
				t.Fatalf("ForSalePrice = %d, want %d", above.ForSalePrice, tc.forSalePrice)
			}
		})
	}
}
