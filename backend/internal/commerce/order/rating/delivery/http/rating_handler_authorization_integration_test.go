//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	ratingApp "github.com/hishumi/backend/internal/commerce/order/rating/application"
	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// CANONICAL BEHAVIOURAL PROOF — GET /orders/:id/ratings authorization and
// POST /orders/:id/ratings error mappings, against a real database.
//
// Locks (acceptance follow-up):
//   - GET: buyer and seller (order participants) can read; an unrelated user
//     gets 403; an admin can read (parity with GetOrder); a missing order
//     gets 404; an unrated order gets 404 ("Rating not found").
//   - POST: no dispute gate; mappings (INVALID_STATE, FORBIDDEN,
//     ALREADY_RATED) intact.

type nopAdminAuditLogger struct{}

func (nopAdminAuditLogger) Log(ctx context.Context, actorID uuid.UUID, actionType string, targetType string, targetID uuid.UUID, metadata map[string]interface{}) error {
	return nil
}

func (nopAdminAuditLogger) LogSafe(ctx context.Context, actorID uuid.UUID, actionType string, targetType string, targetID uuid.UUID, metadata map[string]interface{}) {
}

func (nopAdminAuditLogger) LogTx(ctx context.Context, tx db.Tx, actorID uuid.UUID, actionType string, targetType string, targetID uuid.UUID, metadata map[string]interface{}) error {
	return nil
}

var _ audit.AdminAuditLogger = nopAdminAuditLogger{}

// testUserIDHeader injects the auth context value the production v1 middleware
// would set (HiShumiAuthMiddleware → c.Set("user_id", ...)).
const testUserIDHeader = "X-Test-User-Id"

func ratingTestRouter(handler *RatingHandler) *gin.Engine {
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
	router.GET("/orders/:id/ratings", handler.GetByOrder)
	router.POST("/orders/:id/ratings", handler.CreateRating)
	return router
}

func seedRatingTestUser(t *testing.T, ctx context.Context, tx db.Tx, id uuid.UUID, role string) {
	t.Helper()
	now := time.Now().UTC()
	_, err := tx.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, deleted_at, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NULL, $4, $4, $5)
	`, id, "fb-"+id.String(), id.String()+"@rating-auth-test.local", now, role)
	require.NoError(t, err)
	// Public list hydration reads reviewer display data from user_profiles.
	_, err = tx.Exec(ctx, `
		INSERT INTO user_profiles (id, user_id, username, avatar_url, created_at, updated_at)
		VALUES ($1, $2, $3, NULL, $4, $4)
	`, uuid.New(), id, "user-"+id.String()[:12], now)
	require.NoError(t, err)
}

// seedRatingTestOrder inserts a full orders row (all NOT NULL contact columns
// since migration 000142).
func seedRatingTestOrder(t *testing.T, ctx context.Context, tx db.Tx, orderID, buyerID, sellerID uuid.UUID, status string) {
	t.Helper()
	_, err := tx.Exec(ctx, `
		INSERT INTO orders (id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total, commission_percent, commission_amount, status, completed_at, created_at, updated_at, seller_store_name_snapshot, sender_name, sender_phone, recipient_name, recipient_phone)
		VALUES ($1, $2, $3, 'for_sale', $4, 1, 100000, 100000, 0, 0, 0, $5, $6, NOW(), NOW(), 'Auth Test Store', 'Seller Sender', '081111111111', 'Buyer Recipient', '082222222222')
	`, orderID, buyerID, sellerID, uuid.New(), status, completedAtForSeed(status))
	require.NoError(t, err)
}

func completedAtForSeed(status string) any {
	if status == "completed" {
		return time.Now()
	}
	return nil
}

func seedRatingTestRating(t *testing.T, ctx context.Context, tx db.Tx, ratingID, orderID, buyerID, sellerID uuid.UUID, value int) {
	t.Helper()
	_, err := tx.Exec(ctx, `
		INSERT INTO order_ratings (id, order_id, buyer_id, seller_id, rating_value, comment, created_at, invalidated_at)
		VALUES ($1, $2, $3, $4, $5, 'seed comment', NOW(), NULL)
	`, ratingID, orderID, buyerID, sellerID, value)
	require.NoError(t, err)
}

func doRatingRequest(t *testing.T, router *gin.Engine, method, path string, asUser uuid.UUID, body string) (int, map[string]any) {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.Header.Set(testUserIDHeader, asUser.String())
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload), "response body: %s", w.Body.String())
	return w.Code, payload
}

func errorInfo(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	errInfo, ok := payload["error"].(map[string]any)
	require.True(t, ok, "payload must carry an error object: %v", payload)
	return errInfo
}

func TestRatingHTTP_AuthorizationAndGet_Integration(t *testing.T) {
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
	router := ratingTestRouter(handler)

	buyerID := uuid.New()
	sellerID := uuid.New()
	outsiderID := uuid.New()
	adminID := uuid.New()

	// Rated order (buyer→seller, value 5).
	ratedOrderID := uuid.New()
	ratedRatingID := uuid.New()
	// Unrated but existing order.
	unratedOrderID := uuid.New()
	// Completed order — for the mapping-intact POST checks.
	eligibleOrderID := uuid.New()
	// Paid (not completed) order — INVALID_STATE check.
	paidOrderID := uuid.New()

	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		seedRatingTestUser(t, ctx, tx, buyerID, "user")
		seedRatingTestUser(t, ctx, tx, sellerID, "user")
		seedRatingTestUser(t, ctx, tx, outsiderID, "user")
		seedRatingTestUser(t, ctx, tx, adminID, "admin")

		seedRatingTestOrder(t, ctx, tx, ratedOrderID, buyerID, sellerID, "completed")
		seedRatingTestRating(t, ctx, tx, ratedRatingID, ratedOrderID, buyerID, sellerID, 5)

		seedRatingTestOrder(t, ctx, tx, unratedOrderID, buyerID, sellerID, "completed")
		seedRatingTestOrder(t, ctx, tx, eligibleOrderID, buyerID, sellerID, "completed")
		seedRatingTestOrder(t, ctx, tx, paidOrderID, buyerID, sellerID, "paid")
		return nil
	})
	require.NoError(t, err)

	getPath := func(id uuid.UUID) string { return fmt.Sprintf("/orders/%s/ratings", id) }

	t.Run("buyer participant can read the rating resource", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet, getPath(ratedOrderID), buyerID, "")
		require.Equal(t, http.StatusOK, code)
		assert.Equal(t, true, payload["success"])
		data, ok := payload["data"].(map[string]any)
		require.True(t, ok, "data object expected: %v", payload)
		assert.Equal(t, ratedRatingID.String(), data["id"])
		assert.Equal(t, ratedOrderID.String(), data["order_id"])
		assert.Equal(t, buyerID.String(), data["buyer_id"])
		assert.Equal(t, sellerID.String(), data["seller_id"])
		assert.Equal(t, float64(5), data["rating_value"])
		assert.Equal(t, "seed comment", data["comment"])
	})

	t.Run("seller participant can read the rating resource", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet, getPath(ratedOrderID), sellerID, "")
		require.Equal(t, http.StatusOK, code)
		data, _ := payload["data"].(map[string]any)
		require.NotNil(t, data)
		assert.Equal(t, ratedRatingID.String(), data["id"])
	})

	t.Run("unrelated caller is rejected with 403 (no data leak by order ID)", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet, getPath(ratedOrderID), outsiderID, "")
		require.Equal(t, http.StatusForbidden, code)
		assert.Equal(t, false, payload["success"])
		errInfo := errorInfo(t, payload)
		assert.Equal(t, "FORBIDDEN", errInfo["code"])
		// The rating resource must NOT leak in the denial payload.
		assert.Nil(t, payload["data"])
	})

	t.Run("missing order yields 404 order-not-found", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet, getPath(uuid.New()), buyerID, "")
		require.Equal(t, http.StatusNotFound, code)
		errInfo := errorInfo(t, payload)
		assert.Equal(t, "NOT_FOUND", errInfo["code"])
		assert.Equal(t, "Order not found", errInfo["message"])
	})

	t.Run("unrated order yields 404 rating-not-found for its buyer", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet, getPath(unratedOrderID), buyerID, "")
		require.Equal(t, http.StatusNotFound, code)
		errInfo := errorInfo(t, payload)
		assert.Equal(t, "NOT_FOUND", errInfo["code"])
		assert.Equal(t, "Rating not found", errInfo["message"])
	})

	t.Run("admin can read any order's rating (parity with GetOrder)", func(t *testing.T) {
		code, payload := doRatingRequest(t, router, http.MethodGet, getPath(ratedOrderID), adminID, "")
		require.Equal(t, http.StatusOK, code)
		data, _ := payload["data"].(map[string]any)
		require.NotNil(t, data)
		assert.Equal(t, ratedRatingID.String(), data["id"])
	})

	t.Run("pre-existing POST mappings stay intact", func(t *testing.T) {
		// Not-completed order → 409 INVALID_STATE.
		code, payload := doRatingRequest(t, router, http.MethodPost, getPath(paidOrderID), buyerID, `{"rating_value":5}`)
		require.Equal(t, http.StatusConflict, code)
		assert.Equal(t, "INVALID_STATE", errorInfo(t, payload)["code"])

		// Non-buyer (the seller) on an eligible completed order → 403.
		code, payload = doRatingRequest(t, router, http.MethodPost, getPath(eligibleOrderID), sellerID, `{"rating_value":5}`)
		require.Equal(t, http.StatusForbidden, code)
		assert.Equal(t, "FORBIDDEN", errorInfo(t, payload)["code"])

		// Buyer rates the eligible order → 201, then a duplicate → 409 ALREADY_RATED.
		code, payload = doRatingRequest(t, router, http.MethodPost, getPath(eligibleOrderID), buyerID, `{"rating_value":4,"comment":"ok"}`)
		require.Equal(t, http.StatusCreated, code)
		assert.Equal(t, true, payload["success"])

		code, payload = doRatingRequest(t, router, http.MethodPost, getPath(eligibleOrderID), buyerID, `{"rating_value":1}`)
		require.Equal(t, http.StatusConflict, code)
		assert.Equal(t, "ALREADY_RATED", errorInfo(t, payload)["code"])

		// The just-created rating is now readable by its participants.
		code, payload = doRatingRequest(t, router, http.MethodGet, getPath(eligibleOrderID), buyerID, "")
		require.Equal(t, http.StatusOK, code)
		data, _ := payload["data"].(map[string]any)
		require.NotNil(t, data)
		assert.Equal(t, float64(4), data["rating_value"])
	})
}
