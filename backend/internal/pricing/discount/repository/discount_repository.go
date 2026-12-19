package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
)

// DiscountRepository defines the interface for discount persistence operations.
type DiscountRepository interface {
	// Create creates a new discount.
	Create(ctx context.Context, tx db.Tx, discount *entity.Discount) error

	// Update updates an existing discount.
	Update(ctx context.Context, tx db.Tx, discount *entity.Discount) error

	// GetByID retrieves a discount by ID.
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Discount, error)

	// GetByIDForUpdate retrieves a discount by ID with a row lock
	// (SELECT ... FOR UPDATE). Update flows MUST use this so the immutability
	// check and the write observe a single serialized discount row: a concurrent
	// order recording usage (which UPDATEs the same row) cannot interleave
	// between "read current_usage_count" and "write immutable fields".
	GetByIDForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Discount, error)

	// GetByCode retrieves a discount by its canonical (ASCII TRIM + ASCII UPPER) code.
	GetByCode(ctx context.Context, tx db.Tx, code string) (*entity.Discount, error)

	// GetBySeller retrieves all discounts for a specific seller.
	GetBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID) ([]*entity.Discount, error)

	// ListActive retrieves all currently active discounts.
	ListActive(ctx context.Context, tx db.Tx) ([]*entity.Discount, error)

	// Deactivate marks a discount as inactive.
	Deactivate(ctx context.Context, tx db.Tx, id uuid.UUID) error

	// RecordUsage records a usage of a discount and increments usage count.
	// This should be called within the same transaction as order creation.
	RecordUsage(ctx context.Context, tx db.Tx, usage *entity.DiscountUsage) error

	// IncrementUsageCount increments the current_usage_count for a discount.
	IncrementUsageCount(ctx context.Context, tx db.Tx, discountID uuid.UUID) error

	// GetUsageByUserAndOrder retrieves usage record for a specific user and order.
	// Useful for idempotency checks.
	GetUsageByUserAndOrder(ctx context.Context, tx db.Tx, userID, orderID uuid.UUID) (*entity.DiscountUsage, error)

	// ReleaseUsage removes a usage row for the given user+order and decrements
	// the discount counter once. Idempotent: returns false when no usage existed.
	ReleaseUsage(ctx context.Context, tx db.Tx, discountID, userID, orderID uuid.UUID) (bool, error)
}
