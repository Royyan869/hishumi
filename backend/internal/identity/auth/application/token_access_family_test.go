package application_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth/application"
)

func TestAccessToken_CarriesSessionAndFamilyIdentity(t *testing.T) {
	svc := newTestTokenService(t)
	userID := uuid.New()
	pair, err := svc.GenerateTokenPair(userID, []string{"user"}, nil)
	if err != nil {
		t.Fatalf("GenerateTokenPair: %v", err)
	}

	claims, err := svc.ValidateAccessToken(pair.AccessToken)
	if err != nil {
		t.Fatalf("ValidateAccessToken: %v", err)
	}
	if claims.ID != pair.RefreshJTI.String() {
		t.Fatalf("access session id = %q, want %q", claims.ID, pair.RefreshJTI)
	}
	if claims.FamilyID != pair.FamilyID.String() {
		t.Fatalf("access family id = %q, want %q", claims.FamilyID, pair.FamilyID)
	}
	if claims.TokenUse != application.TokenUseAccess {
		t.Fatalf("token_use = %q, want %q", claims.TokenUse, application.TokenUseAccess)
	}
}
