package application

import (
	"testing"

	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// Avatar contract: the /users/me self envelope emits the owner's personal
// avatar browser-ready through mediaresolve. Empty or unresolvable
// references omit the field — a raw storage key is never leaked.

func TestResolveSelfAvatar_BrowserReadyContract(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	if got := resolveSelfAvatar(nil); got != nil {
		t.Fatalf("nil avatar must omit field, got %q", *got)
	}
	empty := "   "
	if got := resolveSelfAvatar(&empty); got != nil {
		t.Fatalf("whitespace avatar must omit field, got %q", *got)
	}

	raw := "images/avatars/me/1699999999999.jpg"
	got := resolveSelfAvatar(&raw)
	if got == nil || *got != "https://cdn.example.test/images/avatars/me/1699999999999.jpg" {
		t.Fatalf("storage key must resolve through CDN, got %v", got)
	}

	external := "https://external.example.com/me.png"
	if got := resolveSelfAvatar(&external); got == nil || *got != external {
		t.Fatalf("absolute external URL must pass through unchanged, got %v", got)
	}

	bad := "images/../../secret"
	if got := resolveSelfAvatar(&bad); got != nil {
		t.Fatalf("traversal reference must omit field, got %q", *got)
	}
}
