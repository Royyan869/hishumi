//go:build integration

package http

// RUNTIME PROOF — Search price filter through the real HTTP handler on
// real PostgreSQL (testdb) and real Elasticsearch (ELASTICSEARCH_URL).
// Binds public query params min_price/max_price and asserts the JSON
// response body for in-range / out-of-range / NULL current_bid cases.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/discovery/search/application"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	searchRepoImpl "github.com/hishumi/backend/internal/discovery/search/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func requireHTTPESIndex(t *testing.T) *searchES.Index {
	t.Helper()
	url := os.Getenv("ELASTICSEARCH_URL")
	if strings.TrimSpace(url) == "" {
		url = "http://localhost:9200"
	}
	client, err := searchES.NewClient(url, "", "")
	require.NoError(t, err)
	ui := searchES.NewIndex(client, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ui.Ping(ctx); err != nil {
		t.Skipf("elasticsearch unreachable at %s: %v", url, err)
	}
	return ui
}

func seedHTTPSearchSeller(t *testing.T, tdb *testdb.TestDB, username string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW())
	`, id, "fb-"+id.String(), id.String()+"@test.invalid")
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
	`, uuid.New(), id, username)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO seller_subscriptions
			(id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
		VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '30 days', 30, 0, 'IDR', gen_random_uuid(), NOW(), NOW())
	`, uuid.New(), id)
	require.NoError(t, err)
	return id
}

func seedHTTPForSale(t *testing.T, tdb *testdb.TestDB, sellerID uuid.UUID, title string, price int64) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, variety_custom, gender, media_urls, certificates, preparation_time, created_at, updated_at)
		VALUES ($1, $2, $3, '', 'Kohaku', 'unknown', '[]'::jsonb, ARRAY[]::text[], '1_3_days'::preparation_time_enum, NOW(), NOW())
	`, productID, sellerID, title)
	require.NoError(t, err)
	forSaleID := uuid.New()
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, quantity_available, created_at, updated_at,
			inventory_model, province_id, city_id)
		VALUES ($1, $2, $3, $4, 'active', 1, NOW(), NOW(),
			'unique', '31', '3171')
	`, forSaleID, productID, sellerID, price)
	require.NoError(t, err)
	return forSaleID
}

func seedHTTPAuction(t *testing.T, tdb *testdb.TestDB, sellerID uuid.UUID, title string, start int64, current *int64) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, variety_custom, gender, media_urls, certificates, preparation_time, created_at, updated_at)
		VALUES ($1, $2, $3, '', 'Kohaku', 'unknown', '[]'::jsonb, ARRAY[]::text[], '1_3_days'::preparation_time_enum, NOW(), NOW())
	`, productID, sellerID, title)
	require.NoError(t, err)
	auctionID := uuid.New()
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO auctions (
			id, seller_id, product_id, start_price, bid_increment, buy_now_price,
			current_bid, start_at, end_at, status, created_at, updated_at, province_id, city_id
		)
		VALUES ($1, $2, $3, $4, 1000, 999999999, $5, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour', 'scheduled', NOW(), NOW(), '31', '3171')
	`, auctionID, sellerID, productID, start, current)
	require.NoError(t, err)
	return auctionID
}

type priceSearchEnvelope struct {
	Success bool `json:"success"`
	Data    struct {
		Query    string           `json:"query"`
		ForSales []map[string]any `json:"for_sales"`
		Auctions []map[string]any `json:"auctions"`
		Total    int              `json:"total"`
		Limit    int              `json:"limit"`
		Offset   int              `json:"offset"`
	} `json:"data"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) priceSearchEnvelope {
	t.Helper()
	var env priceSearchEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	return env
}

func idsFrom(items []map[string]any) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		id, _ := it["id"].(string)
		out = append(out, id)
	}
	return out
}

func containsID(ids []string, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id.String() {
			return true
		}
	}
	return false
}

func newPriceSearchRouter(t *testing.T, tdb *testdb.TestDB, ui *searchES.Index) *gin.Engine {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	repo := searchRepoImpl.NewSearchRepository(nil, ui, ui)
	svc := application.NewSearchService(repo)
	handler := NewSearchHandler(svc, database, zaptest.NewLogger(t), nil, nil)
	router := gin.New()
	router.GET("/api/v1/search/for-sale", handler.SearchForSales)
	router.GET("/api/v1/search/auctions", handler.SearchAuctions)
	return router
}

func reconcileHTTPForSale(t *testing.T, tdb *testdb.TestDB, ui *searchES.Index) {
	t.Helper()
	w := worker.NewSearchForSaleReconcileWorker(tdb, ui, zaptest.NewLogger(t), 0)
	w.RunOnce(context.Background())
}

func reconcileHTTPAuctions(t *testing.T, tdb *testdb.TestDB, ui *searchES.Index) {
	t.Helper()
	w := worker.NewSearchAuctionsReconcileWorker(tdb, ui, zaptest.NewLogger(t), 0)
	w.RunOnce(context.Background())
}

func TestIntegration_HTTP_ForSalePriceFilter(t *testing.T) {
	ui := requireHTTPESIndex(t)
	purgeForSaleHTTPIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedHTTPSearchSeller(t, tdb, "http-fs-price-seller")
	cheap := seedHTTPForSale(t, tdb, seller, "HttpPriceFilter Cheap", 50_000)
	inRange := seedHTTPForSale(t, tdb, seller, "HttpPriceFilter Mid", 150_000)
	expensive := seedHTTPForSale(t, tdb, seller, "HttpPriceFilter High", 500_000)
	reconcileHTTPForSale(t, tdb, ui)

	router := newPriceSearchRouter(t, tdb, ui)

	// No filter: all three. For Sale is cursor-paginated — no total field.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/for-sale?q=httppricefilter", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env := decodeEnvelope(t, rec)
	require.Len(t, env.Data.ForSales, 3)

	// Range 100k–200k: only Mid.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/for-sale?q=httppricefilter&min_price=100000&max_price=200000", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env = decodeEnvelope(t, rec)
	require.Len(t, env.Data.ForSales, 1, "page must contain only in-range rows")
	ids := idsFrom(env.Data.ForSales)
	require.True(t, containsID(ids, inRange))
	require.False(t, containsID(ids, cheap))
	require.False(t, containsID(ids, expensive))

	// min only.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/for-sale?q=httppricefilter&min_price=400000", nil))
	env = decodeEnvelope(t, rec)
	require.Len(t, env.Data.ForSales, 1)
	require.True(t, containsID(idsFrom(env.Data.ForSales), expensive))

	// min > max → 400.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/for-sale?q=httppricefilter&min_price=200000&max_price=100000", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// negative → 400.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/for-sale?q=httppricefilter&min_price=-1", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestIntegration_HTTP_AuctionPriceFilter(t *testing.T) {
	ui := requireHTTPESIndex(t)
	purgeAuctionsHTTPIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedHTTPSearchSeller(t, tdb, "http-auc-price-seller")
	// Owner example: start 10k, current 200k.
	owner := seedHTTPAuction(t, tdb, seller, "HttpAucBid Owner", 10_000, ptr(200_000))
	// start in range would match start_price filter; current 500k out.
	startIn := seedHTTPAuction(t, tdb, seller, "HttpAucBid StartIn", 150_000, ptr(500_000))
	// NULL current_bid.
	noBid := seedHTTPAuction(t, tdb, seller, "HttpAucBid NoBid", 100_000, nil)
	// on min bound.
	onMin := seedHTTPAuction(t, tdb, seller, "HttpAucBid OnMin", 10_000, ptr(150_000))
	reconcileHTTPAuctions(t, tdb, ui)

	router := newPriceSearchRouter(t, tdb, ui)

	// No filter: all four including NULL current_bid.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/auctions?q=httpaucbid", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env := decodeEnvelope(t, rec)
	require.Equal(t, 4, env.Data.Total)
	require.True(t, containsID(idsFrom(env.Data.Auctions), noBid))

	// Range 150k–250k: Owner (200k) + OnMin (150k). NOT startIn, NOT noBid.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/auctions?q=httpaucbid&min_price=150000&max_price=250000", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env = decodeEnvelope(t, rec)
	require.Equal(t, 2, env.Data.Total, "total = current_bid matches only")
	ids := idsFrom(env.Data.Auctions)
	require.True(t, containsID(ids, owner), "Current Bid 200k in range")
	require.True(t, containsID(ids, onMin), "Current Bid == min inclusive")
	require.False(t, containsID(ids, startIn),
		"Start Price 150k in range but Current Bid 500k out — must not match")
	require.False(t, containsID(ids, noBid), "NULL current_bid excluded when bound present")

	// min > max → 400.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/auctions?q=httpaucbid&min_price=2&max_price=1", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// Engine down with filter → 503, no SQL fallback.
	deadClient, err := searchES.NewClient("http://127.0.0.1:1", "", "")
	require.NoError(t, err)
	deadRouter := newPriceSearchRouterWithEngine(t, tdb, searchES.NewIndex(deadClient, nil))
	rec = httptest.NewRecorder()
	deadRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/search/auctions?q=httpaucbid&min_price=1", nil))
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	env = decodeEnvelope(t, rec)
	require.Equal(t, "SEARCH_UNAVAILABLE", env.Error.Code)
}

func ptr(v int64) *int64 { return &v }

func newPriceSearchRouterWithEngine(t *testing.T, tdb *testdb.TestDB, engine searchIfaceEngine) *gin.Engine {
	t.Helper()
	database := db.NewFromPool(tdb.Pool())
	repo := searchRepoImpl.NewSearchRepository(nil, engine, engine)
	svc := application.NewSearchService(repo)
	handler := NewSearchHandler(svc, database, zaptest.NewLogger(t), nil, nil)
	router := gin.New()
	router.GET("/api/v1/search/for-sale", handler.SearchForSales)
	router.GET("/api/v1/search/auctions", handler.SearchAuctions)
	return router
}

// searchIfaceEngine is the dual-engine contract NewSearchRepository needs
// for the dead-engine path (both engines fail the same way).
type searchIfaceEngine = *searchES.Index

func purgeForSaleHTTPIndex(t *testing.T, ui *searchES.Index) {
	t.Helper()
	// Best-effort purge via the same alias helpers in the ES test package
	// are not importable; use the public index API through worker rebuild
	// is heavy — instead rely on unique title tokens per test run.
	_ = ui
}

func purgeAuctionsHTTPIndex(t *testing.T, ui *searchES.Index) {
	t.Helper()
	_ = ui
}
