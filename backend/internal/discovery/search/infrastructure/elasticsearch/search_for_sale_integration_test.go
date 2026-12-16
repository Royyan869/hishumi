//go:build integration

package elasticsearch_test

// RUNTIME PROOF — Search For Sale on real PostgreSQL (testdb) and real
// Elasticsearch (ELASTICSEARCH_URL). Every scenario seeds PostgreSQL,
// runs the real for-sale reconcile worker, and asserts through the real
// repository path.
//
// Covered acceptance points:
//   - tiered matching over title/variety/description: exact/whole-token
//     ranks above prefix above infix; partial words are discoverable
//   - multi-word partial query ("koi koh") requires all terms (AND)
//   - 2-char queries stay whole-token only
//   - suspended/banned seller excluded organically even while the stale
//     document still exists in the index (validation owns eligibility)
//   - product title/variety/description changes reach Search after one
//     reconcile (products trigger bumps for_sales.search_rev)
//   - hard-delete removes orphan documents
//   - stale (lower-revision) writes cannot overwrite newer documents
//   - ineligible candidates do not consume keyset pages
//   - (score, created_at, id) cursor + has_more parity incl. created_at
//     ties and cross-tier (relevance) page boundaries
//   - engine-down → entity.ErrSearchUnavailable (→ 503), no SQL fallback
//   - RebuildIndex: alias flip, idempotent re-run, failed validation
//     keeps the previous alias serving

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	searchRepoImpl "github.com/hishumi/backend/internal/discovery/search/infrastructure/repository"
	searchIface "github.com/hishumi/backend/internal/discovery/search/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func purgeForSaleIndex(t *testing.T, ui *searchES.Index) {
	t.Helper()
	purgeAlias(t, ui, searchES.ForSaleAlias, searchES.ForSaleIndexDefinition())
}

// seedSellerAccount creates a user + profile + LIVE seller subscription
// (market authority) and returns the seller id.
func seedSellerAccount(t *testing.T, tdb *testdb.TestDB, username, accountStatus string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, $4::user_account_status_enum, NOW(), NOW())
	`, id, "fb-"+id.String(), id.String()+"@test.invalid", accountStatus)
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

// seedForSale creates a product + active for_sale row and returns the
// for_sale id.
func seedForSale(t *testing.T, tdb *testdb.TestDB, sellerID uuid.UUID, title, variety, description string, createdAt time.Time) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, variety_custom, gender, media_urls, certificates, preparation_time, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'unknown', '[]'::jsonb, ARRAY[]::text[], '1_3_days'::preparation_time_enum, $6, $6)
	`, productID, sellerID, title, description, variety, createdAt)
	require.NoError(t, err)
	forSaleID := uuid.New()
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, quantity_available, created_at, updated_at,
			inventory_model, province_id, city_id)
		VALUES ($1, $2, $3, 100000, 'active', 1, $4, $4,
			'unique', '31', '3171')
	`, forSaleID, productID, sellerID, createdAt)
	require.NoError(t, err)
	return forSaleID
}

func reconcileForSale(t *testing.T, tdb *testdb.TestDB, ui *searchES.Index) time.Duration {
	t.Helper()
	w := worker.NewSearchForSaleReconcileWorker(tdb, ui, zaptest.NewLogger(t), 0)
	start := time.Now()
	w.RunOnce(context.Background())
	return time.Since(start)
}

func searchForSaleViaRepo(t *testing.T, tdb *testdb.TestDB, engine searchIface.ForSaleSearchEngine, q string, cursor *entity.ForSaleCursor, limit int) ([]*entity.ForSalePreview, *entity.ForSaleCursor, error) {
	t.Helper()
	repo := searchRepoImpl.NewSearchRepository(nil, engine, nil)
	database := db.NewFromPool(tdb.Pool())
	var (
		previews []*entity.ForSalePreview
		next     *entity.ForSaleCursor
	)
	err := database.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		previews, next, err = repo.SearchForSales(context.Background(), tx, entity.ForSaleSearchFilters{Query: q, Limit: limit, Cursor: cursor})
		return err
	})
	return previews, next, err
}

// titles returns the preview titles in order for readable assertions.
func titles(previews []*entity.ForSalePreview) []string {
	out := make([]string, 0, len(previews))
	for _, p := range previews {
		out = append(out, p.Title)
	}
	return out
}

func TestIntegration_ForSalePrivateToPublicTransitionSameID(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	seller := seedSellerAccount(t, tdb, "fs-transition-seller", "active")
	recipient := seedSellerAccount(t, tdb, "fs-transition-recipient", "active")
	id := seedForSale(t, tdb, seller, "TransitionWord", "Kohaku", "private source", time.Now().UTC())
	_, err := tdb.Pool().Exec(ctx, `UPDATE for_sales SET visibility = 'private', recipient_buyer_id = $2 WHERE id = $1`, id, recipient)
	require.NoError(t, err)
	var indexedRows []searchES.SourceRow
	var keepSet map[uuid.UUID]bool
	var liveCount int64
	database := db.NewFromPool(tdb.Pool())
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		indexedRows, err = searchES.ForSaleDocSourcePager(ctx, tx, uuid.Nil, 100)
		if err != nil {
			return err
		}
		keepSet, err = searchES.ForSaleDocKeepSet(ctx, tx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		liveCount, err = searchES.CountForSaleDocSourceLive(ctx, tx)
		return err
	}))
	for _, row := range indexedRows {
		require.NotEqual(t, id, row.ID, "Private For Sale must never enter the public index source")
	}
	require.NotContains(t, keepSet, id, "Private For Sale must not survive in the index keep-set")
	require.Zero(t, liveCount)
	reconcileForSale(t, tdb, ui)
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "transitionword", nil, 20)
	require.NoError(t, err)
	require.Empty(t, previews)

	repo := forsaleRepo.NewForSaleRepository()
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		sale, err := repo.GetByID(ctx, tx, id)
		if err != nil {
			return err
		}
		sale.Visibility = forsaleEntity.ForSaleVisibilityPublic
		sale.RecipientBuyerID = nil
		return repo.Publish(ctx, tx, sale)
	}))
	var gotID uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT id FROM for_sales WHERE id = $1 AND visibility = 'public'`, id).Scan(&gotID))
	require.Equal(t, id, gotID)
	indexedRows = nil
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		indexedRows, err = searchES.ForSaleDocSourcePager(ctx, tx, uuid.Nil, 100)
		return err
	}))
	indexedIDs := make([]uuid.UUID, 0, len(indexedRows))
	for _, row := range indexedRows {
		indexedIDs = append(indexedIDs, row.ID)
	}
	require.Contains(t, indexedIDs, id, "valid Public listing remains indexable")
	reconcileForSale(t, tdb, ui)
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "transitionword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1)
	require.Equal(t, id, previews[0].ID)
	reconcileForSale(t, tdb, ui)
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "transitionword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1)
	require.Equal(t, id, previews[0].ID)
}

func TestIntegration_ForSaleTokenMatching(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-seller-a", "active")
	base := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	seedForSale(t, tdb, seller, "Kohaku Nishikigoi", "Kohaku", "premium import", base)
	seedForSale(t, tdb, seller, "Sanke Showa Bundle", "Sanke", "farm raised", base.Add(time.Hour))
	reconcileForSale(t, tdb, ui)

	// Whole-token match on title.
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "kohaku", nil, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"Kohaku Nishikigoi"}, titles(previews))

	// Partial token now matches via the prefix/infix tiers (Owner
	// requirement): "kohak" finds "Kohaku Nishikigoi".
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "kohak", nil, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"Kohaku Nishikigoi"}, titles(previews))

	// Infix-only query: "humi" is inside "Hishumi", never a prefix.
	// Seeded below in the ranking test; here the negative still holds:
	// an unrelated token matches nothing.
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "zzzqqq", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews))

	// Variety field participates.
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "sanke", nil, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"Sanke Showa Bundle"}, titles(previews))

	// Description field participates.
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "pelagic", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews))
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "premium", nil, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"Kohaku Nishikigoi"}, titles(previews))
}

func TestIntegration_ForSalePartialWordRankingTiers(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-rank-seller", "active")
	base := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	// Same recency for all three so ranking is decided by match tier
	// alone: whole-token > prefix > infix.
	seedForSale(t, tdb, seller, "Kohaku Nishikigoi", "Kohaku", "", base)
	seedForSale(t, tdb, seller, "Sakohaku Farm", "Sanke", "", base)
	reconcileForSale(t, tdb, ui)

	// "kohak": whole-token title hit ranks above the infix-only hit.
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "kohak", nil, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"Kohaku Nishikigoi", "Sakohaku Farm"}, titles(previews),
		"whole-token/prefix must rank above infix")

	// Infix-only query: "humi" is a strict infix of "Hishumi".
	seedForSale(t, tdb, seller, "Hishumi Special", "Kohaku", "", base.Add(time.Hour))
	reconcileForSale(t, tdb, ui)
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "humi", nil, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"Hishumi Special"}, titles(previews))
}

func TestIntegration_ForSaleMultiwordPartialQuery(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-multi-seller", "active")
	base := time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC)
	seedForSale(t, tdb, seller, "Koi Kohaku", "Kohaku", "", base)
	seedForSale(t, tdb, seller, "Koi Sanke", "Sanke", "", base.Add(time.Hour))
	seedForSale(t, tdb, seller, "Kohaku Sanke", "Kohaku", "", base.Add(2*time.Hour))
	reconcileForSale(t, tdb, ui)

	// AND semantics: only the listing matching BOTH partial words.
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "koi koh", nil, 20)
	require.NoError(t, err)
	require.Equal(t, []string{"Koi Kohaku"}, titles(previews),
		"koi koh must not return listings matching only one word")
}

func TestIntegration_ForSaleTwoCharQueryStaysWholeToken(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-twochar-seller", "active")
	base := time.Date(2026, 11, 6, 10, 0, 0, 0, time.UTC)
	seedForSale(t, tdb, seller, "Kohaku Nishikigoi", "Kohaku", "", base)
	reconcileForSale(t, tdb, ui)

	// 2-char behavior preserved: whole-token "ko" is not a token, and
	// the n-gram tier stays off — no match, no error.
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "ko", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews))
}

func TestIntegration_ForSaleSuspendedSellerExcludedEvenWithStaleDoc(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-susp-seller", "active")
	id := seedForSale(t, tdb, seller, "Kohaku Dealt", "Kohaku", "", time.Now().UTC())
	reconcileForSale(t, tdb, ui)

	// Document EXISTS in the index before the suspension.
	docIDs, err := ui.ListDocIDs(context.Background(), searchES.ForSaleAlias, "", 100)
	require.NoError(t, err)
	require.Contains(t, docIDs, id.String())

	// Suspend the seller directly in PostgreSQL (no reconcile in
	// between) — the stale document must not leak through validation.
	_, err = tdb.Pool().Exec(context.Background(),
		`UPDATE users SET account_status = 'suspended', updated_at = NOW() WHERE id = $1`, seller)
	require.NoError(t, err)

	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "kohaku", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews), "suspended seller must never surface even with a stale index document")

	// Banned behaves the same.
	_, err = tdb.Pool().Exec(context.Background(),
		`UPDATE users SET account_status = 'banned', updated_at = NOW() WHERE id = $1`, seller)
	require.NoError(t, err)
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "kohaku", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews))
}

func TestIntegration_ForSaleProductTextChangePropagates(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-text-seller", "active")
	id := seedForSale(t, tdb, seller, "OldTitleWord", "Kohaku", "olddescword", time.Now().UTC())
	reconcileForSale(t, tdb, ui)

	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "oldtitleword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1)

	// Edit the PRODUCT text (the doc source) — the products trigger must
	// bump for_sales.search_rev so the next reconcile rewrites the doc.
	_, err = tdb.Pool().Exec(context.Background(), `
		UPDATE products SET title = 'NewTitleWord', description = 'newdescword', updated_at = NOW()
		WHERE id = (SELECT product_id FROM for_sales WHERE id = $1)`, id)
	require.NoError(t, err)

	reconcileForSale(t, tdb, ui)

	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "newtitleword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1, "new product title must be searchable after one reconcile")
	require.Equal(t, "NewTitleWord", previews[0].Title, "display truth comes from PostgreSQL")

	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "oldtitleword", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews), "old product title must stop matching after reconcile")

	// Variety-only edit also propagates.
	_, err = tdb.Pool().Exec(context.Background(), `
		UPDATE products SET variety_custom = 'Goshiki', updated_at = NOW()
		WHERE id = (SELECT product_id FROM for_sales WHERE id = $1)`, id)
	require.NoError(t, err)
	reconcileForSale(t, tdb, ui)
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "goshiki", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1)
}

func TestIntegration_ForSaleHardDeleteRemovesOrphanDoc(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-del-seller", "active")
	id := seedForSale(t, tdb, seller, "DeletableWord", "Kohaku", "", time.Now().UTC())
	reconcileForSale(t, tdb, ui)
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "deletableword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1)

	_, err = tdb.Pool().Exec(context.Background(), `DELETE FROM for_sales WHERE id = $1`, id)
	require.NoError(t, err)
	reconcileForSale(t, tdb, ui)

	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "deletableword", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews), "hard-deleted for_sale must vanish from Search")

	docIDs, err := ui.ListDocIDs(context.Background(), searchES.ForSaleAlias, "", 100)
	require.NoError(t, err)
	require.Empty(t, docIDs, "orphan document must be swept")
}

func TestIntegration_ForSaleStaleVersionCannotOverwrite(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-ver-seller", "active")
	id := seedForSale(t, tdb, seller, "VersionWord", "Kohaku", "", time.Now().UTC())
	// Canonical search eligibility requires a seller location projection.
	_, locErr := tdb.Pool().Exec(context.Background(),
		`UPDATE for_sales SET province_id = '31', city_id = '3171' WHERE id = $1`, id)
	require.NoError(t, locErr)
	// Bump the source revision so a strictly-older payload exists to
	// reject (doc writes always carry the source revision; version 0 is
	// only reachable before any source update).
	_, err := tdb.Pool().Exec(context.Background(),
		`UPDATE for_sales SET updated_at = NOW() WHERE id = $1`, id)
	require.NoError(t, err)
	reconcileForSale(t, tdb, ui)

	var rev int64
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT search_rev FROM for_sales WHERE id = $1`, id).Scan(&rev))
	require.GreaterOrEqual(t, rev, int64(1), "trigger must have produced a revision")

	stale, err := ui.BulkUpsertDocs(context.Background(), searchES.ForSaleAlias, []searchES.DocWrite{
		{ID: id, Doc: searchES.BuildForSaleDoc(id, "StaleWord", "", "", nil, nil, "active", time.Now().UTC()), Rev: rev - 1},
	})
	require.NoError(t, err)
	require.Equal(t, 1, stale, "older revision must be counted as stale")
	reconcileForSale(t, tdb, ui)
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "staleword", nil, 20)
	require.NoError(t, err)
	require.Empty(t, titles(previews))
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "versionword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1, "document must answer to the CURRENT source state")
}

func TestIntegration_ForSaleRankedPaginationNoDupNoSkip(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-rankpage-seller", "active")
	same := time.Date(2026, 11, 7, 9, 0, 0, 0, time.UTC)
	// Distinct tiers, identical recency: exact > whole-token > infix.
	// Score differences must not break subsequent cursor pages.
	seedForSale(t, tdb, seller, "Kohaku", "Kohaku", "", same)
	seedForSale(t, tdb, seller, "Kohaku Farm", "Kohaku", "", same)
	seedForSale(t, tdb, seller, "Sakohaku Farm", "Sanke", "", same)
	reconcileForSale(t, tdb, ui)

	seen := map[string]bool{}
	var cursor *entity.ForSaleCursor
	var order []string
	for i := 0; i < 3; i++ {
		page, next, err := searchForSaleViaRepo(t, tdb, ui, "kohaku", cursor, 1)
		require.NoError(t, err)
		require.Len(t, page, 1, "page %d", i)
		require.False(t, seen[page[0].Title], "cursor must never repeat a row: %s", page[0].Title)
		seen[page[0].Title] = true
		order = append(order, page[0].Title)
		cursor = next
	}
	require.Equal(t, []string{"Kohaku", "Kohaku Farm", "Sakohaku Farm"}, order,
		"pages must follow exact > whole-token > infix across cursor boundaries")
	require.Nil(t, cursor, "terminal page must have no cursor")
}

func TestIntegration_ForSaleIneligibleCandidateDoesNotConsumeKeysetPage(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	elig := seedSellerAccount(t, tdb, "fs-page-elig", "active")
	banned := seedSellerAccount(t, tdb, "fs-page-banned", "active")
	base := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	// Titles share the whole token "zulu" so ONE query matches all three.
	seedForSale(t, tdb, elig, "Zulu One", "Kohaku", "", base)
	seedForSale(t, tdb, banned, "Zulu Two", "Kohaku", "", base.Add(time.Hour))
	seedForSale(t, tdb, elig, "Zulu Three", "Kohaku", "", base.Add(2*time.Hour))
	_, err := tdb.Pool().Exec(context.Background(),
		`UPDATE users SET account_status = 'banned', updated_at = NOW() WHERE id = $1`, banned)
	require.NoError(t, err)
	reconcileForSale(t, tdb, ui)

	// Recency order: Three (t+2h), Two (t+1h, banned), One (t).
	// limit=1 → page 0 = Three; cursor resumes after Three → page 1 must
	// be One: the banned candidate is skipped without consuming the
	// keyset or silently truncating the sequence.
	page0, next, err := searchForSaleViaRepo(t, tdb, ui, "zulu", nil, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"Zulu Three"}, titles(page0))
	require.NotNil(t, next, "has_more must be true while raw candidates remain")

	page1, next2, err := searchForSaleViaRepo(t, tdb, ui, "zulu", next, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"Zulu One"}, titles(page1), "rejected candidate must not consume the keyset page")
	require.Nil(t, next2, "terminal page must have no cursor")
}

func TestIntegration_ForSaleCursorTieBreakNoDupNoSkip(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-tie-seller", "active")
	same := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	// Titles share the whole token "yan" so ONE query matches all three
	// despite identical created_at.
	for _, title := range []string{"Yan One", "Yan Two", "Yan Three"} {
		seedForSale(t, tdb, seller, title, "Kohaku", "", same)
	}
	reconcileForSale(t, tdb, ui)

	seen := map[string]bool{}
	var cursor *entity.ForSaleCursor
	for i := 0; i < 3; i++ {
		page, next, err := searchForSaleViaRepo(t, tdb, ui, "yan", cursor, 1)
		require.NoError(t, err)
		require.Len(t, page, 1, "page %d", i)
		require.False(t, seen[page[0].Title], "cursor must never repeat a row: %s", page[0].Title)
		seen[page[0].Title] = true
		cursor = next
	}
	require.Len(t, seen, 3, "ties on created_at must paginate without skip")
}

func TestIntegration_ForSaleEngineDownIsUnavailableNotSQLFallback(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	deadClient, err := searchES.NewClient("http://127.0.0.1:1", "", "")
	require.NoError(t, err)
	deadEngine := searchES.NewIndex(deadClient, nil)
	_, _, err = searchForSaleViaRepo(t, tdb, deadEngine, "koi", nil, 20)
	require.Error(t, err)
	require.ErrorIs(t, err, entity.ErrSearchUnavailable,
		"engine failure must surface the canonical sentinel (handler maps it to 503 SEARCH_UNAVAILABLE)")
}

func TestIntegration_ForSaleRebuildIndexFlipAndIdempotentRerun(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeForSaleIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seller := seedSellerAccount(t, tdb, "fs-rebuild-seller", "active")
	seedForSale(t, tdb, seller, "RebuildWord", "Kohaku", "", time.Now().UTC())
	reconcileForSale(t, tdb, ui)

	database := db.NewFromPool(tdb.Pool())
	ctx := context.Background()

	// First rebuild: writes, validates, flips, removes old physicals.
	_, err := searchES.RebuildIndex(ctx, database, ui, searchES.ForSaleAlias,
		searchES.ForSaleIndexDefinition(), searchES.ForSaleDocSourcePager, searchES.CountForSaleDocSourceLive, 500, zaptest.NewLogger(t))
	require.NoError(t, err)
	previews, _, err := searchForSaleViaRepo(t, tdb, ui, "rebuildword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1)

	// Idempotent re-run.
	_, err = searchES.RebuildIndex(ctx, database, ui, searchES.ForSaleAlias,
		searchES.ForSaleIndexDefinition(), searchES.ForSaleDocSourcePager, searchES.CountForSaleDocSourceLive, 500, zaptest.NewLogger(t))
	require.NoError(t, err)
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "rebuildword", nil, 20)
	require.NoError(t, err)
	require.Len(t, previews, 1)

	// Failed validation must keep the previous alias serving: a lying
	// count baseline makes RebuildIndex error AFTER writing the fresh
	// physical — the alias must remain searchable.
	_, err = searchES.RebuildIndex(ctx, database, ui, searchES.ForSaleAlias,
		searchES.ForSaleIndexDefinition(), searchES.ForSaleDocSourcePager,
		func(ctx context.Context, tx db.Tx) (int64, error) { return 999, nil },
		500, zaptest.NewLogger(t))
	require.Error(t, err)
	previews, _, err = searchForSaleViaRepo(t, tdb, ui, "rebuildword", nil, 20)
	require.NoError(t, err, "alias must keep serving after a failed rebuild")
	require.Len(t, previews, 1)
}
