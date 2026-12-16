package publiccard

// USERNAME CONTRACT — ZERO UUID-DERIVED PUBLIC USERNAME.
//
// public identity = user_profiles.username only. A blank username yields ""
// on every constructor; lifecycle/avatar/ID handling is independent of the
// username path and never invents display identity from internal IDs.
import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestUsernameContract_ValidUsernamePreserved(t *testing.T) {
	id := uuid.New()
	for _, name := range []string{"alice", "user_deadbeef", "@alice", "a"} {
		card := New(id, name, nil)
		if card.Username != name {
			t.Errorf("New(%q).Username = %q; want verbatim", name, card.Username)
		}
	}
}

func TestUsernameContract_BlankYieldsEmpty(t *testing.T) {
	id := uuid.New()
	for _, name := range []string{"", "   ", "\t\n "} {
		card := New(id, name, nil)
		if card.Username != "" {
			t.Errorf("New(%q).Username = %q; want empty (no synthetic)", name, card.Username)
		}
	}
}

func TestUsernameContract_ActiveEmptyKeepsLifecycle(t *testing.T) {
	id := uuid.New()
	// New leaves Lifecycle nil; NewWithLifecycle carries the coarsened
	// value through untouched. Neither rewrites lifecycle from username.
	plain := New(id, "", nil)
	if plain.Lifecycle != nil {
		t.Errorf("New empty username → Lifecycle = %v; want nil", plain.Lifecycle)
	}
	withLC := NewWithLifecycle(id, "", nil, "active")
	if withLC.Lifecycle == nil || *withLC.Lifecycle != "active" {
		t.Fatalf("NewWithLifecycle active + empty → Lifecycle = %v; want \"active\"", withLC.Lifecycle)
	}
	if withLC.Username != "" {
		t.Errorf("NewWithLifecycle active + empty → Username = %q; want empty", withLC.Username)
	}
}

func TestUsernameContract_DegradedKeepsValidUsername(t *testing.T) {
	id := uuid.New()
	for _, lc := range []string{"unavailable", "removed"} {
		card := NewWithLifecycle(id, "alice", nil, lc)
		if card.Username != "alice" {
			t.Errorf("lifecycle %q + valid username → Username = %q; want alice", lc, card.Username)
		}
		if card.Lifecycle == nil || *card.Lifecycle != lc {
			t.Errorf("lifecycle %q not preserved; got %v", lc, card.Lifecycle)
		}
	}
}

func TestUsernameContract_AnonymousCarriesNoUsername(t *testing.T) {
	id := uuid.New()
	card := Anonymous(id)
	if card.ID != id {
		t.Errorf("Anonymous ID = %v; want %v (internal id stays intact)", card.ID, id)
	}
	if card.Username != "" {
		t.Errorf("Anonymous Username = %q; want empty (no ID-derived username)", card.Username)
	}
	if card.Lifecycle != nil {
		t.Errorf("Anonymous Lifecycle = %v; want nil (no truth)", card.Lifecycle)
	}
}

func TestUsernameContract_UUIDNeverLeaksIntoUsername(t *testing.T) {
	// Negative proof: distinct UUIDs must not produce distinct usernames.
	for i := 0; i < 16; i++ {
		id := uuid.New()
		for _, username := range []string{
			New(id, "", nil).Username,
			New(id, "   ", nil).Username,
			NewWithLifecycle(id, "", nil, "active").Username,
			Anonymous(id).Username,
		} {
			if username != "" {
				t.Fatalf("UUID %v produced public username %q", id, username)
			}
			if strings.Contains(username, "user_") {
				t.Fatalf("synthetic prefix leaked for UUID %v: %q", id, username)
			}
		}
		hex := strings.ReplaceAll(id.String(), "-", "")[:8]
		if strings.Contains(New(id, "", nil).Username, hex) {
			t.Fatalf("UUID hex %q leaked into username for %v", hex, id)
		}
	}
}
