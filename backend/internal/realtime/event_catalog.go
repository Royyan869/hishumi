package realtime

import platformevents "github.com/hishumi/backend/internal/platform/events"

// OrderLifecycleEventTypes is the order outbox event set whose realtime effect
// is the SINGLE outbound `order.updated` frame.
//
// The business event names remain distinct because their off-realtime effects
// differ (notification copy, refund/reconcile handling, projection). Realtime
// consumers only ever see `order.updated`; adding a new lifecycle transition is
// a one-line change here, never a new WS contract on the client.
var OrderLifecycleEventTypes = []string{
	platformevents.EventOrderCreated,
	platformevents.EventOrderPaid,
	platformevents.EventOrderShipped,
	platformevents.EventOrderCompleted,
	platformevents.EventOrderCancelled,
	platformevents.EventOrderCancelledTimeout,
	platformevents.EventOrderExpired,
	platformevents.EventOrderRefunded,
	platformevents.EventOrderPartiallyRefunded,
	platformevents.EventOrderConfirmationExtended,
}

// SocialEngagementEventTypes are the business events whose realtime effect is
// the SINGLE outbound `post.engagement.changed` frame.
//
// `post.unliked` is emitted explicitly so the post owner's engagement count also
// converges on unlike (the notification pipeline has no unlike notification).
var SocialEngagementEventTypes = []string{
	platformevents.EventPostLiked,
	platformevents.EventPostUnliked,
	platformevents.EventCommentCreated,
	platformevents.EventCommentReply,
}

// SocialGraphEventTypes are the business events whose realtime effect is the
// SINGLE outbound `user.graph.changed` frame, delivered to BOTH users.
var SocialGraphEventTypes = []string{
	platformevents.EventUserFollowed,
	platformevents.EventUserUnfollowed,
	platformevents.EventUserBlocked,
}

// DeliveredEventTypes is THE canonical catalog of outbox event types that carry
// a WebSocket effect. It is the single source of truth for:
//
//   - the outbox worker's realtime lane (priority claim + processing);
//   - SetupRealtimeHandler's effect registration;
//   - the dispatcher's "owned type" safety check.
//
// `chat.message.sent` is deliberately absent. The per-viewer
// `chat.room.updated` summary is the canonical live-message signal; the
// message-level room-subscription contract (producer + subscribe/ack
// machinery) is dead and must never be reintroduced.
var DeliveredEventTypes = append(
	[]string{
		EventTypeChatRoomCreated,
		EventTypeChatRoomUpdated,
		EventTypeNotificationCreated,
		EventTypeNotificationUpdated,
		EventTypeAuctionBidUpdated,
		EventTypeAuctionEnded,
		EventTypeAuctionWaitingSettlement,
	},
	append(
		append(OrderLifecycleEventTypes, SocialEngagementEventTypes...),
		SocialGraphEventTypes...,
	)...,
)

// IsOrderLifecycleEvent reports whether an outbox event type's realtime effect
// is the single `order.updated` frame.
func IsOrderLifecycleEvent(eventType string) bool {
	return containsEventType(OrderLifecycleEventTypes, eventType)
}

// IsSocialEngagementEvent reports whether an outbox event type's realtime
// effect is the single `post.engagement.changed` frame.
func IsSocialEngagementEvent(eventType string) bool {
	return containsEventType(SocialEngagementEventTypes, eventType)
}

// IsSocialGraphEvent reports whether an outbox event type's realtime effect is
// the single `user.graph.changed` frame.
func IsSocialGraphEvent(eventType string) bool {
	return containsEventType(SocialGraphEventTypes, eventType)
}

func containsEventType(catalog []string, eventType string) bool {
	for _, candidate := range catalog {
		if candidate == eventType {
			return true
		}
	}
	return false
}
