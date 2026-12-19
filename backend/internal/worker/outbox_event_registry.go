package worker

// =============================================================================
// OUTBOX EVENT REGISTRY — NO-HANDLER ALLOWLIST
// =============================================================================
//
// This file declares all event types that are PRODUCED into the outbox but
// intentionally have NO handler registered. Any produced event not in this
// list AND not consumed by a registered handler will fail the registry guard
// test, preventing silent swallow of typo'd or forgotten event types.
//
// RUNTIME BEHAVIOUR: this list IS the runtime contract. An event with no
// registered handler is a canonical success ONLY when it is listed here
// (audit / observability events). Any other unhandled event fails dispatch and
// is routed through the canonical retry → backoff → dead_letter path instead of
// being silently marked delivered.
//
// HOW TO USE:
// 1. When adding a new outbox event that intentionally has no consumer,
//    add it to AcknowledgedNoHandlerEvents with the correct classification.
// 2. When wiring a handler for a previously no-handler event, REMOVE it
//    from this list — the registry guard test will verify it's now consumed.

// NoHandlerClass classifies why an event intentionally has no handler.
type NoHandlerClass string

const (
	// NoHandlerAuditOnly — event exists for outbox audit trail / observability.
	// No domain side-effect required.
	NoHandlerAuditOnly NoHandlerClass = "audit_only"

	// NoHandlerFutureHook — handler will be wired in a future iteration.
	// Event is produced but consumer is not yet built.
	NoHandlerFutureHook NoHandlerClass = "future_hook"

	// NoHandlerHandlerUnregistered — handler CODE exists in the notification
	// worker (switch cases + dedicated functions) but the event is not included
	// in any RegisterMultiple() call. Likely oversight; low risk because the
	// handler code is ready.
	NoHandlerHandlerUnregistered NoHandlerClass = "handler_unregistered"

	// NoHandlerDisabledGate — handler exists and is wired but behind an env
	// gate that is currently off. Events still produced; handler not active.
	// These are NOT in this list because they ARE registered when the gate is on.
	// Only add here if the handler registration itself is disabled.
	NoHandlerDisabledGate NoHandlerClass = "disabled_gate"
)

// NoHandlerEntry documents a single no-handler event.
type NoHandlerEntry struct {
	Class NoHandlerClass
	Note  string // short human explanation
}

// AcknowledgedNoHandlerEvents is the canonical allowlist of event types that
// are produced into the outbox but intentionally have no registered handler.
//
// This map is consumed by outbox_event_registry_test.go. If a produced event
// is missing from BOTH this map and the dispatcher's handler map, the test
// fails — forcing explicit acknowledgement of every unhandled event.
var AcknowledgedNoHandlerEvents = map[string]NoHandlerEntry{
	// =========================================================================
	// SELLER SUBSCRIPTION
	// =========================================================================
	"seller.subscription.activated": {
		Class: NoHandlerAuditOnly,
		Note:  "activation audit trail; promotion target/seller operability is read-time (canonical OperabilityChecker) and contracts never pause on subscription activation",
	},

	// =========================================================================
	// PROMOTION DELIVERY
	// =========================================================================
	"promotion.qualified_impression.recorded": {
		Class: NoHandlerFutureHook,
		Note:  "immutable Qualified Impression billing fact; Finance charge is coordinated synchronously/recovery via promotion_qualification_processes, projection/analytics consumer follows OQ-P1A-09",
	},
	"promotion.delivery.included": {
		Class: NoHandlerFutureHook,
		Note:  "immutable delivery measurement inclusion observation; outbox publication is durable, consumer/projection deferred by OQ-P1A-09",
	},
	"promotion.delivery.impression": {
		Class: NoHandlerFutureHook,
		Note:  "immutable client-acknowledged delivery impression observation; outbox publication is durable, consumer/projection deferred by OQ-P1A-09",
	},
	"promotion.delivery.click": {
		Class: NoHandlerFutureHook,
		Note:  "immutable client-acknowledged delivery click observation; outbox publication is durable, consumer/projection deferred by OQ-P1A-09",
	},

	// =========================================================================
	// FINANCE — MONEY EVENTS
	// =========================================================================
	"money.released": {
		Class: NoHandlerAuditOnly,
		Note:  "escrow release audit trail; carries gross/commission/sellerNet for reconciliation",
	},
	"money.refund_pending": {
		Class: NoHandlerAuditOnly,
		Note:  "gateway refund initiated audit trail; refund dispatched to payment gateway",
	},
	"money.refund_succeeded": {
		Class: NoHandlerAuditOnly,
		Note:  "gateway refund ack success audit trail; ledger reversal already applied in HandleGatewayRefundAck",
	},
	// O1A: money.refund_failed now has a handler (RefundFailedAlertHandler).
	// Removed from allowlist — see SetupRefundFailedAlertHandler.
	"money.refunded": {
		Class: NoHandlerAuditOnly,
		Note:  "dead handler+setup deleted (B90); event consumed without side-effect",
	},
	"money.partial_refund": {
		Class: NoHandlerAuditOnly,
		Note:  "dead handler+setup deleted (B90); event consumed without side-effect",
	},
	"money.partial_release": {
		Class: NoHandlerAuditOnly,
		Note:  "dead handler+setup deleted (B90); log-only handler was never wired; event consumed without side-effect",
	},

	// =========================================================================
	// FOR SALE LIFECYCLE
	// =========================================================================
	"for_sale.created": {
		Class: NoHandlerAuditOnly,
		Note:  "For Sale creation audit trail",
	},
	"for_sale.published": {
		Class: NoHandlerAuditOnly,
		Note:  "For Sale publication audit trail",
	},
	"for_sale.updated": {
		Class: NoHandlerAuditOnly,
		Note:  "For Sale update audit trail; promotion operability is read-time (canonical OperabilityChecker)",
	},
	// for_sale.withdrawn — WIRED (owner decision, Step 7A): consumed by
	// SetupNegotiationHandlers via the canonical negotiation
	// ForSaleLifecycleEventHandler (same closure rule as sold). Removed from
	// this allowlist; the registry guard now requires a registered handler.
	// for_sale.sold — WIRED (owner decision, negotiation closure scope):
	// consumed by the SAME ForSaleLifecycleEventHandler (system message to
	// buyers whose sessions were actually closed + bulk cancel of active and
	// accepted-without-order negotiations). Removed from this allowlist.

	// =========================================================================
	// AUCTION LIFECYCLE
	// =========================================================================
	"auction.created": {
		Class: NoHandlerAuditOnly,
		Note:  "auction creation audit trail",
	},
	"auction.scheduled": {
		Class: NoHandlerAuditOnly,
		Note:  "auction scheduling audit trail",
	},
	"auction.activated": {
		Class: NoHandlerAuditOnly,
		Note:  "auction activation audit trail",
	},
	// auction.cancelled — NO handler on purpose (purged Oct 2026): the
	// subscription-expired cancel direction no longer exists (subscription
	// expiry LAPSES scheduled auctions instead of cancelling), and every
	// remaining cancel is seller/moderation/admin-initiated — each already
	// aware (self-action) or routed through its canonical channel
	// (moderation.auction.removed / admin decision UX). Audit-only.
	"auction.cancelled": {
		Class: NoHandlerAuditOnly,
		Note:  "seller/moderation/admin cancel audit trail — no notification routing",
	},
	"auction.claimed": {
		Class: NoHandlerAuditOnly,
		Note:  "auction claim (winner acceptance) audit trail",
	},
	// auction.bid.updated — WIRED (Phase 2B.4): consumed by the canonical
	// SetupRealtimeHandler as the single per-bid participant invalidation.
	// auction.extended remains audit/business-only: the same bid's
	// auction.bid.updated reread already carries the new end_at, so a second
	// realtime frame would duplicate the same provider refresh.
	"auction.extended": {
		Class: NoHandlerAuditOnly,
		Note:  "anti-snipe extension audit trail; represented to clients by the same bid's auction.bid.updated REST reread",
	},
	"auction.order.created": {
		Class: NoHandlerAuditOnly,
		Note:  "auction-sourced order creation audit trail; order.created drives side-effects",
	},
	// auction.settlement_failed — consumed by SetupAuctionSettlementFailedHandler
	// (notification fanout). Removed from allowlist.

	// =========================================================================
	// ORDER LIFECYCLE — AUDIT ONLY
	// =========================================================================
	// order.cancelled — notification handler active (registered in SetupNotificationHandlers).
	// Removed from allowlist.
	// Z7: order.confirmation_extended now registered in SetupNotificationHandlers

	// =========================================================================
	// REFUND LIFECYCLE
	// =========================================================================
	// D1A: refund.opened now registered in SetupNotificationHandlers
	// H2-C: refund.approved now registered in SetupNotificationHandlers
	// H2-C: refund.rejected now registered in SetupNotificationHandlers
	// Audit-only: emitted by RefundService.emitAdminDecisionOutbox when the ADMIN
	// records a FINAL decision on an escalated refund (buyer wins / seller wins).
	"refund.admin_refunded": {
		Class: NoHandlerAuditOnly,
		Note:  "admin final refund decision on an escalated refund (buyer wins)",
	},
	"refund.admin_released": {
		Class: NoHandlerAuditOnly,
		Note:  "admin final refund decision on an escalated refund (seller wins)",
	},

	// =========================================================================
	// DISPUTE LIFECYCLE — PURGED
	// =========================================================================
	// The dispute domain was purged. dispute.opened / dispute.resolved /
	// dispute.overdue / dispute.timeout_escalation and order.dispute_open are
	// GONE: no producer emits them, no handler consumes them. The canonical
	// replacement is resolution_cases (resolution.* events).

	// =========================================================================
	// MODERATION / APPEAL
	// =========================================================================
	"appeal.reversed": {
		Class: NoHandlerAuditOnly,
		Note:  "appeal reversal audit trail",
	},

	// =========================================================================
	// FOR SALE / AUCTION GOVERNANCE
	//
	// Canonical enforcement paths: ModerationEventHandler (via
	// moderation.for_sale.removed / moderation.auction.removed outbox events
	// emitted by DecisionService.CreateDecision). DomainAction worker removed
	// in Slice 9 cleanup — was parked/dead parallel enforcement mechanism.
	// =========================================================================

	// =========================================================================
	// DOMAIN ACTION WORKER (REMOVED)
	// =========================================================================
	// DomainActionWorker, DomainAction entity, and DomainActionRepository were
	// removed in Slice 9 cleanup. Canonical enforcement is ModerationEventHandler
	// via outbox events. These event types were never produced by any active code.

	// seller.tier.upgraded — consumed by SetupNotificationHandlers (B1)
	// seller.tier.downgraded — consumed by SetupNotificationHandlers (B1)
	// negotiation.cancelled — consumed by SetupNotificationHandlers (B1)

	// =========================================================================
	// CHAT / NOTIFICATION REALTIME EVENTS — CONSUMED, NOT ALLOWLISTED
	// =========================================================================
	// "chat.room.created", "chat.room.updated", "notification.created" and
	// "notification.updated" are registered on the canonical outbox consumer
	// via SetupRealtimeHandler. They have a real effect handler, so they must
	// not appear in this no-handler allowlist.
	//
	// "chat.message.sent" is DELETED, not allowlisted: its producer is gone and
	// the per-viewer room summary is the ONE live-message signal.

	// =========================================================================
	// SOCIAL GRAPH
	// =========================================================================
	// user.unblocked removed Phase 2A: producer was orphan (no handler, no audit need). Unblock is silent; DeleteBlock has no outbox.

	// =========================================================================
	// PRICING TOKEN CHECKOUT AUDIT
	// =========================================================================
	"pricing.token.consumed": {
		Class: NoHandlerAuditOnly,
		Note:  "pricing token consumption + discount usage audit trail; written in the Pricing local transaction",
	},
	"pricing.token.released": {
		Class: NoHandlerAuditOnly,
		Note:  "pricing token consumption compensation audit trail; written in the Pricing local transaction",
	},

	// =========================================================================
	// ACCOUNT LIFECYCLE
	// =========================================================================
	"user.deleted": {
		Class: NoHandlerFutureHook,
		Note:  "account self-deletion; in-flight orders follow normal lifecycle via auto-complete/expiry workers; a ban carries no transaction authority",
	},
}
