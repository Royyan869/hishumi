package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ProductRepository defines persistence operations for canonical product rows.
type ProductRepository interface {
	Create(ctx context.Context, tx db.Tx, product *entity.Product) error
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Product, error)
	Update(ctx context.Context, tx db.Tx, product *entity.Product) error

	// ClaimSellingSurface atomically claims a selling surface for a Product.
	// Uses SELECT ... FOR UPDATE to serialize concurrent transactions.
	// Returns error if the Product is already attached to any surface.
	ClaimSellingSurface(ctx context.Context, tx db.Tx, productID uuid.UUID, surface entity.SellingSurface) error

	// GetVarietyDisplayName returns the master varieties.display_name for id.
	// Errors when the master row does not exist — invalid variety_id is
	// rejected, never silently treated as custom.
	GetVarietyDisplayName(ctx context.Context, tx db.Tx, varietyID uuid.UUID) (string, error)

	// ListActiveVarieties returns the active master catalog ordered by
	// sort_order then display_name. Used by GET /api/v1/varieties.
	ListActiveVarieties(ctx context.Context, tx db.Tx) ([]entity.VarietyMaster, error)
}
