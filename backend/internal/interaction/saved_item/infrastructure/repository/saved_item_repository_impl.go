package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/interaction/saved_item/entity"
	"github.com/hishumi/backend/internal/interaction/saved_item/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// savedItemRepositoryImpl implements the SavedItemRepository interface
type savedItemRepositoryImpl struct {
	db *db.DB
}

// NewSavedItemRepository creates a new SavedItemRepository
func NewSavedItemRepository(database *db.DB) repository.SavedItemRepository {
	return &savedItemRepositoryImpl{
		db: database,
	}
}

const (
	forSaleSavedPredicate = `fps.id IS NOT NULL AND fps.status = 'active' AND fps.visibility = 'public' AND fps.quantity_available > 0`
	auctionSavedPredicate = `a.id IS NOT NULL AND a.status = 'active'`
)

// Create creates a new saved item
func (r *savedItemRepositoryImpl) Create(ctx context.Context, item *entity.SavedItem) error {
	query := `
		INSERT INTO saved_items (id, user_id, target_type, target_id, intent_type, seller_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_id, target_type, target_id) DO NOTHING
	`

	_, err := r.db.Pool().Exec(ctx, query,
		item.ID,
		item.UserID,
		item.TargetType,
		item.TargetID,
		item.IntentType,
		item.SellerID,
		item.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to create saved item: %w", err)
	}

	return nil
}

// GetByUserAndTarget retrieves a specific saved item
func (r *savedItemRepositoryImpl) GetByUserAndTarget(ctx context.Context, userID uuid.UUID, targetType entity.TargetType, targetID uuid.UUID) (*entity.SavedItem, error) {
	query := `
		SELECT id, user_id, target_type, target_id, intent_type, seller_id, created_at
		FROM saved_items
		WHERE user_id = $1 AND target_type = $2 AND target_id = $3
	`

	item := &entity.SavedItem{}
	err := r.db.Pool().QueryRow(ctx, query, userID, targetType, targetID).Scan(
		&item.ID,
		&item.UserID,
		&item.TargetType,
		&item.TargetID,
		&item.IntentType,
		&item.SellerID,
		&item.CreatedAt,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get saved item: %w", err)
	}

	return item, nil
}

// Delete removes a saved item
func (r *savedItemRepositoryImpl) Delete(ctx context.Context, userID uuid.UUID, targetType entity.TargetType, targetID uuid.UUID) error {
	query := `
		DELETE FROM saved_items
		WHERE user_id = $1 AND target_type = $2 AND target_id = $3
	`

	_, err := r.db.Pool().Exec(ctx, query, userID, targetType, targetID)
	if err != nil {
		return fmt.Errorf("failed to delete saved item: %w", err)
	}

	return nil
}

// DeleteByType removes all saved items of a type for a user
func (r *savedItemRepositoryImpl) DeleteByType(ctx context.Context, userID uuid.UUID, targetType entity.TargetType) error {
	query := `
		DELETE FROM saved_items
		WHERE user_id = $1 AND target_type = $2
	`

	_, err := r.db.Pool().Exec(ctx, query, userID, targetType)
	if err != nil {
		return fmt.Errorf("failed to delete saved items by type: %w", err)
	}

	return nil
}

// DeleteAll removes all saved items for a user
func (r *savedItemRepositoryImpl) DeleteAll(ctx context.Context, userID uuid.UUID) error {
	query := `DELETE FROM saved_items WHERE user_id = $1`

	_, err := r.db.Pool().Exec(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("failed to delete all saved items: %w", err)
	}

	return nil
}

// Count returns the number of saved items visible in Saved for a user
func (r *savedItemRepositoryImpl) Count(ctx context.Context, userID uuid.UUID) (int, error) {
	query := `SELECT COUNT(*)
		FROM saved_items si
		LEFT JOIN for_sales fps ON si.target_id = fps.id AND si.target_type = 'for_sale'
		LEFT JOIN auctions a ON si.target_id = a.id AND si.target_type = 'auction'
		WHERE si.user_id = $1
		AND (
			(si.target_type = 'for_sale' AND ` + forSaleSavedPredicate + `)
			OR (si.target_type = 'auction' AND ` + auctionSavedPredicate + `)
		)`

	var count int
	err := r.db.Pool().QueryRow(ctx, query, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count saved items: %w", err)
	}

	return count, nil
}

// CountByType returns the number of saved items visible in Saved by type
func (r *savedItemRepositoryImpl) CountByType(ctx context.Context, userID uuid.UUID, targetType entity.TargetType) (int, error) {
	var query string
	switch targetType {
	case entity.TargetTypeForSale:
		query = `SELECT COUNT(*)
			FROM saved_items si
			LEFT JOIN for_sales fps ON si.target_id = fps.id
			WHERE si.user_id = $1 AND si.target_type = 'for_sale'
			AND ` + forSaleSavedPredicate
	case entity.TargetTypeAuction:
		query = `SELECT COUNT(*)
			FROM saved_items si
			LEFT JOIN auctions a ON si.target_id = a.id
			WHERE si.user_id = $1 AND si.target_type = 'auction'
			AND ` + auctionSavedPredicate
	default:
		return 0, fmt.Errorf("unknown saved item target type: %s", targetType)
	}

	var count int
	err := r.db.Pool().QueryRow(ctx, query, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count saved items by type: %w", err)
	}

	return count, nil
}

// GetByUserWithForSales retrieves saved forSales with forSale info.
//
// For Sale title/description/media live on products (canonical item
// authority); price/quantity/status live on for_sales (the former
// `fixed_price_sales` table, renamed by migration 000047). for_sales has no
// for_sale_type column. Visibility is read from the explicit For Sale
// visibility authority.
func (r *savedItemRepositoryImpl) GetByUserWithForSales(ctx context.Context, userID uuid.UUID) ([]*entity.SavedItemWithForSale, error) {
	query := `
		SELECT
			si.id, si.user_id, si.target_type, si.target_id, si.intent_type, si.seller_id, si.created_at,
			p.title as for_sale_title,
			fps.price_per_unit as for_sale_price,
			fps.inventory_model as inventory_model,
			fps.quantity_available as quantity_available,
			fps.status as for_sale_status,
			fps.visibility as for_sale_visibility,
			p.media_urls as media_urls
		FROM saved_items si
		LEFT JOIN for_sales fps ON si.target_id = fps.id
		LEFT JOIN products p ON p.id = fps.product_id
		WHERE si.user_id = $1 AND si.target_type = 'for_sale'
		AND ` + forSaleSavedPredicate + `
		ORDER BY si.created_at DESC
	`

	rows, err := r.db.Pool().Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get saved items with forSales: %w", err)
	}
	defer rows.Close()

	var items []*entity.SavedItemWithForSale
	for rows.Next() {
		item := &entity.SavedItemWithForSale{}
		var mediaRaw []byte
		err := rows.Scan(
			&item.ID,
			&item.UserID,
			&item.TargetType,
			&item.TargetID,
			&item.IntentType,
			&item.SellerID,
			&item.CreatedAt,
			&item.ForSaleTitle,
			&item.ForSalePrice,
			&item.InventoryModel,
			&item.QuantityAvailable,
			&item.ForSaleStatus,
			&item.ForSaleVisibility,
			&mediaRaw,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan saved item with forSale: %w", err)
		}
		item.MediaThumbnailURL = resolveSavedThumbnail(mediaRaw)
		items = append(items, item)
	}

	return items, nil
}

// GetByUserWithAuctions retrieves saved auctions with auction info
func (r *savedItemRepositoryImpl) GetByUserWithAuctions(ctx context.Context, userID uuid.UUID) ([]*entity.SavedItemWithAuction, error) {
	query := `
		SELECT
			si.id, si.user_id, si.target_type, si.target_id, si.intent_type, si.seller_id, si.created_at,
			p.title as auction_title,
			a.status as auction_status,
			a.start_price as start_price,
			a.current_bid as current_bid,
			a.end_at as end_at,
			p.media_urls as media_urls
		FROM saved_items si
		LEFT JOIN auctions a ON si.target_id = a.id
		LEFT JOIN products p ON p.id = a.product_id
		WHERE si.user_id = $1 AND si.target_type = 'auction'
		AND ` + auctionSavedPredicate + `
		ORDER BY si.created_at DESC
	`

	rows, err := r.db.Pool().Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get saved items with auctions: %w", err)
	}
	defer rows.Close()

	var items []*entity.SavedItemWithAuction
	for rows.Next() {
		item := &entity.SavedItemWithAuction{}
		var mediaRaw []byte
		err := rows.Scan(
			&item.ID,
			&item.UserID,
			&item.TargetType,
			&item.TargetID,
			&item.IntentType,
			&item.SellerID,
			&item.CreatedAt,
			&item.AuctionTitle,
			&item.AuctionStatus,
			&item.StartPrice,
			&item.CurrentBid,
			&item.EndAt,
			&mediaRaw,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan saved item with auction: %w", err)
		}
		item.MediaThumbnailURL = resolveSavedThumbnail(mediaRaw)
		items = append(items, item)
	}

	return items, nil
}

func resolveSavedThumbnail(raw []byte) *string {
	if len(raw) == 0 {
		return nil
	}
	var media []productentity.ProductMedia
	if err := json.Unmarshal(raw, &media); err != nil {
		return nil
	}
	thumbnail := commerceshared.ResolveReadableCardThumbnailURL(media)
	if thumbnail == "" {
		return nil
	}
	return &thumbnail
}
