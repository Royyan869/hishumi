package repository

// SOURCE LOCK — Search For Sale has exactly ONE text-matching authority
// (the Elasticsearch engine). The PostgreSQL inline-tsvector
// implementation is purged; these locks fail if any SQL text-matching
// path is reintroduced, which would create a silent second authority or
// an SQL fallback. Eligibility predicates live in the validation helper,
// page assembly in SearchForSales — both regions are locked together.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// extractFuncSrcBySig bounds a source region from the given signature to
// the function's column-0 closing brace, so trailing neighbor content
// never leaks into the lock.
func extractFuncSrcBySig(t *testing.T, sig string) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "search_repository_impl.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read search_repository_impl.go: %v", err)
	}
	src := string(b)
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

func TestSearchForSales_NoSQLTextMatchingFallback(t *testing.T) {
	src := extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) SearchForSales") +
		extractFuncSrcBySig(t, "func (r *SearchRepositoryImpl) validateForSaleCandidates")

	forbidden := []struct {
		description string
		token       string
	}{
		{"inline tsvector must not return", "tsvector"},
		{"tsquery must not return", "plainto_tsquery"},
		{"ILIKE substring matching must not return", "ILIKE"},
		{"pattern wildcard construction must not return", `"%`},
		{"a COUNT companion query must not return", "COUNT("},
		{"SQL keyset predicate must not return (the engine owns ordering)", "fps.created_at, fps.id"},
		{"SQL OFFSET must not return (the engine owns paging)", "OFFSET $"},
	}
	for _, tt := range forbidden {
		if strings.Contains(src, tt.token) {
			t.Errorf("SearchForSales contains FORBIDDEN pattern — %s\n  token: %q", tt.description, tt.token)
		}
	}

	required := []struct {
		description string
		token       string
	}{
		{"engine candidate call", "r.forSaleEngine.SearchForSaleCandidates"},
		{"unavailable sentinel on engine failure", "entity.ErrSearchUnavailable"},
		{"page assembly keeps filling until valid rows or exhaustion", "len(valid) + 1"},
		{"candidate scan safety bound", "searchForSaleMaxCandidateScan"},
		{"batched PostgreSQL eligibility validation + display load", "fps.id = ANY("},
		{"canonical public-discovery authority", `ForSalePublicDiscoveryPredicateSQL("fps", "u")`},
	}
	for _, tt := range required {
		if !strings.Contains(src, tt.token) {
			t.Errorf("SearchForSales missing required token: %s\n  token: %q", tt.description, tt.token)
		}
	}
}
