// Package capability provides the canonical capability string constants for the
// fine-grained authorization system. This file defines the single canonical
// market-authority verdict shared by every backend producer.
package capability

// CanonicalMarketAuthorityVerdict is the ONE market-authority predicate.
//
// A seller holds market authority if and only if ALL of the following hold:
//
//  1. AccountActive — the account is operational (active, not suspended,
//     banned, or removed).
//  2. HasSellerProfile — a seller_profiles row exists (store DATA saved).
//  3. HasActiveSubscription — an in-window seller_subscriptions interval
//     exists (status = 'active' AND started_at <= now < expires_at).
//
// Every backend producer of the `hasMarketAuthority` wire value MUST evaluate
// this exact predicate:
//
//   - RoleCheckerDB.HasActiveSellerCapability (route enforcement).
//   - UserProfileService.getSellerState (the /users/me snapshot).
//   - UserStateQuerierAdapter.GetUserState (the Actor.SellerStatus read).
//
// No producer may use a subscription-only predicate: a subscription without a
// profile, or an inactive account with a subscription, MUST NOT yield market
// authority. Seller identity (hasSellerProfile wire / IsSeller) and the
// subscription lifecycle (active | expired | none) remain separate concepts
// with their own predicates; only the MARKET verdict is governed here.
//
// The function is fail-closed by construction: any unknown/unverifiable input
// must be passed as false by the caller.
func CanonicalMarketAuthorityVerdict(accountActive, hasSellerProfile, hasActiveSubscription bool) bool {
	return accountActive && hasSellerProfile && hasActiveSubscription
}
