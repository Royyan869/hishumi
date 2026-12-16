package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/pkg/db"
)

// Recipient contact contract (Owner canonical):
//   - NAME is always explicit; there is NO fallback to user_profiles.username.
//   - PHONE is always explicit; there is NO fallback to users.phone_number.
//   - The phone must satisfy the canonical Indonesian format used by mobile.
//   - Empty/whitespace/absent values must be rejected before any persistence.

func TestCreateFromSaleSurface_RejectsMissingOrInvalidRecipientContact(t *testing.T) {
	tests := []struct {
		name      string
		setName   func(*CreateFromSaleSurfaceInput)
		setPhone  func(*CreateFromSaleSurfaceInput)
		wantError error
	}{
		{
			name:      "absent name",
			setName:   func(in *CreateFromSaleSurfaceInput) { in.RecipientName = nil },
			wantError: orderentity.ErrRecipientNameRequired,
		},
		{
			name:      "empty name",
			setName:   func(in *CreateFromSaleSurfaceInput) { in.RecipientName = stringPtr("") },
			wantError: orderentity.ErrRecipientNameRequired,
		},
		{
			name:      "whitespace name",
			setName:   func(in *CreateFromSaleSurfaceInput) { in.RecipientName = stringPtr("   \t\n") },
			wantError: orderentity.ErrRecipientNameRequired,
		},
		{
			name:      "absent phone",
			setPhone:  func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = nil },
			wantError: orderentity.ErrRecipientPhoneRequired,
		},
		{
			name:      "empty phone",
			setPhone:  func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = stringPtr("") },
			wantError: orderentity.ErrRecipientPhoneRequired,
		},
		{
			name:      "whitespace phone",
			setPhone:  func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = stringPtr("  ") },
			wantError: orderentity.ErrRecipientPhoneRequired,
		},
		{
			name:      "too short phone",
			setPhone:  func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = stringPtr("0812") },
			wantError: orderentity.ErrRecipientPhoneInvalid,
		},
		{
			name:      "letters in phone",
			setPhone:  func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = stringPtr("0812abc6789") },
			wantError: orderentity.ErrRecipientPhoneInvalid,
		},
		{
			name:      "unknown prefix",
			setPhone:  func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = stringPtr("1234567890") },
			wantError: orderentity.ErrRecipientPhoneInvalid,
		},
		{
			name:      "too many digits",
			setPhone:  func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = stringPtr("08123456789012") },
			wantError: orderentity.ErrRecipientPhoneInvalid,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, input, orderRepo := newHappyPathFixtures(t)
			if tc.setName != nil {
				tc.setName(&input)
			}
			if tc.setPhone != nil {
				tc.setPhone(&input)
			}

			order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

			require.Error(t, err)
			require.ErrorIs(t, err, tc.wantError)
			require.Nil(t, order)
			require.Equal(t, 0, orderRepo.createOrderCalls,
				"a rejected contact must not persist any order")
			require.Equal(t, 0, orderRepo.createOrderItemCalls,
				"a rejected contact must not persist any order item")
		})
	}
}

func TestCreateFromSaleSurface_RecipientContactIsExplicitAndCanonical(t *testing.T) {
	tests := []struct {
		name  string
		phone string
	}{
		{name: "national 0 prefix", phone: "081234567890"},
		{name: "formatted national", phone: "0812-3456-7890"},
		{name: "international +62", phone: "+62 812 3456 7890"},
		{name: "international 62", phone: "6281234567890"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, input, orderRepo := newHappyPathFixtures(t)
			input.RecipientName = stringPtr("  Nama Penerima  ")
			input.RecipientPhone = stringPtr(tc.phone)

			order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

			require.NoError(t, err)
			require.NotNil(t, order)
			require.Equal(t, "Nama Penerima", order.RecipientName,
				"the explicit name is trimmed and frozen")
			require.Equal(t, tc.phone, order.RecipientPhone,
				"the accepted phone value is frozen exactly as received")
			require.Equal(t, "Nama Penerima", orderRepo.lastOrder.RecipientName)
			require.Equal(t, tc.phone, orderRepo.lastOrder.RecipientPhone)
		})
	}
}

// TestCreateFromSaleSurface_RecipientNeverFallsBackToProfile proves the
// recipient values come from the request even when the profile resolver would
// return a different buyer contact (the resolver remains the SELLER authority
// only).
func TestCreateFromSaleSurface_RecipientNeverFallsBackToProfile(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)
	// The resolver would answer "profileuser"/"089999999999" for any caller.
	svc.profileContact = happyPathProfileContactResolver{
		sellerUsername: "selleruser",
		sellerPhone:    "081234567890",
		buyerUsername:  "profileuser",
		buyerPhone:     "089999999999",
	}
	input.RecipientName = stringPtr("Penerima Eksplisit")
	input.RecipientPhone = stringPtr("081211112222")

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, "Penerima Eksplisit", order.RecipientName)
	require.Equal(t, "081211112222", order.RecipientPhone)
	require.Equal(t, "Penerima Eksplisit", orderRepo.lastOrder.RecipientName)
	require.Equal(t, "081211112222", orderRepo.lastOrder.RecipientPhone)
	require.NotEqual(t, "profileuser", order.RecipientName,
		"the buyer profile username must never become the recipient name")
	require.NotEqual(t, "089999999999", order.RecipientPhone,
		"the buyer profile phone must never silently replace the checkout value")
}

// countingProfileContactResolver counts how many times order creation consults
// the profile authority. The recipient must never call it (sender does, once).
type countingProfileContactResolver struct {
	calls int
}

func (r *countingProfileContactResolver) GetContactByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (string, string, error) {
	r.calls++
	return "selleruser", "081234567890", nil
}

func TestCreateFromSaleSurface_RecipientNeverConsultsProfileResolver(t *testing.T) {
	svc, input, _ := newHappyPathFixtures(t)
	resolver := &countingProfileContactResolver{}
	svc.profileContact = resolver
	input.RecipientName = stringPtr("Penerima Eksplisit")
	input.RecipientPhone = stringPtr("081211112222")

	_, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

	require.NoError(t, err)
	require.Equal(t, 1, resolver.calls,
		"only the SENDER may consult the profile resolver; the recipient is explicit")
}

func TestCreateFromAuction_RejectsMissingRecipientContact(t *testing.T) {
	svc, saleInput, orderRepo := newHappyPathFixtures(t)
	forSale, _ := svc.forSaleRepo.(*happyPathForSaleRepo)
	svc.productRepo = &happyPathProductRepo{product: &productentity.Product{
		ID:              forSale.forSale.ProductID,
		SellerID:        forSale.forSale.SellerID,
		Title:           forSale.forSale.Product.Title,
		PreparationTime: string(forSale.forSale.Product.PreparationTime),
	}}

	auctionInput := CreateFromAuctionInput{
		AuctionID:             uuid.New(),
		AuctionSellerID:       forSale.forSale.SellerID,
		ProductID:             forSale.forSale.ProductID,
		BuyerID:               saleInput.BuyerID,
		WinningBid:            100_000,
		AddressID:             saleInput.AddressID,
		ShippingSetupID:       saleInput.ShippingSetupID,
		AuctionSettlementType: orderentity.AuctionSettlementBuyNow,
		PricingSnapshot:       saleInput.PricingSnapshot,
		PaymentMethodCode:     saleInput.PaymentMethodCode,
		RecipientName:         nil,
		RecipientPhone:        saleInput.RecipientPhone,
	}

	order, err := svc.CreateFromAuction(context.Background(), happyPathTx{}, auctionInput)

	require.Error(t, err)
	require.ErrorIs(t, err, orderentity.ErrRecipientNameRequired)
	require.Nil(t, order)
	require.Equal(t, 0, orderRepo.createOrderCalls)
}
