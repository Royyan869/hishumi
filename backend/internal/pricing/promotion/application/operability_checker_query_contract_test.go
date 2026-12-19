package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	commercequery "github.com/hishumi/backend/internal/commerce/query"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
)

type operabilityFakeCommerce struct {
	forSales     map[uuid.UUID]commercequery.ForSaleOperabilityFacts
	auctions     map[uuid.UUID]commercequery.AuctionOperabilityFacts
	governance   map[uuid.UUID]commercequery.SellerGovernanceFacts
	storeNames   map[uuid.UUID]string
	forSaleCards map[uuid.UUID]commercequery.ForSaleCard
	auctionCards map[uuid.UUID]commercequery.AuctionCard
}

func (f *operabilityFakeCommerce) GetForSaleOperabilityFacts(_ context.Context, _ db.Tx, id uuid.UUID, _ bool) (*commercequery.ForSaleOperabilityFacts, error) {
	if facts, ok := f.forSales[id]; ok {
		c := facts
		return &c, nil
	}
	return nil, nil
}

func (f *operabilityFakeCommerce) GetForSaleOperabilityFactsBatch(context.Context, []uuid.UUID) (map[uuid.UUID]commercequery.ForSaleOperabilityFacts, error) {
	return f.forSales, nil
}

func (f *operabilityFakeCommerce) GetAuctionOperabilityFacts(_ context.Context, _ db.Tx, id uuid.UUID, _ bool) (*commercequery.AuctionOperabilityFacts, error) {
	if facts, ok := f.auctions[id]; ok {
		c := facts
		return &c, nil
	}
	return nil, nil
}

func (f *operabilityFakeCommerce) GetAuctionOperabilityFactsBatch(context.Context, []uuid.UUID) (map[uuid.UUID]commercequery.AuctionOperabilityFacts, error) {
	return f.auctions, nil
}

func (f *operabilityFakeCommerce) GetSellerGovernanceFacts(_ context.Context, _ db.Tx, sellerIDs []uuid.UUID) (map[uuid.UUID]commercequery.SellerGovernanceFacts, error) {
	out := make(map[uuid.UUID]commercequery.SellerGovernanceFacts, len(sellerIDs))
	for _, id := range sellerIDs {
		if facts, ok := f.governance[id]; ok {
			out[id] = facts
		} else {
			out[id] = commercequery.SellerGovernanceFacts{UserID: id}
		}
	}
	return out, nil
}

func (f *operabilityFakeCommerce) GetSellerStoreNames(context.Context, []uuid.UUID) (map[uuid.UUID]string, error) {
	return f.storeNames, nil
}

func (f *operabilityFakeCommerce) GetPublicForSaleCards(context.Context, []uuid.UUID) (map[uuid.UUID]commercequery.ForSaleCard, error) {
	return f.forSaleCards, nil
}

func (f *operabilityFakeCommerce) GetAuctionCards(context.Context, []uuid.UUID) (map[uuid.UUID]commercequery.AuctionCard, error) {
	return f.auctionCards, nil
}

func (f *operabilityFakeCommerce) IsProductMediaReferenced(context.Context, string) (bool, error) {
	return false, nil
}

type operabilityFakeIdentity struct {
	users map[uuid.UUID]identityquery.UserFacts
}

func (f *operabilityFakeIdentity) GetUserFacts(_ context.Context, _ db.Tx, id uuid.UUID) (*identityquery.UserFacts, error) {
	if facts, ok := f.users[id]; ok {
		c := facts
		return &c, nil
	}
	return nil, nil
}

func (f *operabilityFakeIdentity) GetUsersFacts(context.Context, []uuid.UUID) (map[uuid.UUID]identityquery.UserFacts, error) {
	return f.users, nil
}

func (f *operabilityFakeIdentity) GetUsersLifecycleFacts(context.Context, db.Tx, []uuid.UUID) (map[uuid.UUID]identityquery.UserLifecycleFacts, error) {
	out := make(map[uuid.UUID]identityquery.UserLifecycleFacts, len(f.users))
	for id, facts := range f.users {
		out[id] = identityquery.UserLifecycleFacts{AccountStatus: facts.AccountStatus, IsDeleted: facts.IsDeleted}
	}
	return out, nil
}

func (f *operabilityFakeIdentity) GetPrimaryCheckoutCity(context.Context, db.Tx, uuid.UUID) (string, bool, error) {
	return "", false, nil
}

func (f *operabilityFakeIdentity) GetPrimaryAddressGeography(context.Context, db.Tx, uuid.UUID) (*identityquery.PrimaryAddressGeography, error) {
	return nil, nil
}

func TestOperabilityChecker_ReadsThroughOwnerQueryContracts(t *testing.T) {
	now := time.Now()
	sellerID := uuid.New()
	forSaleID := uuid.New()
	activeUser := identityquery.UserFacts{UserID: sellerID, AccountStatus: "active"}
	activeGovernance := commercequery.SellerGovernanceFacts{
		UserID:                sellerID,
		HasSellerProfile:      true,
		HasSubscription:       true,
		HasActiveSubscription: true,
		SubscriptionStatus:    "active",
		StartedAt:             now.Add(-time.Hour),
		ExpiresAt:             now.Add(time.Hour),
	}
	checker := NewOperabilityCheckerWithQueries(nil, &operabilityFakeCommerce{
		forSales: map[uuid.UUID]commercequery.ForSaleOperabilityFacts{
			forSaleID: {
				ID:                forSaleID,
				SellerID:          sellerID,
				Status:            "active",
				Visibility:        "public",
				QuantityAvailable: 1,
			},
		},
		governance: map[uuid.UUID]commercequery.SellerGovernanceFacts{sellerID: activeGovernance},
	}, &operabilityFakeIdentity{
		users: map[uuid.UUID]identityquery.UserFacts{sellerID: activeUser},
	})

	ok, reason, err := checker.checkOperability(context.Background(), nil, nil, "", now, entity.TargetTypeForSale, &forSaleID)
	if err != nil {
		t.Fatalf("checkOperability error: %v", err)
	}
	if !ok || reason != "" {
		t.Fatalf("checkOperability = (%v, %q), want (true, \"\")", ok, reason)
	}
	if err := checker.ValidateOwnership(context.Background(), sellerID, entity.TargetTypeForSale, &forSaleID); err != nil {
		t.Fatalf("ValidateOwnership error: %v", err)
	}

	// Identity deletion is observed through the Identity contract.
	deletedUser := activeUser
	deletedUser.IsDeleted = true
	checker.identity = &operabilityFakeIdentity{users: map[uuid.UUID]identityquery.UserFacts{sellerID: deletedUser}}
	ok, reason, err = checker.checkOperability(context.Background(), nil, nil, "", now, entity.TargetTypeForSale, &forSaleID)
	if err != nil {
		t.Fatalf("checkOperability deleted seller error: %v", err)
	}
	if ok || reason != "seller_removed" {
		t.Fatalf("deleted seller = (%v, %q), want (false, seller_removed)", ok, reason)
	}
}
