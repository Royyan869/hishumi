package publiccard

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// The canonical public KYC boolean must cross the public card boundary and
// remain identical on the nested seller user card (no separate seller rule).
func TestUserCard_KYCJSONAndSellerNesting(t *testing.T) {
	id := uuid.New()
	card := New(id, "alice", nil)
	card.IsKYCVerified = true

	raw, err := json.Marshal(card)
	if err != nil {
		t.Fatalf("marshal user card: %v", err)
	}
	if !strings.Contains(string(raw), `"is_kyc_verified":true`) {
		t.Fatalf("user card must expose is_kyc_verified=true: %s", raw)
	}

	seller := NewSellerCard(card, "Koi Farm")
	sellerRaw, err := json.Marshal(seller)
	if err != nil {
		t.Fatalf("marshal seller card: %v", err)
	}
	if !strings.Contains(string(sellerRaw), `"is_kyc_verified":true`) {
		t.Fatalf("nested seller user card must carry the same KYC boolean: %s", sellerRaw)
	}
}

// Missing rows / non-approved states are false by construction (the bool zero
// value). The wire field is always present, never omitted.
func TestUserCard_KYCDefaultsFalseOnWire(t *testing.T) {
	raw, err := json.Marshal(New(uuid.New(), "bob", nil))
	if err != nil {
		t.Fatalf("marshal user card: %v", err)
	}
	if !strings.Contains(string(raw), `"is_kyc_verified":false`) {
		t.Fatalf("default user card must emit is_kyc_verified=false: %s", raw)
	}
}
