package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	sellerEntity "github.com/hishumi/backend/internal/commerce/seller/entity"
	subscriptionEntity "github.com/hishumi/backend/internal/commerce/subscription/entity"
	userEntity "github.com/hishumi/backend/internal/identity/user/domain/entity"
)

// newSellerStateFixtureProfileService builds a user-profile service for a user
// that HAS saved a seller profile (store DATA). `sub` models whether the user
// has ever activated: nil means NO seller_subscriptions row exists (never paid).
//
// Seller identity is defined by ACTIVATION, not by the saved store profile, so
// a profile-only user (sub == nil) is NOT a seller.
func newSellerStateFixtureProfileService(
	sub *subscriptionEntity.SellerSubscription,
) (*UserProfileService, uuid.UUID) {
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	userID := uuid.New()

	sellerProfile := &sellerEntity.SellerProfile{
		ID:        uuid.New(),
		UserID:    userID,
		StoreName: "Fresh Store",
		Tier:      sellerEntity.TierBasic,
		CreatedAt: now,
		UpdatedAt: now,
	}

	svc := NewUserProfileService(
		&profileMediaUserRepo{
			myProfile: &userEntity.MyProfileResponse{
				User: &userEntity.User{
					ID:            userID,
					Email:         strPtr("fresheller@example.com"),
					AccountStatus: "active",
					CreatedAt:     now,
					UpdatedAt:     now,
				},
				Profile: &userEntity.UserProfile{
					ID:       uuid.New(),
					UserID:   userID,
					Username: strPtr("fresheller"),
				},
				Roles: []string{"user"},
			},
		},
		&profileMediaSellerRepo{profile: sellerProfile},
		&profileMediaSubRepo{sub: sub},
		nil,
		&fakeFirebase{},
		&fakeDB{},
	)

	return svc, userID
}

// TestGetSellerState_SavedStoreDataIsNotSellerIdentity is the core invariant at
// the authority level: saving a seller profile (store name/photo) WITHOUT a
// successful activation payment does NOT make the user a Seller. The reported
// state must be IsSeller=false, subscription 'none', and NO market authority —
// and must never be 'expired' (never-paid is not a renewal case).
func TestGetSellerState_SavedStoreDataIsNotSellerIdentity(t *testing.T) {
	svc, userID := newSellerStateFixtureProfileService(nil)

	state, err := svc.getSellerState(context.Background(), &fakeTx{}, userID, true)
	if err != nil {
		t.Fatalf("getSellerState returned error: %v", err)
	}

	if state.IsSeller {
		t.Fatal("saved store data without activation must NOT make the user a Seller")
	}
	if state.SubscriptionStatus == nil {
		t.Fatal("subscription status must be reported (got nil/omitted)")
	}
	if got := *state.SubscriptionStatus; got != "none" {
		t.Fatalf("subscription status = %q, want %q", got, "none")
	}
	if state.HasActiveSubscription {
		t.Fatal("never-paid user must not report an active subscription")
	}
	if state.HasMarketAuthority {
		t.Fatal("never-paid user must not have market authority")
	}
	// Negative proof: the reported state must never be the ENDED state.
	if *state.SubscriptionStatus == "expired" {
		t.Fatal("never-paid user must never be reported as expired")
	}
}

// TestGetSellerState_SubscriptionAxesStaySeparate pins the axes: identity
// derives from the seller_subscriptions row, while market authority is the ONE
// canonical verdict (account active AND profile exists AND in-window active
// subscription) shared with route enforcement. The saved store profile (data)
// is independent of identity but REQUIRED for market authority.
func TestGetSellerState_SubscriptionAxesStaySeparate(t *testing.T) {
	tests := []struct {
		name          string
		sub           *subscriptionEntity.SellerSubscription
		wantStatus    string
		wantIsSeller  bool
		wantAuthority bool
	}{
		{
			name:          "active interval grants identity and authority",
			sub:           &subscriptionEntity.SellerSubscription{Status: subscriptionEntity.StatusActive},
			wantStatus:    "active",
			wantIsSeller:  true,
			wantAuthority: true,
		},
		{
			name:          "ended subscription keeps identity without authority",
			sub:           &subscriptionEntity.SellerSubscription{Status: subscriptionEntity.StatusExpired},
			wantStatus:    "expired",
			wantIsSeller:  true,
			wantAuthority: false,
		},
		{
			name:          "never subscribed is not a seller and has no authority",
			sub:           nil,
			wantStatus:    "none",
			wantIsSeller:  false,
			wantAuthority: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc, userID := newSellerStateFixtureProfileService(tc.sub)

			state, err := svc.getSellerState(context.Background(), &fakeTx{}, userID, true)
			if err != nil {
				t.Fatalf("getSellerState returned error: %v", err)
			}

			if state.SubscriptionStatus == nil {
				t.Fatal("subscription status must be reported, got nil/omitted")
			}
			if got := *state.SubscriptionStatus; got != tc.wantStatus {
				t.Fatalf("subscription status = %q, want %q", got, tc.wantStatus)
			}
			if state.IsSeller != tc.wantIsSeller {
				t.Fatalf("IsSeller = %v, want %v", state.IsSeller, tc.wantIsSeller)
			}
			if state.HasMarketAuthority != tc.wantAuthority {
				t.Fatalf("HasMarketAuthority = %v, want %v", state.HasMarketAuthority, tc.wantAuthority)
			}
		})
	}
}

// TestGetSellerState_CanonicalVerdictConvergence pins the Owner decision: the
// /users/me snapshot reports EXACTLY the canonical market predicate (account
// active AND profile exists AND in-window active subscription) — the same
// verdict RequireSellerMiddleware enforces. Identity (IsSeller) stays
// activation-based and is unaffected by the profile/account gates.
//
// The "active but outside valid interval" row is modeled by an active-status
// row that the in-window read (latest) does not return while the most-recent
// read does — the repo SQL owns the window filter; the service owns the AND.
func TestGetSellerState_CanonicalVerdictConvergence(t *testing.T) {
	now := time.Date(2026, 9, 15, 10, 0, 0, 0, time.UTC)
	activeSub := &subscriptionEntity.SellerSubscription{Status: subscriptionEntity.StatusActive}
	expiredSub := &subscriptionEntity.SellerSubscription{Status: subscriptionEntity.StatusExpired}

	tests := []struct {
		name              string
		hasProfile        bool
		accountActive     bool
		mostRecent        *subscriptionEntity.SellerSubscription
		latest            *subscriptionEntity.SellerSubscription
		useLatestOverride bool
		wantStatus        string
		wantIsSeller      bool
		wantAuthority     bool
	}{
		{
			name:          "active account with profile and in-window subscription grants authority",
			hasProfile:    true,
			accountActive: true,
			mostRecent:    activeSub,
			wantStatus:    "active",
			wantIsSeller:  true,
			wantAuthority: true,
		},
		{
			name:          "subscription without a saved profile grants no authority but keeps identity",
			hasProfile:    false,
			accountActive: true,
			mostRecent:    activeSub,
			wantStatus:    "active",
			wantIsSeller:  true,
			wantAuthority: false,
		},
		{
			name:          "expired subscription keeps identity without authority",
			hasProfile:    true,
			accountActive: true,
			mostRecent:    expiredSub,
			wantStatus:    "expired",
			wantIsSeller:  true,
			wantAuthority: false,
		},
		{
			name:          "never subscribed is not a seller and has no authority",
			hasProfile:    true,
			accountActive: true,
			mostRecent:    nil,
			wantStatus:    "none",
			wantIsSeller:  false,
			wantAuthority: false,
		},
		{
			name:          "inactive account with profile and subscription grants no authority but keeps identity",
			hasProfile:    true,
			accountActive: false,
			mostRecent:    activeSub,
			wantStatus:    "active",
			wantIsSeller:  true,
			wantAuthority: false,
		},
		{
			name:              "active-status row outside its valid interval grants no authority",
			hasProfile:        true,
			accountActive:     true,
			mostRecent:        activeSub,
			latest:            nil,
			useLatestOverride: true,
			wantStatus:        "active",
			wantIsSeller:      true,
			wantAuthority:     false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			userID := uuid.New()
			var profile *sellerEntity.SellerProfile
			if tc.hasProfile {
				profile = &sellerEntity.SellerProfile{
					ID:        uuid.New(),
					UserID:    userID,
					StoreName: "Fresh Store",
					Tier:      sellerEntity.TierBasic,
					CreatedAt: now,
					UpdatedAt: now,
				}
			}
			svc := NewUserProfileService(
				&profileMediaUserRepo{},
				&profileMediaSellerRepo{profile: profile},
				&profileMediaSubRepo{
					sub:               tc.mostRecent,
					latestOverride:    tc.latest,
					useLatestOverride: tc.useLatestOverride,
				},
				nil,
				&fakeFirebase{},
				&fakeDB{},
			)

			state, err := svc.getSellerState(context.Background(), &fakeTx{}, userID, tc.accountActive)
			if err != nil {
				t.Fatalf("getSellerState returned error: %v", err)
			}

			if state.SubscriptionStatus == nil {
				t.Fatal("subscription status must be reported, got nil/omitted")
			}
			if got := *state.SubscriptionStatus; got != tc.wantStatus {
				t.Fatalf("subscription status = %q, want %q", got, tc.wantStatus)
			}
			if state.IsSeller != tc.wantIsSeller {
				t.Fatalf("IsSeller = %v, want %v", state.IsSeller, tc.wantIsSeller)
			}
			if state.HasMarketAuthority != tc.wantAuthority {
				t.Fatalf("HasMarketAuthority = %v, want %v", state.HasMarketAuthority, tc.wantAuthority)
			}
		})
	}
}
