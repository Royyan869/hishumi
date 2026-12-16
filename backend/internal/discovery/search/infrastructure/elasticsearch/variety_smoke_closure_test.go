//go:build integration

package elasticsearch_test

// SMOKE TEST — Variety domain closure (final).
//
// End-to-end on real PostgreSQL + Elasticsearch:
//  1. Seed For Sale with master Variety + one with Custom
//  2. Seed Auction with master Variety + one with Custom
//  3. Each is found via Search exact-match filter
//  4. Product source (variety_id / variety_custom) is preserved when
//     Update is called with unchanged source — the path Relist uses.
//
// Uses the real repository/service paths the HTTP handlers call.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	searchEntity "github.com/hishumi/backend/internal/discovery/search/entity"
	searchRepoImpl "github.com/hishumi/backend/internal/discovery/search/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func smokeStrPtr(s string) *string { return &s }

func seedSmokeMaster(t *testing.T, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := tdb.Pool().QueryRow(context.Background(), `
		INSERT INTO varieties (slug, display_name, sort_order)
		VALUES ('smoke-kohaku', 'SmokeKohaku', 950)
		ON CONFLICT (slug) DO UPDATE SET display_name = EXCLUDED.display_name
		RETURNING id
	`).Scan(&id)
	require.NoError(t, err)
	return id
}

func seedSmokeSeller(t *testing.T, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW())
	`, id, "fb-"+id.String(), id.String()+"@smoke.invalid")
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
	`, uuid.New(), id, "smoke-"+id.String()[:8])
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO seller_subscriptions
			(id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
		VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '30 days', 30, 0, 'IDR', gen_random_uuid(), NOW(), NOW())
	`, uuid.New(), id)
	require.NoError(t, err)
	return id
}

func seedSmokeProduct(
	t *testing.T, tdb *testdb.TestDB,
	sellerID uuid.UUID, title string,
	varietyID *uuid.UUID, varietyCustom *string,
) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, variety_id, variety_custom, gender, preparation_time)
		VALUES ($1, $2, $3, '', $4, $5, 'unknown', '1_3_days')
	`, productID, sellerID, title, varietyID, varietyCustom)
	require.NoError(t, err)
	return productID
}

func seedSmokeForSale(t *testing.T, tdb *testdb.TestDB, sellerID, productID uuid.UUID) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, quantity_available, created_at, updated_at,
			inventory_model, province_id, city_id)
		VALUES (gen_random_uuid(), $1, $2, 100000, 'active', 1, NOW(), NOW(),
			'unique', '31', '3171')
	`, productID, sellerID)
	require.NoError(t, err)
}

func seedSmokeAuction(t *testing.T, tdb *testdb.TestDB, sellerID, productID uuid.UUID) {
	t.Helper()
	// Verify seller exists before insert (FK guard).
	var sellerExists bool
	err := tdb.Pool().QueryRow(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM users WHERE id = $1)`, sellerID,
	).Scan(&sellerExists)
	require.NoError(t, err)
	require.True(t, sellerExists, "seller %s must exist before auction insert", sellerID)

	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, current_bid, start_at, end_at, status, created_at, updated_at, province_id, city_id)
		VALUES (gen_random_uuid(), $1, $2, 10000, 1000, 50000, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour', 'scheduled', NOW(), NOW(), '31', '3171')
	`, sellerID, productID)
	require.NoError(t, err)
}

func TestSmoke_VarietyDomainClosure(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())
	prodRepo := productRepoImpl.NewProductRepository()

	seller := seedSmokeSeller(t, tdb)
	masterID := seedSmokeMaster(t, tdb)

	// ── 1. For Sale master + custom ──────────────────────────────────
	fsMasterProd := seedSmokeProduct(t, tdb, seller, "Smoke FS Master", &masterID, nil)
	fsCustomProd := seedSmokeProduct(t, tdb, seller, "Smoke FS Custom", nil, smokeStrPtr("SmokeCustomVar"))
	seedSmokeForSale(t, tdb, seller, fsMasterProd)
	seedSmokeForSale(t, tdb, seller, fsCustomProd)

	// ── 2. Auction master + custom ───────────────────────────────────
	aucMasterProd := seedSmokeProduct(t, tdb, seller, "Smoke Auc Master", &masterID, nil)
	aucCustomProd := seedSmokeProduct(t, tdb, seller, "Smoke Auc Custom", nil, smokeStrPtr("SmokeCustomVar"))
	seedSmokeAuction(t, tdb, seller, aucMasterProd)
	seedSmokeAuction(t, tdb, seller, aucCustomProd)

	reconcileForSale(t, tdb, ui)
	reconcileAuctions(t, tdb, ui)
	time.Sleep(500 * time.Millisecond)

	// ── 3. Search exact-match ────────────────────────────────────────
	masterName := "SmokeKohaku"
	customName := "SmokeCustomVar"

	// For Sale — master
	fsRepo := searchRepoImpl.NewSearchRepository(nil, ui, nil)
	var fsMasterHits []*searchEntity.ForSalePreview
	err := database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		fsMasterHits, _, e = fsRepo.SearchForSales(ctx, tx, searchEntity.ForSaleSearchFilters{
			Query: "smoke", Limit: 20, Varieties: []string{masterName},
		})
		return e
	})
	require.NoError(t, err)
	require.Len(t, fsMasterHits, 1, "For Sale master exact-match")
	require.Equal(t, "Smoke FS Master", fsMasterHits[0].Title)

	// For Sale — custom
	var fsCustomHits []*searchEntity.ForSalePreview
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		fsCustomHits, _, e = fsRepo.SearchForSales(ctx, tx, searchEntity.ForSaleSearchFilters{
			Query: "smoke", Limit: 20, Varieties: []string{customName},
		})
		return e
	})
	require.NoError(t, err)
	require.Len(t, fsCustomHits, 1, "For Sale custom exact-match")
	require.Equal(t, "Smoke FS Custom", fsCustomHits[0].Title)

	// Auction — master
	aucRepo := searchRepoImpl.NewSearchRepository(nil, nil, ui)
	var aucMasterHits []*searchEntity.AuctionPreview
	var total int
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		aucMasterHits, total, e = aucRepo.SearchAuctions(ctx, tx, searchEntity.SearchFilters{
			Query: "smoke", Limit: 20, Varieties: []string{masterName},
		})
		return e
	})
	require.NoError(t, err)
	require.Equal(t, 1, total, "Auction master exact-match total")
	require.Equal(t, "Smoke Auc Master", aucMasterHits[0].Title)

	// Auction — custom
	var aucCustomHits []*searchEntity.AuctionPreview
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		aucCustomHits, total, e = aucRepo.SearchAuctions(ctx, tx, searchEntity.SearchFilters{
			Query: "smoke", Limit: 20, Varieties: []string{customName},
		})
		return e
	})
	require.NoError(t, err)
	require.Equal(t, 1, total, "Auction custom exact-match total")
	require.Equal(t, "Smoke Auc Custom", aucCustomHits[0].Title)

	// Substring must NOT match
	partial := "Smoke"
	var fsPartial []*searchEntity.ForSalePreview
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		fsPartial, _, e = fsRepo.SearchForSales(ctx, tx, searchEntity.ForSaleSearchFilters{
			Query: "smoke", Limit: 20, Varieties: []string{partial},
		})
		return e
	})
	require.NoError(t, err)
	require.Empty(t, fsPartial, "substring must not match")

	// ── 4. Relist source preservation ────────────────────────────────
	// Load master product, Update with unchanged source → source preserved.
	// This is the exact path Auction Relist uses (GetByID → patch → Update).
	var masterProduct *productEntity.Product
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		masterProduct, e = prodRepo.GetByID(ctx, tx, aucMasterProd)
		return e
	})
	require.NoError(t, err)
	require.NotNil(t, masterProduct.VarietyID)
	require.Nil(t, masterProduct.VarietyCustom)

	// Simulate Relist with nil variety change (source untouched).
	masterProduct.UpdatedAt = time.Now()
	err = database.WithTx(ctx, func(tx db.Tx) error {
		return prodRepo.Update(ctx, tx, masterProduct)
	})
	require.NoError(t, err)

	// Re-read: source unchanged.
	var after *productEntity.Product
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		after, e = prodRepo.GetByID(ctx, tx, aucMasterProd)
		return e
	})
	require.NoError(t, err)
	require.NotNil(t, after.VarietyID, "master source preserved after Update")
	require.Nil(t, after.VarietyCustom)
	require.Equal(t, masterID, *after.VarietyID)

	// Same for custom product.
	var customProduct *productEntity.Product
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		customProduct, e = prodRepo.GetByID(ctx, tx, aucCustomProd)
		return e
	})
	require.NoError(t, err)
	require.Nil(t, customProduct.VarietyID)
	require.NotNil(t, customProduct.VarietyCustom)

	customProduct.UpdatedAt = time.Now()
	err = database.WithTx(ctx, func(tx db.Tx) error {
		return prodRepo.Update(ctx, tx, customProduct)
	})
	require.NoError(t, err)

	err = database.WithTx(ctx, func(tx db.Tx) error {
		var e error
		after, e = prodRepo.GetByID(ctx, tx, aucCustomProd)
		return e
	})
	require.NoError(t, err)
	require.Nil(t, after.VarietyID, "custom source preserved after Update")
	require.NotNil(t, after.VarietyCustom)
	require.Equal(t, "SmokeCustomVar", *after.VarietyCustom)
}
