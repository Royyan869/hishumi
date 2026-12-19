package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ForSaleRepository defines the interface for for_sale persistence.
// All stock mutations must use FOR UPDATE to prevent concurrent modifications.
//
// NOTE: public keyword search is NOT part of this domain. The canonical
// For Sale search authority lives in the Search domain
// (internal/discovery/search, GET /api/v1/search/for-sale).
type ForSaleRepository interface {
	// Create persists a new for_sale within a transaction.
	Create(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error

	// GetByID retrieves a for_sale by its ForSale UUID without locking (for read-only operations).
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.ForSale, error)

	// GetByProductID retrieves a for_sale by its Product UUID without locking (for read-only operations).
	// Used when only the Product UUID is available (e.g., from auction.product_id).
	GetByProductID(ctx context.Context, tx db.Tx, productID uuid.UUID) (*entity.ForSale, error)

	// GetForUpdate retrieves a for_sale with FOR UPDATE lock.
	// This prevents concurrent modifications and must be used within a transaction.
	// REQUIRED for all stock mutations.
	GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.ForSale, error)

	// Update persists mutable selling terms and lifecycle timestamps. Visibility
	// and recipient are changed only through Publish.
	Update(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error

	// Publish atomically persists the canonical private-to-public transition.
	Publish(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error

	// UpdateStock updates quantity and status atomically within a transaction.
	// Uses FOR UPDATE to prevent concurrent modifications.
	UpdateStock(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error

	// UpdateStatus updates only the status field within a transaction.
	UpdateStatus(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error

	// HealDeferredListings reactivates a seller's parked listings after the
	// primary origin becomes valid again. Set-based: only rows matching
	// seller_id AND status='deferred' move to active with the validated
	// origin stamped; sold_at is cleared (a healed row holds no terminal
	// transition) and updated_at refreshed. Withdrawn, sold, active, and
	// other sellers' rows are never touched. The search_rev BEFORE UPDATE
	// trigger advances on every healed row. Runs inside the caller's
	// transaction (address write), taking no new locks beyond the row
	// updates — the caller holds the seller advisory lock first.
	HealDeferredListings(ctx context.Context, tx db.Tx, sellerID uuid.UUID, provinceID, cityID string) error

	// SyncSellerOrigin projects a seller primary-address origin change onto
	// active For Sale rows (empty province/city clears the origin). Called by
	// the Commerce consumer of Identity's address-changed event; never by
	// Identity directly.
	SyncSellerOrigin(ctx context.Context, tx db.Tx, sellerID uuid.UUID, provinceID, cityID string) error

	// GetBySellerIDPaginated retrieves a seller's full history with
	// SQL-based pagination — OWNER-ONLY inventory authority. Never expose
	// this through a public/anon path; public seller pages must use
	// GetPublicBySellerID.
	GetBySellerIDPaginated(ctx context.Context, tx db.Tx, sellerID uuid.UUID, limit, offset int, includeWithdrawn bool) ([]*entity.ForSale, error)

	// GetPublicBySellerID retrieves publicly discoverable (active + in-stock)
	// for_sales of one seller for the public browsable seller page. Read-only.
	// This is NOT the seller-inventory query (use GetBySellerIDPaginated).
	GetPublicBySellerID(ctx context.Context, tx db.Tx, sellerID uuid.UUID, limit, offset int) ([]*entity.ForSale, error)

	// GetPublic retrieves public discoverable for_sales: active + in-stock
	// (quantity_available > 0) + seller account visible (read-only).
	GetPublic(ctx context.Context, tx db.Tx, limit, offset int) ([]*entity.ForSale, error)

	// CountPublic is the honest page-metadata companion of GetPublic: the
	// number of rows matching the EXACT same eligibility predicate. It is
	// viewer-independent (per-viewer block filtering happens after the page
	// is fetched), so it is the eligible catalogue size, never a page length.
	CountPublic(ctx context.Context, tx db.Tx) (int, error)

	// CountPublicBySellerID mirrors GetPublicBySellerID's predicate.
	CountPublicBySellerID(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (int, error)

	// CountBySellerIDPaginated mirrors GetBySellerIDPaginated's predicate
	// (owner inventory; withdrawn included only when asked).
	CountBySellerIDPaginated(ctx context.Context, tx db.Tx, sellerID uuid.UUID, includeWithdrawn bool) (int, error)
}
