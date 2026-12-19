package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ Port = (*SQLPort)(nil)

// SQLPort is the PostgreSQL implementation of the canonical AuditPort.
type SQLPort struct {
	db *db.DB
}

// NewSQLPort creates the canonical AuditPort backed by the supplied pool.
func NewSQLPort(pool *pgxpool.Pool) *SQLPort {
	return &SQLPort{db: db.NewFromPool(pool)}
}

// NewSQLPortFromDB creates the canonical AuditPort from a DB wrapper.
func NewSQLPortFromDB(database *db.DB) *SQLPort {
	return &SQLPort{db: database}
}

// Record writes one immutable audit record in its own transaction.
func (p *SQLPort) Record(ctx context.Context, entry Entry) error {
	if p == nil || p.db == nil {
		return errors.New("audit port is not configured")
	}
	normalized, metadataJSON, err := validateEntry(entry)
	if err != nil {
		return err
	}
	return p.db.WithTx(ctx, func(tx db.Tx) error {
		return p.insertTx(ctx, tx, normalized, metadataJSON)
	})
}

// RecordTx writes one immutable audit record inside the caller's transaction.
func (p *SQLPort) RecordTx(ctx context.Context, tx db.Tx, entry Entry) error {
	if p == nil {
		return errors.New("audit port is not configured")
	}
	if tx == nil {
		return errors.New("audit RecordTx requires a transaction")
	}
	normalized, metadataJSON, err := validateEntry(entry)
	if err != nil {
		return err
	}
	return p.insertTx(ctx, tx, normalized, metadataJSON)
}

func (p *SQLPort) insertTx(ctx context.Context, tx db.Tx, entry Entry, metadataJSON json.RawMessage) error {
	var metadata any
	if len(metadataJSON) > 0 {
		metadata = metadataJSON
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO audit_records (
			id, occurred_at, recorded_at, actor_type, actor_id, actor_ref,
			action, target_type, target_id, reason, outcome, source_domain,
			metadata, correlation_id, idempotency_key
		) VALUES (
			$1, $2, $3, $4, $5, NULLIF($6, ''),
			$7, $8, $9, NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''),
			$13, NULLIF($14, ''), NULLIF($15, '')
		)
		ON CONFLICT DO NOTHING
	`,
		entry.ID,
		entry.OccurredAt,
		entry.RecordedAt,
		string(entry.ActorType),
		entry.ActorID,
		entry.ActorRef,
		entry.Action,
		entry.TargetType,
		entry.TargetID,
		entry.Reason,
		entry.Outcome,
		entry.SourceDomain,
		metadata,
		entry.CorrelationID,
		entry.IdempotencyKey,
	)
	if err != nil {
		return fmt.Errorf("failed to append audit record: %w", err)
	}
	return nil
}

const auditRecordColumns = `
	id, occurred_at, recorded_at, actor_type, actor_id, COALESCE(actor_ref, ''),
	action, target_type, target_id, COALESCE(reason, ''), COALESCE(outcome, ''),
	COALESCE(source_domain, ''), metadata, COALESCE(correlation_id, ''),
	COALESCE(idempotency_key, '')`

func scanRecord(rows pgx.Rows) (Record, error) {
	var rec Record
	var actorType string
	var metadata []byte
	err := rows.Scan(
		&rec.ID, &rec.OccurredAt, &rec.RecordedAt, &actorType, &rec.ActorID, &rec.ActorRef,
		&rec.Action, &rec.TargetType, &rec.TargetID, &rec.Reason, &rec.Outcome,
		&rec.SourceDomain, &metadata, &rec.CorrelationID, &rec.IdempotencyKey,
	)
	if err != nil {
		return rec, err
	}
	rec.ActorType = ActorType(actorType)
	if len(metadata) > 0 {
		_ = json.Unmarshal(metadata, &rec.Metadata)
	}
	return rec, nil
}

func (p *SQLPort) queryRecords(ctx context.Context, query string, args ...any) ([]Record, error) {
	if p == nil || p.db == nil {
		return nil, errors.New("audit port is not configured")
	}
	rows, err := p.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Record, 0)
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// GetByTarget returns audit records for one affected object.
func (p *SQLPort) GetByTarget(ctx context.Context, targetType string, targetID uuid.UUID, limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 100
	}
	return p.queryRecords(ctx, `SELECT `+auditRecordColumns+`
		FROM audit_records
		WHERE target_type = $1 AND target_id = $2
		ORDER BY occurred_at DESC, id DESC
		LIMIT $3`, targetType, targetID, limit)
}

// GetByTargets returns audit records across multiple target IDs.
func (p *SQLPort) GetByTargets(ctx context.Context, targetType string, targetIDs []uuid.UUID, limit int) ([]Record, error) {
	if len(targetIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	return p.queryRecords(ctx, `SELECT `+auditRecordColumns+`
		FROM audit_records
		WHERE target_type = $1 AND target_id = ANY($2)
		ORDER BY occurred_at DESC, id DESC
		LIMIT $3`, targetType, targetIDs, limit)
}

// GetByActor returns audit records for one actor.
func (p *SQLPort) GetByActor(ctx context.Context, actorType ActorType, actorID uuid.UUID, limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 100
	}
	return p.queryRecords(ctx, `SELECT `+auditRecordColumns+`
		FROM audit_records
		WHERE actor_type = $1 AND actor_id = $2
		ORDER BY occurred_at DESC, id DESC
		LIMIT $3`, string(actorType), actorID, limit)
}

// GetByAction returns audit records for one action.
func (p *SQLPort) GetByAction(ctx context.Context, action string, limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 100
	}
	return p.queryRecords(ctx, `SELECT `+auditRecordColumns+`
		FROM audit_records
		WHERE action = $1
		ORDER BY occurred_at DESC, id DESC
		LIMIT $2`, action, limit)
}

// GetByTimeRange returns audit records in an occurred_at window.
func (p *SQLPort) GetByTimeRange(ctx context.Context, start, end time.Time, limit int) ([]Record, error) {
	if limit <= 0 {
		limit = 100
	}
	return p.queryRecords(ctx, `SELECT `+auditRecordColumns+`
		FROM audit_records
		WHERE occurred_at >= $1 AND occurred_at <= $2
		ORDER BY occurred_at DESC, id DESC
		LIMIT $3`, start, end, limit)
}
