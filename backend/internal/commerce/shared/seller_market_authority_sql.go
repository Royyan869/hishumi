package shared

import "fmt"

// ActiveSellerMarketAuthoritySQL is the canonical read-side projection of the
// Commerce/Seller market-authority contract (seller.SellerAuthorityVerdict,
// ActionMarketEntry) for the facts that can be evaluated in SQL: a
// seller_profiles row exists AND an in-window active seller_subscriptions
// interval exists. Account status/deletion is supplied by the caller's
// existing users-join gate because Identity owns that fact.
//
// Using EXISTS (not "latest row") keeps the read side aligned with the
// write-side verdict: any active interval whose [started_at, expires_at)
// window contains NOW() grants authority; an expired/future row alone never
// does.
func ActiveSellerMarketAuthoritySQL(sellerColumn string) string {
	return fmt.Sprintf(
		`(EXISTS (SELECT 1 FROM seller_profiles sp WHERE sp.user_id = %[1]s) AND EXISTS (SELECT 1 FROM seller_subscriptions ms WHERE ms.user_id = %[1]s AND ms.status = 'active' AND ms.started_at <= NOW() AND NOW() < ms.expires_at))`,
		sellerColumn,
	)
}

// ForSalePublicDiscoveryPredicateSQL is the single SQL authority for whether a
// For Sale can appear on a public discovery surface. Table aliases are trusted
// query constants supplied by repository code.
func ForSalePublicDiscoveryPredicateSQL(forSaleAlias, sellerAlias string) string {
	return fmt.Sprintf(`%[1]s.status = 'active'
		AND %[1]s.visibility = 'public'
		AND %[1]s.quantity_available > 0
		AND %[2]s.account_status = 'active'
		AND %[2]s.deleted_at IS NULL
		AND %s`, forSaleAlias, sellerAlias, ActiveSellerMarketAuthoritySQL(forSaleAlias+`.seller_id`))
}
