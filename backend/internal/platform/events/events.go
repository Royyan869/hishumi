package events

// Domain event constants for the platform.
// Centralized event naming ensures consistency across services.
const (
	// For Sale events
	EventForSaleCreated   = "for_sale.created"
	EventForSaleUpdated   = "for_sale.updated"
	EventForSaleWithdrawn = "for_sale.withdrawn"
	EventForSaleSold      = "for_sale.sold"
	EventForSalePublished = "for_sale.published"

	// EventNegotiationForSaleClosedMessage is the durable delivery obligation
	// created in the SAME transaction that cancels negotiation sessions when a
	// For Sale becomes unavailable (SOLD/WITHDRAWN). One event = one session
	// closure = one system message obligation. It is owned by the outbox
	// worker; the outbox row's status is the delivery state
	// (pending/processing/succeeded/failed/dead_letter).
	EventNegotiationForSaleClosedMessage = "negotiation.for_sale_closed_message"

	// Order events
	EventOrderCreated          = "order.created"
	EventOrderPaid             = "order.paid"
	EventOrderShipped          = "order.shipped"
	EventOrderCompleted        = "order.completed"
	EventOrderCancelled        = "order.cancelled"
	EventOrderCancelledTimeout = "order.cancelled_timeout"
	EventOrderExpired          = "order.expired"
	EventOrderRefunded         = "order.refunded"

	// The remaining order lifecycle transitions. Every one of them is a
	// business outbox event whose realtime effect is the SINGLE outbound
	// `order.updated` frame (see realtime.DeliveredEventTypes).
	EventOrderPartiallyRefunded    = "order.partially_refunded"
	EventOrderConfirmationExtended = "order.confirmation_extended"

	// EventOrderChatLinkRequested is emitted by the order tx and consumed by
	// the chat domain to link the new order to the buyer↔seller canonical
	// direct room (LATEST ACTIVE ORDER RULE). Decouples chat_rooms mutation
	// from the canonical commerce transaction. Eventual consistency: chat link
	// failure MUST NOT roll back the order.
	EventOrderChatLinkRequested = "order.chat_link_requested"

	// EventMoneyReleased is emitted when a gateway-funded escrow is released
	// to the seller. Carries gross / commission / sellerNet amounts so finance
	// consumers can reconcile without re-deriving from the order.
	EventMoneyReleased = "money.released"

	// Chat events.
	//
	// EventChatMessageNotification is the durable notification effect of a sent
	// chat message (in-app notification + push). The WebSocket realtime effect
	// of the same message is the per-viewer `chat.room.updated` summary, a
	// separate durable event. Both rows are emitted atomically by the chat send
	// transaction and consumed by effect handlers on the SAME canonical outbox
	// consumer lifecycle.
	EventChatMessageNotification = "chat.message.notification"

	// Comment events
	EventCommentCreated   = "comment.created"
	EventCommentMentioned = "comment.mentioned"

	// Social interaction events
	EventUserFollowed    = "user.followed"
	EventUserUnfollowed  = "user.unfollowed"
	EventUserBlocked     = "user.blocked"
	EventPostLiked       = "post.liked"
	EventPostUnliked     = "post.unliked"
	EventPostMentioned   = "post.mentioned"
	EventPostTagged      = "post.tagged"
	EventCommentReply    = "comment.reply"
	EventSellerResponse  = "seller.response"
	EventAuctionResponse = "auction.response"

	// Presence events
	EventUserPresenceLastSeenRecord = "presence.last_seen_record"

	// Account lifecycle events
	EventUserDeleted = "user.deleted"

	// Seller subscription events
	EventSellerSubscriptionActivated = "seller.subscription.activated"
	EventSellerSubscriptionExpired   = "seller.subscription.expired"
	EventSellerSubscriptionExpiring  = "seller.subscription.expiring"

	// Identity address lifecycle event consumed by Commerce projections.
	// Payload is limited to user/geography references (no PII).
	EventIdentityAddressChanged = "identity.address.changed"

	// Campaign/auction fulfillment
	EventAuctionOrderCreated = "auction.order.created"

	// Pricing token checkout consumption + compensation events, written in the
	// Pricing/Promotion local transaction.
	EventPricingTokenConsumed = "pricing.token.consumed"
	EventPricingTokenReleased = "pricing.token.released"
)
