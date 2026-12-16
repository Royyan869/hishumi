//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsalerepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	"github.com/hishumi/backend/internal/governance/evaluator"
	capabilityctx "github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	socialrepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	likerepo "github.com/hishumi/backend/internal/social/like/infrastructure/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type visibilityHTTPRoleChecker struct{}

func (visibilityHTTPRoleChecker) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func (visibilityHTTPRoleChecker) HasActiveSellerCapability(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func (visibilityHTTPRoleChecker) IsSeller(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

type visibilityHTTPAccountChecker struct{}

func (visibilityHTTPAccountChecker) EnsureActive(ctx context.Context, userID uuid.UUID) error {
	return nil
}

func (visibilityHTTPAccountChecker) GetStatus(ctx context.Context, userID uuid.UUID) (string, error) {
	return "active", nil
}

func (visibilityHTTPAccountChecker) IsBanned(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

type visibilityHTTPLikeRepository struct{}

func (visibilityHTTPLikeRepository) InsertLike(ctx context.Context, tx interface{}, postID, userID uuid.UUID) error {
	return nil
}

func (visibilityHTTPLikeRepository) DeleteLike(ctx context.Context, tx interface{}, postID, userID uuid.UUID) error {
	return nil
}

func (visibilityHTTPLikeRepository) ExistsLike(ctx context.Context, tx interface{}, postID, userID uuid.UUID) (bool, error) {
	return false, nil
}

func (visibilityHTTPLikeRepository) CountLikes(ctx context.Context, tx interface{}, postID uuid.UUID) (int, error) {
	return 0, nil
}

func (visibilityHTTPLikeRepository) GetLikeCreatedAt(ctx context.Context, tx interface{}, postID, userID uuid.UUID) (time.Time, error) {
	return time.Time{}, nil
}

func newVisibilityHTTPHandlerFromPool(pool *db.DB) *PostHandler {
	postService := postapp.NewPostService(
		postrepo.NewPostRepository(),
		visibilityHTTPLikeRepository{},
		visibilityHTTPRoleChecker{},
		visibilityHTTPAccountChecker{},
		nil,
	)
	// Wire the canonical commerce resource validator (production-shaped).
	postService.SetCommerceReferenceValidator(
		commerceResponse.NewValidator(
			forsalerepo.NewForSaleRepository(),
			repository.NewAuctionRepository(),
		),
	)
	// Wire the canonical idempotency repository (production-shaped). Every
	// create POST /posts requires an Idempotency-Key and the service
	// fails closed ("idempotency repository not configured") without it, so
	// an unwired harness turns a genuine create into a 500.
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	postService.SetBlockChecker(socialrepo.NewSocialRepository())
	return NewPostHandler(
		postService,
		visibilityHTTPRoleChecker{},
		pool,
		zap.NewNop(),
		evaluator.NewPostDetailShadowRunner(zap.NewNop()),
	)
}

func newProfileEngagementHTTPHandlerFromPool(pool *db.DB) *PostHandler {
	postService := postapp.NewPostService(
		postrepo.NewPostRepository(),
		likerepo.NewLikeRepository(),
		visibilityHTTPRoleChecker{},
		visibilityHTTPAccountChecker{},
		nil,
	)
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	return NewPostHandler(
		postService,
		visibilityHTTPRoleChecker{},
		pool,
		zap.NewNop(),
		evaluator.NewPostDetailShadowRunner(zap.NewNop()),
	)
}

func seedVisibilityHTTPUser(t *testing.T, ctx context.Context, pool *db.DB, status string) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, $4, NOW(), NOW())
	`, userID, userID.String(), userID.String()+"@test.invalid", status)
	if err == nil {
		_, err = pool.Pool().Exec(ctx, `
			INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
		`, uuid.New(), userID, "user-"+strings.ReplaceAll(userID.String(), "-", ""))
	}
	require.NoError(t, err)
	return userID
}

func seedVisibilityHTTPUserTx(t *testing.T, ctx context.Context, tx db.Tx, status string) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := tx.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, $4, NOW(), NOW())
	`, userID, userID.String(), userID.String()+"@test.invalid", status)
	if err == nil {
		_, err = tx.Exec(ctx, `
			INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
		`, uuid.New(), userID, "user-"+strings.ReplaceAll(userID.String(), "-", ""))
	}
	require.NoError(t, err)
	return userID
}

func seedVisibilityHTTPForSale(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	sellerID uuid.UUID,
) uuid.UUID {
	t.Helper()

	productID := uuid.New()
	forSaleID := uuid.New()

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time)
		VALUES ($1, $2, $3, $4, $5, $6, 'unknown', $7)
	`, productID, sellerID, "Produk Dijual", "Produk untuk update", `[]`, "kohaku", "1_3_days")
	require.NoError(t, err)

	_, err = pool.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, published_at, quantity_available,
			inventory_model)
		VALUES ($1, $2, $3, $4, 'active', NOW(), $5,
			'inventory')
	`, forSaleID, productID, sellerID, int64(250000), 1)
	require.NoError(t, err)

	return forSaleID
}

func TestGetPost_BlockedFollower_Returns404(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	var authorID uuid.UUID
	var viewerID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		authorID = seedVisibilityHTTPUserTx(t, ctx, tx, "active")
		viewerID = seedVisibilityHTTPUserTx(t, ctx, tx, "active")
		_, err := tx.Exec(ctx, `
			INSERT INTO user_follows (follower_id, following_id, created_at)
			VALUES ($1, $2, NOW())
		`, viewerID, authorID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
			VALUES ($1, $2, NOW())
		`, viewerID, authorID)
		return err
	})
	require.NoError(t, err)

	var postID uuid.UUID
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, createErr := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			authorID,
			uuid.NewString(),
			"blocked detail",
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			nil,
			nil,
			nil,
			nil)
		if createErr != nil {
			return createErr
		}
		postID = post.ID
		return nil
	})
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+postID.String(), nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: postID.String()}}
	c.Set("user_id", viewerID)

	handler.GetPost(c)

	require.Equal(t, http.StatusNotFound, w.Code)
	require.Contains(t, w.Body.String(), "Post not found")
	require.NotContains(t, w.Body.String(), "share_reference")
	require.NotContains(t, w.Body.String(), "media")
	require.NotContains(t, w.Body.String(), "engagement")
}

func TestGetUserPosts_BlockedRelationship_Returns403(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	var viewerID uuid.UUID
	var targetID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		viewerID = seedVisibilityHTTPUserTx(t, ctx, tx, "active")
		targetID = seedVisibilityHTTPUserTx(t, ctx, tx, "active")
		_, err := tx.Exec(ctx, `
			INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
			VALUES ($1, $2, NOW())
		`, viewerID, targetID)
		return err
	})
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/"+targetID.String()+"/posts", nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: targetID.String()}}
	c.Set("user_id", viewerID)

	handler.GetUserPosts(c)

	require.Equal(t, http.StatusForbidden, w.Code)
	require.Contains(t, w.Body.String(), "Post not accessible")
	require.NotContains(t, w.Body.String(), "share_reference")
	require.NotContains(t, w.Body.String(), "media")
}

func TestGetUserPosts_EngagementProjectionIncludesLikeCountAndViewerState(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newProfileEngagementHTTPHandlerFromPool(appDB)

	var authorID uuid.UUID
	var viewerID uuid.UUID
	var otherLikerID uuid.UUID
	var firstPostID uuid.UUID
	var secondPostID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		authorID = seedVisibilityHTTPUserTx(t, ctx, tx, "active")
		viewerID = seedVisibilityHTTPUserTx(t, ctx, tx, "active")
		otherLikerID = seedVisibilityHTTPUserTx(t, ctx, tx, "active")

		firstPost, _, err := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			authorID,
			uuid.NewString(),
			"first profile post",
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
		firstPostID = firstPost.ID

		secondPost, _, err := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			authorID,
			uuid.NewString(),
			"second profile post",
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
		secondPostID = secondPost.ID

		likeRows := []struct {
			postID uuid.UUID
			userID uuid.UUID
		}{
			{postID: firstPostID, userID: viewerID},
			{postID: firstPostID, userID: otherLikerID},
		}
		for _, row := range likeRows {
			if _, err := tx.Exec(ctx, `
				INSERT INTO post_likes (post_id, user_id)
				VALUES ($1, $2)
				ON CONFLICT (post_id, user_id) DO NOTHING
			`, row.postID, row.userID); err != nil {
				return err
			}
		}

		topLevelCommentID := uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO comments (
				id, author_id, body, target_id, target_type, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, 'post', NOW(), NOW())
		`, topLevelCommentID, otherLikerID, "top level comment", firstPostID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO comments (
				id, author_id, body, target_id, target_type, parent_id, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, 'post', $5, NOW(), NOW())
		`, uuid.New(), viewerID, "reply body", firstPostID, topLevelCommentID); err != nil {
			return err
		}

		return nil
	})
	require.NoError(t, err)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/"+authorID.String()+"/posts", nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: authorID.String()}}
	c.Set("user_id", viewerID)

	handler.GetUserPosts(c)

	require.Equal(t, http.StatusOK, w.Code)

	var resp struct {
		Success bool `json:"success"`
		Data    struct {
			Data []struct {
				ID         string `json:"id"`
				Caption    string `json:"caption"`
				Engagement *struct {
					LikeCount    int `json:"likeCount"`
					CommentCount int `json:"commentCount"`
				} `json:"engagement"`
				IsLiked *bool `json:"is_liked"`
			} `json:"data"`
			NextCursor *string `json:"next_cursor"`
			HasMore    bool    `json:"has_more"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.True(t, resp.Success)
	require.Len(t, resp.Data.Data, 2)

	byCaption := map[string]struct {
		engagement *struct {
			LikeCount    int `json:"likeCount"`
			CommentCount int `json:"commentCount"`
		}
		isLiked *bool
	}{}
	for _, item := range resp.Data.Data {
		byCaption[item.Caption] = struct {
			engagement *struct {
				LikeCount    int `json:"likeCount"`
				CommentCount int `json:"commentCount"`
			}
			isLiked *bool
		}{
			engagement: item.Engagement,
			isLiked:    item.IsLiked,
		}
	}

	first := byCaption["first profile post"]
	require.NotNil(t, first.engagement)
	require.Equal(t, 2, first.engagement.LikeCount)
	require.Equal(t, 1, first.engagement.CommentCount)
	require.NotNil(t, first.isLiked)
	require.True(t, *first.isLiked)

	second := byCaption["second profile post"]
	require.NotNil(t, second.engagement)
	require.Equal(t, 0, second.engagement.LikeCount)
	require.Equal(t, 0, second.engagement.CommentCount)
	require.NotNil(t, second.isLiked)
	require.False(t, *second.isLiked)

	// RUNTIME CROSS-CHECK: API engagement.likeCount must equal
	// COUNT(post_likes) for the same content (live-count authority).
	var firstLikeRows int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM post_likes WHERE post_id = $1
	`, firstPostID).Scan(&firstLikeRows))
	require.Equal(t, 2, firstLikeRows, "API likeCount must equal COUNT(post_likes)")

	var viewerLiked int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM post_likes WHERE post_id = $1 AND user_id = $2
	`, firstPostID, viewerID).Scan(&viewerLiked))
	require.Equal(t, 1, viewerLiked, "API viewer isLiked must equal actual current-user like state")

	_ = firstPostID
	_ = secondPostID

	// OWNER PROFILE VIEW: owner sees their own content engagement and their own
	// like state (deterministic; self-likes only if the owner actually liked).
	gin.SetMode(gin.TestMode)
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/"+authorID.String()+"/posts", nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: authorID.String()}}
	c.Set("user_id", authorID)

	handler.GetUserPosts(c)

	require.Equal(t, http.StatusOK, w.Code)
	var owner struct {
		Data struct {
			Data []struct {
				ID         string `json:"id"`
				Engagement *struct {
					LikeCount int `json:"likeCount"`
				} `json:"engagement"`
				IsLiked *bool `json:"is_liked"`
			} `json:"data"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &owner))
	require.Len(t, owner.Data.Data, 2)
	for _, it := range owner.Data.Data {
		require.NotNil(t, it.Engagement)
		require.NotNil(t, it.IsLiked, "owner profile view carries per-viewer is_liked deterministically")
	}
}

// TestPostDetail_ViewerIsLiked_Integration proves GET /posts/:id carries the
// authenticated viewer's Like relationship from post_likes (true for the
// liker, false for another authenticated viewer).
func TestPostDetail_ViewerIsLiked_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newProfileEngagementHTTPHandlerFromPool(appDB)
	author := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	liker := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	otherViewer := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	postID := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO post_likes (post_id, user_id) VALUES ($1, $2)
		ON CONFLICT (post_id, user_id) DO NOTHING
	`, postID, liker)
	require.NoError(t, err)

	fetch := func(viewerID uuid.UUID) bool {
		t.Helper()
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+postID.String(), nil)
		c.Request = req
		c.Params = gin.Params{{Key: "id", Value: postID.String()}}
		c.Set("user_id", viewerID)
		handler.GetPost(c)
		require.Equal(t, http.StatusOK, w.Code)

		var resp struct {
			Data struct {
				IsLiked *bool `json:"is_liked"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		require.NotNil(t, resp.Data.IsLiked, "authenticated detail must carry is_liked")
		return *resp.Data.IsLiked
	}

	require.True(t, fetch(liker))
	require.False(t, fetch(otherViewer))
}

func TestCreatePost_InvalidVisibilityRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	cases := []struct {
		name  string
		value string
	}{
		{name: "invalid", value: "not-a-visibility"},
		{name: "empty", value: ""},
	}

	gin.SetMode(gin.TestMode)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			body := `{"caption":"invalid visibility","visibility":"` + tc.value + `"}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "visibility-invalid-"+tc.name)
			c.Request = req
			c.Set("user_id", userID)

			handler.CreatePost(c)

			require.Equal(t, http.StatusBadRequest, w.Code)
			require.Contains(t, w.Body.String(), "Invalid request")
		})
	}
}

func TestCreatePost_InvalidShareReferenceRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	cases := []struct {
		name string
		body string
	}{
		{
			name: "invalid_target_id",
			body: `{"caption":"invalid share","share_reference":{"targetType":"for_sale","targetId":"not-a-uuid","preview":{"title":"Produk Dijual","imageUrl":"https://example.com/sale.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}}`,
		},
		{
			name: "invalid_target_type",
			body: `{"caption":"invalid share","share_reference":{"targetType":"broken_type","targetId":"` + uuid.NewString() + `","preview":{"title":"Produk Dijual","imageUrl":"https://example.com/sale.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}}`,
		},
		{
			name: "missing_preview",
			body: `{"caption":"invalid share","share_reference":{"targetType":"for_sale","targetId":"` + uuid.NewString() + `"}}`,
		},
	}

	gin.SetMode(gin.TestMode)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "invalid-share-"+tc.name)
			c.Request = req
			c.Set("user_id", userID)

			handler.CreatePost(c)

			require.Equal(t, http.StatusBadRequest, w.Code)
			require.NotEmpty(t, w.Body.String())
		})
	}
}

func TestCreatePost_PreservesMixedMediaOrderAndPersistsPositions(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	body := `{
		"caption":"mixed order",
		"visibility":"public",
		"media":[
			{"url":"videos/bravo.mp4","type":"video"},
			{"url":"images/alpha.jpg","type":"image"},
			{"url":"videos/alpha.mp4","type":"video"},
			{"url":"images/bravo.jpg","type":"image"}
		]
	}`

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "mixed-order-key")
	c.Request = req
	c.Set("user_id", userID)

	handler.CreatePost(c)

	require.Equal(t, http.StatusCreated, w.Code)

	var created struct {
		Success bool `json:"success"`
		Data    struct {
			ID    string `json:"id"`
			Media []struct {
				URL      string `json:"url"`
				Type     string `json:"type"`
				Position int    `json:"position"`
			} `json:"media"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	require.True(t, created.Success)
	require.Len(t, created.Data.Media, 4)
	require.Contains(t, created.Data.Media[0].URL, "videos/bravo.mp4")
	require.Contains(t, created.Data.Media[1].URL, "images/alpha.jpg")
	require.Contains(t, created.Data.Media[2].URL, "videos/alpha.mp4")
	require.Contains(t, created.Data.Media[3].URL, "images/bravo.jpg")
	require.Equal(t, 0, created.Data.Media[0].Position)
	require.Equal(t, 1, created.Data.Media[1].Position)
	require.Equal(t, 2, created.Data.Media[2].Position)
	require.Equal(t, 3, created.Data.Media[3].Position)
	require.Equal(t, "video", created.Data.Media[0].Type)
	require.Equal(t, "image", created.Data.Media[1].Type)
	require.Equal(t, "video", created.Data.Media[2].Type)
	require.Equal(t, "image", created.Data.Media[3].Type)

	var persisted []struct {
		MediaURL  string
		MediaType string
		Position  int
	}
	rows, err := tdb.Pool().Query(ctx, `
		SELECT media_url, media_type, position
		FROM post_media
		WHERE post_id = $1
		ORDER BY position
	`, created.Data.ID)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var row struct {
			MediaURL  string
			MediaType string
			Position  int
		}
		require.NoError(t, rows.Scan(&row.MediaURL, &row.MediaType, &row.Position))
		persisted = append(persisted, row)
	}
	require.NoError(t, rows.Err())
	require.Len(t, persisted, 4)
	require.Contains(t, persisted[0].MediaURL, "videos/bravo.mp4")
	require.Contains(t, persisted[1].MediaURL, "images/alpha.jpg")
	require.Contains(t, persisted[2].MediaURL, "videos/alpha.mp4")
	require.Contains(t, persisted[3].MediaURL, "images/bravo.jpg")
	require.Equal(t, "video", persisted[0].MediaType)
	require.Equal(t, "image", persisted[1].MediaType)
	require.Equal(t, "video", persisted[2].MediaType)
	require.Equal(t, "image", persisted[3].MediaType)
	require.Equal(t, 0, persisted[0].Position)
	require.Equal(t, 1, persisted[1].Position)
	require.Equal(t, 2, persisted[2].Position)
	require.Equal(t, 3, persisted[3].Position)

	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+created.Data.ID, nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: created.Data.ID}}
	c.Set("user_id", userID)

	handler.GetPost(c)

	require.Equal(t, http.StatusOK, w.Code)

	var detail struct {
		Success bool `json:"success"`
		Data    struct {
			Media []struct {
				URL      string `json:"url"`
				Type     string `json:"type"`
				Position int    `json:"position"`
			} `json:"media"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detail))
	require.True(t, detail.Success)
	require.Len(t, detail.Data.Media, 4)
	require.Equal(t, 0, detail.Data.Media[0].Position)
	require.Equal(t, 1, detail.Data.Media[1].Position)
	require.Equal(t, 2, detail.Data.Media[2].Position)
	require.Equal(t, 3, detail.Data.Media[3].Position)
	require.Equal(t, "video", detail.Data.Media[0].Type)
	require.Equal(t, "video", detail.Data.Media[2].Type)
	require.Contains(t, detail.Data.Media[0].URL, "videos/bravo.mp4")
	require.Contains(t, detail.Data.Media[2].URL, "videos/alpha.mp4")
}

func TestCreatePost_InvalidMediaRejectedWithoutPublishing(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	body := `{
		"caption":"broken media",
		"media":[
			{"url":"   ","type":"image"},
			{"url":"images/ok.jpg","type":"image"}
		]
	}`

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "broken-media-key")
	c.Request = req
	c.Set("user_id", userID)

	handler.CreatePost(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "Invalid media")

	var postCount int
	err := tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM posts
		WHERE author_id = $1 AND caption = 'broken media'
	`, userID).Scan(&postCount)
	require.NoError(t, err)
	require.Equal(t, 0, postCount)

	var mediaCount int
	err = tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*)
		FROM post_media cm
		JOIN posts c ON c.id = cm.post_id
		WHERE c.author_id = $1 AND c.caption = 'broken media'
	`, userID).Scan(&mediaCount)
	require.NoError(t, err)
	require.Equal(t, 0, mediaCount)
}

func TestUpdatePost_InvalidVisibilityRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	// Create a valid content first so the handler can find it.
	var postID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, createErr := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			userID,
			uuid.NewString(),
			"update target for visibility validation",
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			nil,
			nil,
			nil,
			nil)
		if createErr != nil {
			return createErr
		}
		postID = post.ID
		return nil
	})
	require.NoError(t, err)

	cases := []struct {
		name  string
		value string
	}{
		{name: "invalid", value: "not-a-visibility"},
		{name: "empty", value: ""},
	}

	gin.SetMode(gin.TestMode)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			body := `{"caption":"invalid visibility","visibility":"` + tc.value + `"}`
			req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "visibility-update-"+tc.name)
			c.Request = req
			c.Params = gin.Params{{Key: "id", Value: postID.String()}}
			c.Set("user_id", userID)

			handler.UpdatePost(c)

			require.Equal(t, http.StatusBadRequest, w.Code)
			require.Contains(t, w.Body.String(), "Invalid request")
		})
	}

}

func TestUpdatePost_RejectsLegacyShareReferenceAndResourceOccurrence(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	cases := []struct {
		name string
		body string
	}{
		{
			name: "share_reference",
			body: `{"caption":"updated caption","share_reference":{"targetType":"for_sale","targetId":"not-a-uuid","preview":{"title":"Produk Dijual","imageUrl":"https://example.com/sale.jpg","isAvailable":true,"isSold":false,"isClosed":false,"isDeleted":false}}}`,
		},
		{
			name: "resource_occurrence",
			body: `{"caption":"updated caption","resource_occurrence":{"operation":"share_to_feed","resource_type":"profile","resource_id":"` + uuid.NewString() + `"}}`,
		},
	}

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			userID,
			uuid.NewString(),
			"original caption",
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

	gin.SetMode(gin.TestMode)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "invalid-share-update-"+tc.name)
			c.Request = req
			c.Params = gin.Params{{Key: "id", Value: postID.String()}}
			c.Set("user_id", userID)

			handler.UpdatePost(c)

			require.Equal(t, http.StatusBadRequest, w.Code)
			require.NotEmpty(t, w.Body.String())

			var caption string
			require.NoError(t, tdb.Pool().QueryRow(ctx, `
				SELECT COALESCE(caption, '')
				FROM posts
				WHERE id = $1
			`, postID).Scan(&caption))
			require.Equal(t, "original caption", caption)
		})
	}
}

func TestUpdatePost_PreservesCanonicalResourceOccurrenceOnCaptionOnlyUpdate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	targetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, err := handler.postService.CreatePostWithResourceOccurrence(
			ctx,
			tx,
			userID,
			"occurrence target",
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			&postentity.PostResourceOccurrenceIdentity{
				Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
				ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
				ResourceID:   targetID,
			},
			nil,
			nil,
		)
		if err != nil {
			return err
		}
		postID = post.ID
		return nil
	}))

	gin.SetMode(gin.TestMode)
	body := `{"caption":"updated caption"}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "canonical-caption-update")
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: postID.String()}}
	c.Set("user_id", userID)

	handler.UpdatePost(c)

	require.Equal(t, http.StatusOK, w.Code)

	var caption string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(caption, '')
		FROM posts
		WHERE id = $1
	`, postID).Scan(&caption))
	require.Equal(t, "updated caption", caption)

	var operation string
	var storedTargetID uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT operation, profile_source_id
		FROM post_resource_occurrences
		WHERE post_id = $1
	`, postID).Scan(&operation, &storedTargetID))
	require.Equal(t, string(postentity.PostResourceOccurrenceOperationShareToFeed), operation)
	require.Equal(t, targetID, storedTargetID)
}

func TestCreatePost_AcceptsActiveForSaleOwnedByAnotherSeller(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	forSaleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)

	body := `{
		"caption": "cross seller sale reference",
		"resource_occurrence": {
			"operation": "direct_commerce_insert_post",
			"resource_type": "for_sale",
			"resource_id": "` + forSaleID.String() + `"
		}
	}`

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "cross-seller-sale-reference")
	c.Request = req
	c.Set("user_id", authorID)

	handler.CreatePost(c)

	require.Equal(t, http.StatusCreated, w.Code)
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	projectionRaw, ok := envelope.Data["resource_projection"]
	require.True(t, ok)
	projection, ok := projectionRaw.(map[string]any)
	require.True(t, ok)
	require.Equal(t, "for_sale", projection["resource_type"])
	require.Equal(t, forSaleID.String(), projection["resource_id"])
	_, hasLegacyShare := envelope.Data["share_reference"]
	require.False(t, hasLegacyShare)

	var postID uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT id
		FROM posts
		WHERE author_id = $1
		ORDER BY created_at DESC
		LIMIT 1
		`, authorID).Scan(&postID))

	var shareTargetID uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT for_sale_source_id
		FROM post_resource_occurrences
		WHERE post_id = $1
	`, postID).Scan(&shareTargetID))
	require.Equal(t, forSaleID, shareTargetID)

	var saleSellerID, saleStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT seller_id::text, status
		FROM for_sales
		WHERE id = $1
	`, forSaleID).Scan(&saleSellerID, &saleStatus))
	require.Equal(t, sellerID.String(), saleSellerID)
	require.Equal(t, "active", saleStatus)
}

func TestCreatePost_RejectedForMissingOrWrongSaleTarget(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	forSaleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)

	var productID string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT product_id::text
		FROM for_sales
		WHERE id = $1
	`, forSaleID).Scan(&productID))

	cases := []struct {
		name string
		body string
	}{
		{
			name: "nonexistent_sale",
			body: `{"caption":"missing sale","resource_occurrence":{"operation":"direct_commerce_insert_post","resource_type":"for_sale","resource_id":"` + uuid.NewString() + `"}}`,
		},
		{
			name: "product_id_as_target",
			body: `{"caption":"wrong id","resource_occurrence":{"operation":"direct_commerce_insert_post","resource_type":"for_sale","resource_id":"` + productID + `"}}`,
		},
	}

	gin.SetMode(gin.TestMode)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "missing-or-wrong-"+tc.name)
			c.Request = req
			c.Set("user_id", authorID)

			handler.CreatePost(c)

			require.Equal(t, http.StatusBadRequest, w.Code)
			require.Contains(t, w.Body.String(), "not found")
		})
	}
}

func TestCreatePost_PrivateForSaleRejectedForAllPublicActors(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	sellerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	recipientID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	otherID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	forSaleID := seedVisibilityHTTPForSale(t, ctx, appDB, sellerID)
	_, err := tdb.Pool().Exec(ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, forSaleID, recipientID)
	require.NoError(t, err)

	for _, actor := range []struct {
		name string
		id   uuid.UUID
	}{
		{"seller", sellerID}, {"recipient", recipientID}, {"other", otherID},
	} {
		t.Run(actor.name, func(t *testing.T) {
			body := `{"caption":"private","resource_occurrence":{"operation":"direct_commerce_insert_post","resource_type":"for_sale","resource_id":"` + forSaleID.String() + `"}}`
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("Idempotency-Key", "private-"+actor.name)
			c.Set("user_id", actor.id)
			handler.CreatePost(c)
			require.NotEqual(t, http.StatusCreated, w.Code)
			require.NotContains(t, w.Body.String(), "Wire Product")
			var count int
			require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM post_resource_occurrences WHERE for_sale_source_id=$1`, forSaleID).Scan(&count))
			require.Equal(t, 0, count)
		})
	}
}

// ============================================================================
// CONTENT UPDATE OWNER-ONLY AUTHORITY MATRIX (ADMIN-AUTHORITY follow-up)
// ============================================================================
//
// Locked owner decision: UpdatePost has NO admin path — the previous
// membership-only branch was dead code (service rejected every non-owner
// with ErrOwnerRequired → 500) and no existing capability represents
// "edit another user's content". The handler now enforces owner-only at
// the gate; the service re-enforces the same rule.
//
// These HTTP-level tests prove the effective matrix:
//
//	CASE 1  owner                                   → 200
//	CASE 2  non-owner normal user                   → 403
//	CASE 3  admin member (no capability)            → 403
//	CASE 4  admin member + capability               → 403 (no admin path exists)
//	CASE 5  normal user + capability                → 403 (capability ≠ authority)
//
// The admin role checker and capability-bearing actors are simulated in
// full: the request carries an admin-resolving RoleChecker (IsAdmin=true)
// and, for CASE 4/5, an Actor with the capability in request context —
// exactly what the canonical middleware pipeline would inject. The handler
// gate must still deny every non-owner.

// visibilityAdminHTTPRoleChecker resolves IsAdmin=true so the handler
// receives an admin member — the gate must deny them anyway.
type visibilityAdminHTTPRoleChecker struct{}

func (visibilityAdminHTTPRoleChecker) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	return true, nil
}

func (visibilityAdminHTTPRoleChecker) HasActiveSellerCapability(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func (visibilityAdminHTTPRoleChecker) IsSeller(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func newVisibilityHTTPAdminHandlerFromPool(pool *db.DB) *PostHandler {
	postService := postapp.NewPostService(
		postrepo.NewPostRepository(),
		visibilityHTTPLikeRepository{},
		visibilityAdminHTTPRoleChecker{},
		visibilityHTTPAccountChecker{},
		nil,
	)
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	postService.SetCommerceReferenceValidator(
		commerceResponse.NewValidator(
			forsalerepo.NewForSaleRepository(),
			repository.NewAuctionRepository(),
		),
	)
	return NewPostHandler(
		postService,
		visibilityAdminHTTPRoleChecker{},
		pool,
		zap.NewNop(),
		evaluator.NewPostDetailShadowRunner(zap.NewNop()),
	)
}

func seedVisibilityHTTPPost(t *testing.T, ctx context.Context, handler *PostHandler, ownerID uuid.UUID, caption string) uuid.UUID {
	t.Helper()
	var postID uuid.UUID
	err := handler.db.WithTx(ctx, func(tx db.Tx) error {
		post, _, createErr := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			ownerID,
			uuid.NewString(),
			caption,
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			nil,
			nil,
			nil,
			nil)
		if createErr != nil {
			return createErr
		}
		postID = post.ID
		return nil
	})
	require.NoError(t, err)
	return postID
}

func TestUpdatePost_OwnerOnly_AuthorityMatrix(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPAdminHandlerFromPool(appDB)
	ownerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	postID := seedVisibilityHTTPPost(t, ctx, handler, ownerID, "original caption")

	capabilityName := "governance.capability.assign"
	adminActor := &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "admin",
		Capabilities: []string{capabilityName},
	}
	normalUserWithCap := &capabilityEntity.Actor{
		ID:           uuid.New(),
		Role:         "user",
		Capabilities: []string{capabilityName},
	}

	cases := []struct {
		name       string
		actor      *capabilityEntity.Actor
		actorID    uuid.UUID
		wantStatus int
	}{
		{
			name:       "CASE1_owner_allowed",
			actorID:    ownerID,
			wantStatus: http.StatusOK,
		},
		{
			name:       "CASE2_non_owner_normal_user_denied",
			actor:      &capabilityEntity.Actor{ID: uuid.New(), Role: "user"},
			actorID:    uuid.New(),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "CASE3_admin_member_no_capability_denied",
			actor:      &capabilityEntity.Actor{ID: uuid.New(), Role: "admin"},
			actorID:    uuid.New(),
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "CASE4_admin_member_with_capability_denied",
			actor:      adminActor,
			actorID:    adminActor.ID,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "CASE5_normal_user_with_capability_denied",
			actor:      normalUserWithCap,
			actorID:    normalUserWithCap.ID,
			wantStatus: http.StatusForbidden,
		},
	}

	gin.SetMode(gin.TestMode)
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			body := `{"caption":"attacker caption"}`
			req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "matrix-"+tc.name)

			// Simulate the canonical pipeline: actor injected into request
			// context (ActorContextInject) + userID in gin context (UserLookup).
			if tc.actor != nil {
				req = req.WithContext(capabilityctx.WithActor(req.Context(), tc.actor))
			}
			c.Request = req
			c.Params = gin.Params{{Key: "id", Value: postID.String()}}
			c.Set("user_id", tc.actorID)

			handler.UpdatePost(c)

			require.Equal(t, tc.wantStatus, w.Code, "body: %s", w.Body.String())
		})
	}
}

// TestUpdatePost_NonOwnerAdmin_CannotMutate proves the denied non-owner
// never mutates the row: the caption stays at the owner's original value.
func TestUpdatePost_NonOwnerAdmin_CannotMutate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPAdminHandlerFromPool(appDB)
	ownerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	postID := seedVisibilityHTTPPost(t, ctx, handler, ownerID, "original caption")

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	body := `{"caption":"admin overwrite attempt"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "non-owner-admin-mutation")
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: postID.String()}}
	c.Set("user_id", uuid.New()) // non-owner admin identity

	handler.UpdatePost(c)
	require.Equal(t, http.StatusForbidden, w.Code)

	// Verify the row is untouched.
	var caption string
	require.NoError(t, tdb.Pool().QueryRow(ctx, "SELECT caption FROM posts WHERE id = $1", postID).Scan(&caption))
	require.Equal(t, "original caption", caption)
}
