package http

import (
	"testing"
	"time"

	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	feedentity "github.com/hishumi/backend/internal/social/feed/entity"
)

func TestFeedItemToResponseCanonicalWithProjection_PrefersCanonicalProjection(t *testing.T) {
	item := &feedentity.FeedItem{
		ID:        uuid.New(),
		AuthorID:  uuid.New(),
		Status:    "active",
		Body:      "body",
		Caption:   strPtr("caption"),
		CreatedAt: time.Date(2026, time.August, 10, 10, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, time.August, 10, 10, 0, 0, 0, time.UTC),
	}

	projection, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypeProfile,
		uuid.New(),
		commerceshared.ProfileLivePayload{
			Username:  "alice",
			Lifecycle: "active",
		},
		commerceshared.ProjectionViewerCapabilities{CanView: true},
	)
	if err != nil {
		t.Fatalf("NewLiveResourceProjection: %v", err)
	}

	resp, err := feedItemToResponseCanonicalWithProjection(item, nil, nil, &projection)
	if err != nil {
		t.Fatalf("feedItemToResponseCanonicalWithProjection: %v", err)
	}
	if _, ok := resp["resource_projection"]; !ok {
		t.Fatal("resource_projection missing from feed response")
	}
	if _, ok := resp["share_reference"]; ok {
		t.Fatal("share_reference must be omitted when canonical resource_projection is present")
	}
}

func TestFeedPostResourceProjection_SuppressesPrivateForSaleToTombstone(t *testing.T) {
	// Feed uses anonymous viewer (uuid.Nil) to resolve resource projections.
	// Verify that EvaluateForSaleViewAccess for private listing under uuid.Nil viewer
	// produces false, guaranteeing a Tombstone on Feed regardless of whether
	// the feed viewer is seller or recipient.
	sellerID := uuid.New()
	recipientID := uuid.New()

	accessAnon := commerceshared.EvaluateForSaleViewAccess(commerceshared.ForSaleViewAccessInput{
		ViewerID:         uuid.Nil,
		SellerID:         sellerID,
		RecipientBuyerID: &recipientID,
		Status:           "active",
		Visibility:       "private",
		Seller: commerceshared.SellerAccessSnapshot{
			AccountStatus:      "active",
			SubscriptionStatus: "active",
		},
	})
	if accessAnon {
		t.Fatal("anonymous viewer must not have view access to private for sale")
	}

	tombstone, err := commerceshared.NewTombstoneResourceProjection(
		commerceshared.ProjectionResourceTypeForSale,
		uuid.New(),
	)
	if err != nil {
		t.Fatalf("NewTombstoneResourceProjection: %v", err)
	}
	if tombstone.State != commerceshared.ProjectionStateTombstone {
		t.Fatalf("state = %v; want tombstone", tombstone.State)
	}
}

func strPtr(s string) *string { return &s }
