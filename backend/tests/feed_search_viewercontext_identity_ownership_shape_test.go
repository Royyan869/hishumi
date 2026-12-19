package tests

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	viewerCtxBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	viewerCtxLineComment  = regexp.MustCompile(`(?m)//.*$`)
	viewerCtxUsersSQL     = regexp.MustCompile(`(?i)\b(FROM|JOIN|INTO|UPDATE)\s+(public\.)?users\b`)
)

func readViewerCtxSource(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func stripViewerCtxComments(src string) string {
	src = viewerCtxBlockComment.ReplaceAllString(src, "")
	return viewerCtxLineComment.ReplaceAllString(src, "")
}

// TestFeedSearchViewerContext_IdentityOwnershipShape locks the Identity
// ownership boundary for Feed and Search viewer-context hydration:
//   - no delivery/http production file in Feed or Search issues SQL against
//     users directly;
//   - hydration consumes the Identity query contract
//     GetUsersLifecycleFacts (minimal account_status/deleted_at projection);
//   - handlers pass h.identityQuery explicitly instead of hiding DB access;
//   - the Identity query package remains the owner of users SQL.
func TestFeedSearchViewerContext_IdentityOwnershipShape(t *testing.T) {
	dirs := []string{
		filepath.Join("..", "internal", "social", "feed", "delivery", "http"),
		filepath.Join("..", "internal", "discovery", "search", "delivery", "http"),
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			src := stripViewerCtxComments(string(b))
			if loc := viewerCtxUsersSQL.FindString(src); loc != "" {
				t.Errorf("%s contains direct Identity users SQL %q; use identityquery.Reader", filepath.ToSlash(path), loc)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}

	feedViewer := stripViewerCtxComments(readViewerCtxSource(t, "../internal/social/feed/delivery/http/feed_viewercontext.go"))
	for _, required := range []string{
		"identityquery \"github.com/hishumi/backend/internal/identity/query\"",
		"identityReader identityquery.Reader",
		"GetUsersLifecycleFacts(ctx, tx,",
		"func constructFeedViewerContext(c *gin.Context, tx db.Tx, identityReader identityquery.Reader)",
		"func hydrateFeedTargetContext(",
		"func hydrateOriginalAuthorLifecycles(",
	} {
		if !strings.Contains(feedViewer, required) {
			t.Errorf("feed_viewercontext.go missing Identity contract token %q", required)
		}
	}

	searchViewer := stripViewerCtxComments(readViewerCtxSource(t, "../internal/discovery/search/delivery/http/search_viewercontext.go"))
	for _, required := range []string{
		"identityquery \"github.com/hishumi/backend/internal/identity/query\"",
		"identityReader identityquery.Reader",
		"GetUsersLifecycleFacts(ctx, tx,",
		"func constructSearchPostViewerContext(c *gin.Context, tx db.Tx, identityReader identityquery.Reader)",
	} {
		if !strings.Contains(searchViewer, required) {
			t.Errorf("search_viewercontext.go missing Identity contract token %q", required)
		}
	}

	searchHandler := stripViewerCtxComments(readViewerCtxSource(t, "../internal/discovery/search/delivery/http/search_handler.go"))
	for _, required := range []string{
		"hydratePostAuthorLifecycle(ctx, tx, h.identityQuery, posts)",
		"GetUsersLifecycleFacts(ctx, tx, ids)",
		"func hydratePostAuthorLifecycle(",
	} {
		if !strings.Contains(searchHandler, required) {
			t.Errorf("search_handler.go missing Identity contract token %q", required)
		}
	}

	feedHandler := stripViewerCtxComments(readViewerCtxSource(t, "../internal/social/feed/delivery/http/feed_handler.go"))
	for _, required := range []string{
		"constructFeedViewerContext(c, nil, h.identityQuery)",
		"constructFeedViewerContext(c, tx, h.identityQuery)",
		"hydrateFeedTargetContext(ctx, tx, h.identityQuery, h.postQuery, result.Items)",
		"hydrateOriginalAuthorLifecycles(ctx, tx, h.identityQuery, result.Items)",
	} {
		if !strings.Contains(feedHandler, required) {
			t.Errorf("feed_handler.go missing explicit identityQuery wiring %q", required)
		}
	}

	for _, required := range []string{
		"constructSearchPostViewerContext(c, tx, h.identityQuery)",
		"hydrateSearchPostTargetContext(ctx, tx, h.identityQuery, h.postQuery, posts)",
	} {
		if !strings.Contains(searchHandler, required) {
			t.Errorf("search_handler.go missing explicit identityQuery wiring %q", required)
		}
	}

	identityQuery := readViewerCtxSource(t, "../internal/identity/query/query.go")
	for _, required := range []string{
		"type UserLifecycleFacts struct",
		"GetUsersLifecycleFacts(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]UserLifecycleFacts, error)",
		"func (r *PostgresReader) GetUsersLifecycleFacts(",
		"SELECT id, COALESCE(account_status::text, ''), (deleted_at IS NOT NULL)",
		"FROM users",
		"q := r.querier(tx)",
	} {
		if !strings.Contains(identityQuery, required) {
			t.Errorf("identity/query/query.go missing lifecycle contract token %q", required)
		}
	}

	deps := readViewerCtxSource(t, "../internal/serverboot/dependencies.go")
	for _, required := range []string{
		"identityQueryReader := identityQuery.NewPostgresReader(db.Pgx())",
		"feedHandler.SetIdentityQuery(identityQueryReader)",
		"searchHandler.SetIdentityQuery(identityQueryReader)",
	} {
		if !strings.Contains(deps, required) {
			t.Errorf("composition root missing Identity query wiring token %q", required)
		}
	}
}
