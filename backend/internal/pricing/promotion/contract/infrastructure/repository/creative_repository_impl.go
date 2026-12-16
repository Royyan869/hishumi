package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepo "github.com/hishumi/backend/internal/pricing/promotion/contract/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// CreativeRepositoryImpl persists campaign creatives and media assets.
type CreativeRepositoryImpl struct{}

func NewCreativeRepository() *CreativeRepositoryImpl { return &CreativeRepositoryImpl{} }

var _ contractRepo.CreativeRepository = (*CreativeRepositoryImpl)(nil)

const creativeColumns = `
	id, contract_id, object_name, headline, description, cta_type,
	destination_url, normalized_destination_url, content_hash, status,
	invalid_reason, invalidated_at, invalidated_by, created_at, updated_at`

func (r *CreativeRepositoryImpl) CreateCreative(ctx context.Context, tx db.Tx, c *entity.Creative) error {
	if c == nil {
		return fmt.Errorf("creative is nil")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO promotion_contract_creatives (
			id, contract_id, object_name, headline, description, cta_type,
			destination_url, normalized_destination_url, content_hash, status,
			invalid_reason, invalidated_at, invalidated_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`, c.ID, c.ContractID, c.ObjectName, c.Headline, c.Description, string(c.CTAType),
		c.DestinationURL, c.NormalizedDestinationURL, c.ContentHash, string(c.Status),
		c.InvalidReason, c.InvalidatedAt, c.InvalidatedBy, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return fmt.Errorf("create promotion creative failed: %w", err)
	}
	return nil
}

func (r *CreativeRepositoryImpl) GetCreativeByContract(ctx context.Context, tx db.Tx, contractID uuid.UUID) (*entity.Creative, error) {
	return r.scanCreative(ctx, tx, `contract_id`, contractID, false)
}

func (r *CreativeRepositoryImpl) GetCreativeForUpdateByContract(ctx context.Context, tx db.Tx, contractID uuid.UUID) (*entity.Creative, error) {
	return r.scanCreative(ctx, tx, `contract_id`, contractID, true)
}

func (r *CreativeRepositoryImpl) GetCreativeByID(ctx context.Context, tx db.Tx, creativeID uuid.UUID) (*entity.Creative, error) {
	return r.scanCreative(ctx, tx, `id`, creativeID, false)
}

func (r *CreativeRepositoryImpl) scanCreative(ctx context.Context, tx db.Tx, field string, value uuid.UUID, forUpdate bool) (*entity.Creative, error) {
	query := `SELECT ` + creativeColumns + ` FROM promotion_contract_creatives WHERE ` + field + ` = $1`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	var c entity.Creative
	var cta, status string
	err := tx.QueryRow(ctx, query, value).Scan(
		&c.ID, &c.ContractID, &c.ObjectName, &c.Headline, &c.Description, &cta,
		&c.DestinationURL, &c.NormalizedDestinationURL, &c.ContentHash, &status,
		&c.InvalidReason, &c.InvalidatedAt, &c.InvalidatedBy, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get promotion creative failed: %w", err)
	}
	c.CTAType = entity.CTAType(cta)
	c.Status = entity.CreativeStatus(status)
	return &c, nil
}

func (r *CreativeRepositoryImpl) UpdateCreativeStatus(ctx context.Context, tx db.Tx, c *entity.Creative) error {
	if c == nil {
		return fmt.Errorf("creative is nil")
	}
	tag, err := tx.Exec(ctx, `
		UPDATE promotion_contract_creatives
		SET status = $2, invalid_reason = $3, invalidated_at = $4, invalidated_by = $5, updated_at = clock_timestamp()
		WHERE id = $1
	`, c.ID, string(c.Status), c.InvalidReason, c.InvalidatedAt, c.InvalidatedBy)
	if err != nil {
		return fmt.Errorf("update promotion creative status: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("promotion creative not found: %s", c.ID)
	}
	return nil
}

func (r *CreativeRepositoryImpl) GetAssetByStorageKey(ctx context.Context, tx db.Tx, storageKey string) (*entity.CreativeMediaAsset, error) {
	if storageKey == "" {
		return nil, fmt.Errorf("storage_key required")
	}
	var a entity.CreativeMediaAsset
	var mediaType string
	var metadata []byte
	err := tx.QueryRow(ctx, `
		SELECT id, owner_user_id, media_type, storage_key, url, thumbnail_url, metadata, origin, created_at
		FROM promotion_creative_media_assets
		WHERE storage_key = $1
	`, storageKey).Scan(&a.ID, &a.OwnerUserID, &mediaType, &a.StorageKey, &a.URL, &a.ThumbnailURL, &metadata, &a.Origin, &a.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get creative media asset: %w", err)
	}
	a.MediaType = promoentity.ExternalProductMediaType(mediaType)
	if len(metadata) > 0 {
		a.Metadata = json.RawMessage(metadata)
	}
	return &a, nil
}

func (r *CreativeRepositoryImpl) CreateAsset(ctx context.Context, tx db.Tx, a *entity.CreativeMediaAsset) error {
	if a == nil {
		return fmt.Errorf("creative media asset is nil")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO promotion_creative_media_assets (
			id, owner_user_id, media_type, storage_key, url, thumbnail_url, metadata, origin, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, a.ID, a.OwnerUserID, string(a.MediaType), a.StorageKey, a.URL, a.ThumbnailURL, a.Metadata, a.Origin, a.CreatedAt)
	if err != nil {
		return fmt.Errorf("create creative media asset: %w", err)
	}
	return nil
}

func (r *CreativeRepositoryImpl) AddCreativeMedia(ctx context.Context, tx db.Tx, m *entity.CreativeMedia) error {
	if m == nil {
		return fmt.Errorf("creative media is nil")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO promotion_contract_creative_media (id, creative_id, asset_id, sort_order, created_at)
		VALUES ($1,$2,$3,$4,$5)
	`, m.ID, m.CreativeID, m.AssetID, m.SortOrder, m.CreatedAt)
	if err != nil {
		return fmt.Errorf("associate creative media: %w", err)
	}
	return nil
}

func (r *CreativeRepositoryImpl) ListCreativeMedia(ctx context.Context, tx db.Tx, creativeID uuid.UUID) ([]*entity.CreativeMedia, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, creative_id, asset_id, sort_order, created_at
		FROM promotion_contract_creative_media
		WHERE creative_id = $1
		ORDER BY sort_order ASC, created_at ASC
	`, creativeID)
	if err != nil {
		return nil, fmt.Errorf("list creative media: %w", err)
	}
	defer rows.Close()
	var out []*entity.CreativeMedia
	for rows.Next() {
		var m entity.CreativeMedia
		if err := rows.Scan(&m.ID, &m.CreativeID, &m.AssetID, &m.SortOrder, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan creative media: %w", err)
		}
		out = append(out, &m)
	}
	return out, rows.Err()
}

func (r *CreativeRepositoryImpl) ListCreativeAssetsInOrder(ctx context.Context, tx db.Tx, creativeID uuid.UUID) ([]*entity.CreativeMediaAsset, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.id, a.owner_user_id, a.media_type, a.storage_key, a.url, a.thumbnail_url,
		       a.metadata, a.origin, a.created_at
		FROM promotion_contract_creative_media m
		JOIN promotion_creative_media_assets a ON a.id = m.asset_id
		WHERE m.creative_id = $1
		ORDER BY m.sort_order ASC, m.created_at ASC
	`, creativeID)
	if err != nil {
		return nil, fmt.Errorf("list creative assets: %w", err)
	}
	defer rows.Close()
	var out []*entity.CreativeMediaAsset
	for rows.Next() {
		var a entity.CreativeMediaAsset
		var mediaType string
		var metadata []byte
		if err := rows.Scan(&a.ID, &a.OwnerUserID, &mediaType, &a.StorageKey, &a.URL, &a.ThumbnailURL, &metadata, &a.Origin, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan creative asset: %w", err)
		}
		a.MediaType = promoentity.ExternalProductMediaType(mediaType)
		if len(metadata) > 0 {
			a.Metadata = json.RawMessage(metadata)
		}
		out = append(out, &a)
	}
	return out, rows.Err()
}

func (r *CreativeRepositoryImpl) CreativeHasActiveMedia(ctx context.Context, tx db.Tx, creativeID uuid.UUID) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM promotion_contract_creative_media m
			JOIN promotion_creative_media_assets a ON a.id = m.asset_id
			WHERE m.creative_id = $1
			  AND a.media_type IN ('image','video')
		)
	`, creativeID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check creative media: %w", err)
	}
	return exists, nil
}
