//go:build integration

package query_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	commercequery "github.com/hishumi/backend/internal/commerce/query"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestOwnerQueryContracts_PromotionFacts(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	now := time.Now()

	seedUser := func(accountStatus string, deleted bool) uuid.UUID {
		id := uuid.New()
		var deletedAt *time.Time
		if deleted {
			deletedAt = &now
		}
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, account_status, deleted_at, created_at, updated_at, role)
			VALUES ($1, $2, $3, $4, $5, NOW(), NOW(), 'user')
		`, id, "fb-"+id.String()[:8], id.String()+"@query.test", accountStatus, deletedAt)
		require.NoError(t, err)
		return id
	}
	seedSeller := func(accountStatus string, deleted bool) uuid.UUID {
		seller := seedUser(accountStatus, deleted)
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO seller_profiles (id, user_id, store_name, tier)
			VALUES ($1, $2, 'Query Store', 'basic')
		`, uuid.New(), seller)
		require.NoError(t, err)
		_, err = tdb.Pool().Exec(ctx, `
			INSERT INTO seller_subscriptions
				(id, user_id, status, started_at, expires_at, duration_days, amount_paid, payment_id, created_at, updated_at)
			VALUES ($1, $2, 'active', $3, $4, 30, 0, $5, NOW(), NOW())
		`, uuid.New(), seller, now.Add(-time.Hour), now.Add(24*time.Hour), uuid.New())
		require.NoError(t, err)
		return seller
	}
	seedListing := func(seller uuid.UUID, visibility string, recipientIDs ...uuid.UUID) uuid.UUID {
		productID := uuid.New()
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
			VALUES ($1, $2, 'Query Koi', 'desc', '["https://cdn.test/query.jpg"]'::jsonb, 'Kohaku', 'unknown', '1_3_days', NOW(), NOW())
		`, productID, seller)
		require.NoError(t, err)
		saleID := uuid.New()
		var recipient *uuid.UUID
		if len(recipientIDs) > 0 {
			recipient = &recipientIDs[0]
		}
		_, err = tdb.Pool().Exec(ctx, `
			INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, visibility, recipient_buyer_id, quantity_available, inventory_model, created_at, updated_at)
			VALUES ($1, $2, $3, 10000, 'active', $4, $5, 1, 'inventory', NOW(), NOW())
		`, saleID, productID, seller, visibility, recipient)
		require.NoError(t, err)
		return saleID
	}

	activeSeller := seedSeller("active", false)
	buyer := seedUser("active", false)
	publicSale := seedListing(activeSeller, "public")
	privateSale := seedListing(activeSeller, "private", buyer)
	suspendedSeller := seedSeller("suspended", false)
	suspendedSale := seedListing(suspendedSeller, "public")

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO canonical_geographies (code, level, name, parent_code, created_at) VALUES
			('31', 'province', 'DKI Jakarta', NULL, NOW()),
			('3171', 'regency', 'Jakarta Pusat', '31', NOW()),
			('317101', 'district', 'Gambir', '3171', NOW()),
			('317101001', 'village', 'Gambir', '317101', NOW())
		ON CONFLICT (code) DO NOTHING
	`)
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO addresses (
			id, user_id, nickname, province_id, city_id, district_id, village_id,
			province_name, city_name, district_name, village_name,
			street_address, postal_code,
			is_primary, is_available_for_checkout, created_at, updated_at
		) VALUES (
			$1, $2, 'Home', '31', '3171', '317101', '317101001',
			'DKI Jakarta', 'Jakarta Pusat', 'Gambir', 'Gambir',
			'Jl Test', '10110',
			true, true, NOW(), NOW()
		)
	`, uuid.New(), activeSeller)
	require.NoError(t, err)

	dbConn := db.NewFromPool(tdb.Pool())
	identityReader := identityquery.NewPostgresReader(dbConn)
	commerceReader := commercequery.NewPostgresReader(dbConn, identityReader)

	cards, err := commerceReader.GetPublicForSaleCards(ctx, []uuid.UUID{publicSale, privateSale, suspendedSale})
	require.NoError(t, err)
	require.Contains(t, cards, publicSale)
	require.NotContains(t, cards, privateSale, "private listing must not hydrate")
	require.NotContains(t, cards, suspendedSale, "suspended seller listing must not hydrate")

	governance, err := commerceReader.GetSellerGovernanceFacts(ctx, nil, []uuid.UUID{activeSeller})
	require.NoError(t, err)
	require.True(t, governance[activeSeller].HasSellerProfile)
	require.True(t, governance[activeSeller].HasSubscription)
	require.True(t, governance[activeSeller].HasActiveSubscription)
	require.Equal(t, "active", governance[activeSeller].SubscriptionStatus)

	cityID, hasPrimary, err := identityReader.GetPrimaryCheckoutCity(ctx, nil, activeSeller)
	require.NoError(t, err)
	require.True(t, hasPrimary)
	require.Equal(t, "3171", cityID)

	primaryGeo, err := identityReader.GetPrimaryAddressGeography(ctx, nil, activeSeller)
	require.NoError(t, err)
	require.NotNil(t, primaryGeo)
	require.Equal(t, "31", primaryGeo.ProvinceID)
	require.Equal(t, "3171", primaryGeo.CityID)
	require.Equal(t, "Jakarta Pusat", primaryGeo.CityName)

	facts, err := commerceReader.GetForSaleOperabilityFacts(ctx, nil, publicSale, false)
	require.NoError(t, err)
	require.NotNil(t, facts)
	require.Equal(t, activeSeller, facts.SellerID)
	require.Equal(t, "public", facts.Visibility)
}

// The canonical authority fact is "any in-window active interval", not "the
// latest subscription row". A seller whose latest row is expired but who still
// has an in-window active interval must resolve HasActiveSubscription=true,
// matching RoleCheckerDB/seller.SellerAuthorityVerdict.
func TestOwnerQueryContracts_SellerGovernanceCanonicalActiveInterval(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	now := time.Now()

	sellerID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, sellerID, "fb-"+sellerID.String()[:8], sellerID.String()+"@query.test")
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (id, user_id, store_name, tier)
		VALUES ($1, $2, 'Canonical Store', 'basic')
	`, uuid.New(), sellerID)
	require.NoError(t, err)
	// Older in-window active interval.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions
			(id, user_id, status, started_at, expires_at, duration_days, amount_paid, payment_id, created_at, updated_at)
		VALUES ($1, $2, 'active', $3, $4, 30, 0, $5, NOW() - INTERVAL '1 day', NOW())
	`, uuid.New(), sellerID, now.Add(-time.Hour), now.Add(24*time.Hour), uuid.New())
	require.NoError(t, err)
	// Newer expired row must not erase the active interval.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions
			(id, user_id, status, started_at, expires_at, duration_days, amount_paid, payment_id, created_at, updated_at)
		VALUES ($1, $2, 'expired', $3, $4, 30, 0, $5, NOW(), NOW())
	`, uuid.New(), sellerID, now.Add(-48*time.Hour), now.Add(-24*time.Hour), uuid.New())
	require.NoError(t, err)

	dbConn := db.NewFromPool(tdb.Pool())
	identityReader := identityquery.NewPostgresReader(dbConn)
	commerceReader := commercequery.NewPostgresReader(dbConn, identityReader)

	governance, err := commerceReader.GetSellerGovernanceFacts(ctx, nil, []uuid.UUID{sellerID})
	require.NoError(t, err)
	require.True(t, governance[sellerID].HasSellerProfile)
	require.True(t, governance[sellerID].HasSubscription)
	require.True(t, governance[sellerID].HasActiveSubscription,
		"canonical authority is any in-window active interval, not the latest row")
}
