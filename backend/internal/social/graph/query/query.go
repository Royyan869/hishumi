// Package query is Social/Graph's read-only relationship query contract.
// Social/Graph owns user_blocks/user_mutes/user_follows graph state; other
// packages consume relationship facts only through this contract rather than
// reading those tables directly.
package query

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Reader is the owner-domain Social/Graph relationship read-only contract.
type Reader interface {
	// GetBidirectionalBlockedUserIDs returns the candidate IDs that have a
	// block relationship with viewerID in either direction.
	GetBidirectionalBlockedUserIDs(
		ctx context.Context,
		tx db.Tx,
		viewerID uuid.UUID,
		candidateIDs []uuid.UUID,
	) (map[uuid.UUID]bool, error)
}

// PostgresReader is the Postgres-backed Social/Graph relationship query reader.
type PostgresReader struct {
	pool *pgxpool.Pool
}

// NewPostgresReader constructs the Social/Graph relationship query reader from
// the db facade.
func NewPostgresReader(dbConn *db.DB) *PostgresReader {
	var pool *pgxpool.Pool
	if dbConn != nil {
		pool = dbConn.Pool()
	}
	return &PostgresReader{pool: pool}
}

var _ Reader = (*PostgresReader)(nil)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *PostgresReader) querier(tx db.Tx) querier {
	if tx != nil {
		return tx
	}
	if r == nil || r.pool == nil {
		return nil
	}
	return r.pool
}

// GetBidirectionalBlockedUserIDs resolves user_blocks in both directions:
// viewer blocks candidate OR candidate blocks viewer. It runs on the caller
// transaction when provided and otherwise on the owner pool. Anonymous
// viewers or empty candidate sets resolve to an empty set without DB access.
func (r *PostgresReader) GetBidirectionalBlockedUserIDs(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	candidateIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool)
	if viewerID == uuid.Nil || len(candidateIDs) == 0 {
		return out, nil
	}
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("social graph query: database is not configured")
	}
	rows, err := q.Query(ctx, `
		SELECT DISTINCT
			CASE
				WHEN blocker_id = $1 THEN blocked_id
				ELSE blocker_id
			END AS other_id
		FROM user_blocks
		WHERE (blocker_id = $1 AND blocked_id = ANY($2))
		   OR (blocked_id = $1 AND blocker_id = ANY($2))
	`, viewerID, candidateIDs)
	if err != nil {
		return nil, fmt.Errorf("social graph query blocked user IDs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("social graph query blocked user IDs scan: %w", err)
		}
		if id == uuid.Nil {
			continue
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("social graph query blocked user IDs iterate: %w", err)
	}
	return out, nil
}
