package http

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/admin/repository"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// Avatar contract: admin Users list/detail (which also serve the Admins
// pages) emit the canonical `avatar_url` — browser-ready through
// mediaresolve. `photo_url` is not canonical and must never appear.

func TestUserSummaryFromRepo_AvatarURLResolved(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	raw := "images/avatars/u1/1699999999999.jpg"
	u := repository.UserSummary{
		ID:            uuid.New(),
		Email:         "a@example.com",
		Username:      strPtr("yayan"),
		AvatarURL:     &raw,
		AccountStatus: "active",
	}
	got := userSummaryFromRepo(u)
	if got.AvatarURL == nil || *got.AvatarURL != "https://cdn.example.test/images/avatars/u1/1699999999999.jpg" {
		t.Fatalf("list avatar must resolve through CDN, got %v", got.AvatarURL)
	}

	// Empty reference -> omitted.
	u.AvatarURL = strPtr("  ")
	if got := userSummaryFromRepo(u); got.AvatarURL != nil {
		t.Fatalf("empty list avatar must omit field, got %q", *got.AvatarURL)
	}

	// Unresolvable reference -> omitted, never a raw key.
	u.AvatarURL = strPtr("images/../../secret")
	if got := userSummaryFromRepo(u); got.AvatarURL != nil {
		t.Fatalf("unresolvable list avatar must omit field, got %q", *got.AvatarURL)
	}
}

func TestUserDetailsFromRepo_AvatarURLResolved(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	raw := "images/avatars/u2/1699999999999.png"
	u := repository.UserDetails{
		ID:            uuid.New(),
		Email:         "b@example.com",
		Username:      strPtr("rina"),
		AvatarURL:     &raw,
		AccountStatus: "active",
	}
	got := userDetailsFromRepo(u, nil)
	if got.AvatarURL == nil || *got.AvatarURL != "https://cdn.example.test/images/avatars/u2/1699999999999.png" {
		t.Fatalf("detail avatar must resolve through CDN, got %v", got.AvatarURL)
	}

	wire, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(wire), `"avatar_url":"https://cdn.example.test/images/avatars/u2/1699999999999.png"`) {
		t.Fatalf("wire must carry canonical avatar_url: %s", wire)
	}
	if strings.Contains(string(wire), "photo_url") {
		t.Fatalf("photo_url is not canonical and must not appear: %s", wire)
	}
}

// Privacy matrix (Phase 2D.3D.1B): avatar is emitted only for active
// accounts. Suspended, banned, and unknown statuses omit the field while
// username and other identity fields keep their previous behavior.
// Deleted rows never reach the mappers (repository filters deleted_at).
func TestUserSummaryFromRepo_AvatarRedactedByAccountStatus(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})
	raw := "images/avatars/u1/1699999999999.jpg"

	for _, tc := range []struct {
		name   string
		status string
		role   string
		want   bool // true = avatar emitted
	}{
		{name: "active user emits avatar", status: "active", want: true},
		{name: "active admin emits avatar (role filter does not bypass)", status: "active", role: "admin", want: true},
		{name: "suspended redacted", status: "suspended", want: false},
		{name: "banned redacted", status: "banned", want: false},
		{name: "unknown status fails closed", status: "", want: false},
		{name: "unknown status fails closed (garbage)", status: "frozen", want: false},
		{name: "suspended admin redacted (role does not bypass)", status: "suspended", role: "admin", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := repository.UserSummary{
				ID:            uuid.New(),
				Email:         "a@example.com",
				Username:      strPtr("yayan"),
				AvatarURL:     &raw,
				AccountStatus: tc.status,
				Role:          tc.role,
			}
			got := userSummaryFromRepo(u)
			if tc.want && got.AvatarURL == nil {
				t.Fatalf("status %q must emit avatar", tc.status)
			}
			if !tc.want && got.AvatarURL != nil {
				t.Fatalf("status %q must redact avatar, got %q", tc.status, *got.AvatarURL)
			}
			// Non-avatar identity is untouched by redaction.
			if got.Username == nil || *got.Username != "yayan" {
				t.Fatalf("username must keep previous behavior, got %v", got.Username)
			}
			if got.AccountStatus != tc.status {
				t.Fatalf("account_status must keep previous behavior, got %q", got.AccountStatus)
			}
		})
	}
}

// Detail redaction mirrors list redaction (list/detail consistency).
func TestUserDetailsFromRepo_AvatarRedactedByAccountStatus(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})
	raw := "images/avatars/u2/1699999999999.png"

	for _, tc := range []struct {
		name   string
		status string
		want   bool
	}{
		{name: "active emits", status: "active", want: true},
		{name: "suspended redacted", status: "suspended", want: false},
		{name: "banned redacted", status: "banned", want: false},
		{name: "unknown fails closed", status: "", want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := repository.UserDetails{
				ID:            uuid.New(),
				Email:         "b@example.com",
				Username:      strPtr("rina"),
				AvatarURL:     &raw,
				AccountStatus: tc.status,
			}
			got := userDetailsFromRepo(u, nil)
			if tc.want && got.AvatarURL == nil {
				t.Fatalf("status %q must emit avatar", tc.status)
			}
			if !tc.want && got.AvatarURL != nil {
				t.Fatalf("status %q must redact avatar, got %q", tc.status, *got.AvatarURL)
			}
			if got.Username == nil || *got.Username != "rina" {
				t.Fatalf("username must keep previous behavior, got %v", got.Username)
			}
		})
	}
}

func strPtr(s string) *string { return &s }
