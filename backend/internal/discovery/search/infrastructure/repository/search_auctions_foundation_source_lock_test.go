package repository

// Auction Search CUTOVER LOCK — the query path is Elasticsearch-backed.
//
// After the Owner-decided cutover (Opsi B: whole-token matching on the
// existing hishumi_simple mapping), SearchAuctions must:
//   - use the AuctionSearchEngine as the single text-matching authority;
//   - answer the canonical sentinels on engine failure / overflow;
//   - carry NO SQL text-matching residue (ILIKE, COUNT-DISTINCT paging).
// The eligibility predicates live in validateAuctionCandidates and are
// locked by search_seller_eligibility_test.go.

import (
	"strings"
	"testing"
)

func TestSearchAuctions_CutoverUsesElasticsearchAuthority(t *testing.T) {
	src := extractSearchFuncSrc(t, "func (r *SearchRepositoryImpl) SearchAuctions")

	required := []string{
		"auctionEngine",
		"SearchAuctionCandidates",
		"entity.ErrSearchUnavailable",
		"entity.ErrQueryTooBroad",
		"searchAuctionMaxCandidateScan",
		"validateAuctionCandidates",
	}
	for _, token := range required {
		if !strings.Contains(src, token) {
			t.Errorf("SearchAuctions must keep its Elasticsearch cutover authority — missing token: %q", token)
		}
	}

	forbidden := []string{
		"ILIKE",
		"SELECT COUNT(DISTINCT",
		"a.status IN ('scheduled', 'active')", // eligibility predicates live in validateAuctionCandidates, not here
	}
	for _, token := range forbidden {
		if strings.Contains(src, token) {
			t.Errorf("SearchAuctions contains FORBIDDEN SQL search residue — %q must not appear in the cutover query path", token)
		}
	}
}

func TestSearchAuctions_CutoverValidationKeepsEligibilityGates(t *testing.T) {
	src := extractSearchFuncSrc(t, "func (r *SearchRepositoryImpl) validateAuctionCandidates")

	required := []string{
		"a.status IN ('scheduled', 'active')",
		"u.account_status = 'active'",
		"u.deleted_at IS NULL",
		"ActiveSellerMarketAuthoritySQL",
	}
	for _, token := range required {
		if !strings.Contains(src, token) {
			t.Errorf("validateAuctionCandidates must keep the canonical eligibility gate — missing token: %q", token)
		}
	}

	forbidden := []string{
		"ILIKE",
	}
	for _, token := range forbidden {
		if strings.Contains(src, token) {
			t.Errorf("validateAuctionCandidates must never re-grow a text-matching predicate — found: %q", token)
		}
	}
}
