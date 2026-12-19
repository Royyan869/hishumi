// Package application owns the operator-facing outbox recovery workflow.
package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

var (
	// ErrDeadLetterNotFound is returned when the requested event does not exist.
	ErrDeadLetterNotFound = errors.New("outbox dead-letter event not found")

	// ErrDeadLetterNotReplayable is returned when the event exists but is not
	// currently dead_letter (pending/processing/succeeded/failed).
	ErrDeadLetterNotReplayable = errors.New("outbox event is not dead_letter")
)

// DeadLetterEvent is the payload-free operator view of one terminal outbox row.
type DeadLetterEvent struct {
	ID             uuid.UUID
	AggregateType  string
	AggregateID    uuid.UUID
	EventType      string
	EventVersion   int
	Producer       string
	OccurredAt     time.Time
	Status         string
	RetryCount     int
	IdempotencyKey string
	LastError      string
	DeadLetterAt   *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// AdminReplayService is the ONE authority for manual dead-letter replay.
//
// Replay only resets the selected dead-letter row back to the canonical pending
// state. It never creates a new event, never changes the event ID, payload, or
// idempotency key, and never runs a handler from the HTTP request. The existing
// outbox worker claims the row again through its normal retry path.
type AdminReplayService struct {
	db     *db.DB
	outbox *outboxrepo.OutboxRepository
	audit  audit.Port
}

// NewAdminReplayService wires the outbox repository and admin audit authority.
func NewAdminReplayService(
	database *db.DB,
	outbox *outboxrepo.OutboxRepository,
	adminAuditLogger audit.Port,
) *AdminReplayService {
	return &AdminReplayService{
		db:     database,
		outbox: outbox,
		audit:  adminAuditLogger,
	}
}

// ListDeadLetters returns one page of terminal events plus the total count.
func (s *AdminReplayService) ListDeadLetters(
	ctx context.Context,
	page, pageSize int,
) ([]DeadLetterEvent, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	rows, total, err := s.outbox.ListDeadLetters(ctx, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]DeadLetterEvent, len(rows))
	for i, row := range rows {
		out[i] = DeadLetterEvent{
			ID:             row.ID,
			AggregateType:  row.AggregateType,
			AggregateID:    row.AggregateID,
			EventType:      row.EventType,
			EventVersion:   row.EventVersion,
			Producer:       row.Producer,
			OccurredAt:     row.OccurredAt,
			Status:         string(row.Status),
			RetryCount:     row.RetryCount,
			IdempotencyKey: row.IdempotencyKey,
			LastError:      row.LastError,
			DeadLetterAt:   row.DeadLetterAt,
			CreatedAt:      row.CreatedAt,
			UpdatedAt:      row.UpdatedAt,
		}
	}
	return out, total, nil
}

// ReplayDeadLetter atomically locks one event, verifies it is still
// dead_letter, resets it to pending, and writes the admin audit record in the
// SAME transaction.
//
// Concurrency:
//   - two concurrent replay requests serialize on the row lock; the first
//     transitions dead_letter -> pending, the second observes pending and
//     returns ErrDeadLetterNotReplayable;
//   - once the worker claims/succeeds the event, later replay requests also
//     observe the non-dead_letter status and are rejected.
//
// History: event ID, payload, idempotency key, last_error and dead_letter_at
// are preserved. Only status/retry_count/next_attempt_at/updated_at change.
func (s *AdminReplayService) ReplayDeadLetter(
	ctx context.Context,
	actorID uuid.UUID,
	eventID uuid.UUID,
) (*DeadLetterEvent, error) {
	var replayed *DeadLetterEvent

	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		event, err := s.outbox.GetEventForReplay(ctx, tx, eventID)
		if err != nil {
			if errors.Is(err, outboxrepo.ErrEventNotFound) {
				return ErrDeadLetterNotFound
			}
			return fmt.Errorf("failed to lock outbox event: %w", err)
		}
		if event.Status != outboxrepo.StatusDeadLetter {
			return ErrDeadLetterNotReplayable
		}

		if err := s.outbox.ReplayDeadLetter(ctx, tx, eventID); err != nil {
			if errors.Is(err, outboxrepo.ErrEventNotDeadLetter) {
				return ErrDeadLetterNotReplayable
			}
			return fmt.Errorf("failed to replay outbox event: %w", err)
		}

		replayTime := time.Now().UTC()
		entry := audit.AdminEntry(actorID,
			"admin_outbox_dead_letter_replayed", "outbox", eventID,
			map[string]interface{}{
				"event_type":      event.EventType,
				"idempotency_key": event.IdempotencyKey,
				"result":          "replayed",
				"replayed_at":     replayTime.Format(time.RFC3339Nano),
			},
		)
		entry.SourceDomain = "platform.outbox"
		entry.Reason = "operator dead-letter replay"
		if err := s.audit.RecordTx(ctx, tx, entry); err != nil {
			return fmt.Errorf("failed to write replay audit record: %w", err)
		}

		replayed = &DeadLetterEvent{
			ID:             event.ID,
			AggregateType:  event.AggregateType,
			AggregateID:    event.AggregateID,
			EventType:      event.EventType,
			EventVersion:   event.EventVersion,
			Producer:       event.Producer,
			OccurredAt:     event.OccurredAt,
			Status:         string(outboxrepo.StatusPending),
			RetryCount:     0,
			IdempotencyKey: event.IdempotencyKey,
			LastError:      event.LastError,
			DeadLetterAt:   event.DeadLetterAt,
			CreatedAt:      event.CreatedAt,
			UpdatedAt:      replayTime,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return replayed, nil
}
