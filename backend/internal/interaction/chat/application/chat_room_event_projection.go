package application

import (
	"time"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/internal/pkg/publiccard"
)

// buildChatRoomUpdatedOutboxPayload mirrors the REST room-list item.
//
// otherUser is the canonical ChatParticipantCard for the viewer's
// counterparty. It is the same card shape and hydration authority used by the
// REST `/chat/rooms` response (`other_user`), so a room that first reaches a
// client over realtime is not identity-less/lifecycle-less.
func buildChatRoomUpdatedOutboxPayload(
	room *chatEntity.ChatRoom,
	viewerID uuid.UUID,
	recipientID uuid.UUID,
	lastMessage *chatEntity.ChatMessage,
	unreadCount int,
	preserveRoomTimestamps bool,
	otherUser *publiccard.UserCard,
) map[string]any {
	payload := buildChatRoomSummaryOutboxPayload(room, viewerID, recipientID, unreadCount, otherUser)
	if lastMessage != nil {
		payload["last_message"] = buildChatRoomLastMessagePayload(lastMessage)
		if !preserveRoomTimestamps {
			payload["updated_at"] = lastMessage.CreatedAt.UTC().Format(time.RFC3339Nano)
			payload["last_message_at"] = lastMessage.CreatedAt.UTC().Format(time.RFC3339Nano)
		}
	} else {
		payload["last_message"] = nil
	}
	return payload
}

func buildChatRoomCreatedOutboxPayload(
	room *chatEntity.ChatRoom,
	viewerID uuid.UUID,
	recipientID uuid.UUID,
	otherUser *publiccard.UserCard,
) map[string]any {
	payload := buildChatRoomSummaryOutboxPayload(room, viewerID, recipientID, 0, otherUser)
	payload["last_message"] = nil
	return payload
}

func buildChatRoomSummaryOutboxPayload(
	room *chatEntity.ChatRoom,
	viewerID uuid.UUID,
	recipientID uuid.UUID,
	unreadCount int,
	otherUser *publiccard.UserCard,
) map[string]any {
	payload := map[string]any{
		"recipient_id":    recipientID.String(),
		"room_id":         room.ID.String(),
		"room_type":       string(room.RoomType),
		"other_user_id":   room.OtherParticipant(viewerID).String(),
		"unread_count":    unreadCount,
		"created_at":      room.CreatedAt.UTC().Format(time.RFC3339Nano),
		"updated_at":      room.UpdatedAt.UTC().Format(time.RFC3339Nano),
		"last_message_at": room.LastMessageAt.UTC().Format(time.RFC3339Nano),
	}

	if otherUser != nil {
		payload["other_user"] = *otherUser
	}

	if room.HasLinkedOrder() && room.LinkedOrderID != nil {
		payload["linked_order_id"] = room.LinkedOrderID.String()
	}

	return payload
}

func buildChatRoomLastMessagePayload(msg *chatEntity.ChatMessage) map[string]any {
	payload := map[string]any{
		"id":           msg.ID.String(),
		"room_id":      msg.RoomID.String(),
		"sender_id":    msg.SenderID.String(),
		"message_type": string(msg.MessageType),
		"created_at":   msg.CreatedAt.UTC().Format(time.RFC3339Nano),
	}

	if msg.DeletedAt != nil {
		payload["is_hidden"] = true
		return payload
	}

	if msg.Body != nil {
		payload["body"] = *msg.Body
	}
	// Same media signal as the REST last_message projection, so a media-only
	// message never produces an empty room-list preview over the WS path.
	if msg.HasMedia {
		payload["has_media"] = true
	}
	if msg.AttachmentJSON != nil {
		payload["attachment_json"] = chatEntity.SanitizeForSaleReferenceAttachment(msg.AttachmentJSON)
	}

	return payload
}
