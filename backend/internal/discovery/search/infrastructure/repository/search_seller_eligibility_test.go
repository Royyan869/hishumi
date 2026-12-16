package repository

// SELLER ELIGIBILITY — canonical public search seller gates.
//
// Owner decision (Nov 2026): products from suspended sellers must NOT
// appear in public Search. For-sale search admits ONLY sellers with
// account_status = 'active' AND deleted_at IS NULL, joined fail-closed
// (INNER JOIN — an orphaned for_sale row is a data-integrity violation
// and is excluded, never fail-opened into results).
//
// Auction search applies the SAME Owner-locked gate (auction seller
// eligibility micro-fix): ONLY account_status = 'active' AND
// deleted_at IS NULL sellers are admitted — suspended, banned and
// soft-deleted sellers are excluded, and a missing users row fails
// closed. This file locks each query to ITS shape so the policies can
// never silently drift into each other.
//
// Uses source-file inspection with per-function extraction (same pattern
// family as search_repost_governance_fix1_test.go) because the SQL strings
// are local variables built inside the repository methods.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// readImplFile reads search_repository_impl.go relative to the calling
// test file. Shared helper for whole-file source locks.
func readImplFile(t *testing.T) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "search_repository_impl.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read search_repository_impl.go: %v", err)
	}
	return string(b)
}

// extractSearchFuncSrc returns the source region of one repository method,
// bounded from its signature to the next top-level func. This keeps token
// assertions scoped to a single query instead of the whole file.
func extractSearchFuncSrc(t *testing.T, signature string) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "search_repository_impl.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read search_repository_impl.go: %v", err)
	}
	src := string(b)
	start := strings.Index(src, signature)
	if start < 0 {
		t.Fatalf("signature not found in search_repository_impl.go: %s", signature)
	}
	rest := src[start+len(signature):]
	end := strings.Index(rest, "\nfunc ")
	if end < 0 {
		// Last function in the file: bound to end-of-file.
		end = len(rest)
	}
	return src[start : start+len(signature)+end]
}

// TestSearchForSales_SellerEligibilityActiveOnly verifies the canonical
// Owner rule on the For Sale PostgreSQL validation query: suspended,
// banned and deleted sellers are excluded, and the join is fail-closed.
func TestSearchForSales_SellerEligibilityActiveOnly(t *testing.T) {
	src := extractSearchFuncSrc(t, "func (r *SearchRepositoryImpl) validateForSaleCandidates")

	required := []struct {
		description string
		token       string
	}{
		{
			"fail-closed INNER JOIN on users",
			"JOIN users u ON u.id = fps.seller_id",
		},
		{
			"single canonical public discovery predicate",
			`sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")`,
		},
	}
	for _, tt := range required {
		if !strings.Contains(src, tt.token) {
			t.Errorf("SearchForSales missing seller eligibility token: %s\n  token: %q", tt.description, tt.token)
		}
	}

	forbidden := []struct {
		description string
		token       string
	}{
		{
			"old fail-open banned-only predicate must be gone",
			"!= 'banned'",
		},
		{
			"old fail-open orphan guard must be gone",
			"u.id IS NULL OR",
		},
		{
			"LEFT JOIN users would resurrect fail-open semantics",
			"LEFT JOIN users u ON u.id = fps.seller_id",
		},
	}
	for _, tt := range forbidden {
		if strings.Contains(src, tt.token) {
			t.Errorf("SearchForSales contains FORBIDDEN pattern — %s\n  token: %q", tt.description, tt.token)
		}
	}
}

// TestSearchForSales_InventoryAndMarketAuthorityPredicates verifies the
// non-seller eligibility gates are preserved on the canonical
// PostgreSQL validation query (the engine owns matching; the database
// still owns eligibility).
func TestSearchForSales_InventoryAndMarketAuthorityPredicates(t *testing.T) {
	src := extractSearchFuncSrc(t, "func (r *SearchRepositoryImpl) validateForSaleCandidates")

	required := []string{
		`sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")`,
	}
	for _, token := range required {
		if !strings.Contains(src, token) {
			t.Errorf("SearchForSales missing eligibility token: %q", token)
		}
	}
}

// TestSearchAuctions_SellerEligibilityActiveOnly verifies the Owner-locked
// auction seller gate on the PostgreSQL validation query
// (validateAuctionCandidates — the cutover moved eligibility out of the
// matching path): ONLY active, non-deleted sellers are admitted
// (suspended + banned covered by the = 'active' predicate), and no
// fail-open orphan branch exists — an auction whose users row is missing
// fails closed via the NULL predicate.
func TestSearchAuctions_SellerEligibilityActiveOnly(t *testing.T) {
	src := extractSearchFuncSrc(t, "func (r *SearchRepositoryImpl) validateAuctionCandidates")

	required := []struct {
		description string
		token       string
		minCount    int
	}{
		{
			"active-only account gate (covers suspended + banned)",
			"u.account_status = 'active'",
			1,
		},
		{
			"soft-delete gate",
			"u.deleted_at IS NULL",
			1,
		},
	}
	for _, tt := range required {
		if count := strings.Count(src, tt.token); count < tt.minCount {
			t.Errorf(
				"SearchAuctions validation token appears %d time(s), want >=%d: %s\n  token: %q",
				count, tt.minCount, tt.description, tt.token,
			)
		}
	}

	forbidden := []struct {
		description string
		token       string
	}{
		{
			"old fail-open banned-only predicate must be gone",
			"!= 'banned'",
		},
		{
			"old fail-open orphan guard must be gone",
			"u.id IS NULL OR",
		},
	}
	for _, tt := range forbidden {
		if strings.Contains(src, tt.token) {
			t.Errorf("SearchAuctions contains FORBIDDEN pattern — %s\n  token: %q", tt.description, tt.token)
		}
	}
}
