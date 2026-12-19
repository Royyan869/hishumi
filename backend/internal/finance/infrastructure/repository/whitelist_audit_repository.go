package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

const whitelistAuditColumns = `
		id,
		CASE WHEN target_id = '00000000-0000-0000-0000-000000000000'::uuid THEN NULL ELSE target_id END AS seller_id,
		upper(substring(action from length('payout_whitelist.') + 1)) AS action,
		COALESCE(actor_ref, actor_id::text, '') AS actor_id,
		COALESCE(reason, '') AS reason,
		COALESCE(metadata->>'source', 'config') AS source,
		COALESCE(metadata->'legacy_metadata', metadata)::text AS metadata,
		occurred_at AS created_at
	FROM audit_records`

const whitelistAuditFilter = `
	WHERE source_domain = 'finance.payout' AND action LIKE 'payout_whitelist.%'`

// WhitelistAuditRecord mirrors the compliance view over canonical audit_records.
type WhitelistAuditRecord struct {
	ID        uuid.UUID  `json:"id"`
	SellerID  *uuid.UUID `json:"seller_id,omitempty"`
	Action    string     `json:"action"`
	ActorID   string     `json:"actor_id"`
	Reason    string     `json:"reason"`
	Source    string     `json:"source"`
	Metadata  []byte     `json:"metadata,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// WhitelistAuditCursor is the keyset position over the append-only audit view.
type WhitelistAuditCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// WhitelistAuditRepository is the read/append contract for pilot whitelist
// audit history, persisted through the canonical AuditPort (audit_records).
// AppendTx participates in the caller's transaction so whitelist mutation and
// its audit record commit or roll back atomically.
type WhitelistAuditRepository interface {
	Append(ctx context.Context, rec WhitelistAuditRecord) error
	List(ctx context.Context, limit int, cursor *WhitelistAuditCursor) ([]WhitelistAuditRecord, error)
	ListBySeller(ctx context.Context, sellerID uuid.UUID, limit int, cursor *WhitelistAuditCursor) ([]WhitelistAuditRecord, error)
}

// WhitelistAuditRepositoryImpl is the PostgreSQL implementation over audit_records.
type WhitelistAuditRepositoryImpl struct {
	db   *db.DB
	port *audit.SQLPort
}

// NewWhitelistAuditRepository creates a repository backed by the given DB pool.
func NewWhitelistAuditRepository(database *db.DB) WhitelistAuditRepository {
	return &WhitelistAuditRepositoryImpl{
		db:   database,
		port: audit.NewSQLPortFromDB(database),
	}
}

// AppendTx writes one whitelist audit record via canonical AuditPort RecordTx
// inside the caller's transaction (atomic with a DB-backed whitelist mutation).
func (r *WhitelistAuditRepositoryImpl) AppendTx(ctx context.Context, tx db.Tx, rec WhitelistAuditRecord) error {
	metadata := map[string]any{
		"whitelist_action": rec.Action,
		"source":           rec.Source,
	}
	if len(rec.Metadata) > 0 {
		var legacy any
		if err := json.Unmarshal(rec.Metadata, &legacy); err != nil {
			return fmt.Errorf("whitelist audit metadata must be valid JSON: %w", err)
		}
		metadata["legacy_metadata"] = legacy
	}
	actorRef := strings.TrimSpace(rec.ActorID)
	if actorRef == "" {
		actorRef = "system"
	}
	targetID := uuid.Nil
	if rec.SellerID != nil {
		targetID = *rec.SellerID
	}
	entry := audit.Entry{
		ID:           rec.ID,
		OccurredAt:   rec.CreatedAt,
		RecordedAt:   time.Now().UTC(),
		ActorType:    audit.ActorTypeSystem,
		ActorRef:     actorRef,
		Action:       "payout_whitelist." + strings.ToLower(rec.Action),
		TargetType:   "seller",
		TargetID:     targetID,
		Reason:       rec.Reason,
		SourceDomain: "finance.payout",
		Metadata:     metadata,
	}
	return r.port.RecordTx(ctx, tx, entry)
}

// Append writes one whitelist audit record in its own canonical transaction
// using RecordTx (never the legacy Record helper).
func (r *WhitelistAuditRepositoryImpl) Append(ctx context.Context, rec WhitelistAuditRecord) error {
	return r.db.WithTx(ctx, func(tx db.Tx) error {
		return r.AppendTx(ctx, tx, rec)
	})
}

func (r *WhitelistAuditRepositoryImpl) List(ctx context.Context, limit int, cursor *WhitelistAuditCursor) ([]WhitelistAuditRecord, error) {
	query := `SELECT` + whitelistAuditColumns + whitelistAuditFilter
	var args []any
	if cursor != nil {
		query += ` AND (occurred_at, id) < ($1, $2)`
		args = append(args, cursor.CreatedAt, cursor.ID)
	}
	query += fmt.Sprintf(` ORDER BY occurred_at DESC, id DESC LIMIT $%d`, len(args)+1)
	args = append(args, limit)

	rows, err := r.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

func (r *WhitelistAuditRepositoryImpl) ListBySeller(ctx context.Context, sellerID uuid.UUID, limit int, cursor *WhitelistAuditCursor) ([]WhitelistAuditRecord, error) {
	query := `SELECT` + whitelistAuditColumns + whitelistAuditFilter + ` AND target_id = $1`
	args := []any{sellerID}
	if cursor != nil {
		query += fmt.Sprintf(` AND (occurred_at, id) < ($%d, $%d)`, len(args)+1, len(args)+2)
		args = append(args, cursor.CreatedAt, cursor.ID)
	}
	query += fmt.Sprintf(` ORDER BY occurred_at DESC, id DESC LIMIT $%d`, len(args)+1)
	args = append(args, limit)

	rows, err := r.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanAuditRows(rows)
}

func scanAuditRows(rows pgx.Rows) ([]WhitelistAuditRecord, error) {
	var out []WhitelistAuditRecord
	for rows.Next() {
		var rec WhitelistAuditRecord
		var metadata []byte
		if err := rows.Scan(
			&rec.ID,
			&rec.SellerID,
			&rec.Action,
			&rec.ActorID,
			&rec.Reason,
			&rec.Source,
			&metadata,
			&rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		rec.Metadata = metadata
		out = append(out, rec)
	}
	return out, rows.Err()
}
