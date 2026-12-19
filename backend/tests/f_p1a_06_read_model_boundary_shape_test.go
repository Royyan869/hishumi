package tests

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readFPA06Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

var fpa06CrossDomainSQL = regexp.MustCompile(`(?i)\b(FROM|JOIN)\s+(public\.)?(users|user_profiles|seller_profiles|seller_subscriptions|for_sales|auctions|auction_bids|products|financial_accounts|ledger_transactions|ledger_entries|billing_transactions|addresses|canonical_geographies)\b`)

// TestFP1A06_ReadModelBoundaryShape locks the F-P1A-06 boundary: Promotion
// operability/selection/delivery/monitoring and the promotion injectors read
// cross-domain state only through the owner-domain query contracts.
func TestFP1A06_ReadModelBoundaryShape(t *testing.T) {
	consumers := map[string][]string{
		"../internal/pricing/promotion/application/operability_checker.go": {
			"commercequery.Reader",
			"identityquery.Reader",
			"GetForSaleOperabilityFacts",
			"GetAuctionOperabilityFacts",
			"GetSellerGovernanceFacts",
		},
		"../internal/pricing/promotion/contract/application/selection_service.go": {
			"SelectionFinanceQuery",
			"PromotionAllocationBalanceByAccount",
		},
		"../internal/pricing/promotion/delivery/application/delivery_service.go": {
			"identityquery.Reader",
			"GetPrimaryCheckoutCity",
		},
		"../internal/pricing/promotion/monitoring/infrastructure/repository/monitoring_repository_impl.go": {
			"identityquery.Reader",
			"financequery.PromotionMonitoringReader",
			"GetPromotionFundingFacts",
			"GetPromotionAllocationBalances",
			"GetPromotionBillingInfo",
		},
		"../internal/commerce/promotion/commerce_promotion_injector.go": {
			"CommerceHydrationReader",
			"IdentityHydrationReader",
			"PromotionCreativeReader",
			"GetPublicForSaleCards",
			"GetAuctionCards",
			"GetExternalAdCards",
		},
		"../internal/social/feed/delivery/http/feed_promotion_injector.go": {
			"FeedCommerceHydrationReader",
			"FeedIdentityHydrationReader",
			"FeedPromotionCreativeReader",
			"GetPublicForSaleCards",
			"GetAuctionCards",
			"GetExternalAdCards",
		},
		"../internal/discovery/search/delivery/http/search_promotion_injector.go": {
			"SearchCommerceHydrationReader",
			"SearchIdentityHydrationReader",
			"SearchPromotionCreativeReader",
			"GetPublicForSaleCards",
			"GetAuctionCards",
			"GetExternalAdCards",
		},
	}

	for rel, required := range consumers {
		src := readFPA06Source(t, rel)
		if loc := fpa06CrossDomainSQL.FindString(src); loc != "" {
			t.Errorf("%s still contains direct cross-domain table query %q", rel, loc)
		}
		for _, token := range required {
			if !strings.Contains(src, token) {
				t.Errorf("%s missing required owner query contract token %q", rel, token)
			}
		}
	}

	// No promotion presentation bridge may issue its own SELECTs.
	for _, rel := range []string{
		"../internal/commerce/promotion/commerce_promotion_injector.go",
		"../internal/social/feed/delivery/http/feed_promotion_injector.go",
		"../internal/discovery/search/delivery/http/search_promotion_injector.go",
	} {
		src := readFPA06Source(t, rel)
		if regexp.MustCompile(`(?i)\bSELECT\b`).MatchString(src) {
			t.Errorf("%s still contains direct SELECT SQL", rel)
		}
		if loc := fpa06CrossDomainSQL.FindString(src); loc != "" {
			t.Errorf("%s still contains direct cross-domain SQL %q", rel, loc)
		}
	}
}

// TestFP1A06_OwnerQueryContractsAreReadOnly proves the new owner-domain query
// packages contain read-only SQL only (no writes/exec) and keep the SQL in the
// owning domain.
func TestFP1A06_OwnerQueryContractsAreReadOnly(t *testing.T) {
	queries := []string{
		"../internal/identity/query/query.go",
		"../internal/commerce/query/query.go",
		"../internal/finance/query/promotion_monitoring.go",
		"../internal/pricing/promotion/query/query.go",
	}
	for _, rel := range queries {
		src := readFPA06Source(t, rel)
		if !regexp.MustCompile(`(?i)\bSELECT\b`).MatchString(src) {
			t.Errorf("%s must contain its owner-domain SELECT reads", rel)
		}
		for _, pattern := range []*regexp.Regexp{
			regexp.MustCompile(`(?im)^\s*INSERT\s+INTO\b`),
			regexp.MustCompile(`(?im)^\s*UPDATE\s+[a-z_][a-z0-9_]*\b`),
			regexp.MustCompile(`(?im)^\s*DELETE\s+FROM\b`),
			regexp.MustCompile(`\.Exec\(`),
		} {
			if loc := pattern.FindString(src); loc != "" {
				t.Errorf("%s must be read-only, found %q", rel, strings.TrimSpace(loc))
			}
		}
	}
}
