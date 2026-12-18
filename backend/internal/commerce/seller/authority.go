package seller

// AuthorityAction identifies why a seller-side gate is being evaluated.
//
// The seller authority contract has ONE predicate function; actions only select
// which facts are required. Commerce Restriction is NOT part of this contract:
// restriction is a separate Commerce governance axis enforced only at
// market-entry/transaction boundaries, never by adding subscription-like
// conditions here.
type AuthorityAction string

const (
	// ActionMarketEntry authorizes entering or re-entering the market:
	// create, publish, relist, activation, and new-sale checkout. It requires
	// account active AND seller profile exists AND an in-window active
	// subscription interval.
	ActionMarketEntry AuthorityAction = "market_entry"

	// ActionActiveAuctionContinuation authorizes keeping an already-running
	// auction operable while the seller's subscription may have expired (or a
	// Commerce restriction may be active). Account security and a saved seller
	// profile are still required; subscription and restriction are not inputs.
	ActionActiveAuctionContinuation AuthorityAction = "active_auction_continuation"

	// ActionTransactionObligation authorizes completing a transaction
	// obligation that already exists (for example, a won-auction settlement
	// order). Seller market authority is not required for the obligation
	// itself; account/buyer security checks run on their own gates.
	ActionTransactionObligation AuthorityAction = "transaction_obligation"
)

// SellerAuthorityVerdict is the ONE canonical seller-authority predicate owned
// by Commerce/Seller. Every Go-side consumer evaluates seller authority through
// this function; unknown actions fail closed.
//
// Facts:
//   - accountActive comes from Identity account security.
//   - hasSellerProfile and hasActiveSubscription come from Commerce/Seller
//     facts (profile existence and an active subscription inside its
//     [started_at, expires_at) window).
//
// Commerce Restriction is intentionally NOT an input to this function.
func SellerAuthorityVerdict(
	action AuthorityAction,
	accountActive bool,
	hasSellerProfile bool,
	hasActiveSubscription bool,
) bool {
	switch action {
	case ActionTransactionObligation:
		return true
	case ActionActiveAuctionContinuation:
		return accountActive && hasSellerProfile
	case ActionMarketEntry:
		return accountActive && hasSellerProfile && hasActiveSubscription
	default:
		return false
	}
}
