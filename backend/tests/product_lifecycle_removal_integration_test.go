//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctioninfra "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	fpsinfra "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// TestMigration000044_UpDownReplay verifies products.status/products.sold_at /
// idx_products_status / product_status_enum are gone in the canonical baseline
// (the former 000044 purge is folded into 000001).
func TestMigration000044_UpDownReplay(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t) // canonical baseline (000044 end-state folded in)
	defer cleanup()
	ctx := context.Background()
	pool := tdb.Pool()

	columnExists := func(column string) bool {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM information_schema.columns
				WHERE table_name = 'products' AND column_name = $1
			)
		`, column).Scan(&exists))
		return exists
	}
	typeExists := func() bool {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM pg_type WHERE typname = 'product_status_enum')`).Scan(&exists))
		return exists
	}
	indexExists := func() bool {
		var exists bool
		require.NoError(t, pool.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM pg_indexes WHERE indexname = 'idx_products_status')`).Scan(&exists))
		return exists
	}

	// Post-up state (SetupDB ran the canonical baseline).
	require.False(t, columnExists("status"))
	require.False(t, columnExists("sold_at"))
	require.False(t, indexExists())
	require.False(t, typeExists())
}

// TestFpsCatalog_SurvivesProductLifecycleRemoval proves the buyer FPS catalog
// and search visibility are driven solely by fps.status='active' (the
// redundant p.status='available' gate is gone) against real Postgres.
func TestFpsCatalog_SurvivesProductLifecycleRemoval(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
		`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@test.invalid")
		return err
	}))
	// Active market authority: the Oct 2026 read-side hide excludes listings
	// from sellers without a live subscription interval. payment_id is NOT NULL
	// in the canonical schema (no FK) — synthetic reference, same as the
	// role_checker fixture pattern.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO seller_subscriptions (id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
			VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '365 days', 365, 0, 'IDR', $3, NOW(), NOW())
		`, uuid.New(), sellerID, uuid.New())
		return err
	}))

	seedProductAndSale := func(status string) (uuid.UUID, uuid.UUID) {
		productID := uuid.New()
		saleID := uuid.New()
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			if _, err := tx.Exec(ctx, `
				INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
				VALUES ($1, $2, 'Kohaku', 'desc', '[]'::jsonb, 'Kohaku', 'unknown', '1_3_days', NOW(), NOW())
			`, productID, sellerID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, negotiation_enabled, status, quantity_available, created_at, updated_at,
			inventory_model)
				VALUES ($1, $2, $3, 100000, false, $4, 1, NOW(), NOW(),
			'unique')
			`, saleID, productID, sellerID, status)
			return err
		}))
		return productID, saleID
	}

	activeProduct, activeSale := seedProductAndSale("active")
	_, withdrawnSale := seedProductAndSale("withdrawn")

	// Location mirror: the search re-validation requires province/city, which
	// the addresses mirror trigger populates from the seller's primary
	// checkout address. Seed one so the fixture mirrors a located seller.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO addresses (id, user_id, nickname, province_id, province_name,
				city_id, city_name, district_id, district_name, village_id, village_name,
				street_address, postal_code, is_primary, is_available_for_checkout)
			VALUES (gen_random_uuid(), $1, 'Toko', '11', 'Aceh',
				'1101', 'Kabupaten Aceh Selatan', '110101', 'Bakongan', '1101012001', 'Keude Bakongan',
				'Jl. Fixture 1', '23773', true, true)
		`, sellerID)
		return err
	}))

	repo := fpsinfra.NewForSaleRepository()

	// GetPublic: only the active FPS is visible — no product-status gate.
	visitedActive := false
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sales, err := repo.GetPublic(ctx, tx, 20, 0)
		if err != nil {
			return err
		}
		for _, s := range sales {
			if s.ID == activeSale {
				visitedActive = true
			} else {
				return &identityLeakError{id: s.ID.String()}
			}
		}
		return nil
	}))
	require.True(t, visitedActive, "active fixed-price sale must be listed in GetPublic")
	require.True(t, activeProduct != uuid.Nil)

	// Search: same authority — fps.status='active' only. The canonical
	// Search domain (internal/discovery/search, SearchForSales) serves
	// engine candidates and re-validates eligibility in PostgreSQL; the
	// fixture engine presents BOTH surfaces (as a stale index would), so
	// the withdrawn sale must be rejected by the database gate alone.
	previews := searchForSalesFixture(t, ctx, tdb,
		forSaleCandidatesFromDB(t, ctx, tdb, activeSale, withdrawnSale))
	gotIDs := previewSaleIDs(previews)
	require.Contains(t, gotIDs, activeSale, "active fixed-price sale must be returned by Search")
	require.NotContains(t, gotIDs, withdrawnSale,
		"withdrawn fixed-price sale must be rejected by Search validation")

	// Auction marketplace still exposes an active auction (auction queries never
	// depended on product status). Uses its OWN product — the active FPS above
	// already occupies its product via the single-active-channel invariant.
	auctionProductID := uuid.New()
	auctionID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
			VALUES ($1, $2, 'Auction Koi', 'desc', '[]'::jsonb, 'Kohaku', 'unknown', '1_3_days', NOW(), NOW())
		`, auctionProductID, sellerID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO auctions (id, seller_id, product_id,
				start_price, bid_increment, buy_now_price, start_at, end_at, current_bid, status, created_at, updated_at)
			VALUES ($1, $2, $3, 10000, 1000, NULL, NOW(), NOW() + INTERVAL '24 hours', NULL, 'active', NOW(), NOW())
		`, auctionID, sellerID, auctionProductID)
		return err
	}))
	active := auctionEntity.StatusActive
	auctionRepo := auctioninfra.NewAuctionRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		auctions, err := auctionRepo.List(ctx, tx, auctioninfra.AuctionFilter{Status: &active})
		if err != nil {
			return err
		}
		found := false
		for _, a := range auctions {
			if a.ID == auctionID {
				found = true
			}
		}
		require.True(t, found, "active auction must remain visible in the auction marketplace")
		return nil
	}))
}

// identityLeakError is a sentinel for an unexpected non-active surfaced row.
type identityLeakError struct{ id string }

func (e *identityLeakError) Error() string { return "unexpected row surfaced: " + e.id }
