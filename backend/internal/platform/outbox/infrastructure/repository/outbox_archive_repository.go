package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// ArchivedEvent is the canonical archived outbox envelope.
type ArchivedEvent struct {
	ID             uuid.UUID
	EventType      string
	EventVersion   int
	Producer       string
	AggregateType  string
	AggregateID    uuid.UUID
	OccurredAt     time.Time
	Payload        []byte
	IdempotencyKey string
	CorrelationID  string
	CausationID    string
	Status         EventStatus
	RetryCount     int
	NextAttemptAt  *time.Time
	LastError      *string
	DeadLetterAt   *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	ProcessedAt    *time.Time
	ArchivedAt     time.Time
}

// OutboxArchiveRepository archives only succeeded events older than retention.
type OutboxArchiveRepository struct {
	db *db.DB
}

// NewOutboxArchiveRepository creates a new OutboxArchiveRepository instance.
func NewOutboxArchiveRepository(database *db.DB) *OutboxArchiveRepository {
	return &OutboxArchiveRepository{db: database}
}

// ArchiveBatch atomically moves old succeeded rows from outbox to
// outbox_archive in a single transaction, preserving the complete envelope.
func (r *OutboxArchiveRepository) ArchiveBatch(
	ctx context.Context,
	tx db.Tx,
	retentionDays int,
	batchSize int,
) (int, error) {
	if retentionDays < 0 {
		return 0, fmt.Errorf("retention days must be non-negative")
	}
	if batchSize <= 0 {
		return 0, nil
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	now := time.Now().UTC()

	query := `
		WITH locked_events AS (
			SELECT id
			FROM outbox
			WHERE status = $1
			  AND created_at < $2
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $3
		),
		deleted_events AS (
			DELETE FROM outbox
			WHERE id IN (SELECT id FROM locked_events)
			RETURNING
				id, event_type, event_version, producer, aggregate_type, aggregate_id,
				occurred_at, payload, idempotency_key, correlation_id, causation_id,
				status, retry_count, next_attempt_at, last_error, dead_letter_at,
				created_at, updated_at, processed_at
		)
		INSERT INTO outbox_archive (
			id, event_type, event_version, producer, aggregate_type, aggregate_id,
			occurred_at, payload, idempotency_key, correlation_id, causation_id,
			status, retry_count, next_attempt_at, last_error, dead_letter_at,
			created_at, updated_at, processed_at, archived_at
		)
		SELECT
			id, event_type, event_version, producer, aggregate_type, aggregate_id,
			occurred_at, payload, idempotency_key, correlation_id, causation_id,
			status, retry_count, next_attempt_at, last_error, dead_letter_at,
			created_at, updated_at, processed_at, $4
		FROM deleted_events
		RETURNING id
	`

	rows, err := tx.Query(ctx, query, StatusSucceeded, cutoff, batchSize, now)
	if err != nil {
		return 0, fmt.Errorf("failed to execute archival query: %w", err)
	}
	defer rows.Close()

	ids, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (uuid.UUID, error) {
		var id uuid.UUID
		if err := row.Scan(&id); err != nil {
			return uuid.Nil, err
		}
		return id, nil
	})
	if err != nil {
		return 0, fmt.Errorf("failed to scan archived IDs: %w", err)
	}
	return len(ids), nil
}

// CountSucceededOlderThan counts succeeded events older than retention.
func (r *OutboxArchiveRepository) CountSucceededOlderThan(
	ctx context.Context,
	database *db.DB,
	retentionDays int,
) (int, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays)
	var count int
	if err := database.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox WHERE status = $1 AND created_at < $2
	`, StatusSucceeded, cutoff).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count succeeded events: %w", err)
	}
	return count, nil
}

// CountArchived counts total archived events.
func (r *OutboxArchiveRepository) CountArchived(
	ctx context.Context,
	database *db.DB,
) (int, error) {
	var count int
	if err := database.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox_archive`).Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count archived events: %w", err)
	}
	return count, nil
}
