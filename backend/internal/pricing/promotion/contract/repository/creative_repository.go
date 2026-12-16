package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
)

// CreativeRepository persists the campaign-owned External creative, immutable
// media assets, and ordered associations.
type CreativeRepository interface {
	CreateCreative(ctx context.Context, tx db.Tx, creative *entity.Creative) error
	GetCreativeByContract(ctx context.Context, tx db.Tx, contractID uuid.UUID) (*entity.Creative, error)
	GetCreativeForUpdateByContract(ctx context.Context, tx db.Tx, contractID uuid.UUID) (*entity.Creative, error)
	GetCreativeByID(ctx context.Context, tx db.Tx, creativeID uuid.UUID) (*entity.Creative, error)
	UpdateCreativeStatus(ctx context.Context, tx db.Tx, creative *entity.Creative) error

	// GetAssetByStorageKey returns nil when the storage key is not yet attached.
	GetAssetByStorageKey(ctx context.Context, tx db.Tx, storageKey string) (*entity.CreativeMediaAsset, error)
	CreateAsset(ctx context.Context, tx db.Tx, asset *entity.CreativeMediaAsset) error
	AddCreativeMedia(ctx context.Context, tx db.Tx, media *entity.CreativeMedia) error
	ListCreativeMedia(ctx context.Context, tx db.Tx, creativeID uuid.UUID) ([]*entity.CreativeMedia, error)
	ListCreativeAssetsInOrder(ctx context.Context, tx db.Tx, creativeID uuid.UUID) ([]*entity.CreativeMediaAsset, error)
	CreativeHasActiveMedia(ctx context.Context, tx db.Tx, creativeID uuid.UUID) (bool, error)
}
