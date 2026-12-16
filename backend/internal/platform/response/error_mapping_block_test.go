package response

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	commerceShared "github.com/hishumi/backend/internal/commerce/shared"
)

// TestMapErrorToResponse_BlockedByRelationship is the block-convergence
// regression: the shared bilateral-block denial maps to the stable 403
// TRANSACTION_BLOCKED contract (same code/message as the order and bid
// handler mappings), never the generic 500, and the message carries no
// identities or direction.
func TestMapErrorToResponse_BlockedByRelationship(t *testing.T) {
	err := &commerceShared.BlockedByRelationshipError{ActorID: uuid.New(), CounterpartyID: uuid.New()}

	mapping := MapErrorToResponse(err)
	if mapping.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", mapping.StatusCode)
	}
	if mapping.Code != commerceShared.RelationshipBlockDenialCode {
		t.Fatalf("code = %q, want %q", mapping.Code, commerceShared.RelationshipBlockDenialCode)
	}
	if mapping.Message != commerceShared.RelationshipBlockDenialMessage {
		t.Fatalf("message = %q, want %q", mapping.Message, commerceShared.RelationshipBlockDenialMessage)
	}
	if mapping.Code == "INTERNAL_SERVER_ERROR" {
		t.Fatal("block denial must not fall through to the generic 500")
	}
}

// The denial Error string itself must be free of identities and direction so
// it is safe even if ever surfaced in a log-derived client message.
func TestBlockedByRelationshipError_ContainsNoIdentities(t *testing.T) {
	actorID := uuid.New()
	counterpartyID := uuid.New()
	err := &commerceShared.BlockedByRelationshipError{ActorID: actorID, CounterpartyID: counterpartyID}
	msg := err.Error()
	for _, id := range []string{actorID.String(), counterpartyID.String()} {
		if len(id) > 0 && containsStr(msg, id) {
			t.Fatalf("Error string leaks identity %q: %q", id, msg)
		}
	}
}

func containsStr(haystack, needle string) bool {
	if len(needle) == 0 {
		return false
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
