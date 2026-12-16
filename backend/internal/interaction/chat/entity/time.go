package entity

import "time"

// CanonicalTime normalizes a timestamp to the precision PostgreSQL
// `timestamp with time zone` actually stores: microseconds, UTC.
//
// ONE precision for every chat value that crosses a boundary:
//   - persisted message.created_at
//   - chat.room.updated payload timestamps
//   - read_state.last_read_at in REST responses and read events
//   - the WebSocket consumer's staleness comparison
//
// Without this, an in-memory Go `time.Now()` carries nanoseconds while the
// database keeps microseconds. A read event (read back from the database)
// would look older than the message event for the same message, and the
// client would discard it as stale.
func CanonicalTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Microsecond)
}
