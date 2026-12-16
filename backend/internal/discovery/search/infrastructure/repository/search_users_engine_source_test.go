package repository

// SOURCE LOCK — Search Users has exactly ONE text-matching authority
// (the Elasticsearch engine). The previous PostgreSQL ILIKE + COUNT
// implementation is purged; these locks fail if any SQL matching path is
// reintroduced, which would create a silent second authority or an SQL
// fallback.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// extractUsersFuncSrc bounds the source region from the SearchUsers
// signature to the function's column-0 closing brace, so trailing
// neighbor doc comments (which legitimately mention other domains'
// matching) never leak into the lock.
func extractUsersFuncSrc(t *testing.T) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "search_repository_impl.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read search_repository_impl.go: %v", err)
	}
	src := string(b)
	sig := "func (r *SearchRepositoryImpl) SearchUsers"
	start := strings.Index(src, sig)
	if start < 0 {
		t.Fatalf("signature not found: %s", sig)
	}
	rest := src[start:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatalf("closing brace not found for %s", sig)
	}
	return rest[:end+len("\n}\n")]
}

func TestSearchUsers_NoSQLMatchingFallback(t *testing.T) {
	src := extractUsersFuncSrc(t)

	forbidden := []struct {
		description string
		token       string
	}{
		{"ILIKE substring matching must not return", "ILIKE"},
		{"pattern wildcard construction must not return", `"%`},
		{"a COUNT(*) companion query must not return (total comes from the engine)", "COUNT("},
		{"ORDER BY on SQL must not return (engine order is canonical)", "ORDER BY"},
	}
	for _, tt := range forbidden {
		if strings.Contains(src, tt.token) {
			t.Errorf("SearchUsers contains FORBIDDEN pattern — %s\n  token: %q", tt.description, tt.token)
		}
	}

	required := []struct {
		description string
		token       string
	}{
		{"engine candidate call", "r.usersEngine.SearchUserCandidates"},
		{"unavailable sentinel on engine failure", "entity.ErrSearchUnavailable"},
		{"too-broad sentinel on candidate overflow", "entity.ErrQueryTooBroad"},
		{"scan safety bound", "searchUsersMaxCandidateScan"},
		{"batched PostgreSQL eligibility validation", "u.id = ANY("},
		{"active-account validation gate", "u.account_status = 'active'"},
		{"soft-delete validation gate", "u.deleted_at IS NULL"},
		{"exact total is the eligible count, never the engine total", "len(eligible)"},
	}
	for _, tt := range required {
		if !strings.Contains(src, tt.token) {
			t.Errorf("SearchUsers missing required token: %s\n  token: %q", tt.description, tt.token)
		}
	}

	// The engine's raw candidate total must never be echoed as [total].
	if strings.Contains(src, "int(total), nil") || strings.Contains(src, "int(engineTotal)") {
		t.Error("SearchUsers must not return the engine candidate count as total")
	}
}
