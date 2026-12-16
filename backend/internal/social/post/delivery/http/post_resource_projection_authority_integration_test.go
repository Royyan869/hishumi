//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type postHTTPResponseEnvelope struct {
	Success   bool           `json:"success"`
	Data      map[string]any `json:"data"`
	Timestamp string         `json:"timestamp"`
}

func TestPostResourceProjectionAuthority_GetPostMatrix(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	gin.SetMode(gin.TestMode)

	t.Run("ordinary content no projection green", func(t *testing.T) {
		authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		postID := createOrdinaryPostRow(t, ctx, tdb, handler, authorID, "plain content")

		data := getPostData(t, handler, viewerContext{userID: authorID}, postID)
		if _, ok := data["resource_projection"]; ok {
			t.Fatal("resource_projection must be omitted for ordinary content without canonical occurrence")
		}
		if _, ok := data["share_reference"]; ok {
			t.Fatal("share_reference must be omitted for ordinary content without legacy snapshot")
		}
	})

	t.Run("profile live canonical wins over legacy blob", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "profile share", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
			ResourceID:   targetID,
		})
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionLive(t, data, postentity.PostResourceOccurrenceResourceTypeProfile, targetID)
		if _, ok := data["share_reference"]; ok {
			t.Fatal("share_reference must be omitted when canonical resource_projection is present")
		}
	})

	t.Run("profile tombstone beats legacy blob", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "profile tombstone", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
			ResourceID:   targetID,
		})
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
				VALUES ($1, $2, NOW())
			`, viewerID, targetID)
			return err
		}))
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeProfile, targetID)
		assertNoLegacyLeak(t, data, "attractive legacy profile", "https://example.com/legacy-profile-leak.jpg")
	})

	t.Run("content live canonical wins over legacy blob", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetAuthorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetPostID := createOrdinaryPostRow(t, ctx, tdb, handler, targetAuthorID, "target content")
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "content share", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypePost,
			ResourceID:   targetPostID,
		})
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionLive(t, data, postentity.PostResourceOccurrenceResourceTypePost, targetPostID)
		if _, ok := data["share_reference"]; ok {
			t.Fatal("share_reference must be omitted when canonical resource_projection is present")
		}
	})

	t.Run("content tombstone beats legacy blob", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetAuthorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetPostID := createOrdinaryPostRow(t, ctx, tdb, handler, targetAuthorID, "blocked target content")
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "content tombstone", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypePost,
			ResourceID:   targetPostID,
		})
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
				VALUES ($1, $2, NOW())
			`, viewerID, targetAuthorID)
			return err
		}))
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypePost, targetPostID)
		assertNoLegacyLeak(t, data, "content leak title", "https://example.com/content-leak.jpg")
	})

	t.Run("fixed price sale live canonical wins over legacy blob", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		saleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "fps share", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeForSale,
			ResourceID:   saleID,
		})
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionLive(t, data, postentity.PostResourceOccurrenceResourceTypeForSale, saleID)
	})

	t.Run("historical private for-sale reference tombstones for public post viewer", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		recipientID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		saleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)
		titleMarker := "PRIVATE_POST_TITLE_" + uuid.NewString()
		imageMarker := "https://private.invalid/" + uuid.NewString() + ".jpg"
		require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, saleID, recipientID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `UPDATE products p SET title=$2, media_urls=$3 FROM for_sales fs WHERE fs.id=$1 AND p.id=fs.product_id`, saleID, titleMarker, `["`+imageMarker+`"]`)
			return err
		}))

		// Simulate a historical public-post reference that predates the write gate.
		postID := createOrdinaryPostRow(t, ctx, tdb, handler, sellerID, "historical private commerce ref")
		require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO post_resource_occurrences (
					post_id, actor_id, operation, profile_source_id, post_source_id,
					for_sale_source_id, auction_source_id, created_at
				) VALUES ($1, $2, 'direct_commerce_insert_post', NULL, NULL, $3, NULL, NOW())
			`, postID, sellerID, saleID)
			return err
		}))

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeForSale, saleID)
		assertNoLegacyLeak(t, data, titleMarker, imageMarker)
		raw, err := json.Marshal(data)
		require.NoError(t, err)
		require.NotContains(t, string(raw), "250000", "private price must not appear in the post projection")
	})

	t.Run("fixed price sale tombstone beats legacy blob when seller is blocked", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		saleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "fps tombstone", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeForSale,
			ResourceID:   saleID,
		})
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
				VALUES ($1, $2, NOW())
			`, viewerID, sellerID)
			return err
		}))
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeForSale, saleID)
		assertNoLegacyLeak(t, data, "legacy fps leak", "https://example.com/legacy-fps-leak.jpg")
	})

	t.Run("fixed price sale tombstones when seller lifecycle is not active", func(t *testing.T) {
		// CANONICAL: commerceshared.EvaluateForSaleViewAccess gates the seller
		// lifecycle (suspended/deleted seller → not viewable). Chat projection
		// already answers TOMBSTONE here; content projection must answer the
		// same way — one authority, one answer.
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "suspended")
		saleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "fps suspended seller", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeForSale,
			ResourceID:   saleID,
		})

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeForSale, saleID)
	})

	t.Run("fixed price sale live payload carries public lifecycle vocabulary only", func(t *testing.T) {
		// CANONICAL: the projection wire only ever carries
		// ForSaleStatus.PublicLifecycle() — {active, sold, unavailable}. The raw
		// internal enum (withdrawn/…) must never cross the content wire, and
		// a withdrawn-but-public listing stays LIVE exactly like chat shows it.
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		saleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "fps withdrawn vocabulary", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeForSale,
			ResourceID:   saleID,
		})
		// The producer only accepts live listings for a share, so the stale-share
		// path is reproduced faithfully: share while active, then withdraw.
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE for_sales SET status = 'withdrawn' WHERE id = $1`, saleID)
			return err
		}))

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionLive(t, data, postentity.PostResourceOccurrenceResourceTypeForSale, saleID)
		payload := mustMap(t, mustMap(t, data, "resource_projection"), "for_sale")
		status := mustString(t, payload, "status")
		if status != "unavailable" {
			t.Fatalf("for_sale status = %q; want public lifecycle %q (raw internal enum must not cross the wire)", status, "unavailable")
		}
	})

	t.Run("auction tombstones when seller lifecycle is not active", func(t *testing.T) {
		// Same canonical authority as the fixed-price case above: auction view
		// access also fails closed on a suspended seller.
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "suspended")
		auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, sellerID)
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "auction suspended seller", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeAuction,
			ResourceID:   auctionID,
		})

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeAuction, auctionID)
	})

	t.Run("fixed price sale missing source tombstones despite legacy blob", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		postID, missingSaleID := createPostWithMissingForSaleOccurrence(t, ctx, tdb, handler, viewerID, "fps missing source")
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeForSale, missingSaleID)
		assertNoLegacyLeak(t, data, "legacy fps missing source", "https://example.com/legacy-fps-missing.jpg")
	})

	t.Run("auction live canonical wins over legacy blob", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, sellerID)
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "auction share", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeAuction,
			ResourceID:   auctionID,
		})
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionLive(t, data, postentity.PostResourceOccurrenceResourceTypeAuction, auctionID)
	})

	t.Run("auction tombstone beats legacy blob when seller is blocked", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, sellerID)
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "auction tombstone", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeAuction,
			ResourceID:   auctionID,
		})
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
				VALUES ($1, $2, NOW())
			`, viewerID, sellerID)
			return err
		}))
		assertLegacyShareReferenceColumnAbsent(t, ctx, tdb.Pool())

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeAuction, auctionID)
		assertNoLegacyLeak(t, data, "legacy auction leak", "https://example.com/legacy-auction-leak.jpg")
	})

	t.Run("viewer-blocked profile tombstones canonically", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "blocked profile", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
			ResourceID:   targetID,
		})
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
				VALUES ($1, $2, NOW())
			`, viewerID, targetID)
			return err
		}))

		data := getPostData(t, handler, viewerContext{userID: viewerID}, postID)
		assertProjectionTombstone(t, data, postentity.PostResourceOccurrenceResourceTypeProfile, targetID)
	})
}

func TestPostResourceProjectionAuthority_Depth1NestedResource(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	outerAuthorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	innerAuthorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	deepTargetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	deepPostID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, innerAuthorID, "deep content", &postentity.PostResourceOccurrenceIdentity{
		Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
		ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
		ResourceID:   deepTargetID,
	})
	innerPostID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, outerAuthorID, "inner content", &postentity.PostResourceOccurrenceIdentity{
		Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
		ResourceType: postentity.PostResourceOccurrenceResourceTypePost,
		ResourceID:   deepPostID,
	})
	outerPostID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "outer content", &postentity.PostResourceOccurrenceIdentity{
		Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
		ResourceType: postentity.PostResourceOccurrenceResourceTypePost,
		ResourceID:   innerPostID,
	})

	data := getPostData(t, handler, viewerContext{userID: viewerID}, outerPostID)
	proj := mustMap(t, data, "resource_projection")
	if got := mustString(t, proj, "state"); got != "LIVE" {
		t.Fatalf("outer projection state = %q; want LIVE", got)
	}
	if got := mustString(t, proj, "resource_type"); got != string(postentity.PostResourceOccurrenceResourceTypePost) {
		t.Fatalf("outer projection resource_type = %q; want content", got)
	}
	if got := mustString(t, proj, "resource_id"); got != innerPostID.String() {
		t.Fatalf("outer projection resource_id = %q; want %s", got, innerPostID.String())
	}
	payload := mustMap(t, proj, "post")
	nested := mustMap(t, payload, "nested_resource")
	if got := mustString(t, nested, "resource_type"); got != string(postentity.PostResourceOccurrenceResourceTypePost) {
		t.Fatalf("nested resource_type = %q; want content", got)
	}
	if got := mustString(t, nested, "resource_id"); got != deepPostID.String() {
		t.Fatalf("nested resource_id = %q; want %s", got, deepPostID.String())
	}
	if _, ok := nested["nested_resource"]; ok {
		t.Fatal("nested_resource must not recurse beyond depth 1")
	}
}

func TestPostResourceProjectionAuthority_CreateAndUpdateResponses(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	gin.SetMode(gin.TestMode)

	t.Run("create response emits canonical resource_projection", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

		body := `{
			"caption":"create canonical response",
			"target_type":"profile",
			"target_id":"` + targetID.String() + `"
		}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/shares", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		c.Set("user_id", viewerID)
		handler.ShareToFeed(c)
		require.Equal(t, http.StatusCreated, w.Code)

		data := decodePostEnvelope(t, w.Body.Bytes()).Data
		assertProjectionLive(t, data, postentity.PostResourceOccurrenceResourceTypeProfile, targetID)
		if _, ok := data["share_reference"]; ok {
			t.Fatal("create response must not emit share_reference when canonical resource_projection exists")
		}
	})

	t.Run("update preserves canonical projection and occurrence", func(t *testing.T) {
		viewerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		targetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
		postID := createCanonicalPostWithOccurrence(t, ctx, tdb, handler, viewerID, "update target", &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
			ResourceID:   targetID,
		})

		body := `{"caption":"updated caption"}`
		w := invokePostRequest(t, handler, http.MethodPut, "/api/v1/posts/"+postID.String(), body, viewerID, "update-canonical-resource-projection")
		require.Equal(t, http.StatusOK, w.Code)

		data := decodePostEnvelope(t, w.Body.Bytes()).Data
		assertProjectionLive(t, data, postentity.PostResourceOccurrenceResourceTypeProfile, targetID)
		if _, ok := data["share_reference"]; ok {
			t.Fatal("update response must not reconstruct legacy share_reference when canonical projection exists")
		}

		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			occ, err := repository.NewPostRepository().GetResourceOccurrenceByPostID(ctx, tx, postID)
			if err != nil {
				return err
			}
			if occ.SourceID() != targetID {
				t.Fatalf("occurrence source = %s; want %s", occ.SourceID(), targetID)
			}
			return nil
		}))
	})
}

func createOrdinaryPostRow(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	handler *PostHandler,
	authorID uuid.UUID,
	caption string,
) uuid.UUID {
	t.Helper()

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			authorID,
			uuid.NewString(),
			caption,
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			nil,
			nil,
			nil,
			nil)
		if err != nil {
			return err
		}
		postID = post.ID
		return nil
	}))
	return postID
}

func createCanonicalPostWithOccurrence(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	handler *PostHandler,
	authorID uuid.UUID,
	caption string,
	occurrence *postentity.PostResourceOccurrenceIdentity,
) uuid.UUID {
	t.Helper()

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, err := handler.postService.CreatePostWithResourceOccurrence(
			ctx,
			tx,
			authorID,
			caption,
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			occurrence,
			nil,
			nil,
		)
		if err != nil {
			return err
		}
		postID = post.ID
		return nil
	}))
	return postID
}

func createPostWithMissingForSaleOccurrence(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	handler *PostHandler,
	authorID uuid.UUID,
	caption string,
) (uuid.UUID, uuid.UUID) {
	t.Helper()

	var postID uuid.UUID
	missingSaleID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			authorID,
			uuid.NewString(),
			caption,
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			nil,
			nil,
			nil,
			nil)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO post_resource_occurrences (
				post_id, actor_id, operation,
				profile_source_id, post_source_id,
				for_sale_source_id, auction_source_id, created_at
			)
			VALUES ($1, $2, 'share_to_feed', NULL, NULL, $3, NULL, NOW())
		`, post.ID, authorID, missingSaleID)
		if err != nil {
			return err
		}
		postID = post.ID
		return nil
	}))
	return postID, missingSaleID
}

// assertLegacyShareReferenceColumnAbsent guards the canonical-read contract: the
// legacy `posts.share_reference` preview blob must not exist, so every legacy
// projection assertion in this suite is verified against a schema that cannot
// carry a legacy blob. Content preview blobs are never constructed server-side
// (no Content share-reference constructor exists) — the canonical Content read
// authority is the viewer-aware resource projection.
func assertLegacyShareReferenceColumnAbsent(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	var shareRefExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM information_schema.columns
			WHERE table_schema = 'public'
			  AND table_name = 'posts'
			  AND column_name = 'share_reference'
		)
	`).Scan(&shareRefExists))
	require.False(t, shareRefExists, "posts.share_reference must remain absent")
}

func seedVisibilityHTTPAuction(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	sellerID uuid.UUID,
) uuid.UUID {
	t.Helper()

	productID := uuid.New()
	auctionID := uuid.New()

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time)
		VALUES ($1, $2, $3, $4, $5, $6, 'unknown', $7)
	`, productID, sellerID, "Lelang", "Lelang untuk update", `[]`, "kohaku", "1_3_days")
	require.NoError(t, err)

	_, err = pool.Pool().Exec(ctx, `
		INSERT INTO auctions (
			id, seller_id, product_id,
			start_price, bid_increment, start_at, end_at, status, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '23 hours', 'active', NOW(), NOW())
	`, auctionID, sellerID, productID, int64(250000), int64(50000))
	require.NoError(t, err)

	return auctionID
}

func getPostData(t *testing.T, handler *PostHandler, vc viewerContext, postID uuid.UUID) map[string]any {
	t.Helper()

	body := invokePostRequest(t, handler, http.MethodGet, "/api/v1/posts/"+postID.String(), "", vc.userID, "")
	if body.Code != http.StatusOK {
		t.Fatalf("get content failed: status=%d body=%s", body.Code, body.Body.String())
	}
	return decodePostEnvelope(t, body.Body.Bytes()).Data
}

func invokePostRequest(
	t *testing.T,
	handler *PostHandler,
	method, path, body string,
	userID uuid.UUID,
	idempotencyKey string,
) *httptest.ResponseRecorder {
	t.Helper()

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	c.Request = req
	if postID := pathPostID(path); postID != nil {
		c.Params = gin.Params{{Key: "id", Value: postID.String()}}
	}
	if userID != uuid.Nil {
		c.Set("user_id", userID)
	}

	switch method {
	case http.MethodGet:
		handler.GetPost(c)
	case http.MethodPost:
		handler.CreatePost(c)
	case http.MethodPut:
		handler.UpdatePost(c)
	default:
		t.Fatalf("unsupported method %s", method)
	}
	return w
}

func pathPostID(path string) *uuid.UUID {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 {
		return nil
	}
	raw := parts[len(parts)-1]
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil
	}
	return &id
}

func decodePostEnvelope(t *testing.T, raw []byte) postHTTPResponseEnvelope {
	t.Helper()

	var envelope postHTTPResponseEnvelope
	require.NoError(t, json.Unmarshal(raw, &envelope))
	return envelope
}

func mustMap(t *testing.T, raw map[string]any, key string) map[string]any {
	t.Helper()

	value, ok := raw[key]
	if !ok {
		t.Fatalf("missing %q", key)
	}
	m, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%q is %T; want map[string]any", key, value)
	}
	return m
}

func mustString(t *testing.T, raw map[string]any, key string) string {
	t.Helper()

	value, ok := raw[key]
	if !ok {
		t.Fatalf("missing %q", key)
	}
	s, ok := value.(string)
	if !ok {
		t.Fatalf("%q is %T; want string", key, value)
	}
	return s
}

func assertProjectionLive(t *testing.T, data map[string]any, wantType postentity.PostResourceOccurrenceResourceType, wantID uuid.UUID) {
	t.Helper()

	proj := mustMap(t, data, "resource_projection")
	if got := mustString(t, proj, "state"); got != "LIVE" {
		t.Fatalf("resource_projection.state = %q; want LIVE", got)
	}
	if got := mustString(t, proj, "resource_type"); got != string(wantType) {
		t.Fatalf("resource_projection.resource_type = %q; want %q", got, wantType)
	}
	if got := mustString(t, proj, "resource_id"); got != wantID.String() {
		t.Fatalf("resource_projection.resource_id = %q; want %s", got, wantID.String())
	}
	if _, ok := data["share_reference"]; ok {
		t.Fatal("share_reference must be omitted when canonical resource_projection is present")
	}
}

func assertProjectionTombstone(t *testing.T, data map[string]any, wantType postentity.PostResourceOccurrenceResourceType, wantID uuid.UUID) {
	t.Helper()

	proj := mustMap(t, data, "resource_projection")
	if got := mustString(t, proj, "state"); got != "TOMBSTONE" {
		t.Fatalf("resource_projection.state = %q; want TOMBSTONE", got)
	}
	if got := mustString(t, proj, "resource_type"); got != string(wantType) {
		t.Fatalf("resource_projection.resource_type = %q; want %q", got, wantType)
	}
	if got := mustString(t, proj, "resource_id"); got != wantID.String() {
		t.Fatalf("resource_projection.resource_id = %q; want %s", got, wantID.String())
	}
	if _, ok := proj["profile"]; ok {
		t.Fatal("tombstone projection must not carry profile payload")
	}
	if _, ok := proj["post"]; ok {
		t.Fatal("tombstone projection must not carry content payload")
	}
	if _, ok := proj["for_sale"]; ok {
		t.Fatal("tombstone projection must not carry for_sale payload")
	}
	if _, ok := proj["auction"]; ok {
		t.Fatal("tombstone projection must not carry auction payload")
	}
	if _, ok := data["share_reference"]; ok {
		t.Fatal("share_reference must be omitted when canonical tombstone projection is present")
	}
}

func assertNoLegacyLeak(t *testing.T, data map[string]any, legacyTitle, legacyURL string) {
	t.Helper()

	raw, err := json.Marshal(data)
	require.NoError(t, err)
	body := string(raw)
	if strings.Contains(body, legacyTitle) {
		t.Fatalf("response leaked legacy title %q", legacyTitle)
	}
	if strings.Contains(body, legacyURL) {
		t.Fatalf("response leaked legacy URL %q", legacyURL)
	}
}

type viewerContext struct {
	userID uuid.UUID
}
