package http

import (
	"testing"
	"time"

	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/stretchr/testify/assert"
)

func TestRoomListItemResponse_IncludesLastMessage(t *testing.T) {
	room := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, uuid.New(), uuid.New())
	room.LastMessageAt = time.Now()
	userID := room.ParticipantA
	body := "hello room list"
	msg := &chatEntity.ChatMessage{
		ID:          uuid.New(),
		RoomID:      room.ID,
		SenderID:    room.ParticipantB,
		MessageType: chatEntity.MessageTypeText,
		Body:        &body,
		CreatedAt:   time.Now(),
	}

	resp := roomListItemResponse(room, userID, nil, msg, 3, nil, nil, nil)
	last, ok := resp["last_message"].(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, "text", last["message_type"])
	assert.Equal(t, "hello room list", last["body"])
	assert.NotContains(t, last, "has_media", "a text-only preview keeps its media keys absent")
	assert.Equal(t, 3, resp["unread_count"])
}

// A media-only last message carries its media signal even when the ordered URL
// projection is unavailable, so the room list can never render an empty
// preview for it.
func TestRoomListItemResponse_MediaOnlyLastMessageCarriesHasMedia(t *testing.T) {
	room := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, uuid.New(), uuid.New())
	room.LastMessageAt = time.Now()
	msg := &chatEntity.ChatMessage{
		ID:          uuid.New(),
		RoomID:      room.ID,
		SenderID:    room.ParticipantB,
		MessageType: chatEntity.MessageTypeText,
		CreatedAt:   time.Now(),
		HasMedia:    true,
	}

	resp := roomListItemResponse(room, room.ParticipantA, nil, msg, 1, nil, nil, nil)
	last, ok := resp["last_message"].(map[string]interface{})
	assert.True(t, ok)
	assert.Equal(t, true, last["has_media"])
	assert.NotContains(t, last, "media_urls")
	assert.NotContains(t, last, "body")
}

func TestRoomListItemResponse_HiddenLastMessage_Tombstone(t *testing.T) {
	room := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, uuid.New(), uuid.New())
	room.LastMessageAt = time.Now()
	userID := room.ParticipantA
	now := time.Now()
	body := "should be hidden"
	msg := &chatEntity.ChatMessage{
		ID:          uuid.New(),
		RoomID:      room.ID,
		SenderID:    room.ParticipantB,
		MessageType: chatEntity.MessageTypeText,
		Body:        &body,
		CreatedAt:   now,
		DeletedAt:   &now,
	}

	resp := roomListItemResponse(room, userID, nil, msg, 0, nil, nil, nil)
	last := resp["last_message"].(map[string]interface{})
	assert.Equal(t, true, last["is_hidden"])
	_, hasBody := last["body"]
	_, hasAttachment := last["attachment_json"]
	_, hasAttachmentMeta := last["attachment_metadata"]
	assert.False(t, hasBody)
	assert.False(t, hasAttachment)
	assert.False(t, hasAttachmentMeta)
}

func TestRoomListItemResponse_NoMessage_NullLastMessage(t *testing.T) {
	room := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, uuid.New(), uuid.New())
	room.LastMessageAt = time.Now()
	resp := roomListItemResponse(room, room.ParticipantA, nil, nil, 0, nil, nil, nil)
	assert.Nil(t, resp["last_message"])
	assert.Equal(t, 0, resp["unread_count"])
}

// The room-list preview carries the latest message's resource projection when
// the message references a resource — without embedding a Commerce object.
func TestRoomListItemResponse_AttachesResourceProjectionToLastMessage(t *testing.T) {
	room := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, uuid.New(), uuid.New())
	userID := room.ParticipantA
	body := "shared a profile"
	msg := &chatEntity.ChatMessage{
		ID:          uuid.New(),
		RoomID:      room.ID,
		SenderID:    room.ParticipantB,
		MessageType: chatEntity.MessageTypeText,
		Body:        &body,
		CreatedAt:   time.Now(),
	}

	proj, err := commerceshared.NewLiveResourceProjection(
		commerceshared.ProjectionResourceTypeProfile,
		uuid.New(),
		chatApp.ProfileLivePayload{Username: "alice", IsSeller: false, Lifecycle: "active"},
		chatApp.ProjectionViewerCapabilities{CanView: true, CanInteract: false, BlockedByTombstone: false},
	)
	assert.NoError(t, err)

	resp := roomListItemResponse(room, userID, nil, msg, 0, map[uuid.UUID]*chatApp.ResourceProjection{msg.ID: &proj}, nil, nil)
	last := resp["last_message"].(map[string]interface{})
	assert.NotNil(t, last["resource_projection"])
}
