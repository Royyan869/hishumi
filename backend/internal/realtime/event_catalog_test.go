package realtime

import (
	"testing"

	platformevents "github.com/hishumi/backend/internal/platform/events"
)

// TestDeliveredEventCatalog_SingleOutboundContract locks the catalog invariant:
// business event names are the inputs; the client only ever receives the single
// outbound contract for each concept.
func TestDeliveredEventCatalog_SingleOutboundContract(t *testing.T) {
	set := make(map[string]struct{}, len(DeliveredEventTypes))
	for _, eventType := range DeliveredEventTypes {
		set[eventType] = struct{}{}
	}

	// Outbound-only names are never business inputs.
	for _, outboundOnly := range []string{
		EventTypeOrderUpdated,
		EventTypePostEngagementChanged,
		EventTypeUserGraphChanged,
		"chat.message.sent",
	} {
		if _, ok := set[outboundOnly]; ok {
			t.Errorf("%q is an outbound-only contract and must not be a business input", outboundOnly)
		}
	}

	// Business inputs that MUST drive the single outbound contracts.
	for _, input := range []string{
		platformevents.EventOrderCreated,
		platformevents.EventOrderCancelled,
		platformevents.EventOrderRefunded,
		platformevents.EventPostLiked,
		platformevents.EventPostUnliked,
		platformevents.EventCommentCreated,
		platformevents.EventCommentReply,
		platformevents.EventUserFollowed,
		platformevents.EventUserUnfollowed,
		platformevents.EventUserBlocked,
	} {
		if _, ok := set[input]; !ok {
			t.Errorf("%q must be in the realtime catalog", input)
		}
	}

	if !IsOrderLifecycleEvent(platformevents.EventOrderPaid) {
		t.Error("order.paid must map to the order lifecycle contract")
	}
	if IsOrderLifecycleEvent(platformevents.EventPostLiked) {
		t.Error("post.liked must NOT map to the order contract")
	}
	if !IsSocialEngagementEvent(platformevents.EventPostUnliked) {
		t.Error("post.unliked must map to the engagement contract")
	}
	if !IsSocialGraphEvent(platformevents.EventUserBlocked) {
		t.Error("user.blocked must map to the graph contract")
	}
	if IsSocialGraphEvent(platformevents.EventCommentCreated) {
		t.Error("comment.created must NOT map to the graph contract")
	}
}
