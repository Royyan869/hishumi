package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newPublishFixture builds a private, recipient-addressed listing plus the
// minimal repository stub the publish application path needs.
func newPublishFixture(status entity.ForSaleStatus) (*entity.ForSale, *fakeForSaleRepository) {
	sellerID := uuid.New()
	productID := uuid.New()
	buyerID := uuid.New()
	publishedAt := time.Now().Add(-time.Hour).UTC()
	listing := &entity.ForSale{
		ID:                uuid.New(),
		ProductID:         productID,
		SellerID:          sellerID,
		Status:            status,
		Visibility:        entity.ForSaleVisibilityPrivate,
		RecipientBuyerID:  &buyerID,
		QuantityAvailable: 7,
		InventoryModel:    entity.InventoryModelInventory,
		PricePerUnit:      money.New(12345),
		LifecycleSequence: 3,
		PublishedAt:       &publishedAt,
	}
	return listing, &fakeForSaleRepository{current: listing}
}

// TestPublish_OwnerSucceeds proves the canonical private → public transition:
// same ID/Product, visibility public, recipient cleared, lifecycle/stock/price
// unchanged, exactly one persistence call.
func TestPublish_OwnerSucceeds(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: true},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	before := *listing
	published, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  listing.SellerID,
	})
	require.NoError(t, err)
	require.NotNil(t, published)

	assert.Equal(t, before.ID, published.ID)
	assert.Equal(t, before.ProductID, published.ProductID)
	assert.Equal(t, before.SellerID, published.SellerID)
	assert.Equal(t, before.Status, published.Status)
	assert.Equal(t, before.QuantityAvailable, published.QuantityAvailable)
	assert.Equal(t, before.PricePerUnit, published.PricePerUnit)
	assert.Equal(t, before.LifecycleSequence, published.LifecycleSequence)
	assert.Equal(t, before.PublishedAt, published.PublishedAt)

	assert.Equal(t, entity.ForSaleVisibilityPublic, published.Visibility)
	assert.Nil(t, published.RecipientBuyerID)
	assert.Equal(t, 1, repo.publishCalls)
}

// TestPublish_NonOwnerForbidden proves ownership is enforced before any
// persistence and never leaks a state change.
func TestPublish_NonOwnerForbidden(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	buyer := uuid.New()
	listing.RecipientBuyerID = &buyer
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: true},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  uuid.New(), // another user
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrForSalePublishForbidden)
	assert.Equal(t, 0, repo.publishCalls)
	assert.Equal(t, entity.ForSaleVisibilityPrivate, listing.Visibility)
}

// TestPublish_NonOwnerCannotWithoutMarketAuthority proves the ownership check
// precedes market authority (a non-owner gets 403 ownership, not a gate error).
func TestPublish_NonOwnerCannotWithoutMarketAuthority(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: false},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  uuid.New(),
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrForSalePublishForbidden)
	assert.Equal(t, 0, repo.publishCalls)
}

// TestPublish_AlreadyPublicConflict proves Public → Private is not a valid
// direction and a public listing is not publishable again.
func TestPublish_AlreadyPublicConflict(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	listing.Visibility = entity.ForSaleVisibilityPublic
	listing.RecipientBuyerID = nil
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: true},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  listing.SellerID,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, entity.ErrForSalePublishConflict)
	assert.Equal(t, 0, repo.publishCalls)
}

// TestPublish_ExpiredSellerDenied proves market authority is required for the
// public exposure created by Publish.
func TestPublish_ExpiredSellerDenied(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: false},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  listing.SellerID,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, 0, repo.publishCalls)
	assert.Equal(t, entity.ForSaleVisibilityPrivate, listing.Visibility)
}

// TestRelist_ExpiredSellerDeniedBeforeMutation proves an expired seller cannot
// relist a withdrawn For Sale and the entity/persistence stay untouched.
func TestRelist_ExpiredSellerDeniedBeforeMutation(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusWithdrawn)
	listing.Visibility = entity.ForSaleVisibilityPublic
	listing.RecipientBuyerID = nil
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: false},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	_, err := svc.Relist(context.Background(), nil, RelistForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  listing.SellerID,
	})
	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, entity.ForSaleStatusWithdrawn, listing.Status, "denied relist must not mutate status")
	assert.False(t, repo.updateStatusCalled, "denied relist must not persist")
}

// TestPublish_CommerceRestrictedDenied proves a commerce-restricted seller
// cannot create public market exposure.
func TestPublish_CommerceRestrictedDenied(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: true},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: true},
	}

	_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  listing.SellerID,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, auth.ErrCommerceRestricted)
	assert.Equal(t, 0, repo.publishCalls)
	assert.Equal(t, entity.ForSaleVisibilityPrivate, listing.Visibility)
}

// TestPublish_NonActiveLifecycleRejected proves GEO-2.2A market-entry gating:
// only an ACTIVE listing may be published. Deferred (parked for invalid
// origin), sold, withdrawn, and unknown statuses are rejected as conflicts
// before any persistence, visibility mutation, or outbox event. The outbox
// insert sits strictly downstream of repo.Publish in Publish(), so zero
// persistence calls also proves zero published events.
func TestPublish_NonActiveLifecycleRejected(t *testing.T) {
	for _, status := range []entity.ForSaleStatus{
		entity.ForSaleStatusDeferred,
		entity.ForSaleStatusSold,
		entity.ForSaleStatusWithdrawn,
		entity.ForSaleStatus("bogus"),
	} {
		t.Run(string(status), func(t *testing.T) {
			listing, repo := newPublishFixture(status)
			if status == entity.ForSaleStatusSold {
				now := time.Now().UTC()
				listing.SoldAt = &now
			}
			if status == entity.ForSaleStatusWithdrawn {
				now := time.Now().UTC()
				listing.WithdrawnAt = &now
			}
			svc := &ForSaleService{
				repo:        repo,
				roleChecker: fakeRoleCheckerCanonical{hasCapability: true},
			}

			_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
				ForSaleID: listing.ID,
				SellerID:  listing.SellerID,
			})
			require.Error(t, err)
			assert.ErrorIs(t, err, entity.ErrForSalePublishConflict)
			assert.Equal(t, 0, repo.publishCalls, "rejection must persist nothing (hence no published outbox event)")
			assert.Equal(t, entity.ForSaleVisibilityPrivate, listing.Visibility, "rejection must not mutate visibility")
		})
	}
}

// TestPublish_NotFound proves a missing listing surfaces the canonical
// not-found sentinel and performs no persistence.
func TestPublish_NotFound(t *testing.T) {
	id := uuid.New()
	repo := &fakeForSaleRepository{
		getForUpdateErr: errors.Join(entity.ErrForSaleNotFound, errors.New("no rows")),
	}
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: true},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: id,
		SellerID:  uuid.New(),
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, entity.ErrForSaleNotFound)
	assert.Equal(t, 0, repo.publishCalls)
}

// TestPublish_RepositoryConflictPropagates proves a conditional-update miss
// (concurrent winner / stale state) is reported as a publish conflict.
func TestPublish_RepositoryConflictPropagates(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	repo.publishErr = entity.ErrForSalePublishConflict
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: true},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}

	_, err := svc.Publish(context.Background(), nil, PublishForSaleInput{
		ForSaleID: listing.ID,
		SellerID:  listing.SellerID,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, entity.ErrForSalePublishConflict)
	assert.Equal(t, 1, repo.publishCalls)
}

// TestPublish_RepeatIsSafelyRejected proves a repeated publish after success
// is a conflict with no duplicate persistence/event side effect.
func TestPublish_RepeatIsSafelyRejected(t *testing.T) {
	listing, repo := newPublishFixture(entity.ForSaleStatusActive)
	svc := &ForSaleService{
		repo:            repo,
		roleChecker:     fakeRoleCheckerCanonical{hasCapability: true},
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false},
	}
	input := PublishForSaleInput{ForSaleID: listing.ID, SellerID: listing.SellerID}

	_, err := svc.Publish(context.Background(), nil, input)
	require.NoError(t, err)

	_, err = svc.Publish(context.Background(), nil, input)
	require.Error(t, err)
	assert.ErrorIs(t, err, entity.ErrForSalePublishConflict)
	assert.Equal(t, 1, repo.publishCalls, "repeat publish must not persist twice")
}
