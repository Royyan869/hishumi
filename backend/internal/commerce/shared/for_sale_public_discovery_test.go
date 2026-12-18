package shared

import (
	"strings"
	"testing"
)

func TestForSalePublicDiscoveryPredicateSQLContainsCanonicalGates(t *testing.T) {
	predicate := ForSalePublicDiscoveryPredicateSQL("fps", "u")
	for _, required := range []string{
		"fps.status = 'active'",
		"fps.visibility = 'public'",
		"fps.quantity_available > 0",
		"u.account_status = 'active'",
		"u.deleted_at IS NULL",
		"seller_profiles",
		"seller_subscriptions",
		"ms.started_at <= NOW()",
		"NOW() < ms.expires_at",
		"ms.user_id = fps.seller_id",
	} {
		if !strings.Contains(predicate, required) {
			t.Errorf("canonical public For Sale discovery predicate missing %q: %s", required, predicate)
		}
	}
}
