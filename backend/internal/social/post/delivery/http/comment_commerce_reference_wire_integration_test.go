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
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	shippingrepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// newCommentCommerceWireHandler wires a production-shaped CommentHandler over
// a real DB: real forSaleService (comment-service dependency), real
// idempotency, no-op outbox, commerce response reference validator.
// contentService is the canonical real PostService instance (visibility
// gate dependency). The handler itself resolves reference display through the
// canonical projection authority.
func newCommentCommerceWireHandler(appDB *db.DB) *CommentHandler {
	roleChecker := auth.NewRoleCheckerDB(appDB, nil)
	postService := postApp.NewPostService(
		postrepo.NewPostRepository(),
		nil,
		commentListHTTPRoleChecker{},
		commentListHTTPAccountChecker{},
		nil,
	)
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	forSaleSvc := forsaleApp.NewForSaleService(forsaleApp.ForSaleServiceDependencies{
		ForSaleRepo:         forsaleRepo.NewForSaleRepository(),
		ProductRepo:         productRepoImpl.NewProductRepository(),
		ProductShippingRepo: shippingrepo.NewProductShippingSetupRepository(nil),
		ChatRepo:            chatRepo.NewChatRepository(),
	})
	commentService := postApp.NewCommentService(
		postrepo.NewPostRepository(),
		postrepo.NewCommentRepository(),
		forSaleSvc,
		// Production-shaped Auction loader: the canonical AuctionService backed
		// by the real repository (GetAuction only reads AuctionRepository.GetByID).
		auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil),
		postService,             // visibilityChecker — canonical V-VISIBILITY via PostService
		commentWireTestOutbox{}, // outboxRepo (no-op)
		idempotencyRepo.NewRepository(),
		nil, // blockChecker
		nil, // invariantLogger
	)
	// Wire the canonical commerce response reference validator (existence + displayability only).
	commentService.SetCommerceReferenceValidator(
		commerceResponse.NewValidator(forSaleSvc, auctionRepo.NewAuctionRepository()),
	)
	// Production parity: comment media persistence is a mandatory dependency
	// for body-less/media-only creates.
	commentService.SetCommentMediaRepository(postrepo.NewCommentMediaRepository())
	commentService.SetMentionRepository(postrepo.NewMentionRepository())
	return NewCommentHandler(
		commentService,
		postService,
		roleChecker,
		appDB,
		zap.NewNop(),
	)
}

// seedCommentCommerceFPS seeds a product + fixed-price-sale row and returns
// the fixed-price-sale ID.
func seedCommentCommerceFPS(t *testing.T, ctx context.Context, appDB *db.DB, sellerID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	fpsID := uuid.New()
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time)
			VALUES ($1, $2, 'Wire Product', 'desc', $3, 'kohaku', 'unknown', '1_3_days')
		`, productID, sellerID, `["https://example.com/wire.jpg"]`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, published_at, quantity_available,
			inventory_model)
			VALUES ($1, $2, $3, $4, $5, NOW(), 1,
			'unique')
		`, fpsID, productID, sellerID, int64(100000), status)
		return err
	})
	require.NoError(t, err)
	return fpsID
}

// seedCommentAuctionRefRow inserts an auction-reference comment row +
// linkage directly (auction references cannot be created through the test
// validator, but existing rows must still resolve their envelope).
func seedCommentAuctionRefRow(t *testing.T, ctx context.Context, appDB *db.DB, authorID, postID, auctionID uuid.UUID) {
	t.Helper()
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		var commentID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO comments (id, author_id, body, target_id, target_type, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'auction ref', $2, 'post', NOW(), NOW())
			RETURNING id
		`, authorID, postID).Scan(&commentID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO comment_commerce_references (comment_id, auction_id)
			VALUES ($1, $2)
		`, commentID, auctionID)
		return err
	})
	require.NoError(t, err)
}

// TestCommentCommerceReference_AuctionReferenceCarriesProjection proves the
// canonical envelope exists for auction references. The deleted legacy path
// hydrated a for_sale-only snapshot, so an auction comment had no display data
// and no state — it now answers with the same LIVE payload chat and content
// detail give for that auction.
func TestCommentCommerceReference_AuctionReferenceCarriesProjection(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	authorID := seedCommentListHTTPUser(t, ctx, appDB, "auc-author")
	sellerID := seedCommentListHTTPUser(t, ctx, appDB, "auc-seller")

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	auctionID := seedVisibilityHTTPAuction(t, ctx, appDB, sellerID)
	seedCommentAuctionRefRow(t, ctx, appDB, authorID, postID, auctionID)

	router := gin.New()
	router.GET("/posts/:id/comments", handler.ListComments)

	wList := performWireListComments(t, router, postID.String(), "", 20)
	require.Equal(t, http.StatusOK, wList.Code, "body=%s", wList.Body.String())
	var env struct {
		Data struct {
			Comments []map[string]any `json:"comments"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wList.Body.Bytes(), &env))
	require.Len(t, env.Data.Comments, 1)

	row := env.Data.Comments[0]
	require.Equal(t, "commerce_reference", row["type"])
	_, hasLegacy := row["forSale"]
	require.False(t, hasLegacy, "legacy `forSale` snapshot preview must stay deleted")

	proj := row["resource_projection"].(map[string]any)
	require.Equal(t, "LIVE", proj["state"])
	require.Equal(t, "auction", proj["resource_type"])
	require.Equal(t, auctionID.String(), proj["resource_id"])
	auction := proj["auction"].(map[string]any)
	require.Equal(t, "active", auction["lifecycle"])
	require.NotEmpty(t, auction["end_at"], "auction envelope must carry its end time")
}

// seedCommentCommerceRefRow inserts a commerce-reference comment row +
// association directly (used to model targets the create gate would reject,
// e.g. a withdrawn for_sale already on the wire).
func seedCommentCommerceRefRow(t *testing.T, ctx context.Context, appDB *db.DB, authorID, postID, fpsID uuid.UUID) {
	t.Helper()
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		var commentID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO comments (id, author_id, body, target_id, target_type, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'withdrawn ref', $2, 'post', NOW(), NOW())
			RETURNING id
		`, authorID, postID).Scan(&commentID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO comment_commerce_references (comment_id, for_sale_id)
			VALUES ($1, $2)
		`, commentID, fpsID)
		return err
	})
	require.NoError(t, err)
}

func TestCommentCommerceReference_PrivateForSaleRejectedWithoutPersistence(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()
	sellerID := seedCommentListHTTPUser(t, ctx, appDB, "private-seller")
	recipientID := seedCommentListHTTPUser(t, ctx, appDB, "private-recipient")
	seedCommentSellerAuthority(t, ctx, appDB, sellerID)
	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, sellerID)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, sellerID, "active")
	_, err := tdb.Pool().Exec(ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, fpsID, recipientID)
	require.NoError(t, err)
	router := gin.New()
	router.POST("/posts/:id/comments/reference", func(c *gin.Context) { c.Set("user_id", sellerID); handler.CreateCommerceReferenceComment(c) })
	body, err := json.Marshal(map[string]any{"resource_reference": map[string]any{"resource_type": "for_sale", "resource_id": fpsID.String()}, "body": "private"})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID.String()+"/comments/reference", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "private-comment")
	router.ServeHTTP(w, req)
	require.NotEqual(t, http.StatusCreated, w.Code)
	require.NotContains(t, w.Body.String(), "Wire Product")
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM comments c JOIN comment_commerce_references r ON r.comment_id=c.id WHERE r.for_sale_id=$1`, fpsID).Scan(&count))
	require.Equal(t, 0, count)
}

func TestCommentCommerceReferenceWire_CreateListShape_SurvivesReload_NoLeak(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	authorID := seedCommentListHTTPUser(t, ctx, appDB, "cr-author")
	sellerID := seedCommentListHTTPUser(t, ctx, appDB, "cr-seller")
	seedCommentSellerAuthority(t, ctx, appDB, sellerID)

	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, sellerID, "active")

	router := gin.New()
	router.POST("/posts/:id/comments/reference", func(c *gin.Context) {
		c.Set("user_id", sellerID)
		handler.CreateCommerceReferenceComment(c)
	})
	router.GET("/posts/:id/comments", handler.ListComments)

	// C1 — create a commerce-reference comment through the real HTTP stack.
	reqBody := map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "check this for_sale",
	}
	raw, err := json.Marshal(reqBody)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID.String()+"/comments/reference", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "cr-key-1")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())

	data := decodeWireCreateResponse(t, w)
	require.Equal(t, "commerce_reference", data["type"])
	ref := data["reference"].(map[string]any)
	require.Equal(t, "for_sale", ref["targetType"])
	require.Equal(t, fpsID.String(), ref["targetId"])
	_, hasPreview := ref["preview"]
	require.False(t, hasPreview, "comment reference is identity only; display comes from resource_projection")

	// Canonical viewer-aware envelope attached to the create response.
	proj := data["resource_projection"].(map[string]any)
	require.Equal(t, "LIVE", proj["state"])
	require.Equal(t, "for_sale", proj["resource_type"])
	require.Equal(t, fpsID.String(), proj["resource_id"])
	forSale := proj["for_sale"].(map[string]any)
	require.Equal(t, "Wire Product", forSale["title"])
	// CANONICAL MONEY ENVELOPE (scope #3): price is {amount, currency}, never a
	// bare scalar — the content scalar died with the envelope convergence.
	price := forSale["price"].(map[string]any)
	require.Equal(t, float64(100000), price["amount"])
	require.Equal(t, "IDR", price["currency"])
	require.Equal(t, "active", forSale["status"])
	_, hasLegacyPreview := data["forSale"]
	require.False(t, hasLegacyPreview, "legacy `forSale` snapshot preview must stay deleted from the comment wire")

	// C2/C3 — GET list. The identity-only reference survives the store/reload
	// round trip; the viewer-aware `resource_projection` envelope is
	// re-resolved by the handler through the canonical projection authority.
	wList := performWireListComments(t, router, postID.String(), "", 20)
	require.Equal(t, http.StatusOK, wList.Code, "body=%s", wList.Body.String())
	var env struct {
		Data struct {
			Comments []map[string]any `json:"comments"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wList.Body.Bytes(), &env))
	require.Len(t, env.Data.Comments, 1)

	first := env.Data.Comments[0]
	require.Equal(t, "commerce_reference", first["type"])
	refList := first["reference"].(map[string]any)
	require.Equal(t, "for_sale", refList["targetType"])
	require.Equal(t, fpsID.String(), refList["targetId"])
	_, hasPreviewList := refList["preview"]
	require.False(t, hasPreviewList, "reference is identity only; display comes from resource_projection")
	projList := first["resource_projection"].(map[string]any)
	require.Equal(t, "LIVE", projList["state"])
	require.Equal(t, "for_sale", projList["resource_type"])
	forSaleList := projList["for_sale"].(map[string]any)
	require.Equal(t, "Wire Product", forSaleList["title"])
	require.Equal(t, "active", forSaleList["status"])
	_, hasLegacyList := first["forSale"]
	require.False(t, hasLegacyList, "legacy `forSale` snapshot preview must stay deleted from the list wire")

	// C6 — a withdrawn (inaccessible/hidden) commerce target on the list still
	// carries only its canonical identity + status; the create gate plus FK
	// guarantees a comment can never reference a nonexistent/foreign for_sale.
	withdrawnFPS := seedCommentCommerceFPS(t, ctx, appDB, sellerID, "withdrawn")
	seedCommentCommerceRefRow(t, ctx, appDB, sellerID, postID, withdrawnFPS)

	wList2 := performWireListComments(t, router, postID.String(), "", 20)
	require.Equal(t, http.StatusOK, wList2.Code)
	var env2 struct {
		Data struct {
			Comments []map[string]any `json:"comments"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wList2.Body.Bytes(), &env2))
	require.Len(t, env2.Data.Comments, 2)

	var withdrawnRow map[string]any
	for c := range env2.Data.Comments {
		row := env2.Data.Comments[c]
		if row["type"] == "commerce_reference" {
			if r, ok := row["reference"].(map[string]any); ok && r["targetId"] == withdrawnFPS.String() {
				withdrawnRow = row
			}
		}
	}
	require.NotNil(t, withdrawnRow, "withdrawn-ref comment must appear on the list")
	refW := withdrawnRow["reference"].(map[string]any)
	require.Equal(t, "for_sale", refW["targetType"])
	require.Equal(t, withdrawnFPS.String(), refW["targetId"])
	_, hasWithdrawnPreview := refW["preview"]
	require.False(t, hasWithdrawnPreview, "reference is identity only")
	projW := withdrawnRow["resource_projection"].(map[string]any)
	require.Equal(t, "LIVE", projW["state"], "a public withdrawn listing stays visible, exactly like chat and content detail")
	forSaleW := projW["for_sale"].(map[string]any)
	require.Equal(t, "unavailable", forSaleW["status"], "internal enum must never cross the wire; public lifecycle makes the UI fail closed")

	// A formerly valid public Comment reference must be re-authorized at read
	// time if its For Sale later becomes Private. The public list keeps only the
	// identity and tombstone; no stale title/media/price snapshot may survive.
	recipientID := seedCommentListHTTPUser(t, ctx, appDB, "private-comment-recipient")
	privateTitle := "PRIVATE_COMMENT_TITLE_" + uuid.NewString()
	privateImage := "https://private.invalid/" + uuid.NewString() + ".jpg"
	_, err = tdb.Pool().Exec(ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2, price_per_unit=334567 WHERE id=$1`, fpsID, recipientID)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `UPDATE products p SET title=$2, media_urls=$3 FROM for_sales fs WHERE fs.id=$1 AND p.id=fs.product_id`, fpsID, privateTitle, `["`+privateImage+`"]`)
	require.NoError(t, err)
	wPrivate := performWireListComments(t, router, postID.String(), "", 20)
	require.Equal(t, http.StatusOK, wPrivate.Code, "body=%s", wPrivate.Body.String())
	var envPrivate struct {
		Data struct {
			Comments []map[string]any `json:"comments"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wPrivate.Body.Bytes(), &envPrivate))
	var privateRow map[string]any
	for _, row := range envPrivate.Data.Comments {
		if ref, ok := row["reference"].(map[string]any); ok && ref["targetId"] == fpsID.String() {
			privateRow = row
			break
		}
	}
	require.NotNil(t, privateRow, "historical private reference identity remains intact")
	privateProjection := privateRow["resource_projection"].(map[string]any)
	require.Equal(t, "TOMBSTONE", privateProjection["state"])
	require.NotContains(t, wPrivate.Body.String(), privateTitle)
	require.NotContains(t, wPrivate.Body.String(), privateImage)
	require.NotContains(t, wPrivate.Body.String(), "334567")
}
