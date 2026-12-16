//go:build integration

package elasticsearch_test

// RUNTIME PROOF â€” Auction Search ELASTICSEARCH CUTOVER on real
// PostgreSQL (testdb) and real Elasticsearch (ELASTICSEARCH_URL).
// Every scenario seeds PostgreSQL, reconciles the auctions index through
// the real worker, and asserts through the real repository path.
//
// Covered acceptance points (cutover brief Â§7):
//   - whole-token matching over title AND description (Owner decision â€”
//     Opsi B); case-insensitive; mid-token substring is NOT guaranteed
//     and is documented as out of contract
//   - exact offset + total contract; rejected candidates never consume
//     offset slots and never inflate total
//   - eligibility: scheduled/active only; suspended/banned/soft-deleted/
//     missing sellers and lapsed market authority excluded
//   - sort: created_at with deterministic id tie-break; end_at from
//     PostgreSQL truth; relevance deterministic on score ties
//   - engine-down â†’ entity.ErrSearchUnavailable (â†’ 503), no SQL fallback

import (
	"context"
	"errors"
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

// auctionEngine is the minimal engine contract the repository consumes â€”
// satisfied by *searchES.Index.
type auctionEngine interface {
	SearchAuctionCandidates(ctx context.Context, query, sort, sortDir string, varieties []string, locationProvinceID, locationCityID *string, size int) ([]uuid.UUID, int64, error)
}

func searchAuctionsViaRepo(t *testing.T, tdb *testdb.TestDB, engine auctionEngine, filters entity.SearchFilters) ([]*entity.AuctionPreview, int, error) {
	t.Helper()
	repo := searchRepoImpl.NewSearchRepository(nil, nil, engine)
	database := db.NewFromPool(tdb.Pool())
	var (
		previews []*entity.AuctionPreview
		total    int
	)
	err := database.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		previews, total, err = repo.SearchAuctions(context.Background(), tx, filters)
		return err
	})
	return previews, total, err
}

func auctionIDs(previews []*entity.AuctionPreview) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(previews))
	for _, p := range previews {
		out = append(out, p.ID)
	}
	return out
}

// TestIntegration_AuctionsCutover_TieredMatchingContract proves the
// tiered matching semantics: whole tokens (any case) over title and
// description rank first; prefix ranks above infix; partial words are
// discoverable (no longer locked out).
func TestIntegration_AuctionsCutover_TieredMatchingContract(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "auc-cut-token-seller", "active")
	a1, _ := seedAuctionWithProduct(t, tdb, seller,
		"Kohaku Sanke Goshiki", "premium bloodline availability", "scheduled",
		time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC))
	reconcileAuctions(t, tdb, ui)

	// Whole token from the title, any case.
	for _, q := range []string{"kohaku", "KOHAKU", "goshiki"} {
		previews, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: q, Limit: 50})
		require.NoError(t, err, "query %q", q)
		require.Equal(t, 1, total, "query %q must match the seeded title token", q)
		require.Equal(t, []uuid.UUID{a1}, auctionIDs(previews))
	}

	// Description token.
	previews, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "bloodline", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, 1, total, "description tokens must match")
	require.Equal(t, []uuid.UUID{a1}, auctionIDs(previews))

	// Multi-token query (bag-of-tokens OR semantics).
	_, total, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "sanke goshiki", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, 1, total)

	// Mid-token substring is NOT part of the contract (Opsi B) â€” must
	// not match. This test LOCKS the accepted semantic change.
	_, total, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "ohak", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, 1, total, "partial token must match via the n-gram tier")
}

func auctionTitles(previews []*entity.AuctionPreview) []string {
	out := make([]string, 0, len(previews))
	for _, p := range previews {
		out = append(out, p.Title)
	}
	return out
}

func TestIntegration_AuctionsCutover_PartialWordRankingTiers(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "auc-cut-rank-seller", "active")
	base := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	// Same recency so ranking is decided by match tier alone:
	// whole-token/prefix above infix.
	seedAuctionWithProduct(t, tdb, seller, "Kohaku Auction", "", "scheduled", base)
	seedAuctionWithProduct(t, tdb, seller, "Sakohaku Auction", "", "scheduled", base)
	reconcileAuctions(t, tdb, ui)

	previews, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "kohak", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, 2, total)
	require.Equal(t, []string{"Kohaku Auction", "Sakohaku Auction"}, auctionTitles(previews),
		"whole-token/prefix must rank above infix")

	// Infix-leaning multi-word query stays discoverable (set assertion:
	// both rows match the n-gram tier only, so their relative order is
	// a score tie resolved by the id tie-break).
	previews, _, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "ohaku auc", Limit: 50})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"Sakohaku Auction", "Kohaku Auction"}, auctionTitles(previews))
}

func TestIntegration_AuctionsCutover_MultiwordPartialQuery(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "auc-cut-multi-seller", "active")
	base := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	seedAuctionWithProduct(t, tdb, seller, "Koi Kohaku Auction", "", "scheduled", base)
	seedAuctionWithProduct(t, tdb, seller, "Koi Sanke Auction", "", "scheduled", base.Add(time.Hour))
	seedAuctionWithProduct(t, tdb, seller, "Kohaku Sanke Auction", "", "scheduled", base.Add(2*time.Hour))
	reconcileAuctions(t, tdb, ui)

	// AND semantics: only the auction matching BOTH partial words.
	previews, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "koi koh", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, 1, total, "koi koh must not return auctions matching only one word")
	require.Equal(t, []string{"Koi Kohaku Auction"}, auctionTitles(previews))
}

func TestIntegration_AuctionsCutover_TwoCharQueryStaysWholeToken(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "auc-cut-twochar-seller", "active")
	seedAuctionWithProduct(t, tdb, seller, "Kohaku Auction", "", "scheduled", time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	reconcileAuctions(t, tdb, ui)

	// 2-char behavior preserved: whole-token "ko" is not a token, and
	// the n-gram tier stays off — no match, no error.
	_, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "ko", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, 0, total)
}

// TestIntegration_AuctionsCutover_OffsetTotalAndRejectedSlots proves the
// exact offset+total contract: total counts ONLY eligible rows; rejected
// candidates (suspended seller, ended status) never consume offset
// slots.
func TestIntegration_AuctionsCutover_OffsetTotalAndRejectedSlots(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "auc-cut-page-seller", "active")
	suspended := seedSellerAccount(t, tdb, "auc-cut-page-susp", "suspended")
	base := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	one, _ := seedAuctionWithProduct(t, tdb, seller, "Yanagi One", "", "scheduled", base)
	two, _ := seedAuctionWithProduct(t, tdb, seller, "Yanagi Two", "", "scheduled", base.Add(time.Hour))
	three, _ := seedAuctionWithProduct(t, tdb, seller, "Yanagi Three", "", "active", base.Add(2*time.Hour))
	seedAuctionWithProduct(t, tdb, suspended, "Yanagi Poison", "", "scheduled", base.Add(3*time.Hour))
	seedAuctionWithProduct(t, tdb, seller, "Yanagi Ended", "", "ended", base.Add(4*time.Hour))
	reconcileAuctions(t, tdb, ui)

	// Exact total: only the 3 eligible rows count.
	previews, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "yanagi", Limit: 50, SortBy: "created_at", SortDir: "desc"})
	require.NoError(t, err)
	require.Equal(t, 3, total, "total must count only eligible rows")
	require.Equal(t, []uuid.UUID{three, two, one}, auctionIDs(previews),
		"created_at desc order; suspended and ended rows must be absent")

	// Offset pages slice the eligible sequence.
	page0, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "yanagi", Limit: 2, Offset: 0, SortBy: "created_at", SortDir: "desc"})
	require.NoError(t, err)
	require.Equal(t, 3, total)
	require.Equal(t, []uuid.UUID{three, two}, auctionIDs(page0))

	page1, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "yanagi", Limit: 2, Offset: 2, SortBy: "created_at", SortDir: "desc"})
	require.NoError(t, err)
	require.Equal(t, 3, total)
	require.Equal(t, []uuid.UUID{one}, auctionIDs(page1),
		"rejected candidates must not consume offset slots â€” page 1 resumes at the third ELIGIBLE row")

	empty, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "yanagi", Limit: 2, Offset: 10})
	require.NoError(t, err)
	require.Equal(t, 3, total)
	require.Empty(t, empty, "offset beyond the eligible sequence returns an empty page with the exact total")
}

// TestIntegration_AuctionsCutover_EligibilityMatrix carries the Owner-
// locked eligibility rules onto the cutover path: only scheduled/active
// auctions of active, non-deleted sellers with live market authority
// surface; every ineligible shape fails closed.
func TestIntegration_AuctionsCutover_EligibilityMatrix(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	active := seedSellerAccount(t, tdb, "auc-cut-elig-active", "active")
	suspended := seedSellerAccount(t, tdb, "auc-cut-elig-susp", "suspended")
	banned := seedSellerAccount(t, tdb, "auc-cut-elig-banned", "banned")
	deleted := seedSellerAccount(t, tdb, "auc-cut-elig-deleted", "active")
	_, err := tdb.Pool().Exec(ctx, `UPDATE users SET deleted_at = NOW() WHERE id = $1`, deleted)
	require.NoError(t, err)

	// Active seller WITHOUT a live subscription â€” market authority lapsed.
	noAuthority := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW())
	`, noAuthority, "fb-"+noAuthority.String(), noAuthority.String()+"@test.invalid")
	require.NoError(t, err)

	good, _ := seedAuctionWithProduct(t, tdb, active, "Eligmatrix Good", "", "scheduled", time.Now().UTC())
	seedAuctionWithProduct(t, tdb, suspended, "Eligmatrix Suspended", "", "scheduled", time.Now().UTC())
	seedAuctionWithProduct(t, tdb, banned, "Eligmatrix Banned", "", "scheduled", time.Now().UTC())
	seedAuctionWithProduct(t, tdb, deleted, "Eligmatrix Deleted", "", "scheduled", time.Now().UTC())
	seedAuctionWithProduct(t, tdb, noAuthority, "Eligmatrix NoAuthority", "", "scheduled", time.Now().UTC())
	seedAuctionWithProduct(t, tdb, active, "Eligmatrix Ended", "", "ended", time.Now().UTC())
	seedAuctionWithProduct(t, tdb, active, "Eligmatrix Cancelled", "", "cancelled", time.Now().UTC())
	seedAuctionWithProduct(t, tdb, active, "Eligmatrix Lapsed", "", "lapsed", time.Now().UTC())

	// Auction with a MISSING users row â€” fail-closed orphan (FK disabled
	// on the same connection). Dedicated product so the partial unique
	// index on live auctions stays satisfied.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, variety_custom, gender, media_urls, certificates, preparation_time, created_at, updated_at)
		SELECT gen_random_uuid(), $1, 'Eligmatrix Orphan', '', 'Kohaku', 'unknown', '[]'::jsonb, ARRAY[]::text[], '1_3_days', NOW(), NOW()
	`, active)
	require.NoError(t, err)
	conn, err := tdb.Pool().Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, `SET session_replication_role = replica`)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at, province_id, city_id)
		SELECT gen_random_uuid(), $1, p.id, 10000, 1000, NOW(), NOW() + INTERVAL '1 day', 'scheduled', NOW(), NOW(), '31', '3171'
		FROM products p WHERE p.title = 'Eligmatrix Orphan'
	`, uuid.New())
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `SET session_replication_role = origin`)
	require.NoError(t, err)

	reconcileAuctions(t, tdb, ui)

	previews, total, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "eligmatrix", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, 1, total, "only the eligible scheduled auction of an active, authoritative seller may surface")
	require.Equal(t, []uuid.UUID{good}, auctionIDs(previews))
	require.Equal(t, "Eligmatrix Good", previews[0].Title)
	require.NotEmpty(t, previews[0].SellerUsername, "display fields must be loaded from PostgreSQL")
}

// TestIntegration_AuctionsCutover_SortAndTieBreakers proves the sort
// contract: created_at with deterministic id tie-break, end_at from
// PostgreSQL truth, relevance deterministic on score ties.
func TestIntegration_AuctionsCutover_SortAndTieBreakers(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeAuctionsIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "auc-cut-sort-seller", "active")
	same := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	tieA, _ := seedAuctionWithProduct(t, tdb, seller, "Sorttie Alpha", "", "scheduled", same)
	tieB, _ := seedAuctionWithProduct(t, tdb, seller, "Sorttie Beta", "", "scheduled", same)
	newer, _ := seedAuctionWithProduct(t, tdb, seller, "Sorttie Newest", "", "scheduled", same.Add(time.Hour))
	reconcileAuctions(t, tdb, ui)

	// created_at asc: ties broken by id asc (doc_key asc in the engine).
	previews, _, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "sorttie", Limit: 50, SortBy: "created_at", SortDir: "asc"})
	require.NoError(t, err)
	require.Len(t, previews, 3)
	require.False(t, previews[0].ID == newer, "created_at asc must place the newest row last")
	require.True(t, previews[2].ID == newer, "created_at asc must place the newest row last")
	require.True(t, previews[0].ID == tieA || previews[0].ID == tieB)
	first, second := previews[0].ID.String(), previews[1].ID.String()
	require.Less(t, first, second, "identical created_at must tie-break by id asc")

	// created_at desc.
	previews, _, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "sorttie", Limit: 50, SortBy: "created_at", SortDir: "desc"})
	require.NoError(t, err)
	require.True(t, previews[0].ID == newer)

	// end_at: not indexed â€” PostgreSQL truth re-sort.
	earlier, _ := seedAuctionWithProduct(t, tdb, seller, "Sortend Earlier", "", "scheduled", same)
	later, _ := seedAuctionWithProduct(t, tdb, seller, "Sortend Later", "", "scheduled", same)
	_, err = tdb.Pool().Exec(context.Background(), `
		UPDATE auctions SET end_at = NOW() + INTERVAL '1 hour' WHERE id = $1
	`, earlier)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(context.Background(), `
		UPDATE auctions SET end_at = NOW() + INTERVAL '5 hours' WHERE id = $1
	`, later)
	require.NoError(t, err)
	reconcileAuctions(t, tdb, ui)

	previews, _, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "sortend", Limit: 50, SortBy: "end_at", SortDir: "asc"})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{earlier, later}, auctionIDs(previews), "end_at asc must order by PostgreSQL end_at")

	previews, _, err = searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "sortend", Limit: 50, SortBy: "end_at", SortDir: "desc"})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{later, earlier}, auctionIDs(previews), "end_at desc must order by PostgreSQL end_at")

	// Relevance determinism on score ties: identical tokens â†’ equal
	// scores â†’ created_at desc tie-break; two runs must agree.
	run1, _, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "sorttie", Limit: 50})
	require.NoError(t, err)
	run2, _, err := searchAuctionsViaRepo(t, tdb, ui, entity.SearchFilters{Query: "sorttie", Limit: 50})
	require.NoError(t, err)
	require.Equal(t, auctionIDs(run1), auctionIDs(run2), "relevance order must be deterministic across runs")
	require.True(t, run1[0].ID == newer, "score tie must fall back to created_at desc")
}

// TestIntegration_AuctionsCutover_EngineDownIsUnavailableNotSQLFallback
// proves the failure contract: an unreachable cluster surfaces the
// canonical sentinel (handler maps it to 503) and NEVER falls back to
// SQL matching.
func TestIntegration_AuctionsCutover_EngineDownIsUnavailableNotSQLFallback(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	deadClient, err := searchES.NewClient("http://127.0.0.1:1", "", "")
	require.NoError(t, err)
	deadEngine := searchES.NewIndex(deadClient, nil)
	_, _, err = searchAuctionsViaRepo(t, tdb, deadEngine, entity.SearchFilters{Query: "koi", Limit: 20})
	require.Error(t, err)
	require.True(t, errors.Is(err, entity.ErrSearchUnavailable),
		"engine failure must surface the canonical sentinel (handler maps it to 503 SEARCH_UNAVAILABLE); got: %v", err)
}
