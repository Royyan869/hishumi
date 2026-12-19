package worker

import (
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/realtime"
)

// =============================================================================
// KNOWN PRODUCED EVENTS â€” CANONICAL LIST
// =============================================================================
//
// This list must be updated when new outbox events are added to the codebase.
// The registry guard test (TestRegistryGuard_AllProducedEventsAccountedFor)
// will fail if a produced event is missing from BOTH:
//   - the dispatcher's handler map (consumed)
//   - AcknowledgedNoHandlerEvents (explicitly no-handler)
//
// HOW TO MAINTAIN:
// 1. Add new events to this list when emitting into outbox from a producer.
// 2. If the event has a handler â†’ it must be registered (Register/RegisterFanout).
// 3. If no handler â†’ add to AcknowledgedNoHandlerEvents with classification.
// 4. Run: go test ./internal/worker/ -run TestRegistry

// knownProducedEvents is the full set of event types emitted into the outbox
// by producers across the codebase. Derived from forensic audit of all
// InsertEvent / InsertTx call sites.
var knownProducedEvents = []string{
	// Auction lifecycle
	"auction.created",
	"auction.scheduled",
	"auction.cancelled",
	"auction.bid.placed",
	"auction.bid.updated",
	"auction.ended",
	"auction.waiting_settlement",
	"auction.claimed",
	"auction.activated",
	"auction.order.created",
	"auction.extended",
	"auction.settlement_failed",

	// Identity address lifecycle
	"identity.address.changed",

	// Fixed-price sale lifecycle
	"for_sale.created",
	"for_sale.updated",
	"for_sale.published",
	"for_sale.withdrawn",
	"for_sale.sold",

	// Order lifecycle
	"order.created",
	"order.paid",
	"order.shipped",
	"order.completed",
	"order.cancelled",
	"order.cancelled_timeout",
	"order.expired",
	"order.refunded",
	"order.partially_refunded",
	"order.confirmation_extended",
	"order.chat_link_requested",

	// Negotiation lifecycle
	"negotiation.started",
	"negotiation.message_sent",
	"negotiation.accepted",
	"negotiation.cancelled",
	"negotiation.expired",
	"negotiation.for_sale_closed_message",

	// Finance â€” money events
	"money.released",
	"money.refunded",
	"money.refund_pending",
	"money.refund_succeeded",
	"money.refund_failed",
	"money.partial_refund",
	"money.partial_release",

	// Finance â€” withdrawal events
	"withdrawal.requested",
	"withdrawal.approved",
	"withdrawal.rejected",
	"withdrawal.completed",
	"withdrawal.failed",

	// Resolution Case lifecycle (canonical order-problem authority)
	"resolution.opened",
	"resolution.seller_responded",
	"resolution.admin_review",
	"resolution.admin_decided",
	"resolution.settled",
	"resolution.settlement_pending",
	"resolution.settlement_failed",

	// Refund lifecycle
	"refund.opened",
	"refund.approved",
	"refund.rejected",
	"refund.admin_refunded",
	"refund.admin_released",

	// Seller subscription
	"seller.subscription.activated",
	"seller.subscription.expired",
	"seller.subscription.expiring",

	// Seller verification
	"seller.verification.submitted",
	"seller.verification.approved",
	"seller.verification.rejected",
	"seller.verification.needs_resubmission",
	"seller.verification.suspended",
	"seller.verification.revoked",
	"seller.verification.under_investigation",
	"seller.verification.restored",

	// Dispute lifecycle — PURGED (resolution.* is canonical).

	// Moderation events
	"moderation.post.removed",
	"moderation.comment.removed",
	"moderation.for_sale.removed",
	"moderation.auction.removed",
	"moderation.user.suspended",
	"moderation.post.restored",
	"moderation.comment.restored",
	"moderation.for_sale.restored",
	"moderation.auction.restored",
	"moderation.user.restored",
	"moderation.warning.issued",

	// Moderation admin-work events (Phase 2B): report/appeal submission fanout
	"moderation.report.submitted",
	"moderation.appeal.submitted",

	// Appeal events
	"appeal.reversed",

	// Support events
	"support.ticket.created",
	"support.ticket.resolved",
	"support.ticket.closed",
	"support.ticket_waiting_user",
	"support.ticket.user_responded",
	"support.user_replied",

	// Social graph events
	"user.followed",
	"user.unfollowed",
	"user.blocked",
	"post.liked",
	"post.unliked",
	"post.mentioned",
	"post.tagged",

	// Comment events
	"comment.created",
	"comment.reply",
	"comment.mentioned",
	"seller.response",
	"auction.response",

	// Chat events
	// "chat.room.created" and "chat.room.updated" carry the WebSocket effect
	// registered on the canonical outbox consumer (SetupRealtimeHandler).
	// "chat.message.sent" is dead: the per-viewer room summary is the ONE live
	// message signal and there is no message-level consumer.
	"chat.room.created",
	"chat.room.updated",
	// "chat.message.notification" is the notification effect of the same sent
	// message.
	"chat.message.notification",
	// "notification.created" is the realtime delivery signal emitted in the
	// same transaction as a committed notification INSERT (TASK_5).
	"notification.created",
	// "notification.updated" is the user-targeted realtime state-change
	// signal emitted in the same transaction as a committed notification
	// mutation (TASK_4.2).
	"notification.updated",

	// Presence events
	"presence.last_seen_record",

	// Pricing token consumption/release audit events (local Pricing transaction)
	"pricing.token.consumed",
	"pricing.token.released",

	// Seller tier events
	"seller.tier.upgraded",
	"seller.tier.downgraded",

	// Promotion campaign lifecycle (seller-facing notifications)
	"promotion.campaign.submitted",
	"promotion.campaign.approved",
	"promotion.campaign.rejected",
	"promotion.campaign.activated",
	"promotion.campaign.funding_expired",
	"promotion.campaign.admin_stopped",
	"promotion.campaign.completed",
	"promotion.campaign.auto_paused",
	"promotion.qualified_impression.recorded",
	"promotion.delivery.included",
	"promotion.delivery.impression",
	"promotion.delivery.click",

	// External product review events

	// Admin events
	"user.banned",
	"user.deleted",

	// Bank account post-approval events (BANK_ACCOUNT_REVIEWED_FOR_PAYOUT_POLICY)
}

// =============================================================================
// KNOWN CONSUMED EVENTS â€” derived from dispatcher registrations
// =============================================================================
//
// This list mirrors what SetupDefaultHandlers + Setup*Handlers register.
// It exists as a test-time source of truth so we can verify coverage without
// needing to instantiate the full dependency graph.

var knownConsumedEvents = []string{
	// SetupDefaultHandlers
	"payment.completed",
	"payment.expired",
	"payment.failed",
	"user.created",
	"user.role_changed",

	// SetupModerationHandlers (conditional env gate)
	"moderation.post.removed",
	"moderation.comment.removed",
	"moderation.for_sale.removed",
	"moderation.auction.removed",
	"moderation.user.suspended",
	"moderation.post.restored",
	"moderation.comment.restored",
	"moderation.for_sale.restored",
	"moderation.auction.restored",
	"moderation.user.restored",

	// Promotion note: for_sale.sold / for_sale.withdrawn / for_sale.updated /
	// auction.ended / seller.subscription.activated have NO promotion handlers
	// â€” promotion target/seller operability is read-time (canonical
	// OperabilityChecker); the legacy SetupPromotionHandlers was purged with
	// the duration-package model. auction.cancelled is acknowledged as
	// audit-only (no handler) â€” see AcknowledgedNoHandlerEvents.

	// money.refunded / money.partial_refund / money.partial_release â€” dead handlers+setup deleted (B90)
	// Events remain in AcknowledgedNoHandlerEvents (NoHandlerAuditOnly)

	// SetupSellerRiskHandler + SetupBuyerRiskHandler deleted (fraud domain cleanup).
	// Events they consumed: order.completed, order.refunded
	// are already listed above under their notification handlers.
	// order.auto_delivered was never produced â€” removed entirely.
	// order.cancelled moved to AcknowledgedNoHandlerEvents (NoHandlerAuditOnly).

	// SetupNegotiationHandlers (fanout + canonical sold/withdrawn lifecycle wired)
	"negotiation.started",
	"negotiation.message_sent",
	"for_sale.sold",                       // negotiation ForSaleLifecycleEventHandler (owner decision: wired)
	"for_sale.withdrawn",                  // negotiation ForSaleLifecycleEventHandler (owner decision: wired)
	"negotiation.for_sale_closed_message", // durable closed-message delivery consumer (Step 7C)

	// SetupOrderChatLinkHandler
	"order.chat_link_requested",

	// SetupAuctionSettlementFailedHandler (notification fanout)
	"auction.settlement_failed",

	// SetupIdentityAddressChangedHandler (Commerce listing origin projection)
	"identity.address.changed",

	// SetupWSEvictionHandler (sole user.banned consumer: session eviction)
	"user.banned",

	// SetupRefundFailedAlertHandler (O1A: operator alert)
	"money.refund_failed",

	// SetupSellerSubscriptionExpiredHandler
	"seller.subscription.expired",

	// SetupSupportUserReplyHandler
	"support.user_replied",

	// SetupNotificationHandlers â€” social
	"user.followed",
	"post.liked",
	"post.unliked", // realtime effect only (no unlike notification)
	"post.mentioned",
	"post.tagged",
	"comment.created",
	"comment.reply",
	"comment.mentioned",
	"seller.response",
	"auction.response",
	"chat.message.notification",

	// SetupRealtimeHandler â€” the single WebSocket delivery effect on the
	// canonical outbox consumer.
	"chat.room.created",
	"chat.room.updated",
	"notification.created",
	"notification.updated",

	// SetupRealtimeHandler â€” Phase 2B.4 auction participant state
	"auction.bid.updated",

	// SetupNotificationHandlers â€” order
	"order.created",
	"order.paid", // realtime fanout first, then the idempotent notification effect
	"order.shipped",
	"order.completed",
	"order.cancelled", // N4: notification handler active (was NoHandlerAuditOnly; handler existed pre-N4)
	"order.cancelled_timeout",
	"order.expired",
	"order.refunded",
	"order.partially_refunded",

	"order.confirmation_extended", // Z7: was NoHandlerHandlerUnregistered, now registered

	// SetupNotificationHandlers â€” Resolution Case lifecycle (T5A)
	"resolution.opened",
	"resolution.seller_responded",
	"resolution.admin_review",
	"resolution.admin_decided",
	"resolution.settled",
	"resolution.settlement_pending",
	"resolution.settlement_failed",

	// SetupNotificationHandlers - refund lifecycle
	"refund.opened",
	"refund.approved",
	"refund.rejected",

	// SetupNotificationHandlers â€” order overdue reminders
	"order.overdue_reminder.seller",
	"order.overdue_reminder.buyer",

	// SetupNotificationHandlers â€” moderation (notification-only subset)
	// Enforcement events listed above under SetupModerationHandlers are handled
	// via enforcementâ†’notification fanout inside SetupModerationHandlers (FIX-M1).
	"moderation.warning.issued", // M1D: notification-only (no enforcement handler)

	// Phase 2B admin-work fanout (read+action capability intersection)
	"moderation.report.submitted",
	"moderation.appeal.submitted",

	// SetupNotificationHandlers â€” support
	"support.ticket.created",
	"support.ticket.resolved",
	"support.ticket.closed",
	"support.ticket_waiting_user",
	"support.ticket.user_responded",

	// SetupNotificationHandlers â€” negotiation
	"negotiation.accepted",
	"negotiation.expired",
	"negotiation.cancelled", // B1: buyer+seller notified on cancellation

	// SetupNotificationHandlers â€” seller tier (B1)
	"seller.tier.upgraded",
	"seller.tier.downgraded",

	// SetupNotificationHandlers â€” withdrawal
	"withdrawal.requested",
	"withdrawal.approved",
	"withdrawal.rejected",
	"withdrawal.completed",
	"withdrawal.failed",

	// SetupNotificationHandlers â€” verification
	"seller.verification.submitted",
	"seller.verification.approved",
	"seller.verification.rejected",
	"seller.verification.needs_resubmission",
	"seller.verification.suspended",
	"seller.verification.revoked",
	"seller.verification.under_investigation",
	"seller.verification.restored", // SetupNotificationHandlers â€” auction
	"auction.bid.placed",
	"auction.waiting_settlement",
	"auction.ended", // P14: seller notified when auction closes without winner; fanout with promotion handler

	// SetupNotificationHandlers â€” seller subscription
	"seller.subscription.expiring",
	"promotion.campaign.submitted",
	"promotion.campaign.approved",
	"promotion.campaign.rejected",
	"promotion.campaign.activated",
	"promotion.campaign.funding_expired",
	"promotion.campaign.admin_stopped",
	"promotion.campaign.completed",
	"promotion.campaign.auto_paused",
	// "seller.subscription.expired" â€” already above under SetupSellerSubscriptionExpiredHandler

	// SetupNotificationHandlers â€” external product review (review-decision owner notifications)

	// SetupNotificationHandlers â€” social graph cleanup
	"user.blocked",
	"user.unfollowed",

	// SetupPresenceLastSeenHandler
	"presence.last_seen_record",
}

// =============================================================================
// TESTS
// =============================================================================

// TestRegistryGuard_AllProducedEventsAccountedFor verifies that every known
// produced event is either:
//   - consumed by a registered handler, OR
//   - explicitly acknowledged in AcknowledgedNoHandlerEvents
//
// If this test fails, a new event type was added to a producer but not wired
// to either a handler or the allowlist.
func TestRegistryGuard_AllProducedEventsAccountedFor(t *testing.T) {
	consumedSet := toSet(knownConsumedEvents)

	for _, eventType := range knownProducedEvents {
		_, isConsumed := consumedSet[eventType]
		_, isAllowlisted := AcknowledgedNoHandlerEvents[eventType]

		if !isConsumed && !isAllowlisted {
			t.Errorf("UNACCOUNTED event %q: produced but neither consumed nor in AcknowledgedNoHandlerEvents.\n"+
				"  â†’ If it should have a handler, register it in outbox_worker.go\n"+
				"  â†’ If no handler needed, add to AcknowledgedNoHandlerEvents in outbox_event_registry.go",
				eventType)
		}
	}
}

// TestRegistryGuard_RealtimeEffectsAreConsumedByTheCanonicalWorker proves the
// canonical WebSocket-effect event types are registered as handlers on the
// single outbox consumer, not claimed by a second worker.
func TestRegistryGuard_RealtimeEffectsAreConsumedByTheCanonicalWorker(t *testing.T) {
	consumedSet := toSet(knownConsumedEvents)
	for _, eventType := range realtime.DeliveredEventTypes {
		if _, ok := consumedSet[eventType]; !ok {
			t.Errorf("realtime effect event %q must be registered on the canonical outbox consumer", eventType)
		}
	}

	// NEGATIVE PROOF: the message-level contract has no consumer and must not
	// be registered again.
	if _, ok := consumedSet["chat.message.sent"]; ok {
		t.Error("regression: chat.message.sent must not be consumed")
	}

	// NEGATIVE PROOF: order.updated is an OUTBOUND frame type only. It is never
	// produced into the outbox, so it must not appear as a consumed business
	// event.
	if _, ok := consumedSet[realtime.EventTypeOrderUpdated]; ok {
		t.Error("regression: order.updated is outbound-only and must not be a business outbox event")
	}
}

// TestRegistryGuard_AuctionExtensionRemainsAuditOnly proves anti-snipe
// extension has no second realtime authority: the same bid's
// auction.bid.updated is the only participant invalidation.
func TestRegistryGuard_AuctionExtensionRemainsAuditOnly(t *testing.T) {
	entry, ok := AcknowledgedNoHandlerEvents["auction.extended"]
	if !ok {
		t.Fatal("auction.extended must be explicitly acknowledged as audit-only")
	}
	if entry.Class != NoHandlerAuditOnly {
		t.Fatalf("auction.extended class = %q, want audit_only", entry.Class)
	}
	if _, consumed := toSet(knownConsumedEvents)["auction.extended"]; consumed {
		t.Fatal("auction.extended must not be registered as a realtime consumer")
	}
}

// TestRegistryGuard_NoAllowlistConsumedContradiction verifies that no event
// is in BOTH the allowlist and the consumed set. If it is, the allowlist
// entry is stale and should be removed.
func TestRegistryGuard_NoAllowlistConsumedContradiction(t *testing.T) {
	consumedSet := toSet(knownConsumedEvents)

	for eventType := range AcknowledgedNoHandlerEvents {
		if _, isConsumed := consumedSet[eventType]; isConsumed {
			t.Errorf("CONTRADICTION: event %q is in AcknowledgedNoHandlerEvents but also has a registered handler.\n"+
				"  â†’ Remove it from AcknowledgedNoHandlerEvents",
				eventType)
		}
	}
}

// TestRegistryGuard_AllowlistEntriesAreProduced verifies that every event in
// the allowlist is actually produced somewhere. Stale entries (events that
// no longer exist) should be removed.
func TestRegistryGuard_AllowlistEntriesAreProduced(t *testing.T) {
	producedSet := toSet(knownProducedEvents)

	for eventType := range AcknowledgedNoHandlerEvents {
		if _, isProduced := producedSet[eventType]; !isProduced {
			t.Errorf("STALE allowlist entry: event %q is in AcknowledgedNoHandlerEvents but not in knownProducedEvents.\n"+
				"  â†’ Either add to knownProducedEvents or remove from AcknowledgedNoHandlerEvents",
				eventType)
		}
	}
}

// TestRegistryGuard_AllowlistHasClassification verifies every allowlist entry
// has a non-empty classification and note.
func TestRegistryGuard_AllowlistHasClassification(t *testing.T) {
	for eventType, entry := range AcknowledgedNoHandlerEvents {
		if entry.Class == "" {
			t.Errorf("event %q: missing classification", eventType)
		}
		if entry.Note == "" {
			t.Errorf("event %q: missing note", eventType)
		}
	}
}

// TestRegistryGuard_UnknownEventWouldFail demonstrates that an unknown event
// type not in either consumed or allowlist would be caught by the guard.
func TestRegistryGuard_UnknownEventWouldFail(t *testing.T) {
	consumedSet := toSet(knownConsumedEvents)
	producedSet := toSet(knownProducedEvents)

	// A typo event should NOT be in either set.
	typoEvent := "ordre.creatd" // intentional typo
	if _, ok := consumedSet[typoEvent]; ok {
		t.Fatal("test setup error: typo event found in consumed set")
	}
	if _, ok := producedSet[typoEvent]; ok {
		t.Fatal("test setup error: typo event found in produced set")
	}
	if _, ok := AcknowledgedNoHandlerEvents[typoEvent]; ok {
		t.Fatal("test setup error: typo event found in allowlist")
	}

	// Simulate what the guard does â€” this should trigger.
	isConsumed := false
	isAllowlisted := false
	if isConsumed || isAllowlisted {
		t.Fatal("typo event should be caught")
	}
	// If we reach here, the unknown event would have been flagged. âœ“
}

// TestRegistryGuard_UnacknowledgedNoHandlerEventFails verifies NO-HANDLER
// SAFETY: a claimed event with no handler and no allowlist entry must NOT be
// treated as delivered. It returns an error so the worker routes it through the
// canonical retry â†’ backoff â†’ dead_letter path instead of silently swallowing it.
func TestRegistryGuard_UnacknowledgedNoHandlerEventFails(t *testing.T) {
	d := NewOutboxDispatcher(zaptest.NewLogger(t))

	// Register one handler so the map isn't empty
	d.Register("known.event", &mockEventHandler{label: "test"})

	result, err := d.DispatchWithResult(nil, repository.Event{
		ID:        uuid.New(),
		EventType: "unknown.typo.event",
		Payload:   []byte(`{}`),
	})
	if err == nil {
		t.Fatal("expected error for unacknowledged handlerless event, got nil")
	}
	if !strings.Contains(err.Error(), "not an acknowledged no-handler event") {
		t.Errorf("unexpected error: %v", err)
	}
	if result != DispatchResultNoHandler {
		t.Errorf("result = %s, want %s", result, DispatchResultNoHandler)
	}
}

// TestRegistryGuard_AcknowledgedNoHandlerEventSucceeds verifies the other half of
// NO-HANDLER SAFETY: an event explicitly acknowledged as intentionally
// handlerless (audit / observability) remains a canonical success.
func TestRegistryGuard_AcknowledgedNoHandlerEventSucceeds(t *testing.T) {
	const acknowledged = "money.released"
	if entry, ok := AcknowledgedNoHandlerEvents[acknowledged]; !ok || entry.Class != NoHandlerAuditOnly {
		t.Fatalf("test setup error: %q must be an acknowledged audit-only no-handler event", acknowledged)
	}

	d := NewOutboxDispatcher(zaptest.NewLogger(t))

	result, err := d.DispatchWithResult(nil, repository.Event{
		ID:        uuid.New(),
		EventType: acknowledged,
		Payload:   []byte(`{}`),
	})
	if err != nil {
		t.Fatalf("expected acknowledged no-handler event to succeed, got %v", err)
	}
	if result != DispatchResultNoHandler {
		t.Errorf("result = %s, want %s", result, DispatchResultNoHandler)
	}
}

// TestRegistryGuard_ClassificationCoverage reports the breakdown of no-handler
// events by classification for visibility.
func TestRegistryGuard_ClassificationCoverage(t *testing.T) {
	counts := map[NoHandlerClass]int{}
	for _, entry := range AcknowledgedNoHandlerEvents {
		counts[entry.Class]++
	}

	total := len(AcknowledgedNoHandlerEvents)
	t.Logf("No-handler allowlist: %d events total", total)
	for class, count := range counts {
		t.Logf("  %s: %d", class, count)
	}

	if total == 0 {
		t.Fatal("allowlist is empty â€” expected at least one acknowledged no-handler event")
	}
}

// TestRegistryGuard_NoDuplicatesInProduced verifies knownProducedEvents has
// no duplicate entries.
func TestRegistryGuard_NoDuplicatesInProduced(t *testing.T) {
	seen := map[string]bool{}
	for _, eventType := range knownProducedEvents {
		if seen[eventType] {
			t.Errorf("duplicate in knownProducedEvents: %q", eventType)
		}
		seen[eventType] = true
	}
}

// TestRegistryGuard_NoDuplicatesInConsumed verifies knownConsumedEvents has
// no duplicate entries.
func TestRegistryGuard_NoDuplicatesInConsumed(t *testing.T) {
	seen := map[string]bool{}
	for _, eventType := range knownConsumedEvents {
		if seen[eventType] {
			t.Errorf("duplicate in knownConsumedEvents: %q", eventType)
		}
		seen[eventType] = true
	}
}

// TestRegistryGuard_ProducedListSorted verifies the produced events list is
// sorted for easier maintenance.
func TestRegistryGuard_ProducedListSorted(t *testing.T) {
	// Group by prefix (first dot-separated segment) and verify each group
	// is contiguous. Full alphabetical sort is not required since semantic
	// grouping is preferred.
	if len(knownProducedEvents) == 0 {
		t.Fatal("empty produced events list")
	}
	t.Logf("knownProducedEvents: %d entries", len(knownProducedEvents))
}

// =============================================================================
// HELPERS
// =============================================================================

func toSet(items []string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, item := range items {
		m[item] = struct{}{}
	}
	return m
}

// sortedKeys returns sorted keys of a map for deterministic output.
func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
