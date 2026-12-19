// Package query is Pricing/Promotion's read-only query contract for external
// advertisement creative hydration consumed by presentation bridges. All SQL
// over Promotion-owned creative tables lives in this owner-domain package.
package query

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ExternalAdCard is the hydrated active external-creative projection.
type ExternalAdCard struct {
	ID           uuid.UUID
	SellerID     uuid.UUID
	Title        string
	Description  *string
	ExternalURL  string
	CTAType      string
	MediaURL     *string
	MediaType    *string
	ThumbnailURL *string
}

// Reader is the owner-domain Promotion query contract for external ad cards
// and creative media reference checks.
type Reader interface {
	GetExternalAdCards(ctx context.Context, creativeIDs []uuid.UUID) (map[uuid.UUID]ExternalAdCard, error)
	IsCreativeMediaReferenced(ctx context.Context, storageKey string) (bool, error)
	IsCreativeMediaAttached(ctx context.Context, storageKey string) (bool, error)
}

// PostgresReader is the Postgres-backed Promotion query contract implementation.
type PostgresReader struct {
	pool *pgxpool.Pool
}

// NewPostgresReader constructs the Promotion query reader from the db facade.
func NewPostgresReader(dbConn *db.DB) *PostgresReader {
	var pool *pgxpool.Pool
	if dbConn != nil {
		pool = dbConn.Pool()
	}
	return &PostgresReader{pool: pool}
}

var _ Reader = (*PostgresReader)(nil)

// IsCreativeMediaAttached reports whether a creative media asset is already
// attached/referenced by storage key or URL (immutability guard).
func (r *PostgresReader) IsCreativeMediaAttached(ctx context.Context, storageKey string) (bool, error) {
	return r.creativeMediaReferenced(ctx, storageKey)
}

// IsCreativeMediaReferenced reports whether any promotion_creative_media_assets
// row still references storageKey (storage_key, url, or thumbnail_url).
func (r *PostgresReader) IsCreativeMediaReferenced(ctx context.Context, storageKey string) (bool, error) {
	return r.creativeMediaReferenced(ctx, storageKey)
}

func (r *PostgresReader) creativeMediaReferenced(ctx context.Context, storageKey string) (bool, error) {
	if storageKey == "" {
		return true, nil
	}
	if r == nil || r.pool == nil {
		return false, fmt.Errorf("promotion query: database is not configured")
	}
	var exists bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM promotion_creative_media_assets
			WHERE storage_key = $1
			   OR url = $1
			   OR right(url, length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in url) > 0
			   OR COALESCE(thumbnail_url, '') = $1
			   OR right(COALESCE(thumbnail_url, ''), length($1) + 1) = '/' || $1
			   OR position('/' || $1 || '?' in COALESCE(thumbnail_url, '')) > 0
		)
	`, storageKey).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("promotion query creative media reference: %w", err)
	}
	return exists, nil
}

// GetExternalAdCards batch-loads active creative projections with their first
// image/video media asset.
func (r *PostgresReader) GetExternalAdCards(
	ctx context.Context,
	creativeIDs []uuid.UUID,
) (map[uuid.UUID]ExternalAdCard, error) {
	out := make(map[uuid.UUID]ExternalAdCard, len(creativeIDs))
	if len(creativeIDs) == 0 {
		return out, nil
	}
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("promotion query: database is not configured")
	}
	rows, err := r.pool.Query(ctx, `
		SELECT cc.id, c.seller_id, cc.object_name, cc.description,
		       cc.normalized_destination_url, cc.cta_type,
		       a.url, a.media_type, a.thumbnail_url
		FROM promotion_contract_creatives cc
		JOIN promotion_contracts c ON c.id = cc.contract_id
		LEFT JOIN LATERAL (
			SELECT a2.url, a2.media_type, a2.thumbnail_url
			FROM promotion_contract_creative_media m
			JOIN promotion_creative_media_assets a2 ON a2.id = m.asset_id
			WHERE m.creative_id = cc.id
			  AND a2.media_type IN ('image', 'video')
			ORDER BY m.sort_order ASC, m.created_at ASC
			LIMIT 1
		) a ON true
		WHERE cc.id = ANY($1)
		  AND cc.status = 'active'
	`, creativeIDs)
	if err != nil {
		return nil, fmt.Errorf("promotion query external ad cards: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var card ExternalAdCard
		if err := rows.Scan(
			&card.ID, &card.SellerID, &card.Title, &card.Description,
			&card.ExternalURL, &card.CTAType,
			&card.MediaURL, &card.MediaType, &card.ThumbnailURL,
		); err != nil {
			return nil, fmt.Errorf("promotion query scan external ad card: %w", err)
		}
		out[card.ID] = card
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("promotion query iterate external ad cards: %w", err)
	}
	return out, nil
}
