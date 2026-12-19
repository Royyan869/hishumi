package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	entity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	for_saleRepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	sharedpkg "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/jackc/pgx/v5"
)

// ForSaleRepositoryImpl persists canonical For Sale rows.
// Strict surface persistence — Product is handled by ProductRepository via ForSaleService.
type ForSaleRepositoryImpl struct{}

// NewForSaleRepository creates a new For Sale repository.
func NewForSaleRepository() *ForSaleRepositoryImpl {
	return &ForSaleRepositoryImpl{}
}

func (r *ForSaleRepositoryImpl) Create(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error {
	if for_sale == nil {
		return fmt.Errorf("for_sale is nil")
	}
	if for_sale.ProductID == uuid.Nil {
		return fmt.Errorf("product id is required: ForSale must be created with a Product already persisted via ProductRepository")
	}
	if for_sale.ID == uuid.Nil {
		for_sale.ID = uuid.New()
	}
	if err := for_sale.Visibility.ValidateRecipient(for_sale.RecipientBuyerID); err != nil {
		return err
	}
	return r.insertForSaleRow(ctx, tx, for_sale)
}

// insertForSaleRow persists the for_sales row.
func (r *ForSaleRepositoryImpl) insertForSaleRow(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error {
	if for_sale.ID == uuid.Nil {
		for_sale.ID = uuid.New()
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO for_sales (
			id, product_id, seller_id, price_per_unit, negotiation_enabled,
			status, visibility, recipient_buyer_id, published_at, sold_at, withdrawn_at,
			inventory_model, quantity_available,
			province_id, city_id,
			lifecycle_seq,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
	`,
		for_sale.ID,
		for_sale.ProductID,
		for_sale.SellerID,
		for_sale.PricePerUnit.Int64(),
		for_sale.NegotiationEnabled,
		string(for_sale.Status),
		string(for_sale.Visibility),
		for_sale.RecipientBuyerID,
		for_sale.PublishedAt,
		for_sale.SoldAt,
		for_sale.WithdrawnAt,
		string(for_sale.InventoryModel),
		for_sale.QuantityAvailable,
		for_sale.ProvinceID,
		for_sale.CityID,
		for_sale.LifecycleSequence,
		for_sale.CreatedAt,
		for_sale.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create For Sale failed: %w", err)
	}
	return nil
}

func (r *ForSaleRepositoryImpl) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.ForSale, error) {
	row := tx.QueryRow(ctx, joinedSaleByIDQuery(), id)
	return scanJoinedSale(row)
}

func (r *ForSaleRepositoryImpl) GetByProductID(ctx context.Context, tx db.Tx, productID uuid.UUID) (*entity.ForSale, error) {
	row := tx.QueryRow(ctx, joinedSaleByProductIDQuery(), productID)
	sale, err := scanJoinedSale(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: product %s", entity.ErrForSaleNotFound, productID)
		}
		return nil, fmt.Errorf("get for_sale by product id failed: %w", err)
	}
	return sale, nil
}

func (r *ForSaleRepositoryImpl) GetForUpdate(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.ForSale, error) {
	row := tx.QueryRow(ctx, joinedSaleByIDQuery()+" FOR UPDATE OF fps, p", id)
	sale, err := scanJoinedSale(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Preserve the underlying no-rows identity as well: lifecycle
			// consumers still branch on pgx.ErrNoRows for a deleted surface.
			return nil, fmt.Errorf("%w: id %s: %w", entity.ErrForSaleNotFound, id, err)
		}
		return nil, err
	}
	return sale, nil
}

func (r *ForSaleRepositoryImpl) Update(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error {
	if for_sale == nil {
		return fmt.Errorf("for_sale is nil")
	}
	if for_sale.ProductID == uuid.Nil && for_sale.Product != nil {
		for_sale.ProductID = for_sale.Product.ID
	}
	if for_sale.ProductID == uuid.Nil {
		return fmt.Errorf("product id is required")
	}
	if err := for_sale.Visibility.ValidateRecipient(for_sale.RecipientBuyerID); err != nil {
		return err
	}

	_, err := tx.Exec(ctx, `
		UPDATE for_sales
		SET seller_id = $2,
		    price_per_unit = $3,
		    negotiation_enabled = $4,
		    status = $5,
		    published_at = $6,
		    sold_at = $7,
		    withdrawn_at = $8,
		    quantity_available = $9,
		    lifecycle_seq = $10,
		    updated_at = $11
		WHERE id = $1
	`,
		for_sale.ID,
		for_sale.SellerID,
		for_sale.PricePerUnit.Int64(),
		for_sale.NegotiationEnabled,
		string(for_sale.Status),
		for_sale.PublishedAt,
		for_sale.SoldAt,
		for_sale.WithdrawnAt,
		for_sale.QuantityAvailable,
		for_sale.LifecycleSequence,
		for_sale.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update For Sale failed: %w", err)
	}

	return nil
}

func (r *ForSaleRepositoryImpl) Publish(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error {
	if for_sale == nil || for_sale.ID == uuid.Nil {
		return fmt.Errorf("for_sale id is required")
	}
	if for_sale.Visibility != entity.ForSaleVisibilityPublic || for_sale.RecipientBuyerID != nil {
		return fmt.Errorf("For Sale must be published in public state without recipient")
	}
	result, err := tx.Exec(ctx, `
		UPDATE for_sales
		SET visibility = 'public', recipient_buyer_id = NULL, updated_at = $2
		WHERE id = $1 AND visibility = 'private' AND recipient_buyer_id IS NOT NULL
	`, for_sale.ID, for_sale.UpdatedAt)
	if err != nil {
		return fmt.Errorf("publish For Sale failed: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("%w: id %s", entity.ErrForSalePublishConflict, for_sale.ID)
	}
	return nil
}

func (r *ForSaleRepositoryImpl) UpdateStock(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error {
	if for_sale == nil {
		return fmt.Errorf("for_sale is nil")
	}
	if for_sale.ProductID == uuid.Nil && for_sale.Product != nil {
		for_sale.ProductID = for_sale.Product.ID
	}
	if for_sale.ProductID == uuid.Nil {
		return fmt.Errorf("product id is required")
	}

	_, err := tx.Exec(ctx, `
		UPDATE for_sales
		SET status = $2,
		    sold_at = $3,
		    quantity_available = $4,
		    lifecycle_seq = $5,
		    -- GEO-2.2A: nil means preserve. Checkout passes nil (entity geo
		    -- is not populated on read) so stock moves never wipe the
		    -- mirror; restore paths pass the resolved origin to stamp it.
		    province_id = COALESCE($7, province_id),
		    city_id = COALESCE($8, city_id),
		    updated_at = $6
		WHERE id = $1
	`,
		for_sale.ID,
		string(for_sale.Status),
		for_sale.SoldAt,
		for_sale.QuantityAvailable,
		for_sale.LifecycleSequence,
		for_sale.UpdatedAt,
		for_sale.ProvinceID,
		for_sale.CityID,
	)
	if err != nil {
		return fmt.Errorf("update For Sale stock failed: %w", err)
	}

	return nil
}

func (r *ForSaleRepositoryImpl) UpdateStatus(ctx context.Context, tx db.Tx, for_sale *entity.ForSale) error {
	if for_sale == nil {
		return fmt.Errorf("for_sale is nil")
	}
	if for_sale.ProductID == uuid.Nil && for_sale.Product != nil {
		for_sale.ProductID = for_sale.Product.ID
	}
	if for_sale.ProductID == uuid.Nil {
		return fmt.Errorf("product id is required")
	}

	_, err := tx.Exec(ctx, `
		UPDATE for_sales
		SET status = $2,
		    published_at = $3,
		    sold_at = $4,
		    withdrawn_at = $5,
		    lifecycle_seq = $6,
		    -- GEO-2.2A: nil means preserve (see UpdateStock). Withdrawal
		    -- passes nil; moderation restore passes the resolved origin.
		    province_id = COALESCE($8, province_id),
		    city_id = COALESCE($9, city_id),
		    updated_at = $7
		WHERE id = $1
	`,
		for_sale.ID,
		string(for_sale.Status),
		for_sale.PublishedAt,
		for_sale.SoldAt,
		for_sale.WithdrawnAt,
		for_sale.LifecycleSequence,
		for_sale.UpdatedAt,
		for_sale.ProvinceID,
		for_sale.CityID,
	)
	if err != nil {
		return fmt.Errorf("update For Sale status failed: %w", err)
	}

	return nil
}

func (r *ForSaleRepositoryImpl) SyncSellerOrigin(ctx context.Context, tx db.Tx, sellerID uuid.UUID, provinceID, cityID string) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("seller id is required")
	}
	if provinceID == "" || cityID == "" {
		_, err := tx.Exec(ctx, `
			UPDATE for_sales
			SET province_id = NULL,
			    city_id = NULL,
			    updated_at = NOW()
			WHERE seller_id = $1 AND status = 'active'
			  AND (province_id IS NOT NULL OR city_id IS NOT NULL)
		`, sellerID)
		if err != nil {
			return fmt.Errorf("clear For Sale origin failed: %w", err)
		}
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE for_sales
		SET province_id = $2,
		    city_id = $3,
		    updated_at = NOW()
		WHERE seller_id = $1 AND status = 'active'
		  AND (province_id IS DISTINCT FROM $2 OR city_id IS DISTINCT FROM $3)
	`, sellerID, provinceID, cityID)
	if err != nil {
		return fmt.Errorf("sync For Sale origin failed: %w", err)
	}
	return nil
}

// HealDeferredListings reactivates a seller's parked listings with the
// validated origin. Set-based and status-guarded: only
// seller_id + status='deferred' rows move. sold_at is cleared (a healed row
// holds no terminal transition). The for_sales_search_rev BEFORE UPDATE
// trigger advances on every healed row, so the search index converges
// without a separate bump.
func (r *ForSaleRepositoryImpl) HealDeferredListings(ctx context.Context, tx db.Tx, sellerID uuid.UUID, provinceID, cityID string) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("seller id is required")
	}
	if provinceID == "" || cityID == "" {
		return fmt.Errorf("validated origin province/city is required")
	}

	_, err := tx.Exec(ctx, `
		UPDATE for_sales
		SET status = 'active',
		    province_id = $2,
		    city_id = $3,
		    sold_at = NULL,
		    updated_at = NOW()
		WHERE seller_id = $1 AND status = 'deferred'
	`,
		sellerID,
		provinceID,
		cityID,
	)
	if err != nil {
		return fmt.Errorf("heal deferred For Sale listings failed: %w", err)
	}

	return nil
}

func (r *ForSaleRepositoryImpl) GetBySellerIDPaginated(ctx context.Context, tx db.Tx, sellerID uuid.UUID, limit, offset int, includeWithdrawn bool) ([]*entity.ForSale, error) {
	query := joinedSalesQueryBase() + ` WHERE fps.seller_id = $1`
	args := []any{sellerID}
	if !includeWithdrawn {
		query += ` AND fps.status != 'withdrawn'`
	}
	query += ` ORDER BY fps.created_at DESC, fps.id DESC LIMIT $2 OFFSET $3`
	args = append(args, limit, offset)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get For Sale by seller paginated failed: %w", err)
	}
	defer rows.Close()
	return scanJoinedSaleRows(rows)
}

func (r *ForSaleRepositoryImpl) GetPublic(ctx context.Context, tx db.Tx, limit, offset int) ([]*entity.ForSale, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+joinedSaleSelectColumns()+`
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		JOIN users u ON u.id = fps.seller_id
		WHERE `+sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")+`
		ORDER BY fps.created_at DESC, fps.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get public For Sale failed: %w", err)
	}
	defer rows.Close()
	return scanJoinedSaleRows(rows)
}

// CountPublic counts the eligible public catalogue using the SAME predicate
// as GetPublic. Viewer block filtering is a post-page concern, so this is a
// viewer-independent catalogue size.
func (r *ForSaleRepositoryImpl) CountPublic(ctx context.Context, tx db.Tx) (int, error) {
	var total int
	query := `
		SELECT COUNT(*)
		FROM for_sales fps
		JOIN users u ON u.id = fps.seller_id
		WHERE ` + sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")
	if err := tx.QueryRow(ctx, query).Scan(&total); err != nil {
		return 0, fmt.Errorf("count public For Sale failed: %w", err)
	}
	return total, nil
}

// GetPublicBySellerID returns publicly discoverable For Sale of one
// seller: active + in-stock + seller account active/not-deleted. Used by the
// public browsable seller page. This is NOT a seller-inventory query — sold
// and withdrawn surfaces are excluded by construction.
func (r *ForSaleRepositoryImpl) GetPublicBySellerID(ctx context.Context, tx db.Tx, sellerID uuid.UUID, limit, offset int) ([]*entity.ForSale, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+joinedSaleSelectColumns()+`
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.seller_id = $1
		  AND `+sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")+`
		ORDER BY fps.created_at DESC, fps.id DESC
		LIMIT $2 OFFSET $3
	`, sellerID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("get public For Sale by seller failed: %w", err)
	}
	defer rows.Close()
	return scanJoinedSaleRows(rows)
}

// CountPublicBySellerID counts one seller's publicly discoverable listings
// with the same predicate as GetPublicBySellerID.
func (r *ForSaleRepositoryImpl) CountPublicBySellerID(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (int, error) {
	var total int
	query := `
		SELECT COUNT(*)
		FROM for_sales fps
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.seller_id = $1
		  AND ` + sharedpkg.ForSalePublicDiscoveryPredicateSQL("fps", "u")
	if err := tx.QueryRow(ctx, query, sellerID).Scan(&total); err != nil {
		return 0, fmt.Errorf("count public For Sale by seller failed: %w", err)
	}
	return total, nil
}

// CountBySellerIDPaginated counts the owner inventory page set with the same
// predicate as GetBySellerIDPaginated.
func (r *ForSaleRepositoryImpl) CountBySellerIDPaginated(ctx context.Context, tx db.Tx, sellerID uuid.UUID, includeWithdrawn bool) (int, error) {
	query := `SELECT COUNT(*) FROM for_sales fps WHERE fps.seller_id = $1`
	args := []any{sellerID}
	if !includeWithdrawn {
		query += ` AND fps.status != 'withdrawn'`
	}
	var total int
	if err := tx.QueryRow(ctx, query, args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("count For Sale by seller failed: %w", err)
	}
	return total, nil
}

var _ for_saleRepo.ForSaleRepository = (*ForSaleRepositoryImpl)(nil)

func joinedSaleByIDQuery() string {
	return `SELECT ` + joinedSaleSelectColumns() + `
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.id = $1`
}

func joinedSaleByProductIDQuery() string {
	return `SELECT ` + joinedSaleSelectColumns() + `
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.product_id = $1`
}

func joinedSalesQueryBase() string {
	return `SELECT ` + joinedSaleSelectColumns() + `
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		JOIN users u ON u.id = fps.seller_id`
}

func joinedSaleSelectColumns() string {
	return `fps.id,
		fps.product_id,
		fps.seller_id,
		fps.price_per_unit,
		fps.negotiation_enabled,
		fps.status,
		fps.visibility,
		fps.recipient_buyer_id,
		fps.published_at,
		fps.sold_at,
		fps.withdrawn_at,
		fps.quantity_available,
		fps.inventory_model,
		fps.lifecycle_seq,
		fps.created_at,
		fps.updated_at,
		p.id,
		p.seller_id,
		p.title,
		p.description,
		p.media_urls,
		p.variety_id,
		p.variety_custom,
		COALESCE(v.display_name, p.variety_custom, ''),
		p.size_cm,
		p.age_months,
		p.gender,
		p.breeder,
		p.bloodline,
		p.certificates,
		p.preparation_time,
		p.selling_surface,
		p.created_at,
		p.updated_at,
		u.id,
		u.account_status,
		u.deleted_at`
}

func scanJoinedSaleRows(rows pgx.Rows) ([]*entity.ForSale, error) {
	sales := make([]*entity.ForSale, 0)
	for rows.Next() {
		sale, err := scanJoinedSaleFromRows(rows)
		if err != nil {
			return nil, err
		}
		sales = append(sales, sale)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate For Sale failed: %w", err)
	}
	return sales, nil
}

func scanJoinedSale(row pgx.Row) (*entity.ForSale, error) {
	sale, err := scanJoinedSaleFromRow(row)
	if err != nil {
		return nil, err
	}
	return sale, nil
}

func scanJoinedSaleFromRows(rows pgx.Rows) (*entity.ForSale, error) {
	return scanJoinedSaleFromRow(rows)
}

func scanJoinedSaleFromRow(scanner interface {
	Scan(dest ...any) error
}) (*entity.ForSale, error) {
	var sale entity.ForSale
	var saleProductID uuid.UUID
	var saleStatus string
	var saleVisibility string
	var recipientBuyerID *uuid.UUID
	var mediaURLsRaw json.RawMessage
	var sizeCM, ageMonths *int
	var gender, breeder, bloodline *string
	var certificates []string
	var publishedAt, soldAt, withdrawnAt *time.Time
	var quantityAvailable int
	var inventoryModel string
	var lifecycleSequence int64
	var productCreatedAt, productUpdatedAt time.Time
	var saleCreatedAt, saleUpdatedAt time.Time
	var productID uuid.UUID
	var productSellerID uuid.UUID
	var sellingSurfaceRaw *string
	var deletedAt *time.Time
	var userAccountStatus string
	var userID uuid.UUID

	var productTitle, productDescription, productPreparationTime string
	var productVarietyID *uuid.UUID
	var productVarietyCustom *string
	var productVarietyDisplay string
	if err := scanner.Scan(
		&sale.ID,
		&saleProductID,
		&sale.SellerID,
		&sale.PricePerUnit,
		&sale.NegotiationEnabled,
		&saleStatus,
		&saleVisibility,
		&recipientBuyerID,
		&publishedAt,
		&soldAt,
		&withdrawnAt,
		&quantityAvailable,
		&inventoryModel,
		&lifecycleSequence,
		&saleCreatedAt,
		&saleUpdatedAt,
		&productID,
		&productSellerID,
		&productTitle,
		&productDescription,
		&mediaURLsRaw,
		&productVarietyID,
		&productVarietyCustom,
		&productVarietyDisplay,
		&sizeCM,
		&ageMonths,
		&gender,
		&breeder,
		&bloodline,
		&certificates,
		&productPreparationTime,
		&sellingSurfaceRaw,
		&productCreatedAt,
		&productUpdatedAt,
		&userID,
		&userAccountStatus,
		&deletedAt,
	); err != nil {
		return nil, fmt.Errorf("scan For Sale failed: %w", err)
	}

	var mediaURLs []productEntity.ProductMedia
	if len(mediaURLsRaw) > 0 && string(mediaURLsRaw) != "null" {
		if err := json.Unmarshal(mediaURLsRaw, &mediaURLs); err != nil {
			return nil, fmt.Errorf("unmarshal product media urls failed: %w", err)
		}
	}

	var sellingSurface productEntity.SellingSurface
	if sellingSurfaceRaw != nil {
		sellingSurface = productEntity.SellingSurface(*sellingSurfaceRaw)
	}

	product := &productEntity.Product{
		ID:                 productID,
		SellerID:           productSellerID,
		Title:              productTitle,
		Description:        productDescription,
		MediaURLs:          mediaURLs,
		VarietyID:          productVarietyID,
		VarietyCustom:      productVarietyCustom,
		VarietyDisplayName: productVarietyDisplay,
		SizeCm:             sizeCM,
		AgeMonths:          ageMonths,
		Gender:             gender,
		Breeder:            breeder,
		Bloodline:          bloodline,
		Certificates:       certificates,
		PreparationTime:    productPreparationTime,
		SellingSurface:     sellingSurface,
		CreatedAt:          productCreatedAt,
		UpdatedAt:          productUpdatedAt,
	}

	sale.ProductID = saleProductID
	sale.Product = product
	sale.InventoryModel = entity.InventoryModel(inventoryModel)
	sale.QuantityAvailable = quantityAvailable
	sale.LifecycleSequence = lifecycleSequence
	sale.Visibility = entity.ForSaleVisibility(saleVisibility)
	sale.RecipientBuyerID = recipientBuyerID
	sale.Status = entity.ForSaleStatus(saleStatus)
	sale.PublishedAt = publishedAt
	sale.SoldAt = soldAt
	sale.WithdrawnAt = withdrawnAt
	sale.CreatedAt = saleCreatedAt
	sale.UpdatedAt = saleUpdatedAt
	sale.PricePerUnit = money.New(sale.PricePerUnit.Int64())
	_ = userID
	_ = userAccountStatus
	_ = deletedAt

	return &sale, nil
}
