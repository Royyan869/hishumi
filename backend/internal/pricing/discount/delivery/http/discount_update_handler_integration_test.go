//go:build integration

package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func seedHandlerDiscount(t *testing.T, tdb *testdb.TestDB, sellerID, discountID uuid.UUID, code string, usageCount int) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`,
			sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@test.local"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO discounts (id, code, type, value, min_purchase, applies_to, seller_id, valid_until, total_usage_limit, current_usage_count, is_active) VALUES ($1, $2, 'percentage', 10, 0, 'for_sale', $3, $4, 0, $5, true)`,
			discountID, code, sellerID, time.Now().Add(time.Hour), usageCount)
		return err
	}))
}

func serveUpdateDiscount(t *testing.T, tdb *testdb.TestDB, actorID, discountID uuid.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := NewDiscountHandler(db.NewFromPool(tdb.Pool()), nil, zap.NewNop())

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", actorID) })
	r.PUT("/discounts/:id", h.UpdateDiscount)

	req := httptest.NewRequest(http.MethodPut, "/discounts/"+discountID.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// TestUpdateDiscountHandler_ImmutableFieldAfterUsage_409 proves the HTTP mapping
// of the Owner immutability rule for a discount that has usage.
func TestUpdateDiscountHandler_ImmutableFieldAfterUsage_409(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID, discountID := uuid.New(), uuid.New()
	seedHandlerDiscount(t, tdb, sellerID, discountID, "SAVE10", 1)

	body := `{"code":"RENAMED","description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z"}`
	w := serveUpdateDiscount(t, tdb, sellerID, discountID, body)

	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), "DISCOUNT_FIELD_IMMUTABLE")
}

// TestUpdateDiscountHandler_RegularEditPreservesStatus proves a normal edit
// (no is_active in the payload) never changes the stored status.
func TestUpdateDiscountHandler_RegularEditPreservesStatus(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID, discountID := uuid.New(), uuid.New()
	seedHandlerDiscount(t, tdb, sellerID, discountID, "SAVE10", 0)

	body := `{"code":"SAVE10","description":"Updated","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z"}`
	w := serveUpdateDiscount(t, tdb, sellerID, discountID, body)
	require.Equal(t, http.StatusOK, w.Code)

	var active bool
	var description string
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT is_active, description FROM discounts WHERE id = $1`, discountID).Scan(&active, &description)
	}))
	require.True(t, active, "a regular edit must preserve is_active")
	require.Equal(t, "Updated", description)
}

// TestUpdateDiscountHandler_ExplicitStatusChange proves activation/deactivation
// is an explicit payload action, separate from attribute edits.
func TestUpdateDiscountHandler_ExplicitStatusChange(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID, discountID := uuid.New(), uuid.New()
	seedHandlerDiscount(t, tdb, sellerID, discountID, "SAVE10", 0)

	body := `{"code":"SAVE10","description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z","is_active":false}`
	w := serveUpdateDiscount(t, tdb, sellerID, discountID, body)
	require.Equal(t, http.StatusOK, w.Code)

	var active bool
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT is_active FROM discounts WHERE id = $1`, discountID).Scan(&active)
	}))
	require.False(t, active)
}

// TestUpdateDiscountHandler_NonOwnerIsForbidden_403 proves the ownership guard
// still rejects a non-owner before any update is applied.
func TestUpdateDiscountHandler_NonOwnerIsForbidden_403(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ownerID, otherID, discountID := uuid.New(), uuid.New(), uuid.New()
	seedHandlerDiscount(t, tdb, ownerID, discountID, "SAVE10", 0)

	body := `{"code":"SAVE10","description":"","type":"percentage","value":10,"applies_to":"for_sale","valid_until":"2098-12-31T17:00:00.000Z"}`
	w := serveUpdateDiscount(t, tdb, otherID, discountID, body)

	require.Equal(t, http.StatusForbidden, w.Code)
}
