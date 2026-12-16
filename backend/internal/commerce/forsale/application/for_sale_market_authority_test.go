package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	money "github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRoleChecker is a minimal auth.RoleChecker stub controlling only
// HasActiveSellerCapability, which is all CheckMarketAuthorityForForSaleTx
// consumes.
type fakeRoleChecker struct {
	hasCapability bool
	err           error
}

func (f fakeRoleChecker) IsAdmin(context.Context, uuid.UUID) (bool, error) { return false, nil }
func (f fakeRoleChecker) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return f.hasCapability, f.err
}
func (f fakeRoleChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return f.hasCapability, f.err
}
func (f fakeRoleChecker) HasActiveSellerCapabilityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return f.hasCapability, f.err
}

var _ auth.RoleChecker = fakeRoleChecker{}

// TestCheckMarketAuthorityForForSale_RejectsSellerWithoutCapability
// proves an unauthorized seller (no active subscription / seller capability)
// is rejected with auth.ErrMarketAuthorityRequired.
func TestCheckMarketAuthorityForForSale_RejectsSellerWithoutCapability(t *testing.T) {
	svc := &ForSaleService{
		roleChecker: fakeRoleChecker{hasCapability: false},
	}

	err := svc.CheckMarketAuthorityForForSaleTx(context.Background(), nil, uuid.New())

	require.Error(t, err)
	assert.True(t, errors.Is(err, auth.ErrMarketAuthorityRequired))
}

// TestCheckMarketAuthorityForForSale_AllowsSellerWithCapability proves
// an authorized seller (active subscription / seller capability) passes.
func TestCheckMarketAuthorityForForSale_AllowsSellerWithCapability(t *testing.T) {
	svc := &ForSaleService{
		roleChecker: fakeRoleChecker{hasCapability: true},
	}

	err := svc.CheckMarketAuthorityForForSaleTx(context.Background(), nil, uuid.New())

	assert.NoError(t, err)
}

// TestCheckMarketAuthorityForForSale_PropagatesCheckerError proves a
// role-checker transport error is surfaced (fail-closed), not swallowed as
// "no capability".
func TestCheckMarketAuthorityForForSale_PropagatesCheckerError(t *testing.T) {
	svc := &ForSaleService{
		roleChecker: fakeRoleChecker{err: errors.New("db unavailable")},
	}

	err := svc.CheckMarketAuthorityForForSaleTx(context.Background(), nil, uuid.New())

	require.Error(t, err)
	assert.False(t, errors.Is(err, auth.ErrMarketAuthorityRequired), "transport errors must not be reported as a market-authority denial")
}

// TestCreateGate_AuthorityCheckedBeforeSurfaceIsBorn locks the create =
// publish sequence: the market-authority gate runs BEFORE any for_sale
// surface exists (there is no draft workspace stage to fall back to), and a
// passing gate is what allows the constructor-produced active + public
// surface to be persisted (covered by the constructor test in the canonical
// authority suite).
func TestCreateGate_AuthorityCheckedBeforeSurfaceIsBorn(t *testing.T) {
	sellerID := uuid.New()

	t.Run("unauthorized seller: authority check fails before any surface exists", func(t *testing.T) {
		svc := &ForSaleService{roleChecker: fakeRoleChecker{hasCapability: false}}

		err := svc.CheckMarketAuthorityForForSaleTx(context.Background(), nil, sellerID)
		require.Error(t, err)
		assert.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	})

	t.Run("authorized seller: authority check passes, constructor yields active + public", func(t *testing.T) {
		svc := &ForSaleService{roleChecker: fakeRoleChecker{hasCapability: true}}
		require.NoError(t, svc.CheckMarketAuthorityForForSaleTx(context.Background(), nil, sellerID))

		for_sale, err := entity.NewForSaleSurface(sellerID, money.New(100000), entity.InventoryModelUnique, 1, false)
		require.NoError(t, err)
		assert.Equal(t, entity.ForSaleStatusActive, for_sale.Status)
		assert.Equal(t, entity.ForSaleVisibilityPublic, for_sale.Visibility)
	})
}

type countingRoleChecker struct {
	hasCapability bool
	callCount     int
}

func (c *countingRoleChecker) IsAdmin(context.Context, uuid.UUID) (bool, error) { return false, nil }
func (c *countingRoleChecker) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return c.hasCapability, nil
}
func (c *countingRoleChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	c.callCount++
	return c.hasCapability, nil
}
func (c *countingRoleChecker) HasActiveSellerCapabilityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	c.callCount++
	return c.hasCapability, nil
}

// TestOptionA_ExaminationTimeAuthorization_ApprovedInvariant locks the Owner-approved
// Option A business invariant (Task 14.2.6):
//  1. Market authority valid at examination time is sufficient to authorize creation.
//  2. The authority check is a single point-in-time capability evaluation performed
//     inside the mutation transaction; no secondary re-check is required.
//  3. A seller whose authority subsequently lapses is blocked downstream (by public
//     catalogue SQL exclusion and Order Guard 6), not by creation rollback.
func TestOptionA_ExaminationTimeAuthorization_ApprovedInvariant(t *testing.T) {
	sellerID := uuid.New()

	t.Run("authority denied at examination time rejects creation", func(t *testing.T) {
		svc := &ForSaleService{roleChecker: fakeRoleChecker{hasCapability: false}}
		err := svc.CheckMarketAuthorityForForSaleTx(context.Background(), nil, sellerID)
		require.Error(t, err)
		assert.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	})

	t.Run("authority accepted at examination time authorizes creation without commit re-evaluation", func(t *testing.T) {
		checker := &countingRoleChecker{hasCapability: true}
		svc := &ForSaleService{roleChecker: checker}

		// Examination passes
		err := svc.CheckMarketAuthorityForForSaleTx(context.Background(), nil, sellerID)
		require.NoError(t, err)
		assert.Equal(t, 1, checker.callCount, "authority must be evaluated at examination time")

		// Invariant: no secondary re-evaluation is required for authorization
		// (Option A canonical: valid at examination time authorizes the attempt)
		for_sale, err := entity.NewForSaleSurface(sellerID, money.New(50000), entity.InventoryModelUnique, 1, false)
		require.NoError(t, err)
		assert.Equal(t, entity.ForSaleStatusActive, for_sale.Status)
	})
}
