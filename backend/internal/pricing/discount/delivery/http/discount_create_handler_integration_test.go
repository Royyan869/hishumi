//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type stubRoleChecker struct{}

func (stubRoleChecker) IsAdmin(context.Context, uuid.UUID) (bool, error) { return false, nil }
func (stubRoleChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}
func (stubRoleChecker) IsSeller(context.Context, uuid.UUID) (bool, error) { return true, nil }

func createRequestBody(code string) string {
	raw, err := json.Marshal(map[string]any{
		"code":        code,
		"description": "",
		"type":        "percentage",
		"value":       10,
		"applies_to":  "for_sale",
		"valid_until": "2098-12-31T17:00:00.000Z",
	})
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func seedCreateSeller(t *testing.T, tdb *testdb.TestDB, sellerID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, role) VALUES ($1, $2, $3, 'user')`,
			sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@test.local")
		return err
	}))
}

func newCreateRouter(tdb *testdb.TestDB, sellerID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewDiscountHandler(db.NewFromPool(tdb.Pool()), stubRoleChecker{}, zap.NewNop())
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", sellerID) })
	r.POST("/discounts", h.CreateDiscount)
	return r
}

func postCreate(r http.Handler, code string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/discounts", strings.NewReader(createRequestBody(code)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// TestCreateDiscountHandler_CanonicalStorageAndDuplicate409 proves the
// direct-API contract: surrounding whitespace/lowercase input is stored as
// canonical ASCII TRIM+UPPER form, and a canonical duplicate is a consistent 409.
func TestCreateDiscountHandler_CanonicalStorageAndDuplicate409(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	sellerID := uuid.New()
	seedCreateSeller(t, tdb, sellerID)
	r := newCreateRouter(tdb, sellerID)

	w := postCreate(r, "  save10  ")
	require.Equal(t, http.StatusCreated, w.Code)

	var stored string
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT code FROM discounts WHERE seller_id = $1`, sellerID).Scan(&stored)
	}))
	require.Equal(t, "SAVE10", stored)

	dup := postCreate(r, "save10 ")
	require.Equal(t, http.StatusConflict, dup.Code)
	require.Contains(t, dup.Body.String(), "DISCOUNT_CODE_EXISTS")
}

// TestCreateDiscountHandler_InvalidCode400 proves server-side validation of the
// canonical contract on the direct API (not just mobile).
func TestCreateDiscountHandler_InvalidCode400(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	sellerID := uuid.New()
	seedCreateSeller(t, tdb, sellerID)
	r := newCreateRouter(tdb, sellerID)

	for _, bad := range []string{
		"AB", "ABCDEFGHIJKLMNOPQRSTU", "SAV E10",
		"SAVE-10", "SAVE_10", "SAVE10!", "SAVE10/10",
		"ßßß", "ＡＢＣ", "😀😀😀", "\u00A0SAVE10", "SAVE10\u3000",
	} {
		w := postCreate(r, bad)
		require.Equal(t, http.StatusBadRequest, w.Code, "code %q", bad)
		require.Contains(t, w.Body.String(), "INVALID_DISCOUNT_CODE", "code %q", bad)
	}
}

// TestCreateDiscountHandler_ConcurrentCanonicalVariants proves two in-flight
// creates whose codes are canonically identical cannot both become discounts.
func TestCreateDiscountHandler_ConcurrentCanonicalVariants(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	sellerID := uuid.New()
	seedCreateSeller(t, tdb, sellerID)
	r := newCreateRouter(tdb, sellerID)

	codes := []string{"RACE10", " race10 "}
	statuses := make([]int, len(codes))
	var wg sync.WaitGroup
	for i, code := range codes {
		wg.Add(1)
		go func(i int, code string) {
			defer wg.Done()
			statuses[i] = postCreate(r, code).Code
		}(i, code)
	}
	wg.Wait()

	created, conflict := 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflict++
		}
	}
	require.Equal(t, 1, created, "exactly one create must succeed, statuses=%v", statuses)
	require.Equal(t, 1, conflict, "the other must be a 409 duplicate, statuses=%v", statuses)
}
