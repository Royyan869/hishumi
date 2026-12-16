package http

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
)

// F6 — historical REST/WS read compatibility. A persisted
// attachment_json.reference still carries the canonical identity; the read path
// must feed that identity to the SAME projection resolver and must never read
// the client-supplied preview fields.

func _legacyRefMessage(messageID uuid.UUID, targetType, targetID string) *chatEntity.ChatMessage {
	return &chatEntity.ChatMessage{
		ID: messageID,
		AttachmentJSON: map[string]interface{}{
			"type": "reference",
			"data": map[string]interface{}{
				"target_type": targetType,
				"target_id":   targetID,
				// Poisoned snapshot fields: the adapter must ignore all of them.
				"preview": map[string]interface{}{
					"title":       "CLIENT SUPPLIED TITLE",
					"imageUrl":    "https://example.invalid/fake.jpg",
					"isAvailable": true,
					"isSold":      false,
					"isClosed":    false,
					"isDeleted":   false,
				},
			},
		},
	}
}

func TestLegacyForSaleReferenceAttachment_SanitizesPreview(t *testing.T) {
	attachment := _legacyRefMessage(uuid.New(), "for_sale", uuid.NewString()).AttachmentJSON
	got := chatEntity.SanitizeForSaleReferenceAttachment(attachment)
	data, ok := got["data"].(map[string]interface{})
	if !ok {
		t.Fatalf("sanitized data = %T, want object", got["data"])
	}
	if data["target_type"] != "for_sale" || data["target_id"] == nil {
		t.Fatalf("identity not preserved: %#v", data)
	}
	if _, ok := data["preview"]; ok {
		t.Fatalf("legacy preview leaked: %#v", data)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || json.Valid(raw) == false {
		t.Fatalf("sanitized attachment is invalid JSON: %s", raw)
	}
	if string(raw) == string(mustMarshalAttachment(t, attachment)) {
		t.Fatal("attachment was not sanitized")
	}
}

func mustMarshalAttachment(t *testing.T, value map[string]interface{}) []byte {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLegacyReferenceOccurrence_DerivesIdentityOnly(t *testing.T) {
	tests := []struct {
		name       string
		targetType string
		want       chatEntity.ResourceOccurrenceResourceType
		wantNil    bool
	}{
		{name: "for sale", targetType: "for_sale", want: chatEntity.ResourceOccurrenceResourceTypeForSale},
		{name: "auction", targetType: "auction", want: chatEntity.ResourceOccurrenceResourceTypeAuction},
		{name: "post", targetType: "post", want: chatEntity.ResourceOccurrenceResourceTypePost},
		{name: "profile", targetType: "profile", want: chatEntity.ResourceOccurrenceResourceTypeProfile},
		{name: "legacy request has no canonical projection", targetType: "request", wantNil: true},
		{name: "unknown type", targetType: "mystery", wantNil: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			messageID := uuid.New()
			targetID := uuid.New()
			occ := legacyReferenceOccurrence(_legacyRefMessage(messageID, tc.targetType, targetID.String()))

			if tc.wantNil {
				if occ != nil {
					t.Fatalf("occurrence = %+v, want nil", occ)
				}
				return
			}
			if occ == nil {
				t.Fatal("occurrence = nil, want identity")
			}
			if occ.MessageID != messageID {
				t.Fatalf("message id = %s, want %s", occ.MessageID, messageID)
			}
			if occ.ResourceType() != tc.want {
				t.Fatalf("resource type = %s, want %s", occ.ResourceType(), tc.want)
			}
			if occ.SourceID() != targetID {
				t.Fatalf("source id = %s, want %s", occ.SourceID(), targetID)
			}
			if occ.FallbackSnapshot != nil {
				t.Fatalf("fallback snapshot must not carry client data; got %s", occ.FallbackSnapshot)
			}
		})
	}
}

func TestLegacyForSaleAttachment_DerivesIdentityOnly(t *testing.T) {
	messageID, saleID := uuid.New(), uuid.New()
	msg := &chatEntity.ChatMessage{
		ID: messageID,
		AttachmentJSON: map[string]interface{}{
			"type": "for_sale",
			"data": map[string]interface{}{
				"for_sale_id": saleID.String(),
				"title":       "PRIVATE_TITLE",
				"price":       123456,
			},
		},
	}
	occurrence := legacyReferenceOccurrence(msg)
	if occurrence == nil || occurrence.ResourceType() != chatEntity.ResourceOccurrenceResourceTypeForSale || occurrence.SourceID() != saleID {
		t.Fatalf("legacy For Sale occurrence = %#v, want identity %s", occurrence, saleID)
	}
	sanitized := chatEntity.SanitizeForSaleReferenceAttachment(msg.AttachmentJSON)
	if data := sanitized["data"].(map[string]interface{}); len(data) != 2 || data["target_id"] != saleID.String() || data["target_type"] != "for_sale" {
		t.Fatalf("legacy For Sale attachment must be reduced to identity: %#v", sanitized)
	}
}

func TestLegacyReferenceOccurrence_RejectsMalformedIdentity(t *testing.T) {
	msgID := uuid.New()
	cases := []*chatEntity.ChatMessage{
		nil,
		{ID: msgID},
		{ID: msgID, AttachmentJSON: map[string]interface{}{"type": "shipping_quote"}},
		{ID: msgID, AttachmentJSON: map[string]interface{}{"type": "reference"}},
		_legacyRefMessage(msgID, "for_sale", "not-a-uuid"),
		_legacyRefMessage(msgID, "for_sale", uuid.Nil.String()),
	}
	for i, msg := range cases {
		if occ := legacyReferenceOccurrence(msg); occ != nil {
			t.Fatalf("case %d: occurrence = %+v, want nil", i, occ)
		}
	}
}

func TestMergeLegacyReferenceOccurrences_CanonicalOccurrenceWins(t *testing.T) {
	canonicalMessageID := uuid.New()
	canonicalSaleID := uuid.New()
	legacySaleID := uuid.New()

	canonical := chatEntity.NewChatMessageResourceOccurrence(
		canonicalMessageID,
		chatEntity.ResourceOccurrenceOperationDirectCommerceInsertChat,
		chatEntity.ResourceOccurrenceResourceTypeForSale,
		canonicalSaleID,
		nil,
	)
	out := map[uuid.UUID]*chatEntity.ChatMessageResourceOccurrence{
		canonicalMessageID: canonical,
	}

	legacyMessageID := uuid.New()
	legacyAuctionID := uuid.New()
	requestMessageID := uuid.New()
	nonReferenceMessageID := uuid.New()

	messages := []*chatEntity.ChatMessage{
		_legacyRefMessage(canonicalMessageID, "for_sale", legacySaleID.String()),
		_legacyRefMessage(legacyMessageID, "auction", legacyAuctionID.String()),
		_legacyRefMessage(requestMessageID, "request", uuid.New().String()),
		{ID: nonReferenceMessageID, AttachmentJSON: map[string]interface{}{"type": "location"}},
	}

	mergeLegacyReferenceOccurrences(messages, out)

	if out[canonicalMessageID] != canonical {
		t.Fatal("canonical occurrence must win over a legacy reference")
	}
	if out[canonicalMessageID].SourceID() != canonicalSaleID {
		t.Fatalf("canonical source id changed to %s", out[canonicalMessageID].SourceID())
	}

	legacy := out[legacyMessageID]
	if legacy == nil {
		t.Fatal("historical auction reference must be projected by identity")
	}
	if legacy.ResourceType() != chatEntity.ResourceOccurrenceResourceTypeAuction {
		t.Fatalf("legacy type = %s, want auction", legacy.ResourceType())
	}
	if legacy.SourceID() != legacyAuctionID {
		t.Fatalf("legacy source id = %s, want %s", legacy.SourceID(), legacyAuctionID)
	}

	if _, ok := out[requestMessageID]; ok {
		t.Fatal("legacy request has no canonical projection contract and must not be invented")
	}
	if _, ok := out[nonReferenceMessageID]; ok {
		t.Fatal("non-reference attachments must not be treated as occurrences")
	}
}
