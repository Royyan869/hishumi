package application

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// Avatar contract: admin order surfaces emit browser-ready URLs through
// mediaresolve. Empty or unresolvable references omit the field — a raw
// storage key is never leaked.

func TestResolveAvatarStrict_BrowserReadyContract(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	if got := resolveAvatarStrict(""); got != nil {
		t.Fatalf("empty avatar must omit field, got %q", *got)
	}
	if got := resolveAvatarStrict("   "); got != nil {
		t.Fatalf("whitespace avatar must omit field, got %q", *got)
	}

	got := resolveAvatarStrict("images/avatars/buyer-1/1699999999999.jpg")
	if got == nil {
		t.Fatal("valid storage key must resolve to a URL")
	}
	if *got != "https://cdn.example.test/images/avatars/buyer-1/1699999999999.jpg" {
		t.Fatalf("storage key must resolve through CDN, got %q", *got)
	}

	external := "https://external.example.com/pic.png"
	if got := resolveAvatarStrict(external); got == nil || *got != external {
		t.Fatalf("absolute external URL must pass through unchanged, got %v", got)
	}

	if got := resolveAvatarStrict("images/../../secret"); got != nil {
		t.Fatalf("traversal reference must omit field, got %q", *got)
	}
	if got := resolveAvatarStrict("/absolute/path.jpg"); got != nil {
		t.Fatalf("leading-slash reference must omit field, got %q", *got)
	}
}

func TestResolveAvatarStrict_NeverLeaksRawKey(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})
	raw := "images/avatars/seller-9/1699999999999.png"
	got := resolveAvatarStrict(raw)
	if got == nil {
		t.Fatal("expected resolved URL")
	}
	if *got == raw {
		t.Fatalf("raw storage key leaked to wire: %q", *got)
	}
	if !strings.HasPrefix(*got, "https://") {
		t.Fatalf("resolved avatar must be browser-ready absolute URL, got %q", *got)
	}
}

// Negative proof: the legacy seller_avatar_url alias no longer exists on the
// admin order list surface (the admin frontend has no consumer for it).
func TestAdminOrderSummary_HasNoLegacyAvatarAlias(t *testing.T) {
	s := AdminOrderSummary{}
	wire, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(wire), "seller_avatar_url") {
		t.Fatalf("legacy seller_avatar_url alias must not exist on admin orders: %s", wire)
	}
	if strings.Contains(string(wire), "photo_url") {
		t.Fatalf("photo_url is not canonical and must not appear on admin orders: %s", wire)
	}
}
