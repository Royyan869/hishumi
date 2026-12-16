package http

// PROMOTED SIDECAR SELLER ELIGIBILITY — owner rule (Nov 2026): a seller
// whose account is not live and active must NEVER surface in public
// search, organic OR promoted. These locks verify the canonical
// SearchPromotionInjector enforces the rule fail-closed:
//   - the seller batch fetch only hydrates active, non-deleted accounts;
//   - the hydration loop DROPS candidates with no seller info instead of
//     fabricating an "active" lifecycle for them.
//
// Source-file inspection pattern (same family as the search repository
// SQL locks) because the fetch helpers build SQL inline against an
// unexported pool interface.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func readPromotionInjectorSrc(t *testing.T) string {
	t.Helper()
	_, thisFile, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(thisFile), "search_promotion_injector.go")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read search_promotion_injector.go: %v", err)
	}
	return string(b)
}

// extractPromotionRegion returns the source of one function bounded to
// the next top-level func, so tokens are scoped per method.
func extractPromotionRegion(t *testing.T, src, signature string) string {
	t.Helper()
	start := strings.Index(src, signature)
	if start < 0 {
		t.Fatalf("signature not found: %s", signature)
	}
	rest := src[start+len(signature):]
	end := strings.Index(rest, "\nfunc ")
	if end < 0 {
		end = len(rest)
	}
	return src[start : start+len(signature)+end]
}

// TestPromotedSellerInfos_OnlyActiveAccounts verifies the promoted seller
// batch fetch applies the canonical active-account gate in SQL.
func TestPromotedSellerInfos_OnlyActiveAccounts(t *testing.T) {
	src := readPromotionInjectorSrc(t)
	region := extractPromotionRegion(t, src, "func (inj *SearchPromotionInjector) fetchSearchSellerInfos")

	for _, token := range []string{
		"u.account_status = 'active'",
		"u.deleted_at IS NULL",
	} {
		if !strings.Contains(region, token) {
			t.Errorf("fetchSearchSellerInfos missing seller eligibility token: %q", token)
		}
	}
}

func TestPromotedForSaleCards_UseCanonicalPublicDiscoveryPredicate(t *testing.T) {
	src := readPromotionInjectorSrc(t)
	region := extractPromotionRegion(t, src, "func (inj *SearchPromotionInjector) fetchSearchForSaleCards")
	if !strings.Contains(region, `commerceshared.ForSalePublicDiscoveryPredicateSQL("fps", "u")`) {
		t.Fatal("promoted For Sale hydration must use the canonical public-discovery predicate")
	}
}

// TestPromotedHydration_FailClosedOnMissingSeller verifies a promoted
// candidate whose seller has no live account row is dropped — never
// delivered with a fabricated default lifecycle.
func TestPromotedHydration_FailClosedOnMissingSeller(t *testing.T) {
	src := readPromotionInjectorSrc(t)
	region := extractPromotionRegion(t, src, "func (inj *SearchPromotionInjector) hydrateSearchPromotedCandidates")

	if !strings.Contains(region, "if seller == nil {") {
		t.Error("hydrateSearchPromotedCandidates must fail closed when seller info is missing")
	}

	// NEGATIVE PROOF: the old fail-open fabrication default is forbidden.
	if strings.Contains(region, `"active"`) {
		t.Error("hydrateSearchPromotedCandidates must not fabricate an \"active\" seller lifecycle default")
	}
}
