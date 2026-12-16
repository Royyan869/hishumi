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

// CANONICAL BEHAVIOURAL PROOF — the rating SUMMARY contract on BOTH sides.
//
// Locks the numbers behind the "Diterima"/"Diberikan" filter-chip counts:
//   - the received summary counts ratings RECEIVED by the path owner
//     (order_ratings.seller_id = path id);
//   - the given summary counts ratings GIVEN by the path owner
//     (order_ratings.buyer_id = path id) — never the viewer's own ratings when
//     viewing someone else's profile;
//   - the count covers the WHOLE eligible set, independent of list pagination;
//   - invalidated ratings (refunded orders) are excluded on both sides;
//   - both endpoints answer with the SAME RatingSummary shape.

func ratingSummaryTestRouter(handler *RatingHandler) *gin.Engine {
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
	router.GET("/users/:id/ratings/summary", handler.GetRatingSummary)
	router.GET("/users/:id/ratings/given/summary", handler.GetGivenRatingSummary)
	return router
}

// seedOrderAndRating inserts one completed order plus its rating, with
// [ownerID] on the requested side: asSeller=true makes the rating one the
// owner RECEIVED (owner is seller_id); asSeller=false makes it one the owner
// GIVEN (owner is buyer_id). invalidated marks it excluded from aggregations.
func seedOrderAndRating(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	ownerID, counterPartyID uuid.UUID,
	asSeller bool,
	value int,
	invalidated bool,
) {
	t.Helper()
	orderID := uuid.New()
	buyerID, sellerID := ownerID, counterPartyID
	if asSeller {
		buyerID, sellerID = counterPartyID, ownerID
	}
	seedRatingTestOrder(t, ctx, tx, orderID, buyerID, sellerID, "completed")
	if invalidated {
		seedInvalidatedRating(t, ctx, tx, uuid.New(), orderID, buyerID, sellerID, value)
		return
	}
	seedRatingTestRating(t, ctx, tx, uuid.New(), orderID, buyerID, sellerID, value)
}

func seedInvalidatedRating(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	ratingID, orderID, buyerID, sellerID uuid.UUID,
	value int,
) {
	t.Helper()
	_, err := tx.Exec(ctx, `
		INSERT INTO order_ratings (id, order_id, buyer_id, seller_id, rating_value, comment, created_at, invalidated_at)
		VALUES ($1, $2, $3, $4, $5, 'invalidated', NOW(), NOW())
	`, ratingID, orderID, buyerID, sellerID, value)
	require.NoError(t, err)
}

func TestRatingHTTP_SummaryBothSides_Integration(t *testing.T) {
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
	router := ratingSummaryTestRouter(handler)

	owner := uuid.New()  // profile owner (both receives and gives)
	viewer := uuid.New() // different user viewing the profile
	buyer1 := uuid.New()
	buyer2 := uuid.New()
	seller1 := uuid.New()

	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		for _, u := range []uuid.UUID{owner, viewer, buyer1, buyer2, seller1} {
			seedRatingTestUser(t, ctx, tx, u, "user")
		}
		// owner RECEIVES 5,5,4,3 (valid) — plus 1 invalidated that must vanish.
		seedOrderAndRating(t, ctx, tx, owner, buyer1, true, 5, false)
		seedOrderAndRating(t, ctx, tx, owner, buyer1, true, 5, false)
		seedOrderAndRating(t, ctx, tx, owner, buyer2, true, 4, false)
		seedOrderAndRating(t, ctx, tx, owner, buyer2, true, 3, false)
		seedOrderAndRating(t, ctx, tx, owner, buyer2, true, 1, true)
		// owner GIVES 5,1,1 (valid) — plus 1 invalidated that must vanish.
		seedOrderAndRating(t, ctx, tx, owner, seller1, false, 5, false)
		seedOrderAndRating(t, ctx, tx, owner, seller1, false, 1, false)
		seedOrderAndRating(t, ctx, tx, owner, seller1, false, 1, false)
		seedOrderAndRating(t, ctx, tx, owner, seller1, false, 5, true)
		// viewer GIVES 2 — must never leak into the owner's given summary.
		seedOrderAndRating(t, ctx, tx, viewer, seller1, false, 2, false)
		return nil
	}))

	fetchSummary := func(t *testing.T, path string) map[string]any {
		t.Helper()
		code, payload := doRatingRequest(t, router, http.MethodGet, path, viewer, "")
		require.Equal(t, http.StatusOK, code, "payload: %v", payload)
		data, ok := payload["data"].(map[string]any)
		require.True(t, ok, "summary response must be an object: %v", payload)
		return data
	}

	t.Run("received summary covers the whole received set and drops invalidated", func(t *testing.T) {
		data := fetchSummary(t, fmt.Sprintf("/users/%s/ratings/summary", owner))
		assert.Equal(t, float64(4), data["total_ratings"])
		assert.Equal(t, 4.25, data["average_rating"])
		assert.Equal(t, float64(2), data["five_star_count"])
		assert.Equal(t, float64(1), data["four_star_count"])
		assert.Equal(t, float64(1), data["three_star_count"])
		assert.Equal(t, float64(0), data["two_star_count"])
		assert.Equal(t, float64(0), data["one_star_count"])
	})

	t.Run("given summary counts ratings GIVEN by the owner, not the viewer's", func(t *testing.T) {
		data := fetchSummary(t, fmt.Sprintf("/users/%s/ratings/given/summary", owner))
		assert.Equal(t, float64(3), data["total_ratings"])
		assert.InDelta(t, 7.0/3.0, data["average_rating"], 1e-9)
		assert.Equal(t, float64(1), data["five_star_count"])
		assert.Equal(t, float64(2), data["one_star_count"])
		assert.Equal(t, float64(0), data["four_star_count"])
		assert.Equal(t, float64(0), data["three_star_count"])
		// The viewer's own given rating (2★) must NOT surface here.
		assert.Equal(t, float64(0), data["two_star_count"])
	})

	t.Run("a viewer's own given summary is theirs, not the owner's", func(t *testing.T) {
		data := fetchSummary(t, fmt.Sprintf("/users/%s/ratings/given/summary", viewer))
		assert.Equal(t, float64(1), data["total_ratings"])
		assert.Equal(t, float64(1), data["two_star_count"])
	})

	t.Run("the summary never depends on list pagination", func(t *testing.T) {
		// A one-item page of the received list...
		code, payload := doRatingRequest(t, router, http.MethodGet,
			fmt.Sprintf("/users/%s/ratings?limit=1", owner), viewer, "")
		require.Equal(t, http.StatusOK, code)
		page, ok := payload["data"].([]any)
		require.True(t, ok)
		require.Len(t, page, 1, "limit=1 page must carry exactly one row")

		// ...must not shrink the summary's total.
		data := fetchSummary(t, fmt.Sprintf("/users/%s/ratings/summary", owner))
		assert.Equal(t, float64(4), data["total_ratings"])
	})

	t.Run("malformed user id maps to 400", func(t *testing.T) {
		code, _ := doRatingRequest(t, router, http.MethodGet,
			"/users/not-a-uuid/ratings/given/summary", viewer, "")
		require.Equal(t, http.StatusBadRequest, code)
	})
}
