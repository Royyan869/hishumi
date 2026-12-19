package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	seller "github.com/hishumi/backend/internal/commerce/seller"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// checkoutFakeRoleChecker controls the canonical transaction-scoped market
// authority verdict consumed by order creation.
type checkoutFakeRoleChecker struct {
	hasCapability bool
}

func (f checkoutFakeRoleChecker) HasActiveSellerCapabilityTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return f.hasCapability, nil
}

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
// proves new-sale checkout requires the canonical market-entry seller
// authority: an expired/lapsed seller cannot create a new order.
func TestValidateSaleSurfaceForCheckout_Guard6_BlocksSellerWithoutMarketAuthority(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker: checkoutFakeRoleChecker{hasCapability: false},
	}
	forSale := newPublicActiveForSaleForCheckout(sellerID)

	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface: forSale,
		BuyerID:     buyerID,
		Quantity:    1,
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, auth.ErrMarketAuthorityRequired))
}

// TestValidateSaleSurfaceForCheckout_Guard6_AllowsSellerWithMarketAuthority
// proves checkout proceeds normally for a public/active for_sale whose seller
// currently holds canonical market authority.
func TestValidateSaleSurfaceForCheckout_Guard6_AllowsSellerWithMarketAuthority(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker:     checkoutFakeRoleChecker{hasCapability: true},
		commerceGovRepo: &commerceRestrictionFakeRepo{restricted: false},
	}
	forSale := newPublicActiveForSaleForCheckout(sellerID)

	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface: forSale,
		BuyerID:     buyerID,
		Quantity:    1,
	})

	assert.NoError(t, err)
}

func TestValidateSaleSurfaceForCheckout_MarketEntry_BlocksRestrictedSeller(t *testing.T) {
	sellerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker:     checkoutFakeRoleChecker{hasCapability: true},
		commerceGovRepo: &commerceRestrictionFakeRepo{restricted: true},
	}
	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:           newPublicActiveForSaleForCheckout(sellerID),
		BuyerID:               uuid.New(),
		Quantity:              1,
		SellerAuthorityAction: seller.ActionMarketEntry,
	})
	require.ErrorIs(t, err, auth.ErrCommerceRestricted)
}

func TestValidateSaleSurfaceForCheckout_MarketEntry_RestrictionUnwiredFailsClosed(t *testing.T) {
	sellerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker: checkoutFakeRoleChecker{hasCapability: true},
	}
	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:           newPublicActiveForSaleForCheckout(sellerID),
		BuyerID:               uuid.New(),
		Quantity:              1,
		SellerAuthorityAction: seller.ActionMarketEntry,
	})
	require.Error(t, err)
	require.NotErrorIs(t, err, auth.ErrCommerceRestricted)
	assert.Contains(t, err.Error(), "commerce restriction authority not configured")
}

func TestValidateSaleSurfaceForCheckout_TransactionObligationIgnoresSellerRestriction(t *testing.T) {
	sellerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker:     checkoutFakeRoleChecker{hasCapability: false},
		commerceGovRepo: &commerceRestrictionFakeRepo{restricted: true},
	}
	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:           newPublicActiveForSaleForCheckout(sellerID),
		BuyerID:               uuid.New(),
		Quantity:              1,
		SellerAuthorityAction: seller.ActionTransactionObligation,
	})
	require.NoError(t, err, "existing bid-win obligation stays completable despite seller restriction")
}

func TestValidateSaleSurfaceForCheckout_BlocksSellerSelfPurchase(t *testing.T) {
	sellerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker:     checkoutFakeRoleChecker{hasCapability: true},
		commerceGovRepo: &commerceRestrictionFakeRepo{restricted: false},
	}
	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface: newPublicActiveForSaleForCheckout(sellerID),
		BuyerID:     sellerID,
		Quantity:    1,
	})
	var selfPurchaseErr *orderentity.ErrSelfPurchase
	require.ErrorAs(t, err, &selfPurchaseErr)
	require.Equal(t, sellerID, selfPurchaseErr.BuyerID)
	require.Equal(t, sellerID, selfPurchaseErr.SellerID)
}

// TestValidateSaleSurfaceForCheckout_TransactionObligationAllowsLapsedSeller
// proves the canonical obligation action: settling an auction the buyer
// already won (bid-win) proceeds even when the seller's market authority has
// lapsed. New sales (zero/market_entry) keep the block.
func TestValidateSaleSurfaceForCheckout_TransactionObligationAllowsLapsedSeller(t *testing.T) {
	sellerID := uuid.New()
	buyerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker: checkoutFakeRoleChecker{hasCapability: false},
	}
	forSale := newPublicActiveForSaleForCheckout(sellerID)

	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:           forSale,
		BuyerID:               buyerID,
		Quantity:              1,
		SellerAuthorityAction: seller.ActionTransactionObligation,
	})

	require.NoError(t, err, "won-auction settlement must complete for a lapsed seller")
}

func TestValidateSaleSurfaceForCheckout_UnknownActionFailsClosed(t *testing.T) {
	sellerID := uuid.New()
	svc := &OrderCreationService{
		roleChecker: checkoutFakeRoleChecker{hasCapability: true},
	}
	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface:           newPublicActiveForSaleForCheckout(sellerID),
		BuyerID:               uuid.New(),
		Quantity:              1,
		SellerAuthorityAction: seller.AuthorityAction("unknown"),
	})
	require.Error(t, err)
}

func TestValidateSaleSurfaceForCheckout_MarketEntryWithoutCheckerFailsClosed(t *testing.T) {
	sellerID := uuid.New()
	svc := &OrderCreationService{}
	err := svc.validateSaleSurfaceForCheckout(context.Background(), nil, ValidateSaleSurfaceForCheckoutInput{
		SaleSurface: newPublicActiveForSaleForCheckout(sellerID),
		BuyerID:     uuid.New(),
		Quantity:    1,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "seller authority checker not configured")
}
