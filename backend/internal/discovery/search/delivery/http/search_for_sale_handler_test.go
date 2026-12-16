package http

// Canonical For Sale search handler unit tests: the opaque wire cursor
// contract ("<score>|<RFC3339Nano created_at>|<uuid>") and its fail-fast
// parsing.

import (
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestParseForSaleSearchCursor_ValidRoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 11, 5, 10, 30, 0, 123456000, time.UTC)
	id := uuid.New()
	raw := strconv.FormatFloat(2.5, 'g', -1, 64) + "|" + createdAt.Format(time.RFC3339Nano) + "|" + id.String()

	cursor, err := parseForSaleSearchCursor(raw)
	if err != nil {
		t.Fatalf("parseForSaleSearchCursor(%q) error: %v", raw, err)
	}
	if cursor.Score != 2.5 {
		t.Errorf("Score = %v; want 2.5", cursor.Score)
	}
	if !cursor.CreatedAt.Equal(createdAt) {
		t.Errorf("CreatedAt = %v; want %v", cursor.CreatedAt, createdAt)
	}
	if cursor.ID != id {
		t.Errorf("ID = %v; want %v", cursor.ID, id)
	}
}

func TestParseForSaleSearchCursor_Malformed(t *testing.T) {
	invalid := []string{
		"",
		"not-a-cursor",
		"2026-11-05T10:30:00Z", // missing parts
		"2.5|" + time.Now().Format(time.RFC3339Nano),                                     // missing |id
		time.Now().Format(time.RFC3339Nano) + "|" + uuid.New().String(),                  // legacy 2-part: cannot resume score order
		"not-a-score|" + time.Now().Format(time.RFC3339Nano) + "|" + uuid.New().String(), // bad score
		"1.0|not-a-time|" + uuid.New().String(),                                          // bad timestamp
		"1.0|" + time.Now().Format(time.RFC3339Nano) + "|not-a-uuid",                     // bad uuid
	}
	for _, raw := range invalid {
		if _, err := parseForSaleSearchCursor(raw); err == nil {
			t.Errorf("parseForSaleSearchCursor(%q) = nil error; want error", raw)
		}
	}
}
