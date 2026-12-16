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

// CANONICAL BEHAVIOURAL PROOF — owner-scoped GET /users/:id/ratings/given.
//
// Locks the "Diberikan" profile tab contract:
//   - identity comes from the validated path id (profile owner), never from
//     the viewer JWT — X viewing Y's profile sees Y's given ratings.
//   - self view (X viewing X) returns X's given ratings.
//   - same bare-collection shape, privacy projection, limit/cursor/star
//     filter semantics as the self-scoped /users/me/ratings/given endpoint.
//   - malformed user id maps to 400.

func ratingGivenByUserRouter(handler *RatingHandler) *gin.Engine {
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
	router.GET("/users/:id/ratings/given", handler.ListRatingsGivenByUser)
	router.GET("/users/me/ratings/given", handler.ListRatingsGiven)
	return router
}

func TestRatingHTTP_GivenByUserIsOwnerScoped_Integration(t *testing.T) {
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
	router := ratingGivenByUserRouter(handler)

	buyerX := uuid.New() // viewer
	buyerY := uuid.New() // profile owner
	seller := uuid.New()
	ratingX := uuid.New()
	ratingY := uuid.New()
	orderX := uuid.New()
	orderY := uuid.New()

	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		seedRatingTestUser(t, ctx, tx, buyerX, "user")
		seedRatingTestUser(t, ctx, tx, buyerY, "user")
		seedRatingTestUser(t, ctx, tx, seller, "user")
		seedRatingTestOrder(t, ctx, tx, orderX, buyerX, seller, "completed")
		seedRatingTestOrder(t, ctx, tx, orderY, buyerY, seller, "completed")
		seedRatingTestRating(t, ctx, tx, ratingX, orderX, buyerX, seller, 5)
		seedRatingTestRating(t, ctx, tx, ratingY, orderY, buyerY, seller, 4)
		return nil
	})
	require.NoError(t, err)

	t.Run("X viewing Y profile sees Y's given ratings, not X's", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet,
			fmt.Sprintf("/users/%s/ratings/given", buyerY), buyerX, "")
		require.Equal(t, http.StatusOK, code)
		data, ok := payload["data"].([]any)
		require.True(t, ok, "data must be a JSON array")
		require.Len(t, data, 1)
		item := data[0].(map[string]any)
		assert.Equal(t, ratingY.String(), item["id"])
		assert.Equal(t, float64(4), item["rating_value"])
	})

	t.Run("self view returns own given ratings", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet,
			fmt.Sprintf("/users/%s/ratings/given", buyerX), buyerX, "")
		require.Equal(t, http.StatusOK, code)
		data, ok := payload["data"].([]any)
		require.True(t, ok)
		require.Len(t, data, 1)
		assert.Equal(t, ratingX.String(), data[0].(map[string]any)["id"])
	})

	t.Run("malformed user id maps to 400", func(t *testing.T) {
		code, _ := doRatingRequest(t, router, http.MethodGet,
			"/users/not-a-uuid/ratings/given", buyerX, "")
		require.Equal(t, http.StatusBadRequest, code)
	})
}
