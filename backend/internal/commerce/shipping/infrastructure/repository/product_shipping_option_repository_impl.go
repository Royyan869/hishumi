package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/shipping/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ProductShippingSetupRepositoryImpl handles product-shipping link persistence using pgx-based DB layer.
type ProductShippingSetupRepositoryImpl struct {
	optionRepo ShippingSetupRepository
}

// NewProductShippingSetupRepository creates a new ProductShippingSetupRepository.
func NewProductShippingSetupRepository(
	optionRepo ShippingSetupRepository,
) ProductShippingSetupRepository {
	return &ProductShippingSetupRepositoryImpl{
		optionRepo: optionRepo,
	}
}

// Create persists a new product-shipping link within a transaction.
func (r *ProductShippingSetupRepositoryImpl) Create(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
	shippingSetupID uuid.UUID,
	sortOrder int,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO product_shipping_options (product_id, shipping_option_id, sort_order, created_at)
		VALUES ($1, $2, $3, NOW())
	`, productID, shippingSetupID, sortOrder)

	if err != nil {
		return fmt.Errorf("create product shipping option failed: %w", err)
	}

	return nil
}

// Delete removes a product-shipping link within a transaction.
func (r *ProductShippingSetupRepositoryImpl) Delete(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
	shippingSetupID uuid.UUID,
) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM product_shipping_options
		WHERE product_id = $1 AND shipping_option_id = $2
	`, productID, shippingSetupID)

	if err != nil {
		return fmt.Errorf("delete product shipping option failed: %w", err)
	}

	return nil
} //	GetByProduct retrieves all shipping options linked to a product.
func (r *ProductShippingSetupRepositoryImpl) GetByProduct(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
) ([]*entity.ShippingSetup, error) {
	rows, err := tx.Query(ctx, `
		SELECT so.id, so.seller_id, so.name, so.transport_type, so.internal_purpose,
		       so.is_active, so.created_at, so.updated_at
		FROM shipping_options so
		INNER JOIN product_shipping_options pso ON so.id = pso.shipping_option_id
		WHERE pso.product_id = $1
		ORDER BY pso.sort_order
	`, productID)
	if err != nil {
		return nil, fmt.Errorf("get shipping options by product failed: %w", err)
	}
	defer rows.Close()

	var options []*entity.ShippingSetup
	for rows.Next() {
		var id, sellerID uuid.UUID
		var name string
		var transportType string
		var internalPurpose string
		var isActive bool
		var createdAt, updatedAt time.Time

		err := rows.Scan(
			&id, &sellerID, &name, &transportType, &internalPurpose,
			&isActive, &createdAt, &updatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan shipping option failed: %w", err)
		}

		options = append(options, &entity.ShippingSetup{
			ID:              id,
			SellerID:        sellerID,
			Name:            name,
			TransportType:   entity.TransportType(transportType),
			InternalPurpose: internalPurpose,
			IsActive:        isActive,
			CreatedAt:       createdAt,
			UpdatedAt:       updatedAt,
		})
	}

	return options, nil
}

// DeleteByProduct removes all shipping links for a product.
func (r *ProductShippingSetupRepositoryImpl) DeleteByProduct(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
) error {
	_, err := tx.Exec(ctx, `DELETE FROM product_shipping_options WHERE product_id = $1`, productID)
	if err != nil {
		return fmt.Errorf("delete product shipping options by product failed: %w", err)
	}
	return nil
}

// DeleteByShippingSetup removes all product links for a shipping option.
func (r *ProductShippingSetupRepositoryImpl) DeleteByShippingSetup(
	ctx context.Context,
	tx db.Tx,
	shippingSetupID uuid.UUID,
) error {
	_, err := tx.Exec(ctx, `DELETE FROM product_shipping_options WHERE shipping_option_id = $1`, shippingSetupID)
	if err != nil {
		return fmt.Errorf("delete product shipping options by shipping option failed: %w", err)
	}
	return nil
}

// CreateBulk creates multiple product-shipping links within a transaction.
func (r *ProductShippingSetupRepositoryImpl) CreateBulk(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
	shippingSetupIDs []uuid.UUID,
) error {
	if len(shippingSetupIDs) == 0 {
		return nil
	}

	// Build bulk insert query
	for i, optionID := range shippingSetupIDs {
		_, err := tx.Exec(ctx, `
			INSERT INTO product_shipping_options (product_id, shipping_option_id, sort_order, created_at)
			VALUES ($1, $2, $3, NOW())
		`, productID, optionID, i)
		if err != nil {
			return fmt.Errorf("create product shipping options failed: %w", err)
		}
	}

	return nil
}

// CountByProduct counts the number of shipping options linked to a product.
func (r *ProductShippingSetupRepositoryImpl) CountByProduct(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
) (int64, error) {
	var count int64
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM product_shipping_options
		WHERE product_id = $1
	`, productID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count shipping options for product failed: %w", err)
	}
	return count, nil
}

// CountLinksByShippingSetup counts how many selling surfaces link a shipping option.
// Delete-guard source of truth: any link (regardless of surface status) blocks
// hard deletion, because order history snapshots reference the option.
func (r *ProductShippingSetupRepositoryImpl) CountLinksByShippingSetup(
	ctx context.Context,
	tx db.Tx,
	shippingSetupID uuid.UUID,
) (int64, error) {
	var count int64
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM product_shipping_options
		WHERE shipping_option_id = $1
	`, shippingSetupID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count product links for shipping option failed: %w", err)
	}
	return count, nil
}
