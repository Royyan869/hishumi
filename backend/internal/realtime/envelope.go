package realtime

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const wsServerSender = "server"

const (
	EventTypeChatRoomCreated = "chat.room.created"
	EventTypeChatRoomUpdated = "chat.room.updated"

	// Auction participant state invalidation. These are the SAME outbox event
	// types produced by the auction domain; the frame is a wake-up signal and
	// never carries auction state, bidder identity, or amounts.
	EventTypeAuctionBidUpdated        = "auction.bid.updated"
	EventTypeAuctionEnded             = "auction.ended"
	EventTypeAuctionWaitingSettlement = "auction.waiting_settlement"

	// EventTypeNotificationCreated is the user-targeted realtime signal that a
	// notification row was committed for the recipient (TASK_5). The database
	// remains the notification authority; this event is a delivery mechanism
	// only. The payload carries the canonical post-insert unread_count so the
	// client can reconcile its badge without treating the WS frame as truth.
	EventTypeNotificationCreated = "notification.created"

	// EventTypeNotificationUpdated is the user-targeted realtime signal that
	// a committed mutation CHANGED the recipient's notification state
	// (TASK_4.2): mark-read, mark-all-read, delete, or the chat-room-read
	// notification sync. One event represents the whole user-level state
	// change — never one event per affected row. The database remains the
	// authority; consumers invalidate their canonical providers and re-read.
	EventTypeNotificationUpdated = "notification.updated"

	// EventTypeOrderUpdated is the SINGLE outbound order realtime contract.
	// Every order lifecycle business event (created, paid, shipped, completed,
	// cancelled, cancelled_timeout, expired, refunded, partially_refunded,
	// confirmation_extended) is delivered as this one frame.
	// The business event names stay internal to the outbox/notification
	// pipeline; the client never learns a per-transition WS type.
	EventTypeOrderUpdated = "order.updated"

	// EventTypePostEngagementChanged is the SINGLE outbound social-engagement
	// contract: a like, unlike, comment, or reply changed a post's engagement.
	// It carries only the post id; targeted recipients re-read the canonical
	// post detail / comment page over REST.
	EventTypePostEngagementChanged = "post.engagement.changed"

	// EventTypeUserGraphChanged is the SINGLE outbound social-graph contract:
	// follow, unfollow, or block changed the relationship between two users.
	// It is delivered to BOTH users so their follow stats/lists re-read.
	EventTypeUserGraphChanged = "user.graph.changed"
)

// WSEnvelope is the canonical outbound WS contract for HiShumi.
type WSEnvelope struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Timestamp string         `json:"timestamp"`
	From      string         `json:"from"`
	Data      map[string]any `json:"data"`
}

// ChatRoomSummaryPayload mirrors the room-list REST item used by `/chat/rooms`.
// It is the canonical WS payload for room-created and room-updated events.
type ChatRoomSummaryPayload struct {
	RoomID        string `json:"room_id"`
	RoomType      string `json:"room_type"`
	OtherUserID   string `json:"other_user_id,omitempty"`
	OtherUser     any    `json:"other_user,omitempty"`
	LinkedOrderID string `json:"linked_order_id,omitempty"`
	LastMessage   any    `json:"last_message,omitempty"`
	UnreadCount   int    `json:"unread_count"`
	ReadAt        string `json:"read_at,omitempty"`
	ReadMessageID string `json:"last_read_message_id,omitempty"`
	CreatedAt     string `json:"created_at,omitempty"`
	UpdatedAt     string `json:"updated_at"`
	LastMessageAt string `json:"last_message_at"`
}

// marshalWSEnvelope builds the canonical outbound frame. eventID is the stable
// outbox event identity for event-driven frames; it is empty for protocol
// frames (ping/pong/error/heartbeat) and presence frames, which mint their own
// identity.
func marshalWSEnvelope(eventID, messageType string, data map[string]any) []byte {
	if eventID == "" {
		eventID = uuid.NewString()
	}
	env := WSEnvelope{
		ID:        eventID,
		Type:      messageType,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		From:      wsServerSender,
		Data:      data,
	}
	payload, _ := json.Marshal(env)
	return payload
}

func (p ChatRoomSummaryPayload) toMap() map[string]any {
	data := map[string]any{
		"room_id":         p.RoomID,
		"room_type":       p.RoomType,
		"unread_count":    p.UnreadCount,
		"updated_at":      p.UpdatedAt,
		"last_message_at": p.LastMessageAt,
	}
	if p.OtherUserID != "" {
		data["other_user_id"] = p.OtherUserID
	}
	if p.OtherUser != nil {
		data["other_user"] = p.OtherUser
	}
	if p.LinkedOrderID != "" {
		data["linked_order_id"] = p.LinkedOrderID
	}
	if p.ReadAt != "" {
		data["read_at"] = p.ReadAt
	}
	if p.ReadMessageID != "" {
		data["last_read_message_id"] = p.ReadMessageID
	}
	if p.LastMessage != nil {
		data["last_message"] = p.LastMessage
	}
	if p.CreatedAt != "" {
		data["created_at"] = p.CreatedAt
	}
	return data
}

// marshalOrderUpdated builds the minimal buyer/seller invalidation frame for
// ANY order lifecycle transition. The outbound type is always `order.updated`;
// the order id is the aggregate identity and status is a hint only. Payment
// amounts, escrow details, buyer/seller identities, shipping proof, tracking
// numbers and other private fields are never sent.
func marshalOrderUpdated(eventID string, orderID uuid.UUID, status string) []byte {
	return marshalWSEnvelope(eventID, EventTypeOrderUpdated, map[string]any{
		"order_id": orderID.String(),
		"status":   status,
	})
}

// marshalPostEngagementChanged builds the minimal engagement invalidation
// frame. Counts, comment bodies, and actor identity are never sent: the
// targeted recipient re-reads the canonical post/comment REST authority.
func marshalPostEngagementChanged(eventID string, postID uuid.UUID) []byte {
	return marshalWSEnvelope(eventID, EventTypePostEngagementChanged, map[string]any{
		"post_id": postID.String(),
	})
}

// marshalUserGraphChanged builds the minimal social-graph invalidation frame
// for both users in the relationship. It carries no counts; each side re-reads
// its canonical follow stats/lists over REST.
func marshalUserGraphChanged(eventID string, userID, actorID uuid.UUID, action string) []byte {
	return marshalWSEnvelope(eventID, EventTypeUserGraphChanged, map[string]any{
		"user_id":  userID.String(),
		"actor_id": actorID.String(),
		"action":   action,
	})
}

// marshalAuctionChanged builds the minimal participant invalidation frame for
// bid changes and end/settlement. Only the aggregate id is sent; current bid,
// winner identity, bidder identity, end time, and all settlement data remain
// REST-pull only.
func marshalAuctionChanged(eventID, eventType string, auctionID uuid.UUID) []byte {
	return marshalWSEnvelope(eventID, eventType, map[string]any{
		"auction_id": auctionID.String(),
	})
}

func marshalChatRoomCreated(eventID string, payload ChatRoomSummaryPayload) []byte {
	return marshalWSEnvelope(eventID, EventTypeChatRoomCreated, payload.toMap())
}

func marshalChatRoomUpdated(eventID string, payload ChatRoomSummaryPayload) []byte {
	return marshalWSEnvelope(eventID, EventTypeChatRoomUpdated, payload.toMap())
}

// marshalNotificationCreated builds the canonical WS frame for a committed
// notification. Minimal by design (ADR-005): the frame carries only what the
// client needs to reconcile — the created notification's id/type and the
// canonical unread_count measured in the creation transaction. The client
// re-fetches the list over REST; the frame is never notification truth.
func marshalNotificationCreated(eventID string, notificationID uuid.UUID, notifyType string, unreadCount int) []byte {
	return marshalWSEnvelope(eventID, EventTypeNotificationCreated, map[string]any{
		"notification_id": notificationID.String(),
		"type":            notifyType,
		"unread_count":    unreadCount,
	})
}

// marshalNotificationUpdated builds the canonical WS frame for a committed
// notification-state mutation (TASK_4.2). Deliberately minimal: one frame per
// user-level state change with no per-row semantics — the client treats it
// as an invalidation signal and re-reads the canonical count/list. The
// unread_count is a supplemental hint, never truth.
func marshalNotificationUpdated(eventID string, unreadCount int) []byte {
	return marshalWSEnvelope(eventID, EventTypeNotificationUpdated, map[string]any{
		"unread_count": unreadCount,
	})
}

func marshalWSError(messageID, code, action string) []byte {
	data := map[string]any{
		"code":   code,
		"action": action,
	}
	if messageID != "" {
		data["message_id"] = messageID
	}
	return marshalWSEnvelope("", "error", data)
}

func marshalWSAck(messageID, action string, roomID uuid.UUID) []byte {
	data := map[string]any{
		"action":  action,
		"room_id": roomID.String(),
	}
	if messageID != "" {
		data["message_id"] = messageID
	}
	return marshalWSEnvelope("", "ack", data)
}

func marshalWSPong(messageID string) []byte {
	data := map[string]any{}
	if messageID != "" {
		data["message_id"] = messageID
	}
	return marshalWSEnvelope("", "pong", data)
}

func marshalWSHeartbeat() []byte {
	return marshalWSEnvelope("", "heartbeat", map[string]any{})
}
