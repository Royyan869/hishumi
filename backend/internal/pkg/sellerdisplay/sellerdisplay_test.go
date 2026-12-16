package sellerdisplay

import "testing"

func TestRedactInactiveRemovesPublicIdentityAndSellerTrust(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    string
		isDeleted bool
	}{
		{name: "unavailable", status: "suspended"},
		{name: "removed", status: "active", isDeleted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := redactInactive(Info{
				Username: "private_user", FarmName: "Private Farm",
				AvatarURL: "personal.jpg", StoreImageURL: "store.jpg",
				AccountStatus: tc.status, IsDeleted: tc.isDeleted,
				SubscriptionStatus: "active", Tier: "elite",
			})
			if got.Username != "" || got.FarmName != "" || got.AvatarURL != "" || got.StoreImageURL != "" || got.SubscriptionStatus != "" || got.Tier != "" {
				t.Fatalf("inactive public fields were not redacted: %+v", got)
			}
			if got.AccountStatus != tc.status || got.IsDeleted != tc.isDeleted {
				t.Fatalf("raw lifecycle truth must remain internal to projection: %+v", got)
			}
		})
	}
}

func TestRedactInactivePreservesActiveProjection(t *testing.T) {
	want := Info{
		Username: "public_user", FarmName: "Public Farm",
		AvatarURL: "personal.jpg", StoreImageURL: "store.jpg",
		AccountStatus: "active", SubscriptionStatus: "active", Tier: "pro",
	}
	if got := redactInactive(want); got != want {
		t.Fatalf("active projection changed: got %+v, want %+v", got, want)
	}
}
