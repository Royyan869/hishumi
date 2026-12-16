package http

import (
	"testing"
)

// Privacy invariant: unknown/empty status fails closed (nil avatar); only
// active + not deleted can emit a browser-ready URL.
func TestResolveTicketAvatar_FailClosedAndActivePassThrough(t *testing.T) {
	const browserURL = "https://cdn.example.com/o.jpg"

	if got := resolveTicketAvatar(browserURL, "active", false); got == nil || *got == "" {
		t.Fatalf("active+not-deleted must emit avatar URL, got %+v", got)
	}
	for name, tc := range map[string]struct {
		raw, status string
		deleted     bool
	}{
		"unknown empty status": {browserURL, "", false},
		"suspended":            {browserURL, "suspended", false},
		"banned":               {browserURL, "banned", false},
		"deleted":              {browserURL, "active", true},
		"empty raw":            {"", "active", false},
		"whitespace raw":       {"   ", "active", false},
	} {
		if got := resolveTicketAvatar(tc.raw, tc.status, tc.deleted); got != nil {
			t.Fatalf("%s: expected nil avatar, got %q", name, *got)
		}
	}
}
