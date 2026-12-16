package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrEventNotFound is returned when an event is not found.
	ErrEventNotFound = errors.New("event not found")

	// ErrInvalidStatusTransition is returned when an invalid status transition is attempted.
	ErrInvalidStatusTransition = errors.New("invalid status transition")

	// ErrEventNotDeadLetter is returned when an operator attempts to replay an
	// event that is not in dead_letter status. The event may have already been
	// replayed, claimed by a worker, or succeeded.
	ErrEventNotDeadLetter = errors.New("outbox event is not dead_letter")
)

// EventStatus represents the possible states of an outbox event.
type EventStatus string

const (
	// StatusPending means the event is waiting to be processed.
	StatusPending EventStatus = "pending"
	// StatusProcessing means the event is currently being processed by a worker.
	StatusProcessing EventStatus = "processing"
	// StatusSucceeded means the event was successfully delivered.
	StatusSucceeded EventStatus = "succeeded"
	// StatusFailed means the event failed and will be retried.
	StatusFailed EventStatus = "failed"
	// StatusDeadLetter means the event exceeded max retries and will not be retried.
	StatusDeadLetter EventStatus = "dead_letter"
)

// Event represents an outbox event.
// This is a simple, focused entity without business logic dependencies.
type Event struct {
	ID            uuid.UUID
	AggregateType string
	AggregateID   uuid.UUID
	EventType     string
	Payload       []byte
	Status        EventStatus
	RetryCount    int
	NextAttemptAt time.Time // When this event is ready for retry
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// OutboxEventState is the operator-facing, payload-free view of one outbox
// event. It is used by the dead-letter listing and replay endpoints.
type OutboxEventState struct {
	ID             uuid.UUID
	AggregateType  string
	AggregateID    uuid.UUID
	EventType      string
	Status         EventStatus
	RetryCount     int
	IdempotencyKey string
	LastError      string
	DeadLetterAt   *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// OutboxRepository handles database operations for the outbox table.
//
// DESIGN PRINCIPLES:
// - No GORM dependency - uses pgx via pkg/db
// - FOR UPDATE SKIP LOCKED for concurrent worker safety
// - Idempotent operations
// - Atomic status transitions
// - No business logic (doesn't know about Payment, Order, etc.)
type OutboxRepository struct {
	db *db.DB
}

// NewOutboxRepository creates a new OutboxRepository instance.
func NewOutboxRepository(database *db.DB) *OutboxRepository {
	return &OutboxRepository{
		db: database,
	}
}

// InsertEvent creates a new outbox event within the provided transaction.
//
// IDEMPOTENCY:
//   - idempotency_key is deterministically generated as: "<eventType>.<entityID>"
//     Example: "offer.created.123e4567-e89b-12d3-a456-426614174000"
//   - Duplicate inserts are silently ignored at the SQL layer via
//     ON CONFLICT (idempotency_key) DO NOTHING. This is REQUIRED so that a
//     duplicate does not raise a 23505 unique violation, which would otherwise
//     abort the surrounding PostgreSQL transaction (subsequent statements would
//     fail with 25P02 "current transaction is aborted").
//   - The Go-side isUniqueViolation check is kept as a defensive fallback only.
//
// This should be called within the same transaction as the domain state change
// to guarantee atomicity.
func (r *OutboxRepository) InsertEvent(
	ctx context.Context,
	tx db.Tx,
	eventType string,
	entityID uuid.UUID,
	payload []byte,
) error {
	// Deterministic idempotency key: eventType.entityID
	idempotencyKey := fmt.Sprintf("%s.%s", eventType, entityID.String())
	return r.insertEventKeyed(ctx, tx, eventType, entityID, payload, idempotencyKey)
}

// InsertEventWithSuffix creates an outbox event whose idempotency key carries
// a domain suffix: "<eventType>.<entityID>.<suffix>".
//
// REQUIRED for event types that legitimately REPEAT on one aggregate.
// negotiation.message_sent fires on every counter of the same session — with
// the bare per-session key, ON CONFLICT (idempotency_key) DO NOTHING silently
// swallowed every counter after the first: the session and price history
// advanced while chat never received the proposal (runtime proof, 2026-09-30:
// history row seq3 exists, no outbox row, no chat message).
func (r *OutboxRepository) InsertEventWithSuffix(
	ctx context.Context,
	tx db.Tx,
	eventType string,
	entityID uuid.UUID,
	payload []byte,
	suffix string,
) error {
	idempotencyKey := fmt.Sprintf("%s.%s.%s", eventType, entityID.String(), suffix)
	return r.insertEventKeyed(ctx, tx, eventType, entityID, payload, idempotencyKey)
}

// insertEventKeyed is the single INSERT path for both entry points above.
func (r *OutboxRepository) insertEventKeyed(
	ctx context.Context,
	tx db.Tx,
	eventType string,
	entityID uuid.UUID,
	payload []byte,
	idempotencyKey string,
) error {
	now := time.Now()
	id := uuid.New()

	// Extract aggregate type from event type (e.g., "offer.created" -> "offer")
	aggregateType := eventType
	if dotIdx := strings.Index(eventType, "."); dotIdx > 0 {
		aggregateType = eventType[:dotIdx]
	}

	// ON CONFLICT (idempotency_key) DO NOTHING ensures duplicate inserts are
	// ignored at the SQL level instead of raising a 23505 unique violation that
	// would abort the surrounding transaction.
	query := `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, payload,
			status, retry_count, next_attempt_at, created_at, updated_at, idempotency_key
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (idempotency_key) DO NOTHING
	`

	_, err := tx.Exec(ctx, query,
		id, aggregateType, entityID, eventType, payload,
		StatusPending, 0, now, now, now, idempotencyKey,
	)

	// Defensive fallback: ON CONFLICT should already swallow duplicates, but if
	// the constraint definition ever changes (e.g. a partial index that doesn't
	// match the inferred conflict target), still treat 23505 as a no-op.
	if err != nil && isUniqueViolation(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to insert outbox event: %w", err)
	}

	return nil
}

// InsertTx inserts an outbox event with an explicit idempotency key.
//
// This is a convenience method for workers that need to emit events
// with a specific idempotency key pattern. The payload must be JSON-serializable.
//
// The idempotency key follows the format: "<eventType>.<idempotencyKey>"
//
// IDEMPOTENCY: duplicate inserts are silently ignored at the SQL layer via
// ON CONFLICT (idempotency_key) DO NOTHING so a duplicate does not abort the
// surrounding transaction. The Go-side isUniqueViolation check is kept as a
// defensive fallback only.
func (r *OutboxRepository) InsertTx(
	ctx context.Context,
	tx db.Tx,
	eventType string,
	payload any,
	idempotencyKey string,
) error {
	// Marshal payload to JSON
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	// Create deterministic idempotency key: "<eventType>.<idempotencyKey>"
	fullIdempotencyKey := fmt.Sprintf("%s.%s", eventType, idempotencyKey)

	// Use a nil UUID as entity ID since we're using custom idempotency key
	// The actual entity relationship is carried in the payload
	entityID := uuid.Nil

	now := time.Now()
	id := uuid.New()

	// Extract aggregate type from event type (e.g., "seller.subscription.expired" -> "seller.subscription")
	aggregateType := eventType
	if dotIdx := strings.LastIndex(eventType, "."); dotIdx > 0 {
		aggregateType = eventType[:dotIdx]
	}

	// ON CONFLICT (idempotency_key) DO NOTHING ensures duplicate inserts are
	// ignored at the SQL level instead of raising a 23505 unique violation that
	// would abort the surrounding transaction.
	query := `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, payload,
			status, retry_count, next_attempt_at, created_at, updated_at, idempotency_key
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (idempotency_key) DO NOTHING
	`

	_, err = tx.Exec(ctx, query,
		id, aggregateType, entityID, eventType, payloadBytes,
		StatusPending, 0, now, now, now, fullIdempotencyKey,
	)

	// Defensive fallback: ON CONFLICT should already swallow duplicates.
	if err != nil && isUniqueViolation(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("failed to insert outbox event: %w", err)
	}

	return nil
}

// EventOwnershipScope restricts which outbox event types a consumer may claim.
//
// OWNERSHIP INVARIANT — ONE OUTBOX CONSUMER LIFECYCLE:
// every claimable event type is claimed by the canonical outbox consumer. The
// scope exists so a claim is always explicit:
//
//   - All: claim every event type (the canonical single consumer).
//   - Include: claim ONLY these event types.
//   - Exclude: claim every type EXCEPT these.
//
// Exactly one of All / Include / Exclude must be selected.
//
// The scope is enforced in the durable row selection, so ownership keeps holding
// when several workers poll the same table concurrently and across instances.
// An empty or contradictory scope is rejected: a claimable event must never be
// claimable by a consumer that does not own it.
type EventOwnershipScope struct {
	All     bool
	Include []string
	Exclude []string
}

func (s EventOwnershipScope) validate() error {
	hasAll := s.All
	hasInclude := len(s.Include) > 0
	hasExclude := len(s.Exclude) > 0
	selected := 0
	for _, set := range []bool{hasAll, hasInclude, hasExclude} {
		if set {
			selected++
		}
	}

	switch {
	case selected > 1:
		return errors.New("ownership scope must select exactly one of all/include/exclude")
	case selected == 0:
		return errors.New("ownership scope is empty: every claimable event type must have exactly one owner")
	}
	return nil
}

// FetchPendingBatch atomically locks and returns a batch of pending events the
// caller owns.
//
// CRITICAL: Uses FOR UPDATE SKIP LOCKED to:
// - Lock selected rows for this transaction
// - Skip rows already locked by other workers
// - Never block waiting for locks
//
// Query conditions:
// - status IN ('pending', 'failed')
// - next_attempt_at <= NOW()
// - event_type inside the caller's ownership scope
//
// This ensures multiple workers can process different batches concurrently
// without race conditions, and that no worker ever claims another consumer's
// event type.
func (r *OutboxRepository) FetchPendingBatch(
	ctx context.Context,
	tx db.Tx,
	limit int,
	scope EventOwnershipScope,
) ([]Event, error) {
	if err := scope.validate(); err != nil {
		return nil, fmt.Errorf("invalid event ownership scope: %w", err)
	}

	query := `
		SELECT
			id, aggregate_type, aggregate_id, event_type, payload,
			status, retry_count, next_attempt_at, created_at, updated_at
		FROM outbox
		WHERE status IN ($1, $2)
		  AND next_attempt_at <= NOW()`

	args := []any{StatusPending, StatusFailed}
	nextArg := 3

	if len(scope.Include) > 0 {
		query += fmt.Sprintf("\n\t\t  AND event_type = ANY($%d)", nextArg)
		args = append(args, scope.Include)
		nextArg++
	}
	if len(scope.Exclude) > 0 {
		query += fmt.Sprintf("\n\t\t  AND event_type <> ALL($%d)", nextArg)
		args = append(args, scope.Exclude)
		nextArg++
	}
	// scope.All deliberately adds no event_type predicate: the canonical
	// consumer owns every claimable event type.

	query += fmt.Sprintf(`
		ORDER BY created_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT $%d
	`, nextArg)
	args = append(args, limit)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch pending batch: %w", err)
	}
	defer rows.Close()

	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(
			&e.ID, &e.AggregateType, &e.AggregateID, &e.EventType, &e.Payload,
			&e.Status, &e.RetryCount, &e.NextAttemptAt, &e.CreatedAt, &e.UpdatedAt,
		)
		return e, err
	})

	if err != nil {
		return nil, fmt.Errorf("failed to scan events: %w", err)
	}

	return events, nil
}

// MarkProcessing marks an event as being processed.
//
// ATOMIC STATUS TRANSITION:
// Accepts events in 'pending' or 'failed' status and transitions them to 'processing'.
// This enables retry: events that failed and are ready for retry (next_attempt_at <= NOW())
// can be claimed by a worker just like pending events.
//
// Returns ErrInvalidStatusTransition if the event is not in pending or failed state
// (e.g. already processing, succeeded, or dead_letter).
func (r *OutboxRepository) MarkProcessing(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
) error {
	now := time.Now()
	query := `
		UPDATE outbox
		SET status = $1, updated_at = $2
		WHERE id = $3 AND status IN ($4, $5)
	`

	result, err := tx.Exec(ctx, query, StatusProcessing, now, eventID, StatusPending, StatusFailed)
	if err != nil {
		return fmt.Errorf("failed to mark event as processing: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrInvalidStatusTransition
	}

	return nil
}

// MarkSucceeded marks an event as successfully processed.
//
// Updates the event status to 'succeeded'.
// Returns ErrInvalidStatusTransition if the event doesn't exist.
func (r *OutboxRepository) MarkSucceeded(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
) error {
	now := time.Now()
	query := `
		UPDATE outbox
		SET status = $1, updated_at = $2
		WHERE id = $3
	`

	result, err := tx.Exec(ctx, query, StatusSucceeded, now, eventID)
	if err != nil {
		return fmt.Errorf("failed to mark event as succeeded: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrEventNotFound
	}

	return nil
}

// MarkFailedWithRetry marks an event as failed with explicit retry count and next attempt time.
//
// This allows the worker to control backoff logic while keeping the status update atomic.
// Returns ErrEventNotFound if the event doesn't exist.
func (r *OutboxRepository) MarkFailedWithRetry(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
	retryCount int,
	nextAttemptAt time.Time,
) error {
	query := `
		UPDATE outbox
		SET status = $1, retry_count = $2, next_attempt_at = $3, updated_at = $4
		WHERE id = $5
	`

	result, err := tx.Exec(ctx, query, StatusFailed, retryCount, nextAttemptAt, time.Now(), eventID)
	if err != nil {
		return fmt.Errorf("failed to mark event as failed: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrEventNotFound
	}

	return nil
}

// MoveToDeadLetter moves an event to dead_letter status and records the
// terminal handler error + dead-letter timestamp for operator inspection.
//
// Called when max retry attempts have been exhausted.
// Returns ErrEventNotFound if the event doesn't exist.
func (r *OutboxRepository) MoveToDeadLetter(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
	lastError string,
) error {
	now := time.Now()
	query := `
		UPDATE outbox
		SET status = $1,
		    last_error = NULLIF($2, ''),
		    dead_letter_at = $3,
		    updated_at = $3
		WHERE id = $4
	`

	result, err := tx.Exec(ctx, query, StatusDeadLetter, lastError, now, eventID)
	if err != nil {
		return fmt.Errorf("failed to move event to dead letter: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrEventNotFound
	}

	return nil
}

// ListDeadLetters returns a page of dead-letter events without payloads.
// The dead_letter_at timestamp is the primary ordering key; updated_at is a
// deterministic fallback for rows written before migration 000181.
func (r *OutboxRepository) ListDeadLetters(
	ctx context.Context,
	limit, offset int,
) ([]OutboxEventState, int, error) {
	var total int
	if err := r.db.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox WHERE status = $1
	`, StatusDeadLetter).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count dead-letter events: %w", err)
	}

	rows, err := r.db.Pool().Query(ctx, `
		SELECT id, aggregate_type, aggregate_id, event_type, status,
		       retry_count, idempotency_key,
		       COALESCE(last_error, ''), dead_letter_at,
		       created_at, updated_at
		FROM outbox
		WHERE status = $1
		ORDER BY dead_letter_at DESC NULLS LAST, updated_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`, StatusDeadLetter, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list dead-letter events: %w", err)
	}
	defer rows.Close()

	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OutboxEventState, error) {
		var e OutboxEventState
		err := row.Scan(
			&e.ID, &e.AggregateType, &e.AggregateID, &e.EventType, &e.Status,
			&e.RetryCount, &e.IdempotencyKey,
			&e.LastError, &e.DeadLetterAt,
			&e.CreatedAt, &e.UpdatedAt,
		)
		return e, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to scan dead-letter events: %w", err)
	}
	return events, total, nil
}

// GetEventForReplay locks and returns one outbox row. The caller MUST hold the
// transaction until the replay decision is committed; this is the race barrier
// that makes concurrent replay requests and worker claims deterministic.
func (r *OutboxRepository) GetEventForReplay(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
) (*OutboxEventState, error) {
	var e OutboxEventState
	err := tx.QueryRow(ctx, `
		SELECT id, aggregate_type, aggregate_id, event_type, status,
		       retry_count, idempotency_key,
		       COALESCE(last_error, ''), dead_letter_at,
		       created_at, updated_at
		FROM outbox
		WHERE id = $1
		FOR UPDATE
	`, eventID).Scan(
		&e.ID, &e.AggregateType, &e.AggregateID, &e.EventType, &e.Status,
		&e.RetryCount, &e.IdempotencyKey,
		&e.LastError, &e.DeadLetterAt,
		&e.CreatedAt, &e.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEventNotFound
		}
		return nil, fmt.Errorf("failed to get outbox event for replay: %w", err)
	}
	return &e, nil
}

// ReplayDeadLetter moves a dead-letter event back to the canonical pending
// state without changing its ID, idempotency key, or payload. Retry count is
// reset so the existing worker retry policy gets a full attempt budget again.
//
// The conditional predicate is the final guard: even if a caller skipped the
// locking read, only a dead_letter row can be replayed.
func (r *OutboxRepository) ReplayDeadLetter(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
) error {
	now := time.Now()
	result, err := tx.Exec(ctx, `
		UPDATE outbox
		SET status = $1,
		    retry_count = 0,
		    next_attempt_at = $2,
		    updated_at = $2
		WHERE id = $3 AND status = $4
	`, StatusPending, now, eventID, StatusDeadLetter)
	if err != nil {
		return fmt.Errorf("failed to replay dead-letter event: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrEventNotDeadLetter
	}
	return nil
}

// ResetStuckEvents resets events that have been stuck in 'processing' status for too long.
//
// SELF-HEALING MECHANISM:
// This function addresses the critical gap where events can get stuck if a worker crashes
// after marking an event as 'processing' but before completing it.
//
// SAFETY:
// - Increments retry_count to track recovery attempts
// - Sets next_attempt_at to NOW() for immediate reprocessing
// - Uses WHERE clause to only reset genuinely stuck events
// - Returns count of recovered events for monitoring
//
// Parameters:
// - timeout: Duration after which an event is considered stuck
//
// Returns:
// - Number of events recovered
// - Error if database operation fails
func (r *OutboxRepository) ResetStuckEvents(
	ctx context.Context,
	timeout time.Duration,
) (int, error) {
	query := `
		UPDATE outbox
		SET
			status = $1,
			retry_count = retry_count + 1,
			next_attempt_at = NOW(),
			updated_at = NOW()
		WHERE status = $2
		  AND updated_at < NOW() - INTERVAL '1 microsecond' * $3
	`

	result, err := r.db.Pool().Exec(ctx, query,
		StatusPending,
		StatusProcessing,
		int64(timeout.Microseconds()),
	)

	if err != nil {
		return 0, fmt.Errorf("failed to reset stuck events: %w", err)
	}

	rowsAffected := result.RowsAffected()
	return int(rowsAffected), nil
}

// isUniqueViolation checks if an error is a PostgreSQL unique constraint violation (23505).
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
