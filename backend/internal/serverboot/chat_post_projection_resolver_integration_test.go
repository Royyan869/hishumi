//go:build integration

package serverboot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	fpsEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type contentProjectionFixture struct {
	appDB    *db.DB
	traced   *db.DB
	tracer   *queryCountingTracer
	resolver chatApp.ResourceProjectionResolver
	cleanup  func()
}

func newPostProjectionFixture(t *testing.T) *contentProjectionFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	ctx := context.Background()

	baseCfg := *tdb.Pool().Config()
	tracer := &queryCountingTracer{}
	baseCfg.ConnConfig.Tracer = tracer

	tracedPool, err := pgxpool.NewWithConfig(ctx, &baseCfg)
	require.NoError(t, err)

	fx := &contentProjectionFixture{
		appDB:    db.NewFromPool(tdb.Pool()),
		traced:   db.NewFromPool(tracedPool),
		tracer:   tracer,
		resolver: newChatResourceProjectionAdapter(db.NewFromPool(tracedPool)),
		cleanup: func() {
			tracedPool.Close()
			cleanup()
		},
	}

	t.Cleanup(fx.cleanup)
	return fx
}

func (f *contentProjectionFixture) seedUser(
	t *testing.T,
	accountStatus string,
	deletedAt *time.Time,
	username string,
	avatarURL *string,
) uuid.UUID {
	t.Helper()

	id := uuid.New()
	now := time.Now().UTC()
	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, deleted_at, created_at, updated_at, role)
		VALUES ($1, $2, $3, NOW(), true, $4, $5, $6, $6, 'user')
	`, id, id.String(), id.String()+"@test.local", accountStatus, deletedAt, now)
	require.NoError(t, err)

	_, err = f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO user_profiles (id, user_id, username, avatar_url, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
	`, uuid.New(), id, username, avatarURL)
	require.NoError(t, err)

	return id
}

func (f *contentProjectionFixture) seedBlock(t *testing.T, blockerID, blockedID uuid.UUID) {
	t.Helper()

	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, blockerID, blockedID)
	require.NoError(t, err)
}

func (f *contentProjectionFixture) seedFollow(t *testing.T, followerID, followingID uuid.UUID) {
	t.Helper()

	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO user_follows (follower_id, following_id, created_at)
		VALUES ($1, $2, NOW())
	`, followerID, followingID)
	require.NoError(t, err)
}

func (f *contentProjectionFixture) seedPost(
	t *testing.T,
	authorID uuid.UUID,
	visibility entity.Visibility,
	status entity.Status,
	isHidden bool,
	deletedAt *time.Time,
	caption *string,
	createdAt time.Time,
	shareReference json.RawMessage,
	originalAuthorID *uuid.UUID,
) uuid.UUID {
	t.Helper()

	postID := uuid.New()
	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO posts (
			id, author_id, status, caption,
			visibility, is_hidden, original_author_id,
			created_at, updated_at, deleted_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, $9)
	`, postID, authorID, string(status), caption, string(visibility), isHidden, originalAuthorID, createdAt, deletedAt)
	require.NoError(t, err)

	if len(shareReference) > 0 {
		var raw struct {
			TargetType string `json:"targetType"`
			TargetID   string `json:"targetId"`
		}
		require.NoError(t, json.Unmarshal(shareReference, &raw))

		targetType, err := entity.ParseShareTargetType(raw.TargetType)
		require.NoError(t, err)
		targetID, err := uuid.Parse(raw.TargetID)
		require.NoError(t, err)

		var profileSourceID, contentSourceID, forSaleSourceID, auctionSourceID *uuid.UUID
		switch targetType {
		case entity.ShareTargetTypeProfile:
			profileSourceID = &targetID
		case entity.ShareTargetTypePost:
			contentSourceID = &targetID
		case entity.ShareTargetTypeForSale:
			forSaleSourceID = &targetID
		case entity.ShareTargetTypeAuction:
			auctionSourceID = &targetID
		default:
			t.Fatalf("unsupported share target type %q", targetType)
		}

		_, err = f.appDB.Pool().Exec(context.Background(), `
			INSERT INTO post_resource_occurrences (
				post_id, actor_id, operation,
				profile_source_id, post_source_id, for_sale_source_id, auction_source_id,
				created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, postID, authorID, string(entity.PostResourceOccurrenceOperationShareToFeed), profileSourceID, contentSourceID, forSaleSourceID, auctionSourceID, createdAt)
		require.NoError(t, err)
	}

	return postID
}

func (f *contentProjectionFixture) seedMedia(
	t *testing.T,
	postID uuid.UUID,
	position int,
	mediaURL string,
	mediaType string,
) {
	t.Helper()

	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO post_media (id, post_id, media_url, media_type, position, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
	`, uuid.New(), postID, mediaURL, mediaType, position)
	require.NoError(t, err)
}

func (f *contentProjectionFixture) seedProduct(
	t *testing.T,
	sellerID uuid.UUID,
	title string,
	description string,
) uuid.UUID {
	t.Helper()

	id := uuid.New()
	now := time.Now().UTC()
	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'unknown', $7, $8, $8)
	`, id, sellerID, title, description, json.RawMessage(`[]`), "Kohaku", string(fpsEntity.PreparationTime1To3Days), now)
	require.NoError(t, err)

	return id
}

func (f *contentProjectionFixture) seedForSale(
	t *testing.T,
	sellerID uuid.UUID,
	status fpsEntity.ForSaleStatus,
	publishedAt *time.Time,
) uuid.UUID {
	t.Helper()

	productID := f.seedProduct(t, sellerID, "fixture For Sale product", "fixture For Sale product")
	id := uuid.New()
	now := time.Now().UTC()
	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO for_sales (
			id, product_id, seller_id, price_per_unit, negotiation_enabled,
			status, published_at, sold_at, withdrawn_at,
			quantity_available, created_at, updated_at
		,
			inventory_model)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULL, NULL, $8, $9, $9,
			'inventory')
	`, id, productID, sellerID, int64(100000), false, string(status), publishedAt, 1, now)
	require.NoError(t, err)

	return id
}

func (f *contentProjectionFixture) seedAuction(
	t *testing.T,
	sellerID uuid.UUID,
	status auctionEntity.Status,
) uuid.UUID {
	t.Helper()

	productID := f.seedProduct(t, sellerID, "fixture auction product", "fixture auction product")
	id := uuid.New()
	now := time.Now().UTC()
	startAt := now.Add(-1 * time.Hour)
	endAt := now.Add(1 * time.Hour)
	_, err := f.appDB.Pool().Exec(context.Background(), `
		INSERT INTO auctions (
			id, seller_id, product_id, order_id,
			start_price, bid_increment, buy_now_price, start_at, end_at, current_bid,
			current_winner_id, status, created_at,
			updated_at, anti_snipe_extension_seconds
		)
		VALUES ($1, $2, $3, NULL, $4, $5, NULL, $6, $7, NULL, NULL, $8, $9, $9, $10)
	`, id, sellerID, productID, int64(100000), int64(5000), startAt, endAt, string(status), now, int64(0))
	require.NoError(t, err)

	return id
}

func (f *contentProjectionFixture) resolve(
	ctx context.Context,
	viewerID uuid.UUID,
	occurrences map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence,
) (map[uuid.UUID]*chatApp.ResourceProjection, error) {
	return f.resolver.ResolveResourceProjections(ctx, viewerID, nil, occurrences)
}

func newPostOccurrence(messageID, postID uuid.UUID) *chatEntity.ChatMessageResourceOccurrence {
	return chatEntity.NewChatMessageResourceOccurrence(
		messageID,
		chatEntity.ResourceOccurrenceOperationShareToChat,
		chatEntity.ResourceOccurrenceResourceTypePost,
		postID,
		json.RawMessage(`{}`),
	)
}

func requireLivePostProjection(t *testing.T, proj *chatApp.ResourceProjection) chatApp.PostLivePayload {
	t.Helper()
	require.NotNil(t, proj)
	require.Equal(t, chatApp.ProjectionStateLive, proj.State)
	require.Equal(t, string(chatEntity.ResourceOccurrenceResourceTypePost), string(proj.ResourceType))
	require.NotNil(t, proj.Post)

	payload := *proj.Post
	require.NotNil(t, payload.Author.Lifecycle)
	require.NotNil(t, payload.Media)
	return payload
}

func requireNestedResourceIndicator(
	t *testing.T,
	got *chatApp.NestedResourceIndicator,
	wantType chatEntity.ResourceOccurrenceResourceType,
	wantID uuid.UUID,
) {
	t.Helper()
	require.NotNil(t, got)
	require.Equal(t, string(wantType), string(got.ResourceType))
	require.Equal(t, wantID, got.ResourceID)
}

func requireTombstonePostProjection(t *testing.T, proj *chatApp.ResourceProjection) {
	t.Helper()
	require.NotNil(t, proj)
	require.Equal(t, chatApp.ProjectionStateTombstone, proj.State)
	require.Equal(t, string(chatEntity.ResourceOccurrenceResourceTypePost), string(proj.ResourceType))
	require.Nil(t, proj.Post)
	require.Nil(t, proj.Profile)
	require.Nil(t, proj.ForSale)
	require.Nil(t, proj.Auction)
	// Canonical contract: the resource id survives death.
	assert.NotEqual(t, uuid.Nil, proj.ResourceID)
	assert.True(t, proj.ViewerCapabilities.BlockedByTombstone)
	assert.False(t, proj.ViewerCapabilities.CanView)
	assert.False(t, proj.ViewerCapabilities.CanInteract)
}

func TestPostProjectionResolver_MixedStatesAndPayloadContract(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerAvatar := "https://cdn.example.test/viewer.png"
	viewerID := fx.seedUser(t, "active", nil, "viewer", &viewerAvatar)

	publicAvatar := "https://cdn.example.test/public.png"
	publicAuthorID := fx.seedUser(t, "active", nil, "public_author", &publicAvatar)

	followedAuthorAvatar := "https://cdn.example.test/followed.png"
	followedAuthorID := fx.seedUser(t, "active", nil, "followed_author", &followedAuthorAvatar)
	fx.seedFollow(t, viewerID, followedAuthorID)

	notFollowedAuthorID := fx.seedUser(t, "active", nil, "not_followed", nil)
	privateSelfID := viewerID

	blockedByViewerID := fx.seedUser(t, "active", nil, "blocked_by_viewer", nil)
	fx.seedBlock(t, viewerID, blockedByViewerID)

	blocksViewerID := fx.seedUser(t, "active", nil, "blocks_viewer", nil)
	fx.seedBlock(t, blocksViewerID, viewerID)

	hiddenAuthorID := fx.seedUser(t, "active", nil, "hidden_author", nil)
	deletedStatusAuthorID := fx.seedUser(t, "active", nil, "deleted_status_author", nil)
	deletedAtTime := time.Now().UTC()
	deletedAtAuthorID := fx.seedUser(t, "active", &deletedAtTime, "deleted_at_author", nil)
	suspendedAuthorID := fx.seedUser(t, "suspended", nil, "suspended_author", nil)
	bannedAuthorID := fx.seedUser(t, "banned", nil, "banned_author", nil)
	removedAtTime := time.Now().UTC()
	removedAuthorID := fx.seedUser(t, "active", &removedAtTime, "removed_author", nil)

	shareRefAuthorID := fx.seedUser(t, "active", nil, "share_ref_author", nil)
	shareRefOriginalAuthorID := fx.seedUser(t, "active", nil, "share_ref_original_author", nil)
	shareRefTargetID := uuid.New()
	shareReference := json.RawMessage(fmt.Sprintf(`{"targetType":"post","targetId":"%s","preview":{"title":"shared","imageUrl":"https://cdn.example.test/original.jpg","isAvailable":true}}`, shareRefTargetID))

	base := time.Date(2026, time.August, 8, 10, 0, 0, 0, time.UTC)
	_, err := fx.appDB.Pool().Exec(ctx, `
		INSERT INTO posts (
			id, author_id, status, caption,
			visibility, is_hidden, original_author_id,
			created_at, updated_at, deleted_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, NULL)
	`, shareRefTargetID, shareRefOriginalAuthorID, string(entity.StatusActive), "shared target", string(entity.VisibilityPublic), false, nil, base.Add(14*time.Minute))
	require.NoError(t, err)
	liveCaption := "public caption"
	followedCaption := "followers caption"
	privateCaption := "private caption"
	shareCaption := "share caption"

	publicPostID := fx.seedPost(t, publicAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, &liveCaption, base, nil, nil)
	selfPostID := fx.seedPost(t, viewerID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(1*time.Minute), nil, nil)
	followedPostID := fx.seedPost(t, followedAuthorID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, &followedCaption, base.Add(2*time.Minute), nil, nil)
	notFollowedPostID := fx.seedPost(t, notFollowedAuthorID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, nil, base.Add(3*time.Minute), nil, nil)
	followedSelfPostID := fx.seedPost(t, viewerID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, nil, base.Add(4*time.Minute), nil, nil)
	privateSelfPostID := fx.seedPost(t, privateSelfID, entity.VisibilityPrivate, entity.StatusActive, false, nil, &privateCaption, base.Add(5*time.Minute), nil, nil)
	privateOtherPostID := fx.seedPost(t, notFollowedAuthorID, entity.VisibilityPrivate, entity.StatusActive, false, nil, nil, base.Add(6*time.Minute), nil, nil)
	blockedByViewerPostID := fx.seedPost(t, blockedByViewerID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(7*time.Minute), nil, nil)
	blocksViewerPostID := fx.seedPost(t, blocksViewerID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(8*time.Minute), nil, nil)
	hiddenPostID := fx.seedPost(t, hiddenAuthorID, entity.VisibilityPublic, entity.StatusActive, true, nil, nil, base.Add(9*time.Minute), nil, nil)
	deletedStatusPostID := fx.seedPost(t, deletedStatusAuthorID, entity.VisibilityPublic, entity.StatusDeleted, false, nil, nil, base.Add(10*time.Minute), nil, nil)
	deletedAtPostID := fx.seedPost(t, deletedAtAuthorID, entity.VisibilityPublic, entity.StatusActive, false, &deletedAtTime, nil, base.Add(11*time.Minute), nil, nil)
	suspendedPostID := fx.seedPost(t, suspendedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(12*time.Minute), nil, nil)
	bannedPostID := fx.seedPost(t, bannedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(13*time.Minute), nil, nil)
	removedPostID := fx.seedPost(t, removedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(14*time.Minute), nil, nil)
	shareRefPostID := fx.seedPost(t, shareRefAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, &shareCaption, base.Add(15*time.Minute), shareReference, &shareRefOriginalAuthorID)

	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), publicPostID),
		uuid.New(): newPostOccurrence(uuid.New(), selfPostID),
		uuid.New(): newPostOccurrence(uuid.New(), followedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), notFollowedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), followedSelfPostID),
		uuid.New(): newPostOccurrence(uuid.New(), privateSelfPostID),
		uuid.New(): newPostOccurrence(uuid.New(), privateOtherPostID),
		uuid.New(): newPostOccurrence(uuid.New(), blockedByViewerPostID),
		uuid.New(): newPostOccurrence(uuid.New(), blocksViewerPostID),
		uuid.New(): newPostOccurrence(uuid.New(), hiddenPostID),
		uuid.New(): newPostOccurrence(uuid.New(), deletedStatusPostID),
		uuid.New(): newPostOccurrence(uuid.New(), deletedAtPostID),
		uuid.New(): newPostOccurrence(uuid.New(), suspendedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), bannedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), removedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), shareRefPostID),
	}

	projections, err := fx.resolve(ctx, viewerID, occurrences)
	require.NoError(t, err)
	require.Len(t, projections, len(occurrences))

	for msgID, occ := range occurrences {
		proj, ok := projections[msgID]
		require.True(t, ok, "missing projection for message %s", msgID)
		require.Equal(t, chatEntity.ResourceOccurrenceResourceTypePost, occ.ResourceType())

		switch occ.SourceID() {
		case publicPostID:
			payload := requireLivePostProjection(t, proj)
			require.Equal(t, "public caption", *payload.Caption)
			require.Len(t, payload.Media, 0)
			require.Equal(t, "active", payload.Lifecycle)
			require.Equal(t, base.Format(time.RFC3339), payload.CreatedAt)
			require.Equal(t, "public_author", payload.Author.Username)
			require.NotNil(t, payload.Author.AvatarURL)
			require.Equal(t, publicAvatar, *payload.Author.AvatarURL)
		case selfPostID:
			payload := requireLivePostProjection(t, proj)
			require.Nil(t, payload.Caption)
			require.Equal(t, "active", payload.Lifecycle)
			require.Equal(t, viewerID, payload.Author.ID)
			require.Equal(t, "viewer", payload.Author.Username)
		case followedPostID:
			payload := requireLivePostProjection(t, proj)
			require.Equal(t, "followers caption", *payload.Caption)
			require.Equal(t, "active", payload.Lifecycle)
			require.Equal(t, followedAuthorID, payload.Author.ID)
			require.Equal(t, "followed_author", payload.Author.Username)
		case notFollowedPostID:
			requireTombstonePostProjection(t, proj)
		case followedSelfPostID:
			payload := requireLivePostProjection(t, proj)
			require.Equal(t, viewerID, payload.Author.ID)
			require.Equal(t, "viewer", payload.Author.Username)
		case privateSelfPostID:
			payload := requireLivePostProjection(t, proj)
			require.Equal(t, "private caption", *payload.Caption)
			require.Equal(t, viewerID, payload.Author.ID)
		case privateOtherPostID:
			requireTombstonePostProjection(t, proj)
		case blockedByViewerPostID, blocksViewerPostID, hiddenPostID, deletedStatusPostID, deletedAtPostID, suspendedPostID, bannedPostID, removedPostID:
			requireTombstonePostProjection(t, proj)
		case shareRefPostID:
			payload := requireLivePostProjection(t, proj)
			require.Equal(t, "share caption", *payload.Caption)
			requireNestedResourceIndicator(t, payload.NestedResource, chatEntity.ResourceOccurrenceResourceTypePost, shareRefTargetID)
			require.Equal(t, shareRefAuthorID, payload.Author.ID)
		default:
			t.Fatalf("unexpected content id %s", occ.SourceID())
		}
	}
}

func TestPostProjectionResolver_NestedShareReferences_DepthOneAndAccessRules(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerAvatar := "https://cdn.example.test/viewer.png"
	viewerID := fx.seedUser(t, "active", nil, "viewer", &viewerAvatar)

	primaryAuthorID := fx.seedUser(t, "active", nil, "primary_author", nil)
	base := time.Date(2026, time.August, 8, 12, 0, 0, 0, time.UTC)

	nestedLeafMissingID := uuid.New()
	_, err := fx.appDB.Pool().Exec(ctx, `
		INSERT INTO posts (
			id, author_id, status, caption,
			visibility, is_hidden, original_author_id,
			created_at, updated_at, deleted_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, NULL)
	`, nestedLeafMissingID, primaryAuthorID, string(entity.StatusActive), "nested leaf target", string(entity.VisibilityPublic), false, nil, base)
	require.NoError(t, err)
	nestedLeafShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"post","targetId":"%s","preview":{"title":"stale nested leaf","imageUrl":"https://cdn.example.test/stale-nested.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		nestedLeafMissingID,
	))

	nestedPostAuthorID := fx.seedUser(t, "active", nil, "nested_content_author", nil)
	nestedPostTargetID := fx.seedPost(
		t,
		nestedPostAuthorID,
		entity.VisibilityPublic,
		entity.StatusActive,
		false,
		nil,
		nil,
		base.Add(1*time.Minute),
		nestedLeafShareRef,
		nil,
	)

	profileTargetID := fx.seedUser(t, "active", nil, "profile_target", nil)
	blockedProfileTargetID := fx.seedUser(t, "active", nil, "blocked_profile_target", nil)
	fx.seedBlock(t, viewerID, blockedProfileTargetID)

	saleOwnerID := fx.seedUser(t, "active", nil, "sale_owner", nil)
	publicPublishedAt := base.Add(2 * time.Minute)
	publicSaleID := fx.seedForSale(t, saleOwnerID, fpsEntity.ForSaleStatusActive, &publicPublishedAt)

	privateSaleOwnerID := fx.seedUser(t, "active", nil, "private_sale_owner", nil)
	privateSaleID := fx.seedForSale(t, privateSaleOwnerID, fpsEntity.ForSaleStatusWithdrawn, nil)

	auctionOwnerID := fx.seedUser(t, "active", nil, "auction_owner", nil)
	auctionID := fx.seedAuction(t, auctionOwnerID, auctionEntity.StatusActive)

	missingTargetID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusDeleted, false, nil, nil, base.Add(9*time.Minute), nil, nil)
	publicSaleShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"for_sale","targetId":"%s","preview":{"title":"Public Sale","imageUrl":"https://cdn.example.test/public-sale.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		publicSaleID,
	))
	privateSaleShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"for_sale","targetId":"%s","preview":{"title":"Private Sale Preview","imageUrl":"https://cdn.example.test/private-sale.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		privateSaleID,
	))
	profileShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"profile","targetId":"%s","preview":{"title":"Profile Target","imageUrl":"https://cdn.example.test/profile.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		profileTargetID,
	))
	blockedProfileShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"profile","targetId":"%s","preview":{"title":"Blocked Profile","imageUrl":"https://cdn.example.test/blocked-profile.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		blockedProfileTargetID,
	))
	auctionShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"auction","targetId":"%s","preview":{"title":"Auction Target","imageUrl":"https://cdn.example.test/auction.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		auctionID,
	))
	contentShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"post","targetId":"%s","preview":{"title":"Nested Content","imageUrl":"https://cdn.example.test/content.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		nestedPostTargetID,
	))
	missingShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"post","targetId":"%s","preview":{"title":"Missing Target","imageUrl":"https://cdn.example.test/missing.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		missingTargetID,
	))

	nestedPrimaryPostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(3*time.Minute), contentShareRef, nil)
	profileAllowedPostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(4*time.Minute), profileShareRef, nil)
	profileBlockedPostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(5*time.Minute), blockedProfileShareRef, nil)
	publicSalePostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(6*time.Minute), publicSaleShareRef, nil)
	privateSalePostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(7*time.Minute), privateSaleShareRef, nil)
	auctionPostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(8*time.Minute), auctionShareRef, nil)
	missingTargetPostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(10*time.Minute), missingShareRef, nil)

	deletedAt := base.Add(11 * time.Minute)
	tombstonePrimaryPostID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, &deletedAt, nil, base.Add(11*time.Minute), publicSaleShareRef, nil)

	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), nestedPrimaryPostID),
		uuid.New(): newPostOccurrence(uuid.New(), profileAllowedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), profileBlockedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), publicSalePostID),
		uuid.New(): newPostOccurrence(uuid.New(), privateSalePostID),
		uuid.New(): newPostOccurrence(uuid.New(), auctionPostID),
		uuid.New(): newPostOccurrence(uuid.New(), missingTargetPostID),
		uuid.New(): newPostOccurrence(uuid.New(), tombstonePrimaryPostID),
	}

	projections, err := fx.resolve(ctx, viewerID, occurrences)
	require.NoError(t, err)
	require.Len(t, projections, len(occurrences))

	for msgID, occ := range occurrences {
		proj := projections[msgID]
		switch occ.SourceID() {
		case nestedPrimaryPostID:
			payload := requireLivePostProjection(t, proj)
			requireNestedResourceIndicator(t, payload.NestedResource, chatEntity.ResourceOccurrenceResourceTypePost, nestedPostTargetID)
		case profileAllowedPostID:
			payload := requireLivePostProjection(t, proj)
			requireNestedResourceIndicator(t, payload.NestedResource, chatEntity.ResourceOccurrenceResourceTypeProfile, profileTargetID)
		case profileBlockedPostID, privateSalePostID, missingTargetPostID:
			payload := requireLivePostProjection(t, proj)
			require.Nil(t, payload.NestedResource)
		case publicSalePostID:
			payload := requireLivePostProjection(t, proj)
			requireNestedResourceIndicator(t, payload.NestedResource, chatEntity.ResourceOccurrenceResourceTypeForSale, publicSaleID)
		case auctionPostID:
			payload := requireLivePostProjection(t, proj)
			requireNestedResourceIndicator(t, payload.NestedResource, chatEntity.ResourceOccurrenceResourceTypeAuction, auctionID)
		case tombstonePrimaryPostID:
			requireTombstonePostProjection(t, proj)
		default:
			t.Fatalf("unexpected content id %s", occ.SourceID())
		}
	}
}

func TestPostProjectionResolver_NestedShareReferences_DoNotRecursePastDepthOne(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerID := fx.seedUser(t, "active", nil, "viewer", nil)
	primaryAuthorID := fx.seedUser(t, "active", nil, "primary_author", nil)
	nestedAuthorID := fx.seedUser(t, "active", nil, "nested_author", nil)
	base := time.Date(2026, time.August, 8, 13, 0, 0, 0, time.UTC)

	targetWithoutNestedID := fx.seedPost(t, nestedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(1*time.Minute), nil, nil)
	missingDeepTargetID := uuid.New()
	_, err := fx.appDB.Pool().Exec(ctx, `
		INSERT INTO posts (
			id, author_id, status, caption,
			visibility, is_hidden, original_author_id,
			created_at, updated_at, deleted_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, NULL)
	`, missingDeepTargetID, nestedAuthorID, string(entity.StatusActive), "deep target leaf", string(entity.VisibilityPublic), false, nil, base.Add(1*time.Minute))
	require.NoError(t, err)
	targetWithNestedShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"post","targetId":"%s","preview":{"title":"deep target","imageUrl":"https://cdn.example.test/deep-target.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		missingDeepTargetID,
	))
	targetWithNestedID := fx.seedPost(t, nestedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(2*time.Minute), targetWithNestedShareRef, nil)

	primaryWithoutNestedShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"post","targetId":"%s","preview":{"title":"shallow primary","imageUrl":"https://cdn.example.test/shallow-primary.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		targetWithoutNestedID,
	))
	primaryWithNestedShareRef := json.RawMessage(fmt.Sprintf(
		`{"targetType":"post","targetId":"%s","preview":{"title":"deep primary","imageUrl":"https://cdn.example.test/deep-primary.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}`,
		targetWithNestedID,
	))

	primaryWithoutNestedID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(3*time.Minute), primaryWithoutNestedShareRef, nil)
	primaryWithNestedID := fx.seedPost(t, primaryAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, base.Add(4*time.Minute), primaryWithNestedShareRef, nil)

	shallowOccurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), primaryWithoutNestedID),
	}
	deepOccurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), primaryWithNestedID),
	}

	fx.tracer.reset()
	shallowProjections, err := fx.resolve(ctx, viewerID, shallowOccurrences)
	require.NoError(t, err)
	shallowCount := fx.tracer.value()
	require.Len(t, shallowProjections, len(shallowOccurrences))
	for _, proj := range shallowProjections {
		payload := requireLivePostProjection(t, proj)
		requireNestedResourceIndicator(t, payload.NestedResource, chatEntity.ResourceOccurrenceResourceTypePost, targetWithoutNestedID)
	}

	fx.tracer.reset()
	deepProjections, err := fx.resolve(ctx, viewerID, deepOccurrences)
	require.NoError(t, err)
	deepCount := fx.tracer.value()
	require.Len(t, deepProjections, len(deepOccurrences))
	for _, proj := range deepProjections {
		payload := requireLivePostProjection(t, proj)
		requireNestedResourceIndicator(t, payload.NestedResource, chatEntity.ResourceOccurrenceResourceTypePost, targetWithNestedID)
	}

	// The canonical engine resolves the nested target's OWN visibility through
	// the same batched authorities as the outer resource: one nested source
	// load plus the two relationship batches (block, follow). That cost is
	// CONSTANT — it never scales with the number of messages that share the
	// resource — so the deep pass is bounded by the shallow pass plus those
	// three batches. (Exact absolute counts are deliberately not pinned: the
	// query shape is now shared by all four resource types, which is the point
	// of the convergence.)
	require.GreaterOrEqual(t, deepCount, shallowCount)
	require.LessOrEqual(t, deepCount, shallowCount+3)
	t.Logf("query counts: shallow=%d deep=%d", shallowCount, deepCount)
}

// The Chat Content projection reads persisted `post_media.media_url`
// references. Those references are STORAGE references, so every media entry on
// the live payload must be projected through the canonical mediaresolve
// authority — and the persisted reference must never surface. `Kind` is the
// transported persisted `post_media.media_type`, the mobile render authority.
//
// The fixture seeds storage references (not absolute URLs) on purpose: under a
// configured resolver an absolute URL resolves to itself, so an absolute-URL
// fixture would stay green even if the resolver silently stopped resolving.
func TestPostProjectionResolver_MediaOrderAndEmptyMedia(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()
	configurePostMediaResolver(t)

	viewerID := fx.seedUser(t, "active", nil, "viewer", nil)
	authorID := fx.seedUser(t, "active", nil, "media_author", nil)

	orderedCaption := "ordered media"
	orderedCreatedAt := time.Date(2026, time.August, 8, 11, 0, 0, 0, time.UTC)
	orderedPostID := fx.seedPost(t, authorID, entity.VisibilityPublic, entity.StatusActive, false, nil, &orderedCaption, orderedCreatedAt, nil, nil)

	// Persisted storage references, exactly as the Content upload path writes
	// them. Position 4 is blank: it cannot resolve to a readable URL, so it must
	// not surface as a media entry.
	const (
		imageFirstReference  = "images/1749600000011_media-first.jpg"
		imageSecondReference = "images/1749600000012_media-second.jpg"
		videoReference       = "images/1749600000013_media-video.mp4"
		blankReference       = "   "
	)
	fx.seedMedia(t, orderedPostID, 3, videoReference, "video")
	fx.seedMedia(t, orderedPostID, 1, imageFirstReference, "image")
	fx.seedMedia(t, orderedPostID, 2, imageSecondReference, "image")
	fx.seedMedia(t, orderedPostID, 4, blankReference, "image")

	emptyPostID := fx.seedPost(t, authorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, orderedCreatedAt.Add(1*time.Minute), nil, nil)

	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), orderedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), emptyPostID),
	}

	projections, err := fx.resolve(ctx, viewerID, occurrences)
	require.NoError(t, err)
	require.Len(t, projections, len(occurrences))

	for _, proj := range projections {
		payload := requireLivePostProjection(t, proj)
		switch proj.ResourceID {
		case orderedPostID:
			require.Len(t, payload.Media, 3, "the unresolvable blank reference must be dropped")

			require.Equal(t, testPostMediaCDNBase+"/"+imageFirstReference, payload.Media[0].URL)
			require.Equal(t, testPostMediaCDNBase+"/"+imageSecondReference, payload.Media[1].URL)
			require.Equal(t, testPostMediaCDNBase+"/"+videoReference, payload.Media[2].URL)

			require.NotNil(t, payload.Media[0].Kind)
			require.Equal(t, "image", *payload.Media[0].Kind)
			require.NotNil(t, payload.Media[1].Kind)
			require.Equal(t, "image", *payload.Media[1].Kind)
			require.NotNil(t, payload.Media[2].Kind)
			require.Equal(t, "video", *payload.Media[2].Kind,
				"Kind must transport the persisted post_media.media_type")

			// NEGATIVE: no persisted storage reference may surface as a read URL.
			for _, persistedReference := range []string{imageFirstReference, imageSecondReference, videoReference} {
				for _, media := range payload.Media {
					require.NotEqual(t, persistedReference, media.URL,
						"the persisted content media reference must never be emitted raw")
				}
			}
		case emptyPostID:
			require.NotNil(t, payload.Media)
			require.Empty(t, payload.Media)
		default:
			t.Fatalf("unexpected projection identity %s", proj.ResourceID)
		}
	}
}

func TestPostProjectionResolver_DedupesRepeatedPostAcrossMessages(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerID := fx.seedUser(t, "active", nil, "viewer", nil)
	authorID := fx.seedUser(t, "active", nil, "dedupe_author", nil)
	postID := fx.seedPost(t, authorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)

	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), postID),
		uuid.New(): newPostOccurrence(uuid.New(), postID),
		uuid.New(): newPostOccurrence(uuid.New(), postID),
	}

	projections, err := fx.resolve(ctx, viewerID, occurrences)
	require.NoError(t, err)
	require.Len(t, projections, len(occurrences))

	for _, proj := range projections {
		payload := requireLivePostProjection(t, proj)
		require.Equal(t, postID, proj.ResourceID)
		require.Equal(t, "dedupe_author", payload.Author.Username)
	}
}

func TestPostProjectionResolver_MixedBatch_NoCrossLeakage(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerID := fx.seedUser(t, "active", nil, "viewer", nil)
	publicAuthorID := fx.seedUser(t, "active", nil, "public", nil)
	followedAuthorID := fx.seedUser(t, "active", nil, "followed", nil)
	fx.seedFollow(t, viewerID, followedAuthorID)
	privateAuthorID := fx.seedUser(t, "active", nil, "private", nil)
	hiddenAuthorID := fx.seedUser(t, "active", nil, "hidden", nil)
	blockedAuthorID := fx.seedUser(t, "active", nil, "blocked", nil)
	fx.seedBlock(t, viewerID, blockedAuthorID)

	publicPostID := fx.seedPost(t, publicAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
	followedPostID := fx.seedPost(t, followedAuthorID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, nil, time.Now().UTC().Add(1*time.Minute), nil, nil)
	privatePostID := fx.seedPost(t, privateAuthorID, entity.VisibilityPrivate, entity.StatusActive, false, nil, nil, time.Now().UTC().Add(2*time.Minute), nil, nil)
	hiddenPostID := fx.seedPost(t, hiddenAuthorID, entity.VisibilityPublic, entity.StatusActive, true, nil, nil, time.Now().UTC().Add(3*time.Minute), nil, nil)
	blockedPostID := fx.seedPost(t, blockedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC().Add(4*time.Minute), nil, nil)

	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), publicPostID),
		uuid.New(): newPostOccurrence(uuid.New(), followedPostID),
		uuid.New(): newPostOccurrence(uuid.New(), privatePostID),
		uuid.New(): newPostOccurrence(uuid.New(), hiddenPostID),
		uuid.New(): newPostOccurrence(uuid.New(), blockedPostID),
	}

	projections, err := fx.resolve(ctx, viewerID, occurrences)
	require.NoError(t, err)
	require.Len(t, projections, len(occurrences))

	for msgID, proj := range projections {
		sourceID := occurrences[msgID].SourceID()
		switch sourceID {
		case publicPostID:
			requireLivePostProjection(t, proj)
		case followedPostID:
			requireLivePostProjection(t, proj)
		case privatePostID, hiddenPostID, blockedPostID:
			requireTombstonePostProjection(t, proj)
		default:
			t.Fatalf("unexpected content %s", proj.ResourceID)
		}
	}
}

func TestPostProjectionResolver_QueryCount_BoundedByDistinctPosts(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerID := fx.seedUser(t, "active", nil, "viewer", nil)
	sharedAuthorID := fx.seedUser(t, "active", nil, "shared", nil)
	sharedPostID := fx.seedPost(t, sharedAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)

	one := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), sharedPostID),
	}

	twentySame := make(map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence, 20)
	for i := 0; i < 20; i++ {
		twentySame[uuid.New()] = newPostOccurrence(uuid.New(), sharedPostID)
	}

	twentyDistinct := make(map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence, 20)
	for i := 0; i < 20; i++ {
		authorID := fx.seedUser(t, "active", nil, fmt.Sprintf("author-%02d", i), nil)
		postID := fx.seedPost(t, authorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC().Add(time.Duration(i)*time.Minute), nil, nil)
		twentyDistinct[uuid.New()] = newPostOccurrence(uuid.New(), postID)
	}

	twentyFollowersOnly := make(map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence, 20)
	for i := 0; i < 20; i++ {
		authorID := fx.seedUser(t, "active", nil, fmt.Sprintf("followers-%02d", i), nil)
		fx.seedFollow(t, viewerID, authorID)
		postID := fx.seedPost(t, authorID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, nil, time.Now().UTC().Add(time.Duration(i+100)*time.Minute), nil, nil)
		twentyFollowersOnly[uuid.New()] = newPostOccurrence(uuid.New(), postID)
	}

	mixed := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), sharedPostID),
	}
	for i := 0; i < 4; i++ {
		authorID := fx.seedUser(t, "active", nil, fmt.Sprintf("mixed-%02d", i), nil)
		visibility := entity.VisibilityPublic
		if i%2 == 0 {
			visibility = entity.VisibilityFollowersOnly
			fx.seedFollow(t, viewerID, authorID)
		}
		postID := fx.seedPost(t, authorID, visibility, entity.StatusActive, false, nil, nil, time.Now().UTC().Add(time.Duration(i+200)*time.Minute), nil, nil)
		mixed[uuid.New()] = newPostOccurrence(uuid.New(), postID)
	}

	fx.tracer.reset()
	_, err := fx.resolve(ctx, viewerID, one)
	require.NoError(t, err)
	countOne := fx.tracer.value()

	fx.tracer.reset()
	_, err = fx.resolve(ctx, viewerID, twentySame)
	require.NoError(t, err)
	countSame := fx.tracer.value()

	fx.tracer.reset()
	_, err = fx.resolve(ctx, viewerID, twentyDistinct)
	require.NoError(t, err)
	countDistinct := fx.tracer.value()

	fx.tracer.reset()
	_, err = fx.resolve(ctx, viewerID, twentyFollowersOnly)
	require.NoError(t, err)
	countFollowers := fx.tracer.value()

	fx.tracer.reset()
	_, err = fx.resolve(ctx, viewerID, mixed)
	require.NoError(t, err)
	countMixed := fx.tracer.value()

	t.Logf("query counts: one=%d same=%d distinct=%d followers_only=%d mixed=%d", countOne, countSame, countDistinct, countFollowers, countMixed)
	require.Equal(t, countOne, countSame)
	require.Equal(t, countOne, countDistinct)
	require.Equal(t, countFollowers, countMixed)
	require.GreaterOrEqual(t, countFollowers, countOne)
}

type contentProjectionFailingDB struct {
	base        *db.DB
	failOnQuery int
	err         error
}

func (d *contentProjectionFailingDB) WithTx(ctx context.Context, fn func(db.Tx) error) error {
	return d.base.WithTx(ctx, func(tx db.Tx) error {
		return fn(&contentProjectionFailingTx{
			Tx:          tx,
			failOnQuery: d.failOnQuery,
			err:         d.err,
		})
	})
}

type contentProjectionFailingTx struct {
	db.Tx
	failOnQuery int
	queryCount  int
	err         error
}

func (t *contentProjectionFailingTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	t.queryCount++
	if t.queryCount == t.failOnQuery {
		return nil, t.err
	}
	return t.Tx.Query(ctx, sql, args...)
}

var _ chatProjectionDB = (*contentProjectionFailingDB)(nil)

func TestPostProjectionResolver_QueryFailures_Propagate(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerID := fx.seedUser(t, "active", nil, "viewer", nil)
	targetAuthorID := fx.seedUser(t, "active", nil, "target", nil)
	followedAuthorID := fx.seedUser(t, "active", nil, "followed", nil)
	fx.seedFollow(t, viewerID, followedAuthorID)
	targetPostID := fx.seedPost(t, targetAuthorID, entity.VisibilityPublic, entity.StatusActive, false, nil, nil, time.Now().UTC(), nil, nil)
	followedPostID := fx.seedPost(t, followedAuthorID, entity.VisibilityFollowersOnly, entity.StatusActive, false, nil, nil, time.Now().UTC().Add(1*time.Minute), nil, nil)

	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), targetPostID),
		uuid.New(): newPostOccurrence(uuid.New(), followedPostID),
	}

	t.Run("content source query failure", func(t *testing.T) {
		wantErr := errors.New("source query boom")
		resolver := newChatResourceProjectionAdapter(&contentProjectionFailingDB{
			base:        fx.appDB,
			failOnQuery: 1,
			err:         wantErr,
		})

		projections, err := resolver.ResolveResourceProjections(ctx, viewerID, nil, occurrences)
		require.Error(t, err)
		require.Nil(t, projections)
		assert.Contains(t, err.Error(), "content: load content targets failed")
		require.ErrorIs(t, err, wantErr)
	})

	t.Run("block query failure", func(t *testing.T) {
		wantErr := errors.New("block query boom")
		resolver := newChatResourceProjectionAdapter(&contentProjectionFailingDB{
			base:        fx.appDB,
			failOnQuery: 2,
			err:         wantErr,
		})

		projections, err := resolver.ResolveResourceProjections(ctx, viewerID, nil, occurrences)
		require.Error(t, err)
		require.Nil(t, projections)
		assert.Contains(t, err.Error(), "content: content block batch failed")
		require.ErrorIs(t, err, wantErr)
	})

	// NOTE: there is no separate "author" batch any more. The canonical engine
	// hydrates the author identity (username/avatar/account_status/deleted_at)
	// in the SAME batch as the content row — one query, not two. A failure in
	// that batch is therefore the source-batch failure asserted above.
	t.Run("follow query failure", func(t *testing.T) {
		wantErr := errors.New("follow query boom")
		resolver := newChatResourceProjectionAdapter(&contentProjectionFailingDB{
			base:        fx.appDB,
			failOnQuery: 3,
			err:         wantErr,
		})

		projections, err := resolver.ResolveResourceProjections(ctx, viewerID, nil, occurrences)
		require.Error(t, err)
		require.Nil(t, projections)
		assert.Contains(t, err.Error(), "content: follow batch failed")
		require.ErrorIs(t, err, wantErr)
	})
}

// A missing source row is NOT an integrity error on a projection surface: the
// canonical engine answers TOMBSTONE so one dead reference cannot break the
// whole page (chat message list, feed page, comment thread). Identity survives
// in the tombstone for dedup/audit. This re-baselines the former
// `..._IsIntegrityError` expectation, which encoded the deleted chat resolver's
// hard-failure behaviour.
func TestPostProjectionResolver_MissingSourceRow_IsTombstone(t *testing.T) {
	fx := newPostProjectionFixture(t)
	ctx := context.Background()

	viewerID := fx.seedUser(t, "active", nil, "viewer", nil)
	missingPostID := uuid.New()
	occurrences := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		uuid.New(): newPostOccurrence(uuid.New(), missingPostID),
	}

	projections, err := fx.resolve(ctx, viewerID, occurrences)
	require.NoError(t, err)
	require.Len(t, projections, len(occurrences))
	for _, proj := range projections {
		require.Equal(t, chatApp.ProjectionStateTombstone, proj.State)
		require.Equal(t, missingPostID, proj.ResourceID)
		require.Nil(t, proj.Post)
	}
}
