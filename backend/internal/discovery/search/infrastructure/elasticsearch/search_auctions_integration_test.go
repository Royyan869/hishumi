//go:build integration

package elasticsearch_test

// RUNTIME PROOF — Auction search indexing foundation on real PostgreSQL
// (testdb) and real Elasticsearch (ELASTICSEARCH_URL). Every scenario
// seeds PostgreSQL and runs the real reconcile worker / real index
// framework. SearchAuctions itself is NOT exercised here; this battery
// proves the Elasticsearch indexing foundation it queries (text matching
// is Elasticsearch-authoritative after the S3 cutover).
//
// Covered acceptance points (implementation brief §10):
//   - migration 000150 triggers: auctions UPDATE bumps search_rev (raw
//     SQL included); products title/description change bumps every
//     auction of that product; new rows start at revision 0
//   - doc source emits the thin doc (title/description from products,
//     created_at, doc_key) and the live-source count matches
//   - RunOnce indexes every auction with a valid source, any status
//     (eligibility-blind); product edits reach the index after one
//     reconcile
//   - stale (lower-revision) writes cannot overwrite newer documents
//   - sweep is idempotent; hard-delete of the source row removes the
//     orphan document
//   - RebuildIndex: alias flip, idempotent re-run, failed validation
//     keeps the previous alias serving

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func purgeAuctionsIndex(t *testing.T, ui *searchES.Index) {
	t.Helper()
	purgeAlias(t, ui, searchES.AuctionsAlias, searchES.AuctionsIndexDefinition())
}

// seedAuctionWithProduct creates a product + auction row and returns
// both ids. The auction is seeded with a live-looking schedule; status
// is caller-chosen so eligibility-blind indexing can be proven.
func seedAuctionWithProduct(
	t *testing.T,
	tdb *testdb.TestDB,
	sellerID uuid.UUID,
	title, description, status string,
	createdAt time.Time,
) (auctionID, productID uuid.UUID) {
	t.Helper()
	productID = uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, variety_custom, gender, media_urls, certificates, preparation_time, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'Kohaku', 'unknown', '[]'::jsonb, ARRAY[]::text[], '1_3_days'::preparation_time_enum, $5, $5)
	`, productID, sellerID, title, description, createdAt)
	require.NoError(t, err)
	return seedAuctionOnProduct(t, tdb, sellerID, productID, status, createdAt), productID
}

func seedAuctionOnProduct(
	t *testing.T,
	tdb *testdb.TestDB,
	sellerID, productID uuid.UUID,
	status string,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()
	auctionID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at, province_id, city_id)
		VALUES ($1, $2, $3, 10000, 1000, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '1 hour', $4::auction_status_enum, $5, $5, '31', '3171')
	`, auctionID, sellerID, productID, status, createdAt)
	require.NoError(t, err)
	return auctionID
}

func reconcileAuctions(t *testing.T, tdb *testdb.TestDB, ui *searchES.Index) {
	t.Helper()
	w := worker.NewSearchAuctionsReconcileWorker(tdb, ui, zaptest.NewLogger(t), 0)
	w.RunOnce(context.Background())
}

func auctionSearchRev(t *testing.T, tdb *testdb.TestDB, auctionID uuid.UUID) int64 {
	t.Helper()
	var rev int64
	err := tdb.Pool().QueryRow(context.Background(),
		`SELECT search_rev FROM auctions WHERE id = $1`, auctionID).Scan(&rev)
	require.NoError(t, err)
	return rev
}

// getAuctionDoc fetches one document through the auctions alias from the
// real cluster, returning its source and external version.
func getAuctionDoc(t *testing.T, id uuid.UUID) (map[string]interface{}, int64) {
	t.Helper()
	source, version, found := fetchAuctionDoc(t, id)
	require.True(t, found, "doc %s must exist in the auctions index", id)
	return source, version
}

func fetchAuctionDoc(t *testing.T, id uuid.UUID) (map[string]interface{}, int64, bool) {
	t.Helper()
	url := os.Getenv("ELASTICSEARCH_URL")
	if strings.TrimSpace(url) == "" {
		url = "http://localhost:9200"
	}
	client, err := searchES.NewClient(url, "", "")
	require.NoError(t, err)
	res, err := client.Get(searchES.AuctionsAlias, id.String())
	require.NoError(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	if res.StatusCode == http.StatusNotFound {
		return nil, 0, false
	}
	require.False(t, res.IsError(), "get doc %s: %s", id, body)
	var parsed struct {
		Found   bool                   `json:"found"`
		Version int64                  `json:"_version"`
		Source  map[string]interface{} `json:"_source"`
	}
	require.NoError(t, json.Unmarshal(body, &parsed))
	return parsed.Source, parsed.Version, parsed.Found
}

// TestIntegration_AuctionsRevisionTriggersAndDocSource proves the
// migration-000150 trigger coverage and the canonical doc source against
// real PostgreSQL (no Elasticsearch needed for this scenario).
func TestIntegration_AuctionsRevisionTriggersAndDocSource(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	database := db.NewFromPool(tdb.Pool())

	seller := seedSellerAccount(t, tdb, "auc-foundation-seller", "active")
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	// Baseline before seeding: earlier failed runs keep the DB for
	// inspection, so absolute counts are not reliable — go relative.
	var baseLive int64
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		baseLive, err = searchES.CountAuctionDocSourceLive(ctx, tx)
		return err
	}))
	a1, p1 := seedAuctionWithProduct(t, tdb, seller, "Kohaku One", "first desc", "scheduled", base)

	// Fresh row starts at revision 0 (no INSERT trigger needed — the
	// watermark-free sweep picks it up).
	require.EqualValues(t, 0, auctionSearchRev(t, tdb, a1))

	// Doc source: thin doc from products + id-order pager + rev. Earlier
	// failed runs may have left rows behind — locate the seeded auction
	// in the page instead of assuming a singleton.
	var rows []searchES.SourceRow
	err := database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		rows, err = searchES.AuctionDocSourcePager(ctx, tx, uuid.MustParse("00000000-0000-0000-0000-000000000000"), 500)
		return err
	})
	require.NoError(t, err)
	var row *searchES.SourceRow
	for i := range rows {
		if rows[i].ID == a1 {
			row = &rows[i]
			break
		}
	}
	require.NotNil(t, row, "pager must emit the seeded auction")
	require.EqualValues(t, 0, row.Rev)
	require.Equal(t, "Kohaku One", row.Doc["title"])
	require.Equal(t, "first desc", row.Doc["description"])
	require.Equal(t, a1.String(), row.Doc["doc_key"])
	createdAtRaw, ok := row.Doc["created_at"].(string)
	require.True(t, ok, "created_at must be a string, got %T", row.Doc["created_at"])
	docTime, err := time.Parse(time.RFC3339Nano, createdAtRaw)
	require.NoError(t, err)
	require.True(t, docTime.Equal(base), "created_at must round-trip at full precision, got %s", createdAtRaw)
	require.Equal(t, "scheduled", row.Doc["status"], "doc carries canonical status for ES pre-filter")
	require.NotContains(t, row.Doc, "seller_id", "doc must stay eligibility-blind")

	// Raw-SQL lifecycle update (the shape the subscription-expiry lapse
	// handler uses) must bump the revision via the row trigger.
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE auctions SET status = 'cancelled', updated_at = NOW() WHERE id = $1
	`, a1)
	require.NoError(t, err)
	require.EqualValues(t, 1, auctionSearchRev(t, tdb, a1))

	// Product text edit bumps every auction of that product.
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE products SET title = 'Kohaku Renamed', updated_at = NOW() WHERE id = $1
	`, p1)
	require.NoError(t, err)
	require.EqualValues(t, 2, auctionSearchRev(t, tdb, a1))

	// A second auction on the SAME product (historical 'ended' row — the
	// partial unique index only covers live statuses) starts at 0; the
	// next product edit must bump BOTH rows (one product may back multiple
	// auctions — never assume 1:1).
	a2 := seedAuctionOnProduct(t, tdb, seller, p1, "ended", base.Add(time.Hour))
	require.EqualValues(t, 0, auctionSearchRev(t, tdb, a2))
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE products SET description = 'second desc', updated_at = NOW() WHERE id = $1
	`, p1)
	require.NoError(t, err)
	require.EqualValues(t, 3, auctionSearchRev(t, tdb, a1))
	require.EqualValues(t, 1, auctionSearchRev(t, tdb, a2))

	// Count baseline and keep-set.
	var live int64
	err = database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		live, err = searchES.CountAuctionDocSourceLive(ctx, tx)
		return err
	})
	require.NoError(t, err)
	require.EqualValues(t, baseLive+2, live)

	err = database.WithTx(ctx, func(tx db.Tx) error {
		keep, err := searchES.AuctionDocKeepSet(ctx, tx, []uuid.UUID{a1, uuid.New()})
		require.NoError(t, err)
		require.True(t, keep[a1], "existing auction must keep its document")
		require.False(t, keep[uuid.MustParse("11111111-1111-1111-1111-111111111111")], "missing auction must not keep a document")
		return nil
	})
	require.NoError(t, err)
}

// TestIntegration_AuctionsReconcileIndexLifecycle proves the full
// converge path on real PG + real ES: eligibility-blind indexing, product
// edits reaching the index, stale-write rejection, sweep idempotency and
// orphan cleanup after hard-delete.
func TestIntegration_AuctionsReconcileIndexLifecycle(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedSellerAccount(t, tdb, "auc-reconcile-seller", "active")
	// Baseline: earlier tests in this binary may have left rows behind
	// (failed tests keep the DB for inspection) — assert relative to the
	// live-source count captured before seeding.
	database := db.NewFromPool(tdb.Pool())
	var baseLive int64
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		baseLive, err = searchES.CountAuctionDocSourceLive(ctx, tx)
		return err
	}))
	base := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	a1, p1 := seedAuctionWithProduct(t, tdb, seller, "Alpha Koi", "alpha desc", "scheduled", base)
	// ended auctions are indexed too — eligibility is NOT the index's job.
	a2, _ := seedAuctionWithProduct(t, tdb, seller, "Ended Koi", "ended desc", "ended", base.Add(time.Minute))

	reconcileAuctions(t, tdb, ui)

	count, err := ui.CountDocs(ctx, searchES.AuctionsAlias)
	require.NoError(t, err)
	require.EqualValues(t, baseLive+2, count, "every auction with a valid source must be indexed, any status")

	src1, ver1 := getAuctionDoc(t, a1)
	require.Equal(t, "Alpha Koi", src1["title"])
	require.Equal(t, "alpha desc", src1["description"])
	require.Equal(t, a1.String(), src1["doc_key"])
	require.EqualValues(t, 0, ver1)
	getAuctionDoc(t, a2) // ended auction keeps its doc — eligibility-blind

	// Product edit + raw-SQL lifecycle flip, then one reconcile cycle.
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE products SET title = 'Alpha Koi Renamed', updated_at = NOW() WHERE id = $1
	`, p1)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE auctions SET status = 'cancelled', updated_at = NOW() WHERE id = $1
	`, a1)
	require.NoError(t, err)
	newRev := auctionSearchRev(t, tdb, a1)
	require.EqualValues(t, 2, newRev)

	reconcileAuctions(t, tdb, ui)
	src1, ver1 = getAuctionDoc(t, a1)
	require.Equal(t, "Alpha Koi Renamed", src1["title"], "product edit must reach the index after one reconcile")
	require.EqualValues(t, newRev, ver1)

	// Stale write at the pre-bump revision must be rejected and must not
	// change the document.
	stale, err := ui.BulkUpsertDocs(ctx, searchES.AuctionsAlias, []searchES.DocWrite{{
		ID:  a1,
		Doc: searchES.BuildAuctionDoc(a1, "Alpha Koi", "alpha desc", "", nil, nil, "scheduled", base),
		Rev: 1,
	}})
	require.NoError(t, err)
	require.Equal(t, 1, stale, "lower-revision write must be counted stale")
	src1, ver1 = getAuctionDoc(t, a1)
	require.Equal(t, "Alpha Koi Renamed", src1["title"], "stale write must not overwrite the newer document")
	require.EqualValues(t, newRev, ver1)

	// Sweep idempotency: a second cycle leaves the same document set.
	reconcileAuctions(t, tdb, ui)
	count, err = ui.CountDocs(ctx, searchES.AuctionsAlias)
	require.NoError(t, err)
	require.EqualValues(t, baseLive+2, count)

	// Hard-delete the source row → orphan sweep removes the document.
	_, err = tdb.Pool().Exec(ctx, `DELETE FROM auctions WHERE id = $1`, a2)
	require.NoError(t, err)
	reconcileAuctions(t, tdb, ui)
	_, _, found := fetchAuctionDoc(t, a2)
	require.False(t, found, "hard-deleted auction must not leave an orphan document")
	getAuctionDoc(t, a1) // the surviving auction keeps its document
	count, err = ui.CountDocs(ctx, searchES.AuctionsAlias)
	require.NoError(t, err)
	require.EqualValues(t, baseLive+1, count)
}

// TestIntegration_AuctionsRebuildFlipAndFailedValidationKeepsAlias proves
// the reindex path: flip + idempotent re-run + failed validation keeps
// the previous alias serving.
func TestIntegration_AuctionsRebuildFlipAndFailedValidationKeepsAlias(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedSellerAccount(t, tdb, "auc-rebuild-seller", "active")
	a1, _ := seedAuctionWithProduct(t, tdb, seller, "Rebuild Koi", "rebuild desc", "scheduled", time.Now().UTC())
	reconcileAuctions(t, tdb, ui)

	database := db.NewFromPool(tdb.Pool())
	var live int64
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		live, err = searchES.CountAuctionDocSourceLive(ctx, tx)
		return err
	}))

	// First rebuild: writes, validates, flips.
	written, err := searchES.RebuildIndex(ctx, database, ui, searchES.AuctionsAlias,
		searchES.AuctionsIndexDefinition(), searchES.AuctionDocSourcePager, searchES.CountAuctionDocSourceLive, 500, zaptest.NewLogger(t))
	require.NoError(t, err)
	require.EqualValues(t, live, written)
	src, _ := getAuctionDoc(t, a1)
	require.Equal(t, "Rebuild Koi", src["title"])

	// Idempotent re-run.
	_, err = searchES.RebuildIndex(ctx, database, ui, searchES.AuctionsAlias,
		searchES.AuctionsIndexDefinition(), searchES.AuctionDocSourcePager, searchES.CountAuctionDocSourceLive, 500, zaptest.NewLogger(t))
	require.NoError(t, err)
	src, _ = getAuctionDoc(t, a1)
	require.Equal(t, "Rebuild Koi", src["title"])

	// Failed validation must keep the previous alias serving: a lying
	// count baseline makes RebuildIndex error AFTER writing the fresh
	// physical — the alias must remain readable.
	_, err = searchES.RebuildIndex(ctx, database, ui, searchES.AuctionsAlias,
		searchES.AuctionsIndexDefinition(), searchES.AuctionDocSourcePager,
		func(ctx context.Context, tx db.Tx) (int64, error) { return 999, nil },
		500, zaptest.NewLogger(t))
	require.Error(t, err)
	src, _ = getAuctionDoc(t, a1)
	require.Equal(t, "Rebuild Koi", src["title"], "alias must keep serving after a failed rebuild")
}
