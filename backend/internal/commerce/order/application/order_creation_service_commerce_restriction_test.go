package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	capabilityentity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commerceRestrictionFakeRepo is a minimal commercegov.Repository stub that
// returns a configurable restriction state.
type commerceRestrictionFakeRepo struct {
	restricted     bool
	restrictedUser *uuid.UUID
	until          *time.Time
}

func (f *commerceRestrictionFakeRepo) InsertViolation(_ context.Context, _ db.Tx, _ *commercegov.Violation) error {
	return nil
}

func (f *commerceRestrictionFakeRepo) GetRestriction(ctx context.Context, tx db.Tx, userID uuid.UUID) (*commercegov.Restriction, error) {
	return f.GetRestrictionForUpdate(ctx, tx, userID)
}

func (f *commerceRestrictionFakeRepo) GetRestrictionForUpdate(_ context.Context, _ db.Tx, userID uuid.UUID) (*commercegov.Restriction, error) {
	restricted := f.restricted
	if f.restrictedUser != nil {
		restricted = *f.restrictedUser == userID
	}
	if restricted {
		until := time.Now().Add(7 * 24 * time.Hour)
		if f.until != nil {
			until = *f.until
		}
		return &commercegov.Restriction{
			ID:              uuid.New(),
			UserID:          userID,
			ViolationCount:  1,
			RestrictedUntil: until,
			LastViolationID: uuid.New(),
		}, nil
	}
	return nil, nil
}

func (f *commerceRestrictionFakeRepo) UpsertRestriction(_ context.Context, _ db.Tx, _ *commercegov.Restriction) error {
	return nil
}

// TestRequireBuyerNotRestricted_RestrictedBuyer_BlocksCheckout proves that
// a restricted buyer is rejected with auth.ErrCommerceRestricted when the
// restriction check is invoked at the order creation boundary.
func TestRequireBuyerNotRestricted_RestrictedBuyer_BlocksCheckout(t *testing.T) {
	svc := &OrderCreationService{
		commerceGovRepo: &commerceRestrictionFakeRepo{restricted: true},
	}

	err := svc.requireBuyerNotRestricted(context.Background(), nil, uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, auth.ErrCommerceRestricted,
		"restricted buyer should be blocked with ErrCommerceRestricted")
}

// TestRequireBuyerNotRestricted_UnrestrictedBuyer_AllowsCheckout proves that
// an unrestricted buyer passes the restriction check.
func TestRequireBuyerNotRestricted_UnrestrictedBuyer_AllowsCheckout(t *testing.T) {
	svc := &OrderCreationService{
		commerceGovRepo: &commerceRestrictionFakeRepo{restricted: false},
	}

	err := svc.requireBuyerNotRestricted(context.Background(), nil, uuid.New())
	assert.NoError(t, err, "unrestricted buyer should be allowed")
}

// TestRequireBuyerNotRestricted_NilRepo_FailClosed proves a missing
// restriction authority denies checkout rather than failing open.
func TestRequireBuyerNotRestricted_NilRepo_FailClosed(t *testing.T) {
	svc := &OrderCreationService{
		commerceGovRepo: nil,
	}

	err := svc.requireBuyerNotRestricted(context.Background(), nil, uuid.New())
	require.Error(t, err, "nil restriction authority must fail closed")
	assert.NotErrorIs(t, err, auth.ErrCommerceRestricted)
	assert.Contains(t, err.Error(), "commerce restriction authority not configured")
}

func TestRequireSellerNotRestricted_SeparateSellerAxis(t *testing.T) {
	svc := &OrderCreationService{commerceGovRepo: &commerceRestrictionFakeRepo{restricted: true}}
	err := svc.requireSellerNotRestricted(context.Background(), nil, uuid.New())
	require.ErrorIs(t, err, auth.ErrCommerceRestricted)

	svc = &OrderCreationService{}
	err = svc.requireSellerNotRestricted(context.Background(), nil, uuid.New())
	require.Error(t, err)
	require.NotErrorIs(t, err, auth.ErrCommerceRestricted)
	assert.Contains(t, err.Error(), "commerce restriction authority not configured")
}

// checkoutActorResolverStub returns an actor that satisfies CanCheckout so the
// request reaches the commerce restriction gate.
type checkoutActorResolverStub struct{}

func (checkoutActorResolverStub) ResolveActor(_ interface{}, userID uuid.UUID) (*capabilityentity.Actor, error) {
	return &capabilityentity.Actor{
		ID:                 userID,
		AccountStatus:      "active",
		EmailVerified:      true,
		IsIdentityComplete: true,
	}, nil
}

// TestCreateFromAuction_RestrictedBuyer_BlockedAtBoundary proves the REAL
// order-creation boundary runs the restriction gate (not only the helper):
// a restricted buyer is rejected before address/product/order work begins.
func TestCreateFromAuction_RestrictedBuyer_BlockedAtBoundary(t *testing.T) {
	svc := &OrderCreationService{
		actorResolver:   checkoutActorResolverStub{},
		commerceGovRepo: &commerceRestrictionFakeRepo{restricted: true},
	}
	buyerID := uuid.New()
	productID := uuid.New()
	auctionID := uuid.New()
	now := time.Now()

	_, err := svc.CreateFromAuction(context.Background(), nil, CreateFromAuctionInput{
		BuyerID:   buyerID,
		ProductID: productID,
		AuctionID: auctionID,
		PricingSnapshot: &PricingSnapshot{
			TokenID:                 uuid.New(),
			UnitPrice:               money.New(100_000),
			AuctionID:               &auctionID,
			ShippingSetupName:       "x",
			ShippingTransportType:   "x",
			DiscountedProductAmount: 100_000,
		},
		AuctionFacts: &AuctionCheckoutFacts{
			AuctionID:              auctionID,
			ProductID:              productID,
			BuyerID:                buyerID,
			SellerID:               uuid.New(),
			SettlementType:         orderentity.AuctionSettlementBidWin,
			EffectivePrice:         100_000,
			ShippingResolvedAt:     &now,
			WinningBidRecordedAt:   &now,
			WinningBidProofPresent: true,
		},
	})
	require.ErrorIs(t, err, auth.ErrCommerceRestricted,
		"restricted buyer must be blocked by the real order-creation boundary")
}
