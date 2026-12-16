package entity

import "testing"

// TestIsReversibleReason pins the canonical temporary/permanent classification
// used by the F5 no-operable-target finalization sweep.
func TestIsReversibleReason(t *testing.T) {
	reversible := []string{
		"seller_inactive",
		"seller_profile_missing",
		"for_sale_hidden",
		"for_sale_moderated",
	}
	for _, reason := range reversible {
		if !IsReversibleReason(reason) {
			t.Errorf("IsReversibleReason(%q) = false, want true (temporary condition)", reason)
		}
	}

	permanent := []string{
		"seller_removed",
		"seller_account_inactive",
		"seller_not_found",
		"for_sale_sold",
		"for_sale_not_found",
		"for_sale_unavailable",
		"for_sale_expired",
		"auction_ended",
		"auction_cancelled",
		"auction_not_found",
		"auction_unavailable",
		"user_removed",
		"user_account_inactive",
		"user_not_found",
		"unknown_reason",
	}
	for _, reason := range permanent {
		if IsReversibleReason(reason) {
			t.Errorf("IsReversibleReason(%q) = true, want false (permanent condition)", reason)
		}
	}
}
