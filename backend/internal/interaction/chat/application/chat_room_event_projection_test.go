package application

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/stretchr/testify/assert"
)

// F9 — the WS room summary carries the SAME media signal as the REST
// last_message projection, so a media-only message cannot render an empty
// preview over the realtime path.

func TestBuildChatRoomLastMessagePayload_MediaOnlyCarriesHasMedia(t *testing.T) {
	msg := &chatEntity.ChatMessage{
		ID:          uuid.New(),
		RoomID:      uuid.New(),
		SenderID:    uuid.New(),
		MessageType: chatEntity.MessageTypeText,
		CreatedAt:   time.Now(),
		HasMedia:    true,
	}

	payload := buildChatRoomLastMessagePayload(msg)

	assert.Equal(t, true, payload["has_media"])
	assert.NotContains(t, payload, "body")
	assert.NotContains(t, payload, "attachment_json")
}

func TestBuildChatRoomLastMessagePayload_TextOmitsMediaSignal(t *testing.T) {
	body := "hello"
	msg := &chatEntity.ChatMessage{
		ID:          uuid.New(),
		RoomID:      uuid.New(),
		SenderID:    uuid.New(),
		MessageType: chatEntity.MessageTypeText,
		Body:        &body,
		CreatedAt:   time.Now(),
	}

	payload := buildChatRoomLastMessagePayload(msg)

	assert.Equal(t, "hello", payload["body"])
	assert.NotContains(t, payload, "has_media")
}

func TestBuildChatRoomLastMessagePayload_LegacyForSaleReferenceOmitsPreview(t *testing.T) {
	messageID, saleID := uuid.New(), uuid.New()
	msg := &chatEntity.ChatMessage{
		ID:          messageID,
		RoomID:      uuid.New(),
		SenderID:    uuid.New(),
		MessageType: chatEntity.MessageTypeText,
		CreatedAt:   time.Now(),
		AttachmentJSON: map[string]interface{}{
			"type": "reference",
			"data": map[string]interface{}{
				"target_type": "for_sale",
				"target_id":   saleID.String(),
				"preview":     map[string]interface{}{"title": "PRIVATE_TITLE", "imageUrl": "private-image"},
			},
		},
	}

	payload := buildChatRoomLastMessagePayload(msg)
	attachment := payload["attachment_json"].(map[string]interface{})
	data := attachment["data"].(map[string]interface{})
	assert.Equal(t, "for_sale", data["target_type"])
	assert.Equal(t, saleID.String(), data["target_id"])
	assert.NotContains(t, data, "preview")
}

func TestBuildChatRoomLastMessagePayload_TombstoneSuppressesMedia(t *testing.T) {
	now := time.Now()
	msg := &chatEntity.ChatMessage{
		ID:          uuid.New(),
		RoomID:      uuid.New(),
		SenderID:    uuid.New(),
		MessageType: chatEntity.MessageTypeText,
		CreatedAt:   now,
		DeletedAt:   &now,
		HasMedia:    true,
	}

	payload := buildChatRoomLastMessagePayload(msg)

	assert.Equal(t, true, payload["is_hidden"])
	assert.NotContains(t, payload, "has_media")
	assert.NotContains(t, payload, "body")
}

// I-04: the realtime room summary must carry the SAME canonical peer card as
// the REST room-list item. Identity/lifecycle cannot disappear on the WS path.
func TestBuildChatRoomCreatedOutboxPayload_CarriesCanonicalOtherUserCard(t *testing.T) {
	viewerID := uuid.New()
	peerID := uuid.New()
	room := &chatEntity.ChatRoom{
		ID:           uuid.New(),
		RoomType:     chatEntity.RoomTypeDirect,
		ParticipantA: viewerID,
		ParticipantB: peerID,
	}
	avatar := "https://cdn.example/avatar.png"
	card := ChatParticipantCardFromRow(peerID, "alice", &avatar, "active", false)

	payload := buildChatRoomCreatedOutboxPayload(room, viewerID, viewerID, &card)

	assert.Equal(t, peerID.String(), payload["other_user_id"])
	assert.Equal(t, card, payload["other_user"])

	// The JSON shape the mobile DTO consumes carries username/avatar/lifecycle.
	assert.Equal(t, "alice", card.Username)
	assert.NotNil(t, card.AvatarURL)
	assert.Equal(t, avatar, *card.AvatarURL)
	assert.NotNil(t, card.Lifecycle)
	assert.Equal(t, "active", *card.Lifecycle)

	// The JSON wire shape the mobile DTO consumes.
	raw, err := json.Marshal(payload["other_user"])
	assert.NoError(t, err)
	assert.JSONEq(t, `{
		"id": "`+peerID.String()+`",
		"username": "alice",
		"avatar_url": "https://cdn.example/avatar.png",
		"lifecycle": "active",
		"is_kyc_verified": false
	}`, string(raw))
}

// A degraded hydration (no card) must still emit the UUID identity, never a
// fabricated name or lifecycle.
func TestBuildChatRoomUpdatedOutboxPayload_OmitsUnavailableCardWithoutGuessing(t *testing.T) {
	viewerID := uuid.New()
	peerID := uuid.New()
	room := &chatEntity.ChatRoom{
		ID:           uuid.New(),
		RoomType:     chatEntity.RoomTypeDirect,
		ParticipantA: viewerID,
		ParticipantB: peerID,
	}

	payload := buildChatRoomUpdatedOutboxPayload(room, viewerID, viewerID, nil, 0, true, nil)

	assert.Equal(t, peerID.String(), payload["other_user_id"])
	assert.NotContains(t, payload, "other_user")
}
