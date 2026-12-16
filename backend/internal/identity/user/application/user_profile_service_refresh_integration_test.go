//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	firebaseauth "firebase.google.com/go/v4/auth"
	"github.com/google/uuid"
	userApp "github.com/hishumi/backend/internal/identity/user/application"
	userRepoImpl "github.com/hishumi/backend/internal/identity/user/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type phoneRefreshFirebase struct {
	phone string
}

func (f *phoneRefreshFirebase) GetUser(_ context.Context, _ string) (*firebaseauth.UserRecord, error) {
	return &firebaseauth.UserRecord{UserInfo: &firebaseauth.UserInfo{PhoneNumber: f.phone}}, nil
}

// TestRefreshVerificationSnapshot_RealDB_PhoneIntegrity proves against the real
// users table that Firebase synchronization:
//   - never verifies a different stored number;
//   - never overwrites the stored number with Firebase's value;
//   - verifies the same number and preserves the stored representation;
//   - clears verification when Firebase has no phone.
func TestRefreshVerificationSnapshot_RealDB_PhoneIntegrity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	dbWrapper := db.NewFromPool(tdb.Pool())
	userRepo := userRepoImpl.NewUserRepository(dbWrapper)
	firebase := &phoneRefreshFirebase{phone: "+628222222222"}
	service := userApp.NewUserProfileService(userRepo, nil, nil, nil, firebase, dbWrapper)

	stored := "+628111111111"
	verifiedAt := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	userID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (
			id, firebase_uid, email, phone_number, phone_verified,
			phone_verified_at, account_status, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, true, $5, 'active', NOW(), NOW())
	`, userID, "phone-refresh-"+userID.String(), userID.String()+"@test.invalid", stored, verifiedAt)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}

	// 1. Firebase proves a DIFFERENT number: the stored number stays
	// unverified and is not overwritten.
	snap, err := service.RefreshVerificationSnapshot(ctx, userID, nil)
	if err != nil {
		t.Fatalf("refresh mismatch: %v", err)
	}
	if snap.PhoneVerified {
		t.Fatal("different Firebase phone must not verify the stored number")
	}
	if snap.PhoneVerifiedAt != nil {
		t.Fatal("different Firebase phone must clear phone_verified_at")
	}
	var phone *string
	var verified bool
	var at *time.Time
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT phone_number, phone_verified, phone_verified_at
		FROM users WHERE id = $1
	`, userID).Scan(&phone, &verified, &at); err != nil {
		t.Fatalf("query mismatch state: %v", err)
	}
	if phone == nil || *phone != stored {
		t.Fatalf("stored number must not be overwritten, got %v", phone)
	}
	if verified || at != nil {
		t.Fatalf("mismatch must persist false/nil, got verified=%v at=%v", verified, at)
	}

	// 2. Firebase proves the SAME number in another representation: verified,
	// timestamp set, stored representation preserved.
	firebase.phone = "+628111111111"
	snap, err = service.RefreshVerificationSnapshot(ctx, userID, nil)
	if err != nil {
		t.Fatalf("refresh match: %v", err)
	}
	if !snap.PhoneVerified || snap.PhoneVerifiedAt == nil {
		t.Fatalf("matching Firebase phone must verify, got %+v", snap)
	}
	if snap.PhoneNumber == nil || *snap.PhoneNumber != stored {
		t.Fatalf("matching refresh must preserve stored representation, got %v", snap.PhoneNumber)
	}

	// 3. Firebase has no phone: verification is cleared, stored number kept.
	firebase.phone = ""
	snap, err = service.RefreshVerificationSnapshot(ctx, userID, nil)
	if err != nil {
		t.Fatalf("refresh empty: %v", err)
	}
	if snap.PhoneVerified || snap.PhoneVerifiedAt != nil {
		t.Fatalf("empty Firebase phone must clear verification, got %+v", snap)
	}
	if err := tdb.Pool().QueryRow(ctx, `
		SELECT phone_number, phone_verified, phone_verified_at
		FROM users WHERE id = $1
	`, userID).Scan(&phone, &verified, &at); err != nil {
		t.Fatalf("query empty state: %v", err)
	}
	if phone == nil || *phone != stored {
		t.Fatalf("empty Firebase phone must preserve stored number, got %v", phone)
	}
	if verified || at != nil {
		t.Fatalf("empty Firebase phone must persist false/nil, got verified=%v at=%v", verified, at)
	}
}
