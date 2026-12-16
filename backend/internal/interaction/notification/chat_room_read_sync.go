package notification

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
)

// ChatRoomReadSyncer completes the chat_message notifications of one room that
// are COVERED by the canonical chat read boundary. It is the implementation of
// the chat domain's ChatNotificationReadSyncer contract.
//
// BOUNDARY SEMANTICS (not room-level any more): a notification is completed
// only when the message it was produced for lies at or before
// `(readAt, readMessageID)`. A newer message — including one inserted
// concurrently with the read — keeps its notification unread. Chat and
// Notification keep their separate unread authorities; this sync only converges
// the notifications covered by ONE chat cursor.
type ChatRoomReadSyncer struct {
	Repo Repository

	// MutationEmitter emits the user-targeted notification.updated realtime
	// signal when this sync actually flips chat notifications to read.
	// Optional: nil (test harnesses / embeddings without realtime wiring)
	// keeps chat-only behavior.
	MutationEmitter *MutationRealtimeEmitter
}

// MarkChatRoomNotificationsRead completes the room's chat notifications for
// the recipient inside the caller's transaction. Idempotent: only unread
// matching rows are updated.
//
// REALTIME: if the sync actually changed the recipient's notification unread
// state, exactly ONE notification.updated event is emitted in the SAME
// transaction. A no-op sync emits nothing.
func (s *ChatRoomReadSyncer) MarkChatRoomNotificationsRead(
	ctx context.Context,
	tx db.Tx,
	recipientID, roomID uuid.UUID,
	readAt time.Time,
	readMessageID *uuid.UUID,
) error {
	unreadBefore, err := s.Repo.CountUnread(ctx, tx, recipientID)
	if err != nil {
		return fmt.Errorf("count unread before chat notification sync failed: %w", err)
	}

	if err := s.Repo.MarkChatNotificationsReadThrough(
		ctx,
		tx,
		recipientID,
		roomID,
		readAt,
		readMessageID,
	); err != nil {
		return err
	}

	unreadAfter, err := s.Repo.CountUnread(ctx, tx, recipientID)
	if err != nil {
		return fmt.Errorf("count unread after chat notification sync failed: %w", err)
	}
	if unreadBefore == unreadAfter {
		// No notification state change — no realtime event.
		return nil
	}

	if s.MutationEmitter == nil {
		return nil
	}
	return s.MutationEmitter.EmitStateUpdated(ctx, tx, recipientID)
}
