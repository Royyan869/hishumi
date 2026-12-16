package entity

import (
	"time"

	"github.com/google/uuid"
)

// ChatReadState is the ONE read cursor for a (room, user) pair.
//
// BOUNDARY IDENTITY: (LastReadAt, LastReadMessageID) — the same total order
// the message thread already uses (`created_at DESC, id DESC`). The message id
// is NOT a clock: it is only the tie-break that makes two messages sharing one
// timestamp distinguishable. A message is read when
// `(created_at, id) <= (last_read_at, last_read_message_id)`.
//
// LastReadMessageID is NULL only for the empty-room server-time boundary. In
// that case the comparison degenerates to the conservative
// `created_at > last_read_at` (a message at the exact same microsecond stays
// unread), so ambiguity can never mark unseen content as read.
//
// STRICT RULES:
// - One read state per (room_id, user_id) pair
// - No unread_count column: unread is a projection over this cursor
// - cursor is monotonically non-decreasing (enforced atomically in SQL)
// - No financial state in this entity
type ChatReadState struct {
	RoomID            uuid.UUID
	UserID            uuid.UUID
	LastReadAt        time.Time
	LastReadMessageID *uuid.UUID
}

// NewChatReadState creates a read state at a specific boundary.
//
// The timestamp is normalized to the database precision at construction so a
// value that is later compared with a persisted message timestamp can never
// differ by sub-microsecond noise.
func NewChatReadState(roomID, userID uuid.UUID, lastReadAt time.Time, lastReadMessageID *uuid.UUID) *ChatReadState {
	return &ChatReadState{
		RoomID:            roomID,
		UserID:            userID,
		LastReadAt:        CanonicalTime(lastReadAt),
		LastReadMessageID: lastReadMessageID,
	}
}
