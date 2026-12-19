package tests

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func readOQP1A10Source(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(rel)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// TestOQP1A10_SellerAuthorityAndRestrictionAxesStaySeparate locks the DC-24
// OQ-P1A-10 boundary:
//   - seller authority owns only account/profile/subscription and never
//     imports or embeds Commerce restriction;
//   - Commerce restriction is one separate owner-domain guard consumed by
//     ForSale/Auction/Order/Promotion boundaries;
//   - no consumer duplicates the seller-authority predicate or reads Commerce
//     seller tables via raw SQL outside the Commerce query contract.
func TestOQP1A10_SellerAuthorityAndRestrictionAxesStaySeparate(t *testing.T) {
	authority := readOQP1A10Source(t, "../internal/commerce/seller/authority.go")
	if strings.Contains(authority, "commercegov") {
		t.Fatal("seller authority contract must not import Commerce restriction")
	}
	if !strings.Contains(authority, "func EvaluateSellerAuthority(") {
		t.Fatal("seller authority contract must expose the single EvaluateSellerAuthority decision")
	}
	if !strings.Contains(authority, "func SellerAuthorityVerdict(") {
		t.Fatal("seller authority boolean wrapper must remain delegated to the single decision")
	}
	if regexp.MustCompile(`(?i)func\s+EvaluateSellerAuthority\([^)]*restrict`).MatchString(authority) {
		t.Fatal("Commerce Restriction must not be an input to the seller-authority verdict")
	}

	commercegov := readOQP1A10Source(t, "../internal/commerce/governance/commercegov/commercegov.go")
	if !strings.Contains(commercegov, "func RequireNotRestricted(") {
		t.Fatal("Commerce restriction must expose the single RequireNotRestricted enforcement guard")
	}

	// Promotion operability consumes the canonical Commerce/Seller decision and
	// owns no duplicate local seller-governance predicate.
	operability := readOQP1A10Source(t, "../internal/pricing/promotion/application/operability_checker.go")
	if strings.Contains(operability, "sellerGovernanceEligible") {
		t.Fatal("promotion operability must not duplicate the seller-authority predicate")
	}
	for _, token := range []string{"seller.EvaluateSellerAuthority", "seller.ActionMarketEntry", "HasActiveSubscription"} {
		if !strings.Contains(operability, token) {
			t.Fatalf("promotion operability missing canonical authority token %q", token)
		}
	}

	// Commerce restriction consumers delegate to the ONE owner guard rather
	// than reimplementing nil/error/decision handling.
	for rel, token := range map[string]string{
		"../internal/commerce/forsale/application/for_sale_service.go":                  "commercegov.RequireNotRestricted",
		"../internal/commerce/auction/application/auction_service.go":                   "commercegov.RequireNotRestricted",
		"../internal/commerce/order/application/order_creation_service.go":              "commercegov.RequireNotRestricted",
		"../internal/pricing/promotion/contract/application/seller_eligibility_gate.go": "commercegov.RequireNotRestricted",
	} {
		src := readOQP1A10Source(t, rel)
		if !strings.Contains(src, token) {
			t.Errorf("%s must consume %s", rel, token)
		}
		if strings.Contains(src, "commercegov.IsUserRestricted") {
			t.Errorf("%s must consume the canonical guard, not raw IsUserRestricted", rel)
		}
	}

	// Identity/RoleChecker and Platform/Capability adapters consume owner query
	// contracts instead of raw SQL over Commerce seller tables.
	roleChecker := readOQP1A10Source(t, "../internal/identity/auth/role_checker_db.go")
	if regexp.MustCompile(`(?i)\b(FROM|JOIN)\s+seller_(profiles|subscriptions)\b`).MatchString(roleChecker) {
		t.Fatal("RoleCheckerDB must not query Commerce seller tables directly")
	}
	for _, token := range []string{"commercequery", "GetSellerGovernanceFacts", "seller.SellerAuthorityVerdict"} {
		if !strings.Contains(roleChecker, token) {
			t.Fatalf("RoleCheckerDB missing owner-contract token %q", token)
		}
	}
	if strings.Contains(roleChecker, "IsSystemCaller") {
		t.Fatal("RoleCheckerDB seller authority must not have a system-caller bypass")
	}

	roleAdapter := readOQP1A10Source(t, "../internal/platform/capability/role_querier_adapter.go")
	if regexp.MustCompile(`(?i)\b(SELECT|FROM|JOIN)\s+(users|user_profiles|seller_profiles|seller_subscriptions)\b`).MatchString(roleAdapter) {
		t.Fatal("capability role adapter must not issue raw cross-domain SQL")
	}
	for _, token := range []string{"identityquery", "commercequery", "seller.SellerAuthorityVerdict"} {
		if !strings.Contains(roleAdapter, token) {
			t.Fatalf("capability role adapter missing owner-contract token %q", token)
		}
	}

	// Commerce query contract computes the canonical in-window subscription
	// fact in the owning domain; no consumer re-evaluates the interval.
	commerceQuery := readOQP1A10Source(t, "../internal/commerce/query/query.go")
	for _, token := range []string{"HasActiveSubscription", "has_active_subscription", "NOW() < active.expires_at"} {
		if !strings.Contains(commerceQuery, token) {
			t.Fatalf("commerce query contract missing canonical active-subscription fact token %q", token)
		}
	}
}

// TestOQP1A10_APIHandlersExposeBothGateCodes locks the HTTP boundary: seller
// authority and Commerce restriction must map to distinct canonical 403 codes
// on seller/order/promotion mutation and order creation surfaces.
func TestOQP1A10_APIHandlersExposeBothGateCodes(t *testing.T) {
	handlers := []string{
		"../internal/commerce/forsale/delivery/http/for_sale_handler.go",
		"../internal/commerce/auction/delivery/http/auction_handler.go",
		"../internal/commerce/order/delivery/http/order_handler.go",
		"../internal/pricing/promotion/contract/delivery/http/contract_handler.go",
	}
	for _, rel := range handlers {
		src := readOQP1A10Source(t, rel)
		if !strings.Contains(src, "COMMERCE_RESTRICTED") {
			t.Errorf("%s must map ErrCommerceRestricted to canonical COMMERCE_RESTRICTED", rel)
		}
		if !strings.Contains(src, "ErrMarketAuthorityRequired") {
			t.Errorf("%s must keep the distinct MARKET_AUTHORITY_REQUIRED mapping", rel)
		}
	}
}
