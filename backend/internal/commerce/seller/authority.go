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

// DenyReason is the canonical Commerce/Seller reason vocabulary for a denied
// seller-authority verdict. The same reason strings feed promotion operability
// stop-reason classification, so they remain stable values owned here.
type DenyReason string

const (
	ReasonNone                 DenyReason = ""
	ReasonSellerRemoved        DenyReason = "seller_removed"
	ReasonAccountInactive      DenyReason = "seller_account_inactive"
	ReasonSellerProfileMissing DenyReason = "seller_profile_missing"
	ReasonSubscriptionInactive DenyReason = "seller_inactive"
	ReasonUnknownAction        DenyReason = "unknown_authority_action"
)

// AuthorityVerdict is the structured result of the ONE seller-authority
// evaluation. Allowed=true always carries an empty Reason.
type AuthorityVerdict struct {
	Allowed bool
	Reason  DenyReason
}

// EvaluateSellerAuthority is the ONE canonical Commerce/Seller authority
// decision. Every consumer (Commerce routes/services, Promotion, Order) consumes
// this owner-domain rule instead of re-implementing account/profile/subscription
// checks.
//
// Facts:
//   - accountStatus/isDeleted come from Identity account ownership.
//   - hasSellerProfile and hasActiveSubscription come from Commerce/Seller
//     facts (profile existence and an active subscription interval whose
//     [started_at, expires_at) window contains now).
//
// Commerce Restriction is intentionally NOT an input. It is a separate
// Commerce governance axis composed by consumers at the relevant boundary.
// Unknown actions fail closed.
func EvaluateSellerAuthority(
	action AuthorityAction,
	accountStatus string,
	isDeleted bool,
	hasSellerProfile bool,
	hasActiveSubscription bool,
) AuthorityVerdict {
	switch action {
	case ActionTransactionObligation:
		return AuthorityVerdict{Allowed: true}
	case ActionActiveAuctionContinuation:
		if isDeleted || accountStatus == "removed" {
			return AuthorityVerdict{Reason: ReasonSellerRemoved}
		}
		if accountStatus != "active" {
			return AuthorityVerdict{Reason: ReasonAccountInactive}
		}
		if !hasSellerProfile {
			return AuthorityVerdict{Reason: ReasonSellerProfileMissing}
		}
		return AuthorityVerdict{Allowed: true}
	case ActionMarketEntry:
		if isDeleted || accountStatus == "removed" {
			return AuthorityVerdict{Reason: ReasonSellerRemoved}
		}
		if accountStatus != "active" {
			return AuthorityVerdict{Reason: ReasonAccountInactive}
		}
		if !hasSellerProfile {
			return AuthorityVerdict{Reason: ReasonSellerProfileMissing}
		}
		if !hasActiveSubscription {
			return AuthorityVerdict{Reason: ReasonSubscriptionInactive}
		}
		return AuthorityVerdict{Allowed: true}
	default:
		return AuthorityVerdict{Reason: ReasonUnknownAction}
	}
}

// SellerAuthorityVerdict is the boolean compatibility surface consumed by
// existing enforcement adapters (RoleCheckerDB / capability adapter). It is a
// thin wrapper over EvaluateSellerAuthority so there is exactly ONE predicate.
// Unknown actions fail closed.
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
	accountStatus := "active"
	isDeleted := false
	if !accountActive {
		accountStatus = "inactive"
	}
	return EvaluateSellerAuthority(
		action,
		accountStatus,
		isDeleted,
		hasSellerProfile,
		hasActiveSubscription,
	).Allowed
}
