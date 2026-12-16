//go:build integration

package elasticsearch_test

// RUNTIME PROOF — Search Price Filter on real PostgreSQL (testdb) and
// real Elasticsearch (ELASTICSEARCH_URL). Seeds, reconciles through the
// real worker, and asserts through the real repository path (the same
// path the HTTP handler uses after ShouldBindQuery).
//
// Owner contract:
//   - For Sale: for_sales.price_per_unit (inclusive min/max).
//   - Auction: auctions.current_bid ONLY (Bid Saat Ini); current_bid
//     IS NULL does not match when a bound is present (no Start Price
//     fallback); never buy_now_price.
//   - Filtering happens before total / pagination.
//   - Engine down → entity.ErrSearchUnavailable (→ 503), no SQL fallback.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/discovery/search/entity"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	searchRepoImpl "github.com/hishumi/backend/internal/discovery/search/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func i64(v int64) *int64 { return &v }

// seedForSaleAtPrice creates an active for_sale at an explicit
// price_per_unit (the canonical For Sale listing price).
func seedForSaleAtPrice(
	t *testing.T,
	tdb *testdb.TestDB,
	sellerID uuid.UUID,
	title string,
	price int64,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, variety_custom, gender, media_urls, certificates, preparation_time, created_at, updated_at)
		VALUES ($1, $2, $3, '', 'Kohaku', 'unknown', '[]'::jsonb, ARRAY[]::text[], '1_3_days'::preparation_time_enum, $4, $4)
	`, productID, sellerID, title, createdAt)
	require.NoError(t, err)
	forSaleID := uuid.New()
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, quantity_available, created_at, updated_at,
			inventory_model, province_id, city_id)
		VALUES ($1, $2, $3, $4, 'active', 1, $5, $5,
			'unique', '31', '3171')
	`, forSaleID, productID, sellerID, price, createdAt)
	require.NoError(t, err)
	return forSaleID
}

// seedAuctionWithCurrentBid creates a scheduled auction with an explicit
// current_bid (nil = no bids yet). Buy Now is set far away so a wrong
// filter source would be detected.
func seedAuctionWithCurrentBid(
	t *testing.T,
	tdb *testdb.TestDB,
	sellerID uuid.UUID,
	title string,
	startPrice, currentBid *int64,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, variety_custom, gender, media_urls, certificates, preparation_time, created_at, updated_at)
		VALUES ($1, $2, $3, '', 'Kohaku', 'unknown', '[]'::jsonb, ARRAY[]::text[], '1_3_days'::preparation_time_enum, $4, $4)
	`, productID, sellerID, title, createdAt)
	require.NoError(t, err)
	auctionID := uuid.New()
	start := int64(10000)
	if startPrice != nil {
		start = *startPrice
	}
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO auctions (
			id, seller_id, product_id, start_price, bid_increment, buy_now_price,
			current_bid, start_at, end_at, status, created_at, updated_at, province_id, city_id
		)
		VALUES ($1, $2, $3, $4, 1000, 999999999, $5, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour', 'scheduled', $6, $6, '31', '3171')
	`, auctionID, sellerID, productID, start, currentBid, createdAt)
	require.NoError(t, err)
	return auctionID
}

func searchForSaleWithFilters(
	t *testing.T,
	tdb *testdb.TestDB,
	engine interface {
		SearchForSaleCandidates(ctx context.Context, query string, varieties []string, locationProvinceID, locationCityID *string, after *entity.ForSaleCursor, size int) ([]entity.ForSaleCandidate, error)
	},
	filters entity.ForSaleSearchFilters,
) ([]*entity.ForSalePreview, *entity.ForSaleCursor, error) {
	t.Helper()
	repo := searchRepoImpl.NewSearchRepository(nil, engine, nil)
	database := db.NewFromPool(tdb.Pool())
	var (
		previews []*entity.ForSalePreview
		next     *entity.ForSaleCursor
	)
	err := database.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		previews, next, err = repo.SearchForSales(context.Background(), tx, filters)
		return err
	})
	return previews, next, err
}

func forSaleIDs(previews []*entity.ForSalePreview) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(previews))
	for _, p := range previews {
		out = append(out, p.ID)
	}
	return out
}

func hasID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// TestIntegration_ForSalePriceFilter_RangeAndPagination proves the
// For Sale price filter against real PG + ES: in-range, out-of-range,
// inclusive bounds, total exclusion, and page filling from survivors.
func TestIntegration_ForSalePriceFilter_RangeAndPagination(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-price-seller", "active")
	base := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	// Whole-token matching: shared token "pricefilter" in every title.
	mk := func(name string, price int64, day int) uuid.UUID {
		return seedForSaleAtPrice(t, tdb, seller, "PriceFilter "+name, price, base.Add(time.Duration(day)*time.Hour))
	}
	cheap := mk("Cheap", 50_000, 1)
	mid := mk("Mid", 150_000, 2)
	boundMin := mk("BoundMin", 100_000, 3)
	boundMax := mk("BoundMax", 200_000, 4)
	expensive := mk("Expensive", 500_000, 5)
	reconcileForSale(t, tdb, ui)

	// No filter: all five match the shared token "pricefilter".
	all, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "pricefilter", Limit: 50,
	})
	require.NoError(t, err)
	require.Equal(t, 5, len(all), "no-filter must keep existing behaviour")

	// Range 100k–200k inclusive: boundMin, mid, boundMax — not cheap/expensive.
	inRange, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "pricefilter", Limit: 50, MinPrice: i64(100_000), MaxPrice: i64(200_000),
	})
	require.NoError(t, err)
	got := forSaleIDs(inRange)
	require.Len(t, got, 3, "range 100k–200k must keep 3 listings")
	require.True(t, hasID(got, boundMin), "min bound inclusive")
	require.True(t, hasID(got, mid), "mid price in range")
	require.True(t, hasID(got, boundMax), "max bound inclusive")
	require.False(t, hasID(got, cheap), "50k out of range")
	require.False(t, hasID(got, expensive), "500k out of range")

	// Minimum only: >= 200k → boundMax + expensive.
	minOnly, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "pricefilter", Limit: 50, MinPrice: i64(200_000),
	})
	require.NoError(t, err)
	got = forSaleIDs(minOnly)
	require.Len(t, got, 2)
	require.True(t, hasID(got, boundMax))
	require.True(t, hasID(got, expensive))

	// Maximum only: <= 100k → cheap + boundMin.
	maxOnly, _, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "pricefilter", Limit: 50, MaxPrice: i64(100_000),
	})
	require.NoError(t, err)
	got = forSaleIDs(maxOnly)
	require.Len(t, got, 2)
	require.True(t, hasID(got, cheap))
	require.True(t, hasID(got, boundMin))

	// Page filling: limit=2 within 100k–200k must return 2 valid rows
	// (out-of-range candidates never consume page slots).
	page, next, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "pricefilter", Limit: 2, MinPrice: i64(100_000), MaxPrice: i64(200_000),
	})
	require.NoError(t, err)
	require.Len(t, page, 2, "page must fill from in-range candidates only")
	require.NotNil(t, next, "has_more must be true when in-range candidates remain")
	for _, p := range page {
		require.GreaterOrEqual(t, p.Price, int64(100_000))
		require.LessOrEqual(t, p.Price, int64(200_000))
	}

	// Empty result: range that matches nothing → empty page, no error.
	empty, next2, err := searchForSaleWithFilters(t, tdb, ui, entity.ForSaleSearchFilters{
		Query: "pricefilter", Limit: 50, MinPrice: i64(1_000_000),
	})
	require.NoError(t, err)
	require.Empty(t, empty)
	require.Nil(t, next2)
}

// TestIntegration_AuctionPriceFilter_CurrentBidOnly proves the Owner
// decision override: filter uses auctions.current_bid, never start_price
// or buy_now_price; NULL current_bid is excluded when a bound is present.
func TestIntegration_AuctionPriceFilter_CurrentBidOnly(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "auc-price-seller", "active")
	base := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	// Whole-token matching: shared token "aucbid" in every title.
	// DB constraint: current_bid IS NULL OR current_bid >= start_price —
	// seeds must respect it.
	mk := func(name string, start int64, current *int64, day int) uuid.UUID {
		return seedAuctionWithCurrentBid(t, tdb, seller, "AucBid "+name, i64(start), current, base.Add(time.Duration(day)*time.Hour))
	}

	// Owner example: Open Bid 10k, Current Bid 200k.
	ownerExample := mk("OwnerExample", 10_000, i64(200_000), 1)
	// Low Current Bid (10k) with legal start 10k — out of 150–250k.
	lowBid := mk("LowBid", 10_000, i64(10_000), 2)
	// Start would match a start_price filter (150k in range) but Current
	// Bid is 500k (out of range) — proves Current Bid is the authority.
	startInRangeCurrentOut := mk("StartInCurrentOut", 150_000, i64(500_000), 3)
	// Buy Now far away; Current Bid in range → must match on Current Bid.
	buyNowTrap := mk("BuyNowTrap", 50_000, i64(180_000), 4)
	// No bids yet (current_bid NULL).
	noBid := mk("None", 100_000, nil, 5)
	// Current Bid exactly on min and max bounds.
	onMin := mk("OnMin", 10_000, i64(150_000), 6)
	onMax := mk("OnMax", 10_000, i64(250_000), 7)
	reconcileAuctions(t, tdb, ui)

	search := func(min, max *int64) ([]*entity.AuctionPreview, int) {
		previews, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{
			Query: "aucbid", Limit: 50, MinPrice: min, MaxPrice: max,
		})
		require.NoError(t, err)
		return previews, total
	}

	// No filter: all seven appear (NULL current_bid included).
	all, total := search(nil, nil)
	require.Equal(t, 7, total, "no-filter must keep existing behaviour")
	ids := auctionIDs(all)
	require.True(t, hasID(ids, noBid), "NULL current_bid must appear without filter")

	// Range 150k–250k (Owner override example).
	inRange, total := search(i64(150_000), i64(250_000))
	ids = auctionIDs(inRange)
	require.Equal(t, 4, total, "range must count only current_bid matches")
	require.True(t, hasID(ids, ownerExample), "Current Bid 200k must match 150–250k")
	require.False(t, hasID(ids, lowBid), "Current Bid 10k must not match 150–250k")
	require.False(t, hasID(ids, startInRangeCurrentOut),
		"Start Price in range must NOT qualify when Current Bid is out of range")
	require.True(t, hasID(ids, buyNowTrap), "Current Bid 180k must match; Buy Now ignored")
	require.False(t, hasID(ids, noBid), "NULL current_bid must not match when bound present")
	require.True(t, hasID(ids, onMin), "Current Bid == min bound inclusive")
	require.True(t, hasID(ids, onMax), "Current Bid == max bound inclusive")

	// Minimum only: >= 200k → ownerExample + onMax + startInRangeCurrentOut (500k).
	ids = auctionIDs(must2(search(i64(200_000), nil)))
	require.True(t, hasID(ids, ownerExample))
	require.True(t, hasID(ids, onMax))
	require.True(t, hasID(ids, startInRangeCurrentOut))
	require.False(t, hasID(ids, buyNowTrap))

	// Maximum only: <= 150k → lowBid (10k) + onMin (150k). noBid excluded.
	ids = auctionIDs(must2(search(nil, i64(150_000))))
	require.True(t, hasID(ids, lowBid))
	require.True(t, hasID(ids, onMin))
	require.False(t, hasID(ids, noBid), "NULL current_bid excluded under max bound")
	require.False(t, hasID(ids, ownerExample))

	// Pagination: offset/limit after filter only slices matching set.
	page1, total := searchAuctionsPage(t, tdb, ui, "aucbid", 0, 2, i64(150_000), i64(250_000))
	require.Equal(t, 4, total)
	require.Len(t, page1, 2)
	page2, total2 := searchAuctionsPage(t, tdb, ui, "aucbid", 2, 2, i64(150_000), i64(250_000))
	require.Equal(t, 4, total2)
	require.Len(t, page2, 2)
	// Pages are disjoint and cover the filtered set.
	pageIDs := append(auctionIDs(page1), auctionIDs(page2)...)
	require.Len(t, pageIDs, 4)
	for _, id := range pageIDs {
		require.True(t, hasID(auctionIDs(inRange), id),
			"page rows must come from the filtered eligible set")
	}
}

func must2(previews []*entity.AuctionPreview, _ int) []*entity.AuctionPreview {
	return previews
}

func searchAuctionsPage(
	t *testing.T,
	tdb *testdb.TestDB,
	engine interface {
		SearchAuctionCandidates(ctx context.Context, query, sort, sortDir string, varieties []string, locationProvinceID, locationCityID *string, size int) ([]uuid.UUID, int64, error)
	},
	q string,
	offset, limit int,
	min, max *int64,
) ([]*entity.AuctionPreview, int) {
	t.Helper()
	repo := searchRepoImpl.NewSearchRepository(nil, nil, engine)
	database := db.NewFromPool(tdb.Pool())
	var (
		previews []*entity.AuctionPreview
		total    int
	)
	err := database.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		previews, total, err = repo.SearchAuctions(context.Background(), tx, entity.SearchFilters{
			Query: q, Limit: limit, Offset: offset, MinPrice: min, MaxPrice: max,
		})
		return err
	})
	require.NoError(t, err)
	return previews, total
}

// TestIntegration_PriceFilter_EngineDownIsUnavailable proves the price
// filter path never invents an SQL text fallback when ES is down.
func TestIntegration_PriceFilter_EngineDownIsUnavailable(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	deadClient, err := searchES.NewClient("http://127.0.0.1:1", "", "")
	require.NoError(t, err)
	deadEngine := searchES.NewIndex(deadClient, nil)

	_, _, err = searchForSaleWithFilters(t, tdb, deadEngine, entity.ForSaleSearchFilters{
		Query: "koi", Limit: 20, MinPrice: i64(1),
	})
	require.ErrorIs(t, err, entity.ErrSearchUnavailable)

	_, _, err = searchAuctionsViaRepo(t, tdb, deadEngine, entity.SearchFilters{
		Query: "koi", Limit: 20, MinPrice: i64(1),
	})
	require.ErrorIs(t, err, entity.ErrSearchUnavailable)
}
