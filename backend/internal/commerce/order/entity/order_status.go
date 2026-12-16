package entity

// Status represents the order status as a strict state machine.
// Order lifecycle: Pending -> Paid -> Shipped -> Completed
// B4A: Buyer "Terima Barang" calls Complete() directly from Shipped.
// There is no delivered state: it was an unreachable checkpoint and is purged.
// Branches: Can be Cancelled from Pending, or Refunded from Paid/Shipped
type Status string

const (
	// StatusPending is the initial state when order is created.
	StatusPending Status = "pending_payment"
	// StatusPaid is when buyer payment is confirmed.
	StatusPaid Status = "paid"
	// StatusShipped is when seller ships the item.
	StatusShipped Status = "shipped"
	// StatusCompleted is when order is fully settled and escrow released.
	StatusCompleted Status = "completed"
	// StatusCancelled is when order is cancelled before payment.
	StatusCancelled Status = "cancelled"
	// StatusCancelledTimeout is when order is auto-cancelled due to shipment timeout.
	StatusCancelledTimeout Status = "cancelled_timeout"
	// StatusRefunded is when order is refunded.
	StatusRefunded Status = "refunded"
	// StatusPartiallyRefunded is when order is partially refunded (buyer gets partial, seller gets remainder).
	StatusPartiallyRefunded Status = "partially_refunded"
	// StatusExpired is when payment expires and order is terminated.
	StatusExpired Status = "expired"
)

// transitionAllowed defines valid state transitions.
//
// BUSINESS RULE:
// Auto-complete timer starts when seller marks order as shipped.
// Buyer has 5 days to confirm.
// Buyer may extend once (+3 days) near expiry.
//
// Valid transitions:
// - shipped -> completed (buyer "Terima Barang" or auto-complete timer)
// - pending -> expired is allowed for payment expiry.
// - shipped -> refunded for full refund.
// - shipped -> partially_refunded for partial refund.
var transitionAllowed = map[Status][]Status{
	StatusPending: {StatusPaid, StatusCancelled, StatusExpired},
	// CANONICAL: a PAID order never transitions to "cancelled". Cancel() is the
	// PRE-PAYMENT transition only (pending_payment -> cancelled) because it
	// performs no refund and no escrow flip. Once escrow is funded, the terminal
	// exits are shipped, refunded (refund domain, gateway-backed) and
	// cancelled_timeout (CancelOverdue: fulfillment deadline, gateway refund +
	// escrow flip). Allowing paid -> cancelled here re-opened a reachable
	// money-freeze hole: POST /orders/:id/cancel routed paid-but-not-yet-overdue
	// orders into Cancel(), producing cancelled + escrow holding with no refund.
	StatusPaid:              {StatusShipped, StatusRefunded, StatusCancelledTimeout},
	StatusShipped:           {StatusCompleted, StatusRefunded, StatusPartiallyRefunded}, // B4A: shipped→completed is canonical buyer path
	StatusCompleted:         {},                                                                            // Terminal state
	StatusCancelled:         {},                                                                            // Terminal state
	StatusCancelledTimeout:  {},                                                                            // Terminal state (auto-cancelled due to timeout)
	StatusRefunded:          {},                                                                            // Terminal state
	StatusPartiallyRefunded: {},                                                                            // Terminal state
	StatusExpired:           {},                                                                            // Terminal state
}

// canTransition checks if a state transition is allowed.
func canTransition(from, to Status) bool {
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
