package seller

import "testing"

func TestSellerAuthorityVerdict_MarketEntry(t *testing.T) {
	tests := []struct {
		name                  string
		accountActive         bool
		hasSellerProfile      bool
		hasActiveSubscription bool
		want                  bool
	}{
		{"active account with profile and in-window subscription grants authority", true, true, true, true},
		{"subscription without a saved profile grants nothing", true, false, true, false},
		{"expired or missing subscription grants nothing", true, true, false, false},
		{"profile without subscription grants nothing", true, true, false, false},
		{"suspended/banned/inactive account grants nothing despite profile and subscription", false, true, true, false},
		{"inactive account without profile grants nothing", false, false, true, false},
		{"nothing grants nothing", false, false, false, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SellerAuthorityVerdict(
				ActionMarketEntry,
				tc.accountActive,
				tc.hasSellerProfile,
				tc.hasActiveSubscription,
			)
			if got != tc.want {
				t.Fatalf("SellerAuthorityVerdict(market_entry, %v, %v, %v) = %v, want %v",
					tc.accountActive, tc.hasSellerProfile, tc.hasActiveSubscription, got, tc.want)
			}
		})
	}
}

func TestSellerAuthorityVerdict_ActiveAuctionContinuation(t *testing.T) {
	// Active auction bids continue after subscription expiry and do not take
	// Commerce Restriction as an input; account security/profile still apply.
	tests := []struct {
		name                  string
		accountActive         bool
		hasSellerProfile      bool
		hasActiveSubscription bool
		want                  bool
	}{
		{"expired subscription with active account and profile continues", true, true, false, true},
		{"active subscription with active account and profile continues", true, true, true, true},
		{"suspended or banned account is denied", false, true, true, false},
		{"missing seller profile is denied", true, false, true, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SellerAuthorityVerdict(
				ActionActiveAuctionContinuation,
				tc.accountActive,
				tc.hasSellerProfile,
				tc.hasActiveSubscription,
			)
			if got != tc.want {
				t.Fatalf("SellerAuthorityVerdict(active_auction_continuation, %v, %v, %v) = %v, want %v",
					tc.accountActive, tc.hasSellerProfile, tc.hasActiveSubscription, got, tc.want)
			}
		})
	}
}

func TestSellerAuthorityVerdict_TransactionObligation(t *testing.T) {
	if !SellerAuthorityVerdict(ActionTransactionObligation, false, false, false) {
		t.Fatal("existing transaction obligation must not depend on seller market authority")
	}
}

func TestSellerAuthorityVerdict_UnknownActionFailsClosed(t *testing.T) {
	if SellerAuthorityVerdict(AuthorityAction("unknown"), true, true, true) {
		t.Fatal("unknown authority action must fail closed")
	}
}

func TestEvaluateSellerAuthority_ReasonMatrix(t *testing.T) {
	cases := []struct {
		name         string
		action       AuthorityAction
		status       string
		deleted      bool
		profile      bool
		subscription bool
		wantAllowed  bool
		wantReason   DenyReason
	}{
		{"market entry allows active+profile+subscription", ActionMarketEntry, "active", false, true, true, true, ReasonNone},
		{"deleted account", ActionMarketEntry, "active", true, true, true, false, ReasonSellerRemoved},
		{"suspended account", ActionMarketEntry, "suspended", false, true, true, false, ReasonAccountInactive},
		{"missing profile", ActionMarketEntry, "active", false, false, true, false, ReasonSellerProfileMissing},
		{"expired subscription", ActionMarketEntry, "active", false, true, false, false, ReasonSubscriptionInactive},
		{"continuation ignores subscription", ActionActiveAuctionContinuation, "active", false, true, false, true, ReasonNone},
		{"continuation requires account", ActionActiveAuctionContinuation, "banned", false, true, true, false, ReasonAccountInactive},
		{"continuation requires profile", ActionActiveAuctionContinuation, "active", false, false, true, false, ReasonSellerProfileMissing},
		{"obligation bypasses seller authority facts", ActionTransactionObligation, "banned", true, false, false, true, ReasonNone},
		{"unknown action fails closed", AuthorityAction("unknown"), "active", false, true, true, false, ReasonUnknownAction},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := EvaluateSellerAuthority(tc.action, tc.status, tc.deleted, tc.profile, tc.subscription)
			if got.Allowed != tc.wantAllowed || got.Reason != tc.wantReason {
				t.Fatalf("EvaluateSellerAuthority = (%v, %q), want (%v, %q)",
					got.Allowed, got.Reason, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}
