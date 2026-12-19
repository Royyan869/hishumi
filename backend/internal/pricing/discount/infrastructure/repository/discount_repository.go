package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// DiscountRepositoryImpl implements DiscountRepository using PostgreSQL.
type DiscountRepositoryImpl struct{}

// NewDiscountRepository creates a DiscountRepositoryImpl.
func NewDiscountRepository() *DiscountRepositoryImpl {
	return &DiscountRepositoryImpl{}
}

// Create creates a new discount.
func (r *DiscountRepositoryImpl) Create(ctx context.Context, tx db.Tx, discount *entity.Discount) error {
	if err := entity.ValidateDiscountCode(discount.Code); err != nil {
		return err
	}
	query := `
		INSERT INTO discounts (
			id, code, description, type, value, min_purchase, applies_to, seller_id,
			valid_until, total_usage_limit, current_usage_count,
			is_active, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8,
			$9, $10, $11,
			$12, $13, $14
		)
	`

	_, err := tx.Exec(ctx, query,
		discount.ID,
		discount.Code,
		discount.Description,
		discount.Type,
		discount.Value,
		discount.MinPurchase,
		discount.AppliesTo,
		discount.SellerID,
		discount.ValidUntil,
		discount.TotalUsageLimit,
		discount.CurrentUsageCount,
		discount.IsActive,
		discount.CreatedAt,
		discount.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to insert discount: %w", err)
	}

	return nil
}

// Update updates an existing discount.
func (r *DiscountRepositoryImpl) Update(ctx context.Context, tx db.Tx, discount *entity.Discount) error {
	if err := entity.ValidateDiscountCode(discount.Code); err != nil {
		return err
	}
	query := `
		UPDATE discounts SET
			code = $2,
			description = $3,
			type = $4,
			value = $5,
			min_purchase = $6,
			applies_to = $7,
			seller_id = $8,
			valid_until = $9,
			total_usage_limit = $10,
			current_usage_count = $11,
			is_active = $12,
			updated_at = $13
		WHERE id = $1
	`

	result, err := tx.Exec(ctx, query,
		discount.ID,
		discount.Code,
		discount.Description,
		discount.Type,
		discount.Value,
		discount.MinPurchase,
		discount.AppliesTo,
		discount.SellerID,
		discount.ValidUntil,
		discount.TotalUsageLimit,
		discount.CurrentUsageCount,
		discount.IsActive,
		discount.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to update discount: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("discount not found: id=%s", discount.ID)
	}

	return nil
}

// GetByID retrieves a discount by ID.
func (r *DiscountRepositoryImpl) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Discount, error) {
	query := `
		SELECT id, code, description, type, value, min_purchase, applies_to, seller_id,
		       valid_until, total_usage_limit, current_usage_count,
		       is_active, created_at, updated_at
		FROM discounts
		WHERE id = $1
	`

	var discount entity.Discount
	err := tx.QueryRow(ctx, query, id).Scan(
		&discount.ID,
		&discount.Code,
		&discount.Description,
		&discount.Type,
		&discount.Value,
		&discount.MinPurchase,
		&discount.AppliesTo,
		&discount.SellerID,
		&discount.ValidUntil,
		&discount.TotalUsageLimit,
		&discount.CurrentUsageCount,
		&discount.IsActive,
		&discount.CreatedAt,
		&discount.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query discount: %w", err)
	}

	return &discount, nil
}

// GetByIDForUpdate retrieves a discount by ID with a row lock
// (SELECT ... FOR UPDATE). Update flows use this so the immutability check and
// the subsequent write observe one serialized row: a concurrent order recording
// usage cannot commit between "read current_usage_count" and "write".
func (r *DiscountRepositoryImpl) GetByIDForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Discount, error) {
	query := `
		SELECT id, code, description, type, value, min_purchase, applies_to, seller_id,
		       valid_until, total_usage_limit, current_usage_count,
		       is_active, created_at, updated_at
		FROM discounts
		WHERE id = $1
		FOR UPDATE
	`

	var discount entity.Discount
	err := tx.QueryRow(ctx, query, id).Scan(
		&discount.ID,
		&discount.Code,
		&discount.Description,
		&discount.Type,
		&discount.Value,
		&discount.MinPurchase,
		&discount.AppliesTo,
		&discount.SellerID,
		&discount.ValidUntil,
		&discount.TotalUsageLimit,
		&discount.CurrentUsageCount,
		&discount.IsActive,
		&discount.CreatedAt,
		&discount.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query discount for update: %w", err)
	}

	return &discount, nil
}

// GetByCode retrieves a discount by its canonical code.
//
// The caller must pass the canonical (ASCII TRIM + ASCII UPPERCASE) code;
// DiscountService canonicalizes and validates lookup input before calling.
// Equality on `code` uses the plain unique index, and the CHECK constraint on
// the column guarantees every stored row is already canonical.
func (r *DiscountRepositoryImpl) GetByCode(ctx context.Context, tx db.Tx, code string) (*entity.Discount, error) {
	if err := entity.ValidateDiscountCode(code); err != nil {
		return nil, err
	}
	query := `
		SELECT id, code, description, type, value, min_purchase, applies_to, seller_id,
		       valid_until, total_usage_limit, current_usage_count,
		       is_active, created_at, updated_at
		FROM discounts
		WHERE code = $1
	`

	var discount entity.Discount
	err := tx.QueryRow(ctx, query, code).Scan(
		&discount.ID,
		&discount.Code,
		&discount.Description,
		&discount.Type,
		&discount.Value,
		&discount.MinPurchase,
		&discount.AppliesTo,
		&discount.SellerID,
		&discount.ValidUntil,
		&discount.TotalUsageLimit,
		&discount.CurrentUsageCount,
		&discount.IsActive,
		&discount.CreatedAt,
		&discount.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query discount by code: %w", err)
	}

	return &discount, nil
}

// GetBySeller retrieves all discounts for a specific seller.
func (r *DiscountRepositoryImpl) GetBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID) ([]*entity.Discount, error) {
	query := `
		SELECT id, code, description, type, value, min_purchase, applies_to, seller_id,
		       valid_until, total_usage_limit, current_usage_count,
		       is_active, created_at, updated_at
		FROM discounts
		WHERE seller_id = $1
		ORDER BY created_at DESC
	`

	rows, err := tx.Query(ctx, query, sellerID)
	if err != nil {
		return nil, fmt.Errorf("failed to query seller discounts: %w", err)
	}
	defer rows.Close()

	var discounts []*entity.Discount
	for rows.Next() {
		var discount entity.Discount
		if err := rows.Scan(
			&discount.ID,
			&discount.Code,
			&discount.Description,
			&discount.Type,
			&discount.Value,
			&discount.MinPurchase,
			&discount.AppliesTo,
			&discount.SellerID,
			&discount.ValidUntil,
			&discount.TotalUsageLimit,
			&discount.CurrentUsageCount,
			&discount.IsActive,
			&discount.CreatedAt,
			&discount.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan discount: %w", err)
		}
		discounts = append(discounts, &discount)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("error iterating discounts: %w", rows.Err())
	}

	return discounts, nil
}

// ListActive retrieves all currently active discounts.
func (r *DiscountRepositoryImpl) ListActive(ctx context.Context, tx db.Tx) ([]*entity.Discount, error) {
	query := `
		SELECT id, code, description, type, value, min_purchase, applies_to, seller_id,
		       valid_until, total_usage_limit, current_usage_count,
		       is_active, created_at, updated_at
		FROM discounts
		WHERE is_active = true
		  AND NOW() <= valid_until
		ORDER BY created_at DESC
	`

	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query active discounts: %w", err)
	}
	defer rows.Close()

	var discounts []*entity.Discount
	for rows.Next() {
		var discount entity.Discount
		if err := rows.Scan(
			&discount.ID,
			&discount.Code,
			&discount.Description,
			&discount.Type,
			&discount.Value,
			&discount.MinPurchase,
			&discount.AppliesTo,
			&discount.SellerID,
			&discount.ValidUntil,
			&discount.TotalUsageLimit,
			&discount.CurrentUsageCount,
			&discount.IsActive,
			&discount.CreatedAt,
			&discount.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan discount: %w", err)
		}
		discounts = append(discounts, &discount)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("error iterating discounts: %w", rows.Err())
	}

	return discounts, nil
}

// Deactivate marks a discount as inactive.
func (r *DiscountRepositoryImpl) Deactivate(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	query := `
		UPDATE discounts
		SET is_active = false, updated_at = NOW()
		WHERE id = $1
	`
	result, err := tx.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to deactivate discount: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("discount not found: id=%s", id)
	}
	return nil
}

// RecordUsage records a usage of a discount.
func (r *DiscountRepositoryImpl) RecordUsage(ctx context.Context, tx db.Tx, usage *entity.DiscountUsage) error {
	query := `
		INSERT INTO discount_usages (id, discount_id, user_id, order_id, used_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	_, err := tx.Exec(ctx, query,
		usage.ID,
		usage.DiscountID,
		usage.UserID,
		usage.OrderID,
		usage.UsedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to record discount usage: %w", err)
	}
	return nil
}

// IncrementUsageCount increments the current_usage_count for a discount.
func (r *DiscountRepositoryImpl) IncrementUsageCount(ctx context.Context, tx db.Tx, discountID uuid.UUID) error {
	query := `SELECT total_usage_limit, current_usage_count, code FROM discounts WHERE id = $1`
	var totalLimit int
	var currentCount int
	var code string
	if err := tx.QueryRow(ctx, query, discountID).Scan(&totalLimit, &currentCount, &code); err != nil {
		return fmt.Errorf("failed to get discount: %w", err)
	}

	if totalLimit > 0 && currentCount >= totalLimit {
		return &entity.DiscountUsageLimitExceededError{
			Code:         code,
			UsageLimit:   totalLimit,
			CurrentUsage: currentCount,
		}
	}

	var updateQuery string
	if totalLimit > 0 {
		updateQuery = `
			UPDATE discounts
			SET current_usage_count = current_usage_count + 1, updated_at = NOW()
			WHERE id = $1 AND current_usage_count < $2
		`
		result, err := tx.Exec(ctx, updateQuery, discountID, totalLimit)
		if err != nil {
			return fmt.Errorf("failed to increment usage count: %w", err)
		}
		if result.RowsAffected() == 0 {
			return &entity.DiscountUsageLimitExceededError{
				Code:         code,
				UsageLimit:   totalLimit,
				CurrentUsage: currentCount,
			}
		}
	} else {
		updateQuery = `
			UPDATE discounts
			SET current_usage_count = current_usage_count + 1, updated_at = NOW()
			WHERE id = $1
		`
		result, err := tx.Exec(ctx, updateQuery, discountID)
		if err != nil {
			return fmt.Errorf("failed to increment usage count: %w", err)
		}
		if result.RowsAffected() == 0 {
			return fmt.Errorf("discount not found: id=%s", discountID)
		}
	}

	return nil
}

// ReleaseUsage removes the usage row for (discountID, userID, orderID) and
// decrements the discount counter exactly once. Idempotent on retry.
func (r *DiscountRepositoryImpl) ReleaseUsage(ctx context.Context, tx db.Tx, discountID, userID, orderID uuid.UUID) (bool, error) {
	tag, err := tx.Exec(ctx, `
		DELETE FROM discount_usages
		WHERE discount_id = $1 AND user_id = $2 AND order_id = $3
	`, discountID, userID, orderID)
	if err != nil {
		return false, fmt.Errorf("failed to delete discount usage: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE discounts
		SET current_usage_count = GREATEST(current_usage_count - 1, 0),
		    updated_at = NOW()
		WHERE id = $1
	`, discountID); err != nil {
		return false, fmt.Errorf("failed to decrement discount usage count: %w", err)
	}
	return true, nil
}

// GetUsageByUserAndOrder retrieves usage record for a specific user and order.
func (r *DiscountRepositoryImpl) GetUsageByUserAndOrder(ctx context.Context, tx db.Tx, userID, orderID uuid.UUID) (*entity.DiscountUsage, error) {
	query := `
		SELECT id, discount_id, user_id, order_id, used_at
		FROM discount_usages
		WHERE user_id = $1 AND order_id = $2
	`
	var usage entity.DiscountUsage
	err := tx.QueryRow(ctx, query, userID, orderID).Scan(
		&usage.ID,
		&usage.DiscountID,
		&usage.UserID,
		&usage.OrderID,
		&usage.UsedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query discount usage: %w", err)
	}
	return &usage, nil
}
