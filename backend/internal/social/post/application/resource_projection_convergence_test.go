package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Identity contract
// ---------------------------------------------------------------------------

func TestResolveIdentities_RejectsMalformedIdentity(t *testing.T) {
	resolver := NewPostResourceProjectionResolver()
	ctx := context.Background()
	viewerID := uuid.New()

	_, err := resolver.ResolveIdentities(ctx, nil, viewerID, []ResourceIdentity{
		{Type: commerceshared.ProjectionResourceType("bogus"), ID: uuid.New()},
	})
	require.Error(t, err)

	_, err = resolver.ResolveIdentities(ctx, nil, viewerID, []ResourceIdentity{
		{Type: commerceshared.ProjectionResourceTypeForSale, ID: uuid.Nil},
	})
	require.Error(t, err)

	// Empty batch is a no-op success (nothing to resolve, no transaction needed).
	got, err := resolver.ResolveIdentities(ctx, nil, viewerID, nil)
	require.NoError(t, err)
	require.Empty(t, got)
}

// ---------------------------------------------------------------------------
// Missing target -> TOMBSTONE (never an error, never a leak)
// ---------------------------------------------------------------------------

func TestBuilders_MissingTargetsAreTombstones(t *testing.T) {
	viewerID := uuid.New()
	noBlocked := map[uuid.UUID]bool{}
	noFollowed := map[uuid.UUID]bool{}

	postID := uuid.New()
	postProj, err := buildPostProjection(viewerID, postID, postTargetRow{}, false, noBlocked, noFollowed, nil)
	require.NoError(t, err)
	require.Equal(t, commerceshared.ProjectionStateTombstone, postProj.State)
	require.Equal(t, postID, postProj.ResourceID)

	saleID := uuid.New()
	saleProj, err := buildForSaleProjection(viewerID, saleID, fpsTargetRow{}, false, noBlocked)
	require.NoError(t, err)
	require.Equal(t, commerceshared.ProjectionStateTombstone, saleProj.State)
	require.Equal(t, saleID, saleProj.ResourceID)

	auctionID := uuid.New()
	auctionProj, err := buildAuctionProjection(viewerID, auctionID, auctionTargetRow{}, false, noBlocked)
	require.NoError(t, err)
	require.Equal(t, commerceshared.ProjectionStateTombstone, auctionProj.State)
	require.Equal(t, auctionID, auctionProj.ResourceID)
}

// ---------------------------------------------------------------------------
// Profile: OWNER DECISION — no user_profiles row => TOMBSTONE, never a
// synthetic/partial payload.
// ---------------------------------------------------------------------------

func TestBuildProfileProjection_NoProfileRowIsTombstone(t *testing.T) {
	profileID := uuid.New()

	for _, tc := range []struct {
		name string
		row  profileTargetRow
	}{
		{
			name: "row absent",
			row:  profileTargetRow{found: false},
		},
		{
			name: "user exists but user_profiles row absent",
			row:  profileTargetRow{found: true, hasProfile: false, accountStatus: "active", isLive: true},
		},
		{
			name: "profile row present but username empty",
			row:  profileTargetRow{found: true, hasProfile: true, username: "   ", accountStatus: "active", isLive: true},
		},
		{
			name: "author lifecycle not active",
			row:  profileTargetRow{found: true, hasProfile: true, username: "budi", accountStatus: "suspended", isLive: false},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := buildProfileProjection(uuid.New(), profileID, tc.row, map[uuid.UUID]bool{})
			require.Equal(t, commerceshared.ProjectionStateTombstone, proj.State)
			require.Equal(t, profileID, proj.ResourceID)
			require.Nil(t, proj.Profile)
		})
	}
}

func TestBuildProfileProjection_LiveHasResolvedAvatarAndGatedStore(t *testing.T) {
	profileID := uuid.New()
	avatar := "https://cdn.example.com/avatars/u1.jpg"
	store := "Toko Koi"

	proj := buildProfileProjection(uuid.New(), profileID, profileTargetRow{
		found:         true,
		hasProfile:    true,
		username:      "budi",
		avatarURL:     &avatar,
		storeName:     &store,
		isSeller:      true,
		accountStatus: "active",
		isLive:        true,
	}, map[uuid.UUID]bool{})

	require.Equal(t, commerceshared.ProjectionStateLive, proj.State)
	require.NotNil(t, proj.Profile)
	require.Equal(t, "budi", proj.Profile.Username)
	require.NotNil(t, proj.Profile.AvatarURL)
	require.Equal(t, avatar, *proj.Profile.AvatarURL)
	require.True(t, proj.Profile.IsSeller)
	require.NotNil(t, proj.Profile.StoreName)
	require.Equal(t, store, *proj.Profile.StoreName)
	// Synthetic identity is forbidden: the payload must never carry a
	// generated `user_…` handle.
	require.NotContains(t, proj.Profile.Username, "user_")
}

func TestBuildProfileProjection_BlockedThirdPartyIsTombstone(t *testing.T) {
	profileID := uuid.New()
	viewerID := uuid.New()

	proj := buildProfileProjection(viewerID, profileID, profileTargetRow{
		found: true, hasProfile: true, username: "budi", accountStatus: "active", isLive: true,
	}, map[uuid.UUID]bool{profileID: true})

	require.Equal(t, commerceshared.ProjectionStateTombstone, proj.State)
}

// ---------------------------------------------------------------------------
// Content: visibility fixes proven in Stage 2
// ---------------------------------------------------------------------------

func TestBuildPostProjection_OwnerWithInactiveAuthorIsTombstone(t *testing.T) {
	authorID := uuid.New()
	row := postTargetRow{
		found:         true,
		status:        string(postentity.StatusActive),
		visibility:    string(postentity.VisibilityPublic),
		authorID:      authorID,
		accountStatus: "suspended",
	}

	// The OWNER must still be denied: lifecycle overrides ownership.
	proj, err := buildPostProjection(authorID, uuid.New(), row, true, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, nil)
	require.NoError(t, err)
	require.Equal(t, commerceshared.ProjectionStateTombstone, proj.State)
}

func TestBuildPostProjection_PrivateVisibleToOwnerOnly(t *testing.T) {
	authorID := uuid.New()
	row := postTargetRow{
		found:         true,
		status:        string(postentity.StatusActive),
		visibility:    string(postentity.VisibilityPrivate),
		authorID:      authorID,
		accountStatus: "active",
	}

	ownerProj, err := buildPostProjection(authorID, uuid.New(), row, true, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, nil)
	require.NoError(t, err)
	require.Equal(t, commerceshared.ProjectionStateLive, ownerProj.State)

	otherProj, err := buildPostProjection(uuid.New(), uuid.New(), row, true, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, nil)
	require.NoError(t, err)
	require.Equal(t, commerceshared.ProjectionStateTombstone, otherProj.State)
}

func TestBuildPostProjection_VideoMediaKindSurvives(t *testing.T) {
	authorID := uuid.New()
	row := postTargetRow{
		found:         true,
		status:        string(postentity.StatusActive),
		visibility:    string(postentity.VisibilityPublic),
		authorID:      authorID,
		accountStatus: "active",
		media: []postMediaRow{
			{URL: "https://cdn.example.com/video.mp4", Kind: "video"},
			{URL: "https://cdn.example.com/photo.jpg", Kind: "image"},
		},
	}

	proj, err := buildPostProjection(uuid.New(), uuid.New(), row, true, map[uuid.UUID]bool{}, map[uuid.UUID]bool{}, nil)
	require.NoError(t, err)
	require.Equal(t, commerceshared.ProjectionStateLive, proj.State)
	require.Len(t, proj.Post.Media, 2)
	require.NotNil(t, proj.Post.Media[0].Kind)
	require.Equal(t, "video", *proj.Post.Media[0].Kind)
	require.NotNil(t, proj.Post.Media[1].Kind)
	require.Equal(t, "image", *proj.Post.Media[1].Kind)
}

func TestBuildPostMediaRefs_DropsBlankAndResolves(t *testing.T) {
	refs := buildPostMediaRefs([]postMediaRow{
		{URL: "https://cdn.example.com/a.jpg", Kind: "image"},
		{URL: "   ", Kind: "image"},
		{URL: "https://cdn.example.com/b.mp4", Kind: "video"},
	})
	require.Len(t, refs, 2)
	require.Equal(t, "https://cdn.example.com/a.jpg", refs[0].URL)
	require.Equal(t, "video", *refs[1].Kind)
}

// ---------------------------------------------------------------------------
// Commerce capabilities: can_manage MUST come from the evaluator
// ---------------------------------------------------------------------------

func TestForSaleViewAllowed_UsesPersistedVisibility(t *testing.T) {
	sellerID := uuid.New()
	thirdPartyID := uuid.New()
	base := fpsTargetRow{
		found:         true,
		sellerID:      sellerID,
		status:        "active",
		accountStatus: "active",
	}

	privateRow := base
	privateRow.visibility = "private"
	require.True(t, forSaleViewAllowed(sellerID, privateRow, nil))
	require.False(t, forSaleViewAllowed(thirdPartyID, privateRow, nil))

	publicRow := base
	publicRow.visibility = "public"
	require.True(t, forSaleViewAllowed(thirdPartyID, publicRow, nil))
}

func TestForSaleProjectionCapabilities_OwnerGetsCanManage(t *testing.T) {
	sellerID := uuid.New()
	owner := forSaleProjectionCapabilities(sellerID, fpsTargetRow{
		found:              true,
		sellerID:           sellerID,
		productID:          uuid.New(),
		status:             "active",
		quantityAvailable:  1,
		negotiationEnabled: true,
	})
	require.True(t, owner.CanView)
	require.True(t, owner.CanManage, "owner must receive can_manage from the shared evaluator")

	buyer := forSaleProjectionCapabilities(uuid.New(), fpsTargetRow{
		found:              true,
		sellerID:           sellerID,
		productID:          uuid.New(),
		status:             "active",
		quantityAvailable:  1,
		negotiationEnabled: true,
	})
	require.False(t, buyer.CanManage)
}

func TestAuctionProjectionCapabilities_OwnerGetsCanManage(t *testing.T) {
	sellerID := uuid.New()
	owner := auctionProjectionCapabilities(sellerID, auctionTargetRow{
		found:    true,
		sellerID: sellerID,
		status:   "active",
	})
	require.True(t, owner.CanView)
	require.True(t, owner.CanManage, "owner must receive can_manage from the shared evaluator")

	other := auctionProjectionCapabilities(uuid.New(), auctionTargetRow{
		found:    true,
		sellerID: sellerID,
		status:   "active",
	})
	require.False(t, other.CanManage)
}
