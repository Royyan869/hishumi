package http

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// Avatar contract: admin order detail emits browser-ready URLs through
// mediaresolve. Empty or unresolvable references omit the field — a raw
// storage key is never leaked.

func TestResolveAdminAvatar_BrowserReadyContract(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	if got := resolveAdminAvatar(""); got != nil {
		t.Fatalf("empty avatar must omit field, got %q", *got)
	}

	got := resolveAdminAvatar("images/avatars/seller-1/1699999999999.jpg")
	if got == nil || *got != "https://cdn.example.test/images/avatars/seller-1/1699999999999.jpg" {
		t.Fatalf("storage key must resolve through CDN, got %v", got)
	}

	external := "https://external.example.com/pic.png"
	if got := resolveAdminAvatar(external); got == nil || *got != external {
		t.Fatalf("absolute external URL must pass through unchanged, got %v", got)
	}

	if got := resolveAdminAvatar("images/../../secret"); got != nil {
		t.Fatalf("traversal reference must omit field, got %q", *got)
	}
}

// Negative proof: the legacy seller_avatar_url alias no longer exists on the
// admin order detail surface.
func TestAdminOrderDetail_HasNoLegacyAvatarAlias(t *testing.T) {
	var d OrderDetailResponse
	wire, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(wire), "seller_avatar_url") {
		t.Fatalf("legacy seller_avatar_url alias must not exist on admin order detail: %s", wire)
	}
}
