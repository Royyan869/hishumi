package application

// WS-AUCTION REQUIRED-1 regression pin: market-authority verdicts in Auction
// must be evaluated with the caller's transaction, never on a separate pool
// connection. Unit-level (no DB): the Tx checker stub records which executor
// it was given and whether the pool path was touched.

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/auction/entity"
	shippingentity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
)

// markerTx proves executor threading: the checker must observe THIS tx
// instance, not a pool query and not a different tx.
type markerTx struct {
	fakeTx
	id int
}

// emptyProductShippingRepo models the owner-canonical optional shipping case:
// zero linked options — the schedule gate publishes anyway without touching
// the coverage repository.
type emptyProductShippingRepo struct{}

func (emptyProductShippingRepo) Create(context.Context, db.Tx, uuid.UUID, uuid.UUID, int) error {
	return nil
}
func (emptyProductShippingRepo) Delete(context.Context, db.Tx, uuid.UUID, uuid.UUID) error {
	return nil
}
func (emptyProductShippingRepo) GetByProduct(context.Context, db.Tx, uuid.UUID) ([]*shippingentity.ShippingSetup, error) {
	return nil, nil
}
func (emptyProductShippingRepo) DeleteByProduct(context.Context, db.Tx, uuid.UUID) error {
	return nil
}
func (emptyProductShippingRepo) DeleteByShippingSetup(context.Context, db.Tx, uuid.UUID) error {
	return nil
}
func (emptyProductShippingRepo) CreateBulk(context.Context, db.Tx, uuid.UUID, []uuid.UUID) error {
	return nil
}
func (emptyProductShippingRepo) CountByProduct(context.Context, db.Tx, uuid.UUID) (int64, error) {
	return 0, nil
}
func (emptyProductShippingRepo) CountLinksByShippingSetup(context.Context, db.Tx, uuid.UUID) (int64, error) {
	return 0, nil
}

var _ shippingRepo.ProductShippingSetupRepository = emptyProductShippingRepo{}

func boolPtr(v bool) *bool { return &v }

// E3: the market-entry gate must consume the caller's Tx, never the pool.
func TestValidateScheduleGates_UsesCallerTxNotPool(t *testing.T) {
	var marketCalls, poolCalls int
	var gotTx db.Tx
	svc := newAuctionServiceForCreateTiming()
	svc.roleChecker = auctionRoleCheckerStub{
		hasCapability: true,
		marketTxCalls: &marketCalls,
		poolCalls:     &poolCalls,
		gotMarketTx:   &gotTx,
	}
	svc.productShippingRepo = emptyProductShippingRepo{}

	sellerID := uuid.New()
	auction := newAuctionForUpdateAuthority(entity.StatusScheduled, sellerID)
	marker := markerTx{id: 7}

	require.NoError(t, svc.validateScheduleGates(context.Background(), marker, auction, sellerID))
	assert.Equal(t, 1, marketCalls, "market verdict must be evaluated exactly once in-tx")
	assert.Equal(t, 0, poolCalls, "pool-based authority read must not be touched on the schedule path")
	stored, ok := gotTx.(markerTx)
	require.True(t, ok, "checker must receive the caller's tx, got %T", gotTx)
	assert.Equal(t, 7, stored.id, "checker must receive the SAME tx instance the mutation commits")
}

// E1: expired seller is denied at the market-entry gate.
func TestValidateScheduleGates_ExpiredSellerDenied_InTx(t *testing.T) {
	var marketCalls, poolCalls int
	var gotTx db.Tx
	svc := newAuctionServiceForCreateTiming()
	svc.roleChecker = auctionRoleCheckerStub{
		hasCapability: false,
		marketTxCalls: &marketCalls,
		poolCalls:     &poolCalls,
		gotMarketTx:   &gotTx,
	}

	sellerID := uuid.New()
	auction := newAuctionForUpdateAuthority(entity.StatusScheduled, sellerID)
	marker := markerTx{id: 3}

	err := svc.validateScheduleGates(context.Background(), marker, auction, sellerID)
	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, entity.StatusScheduled, auction.Status, "denial must not mutate the auction")
	assert.Equal(t, 1, marketCalls)
	assert.Equal(t, 0, poolCalls, "denial must also come from the tx verdict, not a pool read")
}

// REQUIRED-1 fail-closed: a transport failure is an error, never a denial and
// never an approval.
func TestValidateScheduleGates_TransportErrorFailsClosed(t *testing.T) {
	svc := newAuctionServiceForCreateTiming()
	svc.roleChecker = auctionRoleCheckerStub{
		hasCapability: true,
		err:           errors.New("authority store unreachable"),
	}

	sellerID := uuid.New()
	auction := newAuctionForUpdateAuthority(entity.StatusScheduled, sellerID)

	err := svc.validateScheduleGates(context.Background(), markerTx{id: 1}, auction, sellerID)
	require.Error(t, err)
	assert.NotErrorIs(t, err, auth.ErrMarketAuthorityRequired, "transport failure must not be misreported as a denial")
	assert.Contains(t, err.Error(), "failed to verify market authority")
	assert.Equal(t, entity.StatusScheduled, auction.Status)
}

// E6 core: Q1 Option B — subscription expiry alone (market verdict false,
// account verdict true) must NOT reject the bid gate.
func TestRequireSellerBidAuthorityTx_Q1ExpiredSubscriptionAllows(t *testing.T) {
	var accountCalls, poolCalls int
	var gotTx db.Tx
	svc := &AuctionService{
		commerceGovRepo: &auctionCommerceRestrictionRepo{restricted: false},
		roleChecker: auctionRoleCheckerStub{
			hasCapability:            false, // subscription expired
			accountAuthorityOverride: boolPtr(true),
			accountTxCalls:           &accountCalls,
			poolCalls:                &poolCalls,
			gotAccountTx:             &gotTx,
		},
	}

	sellerID := uuid.New()
	marker := markerTx{id: 11}
	require.NoError(t, svc.requireSellerBidAuthorityTx(context.Background(), marker, sellerID))
	assert.Equal(t, 1, accountCalls, "account verdict must be evaluated exactly once in-tx")
	assert.Equal(t, 0, poolCalls)
	stored, ok := gotTx.(markerTx)
	require.True(t, ok, "checker must receive the caller's tx, got %T", gotTx)
	assert.Equal(t, 11, stored.id)
}

// E8: a denied account (suspended/banned/removed/profile-missing) still blocks
// bids even though subscription expiry alone does not.
func TestRequireSellerBidAuthorityTx_AccountDeniedBlocks(t *testing.T) {
	svc := &AuctionService{
		commerceGovRepo: &auctionCommerceRestrictionRepo{restricted: false},
		roleChecker: auctionRoleCheckerStub{
			hasCapability:            false,
			accountAuthorityOverride: boolPtr(false),
		},
	}

	err := svc.requireSellerBidAuthorityTx(context.Background(), markerTx{id: 2}, uuid.New())
	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
}

// E8 (final decisions 1-3, Option A): seller commerce restriction does NOT
// block bids on a live auction — restriction bites at market-entry (Create,
// Relist, activation) and through settlement violations, never by freezing a
// running run. The restricted seller's auction keeps accepting bids.
func TestRequireSellerBidAuthorityTx_SellerRestrictionDoesNotBlock(t *testing.T) {
	svc := &AuctionService{
		commerceGovRepo: &auctionCommerceRestrictionRepo{restricted: true},
		roleChecker: auctionRoleCheckerStub{
			hasCapability:            false,
			accountAuthorityOverride: boolPtr(true),
		},
	}

	require.NoError(t, svc.requireSellerBidAuthorityTx(context.Background(), markerTx{id: 4}, uuid.New()))
}

// Fail-closed: an unverifiable seller never yields an allowed bid.
func TestRequireSellerBidAuthorityTx_TransportErrorFailsClosed(t *testing.T) {
	svc := &AuctionService{
		commerceGovRepo: &auctionCommerceRestrictionRepo{restricted: false},
		roleChecker: auctionRoleCheckerStub{
			hasCapability:            true,
			err:                      errors.New("authority store unreachable"),
			accountAuthorityOverride: boolPtr(true),
		},
	}

	err := svc.requireSellerBidAuthorityTx(context.Background(), markerTx{id: 5}, uuid.New())
	require.Error(t, err)
	assert.NotErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Contains(t, err.Error(), "failed to verify seller account authority")
}

// Final decision 4: market-entry (Create/Relist via the shared schedule gate)
// stays blocked for restricted sellers even with a valid subscription.
func TestValidateScheduleGates_RestrictedSellerBlocked_InTx(t *testing.T) {
	var marketCalls, poolCalls int
	svc := newAuctionServiceForCreateTiming()
	svc.commerceGovRepo = &auctionCommerceRestrictionRepo{restricted: true}
	svc.roleChecker = auctionRoleCheckerStub{
		hasCapability: true,
		marketTxCalls: &marketCalls,
		poolCalls:     &poolCalls,
	}

	sellerID := uuid.New()
	auction := newAuctionForUpdateAuthority(entity.StatusScheduled, sellerID)

	err := svc.validateScheduleGates(context.Background(), markerTx{id: 8}, auction, sellerID)
	require.ErrorIs(t, err, auth.ErrCommerceRestricted)
	assert.Equal(t, entity.StatusScheduled, auction.Status, "entry denial must not mutate the auction")
	assert.Equal(t, 0, marketCalls, "restriction short-circuits before the market verdict")
	assert.Equal(t, 0, poolCalls)
}
