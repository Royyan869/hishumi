package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkoutFakeRoleChecker is a minimal auth.RoleChecker stub controlling only
// HasActiveSellerCapability, which is all Guard 6 (market authority) consumes.
type checkoutFakeRoleChecker struct {
	hasCapability bool
}

func (f checkoutFakeRoleChecker) IsAdmin(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}
func (f checkoutFakeRoleChecker) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return f.hasCapability, nil
}
func (f checkoutFakeRoleChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return f.hasCapability, nil
}

var _ auth.RoleChecker = checkoutFakeRoleChecker{}

func newPublicActiveForSaleForCheckout(sellerID uuid.UUID) *entity.ForSale {
	return &entity.ForSale{
		ID:                uuid.New(),
		SellerID:          sellerID,
		Status:            entity.ForSaleStatusActive,
		Visibility:        entity.ForSaleVisibilityPublic,
		QuantityAvailable: 5,
	}
}

// TestValidateSaleSurfaceForCheckout_Guard6_BlocksSellerWithoutMarketAuthority
// is the PASS_18O regression proof that Guard 6 (defense-in-depth) still
// blocks checkout against a public/active for_sale whose seller has since
// lost market authority (expired subscription, suspended verification,
// etc.) — even if a for_sale somehow reached public/active state without a
// valid authority check (the exact PASS_18M bypass this pass closes at the
// publish boundary). This guard must remain in place unweakened.
func TestValidateSaleSurfaceForCheckout_Guard6_BlocksSellerWithoutMarketAuthority(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker: checkoutFakeRoleChecker{hasCapability: false},
	}
	forSale := newPublicActiveForSaleForCheckout(sellerID)

	err := svc.validateSaleSurfaceForCheckout(context.Background(), ValidateSaleSurfaceForCheckoutInput{
		SaleSurface: forSale,
		BuyerID:     buyerID,
		Quantity:    1,
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, auth.ErrMarketAuthorityRequired))
}

// TestValidateSaleSurfaceForCheckout_Guard6_AllowsSellerWithMarketAuthority
// proves checkout proceeds normally for a public/active for_sale whose seller
// currently holds market authority.
func TestValidateSaleSurfaceForCheckout_Guard6_AllowsSellerWithMarketAuthority(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker: checkoutFakeRoleChecker{hasCapability: true},
	}
	forSale := newPublicActiveForSaleForCheckout(sellerID)

	err := svc.validateSaleSurfaceForCheckout(context.Background(), ValidateSaleSurfaceForCheckoutInput{
		SaleSurface: forSale,
		BuyerID:     buyerID,
		Quantity:    1,
	})

	assert.NoError(t, err)
}

func TestValidateSaleSurfaceForCheckout_BlocksSellerSelfPurchase(t *testing.T) {
	sellerID := uuid.New()
	svc := &OrderCreationService{roleChecker: checkoutFakeRoleChecker{hasCapability: true}}
	err := svc.validateSaleSurfaceForCheckout(context.Background(), ValidateSaleSurfaceForCheckoutInput{
		SaleSurface: newPublicActiveForSaleForCheckout(sellerID),
		BuyerID:     sellerID,
		Quantity:    1,
	})
	var selfPurchaseErr *orderentity.ErrSelfPurchase
	require.ErrorAs(t, err, &selfPurchaseErr)
	require.Equal(t, sellerID, selfPurchaseErr.BuyerID)
	require.Equal(t, sellerID, selfPurchaseErr.SellerID)
}

// TestValidateSaleSurfaceForCheckout_Guard6_WonAuctionSettlementAllowsLapsedSeller
// proves the ONE deliberate Guard 6 exception (owner canonical, Oct 2026):
// settling an auction the buyer already won (bid_win) proceeds even
// when the seller's market authority has lapsed — an auction with bids runs
// to completion. New sales (ForSale checkout, auction buy-now) keep the
// block, as locked by TestValidateSaleSurfaceForCheckout_Guard6_BlocksSellerWithoutMarketAuthority.
func TestValidateSaleSurfaceForCheckout_Guard6_WonAuctionSettlementAllowsLapsedSeller(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker: checkoutFakeRoleChecker{hasCapability: false},
	}
	forSale := newPublicActiveForSaleForCheckout(sellerID)

	err := svc.validateSaleSurfaceForCheckout(context.Background(), ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:          forSale,
		BuyerID:              buyerID,
		Quantity:             1,
		WonAuctionSettlement: true,
	})

	require.NoError(t, err, "won-auction settlement must complete for a lapsed seller")
}
