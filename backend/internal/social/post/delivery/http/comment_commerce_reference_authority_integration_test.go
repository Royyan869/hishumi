//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// seedCommentSellerAuthority makes userID satisfy the canonical
// auth.RoleChecker.HasActiveSellerCapability predicate:
// operational account (created by seedCommentListHTTPUser) + seller profile +
// active in-window subscription.
func seedCommentSellerAuthority(t *testing.T, ctx context.Context, appDB *db.DB, userID uuid.UUID) {
	t.Helper()

	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_profiles (id, user_id, store_name, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
		`, uuid.New(), userID, "Comment Seller"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO seller_subscriptions
				(id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
			VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '365 days', 365, 0, 'IDR', $3, NOW(), NOW())
		`, uuid.New(), userID, uuid.New())
		return err
	})
	require.NoError(t, err)
}

func newCommentCommerceRefRouter(handler *CommentHandler, userID uuid.UUID) *gin.Engine {
	router := gin.New()
	router.POST("/posts/:id/comments/reference", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.CreateCommerceReferenceComment(c)
	})
	return router
}

func performCreateCommerceReference(
	t *testing.T,
	router *gin.Engine,
	postID uuid.UUID,
	payload map[string]any,
	key string,
) *httptest.ResponseRecorder {
	t.Helper()

	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID.String()+"/comments/reference", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func countCommerceReferenceRows(t *testing.T, ctx context.Context, appDB *db.DB, postID uuid.UUID) int {
	t.Helper()

	var n int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM comment_commerce_references ccr
		JOIN comments c ON c.id = ccr.comment_id
		WHERE c.target_id = $1 AND c.target_type = 'post'
	`, postID).Scan(&n))
	return n
}

func countCommentMediaRows(t *testing.T, ctx context.Context, appDB *db.DB, postID uuid.UUID) int {
	t.Helper()

	var n int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM comment_media cm
		JOIN comments c ON c.id = cm.comment_id
		WHERE c.target_id = $1 AND c.target_type = 'post'
	`, postID).Scan(&n))
	return n
}

func TestCommentCommerceReference_OwnerSeller_ForSale_Created(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "auth-fps-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "auth-fps-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, seller, "active")

	router := newCommentCommerceRefRouter(handler, seller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "my own listing",
	}, "auth-fps-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommerceReferenceRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_OwnerSeller_Auction_ObjectOnly_Created(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "auth-auc-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "auth-auc-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, seller)

	router := newCommentCommerceRefRouter(handler, seller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "auction",
			"resource_id":   auctionID.String(),
		},
	}, "auth-auc-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommerceReferenceRows(t, ctx, appDB, postID))

	data := decodeWireCreateResponse(t, w)
	require.Equal(t, "commerce_reference", data["type"])
	ref := data["reference"].(map[string]any)
	require.Equal(t, "auction", ref["targetType"])
	require.Equal(t, auctionID.String(), ref["targetId"])
	proj := data["resource_projection"].(map[string]any)
	require.Equal(t, "auction", proj["resource_type"])
	require.Equal(t, auctionID.String(), proj["resource_id"])
}

func TestCommentCommerceReference_NonSeller_ForSale_Denied_NoRows(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "non-seller-fps-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "non-seller-fps-owner")
	seedCommentSellerAuthority(t, ctx, appDB, seller)
	nonSeller := seedCommentListHTTPUser(t, ctx, appDB, "non-seller-fps-caller")

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, seller, "active")

	router := newCommentCommerceRefRouter(handler, nonSeller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "not a seller",
	}, "non-seller-fps-key")

	require.Equal(t, http.StatusForbidden, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommerceReferenceRows(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommentMediaRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_NonSeller_Auction_Denied_NoRows(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "non-seller-auc-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "non-seller-auc-owner")
	seedCommentSellerAuthority(t, ctx, appDB, seller)
	nonSeller := seedCommentListHTTPUser(t, ctx, appDB, "non-seller-auc-caller")

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, seller)

	router := newCommentCommerceRefRouter(handler, nonSeller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "auction",
			"resource_id":   auctionID.String(),
		},
	}, "non-seller-auc-key")

	require.Equal(t, http.StatusForbidden, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommerceReferenceRows(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommentMediaRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_SellerCannotReferenceAnotherSellersForSale(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "x-fps-author")
	owner := seedCommentListHTTPUser(t, ctx, appDB, "x-fps-owner")
	caller := seedCommentListHTTPUser(t, ctx, appDB, "x-fps-caller")
	seedCommentSellerAuthority(t, ctx, appDB, owner)
	seedCommentSellerAuthority(t, ctx, appDB, caller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, owner, "active")

	router := newCommentCommerceRefRouter(handler, caller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "someone else's listing",
		"media": []map[string]any{{
			"storage_key": "images/content/other.jpg",
			"media_url":   "https://cdn.example.test/images/content/other.jpg",
			"media_type":  "image",
			"position":    0,
		}},
	}, "x-fps-key")

	require.Equal(t, http.StatusForbidden, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommerceReferenceRows(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommentMediaRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_SellerCannotReferenceAnotherSellersAuction(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "x-auc-author")
	owner := seedCommentListHTTPUser(t, ctx, appDB, "x-auc-owner")
	caller := seedCommentListHTTPUser(t, ctx, appDB, "x-auc-caller")
	seedCommentSellerAuthority(t, ctx, appDB, owner)
	seedCommentSellerAuthority(t, ctx, appDB, caller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, owner)

	router := newCommentCommerceRefRouter(handler, caller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "auction",
			"resource_id":   auctionID.String(),
		},
	}, "x-auc-key")

	require.Equal(t, http.StatusForbidden, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommerceReferenceRows(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommentMediaRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_OwnerSeller_NonDisplayableAuction_Rejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "ended-auc-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "ended-auc-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, seller)

	_, err := appDB.Pool().Exec(ctx, `UPDATE auctions SET status = 'ended' WHERE id = $1`, auctionID)
	require.NoError(t, err)

	router := newCommentCommerceRefRouter(handler, seller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "auction",
			"resource_id":   auctionID.String(),
		},
	}, "ended-auc-key")

	require.Equal(t, http.StatusBadRequest, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommerceReferenceRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_OwnerSeller_ForSale_ObjectOnly_Created(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "obj-fps-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "obj-fps-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, seller, "active")

	router := newCommentCommerceRefRouter(handler, seller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
	}, "obj-fps-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommerceReferenceRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_OwnerSeller_Auction_WithTextAndMedia_Created(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "auc-media-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "auc-media-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, seller)

	router := newCommentCommerceRefRouter(handler, seller)
	w := performCreateCommerceReference(t, router, postID, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "auction",
			"resource_id":   auctionID.String(),
		},
		"body": "auction with media",
		"media": []map[string]any{{
			"storage_key": "images/content/auction.jpg",
			"media_url":   "https://cdn.example.test/images/content/auction.jpg",
			"media_type":  "image",
			"position":    0,
		}},
	}, "auc-media-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommerceReferenceRows(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommentMediaRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_SameIdempotencyKey_DoesNotDuplicate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	postAuthor := seedCommentListHTTPUser(t, ctx, appDB, "idem-commerce-author")
	seller := seedCommentListHTTPUser(t, ctx, appDB, "idem-commerce-seller")
	seedCommentSellerAuthority(t, ctx, appDB, seller)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, postAuthor)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, seller, "active")

	router := newCommentCommerceRefRouter(handler, seller)
	payload := map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "retry commerce",
	}
	first := performCreateCommerceReference(t, router, postID, payload, "idem-commerce-key")
	require.Equal(t, http.StatusCreated, first.Code, "body=%s", first.Body.String())

	second := performCreateCommerceReference(t, router, postID, payload, "idem-commerce-key")
	require.Equal(t, http.StatusCreated, second.Code, "body=%s", second.Body.String())

	firstData := decodeWireCreateResponse(t, first)
	secondData := decodeWireCreateResponse(t, second)
	require.Equal(t, firstData["id"], secondData["id"], "replay must return the existing comment")
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommerceReferenceRows(t, ctx, appDB, postID))
}

func TestCommentCommerceReference_NormalCommentStillWorks(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	author := seedCommentListHTTPUser(t, ctx, appDB, "normal-comment-author")
	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)

	router := newCommentWireRouter(handler, author)
	w := performWireCreateComment(t, router, postID.String(), "normal comment", "", "normal-comment-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
}
