package application

// Profile-projection payload contract (Content surface).
//
// Pins the SAME seller-classification rules the chat resolver owns:
//   - is_seller derives from seller_subscriptions (activated at least once),
//     never from seller_profiles existence;
//   - store_name is published only for an activated seller (pre-payment
//     store data cannot leak as Seller identity);
//   - tier is emitted ONLY through publiccard.GatedSellerTier (flag + both
//     lifecycle axes + basic-tier gates) — never computed here.

import (
	"database/sql"
	"testing"
	"time"
)

func profileRow() profileTargetRow {
	return profileTargetRow{
		username:      "ani",
		accountStatus: "active",
		isLive:        true,
	}
}

func TestBuildProfileLivePayload_OrdinaryUser(t *testing.T) {
	p := buildProfileLivePayload(profileRow())

	if p.Username != "ani" {
		t.Fatalf("username = %q; want %q", p.Username, "ani")
	}
	if p.IsSeller {
		t.Fatal("ordinary user must not be classified as seller")
	}
	if p.StoreName != nil {
		t.Fatalf("store_name = %v; want nil", *p.StoreName)
	}
	if p.Tier != nil {
		t.Fatalf("tier = %v; want nil", *p.Tier)
	}
	if p.Lifecycle != "active" {
		t.Fatalf("lifecycle = %q; want %q", p.Lifecycle, "active")
	}
}

func TestBuildProfileLivePayload_StoreDataWithoutSubscriptionIsNotSeller(t *testing.T) {
	// A seller_profiles row with NO seller_subscriptions row (never paid)
	// must NOT become Seller identity and must NOT leak the store name.
	row := profileRow()
	store := "Never Paid Farm"
	tier := "pro"
	row.storeName = &store
	row.tier = tier

	p := buildProfileLivePayload(row)

	if p.IsSeller {
		t.Fatal("store data without subscription must not be Seller identity")
	}
	if p.StoreName != nil {
		t.Fatalf("store_name leaked without activation: %q", *p.StoreName)
	}
	if p.Tier != nil {
		t.Fatalf("tier leaked without activation: %v", *p.Tier)
	}
}

func TestBuildProfileLivePayload_ActivatedSellerPublishesStoreName(t *testing.T) {
	row := profileRow()
	store := "HiShumi Farm"
	row.storeName = &store
	row.isSeller = true
	row.subscriptionStatus = "active"

	p := buildProfileLivePayload(row)

	if !p.IsSeller {
		t.Fatal("activated seller must be classified as seller")
	}
	if p.StoreName == nil || *p.StoreName != "HiShumi Farm" {
		t.Fatalf("store_name = %v; want HiShumi Farm", p.StoreName)
	}
	// No seller_profiles.tier row (tier "") → gate returns nil (basic/absent).
	if p.Tier != nil {
		t.Fatalf("tier = %v; want nil for empty raw tier", *p.Tier)
	}
}

func TestBuildProfileLivePayload_TierFollowsGatedSellerTier(t *testing.T) {
	t.Setenv("ENABLE_PUBLIC_SELLER_TIER_PROFILE", "true")
	row := profileRow()
	store := "Tier Farm"
	tier := "pro"
	row.storeName = &store
	row.tier = tier
	row.isSeller = true
	row.subscriptionStatus = "active"

	p := buildProfileLivePayload(row)
	if p.Tier == nil || *p.Tier != "pro" {
		t.Fatalf("tier = %v; want pro (all gates pass)", p.Tier)
	}

	// Seller-trust axis degraded (expired subscription) → tier suppressed,
	// identity stays.
	row.subscriptionStatus = "expired"
	p = buildProfileLivePayload(row)
	if !p.IsSeller {
		t.Fatal("expired seller remains Seller identity for display")
	}
	if p.Tier != nil {
		t.Fatalf("tier = %v; want nil when trust axis degraded", *p.Tier)
	}

	// User-identity axis degraded → tier suppressed.
	row.subscriptionStatus = "active"
	row.accountStatus = "suspended"
	p = buildProfileLivePayload(row)
	if p.Tier != nil {
		t.Fatalf("tier = %v; want nil when user axis degraded", *p.Tier)
	}

	// Basic tier is never publicly shown.
	row.accountStatus = "active"
	row.tier = "basic"
	p = buildProfileLivePayload(row)
	if p.Tier != nil {
		t.Fatalf("tier = %v; want nil for basic tier", *p.Tier)
	}
}

func TestBuildProfileLivePayload_DeletedUserLifecycle(t *testing.T) {
	row := profileRow()
	row.accountStatus = "active"
	row.deletedAt = sql.NullTime{Time: time.Now(), Valid: true}

	p := buildProfileLivePayload(row)
	if p.Lifecycle != "removed" {
		t.Fatalf("lifecycle = %q; want removed", p.Lifecycle)
	}
}
