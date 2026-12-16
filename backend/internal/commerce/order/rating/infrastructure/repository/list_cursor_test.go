package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// R-07 TIE-BREAKER FIX — composite opaque cursor codec.
//
// The golden cursor below is the CROSS-LANGUAGE contract with the mobile
// client: for created_at = 2026-07-01T10:30:00.123456Z and rating id
// 550e8400-e29b-41d4-a716-446655440000, BOTH encoders must produce
// exactly this string (Go FormatListCursor and the Dart notifier encoder).

const goldenCursor = "MTc4MjkwMTgwMDEyMzQ1NjAwMHw1NTBlODQwMC1lMjliLTQxZDQtYTcxNi00NDY2NTU0NDAwMDA"

func TestListCursor_RoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 7, 1, 10, 30, 0, 123456000, time.UTC)
	id := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")

	encoded := FormatListCursor(createdAt, id)
	if encoded != goldenCursor {
		t.Fatalf("FormatListCursor golden mismatch:\n got %s\nwant %s", encoded, goldenCursor)
	}

	parsed, err := ParseListCursor(encoded)
	if err != nil {
		t.Fatalf("ParseListCursor: %v", err)
	}
	if !parsed.CreatedAt.Equal(createdAt) {
		t.Errorf("CreatedAt = %v, want %v", parsed.CreatedAt, createdAt)
	}
	if parsed.ID != id {
		t.Errorf("ID = %v, want %v", parsed.ID, id)
	}
	// Microsecond precision preserved (ns % 1000 == 0).
	if parsed.CreatedAt.UnixNano()%1000 != 0 {
		t.Errorf("cursor timestamp lost microsecond alignment: %d", parsed.CreatedAt.UnixNano())
	}
}

func TestListCursor_EmptyMeansFirstPage(t *testing.T) {
	cursor, err := ParseListCursor("")
	if err != nil {
		t.Fatalf("empty cursor must not error: %v", err)
	}
	if cursor != nil {
		t.Fatalf("empty cursor must decode to nil, got %v", cursor)
	}
}

func TestListCursor_MalformedRejected(t *testing.T) {
	cases := []string{
		"not-base64!!",
		"Zm9v",              // "foo" — no separator
		"MTc4|missing-uuid", // valid ns, invalid uuid half (also not valid b64url payload shape)
		"cGFyc2Vk",          // base64("par|ed")? decodes to something without valid parts — see below
		"-100",              // junk payload
		"MTAtfA",            // "10|" — missing id part
		"MTAwMHw",           // "100|" trailing — missing id
	}
	for _, raw := range cases {
		if cursor, err := ParseListCursor(raw); err == nil {
			t.Errorf("ParseListCursor(%q) must fail, got %v", raw, cursor)
		}
	}

	// Negative / zero nanoseconds are rejected even with a valid uuid half.
	zeroNS := FormatListCursor(time.Unix(0, 0).UTC(), uuid.New())
	// FormatListCursor(0) encodes "0|uuid" — ns must be positive on parse.
	if _, err := ParseListCursor(zeroNS); err == nil {
		// time.Unix(0,0) formats as "0|..." → ParseInt ok but ns<=0 → error.
		t.Error("zero-nanosecond cursor must be rejected")
	}
}
