package application

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	subscriptionEntity "github.com/hishumi/backend/internal/commerce/subscription/entity"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
)

// The self session snapshot (GET /users/me) carries seller store identity ONLY
// when the user is a Seller (activated). Store data saved before activation is
// DATA, not identity: it must never surface on the session snapshot, otherwise
// a never-paid user would look like an active Seller.
func TestSelfSnapshotStoreIdentityGatedOnActivation(t *testing.T) {
	// NEGATIVE: profile saved, never paid → store identity must be suppressed.
	svc, userID := newSellerStateFixtureProfileService(nil)
	state, err := svc.getSellerState(context.Background(), &fakeTx{}, userID, true)
	if err != nil {
		t.Fatalf("getSellerState: %v", err)
	}
	selfDTO := svc.entityToUserDTO(
		&userEntity.User{ID: userID, AccountStatus: "active"},
		[]string{"user"},
		state,
	)
	if selfDTO.StoreName != nil {
		t.Fatalf("never-paid self snapshot must not expose store name, got %v", *selfDTO.StoreName)
	}
	raw, err := json.Marshal(selfDTO)
	if err != nil {
		t.Fatalf("marshal self snapshot: %v", err)
	}
	if strings.Contains(string(raw), `"store_name"`) {
		t.Fatalf("never-paid self snapshot wire must not carry store_name: %s", raw)
	}

	// POSITIVE: activated (active subscription) → store identity present.
	svcActive, userIDActive := newSellerStateFixtureProfileService(
		&subscriptionEntity.SellerSubscription{Status: subscriptionEntity.StatusActive},
	)
	stateActive, err := svcActive.getSellerState(context.Background(), &fakeTx{}, userIDActive, true)
	if err != nil {
		t.Fatalf("getSellerState: %v", err)
	}
	selfDTOActive := svcActive.entityToUserDTO(
		&userEntity.User{ID: userIDActive, AccountStatus: "active"},
		[]string{"user"},
		stateActive,
	)
	if selfDTOActive.StoreName == nil || *selfDTOActive.StoreName != "Fresh Store" {
		t.Fatalf("activated self snapshot store name = %v, want Fresh Store", selfDTOActive.StoreName)
	}
	rawActive, err := json.Marshal(selfDTOActive)
	if err != nil {
		t.Fatalf("marshal self snapshot: %v", err)
	}
	if !strings.Contains(string(rawActive), `"store_name":"Fresh Store"`) {
		t.Fatalf("activated self snapshot wire lacks store_name: %s", rawActive)
	}
}
