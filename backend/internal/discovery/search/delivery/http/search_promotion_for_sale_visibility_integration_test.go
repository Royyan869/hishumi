//go:build integration

package http

import (
	"context"
	"testing"

	"github.com/google/uuid"
	commercequery "github.com/hishumi/backend/internal/commerce/query"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestIntegration_SearchPromotedForSaleCardsExcludePrivate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seedUser := func() uuid.UUID {
		id := uuid.New()
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
		`, id, "search-for-sale-"+id.String(), id.String()+"@search-for-sale.invalid")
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
			VALUES ($1, $2, 'Search For Sale', 'visibility fixture', '[]'::jsonb, 'Kohaku', 'unknown', '1_3_days', NOW(), NOW())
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

	identityReader := identityquery.NewPostgresReader(db.NewFromPool(tdb.Pool()))
	commerceReader := commercequery.NewPostgresReader(db.NewFromPool(tdb.Pool()), identityReader)
	cards, err := commerceReader.GetPublicForSaleCards(ctx, []uuid.UUID{publicID, privateID})
	require.NoError(t, err)
	require.Contains(t, cards, publicID, "valid Public listing remains eligible for promoted search")
	require.NotContains(t, cards, privateID, "Private listing must not appear in promoted search cards")
}
