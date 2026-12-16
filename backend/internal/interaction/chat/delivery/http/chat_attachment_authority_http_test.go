package http

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// F6 — attachment authority at the HTTP write boundary.
//
// A product/object reference has exactly ONE write contract: the canonical
// resource_occurrence IDENTITY. The legacy attachment_json.reference snapshot
// is read-only history; accepting it again would let a client supply arbitrary
// product facts.

func _legacyReferenceSendBody(targetID uuid.UUID) string {
	return `{
		"message_type": "text",
		"body": "",
		"idempotency_key": "f6-key",
		"attachment_json": {
			"type": "reference",
			"data": {
				"target_type": "for_sale",
				"target_id": "` + targetID.String() + `",
				"preview": {
					"title": "CLIENT SUPPLIED PRODUCT TITLE",
					"imageUrl": "https://example.invalid/fake.jpg",
					"isAvailable": true,
					"isSold": false,
					"isClosed": false,
					"isDeleted": false
				}
			}
		}
	}`
}

func TestSendMessage_RejectsLegacyReferenceAttachment(t *testing.T) {
	h := &Handler{log: zap.NewNop()}
	c, w := makeChatTestContext(
		http.MethodPost,
		"/",
		_legacyReferenceSendBody(uuid.New()),
		uuid.New(),
		gin.Params{{Key: "room_id", Value: uuid.New().String()}},
	)

	h.SendMessage(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusBadRequest, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "resource_occurrence") {
		t.Fatalf("body must name the canonical write contract; got %s", w.Body.String())
	}
}

func TestSendDirectMessage_RejectsLegacyReferenceAttachment(t *testing.T) {
	h := &Handler{log: zap.NewNop()}
	c, w := makeChatTestContext(
		http.MethodPost,
		"/",
		_legacyReferenceSendBody(uuid.New()),
		uuid.New(),
		gin.Params{{Key: "user_id", Value: uuid.New().String()}},
	)

	h.SendDirectMessage(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, http.StatusBadRequest, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "resource_occurrence") {
		t.Fatalf("body must name the canonical write contract; got %s", w.Body.String())
	}
}

func TestBindSendMessageRequest_AcceptsCanonicalOccurrenceIdentity(t *testing.T) {
	h := &Handler{log: zap.NewNop()}
	// The product belongs to another seller; Chat receives only its identity.
	forSaleID := uuid.New()
	body := `{
		"message_type": "text",
		"body": "",
		"idempotency_key": "f6-key",
		"resource_occurrence": {
			"operation": "direct_commerce_insert_chat",
			"resource_type": "for_sale",
			"resource_id": "` + forSaleID.String() + `"
		}
	}`
	c, w := makeChatTestContext(http.MethodPost, "/", body, uuid.New(), nil)

	_, _, _, occurrence, ok := h.bindSendMessageRequest(c)

	if !ok {
		t.Fatalf("canonical identity must be accepted; status=%d body=%s", w.Code, w.Body.String())
	}
	if occurrence == nil {
		t.Fatal("occurrence identity must be preserved")
	}
	if occurrence.ResourceID != forSaleID {
		t.Fatalf("resource id = %s, want %s", occurrence.ResourceID, forSaleID)
	}
	if occurrence.ResourceType != "for_sale" {
		t.Fatalf("resource type = %s, want for_sale", occurrence.ResourceType)
	}
}

func TestBindSendMessageRequest_StillAcceptsNonReferenceAttachment(t *testing.T) {
	h := &Handler{log: zap.NewNop()}
	body := `{
		"message_type": "text",
		"body": "",
		"idempotency_key": "f6-key",
		"attachment_json": {
			"type": "location",
			"data": {"latitude": -6.2, "longitude": 106.8}
		}
	}`
	c, w := makeChatTestContext(http.MethodPost, "/", body, uuid.New(), nil)

	_, _, _, _, ok := h.bindSendMessageRequest(c)

	if !ok {
		t.Fatalf("non-reference attachment must remain accepted; status=%d body=%s", w.Code, w.Body.String())
	}
}
