package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCanonicalTimeUsesDatabaseMicrosecondPrecision(t *testing.T) {
	raw := time.Date(2026, 11, 3, 10, 0, 0, 123456789, time.UTC)
	got := CanonicalTime(raw)

	if got.Nanosecond()%1000 != 0 {
		t.Fatalf("CanonicalTime(%v).Nanosecond()=%d; want microsecond precision", raw, got.Nanosecond())
	}
	if got.Nanosecond() != 123456000 {
		t.Fatalf("CanonicalTime(%v)=%v; want nanosecond component 123456000", raw, got)
	}
	if got.Location() != time.UTC {
		t.Fatalf("CanonicalTime location=%v; want UTC", got.Location())
	}
}

func TestNewChatMessageUsesCanonicalPrecision(t *testing.T) {
	msg := NewTextMessage(uuid.Nil, uuid.Nil, "hello", "idem")
	if msg.CreatedAt.Nanosecond()%1000 != 0 {
		t.Fatalf("message created_at=%v must match database microsecond precision", msg.CreatedAt)
	}
}
