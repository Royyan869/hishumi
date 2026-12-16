package entity

import "testing"

func TestPauseReason_Vocabulary(t *testing.T) {
	for _, reason := range []PauseReason{
		PauseSellerRequested,
		PauseTargetIneligible,
	} {
		if !reason.IsValid() {
			t.Fatalf("%q must be a valid pause reason", reason)
		}
		if reason.String() != string(reason) {
			t.Fatalf("String() must preserve %q", reason)
		}
	}

	for _, reason := range []PauseReason{
		"",
		"ADMIN_PAUSED",
		"OTHER",
	} {
		if reason.IsValid() {
			t.Fatalf("%q must not be a valid pause reason", reason)
		}
	}
}
