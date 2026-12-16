//go:build integration

package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	pkgdb "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestIntegration_ForSaleOGUsesCanonicalPublicDiscovery(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := pkgdb.NewFromPool(tdb.Pool())

	seedUser := func() uuid.UUID {
		id := uuid.New()
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
		`, id, "og-for-sale-"+id.String(), id.String()+"@og-for-sale.invalid")
		require.NoError(t, err)
		return id
	}
	seedSeller := func() uuid.UUID {
		id := seedUser()
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO seller_subscriptions (id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
			VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '30 days', 30, 0, 'IDR', $3, NOW(), NOW())
		`, uuid.New(), id, uuid.New())
		require.NoError(t, err)
		return id
	}
	seedForSale := func(sellerID uuid.UUID, visibility string, recipientID *uuid.UUID) uuid.UUID {
		productID, saleID := uuid.New(), uuid.New()
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
			VALUES ($1, $2, 'OG For Sale', 'visibility fixture', '[]'::jsonb, 'Kohaku', 'unknown', '1_3_days', NOW(), NOW())
		`, productID, sellerID)
		require.NoError(t, err)
		_, err = tdb.Pool().Exec(ctx, `
			INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, negotiation_enabled, status, visibility, recipient_buyer_id, quantity_available, inventory_model, created_at, updated_at)
			VALUES ($1, $2, $3, 100000, false, 'active', $4, $5, 1, 'inventory', NOW(), NOW())
		`, saleID, productID, sellerID, visibility, recipientID)
		require.NoError(t, err)
		return saleID
	}

	publicID := seedForSale(seedSeller(), "public", nil)
	privateSeller, recipient := seedSeller(), seedUser()
	privateID := seedForSale(privateSeller, "private", &recipient)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/og/for-sale/:id", NewHandler(appDB).GetForSale)
	preview := func(id uuid.UUID) (int, string) {
		req := httptest.NewRequest(http.MethodGet, "/og/for-sale/"+id.String(), nil)
		req.Host = "hishumi.com"
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	publicCode, publicBody := preview(publicID)
	require.Equal(t, http.StatusOK, publicCode)
	require.Contains(t, publicBody, "OG For Sale", "valid Public listing remains visible in OG/Web preview")
	privateCode, privateBody := preview(privateID)
	require.Equal(t, http.StatusNotFound, privateCode)
	require.NotContains(t, privateBody, "visibility fixture", "Private description must not leak through OG/Web preview")
	require.False(t, strings.Contains(privateBody, "Rp 100000"))
}
