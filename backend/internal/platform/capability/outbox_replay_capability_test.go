package capability

import "testing"

// TestCapGovernanceOutboxReplay_IsDedicatedCanonicalCapability pins the Step 7F
// authorization boundary: outbox replay is its own capability, registered in
// the one canonical universe, and is not the push-replay or dashboard grants.
func TestCapGovernanceOutboxReplay_IsDedicatedCanonicalCapability(t *testing.T) {
	if !IsValid(CapGovernanceOutboxReplay.String()) {
		t.Fatalf("%s must be a valid canonical capability", CapGovernanceOutboxReplay)
	}
	if CapGovernanceOutboxReplay == CapGovernanceNotificationReplay {
		t.Fatal("outbox replay must not reuse the push replay capability")
	}
	if CapGovernanceOutboxReplay == CapGovernanceDashboardView {
		t.Fatal("outbox replay must not be granted by dashboard visibility")
	}

	found := false
	for _, c := range AllCapabilities() {
		if c == CapGovernanceOutboxReplay {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("outbox replay capability is missing from AllCapabilities")
	}

	if Category(CapGovernanceOutboxReplay) != "Governance" {
		t.Fatalf("category = %q, want Governance", Category(CapGovernanceOutboxReplay))
	}
}
