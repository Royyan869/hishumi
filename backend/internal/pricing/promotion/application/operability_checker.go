package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// OperabilityCheckerImpl implements OperabilityChecker with real domain checks.
type OperabilityCheckerImpl struct {
	db          *db.DB
	auctionRepo *auctionRepo.AuctionRepository
}

// NewOperabilityCheckerImpl creates a new real operability checker.
func NewOperabilityCheckerImpl(dbConn *db.DB) *OperabilityCheckerImpl {
	return &OperabilityCheckerImpl{
		db:          dbConn,
		auctionRepo: auctionRepo.NewAuctionRepository(),
	}
}

// rowQuerier is satisfied by both *pgxpool.Pool (reads outside any
// transaction) and db.Tx (reads inside a caller-owned transaction). It lets
// the canonical target-eligibility checks run on whichever connection the
// caller owns, so a transaction-boundary revalidation (CheckOperabilityTx)
// needs NO second pool acquisition and therefore cannot deadlock a small
// connection pool (each transaction already holds its own connection).
type rowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// CheckOperability checks if a target is still operable for promotion.
// Returns (isOperable, reason, error). Pool-based read (no transaction).
func (c *OperabilityCheckerImpl) CheckOperability(
	ctx context.Context,
	targetType entity.TargetType,
	targetID *uuid.UUID,
) (bool, string, error) {
	return c.checkOperability(ctx, c.db.Pool(), "", time.Now(), targetType, targetID)
}

// CheckOperabilityTx re-runs the canonical target eligibility checks inside a
// caller-owned transaction, using the SAME transaction connection (no second
// pool acquisition â€” no connection-pool deadlock). The target row is read
// FOR UPDATE so the eligibility judgment serializes against concurrent
// target-state mutations: a target that lost canonical purchase availability
// before this point is observed here and can never bill. now must be the DB
// clock (server time authority), never the application clock.
func (c *OperabilityCheckerImpl) CheckOperabilityTx(
	ctx context.Context,
	tx db.Tx,
	now time.Time,
	targetType entity.TargetType,
	targetID *uuid.UUID,
) (bool, string, error) {
	return c.checkOperability(ctx, tx, " FOR UPDATE", now, targetType, targetID)
}

func (c *OperabilityCheckerImpl) checkOperability(
	ctx context.Context,
	q rowQuerier,
	lockClause string,
	now time.Time,
	targetType entity.TargetType,
	targetID *uuid.UUID,
) (bool, string, error) {
	switch targetType {
	case entity.TargetTypeForSale:
		if targetID == nil {
			return false, "for_sale_not_found", nil
		}
		return c.checkForSaleOperability(ctx, q, lockClause, now, *targetID)
	case entity.TargetTypeAuction:
		if targetID == nil {
			return false, "auction_not_found", nil
		}
		return c.checkAuctionOperability(ctx, q, lockClause, now, *targetID)
	case entity.TargetTypeExternalCreative:
		if targetID == nil {
			return false, "external_creative_not_found", nil
		}
		return c.checkExternalCreativeOperability(ctx, q, lockClause, now, *targetID)
	default:
		return false, fmt.Sprintf("unknown target type: %s", targetType), nil
	}
}

// ValidateOwnership checks if the user owns the target they want to promote.
func (c *OperabilityCheckerImpl) ValidateOwnership(
	ctx context.Context,
	userID uuid.UUID,
	targetType entity.TargetType,
	targetID *uuid.UUID,
) error {
	switch targetType {
	case entity.TargetTypeForSale:
		if targetID == nil {
			return fmt.Errorf("For Sale not found")
		}
		return c.validateForSaleOwnership(ctx, userID, *targetID)
	case entity.TargetTypeAuction:
		if targetID == nil {
			return fmt.Errorf("auction not found")
		}
		return c.validateAuctionOwnership(ctx, userID, *targetID)
	case entity.TargetTypeExternalCreative:
		if targetID == nil {
			return fmt.Errorf("external creative not found")
		}
		return c.validateExternalCreativeOwnership(ctx, userID, *targetID)
	default:
		return fmt.Errorf("unknown target type: %s", targetType)
	}
}

// ========================================================================
// FOR SALE OPERABILITY CHECKS
// ========================================================================

// checkForSaleOperability checks if a For Sale is still operable for promotion.
// For Sale is operable if:
// - Status == "active"
// - Visibility == "public"
// - QuantityAvailable > 0
func (c *OperabilityCheckerImpl) checkForSaleOperability(
	ctx context.Context,
	q rowQuerier,
	lockClause string,
	now time.Time,
	forSaleID uuid.UUID,
) (bool, string, error) {
	// Query For Sale directly with minimal fields for operability check.
	// seller_id is now also projected to enable the expired-seller exclusion
	// below â€” promotions of expired-seller For Sale must not surface on
	// /promotions/discover per owner doctrine.
	//
	// Reads from for_sales (the canonical table) joined via
	// product_id is not needed here â€” status/quantity/seller_id all live on
	// for_sales directly. The legacy `listings` table is write-dead.
	// Visibility is persisted on for_sales and is the canonical public
	// promotion gate; published_at is not a visibility signal.
	//
	// lockClause is " FOR UPDATE" on the transaction-boundary revalidation
	// path so the eligibility judgment serializes against concurrent
	// target-state mutations (sale, withdrawal); it is empty on plain reads.
	var status forsaleEntity.ForSaleStatus
	var quantityAvailable int
	var sellerID uuid.UUID
	var visibility string

	query := `
		SELECT status, quantity_available, seller_id, visibility
		FROM for_sales
		WHERE id = $1
	` + lockClause

	err := q.QueryRow(ctx, query, forSaleID).Scan(&status, &quantityAvailable, &sellerID, &visibility)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, "for_sale_not_found", nil
		}
		return false, "", fmt.Errorf("failed to check For Sale operability: %w", err)
	}

	// Check if For Sale is available (using the same logic as For Sale availability rules)
	if status != forsaleEntity.ForSaleStatusActive {
		// Map status to canonical stop reason
		switch status {
		case forsaleEntity.ForSaleStatusSold:
			return false, "for_sale_sold", nil
		case forsaleEntity.ForSaleStatusWithdrawn:
			return false, "for_sale_hidden", nil
		default:
			return false, "for_sale_unavailable", nil
		}
	}

	// Promotions are a public discovery surface.
	if visibility != string(forsaleEntity.ForSaleVisibilityPublic) {
		return false, "for_sale_hidden", nil
	}

	// Check quantity
	if quantityAvailable <= 0 {
		return false, "for_sale_sold", nil
	}

	// Seller governance: exclude promotions whose seller is ineligible.
	// Covers: account suspended/banned/removed, subscription expired,
	// verification suspended/revoked. Mirrors HasActiveSellerCapability gates.
	if ok, reason, err := c.sellerIsDiscoveryEligible(ctx, q, now, sellerID); !ok || err != nil {
		if err != nil {
			return false, "", err
		}
		return false, reason, nil
	}

	return true, "", nil
}

// validateForSaleOwnership validates that the user owns the For Sale.
func (c *OperabilityCheckerImpl) validateForSaleOwnership(
	ctx context.Context,
	userID uuid.UUID,
	forSaleID uuid.UUID,
) error {
	var sellerID uuid.UUID

	query := `SELECT seller_id FROM for_sales WHERE id = $1`
	err := c.db.Pool().QueryRow(ctx, query, forSaleID).Scan(&sellerID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("For Sale not found")
		}
		return fmt.Errorf("failed to validate For Sale ownership: %w", err)
	}

	if sellerID != userID {
		return fmt.Errorf("user does not own this For Sale")
	}

	return nil
}

// ========================================================================
// AUCTION OPERABILITY CHECKS
// ========================================================================

// checkAuctionOperability checks if an auction is still promotable.
// Auction is promotable if:
// - Status is "scheduled" or "active" (publicly visible states)
// Non-promotable statuses: "ended", "cancelled", "lapsed", "waiting_settlement"
// (there is no draft state â€” create = publish).
func (c *OperabilityCheckerImpl) checkAuctionOperability(
	ctx context.Context,
	q rowQuerier,
	lockClause string,
	now time.Time,
	auctionID uuid.UUID,
) (bool, string, error) {
	var status auctionEntity.Status
	var sellerID uuid.UUID

	// lockClause is " FOR UPDATE" on the transaction-boundary revalidation
	// path so the eligibility judgment serializes against concurrent auction
	// end/cancel mutations (auction end authority stays canonical: status is
	// the decision factor, end_at is the domain worker's trigger).
	query := `SELECT status, seller_id FROM auctions WHERE id = $1` + lockClause
	err := q.QueryRow(ctx, query, auctionID).Scan(&status, &sellerID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, "auction_not_found", nil
		}
		return false, "", fmt.Errorf("failed to check auction operability: %w", err)
	}

	// Check if auction is still promotable
	switch status {
	case auctionEntity.StatusEnded:
		return false, "auction_ended", nil
	case auctionEntity.StatusCancelled:
		return false, "auction_cancelled", nil
	case auctionEntity.StatusScheduled, auctionEntity.StatusActive:
		// Seller governance: exclude auctions of ineligible sellers.
		if ok, reason, err := c.sellerIsDiscoveryEligible(ctx, q, now, sellerID); !ok || err != nil {
			if err != nil {
				return false, "", err
			}
			return false, reason, nil
		}
		return true, "", nil
	default:
		return false, "auction_unavailable", nil
	}
}

// sellerIsDiscoveryEligible checks full seller governance for promotion
// discovery visibility. This mirrors the market-facing time-bounded
// authority rule used by the activation handler, ensuring promotion
// discovery never exposes stronger visibility than what the write gate
// would allow.
//
// Gates checked:
//  1. Account: users.account_status = 'active' AND deleted_at IS NULL
//  2. Seller profile: EXISTS (seller_profiles WHERE user_id) —
//     a subscription row alone never confers visibility, exactly as the
//     write gate requires the profile before any market action
//  3. Subscription interval: started_at <= now < expires_at
//     plus subscription status = 'active'
func (c *OperabilityCheckerImpl) sellerIsDiscoveryEligible(
	ctx context.Context,
	q rowQuerier,
	now time.Time,
	sellerID uuid.UUID,
) (bool, string, error) {
	var accountStatus string
	var isDeleted bool
	var hasSellerProfile bool
	var subscriptionStatus string
	var startedAt, expiresAt time.Time

	err := q.QueryRow(ctx, `
		SELECT
			COALESCE(u.account_status::text, ''),
			(u.deleted_at IS NOT NULL),
			EXISTS(SELECT 1 FROM seller_profiles sp WHERE sp.user_id = $1),
			COALESCE(ss.status::text, ''),
			ss.started_at,
			ss.expires_at
		FROM users u
		LEFT JOIN LATERAL (
			SELECT status, started_at, expires_at
			FROM seller_subscriptions
			WHERE user_id = $1
			ORDER BY created_at DESC
			LIMIT 1
		) ss ON true
		WHERE u.id = $1
	`, sellerID).Scan(&accountStatus, &isDeleted, &hasSellerProfile, &subscriptionStatus, &startedAt, &expiresAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, "seller_not_found", nil
		}
		return false, "", fmt.Errorf("failed to check seller eligibility: %w", err)
	}

	eligible, reason := sellerGovernanceEligible(accountStatus, isDeleted, hasSellerProfile, subscriptionStatus, startedAt, expiresAt, now)
	if !eligible {
		return false, reason, nil
	}
	return true, "", nil
}

// checkExternalCreativeOperability checks whether a campaign-owned External
// creative may deliver: active status, valid destination, at least one media
// association, and an eligible contract seller.
func (c *OperabilityCheckerImpl) checkExternalCreativeOperability(
	ctx context.Context,
	q rowQuerier,
	lockClause string,
	now time.Time,
	creativeID uuid.UUID,
) (bool, string, error) {
	var status string
	var normalizedURL string
	var sellerID uuid.UUID
	query := `
		SELECT cc.status, cc.normalized_destination_url, c.seller_id
		FROM promotion_contract_creatives cc
		JOIN promotion_contracts c ON c.id = cc.contract_id
		WHERE cc.id = $1
	` + lockClause
	err := q.QueryRow(ctx, query, creativeID).Scan(&status, &normalizedURL, &sellerID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, "external_creative_not_found", nil
		}
		return false, "", fmt.Errorf("failed to check external creative operability: %w", err)
	}
	if status != "active" {
		return false, "external_creative_invalid", nil
	}
	if normalizedURL == "" {
		return false, "external_creative_invalid", nil
	}
	var mediaFound int
	err = q.QueryRow(ctx, `
		SELECT 1
		FROM promotion_contract_creative_media m
		JOIN promotion_creative_media_assets a ON a.id = m.asset_id
		WHERE m.creative_id = $1
		  AND a.media_type IN ('image', 'video')
		ORDER BY m.sort_order ASC, m.created_at ASC
		LIMIT 1
	`, creativeID).Scan(&mediaFound)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, "external_creative_missing_media", nil
		}
		return false, "", fmt.Errorf("failed to check external creative media: %w", err)
	}
	ok, reason, err := c.sellerIsDiscoveryEligible(ctx, q, now, sellerID)
	if err != nil {
		return false, "", err
	}
	if !ok {
		return false, reason, nil
	}
	return true, "", nil
}

// validateExternalCreativeOwnership validates that the user owns the campaign
// creative through the contract seller.
func (c *OperabilityCheckerImpl) validateExternalCreativeOwnership(
	ctx context.Context,
	userID uuid.UUID,
	creativeID uuid.UUID,
) error {
	var sellerID uuid.UUID
	err := c.db.Pool().QueryRow(ctx, `
		SELECT c.seller_id
		FROM promotion_contract_creatives cc
		JOIN promotion_contracts c ON c.id = cc.contract_id
		WHERE cc.id = $1
	`, creativeID).Scan(&sellerID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("external creative not found")
		}
		return fmt.Errorf("failed to validate external creative ownership: %w", err)
	}
	if sellerID != userID {
		return fmt.Errorf("user does not own this external creative")
	}
	return nil
}

// sellerGovernanceEligible is the pure decision function for the seller
// governance model. It mirrors the canonical 3-gate market authority
// (RoleCheckerDB.HasActiveSellerCapability / CanonicalMarketAuthorityVerdict):
//
//	Gate 1: account_status = 'active' AND deleted_at IS NULL
//	Gate 2: seller_profiles row exists
//	Gate 3: subscription status = 'active'
//	Gate 4: started_at <= now < expires_at
//
// KYC / user_verifications is intentionally not read here.
// This function is the SINGLE canonical site for the eligibility predicate.
// Both single-item (sellerIsDiscoveryEligible) and batch (GetOperableTargets*)
// call paths use it.
func sellerGovernanceEligible(
	accountStatus string,
	isDeleted bool,
	hasSellerProfile bool,
	subscriptionStatus string,
	startedAt time.Time,
	expiresAt time.Time,
	now time.Time,
) (bool, string) {
	// Gate 1: Account must exist and not be soft-deleted or degraded
	if isDeleted {
		return false, "seller_removed"
	}
	if accountStatus != "active" {
		return false, "seller_account_inactive"
	}

	// Gate 2: Seller profile must exist. A subscription row alone never
	// confers visibility — exactly as the write gate requires the profile
	// before any market action.
	if !hasSellerProfile {
		return false, "seller_profile_missing"
	}

	// Gate 3: Subscription must be active
	if subscriptionStatus != "active" {
		return false, "seller_inactive"
	}

	// Gate 4: Entitlement interval must be currently valid.
	if startedAt.IsZero() || expiresAt.IsZero() {
		return false, "seller_inactive"
	}
	if now.Before(startedAt) || !now.Before(expiresAt) {
		return false, "seller_inactive"
	}

	return true, ""
}

// validateAuctionOwnership validates that the user owns the auction.
func (c *OperabilityCheckerImpl) validateAuctionOwnership(
	ctx context.Context,
	userID uuid.UUID,
	auctionID uuid.UUID,
) error {
	var sellerID uuid.UUID

	query := `SELECT seller_id FROM auctions WHERE id = $1`
	err := c.db.Pool().QueryRow(ctx, query, auctionID).Scan(&sellerID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("auction not found")
		}
		return fmt.Errorf("failed to validate auction ownership: %w", err)
	}

	if sellerID != userID {
		return fmt.Errorf("user does not own this auction")
	}

	return nil
}

// ========================================================================
// WORKER SAFETY NET
// ========================================================================

// IsReversibleReason delegates to the shared stop-reason vocabulary
// classifier (entity.IsReversibleReason). One authority: the finalization
// safety sweep and the operability checker read the SAME predicate.
func IsReversibleReason(reason string) bool {
	return entity.IsReversibleReason(reason)
}

// mapReasonToStopReason maps an operability check reason to a canonical StopReason.
func (c *OperabilityCheckerImpl) mapReasonToStopReason(
	targetType entity.TargetType,
	reason string,
) entity.StopReason {
	// Seller/user governance reasons apply to all target types.
	switch reason {
	case "seller_removed", "seller_account_inactive", "seller_not_found",
		"seller_profile_missing",
		"user_removed", "user_account_inactive", "user_not_found":
		return entity.StopReasonSellerGovernance
	case "seller_inactive":
		return entity.StopReasonSellerGovernance
	}

	switch targetType {
	case entity.TargetTypeForSale:
		switch reason {
		case "for_sale_sold":
			return entity.StopReasonForSaleSold
		case "for_sale_hidden":
			return entity.StopReasonForSaleHidden
		case "for_sale_deleted":
			return entity.StopReasonForSaleDeleted
		case "for_sale_moderated":
			return entity.StopReasonForSaleModerated
		case "for_sale_expired":
			return entity.StopReasonForSaleExpired
		default:
			return entity.StopReasonForSaleSold
		}
	case entity.TargetTypeAuction:
		switch reason {
		case "auction_ended":
			return entity.StopReasonAuctionEnded
		case "auction_cancelled":
			return entity.StopReasonAuctionCancelled
		case "auction_deleted":
			return entity.StopReasonAuctionDeleted
		case "auction_moderated":
			return entity.StopReasonAuctionModerated
		default:
			return entity.StopReasonAuctionEnded
		}
	default:
		return entity.StopReasonUserCancelled
	}
}

// ========================================================================
// READ-TIME FILTERING HELPERS
// ========================================================================

// GetOperableTargetsForForSales returns For Sale IDs that are operable from a list.
// This is used by discovery layers to filter out dead targets.
// Includes full seller governance (account + profile + time-bounded subscription interval).
func (c *OperabilityCheckerImpl) GetOperableTargetsForForSales(
	ctx context.Context,
	forSaleIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	if len(forSaleIDs) == 0 {
		return map[uuid.UUID]bool{}, nil
	}

	result := make(map[uuid.UUID]bool)
	now := time.Now()

	// Query For Sale with seller governance join.
	// Mirrors checkForSaleOperability + sellerIsDiscoveryEligible in one batch query.
	// Visibility is persisted and must be public for discovery promotion.
	query := `
		SELECT
			fps.id, fps.status, fps.quantity_available, fps.visibility,
			COALESCE(u.account_status::text, ''),
			(u.deleted_at IS NOT NULL),
			EXISTS(SELECT 1 FROM seller_profiles sp WHERE sp.user_id = fps.seller_id),
			COALESCE(ss.status::text, ''),
			ss.started_at,
			ss.expires_at
		FROM for_sales fps
		LEFT JOIN users u ON u.id = fps.seller_id
		LEFT JOIN LATERAL (
			SELECT status, started_at, expires_at
			FROM seller_subscriptions
			WHERE user_id = fps.seller_id
			ORDER BY created_at DESC
			LIMIT 1
		) ss ON true
		WHERE fps.id = ANY($1)
	`

	rows, err := c.db.Pool().Query(ctx, query, forSaleIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query For Sale operability: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var status forsaleEntity.ForSaleStatus
		var quantityAvailable int
		var visibility string
		var accountStatus string
		var isDeleted bool
		var hasSellerProfile bool
		var subscriptionStatus string
		var startedAt, expiresAt time.Time

		err := rows.Scan(&id, &status, &quantityAvailable, &visibility,
			&accountStatus, &isDeleted, &hasSellerProfile, &subscriptionStatus, &startedAt, &expiresAt)
		if err != nil {
			continue
		}

		// Target operability
		targetOk := status == forsaleEntity.ForSaleStatusActive &&
			visibility == string(forsaleEntity.ForSaleVisibilityPublic) &&
			quantityAvailable > 0

		// Seller governance (canonical pure function)
		sellerOk, _ := sellerGovernanceEligible(accountStatus, isDeleted, hasSellerProfile, subscriptionStatus, startedAt, expiresAt, now)

		result[id] = targetOk && sellerOk
	}

	// Mark any IDs not found as non-operable
	for _, id := range forSaleIDs {
		if _, exists := result[id]; !exists {
			result[id] = false
		}
	}

	return result, nil
}

// GetOperableTargetsForAuction returns auction IDs that are operable from a list.
// Includes full seller governance (account + profile + time-bounded subscription interval).
func (c *OperabilityCheckerImpl) GetOperableTargetsForAuction(
	ctx context.Context,
	auctionIDs []uuid.UUID,
) (map[uuid.UUID]bool, error) {
	if len(auctionIDs) == 0 {
		return map[uuid.UUID]bool{}, nil
	}

	result := make(map[uuid.UUID]bool)

	query := `
		SELECT
			a.id, a.status, a.end_at,
			COALESCE(u.account_status::text, ''),
			(u.deleted_at IS NOT NULL),
			EXISTS(SELECT 1 FROM seller_profiles sp WHERE sp.user_id = a.seller_id),
			COALESCE(ss.status::text, ''),
			ss.started_at,
			ss.expires_at
		FROM auctions a
		LEFT JOIN users u ON u.id = a.seller_id
		LEFT JOIN LATERAL (
			SELECT status, started_at, expires_at
			FROM seller_subscriptions
			WHERE user_id = a.seller_id
			ORDER BY created_at DESC
			LIMIT 1
		) ss ON true
		WHERE a.id = ANY($1)
	`

	rows, err := c.db.Pool().Query(ctx, query, auctionIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query auction operability: %w", err)
	}
	defer rows.Close()

	now := time.Now()

	for rows.Next() {
		var id uuid.UUID
		var status auctionEntity.Status
		var endAt time.Time
		var accountStatus string
		var isDeleted bool
		var hasSellerProfile bool
		var subscriptionStatus string
		var startedAt, expiresAt time.Time

		err := rows.Scan(&id, &status, &endAt,
			&accountStatus, &isDeleted, &hasSellerProfile, &subscriptionStatus, &startedAt, &expiresAt)
		if err != nil {
			continue
		}

		// Target operability
		targetOk := (status == auctionEntity.StatusScheduled || status == auctionEntity.StatusActive) &&
			(status != auctionEntity.StatusActive || now.Before(endAt))

		// Seller governance (canonical pure function)
		sellerOk, _ := sellerGovernanceEligible(accountStatus, isDeleted, hasSellerProfile, subscriptionStatus, startedAt, expiresAt, now)

		result[id] = targetOk && sellerOk
	}

	// Mark any IDs not found as non-operable
	for _, id := range auctionIDs {
		if _, exists := result[id]; !exists {
			result[id] = false
		}
	}

	return result, nil
}
