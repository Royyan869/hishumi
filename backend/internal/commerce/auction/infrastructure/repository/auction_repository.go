package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	sharedpkg "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// AuctionRepository handles auction persistence using pgx-based DB layer.
// All mutations must use GetForUpdate() for row-level locking.
type AuctionRepository struct{}

// NewAuctionRepository creates a new AuctionRepository.
func NewAuctionRepository() *AuctionRepository {
	return &AuctionRepository{}
}

// settlementMethodDBValue maps the entity's settlement method to its nullable
// DB representation (empty -> NULL).
func settlementMethodDBValue(m entity.SettlementMethod) *string {
	if m == "" {
		return nil
	}
	v := string(m)
	return &v
}

// settlementMethodFromDB maps a nullable DB value back to the entity type.
func settlementMethodFromDB(v *string) entity.SettlementMethod {
	if v == nil {
		return ""
	}
	return entity.SettlementMethod(*v)
}

// CreateTx persists a new auction within a transaction.
func (r *AuctionRepository) CreateTx(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO auctions (
			id, seller_id, product_id, order_id,
			start_price, bid_increment, buy_now_price,
			start_at, end_at, current_bid, current_winner_id,
			shipping_resolved_at, seller_action_required, seller_quote_provided,
			province_id, city_id,
			status, created_at, updated_at, anti_snipe_extension_seconds,
			settlement_method
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
	`,
		auction.ID,
		auction.SellerID,
		auction.ProductID,
		auction.OrderID,
		auction.StartPrice,
		auction.BidIncrement,
		auction.BuyNowPrice,
		auction.StartAt,
		auction.EndAt,
		auction.CurrentBid,
		auction.CurrentWinnerID,
		auction.ShippingResolvedAt,
		auction.SellerActionRequired,
		auction.SellerQuoteProvided,
		auction.ProvinceID,
		auction.CityID,
		string(auction.Status),
		auction.CreatedAt,
		auction.UpdatedAt,
		int64(auction.AntiSnipeExtensionTotal/time.Second),
		settlementMethodDBValue(auction.SettlementMethod),
	)

	if err != nil {
		return fmt.Errorf("create auction failed: %w", err)
	}

	return nil
}

// joinedAuctionColumns selects auction columns plus the joined Product columns.
// Product is the canonical authority for title, description, media, koi
// attributes and preparation — auction reads it read-only. Listing origin is
// derived from the seller's primary address at read time (no farm address).
const joinedAuctionColumns = `a.id, a.seller_id, a.product_id, a.order_id,
	a.start_price, a.bid_increment, a.buy_now_price,
	a.start_at, a.end_at, a.current_bid, a.current_winner_id,
	a.shipping_resolved_at, a.seller_action_required, a.seller_quote_provided,
	a.status, a.created_at, a.updated_at, a.anti_snipe_extension_seconds,
	a.settlement_method,
	p.id, p.seller_id, p.title, p.description, p.media_urls,
	p.variety_id, p.variety_custom, COALESCE(v.display_name, p.variety_custom, ''),
	p.size_cm, p.age_months, p.gender, p.breeder, p.bloodline, p.certificates,
	p.preparation_time,
	p.created_at, p.updated_at`

// scanJoinedAuction scans a row produced by joinedAuctionColumns into an
// Auction entity with the canonical Product attached.
func scanJoinedAuction(row interface {
	Scan(dest ...any) error
}) (*entity.Auction, error) {
	var a entity.Auction
	var p productEntity.Product
	var orderID *uuid.UUID
	var currentWinnerID *uuid.UUID
	var shippingResolvedAt *time.Time
	var startPrice, bidIncrement int64
	var buyNowPrice, currentBid *int64
	var status string
	var startAt, endAt, createdAt, updatedAt time.Time
	var antiSnipeExtensionSeconds int64
	var settlementMethod *string
	var mediaURLsRaw json.RawMessage
	var sizeCM, ageMonths *int
	var gender, breeder, bloodline *string
	var certificates []string
	var varietyID *uuid.UUID
	var varietyCustom *string
	var varietyDisplay string
	var productCreatedAt, productUpdatedAt time.Time

	err := row.Scan(
		&a.ID, &a.SellerID, &a.ProductID, &orderID,
		&startPrice, &bidIncrement, &buyNowPrice,
		&startAt, &endAt, &currentBid, &currentWinnerID,
		&shippingResolvedAt, &a.SellerActionRequired, &a.SellerQuoteProvided,
		&status, &createdAt, &updatedAt, &antiSnipeExtensionSeconds,
		&settlementMethod,
		&p.ID, &p.SellerID, &p.Title, &p.Description, &mediaURLsRaw,
		&varietyID, &varietyCustom, &varietyDisplay, &sizeCM, &ageMonths, &gender, &breeder, &bloodline, &certificates,
		&p.PreparationTime,
		&productCreatedAt, &productUpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	var mediaURLs []productEntity.ProductMedia
	if len(mediaURLsRaw) > 0 && string(mediaURLsRaw) != "null" {
		if err := json.Unmarshal(mediaURLsRaw, &mediaURLs); err != nil {
			return nil, fmt.Errorf("unmarshal product media urls failed: %w", err)
		}
	}

	a.OrderID = orderID
	a.ShippingResolvedAt = shippingResolvedAt
	a.StartPrice = startPrice
	a.BidIncrement = bidIncrement
	a.BuyNowPrice = buyNowPrice
	a.StartAt = startAt
	a.EndAt = endAt
	a.CurrentBid = currentBid
	a.CurrentWinnerID = currentWinnerID
	a.Status = entity.Status(status)
	a.CreatedAt = createdAt
	a.UpdatedAt = updatedAt
	a.AntiSnipeExtensionTotal = time.Duration(antiSnipeExtensionSeconds) * time.Second
	a.SettlementMethod = settlementMethodFromDB(settlementMethod)

	p.MediaURLs = mediaURLs
	p.VarietyID = varietyID
	p.VarietyCustom = varietyCustom
	p.VarietyDisplayName = varietyDisplay
	p.SizeCm = sizeCM
	p.AgeMonths = ageMonths
	p.Gender = gender
	p.Breeder = breeder
	p.Bloodline = bloodline
	p.Certificates = certificates
	p.CreatedAt = productCreatedAt
	p.UpdatedAt = productUpdatedAt
	a.Product = &p

	return &a, nil
}

// GetByID retrieves an auction without locking (for read-only operations).
func (r *AuctionRepository) GetByID(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
) (*entity.Auction, error) {
	row := tx.QueryRow(ctx, `
		SELECT `+joinedAuctionColumns+`
		FROM auctions a
		JOIN products p ON p.id = a.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		WHERE a.id = $1
	`, auctionID)

	auction, err := scanJoinedAuction(row)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("%w: %s", entity.ErrAuctionNotFound, auctionID)
		}
		return nil, fmt.Errorf("get auction failed: %w", err)
	}
	return auction, nil
}

// GetForUpdate retrieves an auction with FOR UPDATE lock.
// This prevents concurrent modifications and must be used within a transaction.
func (r *AuctionRepository) GetForUpdate(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
) (*entity.Auction, error) {
	row := tx.QueryRow(ctx, `
		SELECT `+joinedAuctionColumns+`
		FROM auctions a
		JOIN products p ON p.id = a.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		WHERE a.id = $1
		FOR UPDATE OF a, p
	`, auctionID)

	auction, err := scanJoinedAuction(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", entity.ErrAuctionNotFound, auctionID)
		}
		return nil, fmt.Errorf("get auction for update failed: %w", err)
	}
	return auction, nil
}

// UpdateTx persists auction state changes within a transaction.
// Must be called after GetForUpdate within the same transaction.
// Product content (title, description, koi attributes, media) is updated
// through the Product repository — never through the auctions table.
func (r *AuctionRepository) UpdateTx(
	ctx context.Context,
	tx db.Tx,
	auction *entity.Auction,
) error {
	_, err := tx.Exec(ctx, `
		UPDATE auctions
		SET order_id = $2,
		    start_price = $3, bid_increment = $4, buy_now_price = $5,
		    start_at = $6, end_at = $7,
		    current_bid = $8, current_winner_id = $9,
		    shipping_resolved_at = $10, seller_action_required = $11,
		    seller_quote_provided = $12,
		    status = $13, updated_at = $14, anti_snipe_extension_seconds = $15,
		    settlement_method = $16
		WHERE id = $1
	`,
		auction.ID,
		auction.OrderID,
		auction.StartPrice,
		auction.BidIncrement,
		auction.BuyNowPrice,
		auction.StartAt,
		auction.EndAt,
		auction.CurrentBid,
		auction.CurrentWinnerID,
		auction.ShippingResolvedAt,
		auction.SellerActionRequired,
		auction.SellerQuoteProvided,
		string(auction.Status),
		auction.UpdatedAt,
		int64(auction.AntiSnipeExtensionTotal/time.Second),
		settlementMethodDBValue(auction.SettlementMethod),
	)

	if err != nil {
		return fmt.Errorf("update auction failed: %w", err)
	}

	return nil
}

// ListScheduledBySellerForUpdate locks and returns one seller's scheduled
// auctions in the caller's transaction. Used by the Commerce/Seller
// subscription-lapse command to apply the canonical entity Lapse transition.
func (r *AuctionRepository) ListScheduledBySellerForUpdate(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) ([]*entity.Auction, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+joinedAuctionColumns+`
		FROM auctions a
		JOIN products p ON p.id = a.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		WHERE a.seller_id = $1
		  AND a.status = 'scheduled'
		ORDER BY a.id
		FOR UPDATE OF a, p
	`, sellerID)
	if err != nil {
		return nil, fmt.Errorf("list scheduled auctions for seller failed: %w", err)
	}
	defer rows.Close()

	auctions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*entity.Auction, error) {
		return scanJoinedAuction(row)
	})
	if err != nil {
		return nil, fmt.Errorf("scan scheduled auctions for seller failed: %w", err)
	}
	return auctions, nil
}

// MarkSellerQuoteProvided flips auctions.seller_quote_provided = true for the
// auction's current settlement. Called atomically when the seller creates a
// private shipping quote for a waiting_settlement auction.
func (r *AuctionRepository) MarkSellerQuoteProvided(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
) error {
	tag, err := tx.Exec(ctx, `
		UPDATE auctions
		SET seller_quote_provided = TRUE, updated_at = NOW()
		WHERE id = $1
		  AND status = 'waiting_settlement'
	`, auctionID)
	if err != nil {
		return fmt.Errorf("mark auction seller quote provided failed: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// Auction not in waiting_settlement — quote no longer relevant (or
		// auction missing). Not an error: the seller may create quotes for a
		// surface whose settlement already ended. Idempotent no-op.
		return nil
	}
	return nil
}

// ListActiveToEnd retrieves active auctions that have ended.
// Uses FOR UPDATE SKIP LOCKED for concurrent-safe batch processing.
// This is used by the auction end worker.
func (r *AuctionRepository) ListActiveToEnd(
	ctx context.Context,
	tx db.Tx,
	now time.Time,
	limit int,
) ([]*entity.Auction, error) {
	query := `
		SELECT ` + joinedAuctionColumns + `
		FROM auctions a
		JOIN products p ON p.id = a.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		WHERE a.status = 'active'
		  AND a.end_at <= $1
		FOR UPDATE OF a, p SKIP LOCKED
		LIMIT $2
	`

	rows, err := tx.Query(ctx, query, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list active to end failed: %w", err)
	}
	defer rows.Close()

	auctions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*entity.Auction, error) {
		return scanJoinedAuction(row)
	})

	if err != nil {
		return nil, fmt.Errorf("scan auctions failed: %w", err)
	}

	return auctions, nil
}

// GetByIdempotencyKey retrieves an auction by idempotency key without locking.
// Returns nil if no auction found with the given key.
// This is used for idempotent bid operations.
func (r *AuctionRepository) GetByAuctionAndIdempotencyKey(
	ctx context.Context,
	tx db.Tx,
	auctionID uuid.UUID,
	idempotencyKey string,
) (*entity.AuctionBid, error) {
	// This actually queries auction_bids, not auctions
	// But for simplicity, let's put this in AuctionBidRepository
	return nil, fmt.Errorf("use AuctionBidRepository.GetByAuctionAndIdempotencyKey instead")
}

// AuctionFilter holds filter criteria for listing auctions.
type AuctionFilter struct {
	Status   *entity.Status // Filter by status (optional)
	SellerID *uuid.UUID     // Filter by seller ID (optional)
	Cursor   *time.Time     // Cursor for pagination (created_at based)
	Limit    int            // Max results (default 20, max 50)

	// OwnerInventory: the seller reading their OWN inventory. With no
	// explicit status there is deliberately no status condition — every
	// status (waiting_settlement, ended, cancelled, lapsed) is
	// reachable; with an explicit status the status still applies but the
	// read-side market-authority hide is skipped (owners see their own
	// hidden listings). Only meaningful when SellerID is set, which is what
	// pins the rows. Set exclusively by the handler when seller_id == viewer.
	OwnerInventory bool
}

// List retrieves auctions with filtering and cursor-based pagination.
// This is a read-only query with no locks.
// Orders by created_at DESC for newest-first pagination.
//
// Seller governance: JOIN users enforces that only auctions from active,
// non-deleted sellers are returned. This mirrors the listing browse pattern
// (for_sale_repository_impl.go) and prevents discovery of content from
// suspended/banned/deleted sellers.
func (r *AuctionRepository) List(
	ctx context.Context,
	tx db.Tx,
	filter AuctionFilter,
) ([]*entity.Auction, error) {
	// Set default limit
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	// Build query with dynamic WHERE clause.
	// JOIN users enforces seller governance at SQL level.
	query := `
		SELECT ` + joinedAuctionColumns + `
		FROM auctions a
		JOIN products p ON p.id = a.product_id
		LEFT JOIN varieties v ON v.id = p.variety_id
		JOIN users u ON u.id = a.seller_id
	`
	// Seller governance conditions — always applied.
	conditions := []string{
		"u.account_status = 'active'",
		"u.deleted_at IS NULL",
	}
	var args []interface{}
	argIdx := 1

	// Read-side market-authority hide (owner decision Oct 2026): listings of
	// sellers without a live subscription are excluded from viewer surfaces
	// outright. Skipped for the seller's own inventory (OwnerInventory is
	// set whenever seller_id == viewer) — owners always see their own rows.
	marketAuthority := sharedpkg.ActiveSellerMarketAuthoritySQL("a.seller_id")

	switch {
	case filter.Status != nil:
		conditions = append(conditions, fmt.Sprintf("a.status = $%d", argIdx))
		args = append(args, string(*filter.Status))
		argIdx++
		if !filter.OwnerInventory {
			conditions = append(conditions, marketAuthority)
		}
	case filter.OwnerInventory && filter.SellerID != nil:
		// OWNER INVENTORY: deliberately NO status condition, so the seller's
		// own waiting_settlement, ended and cancelled auctions are
		// reachable. The SellerID predicate added below pins every row to this
		// seller, and the handler only sets OwnerInventory when
		// seller_id == viewer — so this can never leak into public discovery.
	default:
		// Default browse (no explicit status filter) is public discovery:
		// only pre-sale/live-sale states. Cancelled, waiting_settlement,
		// lapsed and ended (settled/no-winner) are owned/historical surfaces
		// and must not surface in anonymous public browse. Sellers without
		// live market authority are hidden here too.
		conditions = append(conditions, "a.status IN ('scheduled', 'active')")
		conditions = append(conditions, marketAuthority)
	}

	if filter.SellerID != nil {
		conditions = append(conditions, fmt.Sprintf("a.seller_id = $%d", argIdx))
		args = append(args, *filter.SellerID)
		argIdx++
	}

	if filter.Cursor != nil {
		conditions = append(conditions, fmt.Sprintf("a.created_at < $%d", argIdx))
		args = append(args, *filter.Cursor)
		argIdx++
	}

	// WHERE clause always present (seller governance conditions are mandatory).
	query += " WHERE " + conditions[0]
	for i := 1; i < len(conditions); i++ {
		query += " AND " + conditions[i]
	}

	// Add ORDER BY and LIMIT
	// Use LIMIT + 1 to detect if there are more results
	query += " ORDER BY a.created_at DESC LIMIT $" + fmt.Sprintf("%d", argIdx)
	args = append(args, limit+1)

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list auctions failed: %w", err)
	}
	defer rows.Close()

	auctions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*entity.Auction, error) {
		return scanJoinedAuction(row)
	})

	if err != nil {
		return nil, fmt.Errorf("scan auctions failed: %w", err)
	}

	return auctions, nil
}

// SyncSellerOrigin projects a seller primary-address origin change onto
// scheduled/active/lapsed auction rows (empty province/city clears it).
func (r *AuctionRepository) SyncSellerOrigin(ctx context.Context, tx db.Tx, sellerID uuid.UUID, provinceID, cityID string) error {
	if sellerID == uuid.Nil {
		return fmt.Errorf("seller id is required")
	}
	if provinceID == "" || cityID == "" {
		_, err := tx.Exec(ctx, `
			UPDATE auctions
			SET province_id = NULL, city_id = NULL, updated_at = NOW()
			WHERE seller_id = $1 AND status IN ('scheduled', 'active', 'lapsed')
			  AND (province_id IS NOT NULL OR city_id IS NOT NULL)
		`, sellerID)
		if err != nil {
			return fmt.Errorf("clear auction origin failed: %w", err)
		}
		return nil
	}
	_, err := tx.Exec(ctx, `
		UPDATE auctions
		SET province_id = $2, city_id = $3, updated_at = NOW()
		WHERE seller_id = $1 AND status IN ('scheduled', 'active', 'lapsed')
		  AND (province_id IS DISTINCT FROM $2 OR city_id IS DISTINCT FROM $3)
	`, sellerID, provinceID, cityID)
	if err != nil {
		return fmt.Errorf("sync auction origin failed: %w", err)
	}
	return nil
}

// GetAuctionStatusByProductID retrieves the status of an auction for a product.
// Returns nil if no auction exists for this product.
func (r *AuctionRepository) GetAuctionStatusByProductID(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
) (*entity.Status, error) {
	var status entity.Status

	err := tx.QueryRow(ctx, `
		SELECT status
		FROM auctions
		WHERE product_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, productID).Scan(&status)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil // No auction found for this product
		}
		return nil, fmt.Errorf("get auction status failed: %w", err)
	}

	return &status, nil
}
