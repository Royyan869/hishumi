//go:build integration

package elasticsearch_test

// RUNTIME PROOF — Variety exact-match filter on real PostgreSQL + ES.
// Seeds master and Custom products, reconciles, and proves:
//   - master name exact-match finds the master product only
//   - custom name exact-match finds the custom product only
//   - substring name does NOT match a different variety
//   - For Sale and Auction behave consistently

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/pkg/testdb"
)

func seedVarietyProofMaster(t *testing.T, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := tdb.Pool().QueryRow(context.Background(), `
		INSERT INTO varieties (slug, display_name, sort_order)
		VALUES ('proof-kohaku', 'ProofKohaku', 900)
		ON CONFLICT (slug) DO UPDATE SET display_name = EXCLUDED.display_name
		RETURNING id
	`).Scan(&id)
	require.NoError(t, err)
	return id
}

func seedVarietyProofProduct(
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

func seedVarietyProofForSale(t *testing.T, tdb *testdb.TestDB, sellerID, productID uuid.UUID) uuid.UUID {
	t.Helper()
	forSaleID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, quantity_available, created_at, updated_at,
			inventory_model, province_id, city_id)
		VALUES ($1, $2, $3, 100000, 'active', 1, NOW(), NOW(),
			'unique', '31', '3171')
	`, forSaleID, productID, sellerID)
	require.NoError(t, err)
	return forSaleID
}

func seedVarietyProofAuction(t *testing.T, tdb *testdb.TestDB, sellerID, productID uuid.UUID) uuid.UUID {
	t.Helper()
	auctionID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, current_bid, start_at, end_at, status, created_at, updated_at, province_id, city_id)
		VALUES ($1, $2, $3, 10000, 1000, 50000, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour', 'scheduled', NOW(), NOW(), '31', '3171')
	`, auctionID, sellerID, productID)
	require.NoError(t, err)
	return auctionID
}

func TestIntegration_VarietyExactMatchFilter(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "variety-proof-seller", "active")
	masterID := seedVarietyProofMaster(t, tdb)

	// Master product for For Sale: variety_id points at master.
	masterFS := seedVarietyProofProduct(t, tdb, seller, "VProof MasterItem", &masterID, nil)
	seedVarietyProofForSale(t, tdb, seller, masterFS)

	// Master product for Auction (separate product — selling-surface exclusivity).
	masterAuc := seedVarietyProofProduct(t, tdb, seller, "VProof MasterItem", &masterID, nil)
	seedVarietyProofAuction(t, tdb, seller, masterAuc)

	// Custom product for For Sale: variety_custom = ProofCustomName.
	customName := "ProofCustomName"
	customFS := seedVarietyProofProduct(t, tdb, seller, "VProof CustomItem", nil, &customName)
	seedVarietyProofForSale(t, tdb, seller, customFS)

	// Custom product for Auction.
	customAuc := seedVarietyProofProduct(t, tdb, seller, "VProof CustomItem", nil, &customName)
	seedVarietyProofAuction(t, tdb, seller, customAuc)

	// Substring trap: custom name that contains "Proof" as prefix but is
	// a different full name — must NOT match "ProofKohaku" or "ProofCustomName".
	subName := "ProofZzz"
	subFS := seedVarietyProofProduct(t, tdb, seller, "VProof SubItem", nil, &subName)
	seedVarietyProofForSale(t, tdb, seller, subFS)
	subAuc := seedVarietyProofProduct(t, tdb, seller, "VProof SubItem", nil, &subName)
	seedVarietyProofAuction(t, tdb, seller, subAuc)

	reconcileForSale(t, tdb, ui)
	reconcileAuctions(t, tdb, ui)

	// Allow ES refresh.
	time.Sleep(500 * time.Millisecond)

	// ── For Sale: master exact-match ──────────────────────────────────
	masterName := "ProofKohaku"
	fsMaster, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "vproof", Limit: 50, Varieties: []string{masterName},
	})
	require.NoError(t, err)
	require.Len(t, fsMaster, 1, "master exact-match must find exactly the master product")
	require.Equal(t, "VProof MasterItem", fsMaster[0].Title)

	// ── For Sale: custom exact-match ──────────────────────────────────
	fsCustom, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "vproof", Limit: 50, Varieties: []string{customName},
	})
	require.NoError(t, err)
	require.Len(t, fsCustom, 1, "custom exact-match must find exactly the custom product")
	require.Equal(t, "VProof CustomItem", fsCustom[0].Title)

	// ── For Sale: substring must NOT match ────────────────────────────
	partial := "Proof"
	fsPartial, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "vproof", Limit: 50, Varieties: []string{partial},
	})
	require.NoError(t, err)
	require.Empty(t, fsPartial, "substring 'Proof' must NOT match ProofKohaku or ProofCustomName")

	// ── For Sale: no filter returns all three ─────────────────────────
	fsAll, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "vproof", Limit: 50,
	})
	require.NoError(t, err)
	require.Len(t, fsAll, 3, "no variety filter returns all three")

	// ── Auction: master exact-match ───────────────────────────────────
	aucMaster, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{
		Query: "vproof", Limit: 50, Varieties: []string{masterName},
	})
	require.NoError(t, err)
	require.Equal(t, 1, total, "auction master exact-match total")
	require.Len(t, aucMaster, 1)
	require.Equal(t, "VProof MasterItem", aucMaster[0].Title)

	// ── Auction: custom exact-match ───────────────────────────────────
	aucCustom, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{
		Query: "vproof", Limit: 50, Varieties: []string{customName},
	})
	require.NoError(t, err)
	require.Equal(t, 1, total, "auction custom exact-match total")
	require.Len(t, aucCustom, 1)
	require.Equal(t, "VProof CustomItem", aucCustom[0].Title)

	// ── Auction: substring must NOT match ─────────────────────────────
	_, total, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{
		Query: "vproof", Limit: 50, Varieties: []string{partial},
	})
	require.NoError(t, err)
	require.Equal(t, 0, total, "substring 'Proof' must NOT match on auctions either")

	// ── Auction: no filter returns all three ──────────────────────────
	_, total, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{
		Query: "vproof", Limit: 50,
	})
	require.NoError(t, err)
	require.Equal(t, 3, total, "no variety filter returns all three auctions")
}
