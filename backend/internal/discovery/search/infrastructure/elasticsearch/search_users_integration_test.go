//go:build integration

package elasticsearch_test

// RUNTIME PROOF — Search Users on real PostgreSQL (testdb) and real
// Elasticsearch (ELASTICSEARCH_URL, default localhost:9200 from
// docker-compose). Every scenario seeds PostgreSQL, runs the real
// reconcile worker, and asserts through the real repository path.
//
// Covered acceptance points:
//   - two-tier matching: exact ranks first, prefix above infix, infix is
//     discoverable; matching is case-insensitive
//   - 2-char queries stay prefix-only (no n-gram clause)
//   - user_profiles username changes reach Search after one reconcile
//   - suspended / soft-deleted / banned accounts never reach results
//   - hard-deleted rows and orphan documents are removed by the sweep
//   - stale (lower-revision) writes cannot overwrite newer documents
//   - validation-rejected candidates never consume pagination slots
//   - reconcile is idempotent; alias bootstrap is idempotent
//   - engine-down translates to entity.ErrSearchUnavailable (→ 503), no SQL fallback

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/discovery/search/application"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	searchES "github.com/hishumi/backend/internal/discovery/search/infrastructure/elasticsearch"
	searchRepoImpl "github.com/hishumi/backend/internal/discovery/search/infrastructure/repository"
	searchIface "github.com/hishumi/backend/internal/discovery/search/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// requireUsersIndex pings the real cluster (ELASTICSEARCH_URL, default
// localhost:9200) and skips the test when it is unreachable, matching
// the testdb missing-database posture.
func requireUsersIndex(t *testing.T) *searchES.Index {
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
		t.Skipf("elasticsearch unreachable at %s — start it with `docker compose up -d elasticsearch`: %v", url, err)
	}
	return ui
}

// purgeAlias drops every <alias>-v* physical index so each test starts
// from an empty, freshly aliased index (v1).
func purgeAlias(t *testing.T, ui *searchES.Index, alias string, def map[string]interface{}) {
	t.Helper()
	ctx := context.Background()
	versions, err := ui.PhysicalVersions(ctx, alias)
	require.NoError(t, err)
	for _, v := range versions {
		require.NoError(t, ui.DeleteIndex(ctx, searchES.PhysicalName(alias, v)))
	}
	require.NoError(t, ui.EnsureAlias(ctx, alias, def))
}

// purgeUsersIndex drops every hishumi-users physical index so each test
// starts from an empty, freshly aliased index (v1).
func purgeUsersIndex(t *testing.T, ui *searchES.Index) {
	t.Helper()
	purgeAlias(t, ui, searchES.UsersAlias, searchES.UsersIndexDefinition())
}

func seedUser(t *testing.T, tdb *testdb.TestDB, username, accountStatus string, softDeleted bool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, deleted_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4::user_account_status_enum, CASE WHEN $5 THEN NOW() ELSE NULL END, NOW(), NOW())
	`, id, "fb-"+id.String(), id.String()+"@test.invalid", accountStatus, softDeleted)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(context.Background(), `
		INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
	`, uuid.New(), id, username)
	require.NoError(t, err)
	return id
}

func reconcile(t *testing.T, tdb *testdb.TestDB, ui *searchES.Index) {
	t.Helper()
	logger := zaptest.NewLogger(t)
	w := worker.NewSearchUsersReconcileWorker(tdb, ui, logger, 0)
	w.RunOnce(context.Background())
}

func searchViaRepo(t *testing.T, tdb *testdb.TestDB, engine searchIface.UsersSearchEngine, q string, limit, offset int) ([]*entity.UserPreview, int, error) {
	t.Helper()
	repo := searchRepoImpl.NewSearchRepository(engine, nil, nil)
	svc := application.NewSearchService(repo)
	database := db.NewFromPool(tdb.Pool())
	var (
		users []*entity.UserPreview
		total int
	)
	err := database.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		users, total, err = svc.SearchUsers(context.Background(), tx, entity.SearchFilters{Query: q, Limit: limit, Offset: offset})
		return err
	})
	return users, total, err
}

func usernames(users []*entity.UserPreview) []string {
	out := make([]string, 0, len(users))
	for _, u := range users {
		out = append(out, u.Username)
	}
	return out
}

func TestIntegration_UsersTwoTierMatchingAndRanking(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seedUser(t, tdb, "johanshop", "active", false)
	seedUser(t, tdb, "tokojohan", "active", false)
	seedUser(t, tdb, "JohanCapital", "active", false) // case-insensitivity
	reconcile(t, tdb, ui)

	// Owner requirement: johan → JohanShop (prefix tier).
	users, total, err := searchViaRepo(t, tdb, ui, "johan", 20, 0)
	require.NoError(t, err)
	got := usernames(users)
	require.ElementsMatch(t, []string{"johanshop", "tokojohan", "JohanCapital"}, got,
		"prefix AND infix must both match")
	require.Equal(t, 3, total, "total is the exact ELIGIBLE count across both tiers")
	// Prefix tier ranks above infix tier; the infix-only row sorts last.
	require.NotContains(t, got[:2], "tokojohan", "prefix hits must rank above the infix-only row")
	require.Equal(t, "tokojohan", got[2], "infix-only row must be discoverable but last")

	// Owner requirement: ohanshop → JohanShop (infix tier).
	users, _, err = searchViaRepo(t, tdb, ui, "ohanshop", 20, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"johanshop"}, usernames(users), "infix-only query must find JohanShop")

	// 2-char queries stay prefix-only: tokojohan must NOT match "jo".
	users, total, err = searchViaRepo(t, tdb, ui, "jo", 20, 0)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"johanshop", "JohanCapital"}, usernames(users),
		"2-char query is prefix-only by design (ngram clause gated on len>=3)")
	require.Equal(t, 2, total)
}

func TestIntegration_ExactUsernameRanksFirst(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seedUser(t, tdb, "johan", "active", false)
	seedUser(t, tdb, "johanshop", "active", false)
	seedUser(t, tdb, "tokojohan", "active", false)
	reconcile(t, tdb, ui)

	users, total, err := searchViaRepo(t, tdb, ui, "johan", 20, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"johan", "johanshop", "tokojohan"}, usernames(users),
		"exact > prefix > infix")
	require.Equal(t, 3, total)
}

func TestIntegration_UsernameChangePropagatesAfterOneReconcile(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	id := seedUser(t, tdb, "oldhandle", "active", false)
	reconcile(t, tdb, ui)
	users, _, err := searchViaRepo(t, tdb, ui, "oldhandle", 20, 0)
	require.NoError(t, err)
	require.Len(t, users, 1)

	// The canonical mutation: a profile edit bumps users.search_rev via
	// the user_profiles trigger — no application code involvement.
	_, err = tdb.Pool().Exec(context.Background(),
		`UPDATE user_profiles SET username = 'newhandle', updated_at = NOW() WHERE user_id = $1`, id)
	require.NoError(t, err)

	reconcile(t, tdb, ui)

	users, _, err = searchViaRepo(t, tdb, ui, "newhandle", 20, 0)
	require.NoError(t, err)
	require.Len(t, users, 1, "new username must be searchable after one reconcile")
	require.Equal(t, "newhandle", users[0].Username)

	users, _, err = searchViaRepo(t, tdb, ui, "oldhandle", 20, 0)
	require.NoError(t, err)
	require.Empty(t, usernames(users), "old prefix must stop matching after reconcile")
}

func TestIntegration_IneligibleAccountsNeverReachResults(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seedUser(t, tdb, "zoe-active", "active", false)
	seedUser(t, tdb, "zoe-suspended", "suspended", false)
	seedUser(t, tdb, "zoe-banned", "banned", false)
	seedUser(t, tdb, "zoe-deleted", "active", true)
	reconcile(t, tdb, ui)

	for _, q := range []string{"zoe-suspended", "zoe-banned", "zoe-deleted"} {
		users, _, err := searchViaRepo(t, tdb, ui, q, 20, 0)
		require.NoError(t, err)
		require.Empty(t, usernames(users), "ineligible account %q must never reach results", q)
	}
	users, total, err := searchViaRepo(t, tdb, ui, "zoe-", 20, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"zoe-active"}, usernames(users))
	require.Equal(t, 1, total, "ineligible accounts are excluded from total as well — it counts eligible matches only")
}

func TestIntegration_HardDeleteAndOrphanDocsConverge(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	id := seedUser(t, tdb, "goneuser", "active", false)
	reconcile(t, tdb, ui)
	users, _, err := searchViaRepo(t, tdb, ui, "goneuser", 20, 0)
	require.NoError(t, err)
	require.Len(t, users, 1)

	// Hard-delete: profile row first (avoid cascade-vs-trigger overlap),
	// then the user row itself. The next reconcile must remove the doc.
	_, err = tdb.Pool().Exec(context.Background(), `DELETE FROM user_profiles WHERE user_id = $1`, id)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	require.NoError(t, err)

	reconcile(t, tdb, ui)
	users, _, err = searchViaRepo(t, tdb, ui, "goneuser", 20, 0)
	require.NoError(t, err)
	require.Empty(t, usernames(users), "hard-deleted user must vanish from Search")

	// Orphan document: an index entry with no source row at all must be
	// removed by the orphan sweep.
	orphan := uuid.New()
	_, err = ui.BulkUpsertDocs(context.Background(), searchES.UsersAlias, []searchES.DocWrite{
		{ID: orphan, Doc: searchES.BuildUserDoc(orphan, "ghost-doc"), Rev: 1},
	})
	require.NoError(t, err)
	reconcile(t, tdb, ui)
	ids, err := ui.ListDocIDs(context.Background(), searchES.UsersAlias, "", 100)
	require.NoError(t, err)
	for _, raw := range ids {
		require.NotEqual(t, orphan.String(), raw, "orphan document must be swept")
	}
}

func TestIntegration_StaleVersionCannotOverwriteNewerDoc(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	id := seedUser(t, tdb, "currentname", "active", false)
	reconcile(t, tdb, ui)

	var rev int64
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT search_rev FROM users WHERE id = $1`, id).Scan(&rev))
	require.GreaterOrEqual(t, rev, int64(1), "trigger must have produced a revision")

	// A retry carrying an OLDER revision must be rejected as stale.
	stale, err := ui.BulkUpsertDocs(context.Background(), searchES.UsersAlias, []searchES.DocWrite{
		{ID: id, Doc: searchES.BuildUserDoc(id, "stalewriter"), Rev: 1},
	})
	require.NoError(t, err)
	if rev > 1 {
		require.Equal(t, 1, stale, "older revision must be counted as stale")
	}

	// The document still answers to the CURRENT state.
	reconcile(t, tdb, ui)
	users, _, err := searchViaRepo(t, tdb, ui, "currentname", 20, 0)
	require.NoError(t, err)
	require.Len(t, users, 1)
}

func TestIntegration_ValidationRejectedCandidatesDoNotConsumePagination(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seedUser(t, tdb, "pagea-active", "active", false)
	seedUser(t, tdb, "pageb-banned", "banned", false) // indexed, but ineligible
	seedUser(t, tdb, "pagec-active", "active", false)
	reconcile(t, tdb, ui)

	// Candidate order: pagea, pageb, pagec. pageb is indexed but banned —
	// PostgreSQL validation rejects it, so the EXACT eligible total is 2
	// and page 1 must be pagec: the rejected candidate neither appears
	// nor consumes the offset slot, and total never counts it.
	users, total, err := searchViaRepo(t, tdb, ui, "page", 1, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"pagea-active"}, usernames(users))
	require.Equal(t, 2, total, "total is the exact eligible count — pre-validation candidate counts are never returned")

	users, _, err = searchViaRepo(t, tdb, ui, "page", 1, 1)
	require.NoError(t, err)
	require.Equal(t, []string{"pagec-active"}, usernames(users), "rejected candidate must not consume the offset slot")

	// A page beyond the eligible sequence is empty but total stays exact
	// (parity with the pre-ES contract: offset beyond the set returned
	// empty + full total).
	users, total, err = searchViaRepo(t, tdb, ui, "page", 1, 5)
	require.NoError(t, err)
	require.Empty(t, usernames(users))
	require.Equal(t, 2, total)
}

func TestIntegration_ReconcileIdempotentAndAliasIdempotent(t *testing.T) {
	ui := requireUsersIndex(t)
	purgeUsersIndex(t, ui)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	seedUser(t, tdb, "stable-a", "active", false)
	seedUser(t, tdb, "stable-b", "active", false)
	reconcile(t, tdb, ui)
	first, err := ui.CountDocs(context.Background(), searchES.UsersAlias)
	require.NoError(t, err)

	reconcile(t, tdb, ui)
	second, err := ui.CountDocs(context.Background(), searchES.UsersAlias)
	require.NoError(t, err)
	require.Equal(t, first, second, "repeat reconcile must be idempotent")
	require.EqualValues(t, 2, second)

	// Alias bootstrap re-run must not disturb the index.
	require.NoError(t, ui.EnsureAlias(context.Background(), searchES.UsersAlias, searchES.UsersIndexDefinition()))
	third, err := ui.CountDocs(context.Background(), searchES.UsersAlias)
	require.NoError(t, err)
	require.Equal(t, second, third)
}

func TestIntegration_EngineDownIsUnavailableNotSQLFallback(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	deadClient, err := searchES.NewClient("http://127.0.0.1:1", "", "")
	require.NoError(t, err)
	deadEngine := searchES.NewIndex(deadClient, nil)
	_, _, err = searchViaRepo(t, tdb, deadEngine, "anything", 20, 0)
	require.Error(t, err)
	require.True(t, errors.Is(err, entity.ErrSearchUnavailable),
		"engine failure must surface the canonical sentinel (handler maps it to 503 SEARCH_UNAVAILABLE); got: %v", err)
}
