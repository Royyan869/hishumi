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
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type discountContextFixture struct {
	sellerID  uuid.UUID
	buyerID   uuid.UUID
	productID uuid.UUID
	forSaleID uuid.UUID
}

func seedDiscountContextFixture(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	price int64,
	stock int,
	minPurchase int64,
) discountContextFixture {
	t.Helper()
	f := discountContextFixture{
		sellerID:  uuid.New(),
		buyerID:   uuid.New(),
		productID: uuid.New(),
		forSaleID: uuid.New(),
	}
	for _, id := range []uuid.UUID{f.sellerID, f.buyerID} {
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, role, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', 'user', NOW(), NOW())
		`, id, "fb-"+id.String(), id.String()+"@test.invalid")
		require.NoError(t, err)
	}
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, selling_surface, created_at, updated_at)
		VALUES ($1, $2, 'Koi', 'desc', '[]', 'kohaku', 'unknown', '1_3_days', 'for_sale', NOW(), NOW())
	`, f.productID, f.sellerID)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, negotiation_enabled, status, published_at, quantity_available, created_at, updated_at,
			inventory_model)
		VALUES ($1, $2, $3, $4, false, 'active', NOW(), $5, NOW(), NOW(),
			'inventory')
	`, f.forSaleID, f.productID, f.sellerID, price, stock)
	require.NoError(t, err)

	code := "SAVE" + strings.ToUpper(f.forSaleID.String()[:6])
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO discounts (id, code, type, value, min_purchase, applies_to, seller_id, valid_until, total_usage_limit, current_usage_count, is_active)
		VALUES ($1, $2, 'percentage', 10, $3, 'for_sale', $4, $5, 0, 0, true)
	`, uuid.New(), code, minPurchase, f.sellerID, time.Now().Add(time.Hour))
	require.NoError(t, err)
	return f
}

func newDiscountValidationRouter(tdb *testdb.TestDB, buyerID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewDiscountHandler(db.NewFromPool(tdb.Pool()), nil, zap.NewNop())
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", buyerID) })
	r.POST("/discounts/validate", h.ValidateDiscount)
	return r
}

func discountCodeFor(forSaleID uuid.UUID) string {
	return "SAVE" + strings.ToUpper(forSaleID.String()[:6])
}

func TestValidateDiscountHandler_ResolvesSellerAndSubtotalWithoutAddress(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	f := seedDiscountContextFixture(t, ctx, tdb, 125000, 5, 0)
	r := newDiscountValidationRouter(tdb, f.buyerID)

	raw, err := json.Marshal(map[string]any{
		"code":        discountCodeFor(f.forSaleID),
		"source_type": "for_sale",
		"source_id":   f.forSaleID.String(),
		"quantity":    3,
	})
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/discounts/validate", strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "address")
	require.NotContains(t, w.Body.String(), "shipping")

	var payload struct {
		Data struct {
			Valid                   bool   `json:"valid"`
			SellerID                string `json:"seller_id"`
			UnitPrice               int64  `json:"unit_price"`
			Quantity                int    `json:"quantity"`
			Subtotal                int64  `json:"subtotal"`
			DiscountAmount          int64  `json:"discount_amount"`
			DiscountedProductAmount int64  `json:"discounted_product_amount"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	require.True(t, payload.Data.Valid)
	require.Equal(t, f.sellerID.String(), payload.Data.SellerID)
	require.Equal(t, int64(125000), payload.Data.UnitPrice)
	require.Equal(t, 3, payload.Data.Quantity)
	require.Equal(t, int64(375000), payload.Data.Subtotal)
	require.Equal(t, int64(37500), payload.Data.DiscountAmount)
	require.Equal(t, int64(337500), payload.Data.DiscountedProductAmount)
}

func TestValidateDiscountHandler_MinPurchaseUsesProductSubtotal(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	f := seedDiscountContextFixture(t, ctx, tdb, 100000, 5, 250000)
	r := newDiscountValidationRouter(tdb, f.buyerID)

	raw, err := json.Marshal(map[string]any{
		"code":        discountCodeFor(f.forSaleID),
		"source_type": "for_sale",
		"source_id":   f.forSaleID.String(),
		"quantity":    1, // P=100000 < 250000
	})
	require.NoError(t, err)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/discounts/validate", strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "MIN_PURCHASE_NOT_MET")
	require.NotContains(t, w.Body.String(), "minimum purchase not met (required")
}
