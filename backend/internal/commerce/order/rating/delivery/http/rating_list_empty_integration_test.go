//go:build integration

package http

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	ratingApp "github.com/hishumi/backend/internal/commerce/order/rating/application"
	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// CANONICAL BEHAVIOURAL PROOF — R-02: rating list endpoints serialize a
// successful empty result as data: [] (never data: null), and a non-empty
// result keeps the established bare-collection shape.

func ratingListRouter(handler *RatingHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if raw := c.GetHeader(testUserIDHeader); raw != "" {
			if id, err := uuid.Parse(raw); err == nil {
				c.Set("user_id", id)
			}
		}
		c.Next()
	})
	router.GET("/users/:id/ratings", handler.ListRatingsReceived)
	router.GET("/users/me/ratings/given", handler.ListRatingsGiven)
	return router
}

func TestRatingHTTP_ListEmptyContract_Integration(t *testing.T) {
	_, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	cfg, err := config.Load()
	require.NoError(t, err)
	appDB, err := db.New(ctx, db.Config{ConnString: cfg.Database.GetTestDSN()})
	require.NoError(t, err)
	t.Cleanup(func() { appDB.Close() })

	handler := NewRatingHandler(
		ratingApp.NewRatingService(),
		auth.NewRoleCheckerDB(appDB, nopAdminAuditLogger{}),
		appDB,
		zap.NewNop(),
	)
	router := ratingListRouter(handler)

	sellerID := uuid.New()
	buyerID := uuid.New()
	emptySellerID := uuid.New() // no ratings at all
	ratingID := uuid.New()
	orderID := uuid.New()

	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		seedRatingTestUser(t, ctx, tx, sellerID, "user")
		seedRatingTestUser(t, ctx, tx, buyerID, "user")
		seedRatingTestUser(t, ctx, tx, emptySellerID, "user")
		seedRatingTestOrder(t, ctx, tx, orderID, buyerID, sellerID, "completed")
		seedRatingTestRating(t, ctx, tx, ratingID, orderID, buyerID, sellerID, 5)
		return nil
	})
	require.NoError(t, err)

	t.Run("GET /users/:id/ratings with zero rows returns data:[] (not null)", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet,
			fmt.Sprintf("/users/%s/ratings", emptySellerID), buyerID, "")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, true, payload["success"])
		data, ok := payload["data"].([]any)
		require.True(t, ok, "data must be a JSON array, got %T: %v", payload["data"], payload)
		assert.Empty(t, data)
	})

	t.Run("GET /users/me/ratings/given with zero rows returns data:[] (not null)", func(t *testing.T) {
		// emptySellerID has given no ratings either.
		code, payload := doRatingRequest(t, router, http.MethodGet,
			"/users/me/ratings/given", emptySellerID, "")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, true, payload["success"])
		data, ok := payload["data"].([]any)
		require.True(t, ok, "data must be a JSON array, got %T: %v", payload["data"], payload)
		assert.Empty(t, data)
	})

	t.Run("non-empty list keeps the bare-collection shape (regression)", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet,
			fmt.Sprintf("/users/%s/ratings", sellerID), buyerID, "")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, true, payload["success"])
		data, ok := payload["data"].([]any)
		require.True(t, ok, "data must be a JSON array")
		require.Len(t, data, 1)
		item, ok := data[0].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, ratingID.String(), item["id"])
		assert.Equal(t, float64(5), item["rating_value"])
		// PRIVACY: the public list projection carries reviewer DISPLAY data
		// only — no raw buyer_id or order_id may leak to list consumers.
		_, hasBuyerID := item["buyer_id"]
		assert.False(t, hasBuyerID, "public list must not expose buyer_id")
		_, hasOrderID := item["order_id"]
		assert.False(t, hasOrderID, "public list must not expose order_id")
		assert.NotEmpty(t, item["reviewer_username"],
			"reviewer display username must be hydrated")
	})

	t.Run("me/ratings/given returns the buyer's ratings (regression)", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet,
			"/users/me/ratings/given", buyerID, "")
		require.Equal(t, http.StatusOK, code)
		data, ok := payload["data"].([]any)
		require.True(t, ok)
		require.Len(t, data, 1)
		item := data[0].(map[string]any)
		assert.Equal(t, ratingID.String(), item["id"])
	})
}
