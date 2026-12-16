package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/stretchr/testify/require"
)

// These cases fail before workspace/Product/ForSale persistence. nil tx is
// deliberate: creation-context validation must happen before any write.
func TestForSaleServiceCreate_RejectsInvalidCreationContextBeforeWrites(t *testing.T) {
	seller := uuid.New()
	cases := []struct {
		name  string
		input CreateForSaleCommand
	}{
		{"outside private", CreateForSaleCommand{SellerID: seller, RequestedVisibility: visibilityPtr(entity.ForSaleVisibilityPrivate)}},
		{"invalid visibility", CreateForSaleCommand{SellerID: seller, RequestedVisibility: visibilityPtr(entity.ForSaleVisibility("listed"))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (&ForSaleService{creationResolver: NewCreationContextResolver(nil)}).Create(context.Background(), nil, tc.input)
			require.Error(t, err)
			require.Contains(t, err.Error(), "invalid")
		})
	}
}

func visibilityPtr(value entity.ForSaleVisibility) *entity.ForSaleVisibility { return &value }
