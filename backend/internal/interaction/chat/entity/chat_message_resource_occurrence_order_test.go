package entity

import (
	"testing"

	"github.com/google/uuid"
)

// An ORDER context attachment is a first-class chat resource occurrence:
// direct commerce insert is allowed, and the typed source column round-trips
// identity. This locks the extension the chat send path depends on.
func TestOrderResourceOccurrenceIdentity(t *testing.T) {
	if !ResourceOccurrenceResourceTypeOrder.IsValid() {
		t.Fatal("order must be a valid occurrence resource type")
	}
	if !ResourceOccurrenceResourceTypeOrder.CanDirectCommerceInsert() {
		t.Fatal("order must be permitted for direct_commerce_insert_chat")
	}

	messageID := uuid.New()
	orderID := uuid.New()
	occurrence := NewChatMessageResourceOccurrence(
		messageID,
		ResourceOccurrenceOperationDirectCommerceInsertChat,
		ResourceOccurrenceResourceTypeOrder,
		orderID,
		nil,
	)

	if occurrence.OrderSourceID == nil || *occurrence.OrderSourceID != orderID {
		t.Fatalf("order source id = %v, want %s", occurrence.OrderSourceID, orderID)
	}
	if occurrence.ResourceType() != ResourceOccurrenceResourceTypeOrder {
		t.Fatalf("resource type = %q, want order", occurrence.ResourceType())
	}
	if occurrence.SourceID() != orderID {
		t.Fatalf("source id = %s, want %s", occurrence.SourceID(), orderID)
	}
	// Exactly one typed source: the other source columns stay nil.
	if occurrence.ProfileSourceID != nil || occurrence.PostSourceID != nil ||
		occurrence.ForSaleSourceID != nil || occurrence.AuctionSourceID != nil {
		t.Fatal("order occurrence must not populate another source column")
	}
}
