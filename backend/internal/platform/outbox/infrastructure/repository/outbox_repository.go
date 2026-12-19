package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/outbox"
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
	// event that is not in dead_letter status.
	ErrEventNotDeadLetter = errors.New("outbox event is not dead_letter")
)

// EventStatus represents the possible states of an outbox event.
type EventStatus string

const (
	StatusPending    EventStatus = "pending"
	StatusProcessing EventStatus = "processing"
	StatusSucceeded  EventStatus = "succeeded"
	StatusFailed     EventStatus = "failed"
	StatusDeadLetter EventStatus = "dead_letter"
)

// Event is the persisted outbox envelope plus operational delivery state.
type Event struct {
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
	NextAttemptAt  time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// OutboxEventState is the operator-facing, payload-free view of one outbox
// event. It is used by the dead-letter listing and replay endpoints.
type OutboxEventState struct {
	ID             uuid.UUID
	EventType      string
	EventVersion   int
	Producer       string
	AggregateType  string
	AggregateID    uuid.UUID
	OccurredAt     time.Time
	Status         EventStatus
	RetryCount     int
	IdempotencyKey string
	LastError      string
	DeadLetterAt   *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// StuckRecoveryResult reports how many stuck processing rows were recovered.
type StuckRecoveryResult struct {
	Requeued   int
	DeadLetter int
}

// OutboxRepository is the canonical transactional outbox store. It validates
// envelopes through the canonical registry before insertion and owns atomic
// claim/status transitions. It contains no business rules.
type OutboxRepository struct {
	db *db.DB
}

// NewOutboxRepository creates a new OutboxRepository instance.
func NewOutboxRepository(database *db.DB) *OutboxRepository {
	return &OutboxRepository{db: database}
}

const outboxEnvelopeColumns = `
	id, event_type, event_version, producer, aggregate_type, aggregate_id,
	occurred_at, payload, idempotency_key, COALESCE(correlation_id, ''),
	COALESCE(causation_id, ''), status, retry_count,
	COALESCE(next_attempt_at, created_at), created_at, updated_at`

// Append validates and inserts one canonical outbox envelope within the
// caller's domain transaction. A duplicate idempotency_key is a safe no-op;
// validation errors and database errors are returned fail-closed.
func (r *OutboxRepository) Append(ctx context.Context, tx db.Tx, env outbox.Envelope) error {
	normalized, payload, err := outbox.ValidateEnvelope(env)
	if err != nil {
		return fmt.Errorf("outbox envelope rejected: %w", err)
	}

	now := time.Now().UTC()
	query := `
		INSERT INTO outbox (
			id, aggregate_type, aggregate_id, event_type, event_version, producer,
			occurred_at, payload, status, retry_count, next_attempt_at,
			idempotency_key, correlation_id, causation_id, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, NULLIF($13, ''), NULLIF($14, ''), $15, $15
		)
		ON CONFLICT (idempotency_key) DO NOTHING
	`
	_, err = tx.Exec(ctx, query,
		normalized.ID,
		normalized.AggregateType,
		normalized.AggregateID,
		normalized.EventType,
		normalized.EventVersion,
		normalized.Producer,
		normalized.OccurredAt,
		payload,
		StatusPending,
		0,
		normalized.OccurredAt,
		normalized.IdempotencyKey,
		normalized.CorrelationID,
		normalized.CausationID,
		now,
	)
	if err != nil && isUniqueViolation(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to append outbox event: %w", err)
	}
	return nil
}

// EventOwnershipScope restricts which outbox event types a consumer may claim.
// Exactly one of All / Include / Exclude must be selected.
type EventOwnershipScope struct {
	All     bool
	Include []string
	Exclude []string
}

func (s EventOwnershipScope) validate() error {
	selected := 0
	for _, set := range []bool{s.All, len(s.Include) > 0, len(s.Exclude) > 0} {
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

// ClaimBatch atomically selects and claims up to limit claimable rows in the
// caller's transaction. The claim commits status='processing' before any
// handler executes, so no database transaction is held across handler effects
// and two workers cannot claim the same row concurrently.
func (r *OutboxRepository) ClaimBatch(
	ctx context.Context,
	tx db.Tx,
	limit int,
	scope EventOwnershipScope,
) ([]Event, error) {
	if err := scope.validate(); err != nil {
		return nil, fmt.Errorf("invalid event ownership scope: %w", err)
	}
	if limit <= 0 {
		return nil, nil
	}

	params := []any{StatusPending, StatusFailed, StatusProcessing}
	scopeFilter := ""
	nextArg := 4
	if len(scope.Include) > 0 {
		scopeFilter = fmt.Sprintf(" AND event_type = ANY($%d)", nextArg)
		params = append(params, scope.Include)
		nextArg++
	}
	if len(scope.Exclude) > 0 {
		scopeFilter = fmt.Sprintf(" AND event_type <> ALL($%d)", nextArg)
		params = append(params, scope.Exclude)
		nextArg++
	}

	query := fmt.Sprintf(`
		WITH candidates AS (
			SELECT id
			FROM outbox
			WHERE status IN ($1, $2)
			  AND next_attempt_at <= NOW()
			  %s
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $%d
		)
		UPDATE outbox o
		SET status = $3,
		    claimed_at = NOW(),
		    updated_at = NOW()
		FROM candidates c
		WHERE o.id = c.id
		RETURNING %s`, scopeFilter, nextArg, prefixedColumns("o", outboxEnvelopeColumns))
	params = append(params, limit)

	rows, err := tx.Query(ctx, query, params...)
	if err != nil {
		return nil, fmt.Errorf("failed to claim outbox batch: %w", err)
	}
	defer rows.Close()
	events, err := scanEvents(rows)
	if err != nil {
		return nil, fmt.Errorf("failed to scan claimed events: %w", err)
	}
	return events, nil
}

func prefixedColumns(alias, cols string) string {
	// outboxEnvelopeColumns is a small internal constant; prefix each column
	// expression deterministically without changing COALESCE expressions.
	replacements := []struct{ from, to string }{
		{"\n\tid,", "\n\t" + alias + ".id,"},
		{", event_type,", ", " + alias + ".event_type,"},
		{", event_version,", ", " + alias + ".event_version,"},
		{", producer,", ", " + alias + ".producer,"},
		{", aggregate_type,", ", " + alias + ".aggregate_type,"},
		{", aggregate_id,", ", " + alias + ".aggregate_id,"},
		{", occurred_at,", ", " + alias + ".occurred_at,"},
		{", payload,", ", " + alias + ".payload,"},
		{", idempotency_key,", ", " + alias + ".idempotency_key,"},
		{", COALESCE(correlation_id, '')", ", COALESCE(" + alias + ".correlation_id, '')"},
		{", COALESCE(causation_id, '')", ", COALESCE(" + alias + ".causation_id, '')"},
		{", status,", ", " + alias + ".status,"},
		{", retry_count,", ", " + alias + ".retry_count,"},
		{", COALESCE(next_attempt_at, created_at)", ", COALESCE(" + alias + ".next_attempt_at, " + alias + ".created_at)"},
		{", created_at,", ", " + alias + ".created_at,"},
		{", updated_at", ", " + alias + ".updated_at"},
	}
	out := cols
	for _, rep := range replacements {
		out = replaceFirst(out, rep.from, rep.to)
	}
	return out
}

func replaceFirst(s, old, new string) string {
	for i := 0; i+len(old) <= len(s); i++ {
		if s[i:i+len(old)] == old {
			return s[:i] + new + s[i+len(old):]
		}
	}
	return s
}

func scanEvents(rows pgx.Rows) ([]Event, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var e Event
		err := row.Scan(
			&e.ID, &e.EventType, &e.EventVersion, &e.Producer, &e.AggregateType, &e.AggregateID,
			&e.OccurredAt, &e.Payload, &e.IdempotencyKey, &e.CorrelationID,
			&e.CausationID, &e.Status, &e.RetryCount,
			&e.NextAttemptAt, &e.CreatedAt, &e.UpdatedAt,
		)
		return e, err
	})
}

// MarkSucceeded transitions a claimed processing event to succeeded.
func (r *OutboxRepository) MarkSucceeded(ctx context.Context, tx db.Tx, eventID uuid.UUID) error {
	now := time.Now().UTC()
	result, err := tx.Exec(ctx, `
		UPDATE outbox
		SET status = $1, processed_at = $2, updated_at = $2
		WHERE id = $3 AND status = $4
	`, StatusSucceeded, now, eventID, StatusProcessing)
	if err != nil {
		return fmt.Errorf("failed to mark event as succeeded: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrInvalidStatusTransition
	}
	return nil
}

// MarkFailedWithRetry schedules a retry and records a sanitized last error.
func (r *OutboxRepository) MarkFailedWithRetry(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
	retryCount int,
	nextAttemptAt time.Time,
	lastError string,
) error {
	result, err := tx.Exec(ctx, `
		UPDATE outbox
		SET status = $1,
		    retry_count = $2,
		    next_attempt_at = $3,
		    last_error = NULLIF($4, ''),
		    claimed_at = NULL,
		    updated_at = $5
		WHERE id = $6 AND status = $7
	`, StatusFailed, retryCount, nextAttemptAt.UTC(), lastError, time.Now().UTC(), eventID, StatusProcessing)
	if err != nil {
		return fmt.Errorf("failed to mark event as failed: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrInvalidStatusTransition
	}
	return nil
}

// MoveToDeadLetter transitions a claimed processing event to terminal
// dead_letter with a sanitized last error and timestamp.
func (r *OutboxRepository) MoveToDeadLetter(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
	retryCount int,
	lastError string,
) error {
	now := time.Now().UTC()
	result, err := tx.Exec(ctx, `
		UPDATE outbox
		SET status = $1,
		    retry_count = $2,
		    last_error = NULLIF($3, ''),
		    dead_letter_at = $4,
		    claimed_at = NULL,
		    updated_at = $4
		WHERE id = $5 AND status = $6
	`, StatusDeadLetter, retryCount, lastError, now, eventID, StatusProcessing)
	if err != nil {
		return fmt.Errorf("failed to move event to dead letter: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrInvalidStatusTransition
	}
	return nil
}

// ListDeadLetters returns a page of dead-letter events without payloads.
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
		SELECT id, event_type, event_version, producer, aggregate_type, aggregate_id,
		       occurred_at, status, retry_count, idempotency_key,
		       COALESCE(last_error, ''), dead_letter_at, created_at, updated_at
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
			&e.ID, &e.EventType, &e.EventVersion, &e.Producer, &e.AggregateType, &e.AggregateID,
			&e.OccurredAt, &e.Status, &e.RetryCount, &e.IdempotencyKey,
			&e.LastError, &e.DeadLetterAt, &e.CreatedAt, &e.UpdatedAt,
		)
		return e, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to scan dead-letter events: %w", err)
	}
	return events, total, nil
}

// GetEventForReplay locks and returns one outbox row.
func (r *OutboxRepository) GetEventForReplay(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
) (*OutboxEventState, error) {
	var e OutboxEventState
	err := tx.QueryRow(ctx, `
		SELECT id, event_type, event_version, producer, aggregate_type, aggregate_id,
		       occurred_at, status, retry_count, idempotency_key,
		       COALESCE(last_error, ''), dead_letter_at, created_at, updated_at
		FROM outbox
		WHERE id = $1
		FOR UPDATE
	`, eventID).Scan(
		&e.ID, &e.EventType, &e.EventVersion, &e.Producer, &e.AggregateType, &e.AggregateID,
		&e.OccurredAt, &e.Status, &e.RetryCount, &e.IdempotencyKey,
		&e.LastError, &e.DeadLetterAt, &e.CreatedAt, &e.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEventNotFound
		}
		return nil, fmt.Errorf("failed to get outbox event for replay: %w", err)
	}
	return &e, nil
}

// ReplayDeadLetter moves a dead-letter event back to pending without changing
// its ID, payload, envelope metadata, or idempotency key.
func (r *OutboxRepository) ReplayDeadLetter(
	ctx context.Context,
	tx db.Tx,
	eventID uuid.UUID,
) error {
	now := time.Now().UTC()
	result, err := tx.Exec(ctx, `
		UPDATE outbox
		SET status = $1,
		    retry_count = 0,
		    next_attempt_at = $2,
		    claimed_at = NULL,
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

// RecoverStuckEvents recovers processing rows older than timeout. Rows that
// reach maxAttempts are moved to dead_letter; the rest return to pending.
func (r *OutboxRepository) RecoverStuckEvents(
	ctx context.Context,
	timeout time.Duration,
	maxAttempts int,
) (StuckRecoveryResult, error) {
	var res StuckRecoveryResult
	if maxAttempts <= 0 {
		maxAttempts = 20
	}
	timeoutMicros := timeout.Microseconds()
	err := r.db.WithTx(ctx, func(tx db.Tx) error {
		deadTag, err := tx.Exec(ctx, `
			UPDATE outbox
			SET status = $1,
			    retry_count = retry_count + 1,
			    last_error = COALESCE(NULLIF(last_error, ''), 'processing timeout'),
			    dead_letter_at = NOW(),
			    claimed_at = NULL,
			    updated_at = NOW()
			WHERE status = $2
			  AND updated_at < NOW() - INTERVAL '1 microsecond' * $3
			  AND retry_count + 1 >= $4
		`, StatusDeadLetter, StatusProcessing, timeoutMicros, maxAttempts)
		if err != nil {
			return fmt.Errorf("failed to dead-letter stuck events: %w", err)
		}
		res.DeadLetter = int(deadTag.RowsAffected())

		reqTag, err := tx.Exec(ctx, `
			UPDATE outbox
			SET status = $1,
			    retry_count = retry_count + 1,
			    next_attempt_at = NOW(),
			    claimed_at = NULL,
			    updated_at = NOW()
			WHERE status = $2
			  AND updated_at < NOW() - INTERVAL '1 microsecond' * $3
		`, StatusPending, StatusProcessing, timeoutMicros)
		if err != nil {
			return fmt.Errorf("failed to requeue stuck events: %w", err)
		}
		res.Requeued = int(reqTag.RowsAffected())
		return nil
	})
	if err != nil {
		return StuckRecoveryResult{}, err
	}
	return res, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
