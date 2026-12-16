package entity

import (
	"errors"
	"fmt"
)

// ErrLiveImmutable is the canonical seller-edit rejection for a persisted ForSale.
// Seller-controlled product definition is immutable once the for_sale exists:
// there is no draft/edit state, so every persisted for_sale is live.
var ErrLiveImmutable = errors.New("LIVE_IMMUTABLE: for_sale is live, seller edit forbidden")

// ErrForSaleNotFound is the canonical sentinel for a missing ForSale row.
// It lets callers distinguish "not found" (404) from a storage/query failure
// (5xx) instead of matching error text.
var ErrForSaleNotFound = errors.New("for sale not found")

// ForSaleStatus represents the lifecycle status of a for_sale.
//
// ═══════════════════════════════════════════════════════════════════════════════
// CANONICAL LIFECYCLE:
// ═══════════════════════════════════════════════════════════════════════════════
// active -> sold/withdrawn
// withdrawn -> active (seller relist, eligibility-gated)
//
// Lifecycle is INDEPENDENT of visibility: a listing can be private or public
// in any lifecycle status. Visibility is changed only by the canonical
// Publish transition (private → public); it is never derived from status.
// Relist restores market availability (withdrawn → active) and preserves the
// existing visibility; it never changes visibility by itself.
//
// ═══════════════════════════════════════════════════════════════════════════════
// STATUS MEANINGS:
// ═══════════════════════════════════════════════════════════════════════════════
//   - active:    Market-ready. Visible to buyers when public with stock > 0.
//     Purchasable when all conditions met. Creating one requires an
//     active seller subscription (market authority) — checked inside
//     the create transaction.
//
// - sold:      Terminal state. All stock sold out. NOT editable, NOT purchasable,
//   NOT relistable. Only governed stock restoration (order
//   cancellation/expiration) can leave this state — never seller action.
//
// - withdrawn: Seller-removed from sale. NOT editable, NOT purchasable. Can
//   return to active through seller Relist (eligibility-gated, same listing
//   identity) or through moderation restoration (governance override).
//
// - deferred:  Non-terminal holding state. Stock was restored after an order
//     cancellation/expiration while the seller had no valid primary origin,
//     so the listing was parked instead of reactivated. NOT editable, NOT
//     purchasable. Can return to active ONLY through origin healing, or move
//     to withdrawn through seller/moderation withdrawal — never through
//     ordinary activation.
//
// ═══════════════════════════════════════════════════════════════════════════════
// RESERVATION & STOCK:
// ═══════════════════════════════════════════════════════════════════════════════
// Reservation is handled by Order entity, not ForSale.
// When an order is created, for_sale stock is reduced immediately.
// If order fails/cancels, stock is restored via OrderService.
type ForSaleStatus string

const (
	// ForSaleStatusActive is the market-ready state. Visible to buyers when
	// visibility=public AND stock > 0.
	ForSaleStatusActive ForSaleStatus = "active"

	// ForSaleStatusSold is when for_sale has been successfully sold out.
	// Ordinarily terminal for seller actions. Can return to active ONLY through
	// stock restoration (order cancellation/expiration) — never through seller action.
	ForSaleStatusSold ForSaleStatus = "sold"

	// ForSaleStatusWithdrawn is when seller removes the for_sale from sale.
	// Ordinarily terminal for seller actions. Can return to active ONLY through
	// moderation restoration (governance override) — never through seller action.
	ForSaleStatusWithdrawn ForSaleStatus = "withdrawn"

	// ForSaleStatusDeferred is the origin-gated holding state for a for_sale
	// whose stock was restored without a valid seller primary origin.
	// NOT market-visible, NOT purchasable. Leaves via healing (deferred →
	// active) or withdrawal (deferred → withdrawn); ordinary seller activation
	// is never allowed.
	ForSaleStatusDeferred ForSaleStatus = "deferred"
)

// transitionAllowed defines ordinary (non-governed) state transitions.
// This is the primary transition graph for seller-initiated actions.
// ─────────────────────────────────────────────────────────────────────────────
// ACTIVE can transition to: sold (stock exhaustion), withdrawn (seller withdrawal)
// WITHDRAWN can transition to: active (seller relist, eligibility-gated)
// SOLD → active: ONLY through stock restoration (order cancel/expire) — not here
// WITHDRAWN → active (ordinary seller relist) and via moderation restoration
var transitionAllowed = map[ForSaleStatus][]ForSaleStatus{
	ForSaleStatusActive:    {ForSaleStatusSold, ForSaleStatusWithdrawn},
	ForSaleStatusSold:      {}, // Seller-terminal; governed reversal via RestoreAndReactivate/RestoreAndDefer only
	ForSaleStatusWithdrawn: {ForSaleStatusActive}, // Seller relist (eligibility-gated) or moderation restoration
	ForSaleStatusDeferred:  {ForSaleStatusWithdrawn}, // Holding state: only exit is withdrawal (healing is governed, not ordinary)
}

// CanTransition checks if a state transition is allowed.
func CanTransition(from, to ForSaleStatus) bool {
	allowed, exists := transitionAllowed[from]
	if !exists {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

// InvalidTransitionError is returned when attempting an invalid state transition.
type InvalidTransitionError struct {
	CurrentStatus ForSaleStatus
	TargetStatus  ForSaleStatus
}

func (e *InvalidTransitionError) Error() string {
	return fmt.Sprintf("invalid for_sale status transition: %s -> %s", e.CurrentStatus, e.TargetStatus)
}

// IsValid checks if the for_sale status is valid.
func (s ForSaleStatus) IsValid() bool {
	switch s {
	case ForSaleStatusActive, ForSaleStatusSold, ForSaleStatusWithdrawn, ForSaleStatusDeferred:
		return true
	default:
		return false
	}
}

// String returns the string representation of the for_sale status.
func (s ForSaleStatus) String() string {
	return string(s)
}

// IsRepostable returns true if the for_sale is in a state where social reposts
// are permitted.
//
// REPOST POLICY: Only active for_sales can be reposted. Sold, withdrawn and
// any unknown status are not repostable.
//
// This is the single source of truth for the repost creation gate
// (commerceResponse.Validator via content_service.validateCommerceReference) and the read-side governance filter
// (feed/search SQL NOT EXISTS checks for targetType='for_sale').
func (s ForSaleStatus) IsRepostable() bool {
	return s == ForSaleStatusActive
}

// PublicLifecycle returns the coarsened public lifecycle string for this
// for_sale status. The public vocabulary is intentionally narrow:
//
//	active       — buyable now
//	sold         — sold (honest buyer-facing outcome; owner decision: the
//	               fact that an item sold is public business truth, while
//	               the reason an item was pulled stays private)
//	unavailable  — not buyable, reason withheld (withdrawn or any unknown state)
//	removed      — reserved for moderation/hard-delete; ForSaleStatus does not
//	               model these today so this method never returns "removed".
//
// Internal enum values (withdrawn, …) MUST NOT cross the public
// boundary. Public surfaces should call this method and emit the result instead
// of String() / raw enum text.
//	withdrawn    — not buyable, reason withheld (seller/moderation pull)
//	deferred     — not buyable, reason withheld (parked: stock restored but
//	               seller origin invalid; heals to active or exits via withdrawal)
func (s ForSaleStatus) PublicLifecycle() string {
	switch s {
	case ForSaleStatusActive:
		return "active"
	case ForSaleStatusSold:
		return "sold"
	case ForSaleStatusWithdrawn:
		return "unavailable"
	case ForSaleStatusDeferred:
		return "unavailable"
	default:
		return "unavailable"
	}
}
