//go:build integration

package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newLookupRouter(tdb *testdb.TestDB, userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewDiscountHandler(db.NewFromPool(tdb.Pool()), nil, zap.NewNop())
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", userID) })
	r.GET("/discounts/code/:code", h.GetDiscountByCode)
	r.POST("/discounts/validate", h.ValidateDiscount)
	return r
}

// TestGetDiscountByCodeHandler_InvalidInput400 proves a contract violation on
// the lookup endpoint is an invalid-input response before any query, not a
// disguised "not found".
func TestGetDiscountByCodeHandler_InvalidInput400(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	r := newLookupRouter(tdb, uuid.New())

	for _, code := range []string{"AB", "SAVE-10", "SAVE_10", "SAVE10!", "ßßß", "ＡＢＣ", "😀😀😀"} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/discounts/code/"+url.PathEscape(code), nil)
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusBadRequest, w.Code, "code %q", code)
		require.Contains(t, w.Body.String(), "INVALID_DISCOUNT_CODE", "code %q", code)
	}

	// A syntactically valid, unknown code is still a 404.
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/discounts/code/UNKNOWN1", nil)
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusNotFound, w.Code)
}

// TestValidateDiscountHandler_InvalidInput400 proves buyer validation uses the
// same invalid-input response for a contract violation.
func TestValidateDiscountHandler_InvalidInput400(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	r := newLookupRouter(tdb, uuid.New())

	for _, code := range []string{"AB", "SAV E10", "SAVE-10", "SAVE_10", "SAVE10!", "ßßß", "\u00A0SAVE10"} {
		raw, err := json.Marshal(map[string]any{
			"code":        code,
			"source_type": "for_sale",
			"source_id":   uuid.New().String(),
			"quantity":    1,
		})
		require.NoError(t, err)

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/discounts/validate", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusBadRequest, w.Code, "code %q", code)
		require.Contains(t, w.Body.String(), "INVALID_DISCOUNT_CODE", "code %q", code)
		require.NotContains(t, w.Body.String(), "ValidateDiscountRequest", "code %q", code)
	}
}

// TestValidateDiscountHandler_InvalidContext400 proves the request contract is
// backend-resolved: missing/unknown sale-surface identity is a safe business
// response, not a leaked binding error.
func TestValidateDiscountHandler_InvalidContext400(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	r := newLookupRouter(tdb, uuid.New())

	for _, body := range []string{
		`{"code":"SAVE10","source_id":"not-a-uuid","quantity":1,"source_type":"for_sale"}`,
		`{"code":"SAVE10","source_type":"shipping","source_id":"` + uuid.New().String() + `","quantity":1}`,
		`{"code":"SAVE10","source_type":"for_sale","source_id":"` + uuid.New().String() + `"}`,
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/discounts/validate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusBadRequest, w.Code, "body %s", body)
		require.Contains(t, w.Body.String(), "INVALID_DISCOUNT_REQUEST", "body %s", body)
		require.NotContains(t, w.Body.String(), "ValidateDiscountRequest", "body %s", body)
	}
}
