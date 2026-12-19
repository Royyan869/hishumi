package http

// PROMOTED SIDECAR SELLER ELIGIBILITY - owner rule (Nov 2026): a seller
// whose account is not live and active must NEVER surface in public
// search, organic OR promoted. These locks verify the canonical
// SearchPromotionInjector enforces the rule fail-closed:
//   - seller facts come from the Identity owner query contract;
//   - the hydration loop DROPS candidates with no seller info instead of
//     fabricating an "active" lifecycle for them.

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
// hydration applies the canonical active-account gate over Identity facts.
func TestPromotedSellerInfos_OnlyActiveAccounts(t *testing.T) {
	src := readPromotionInjectorSrc(t)
	region := extractPromotionRegion(t, src, "func (inj *SearchPromotionInjector) hydrateSearchPromotedCandidates")

	for _, token := range []string{
		"inj.identityUsers.GetUsersFacts",
		`facts.AccountStatus != "active"`,
		"facts.IsDeleted",
	} {
		if !strings.Contains(region, token) {
			t.Errorf("hydrateSearchPromotedCandidates missing seller eligibility token: %q", token)
		}
	}
	if strings.Contains(src, "FROM users") {
		t.Error("search promotion injector must not query Identity tables directly")
	}
}

func TestPromotedForSaleCards_UseCanonicalPublicDiscoveryContract(t *testing.T) {
	src := readPromotionInjectorSrc(t)
	region := extractPromotionRegion(t, src, "func (inj *SearchPromotionInjector) hydrateSearchPromotedCandidates")
	if !strings.Contains(region, "inj.commerceListings.GetPublicForSaleCards") {
		t.Fatal("promoted For Sale hydration must use the canonical Commerce discovery query contract")
	}
	if strings.Contains(src, "FROM for_sales") || strings.Contains(src, "JOIN products") {
		t.Fatal("search promotion injector must not query Commerce tables directly")
	}
}

// TestPromotedHydration_FailClosedOnMissingSeller verifies a promoted
// candidate whose seller has no live account row is dropped - never
// delivered with a fabricated default lifecycle.
func TestPromotedHydration_FailClosedOnMissingSeller(t *testing.T) {
	src := readPromotionInjectorSrc(t)
	region := extractPromotionRegion(t, src, "func (inj *SearchPromotionInjector) hydrateSearchPromotedCandidates")

	if !strings.Contains(region, "if seller == nil {") {
		t.Error("hydrateSearchPromotedCandidates must fail closed when seller info is missing")
	}

	// NEGATIVE PROOF: the old fail-open fabrication default is forbidden.
	if strings.Contains(region, `sellerLifecycle := "active"`) ||
		strings.Contains(region, `sellerLifecycle = "active"`) {
		t.Error("hydrateSearchPromotedCandidates must not fabricate an \"active\" seller lifecycle default")
	}
}
