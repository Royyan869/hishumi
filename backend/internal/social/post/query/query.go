// Package query is Social/Content's read-only query contract consumed by
// platform cleanup workers. All SQL over post/comment media tables lives in
// this owner-domain package.
package query

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Reader is the owner-domain Social/Content read-only contract.
type Reader interface {
	IsMediaReferenced(ctx context.Context, storageKey string) (bool, error)
	// GetPostModerationFacts batch-loads the moderation flag (is_hidden) for
	// the given post IDs. Missing posts are absent from the map.
	GetPostModerationFacts(ctx context.Context, tx db.Tx, postIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// PostgresReader is the Postgres-backed Social/Content query contract.
type PostgresReader struct {
	pool *pgxpool.Pool
}

// NewPostgresReader constructs the Social/Content query reader from the db
// facade.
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

// IsMediaReferenced reports whether any post_media or comment_media row still
// references storageKey (raw key, URL path ending in /{key}, or URL query
// reference). Matching is exact string operations with no LIKE wildcards.
func (r *PostgresReader) IsMediaReferenced(ctx context.Context, storageKey string) (bool, error) {
	if storageKey == "" {
		return true, nil
	}
	if r == nil || r.pool == nil {
		return false, fmt.Errorf("social post query: database is not configured")
	}
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM post_media
			WHERE media_url = $1
			   OR right(media_url, length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in media_url) > 0
			   OR COALESCE(thumbnail_url, '') = $1
			   OR right(COALESCE(thumbnail_url, ''), length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in COALESCE(thumbnail_url, '')) > 0
			UNION ALL
			SELECT 1 FROM comment_media
			WHERE media_url = $1
			   OR right(media_url, length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in media_url) > 0
			   OR storage_key = $1
			   OR COALESCE(thumbnail_url, '') = $1
			   OR right(COALESCE(thumbnail_url, ''), length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in COALESCE(thumbnail_url, '')) > 0
		)
	`, storageKey).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("social post query media reference: %w", err)
	}
	return exists, nil
}

// GetPostModerationFacts batch-loads posts.is_hidden for the given post IDs.
// It runs on the caller transaction when provided and otherwise on the owner
// pool. Missing posts are absent from the returned map.
func (r *PostgresReader) GetPostModerationFacts(
	ctx context.Context,
	tx db.Tx,
	postIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(postIDs))
	if len(postIDs) == 0 {
		return out, nil
	}
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("social post query: database is not configured")
	}
	rows, err := q.Query(ctx, `
		SELECT id, is_hidden
		FROM posts
		WHERE id = ANY($1)
	`, postIDs)
	if err != nil {
		return nil, fmt.Errorf("social post query moderation facts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id       uuid.UUID
			isHidden bool
		)
		if err := rows.Scan(&id, &isHidden); err != nil {
			return nil, fmt.Errorf("social post query moderation facts scan: %w", err)
		}
		out[id] = isHidden
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("social post query moderation facts iterate: %w", err)
	}
	return out, nil
}
