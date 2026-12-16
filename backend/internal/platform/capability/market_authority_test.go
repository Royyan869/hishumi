package capability

import "testing"

// TestCanonicalMarketAuthorityVerdict pins the ONE market-authority predicate:
// account active AND seller profile exists AND in-window active subscription.
// Every backend hasMarketAuthority producer must evaluate exactly this.
func TestCanonicalMarketAuthorityVerdict(t *testing.T) {
	tests := []struct {
		name                  string
		accountActive         bool
		hasSellerProfile      bool
		hasActiveSubscription bool
		want                  bool
	}{
		{
			name:                  "active account with profile and in-window subscription grants authority",
			accountActive:         true,
			hasSellerProfile:      true,
			hasActiveSubscription: true,
			want:                  true,
		},
		{
			name:                  "subscription without a saved profile grants nothing",
			accountActive:         true,
			hasSellerProfile:      false,
			hasActiveSubscription: true,
			want:                  false,
		},
		{
			name:                  "expired subscription grants nothing",
			accountActive:         true,
			hasSellerProfile:      true,
			hasActiveSubscription: false,
			want:                  false,
		},
		{
			name:                  "never subscribed grants nothing",
			accountActive:         true,
			hasSellerProfile:      true,
			hasActiveSubscription: false,
			want:                  false,
		},
		{
			name:                  "inactive account grants nothing despite profile and subscription",
			accountActive:         false,
			hasSellerProfile:      true,
			hasActiveSubscription: true,
			want:                  false,
		},
		{
			name:                  "inactive account without profile grants nothing",
			accountActive:         false,
			hasSellerProfile:      false,
			hasActiveSubscription: true,
			want:                  false,
		},
		{
			name:                  "nothing grants nothing",
			accountActive:         false,
			hasSellerProfile:      false,
			hasActiveSubscription: false,
			want:                  false,
		},
		{
			name:                  "profile alone grants nothing",
			accountActive:         true,
			hasSellerProfile:      true,
			hasActiveSubscription: false,
			want:                  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CanonicalMarketAuthorityVerdict(tc.accountActive, tc.hasSellerProfile, tc.hasActiveSubscription)
			if got != tc.want {
				t.Fatalf("CanonicalMarketAuthorityVerdict(%v, %v, %v) = %v, want %v",
					tc.accountActive, tc.hasSellerProfile, tc.hasActiveSubscription, got, tc.want)
			}
		})
	}
}
