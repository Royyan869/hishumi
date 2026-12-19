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
	modRelBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	modRelLineComment  = regexp.MustCompile(`(?m)//.*$`)
	modRelOwnerSQL     = regexp.MustCompile(`(?i)\b(FROM|JOIN|INTO|UPDATE)\s+(public\.)?(posts|user_blocks)\b`)
)

func readModRelSource(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func stripModRelComments(src string) string {
	src = modRelBlockComment.ReplaceAllString(src, "")
	return modRelLineComment.ReplaceAllString(src, "")
}

// TestFeedSearchModerationRelationshipOwnershipShape locks owner boundaries:
//   - posts moderation (Social/Post) is consumed via postquery.Reader;
//   - bidirectional user_blocks relationship (Social/Graph) is consumed via
//     graphquery.Reader;
//   - Feed/Search delivery/http production code contains no direct SQL to
//     owners' tables;
//   - owner query packages own the read-only SQL;
//   - composition root wires both contracts explicitly.
func TestFeedSearchModerationRelationshipOwnershipShape(t *testing.T) {
	for _, dir := range []string{
		filepath.Join("..", "internal", "social", "feed", "delivery", "http"),
		filepath.Join("..", "internal", "discovery", "search", "delivery", "http"),
	} {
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
			src := stripModRelComments(string(b))
			if loc := modRelOwnerSQL.FindString(src); loc != "" {
				t.Errorf("%s contains direct owner-table SQL %q; use Social/Post or Social/Graph query contracts", filepath.ToSlash(path), loc)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}

	feedViewer := stripModRelComments(readModRelSource(t, "../internal/social/feed/delivery/http/feed_viewercontext.go"))
	for _, required := range []string{
		"postReader postquery.Reader",
		"graphReader graphquery.Reader",
		"postReader.GetPostModerationFacts(ctx, tx, postIDs)",
		"graphReader.GetBidirectionalBlockedUserIDs(ctx, tx, viewerID, authorIDs)",
	} {
		if !strings.Contains(feedViewer, required) {
			t.Errorf("feed_viewercontext.go missing owner contract token %q", required)
		}
	}

	searchViewer := stripModRelComments(readModRelSource(t, "../internal/discovery/search/delivery/http/search_viewercontext.go"))
	for _, required := range []string{
		"postReader postquery.Reader",
		"graphReader graphquery.Reader",
		"postReader.GetPostModerationFacts(ctx, tx, postIDs)",
		"graphReader.GetBidirectionalBlockedUserIDs(ctx, tx, viewerID, authorIDs)",
	} {
		if !strings.Contains(searchViewer, required) {
			t.Errorf("search_viewercontext.go missing owner contract token %q", required)
		}
	}

	for rel, tokens := range map[string][]string{
		"../internal/social/feed/delivery/http/feed_handler.go": {
			"func (h *FeedHandler) SetPostQuery(reader postquery.Reader)",
			"func (h *FeedHandler) SetGraphQuery(reader graphquery.Reader)",
			"hydrateFeedTargetContext(ctx, tx, h.identityQuery, h.postQuery, result.Items)",
			"hydrateFeedRelationship(ctx, tx, h.graphQuery, vc, result.Items)",
		},
		"../internal/discovery/search/delivery/http/search_handler.go": {
			"func (h *SearchHandler) SetPostQuery(reader postquery.Reader)",
			"func (h *SearchHandler) SetGraphQuery(reader graphquery.Reader)",
			"hydrateSearchPostTargetContext(ctx, tx, h.identityQuery, h.postQuery, posts)",
			"hydrateSearchPostRelationship(ctx, tx, h.graphQuery, vc, posts)",
		},
	} {
		src := readModRelSource(t, rel)
		for _, token := range tokens {
			if !strings.Contains(src, token) {
				t.Errorf("%s missing consumer contract wiring %q", rel, token)
			}
		}
	}

	postQuery := readModRelSource(t, "../internal/social/post/query/query.go")
	for _, required := range []string{
		"GetPostModerationFacts(ctx context.Context, tx db.Tx, postIDs []uuid.UUID)",
		"SELECT id, is_hidden",
		"FROM posts",
	} {
		if !strings.Contains(postQuery, required) {
			t.Errorf("social/post/query missing moderation contract token %q", required)
		}
	}
	for _, pattern := range []*regexp.Regexp{
		regexp.MustCompile(`(?im)^\s*INSERT\s+INTO\b`),
		regexp.MustCompile(`(?im)^\s*UPDATE\s+[a-z_][a-z0-9_]*\b`),
		regexp.MustCompile(`(?im)^\s*DELETE\s+FROM\b`),
		regexp.MustCompile(`\.Exec\(`),
	} {
		if loc := pattern.FindString(postQuery); loc != "" {
			t.Errorf("social/post/query must remain read-only, found %q", strings.TrimSpace(loc))
		}
	}

	graphQuery := readModRelSource(t, "../internal/social/graph/query/query.go")
	for _, required := range []string{
		"GetBidirectionalBlockedUserIDs(",
		"FROM user_blocks",
		"blocker_id = $1 AND blocked_id = ANY($2)",
		"blocked_id = $1 AND blocker_id = ANY($2)",
	} {
		if !strings.Contains(graphQuery, required) {
			t.Errorf("social/graph/query missing relationship contract token %q", required)
		}
	}
	for _, pattern := range []*regexp.Regexp{
		regexp.MustCompile(`(?im)^\s*INSERT\s+INTO\b`),
		regexp.MustCompile(`(?im)^\s*UPDATE\s+[a-z_][a-z0-9_]*\b`),
		regexp.MustCompile(`(?im)^\s*DELETE\s+FROM\b`),
		regexp.MustCompile(`\.Exec\(`),
	} {
		if loc := pattern.FindString(graphQuery); loc != "" {
			t.Errorf("social/graph/query must remain read-only, found %q", strings.TrimSpace(loc))
		}
	}

	deps := readModRelSource(t, "../internal/serverboot/dependencies.go")
	for _, required := range []string{
		"postQueryReader := postQuery.NewPostgresReader(db.Pgx())",
		"graphQueryReader := graphQuery.NewPostgresReader(db.Pgx())",
		"feedHandler.SetPostQuery(postQueryReader)",
		"feedHandler.SetGraphQuery(graphQueryReader)",
		"searchHandler.SetPostQuery(postQueryReader)",
		"searchHandler.SetGraphQuery(graphQueryReader)",
	} {
		if !strings.Contains(deps, required) {
			t.Errorf("composition root missing owner query wiring %q", required)
		}
	}
}
