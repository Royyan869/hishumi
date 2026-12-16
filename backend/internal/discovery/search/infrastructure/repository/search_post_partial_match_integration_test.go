//go:build integration

package repository

// RUNTIME PROOF — Posts partial-word matching on real PostgreSQL (testdb)
// with real migrations (000225 pg_trgm + GIN trigram indexes).
//
// Covered acceptance points:
//   - trigram branch finds partial words (humi → Hishumi)
//   - multi-word partial queries use AND semantics (koi kohak)
//   - FTS matches rank above trigram-only matches (ts_rank 0 fallback)
//   - hashtag fallback still works, unchanged
//   - 1–2 char queries do not activate trigram matching
//   - private/hidden/deleted/ineligible posts never appear; total exact
//   - offset pagination has no duplicates or missing rows

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func seedTrigramAuthor(t *testing.T, ctx context.Context, tdb *testdb.TestDB, accountStatus string) uuid.UUID {
	t.Helper()
	return seedSearchVisibilityAuthor(t, ctx, tdb.Pool(), accountStatus, false)
}

func seedTrigramPost(
	t *testing.T, ctx context.Context, tdb *testdb.TestDB,
	authorID uuid.UUID, caption string,
) uuid.UUID {
	t.Helper()
	return seedSearchVisibilityPost(t, ctx, tdb.Pool(), authorID, "public", false, "active", false, caption)
}

func seedTrigramHashtag(t *testing.T, ctx context.Context, tdb *testdb.TestDB, postID uuid.UUID, hashtag string) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx,
		`INSERT INTO post_hashtags (post_id, hashtag, created_at) VALUES ($1, $2, NOW())`,
		postID, hashtag)
	require.NoError(t, err)
}

func searchPostViaRepo(t *testing.T, ctx context.Context, tdb *testdb.TestDB, q string, limit, offset int) ([]*entity.PostPreview, int) {
	t.Helper()
	repo := NewSearchRepository(nil, nil, nil)
	database := db.NewFromPool(tdb.Pool())
	var (
		previews []*entity.PostPreview
		total    int
	)
	err := database.WithTx(ctx, func(tx db.Tx) error {
		var searchErr error
		previews, total, searchErr = repo.SearchPost(ctx, tx, entity.SearchFilters{Query: q, Limit: limit, Offset: offset})
		return searchErr
	})
	require.NoError(t, err)
	return previews, total
}

func postCaptions(previews []*entity.PostPreview) []string {
	out := make([]string, 0, len(previews))
	for _, p := range previews {
		out = append(out, p.Caption)
	}
	return out
}

func TestSearchPost_PartialWordFindsHishumi(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	author := seedTrigramAuthor(t, ctx, tdb, "active")
	seedTrigramPost(t, ctx, tdb, author, "Hishumi")
	seedTrigramPost(t, ctx, tdb, author, "unrelated caption here")

	previews, total := searchPostViaRepo(t, ctx, tdb, "humi", 50, 0)
	require.Equal(t, 1, total, "humi must find exactly the Hishumi post")
	require.Equal(t, []string{"Hishumi"}, postCaptions(previews))
}

func TestSearchPost_MultiwordPartialQueryUsesAND(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	author := seedTrigramAuthor(t, ctx, tdb, "active")
	seedTrigramPost(t, ctx, tdb, author, "Koi Kohaku")
	seedTrigramPost(t, ctx, tdb, author, "Koi Sanke")
	seedTrigramPost(t, ctx, tdb, author, "Kohaku Sanke")

	// Partial second word: FTS alone cannot match (kohak is not a lexeme),
	// the trigram AND branch must carry it.
	previews, total := searchPostViaRepo(t, ctx, tdb, "koi kohak", 50, 0)
	require.Equal(t, 1, total, "koi kohak must match only the post containing both partial words")
	require.Equal(t, []string{"Koi Kohaku"}, postCaptions(previews))

	// Whole-word multiword still works through FTS.
	previews, total = searchPostViaRepo(t, ctx, tdb, "koi kohaku", 50, 0)
	require.Equal(t, 1, total)
	require.Equal(t, []string{"Koi Kohaku"}, postCaptions(previews))
}

func TestSearchPost_FTSRanksAboveTrigramOnly(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	author := seedTrigramAuthor(t, ctx, tdb, "active")
	// Seed the whole-token hit FIRST so recency alone would order it
	// last: only the ts_rank tier (FTS > 0 above trigram-only 0) can put
	// it first.
	seedTrigramPost(t, ctx, tdb, author, "Kohaku")
	seedTrigramPost(t, ctx, tdb, author, "Sakohaku farm")

	previews, total := searchPostViaRepo(t, ctx, tdb, "kohaku", 50, 0)
	require.Equal(t, 2, total)
	require.Equal(t, []string{"Kohaku", "Sakohaku farm"}, postCaptions(previews),
		"whole-token FTS match must rank above trigram-only partial match")
}

func TestSearchPost_HashtagFallbackStillWorks(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	author := seedTrigramAuthor(t, ctx, tdb, "active")
	tagged := seedTrigramPost(t, ctx, tdb, author, "wholly unrelated caption xyzzy")
	seedTrigramHashtag(t, ctx, tdb, tagged, "kohaku")
	seedTrigramPost(t, ctx, tdb, author, "another plain caption qwerty")

	previews, total := searchPostViaRepo(t, ctx, tdb, "kohaku", 50, 0)
	require.Equal(t, 1, total, "hashtag fallback must still find the tagged post")
	require.Equal(t, tagged, previews[0].ID)
}

func TestSearchPost_ShortQuerySkipsTrigramBranch(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	author := seedTrigramAuthor(t, ctx, tdb, "active")
	// "ko" is a substring of Kohaku but must NOT match: FTS lexeme 'ko'
	// does not exist and the trigram branch is gated on len>=3.
	seedTrigramPost(t, ctx, tdb, author, "Kohaku")

	previews, total := searchPostViaRepo(t, ctx, tdb, "ko", 50, 0)
	require.Equal(t, 0, total, "2-char query must not activate trigram matching")
	require.Empty(t, previews)

	previews, total = searchPostViaRepo(t, ctx, tdb, "k", 50, 0)
	require.Equal(t, 0, total, "1-char query must not activate trigram matching")
	require.Empty(t, previews)
}

func TestSearchPost_PartialMatchRespectsEligibility(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	author := seedTrigramAuthor(t, ctx, tdb, "active")
	suspended := seedTrigramAuthor(t, ctx, tdb, "suspended")
	visible := seedTrigramPost(t, ctx, tdb, author, "Hishumi eligible")
	_ = visible
	// Ineligible rows whose captions WOULD trigram-match.
	seedSearchVisibilityPost(t, ctx, tdb.Pool(), author, "private", false, "active", false, "Hishumi private")
	seedSearchVisibilityPost(t, ctx, tdb.Pool(), author, "public", true, "active", false, "Hishumi hidden")
	seedSearchVisibilityPost(t, ctx, tdb.Pool(), author, "public", false, "active", true, "Hishumi deleted")
	seedSearchVisibilityPost(t, ctx, tdb.Pool(), suspended, "public", false, "active", false, "Hishumi suspended")

	previews, total := searchPostViaRepo(t, ctx, tdb, "humi", 50, 0)
	require.Equal(t, 1, total, "only the eligible post may surface through the trigram branch")
	require.Equal(t, []string{"Hishumi eligible"}, postCaptions(previews))
}

func TestSearchPost_TrigramPaginationNoDupNoSkip(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	author := seedTrigramAuthor(t, ctx, tdb, "active")
	for _, cap := range []string{"Hishumi one", "Hishumi two", "Hishumi three"} {
		seedTrigramPost(t, ctx, tdb, author, cap)
	}

	seen := map[string]bool{}
	for offset := 0; offset < 3; offset++ {
		previews, total := searchPostViaRepo(t, ctx, tdb, "humi", 1, offset)
		require.Equal(t, 3, total, "total must stay exact across pages")
		require.Len(t, previews, 1, "page %d", offset)
		require.False(t, seen[previews[0].Caption], "cursor-less offset pages must not repeat: %s", previews[0].Caption)
		seen[previews[0].Caption] = true
	}
	require.Len(t, seen, 3)

	// Offset beyond the eligible sequence is empty with the exact total.
	previews, total := searchPostViaRepo(t, ctx, tdb, "humi", 1, 10)
	require.Equal(t, 3, total)
	require.Empty(t, previews)
}

func TestSearchPost_TrigramIndexArtifactsAndPlan(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	// Migration artifacts: extension + both GIN trigram indexes, valid.
	var ext string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT extname FROM pg_extension WHERE extname = 'pg_trgm'`).Scan(&ext))
	require.Equal(t, "pg_trgm", ext)

	for _, idx := range []string{"idx_posts_caption_trgm", "idx_post_hashtags_hashtag_trgm"} {
		var valid bool
		require.NoError(t, tdb.Pool().QueryRow(ctx,
			`SELECT indisvalid FROM pg_index WHERE indexrelid = to_regclass($1)`, "public."+idx).Scan(&valid),
			"index %s must exist", idx)
		require.True(t, valid, "index %s must be valid", idx)
	}

	// Plan evidence. Two EXPLAINs (COSTS OFF, never ANALYZE):
	//  1. the standalone trigram predicate must be servable by the GIN
	//     trigram index (seqscan off forces the planner's hand and proves
	//     indexability — the actual requirement);
	//  2. the full federated predicate is logged as-is: on small fixture
	//     tables the planner legitimately prefers the visibility btree
	//     plus a filter, which is correct cost-based behavior, not proof
	//     against the index.
	author := seedTrigramAuthor(t, ctx, tdb, "active")
	for i := 0; i < 50; i++ {
		seedTrigramPost(t, ctx, tdb, author, fmt.Sprintf("Hishumi pond post number %d", i))
	}
	database := db.NewFromPool(tdb.Pool())
	var trigramPlan, fullPlan string
	err := database.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
			return err
		}
		explain := func(q string) (string, error) {
			rows, err := tx.Query(ctx, `EXPLAIN (COSTS OFF) `+q)
			if err != nil {
				return "", err
			}
			defer rows.Close()
			var sb strings.Builder
			for rows.Next() {
				var line string
				if err := rows.Scan(&line); err != nil {
					return "", err
				}
				sb.WriteString(line + "\n")
			}
			return sb.String(), rows.Err()
		}
		var err error
		trigramPlan, err = explain(`SELECT c.id FROM posts c WHERE c.caption ILIKE '%hishumi%' ESCAPE '\'`)
		if err != nil {
			return err
		}
		fullPlan, err = explain(`
			SELECT c.id FROM posts c
			WHERE c.status = 'active' AND c.deleted_at IS NULL AND c.is_hidden = false
			  AND c.visibility = 'public'
			  AND (c.search_vector @@ plainto_tsquery('simple', 'hishumi pond')
			    OR (c.caption ILIKE '%hishumi%' ESCAPE '\' AND c.caption ILIKE '%pond%' ESCAPE '\'))`)
		return err
	})
	require.NoError(t, err)
	t.Logf("standalone trigram plan (seqscan off):\n%s", trigramPlan)
	t.Logf("full federated plan (seqscan off):\n%s", fullPlan)
	require.Contains(t, trigramPlan, "idx_posts_caption_trgm",
		"caption trigram predicate must be servable by the GIN trigram index")
}
