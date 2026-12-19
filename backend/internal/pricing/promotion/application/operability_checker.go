package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	commercequery "github.com/hishumi/backend/internal/commerce/query"
	"github.com/hishumi/backend/internal/commerce/seller"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// OperabilityCheckerImpl implements OperabilityChecker with real domain checks.
// Cross-domain reads go through the owner-domain Commerce/Seller and Identity
// query contracts; Promotion owns no direct SQL over their tables.
type OperabilityCheckerImpl struct {
	db       *db.DB
	commerce commercequery.Reader
	identity identityquery.Reader
}

// NewOperabilityCheckerImpl creates a new real operability checker wired to
// the owner-domain query contract implementations.
func NewOperabilityCheckerImpl(dbConn *db.DB) *OperabilityCheckerImpl {
	identityReader := identityquery.NewPostgresReader(dbConn)
	commerceReader := commercequery.NewPostgresReader(dbConn, identityReader)
	return NewOperabilityCheckerWithQueries(dbConn, commerceReader, identityReader)
}

// NewOperabilityCheckerWithQueries creates an operability checker with explicit
// Commerce/Seller and Identity query contracts (composition-root wiring).
func NewOperabilityCheckerWithQueries(
	dbConn *db.DB,
	commerceReader commercequery.Reader,
	identityReader identityquery.Reader,
) *OperabilityCheckerImpl {
	return &OperabilityCheckerImpl{
		db:       dbConn,
		commerce: commerceReader,
		identity: identityReader,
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
	return c.checkOperability(ctx, c.db.Pool(), nil, "", time.Now(), targetType, targetID)
}

// CheckOperabilityTx re-runs the canonical target eligibility checks inside a
// caller-owned transaction, using the SAME transaction connection (no second
// pool acquisition - no connection-pool deadlock). The target row is read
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
	return c.checkOperability(ctx, tx, tx, " FOR UPDATE", now, targetType, targetID)
}

func (c *OperabilityCheckerImpl) checkOperability(
	ctx context.Context,
	q rowQuerier,
	tx db.Tx,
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
		return c.checkForSaleOperability(ctx, q, tx, lockClause != "", now, *targetID)
	case entity.TargetTypeAuction:
		if targetID == nil {
			return false, "auction_not_found", nil
		}
		return c.checkAuctionOperability(ctx, tx, lockClause != "", now, *targetID)
	case entity.TargetTypeExternalAd:
		if targetID == nil {
			return false, "external_ad_not_found", nil
		}
		return c.checkExternalCreativeOperability(ctx, q, tx, now, *targetID)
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
	case entity.TargetTypeExternalAd:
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
	_ rowQuerier,
	tx db.Tx,
	forUpdate bool,
	now time.Time,
	forSaleID uuid.UUID,
) (bool, string, error) {
	if c.commerce == nil {
		return false, "", fmt.Errorf("promotion commerce query contract is not configured")
	}
	facts, err := c.commerce.GetForSaleOperabilityFacts(ctx, tx, forSaleID, forUpdate)
	if err != nil {
		return false, "", fmt.Errorf("failed to check For Sale operability: %w", err)
	}
	if facts == nil {
		return false, "for_sale_not_found", nil
	}

	// Check if For Sale is available (using the same logic as For Sale availability rules)
	// (Seller authority is evaluated through the canonical Commerce/Seller
	// contract inside sellerIsDiscoveryEligible below.)
	status := forsaleEntity.ForSaleStatus(facts.Status)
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
	if facts.Visibility != string(forsaleEntity.ForSaleVisibilityPublic) {
		return false, "for_sale_hidden", nil
	}

	// Check quantity
	if facts.QuantityAvailable <= 0 {
		return false, "for_sale_sold", nil
	}

	// Seller governance: Promotion consumes the canonical Commerce/Seller
	// seller-authority contract (DC-24) rather than duplicating its predicate.
	// KYC/verification is not an input to seller authority.
	if ok, reason, err := c.sellerIsDiscoveryEligible(ctx, tx, facts.SellerID); !ok || err != nil {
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
	if c.commerce == nil {
		return fmt.Errorf("promotion commerce query contract is not configured")
	}
	facts, err := c.commerce.GetForSaleOperabilityFacts(ctx, nil, forSaleID, false)
	if err != nil {
		return fmt.Errorf("failed to validate For Sale ownership: %w", err)
	}
	if facts == nil {
		return fmt.Errorf("For Sale not found")
	}
	if facts.SellerID != userID {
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
// (there is no draft state - create = publish).
func (c *OperabilityCheckerImpl) checkAuctionOperability(
	ctx context.Context,
	tx db.Tx,
	forUpdate bool,
	now time.Time,
	auctionID uuid.UUID,
) (bool, string, error) {
	if c.commerce == nil {
		return false, "", fmt.Errorf("promotion commerce query contract is not configured")
	}
	facts, err := c.commerce.GetAuctionOperabilityFacts(ctx, tx, auctionID, forUpdate)
	if err != nil {
		return false, "", fmt.Errorf("failed to check auction operability: %w", err)
	}
	if facts == nil {
		return false, "auction_not_found", nil
	}

	// Check if auction is still promotable
	switch auctionEntity.Status(facts.Status) {
	case auctionEntity.StatusEnded:
		return false, "auction_ended", nil
	case auctionEntity.StatusCancelled:
		return false, "auction_cancelled", nil
	case auctionEntity.StatusScheduled, auctionEntity.StatusActive:
		// Seller governance: exclude auctions of ineligible sellers.
		if ok, reason, err := c.sellerIsDiscoveryEligible(ctx, tx, facts.SellerID); !ok || err != nil {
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

// sellerIsDiscoveryEligible checks seller governance for promotion discovery
// visibility by consuming the ONE canonical Commerce/Seller authority contract
// (seller.EvaluateSellerAuthority, ActionMarketEntry). Promotion owns no
// account/profile/subscription rule of its own; it only supplies the owner
// query facts. KYC is never an input.
func (c *OperabilityCheckerImpl) sellerIsDiscoveryEligible(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (bool, string, error) {
	if c.identity == nil || c.commerce == nil {
		return false, "", fmt.Errorf("promotion operability query authority is not configured")
	}
	identityFacts, err := c.identity.GetUserFacts(ctx, tx, sellerID)
	if err != nil {
		return false, "", fmt.Errorf("failed to check seller eligibility: %w", err)
	}
	if identityFacts == nil {
		return false, "seller_not_found", nil
	}
	governance, err := c.commerce.GetSellerGovernanceFacts(ctx, tx, []uuid.UUID{sellerID})
	if err != nil {
		return false, "", fmt.Errorf("failed to check seller eligibility: %w", err)
	}
	sellerFacts := governance[sellerID]

	verdict := seller.EvaluateSellerAuthority(
		seller.ActionMarketEntry,
		identityFacts.AccountStatus,
		identityFacts.IsDeleted,
		sellerFacts.HasSellerProfile,
		sellerFacts.HasActiveSubscription,
	)
	if !verdict.Allowed {
		return false, string(verdict.Reason), nil
	}
	return true, "", nil
}

// checkExternalCreativeOperability checks whether a campaign-owned External
// creative may deliver: active status, valid destination, at least one media
// association, and an eligible contract seller.
func (c *OperabilityCheckerImpl) checkExternalCreativeOperability(
	ctx context.Context,
	q rowQuerier,
	tx db.Tx,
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
	`
	err := q.QueryRow(ctx, query, creativeID).Scan(&status, &normalizedURL, &sellerID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, "external_ad_not_found", nil
		}
		return false, "", fmt.Errorf("failed to check external creative operability: %w", err)
	}
	if status != "active" {
		return false, "external_ad_invalid", nil
	}
	if normalizedURL == "" {
		return false, "external_ad_invalid", nil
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
			return false, "external_ad_missing_media", nil
		}
		return false, "", fmt.Errorf("failed to check external creative media: %w", err)
	}
	ok, reason, err := c.sellerIsDiscoveryEligible(ctx, tx, sellerID)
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

// validateAuctionOwnership validates that the user owns the auction.
func (c *OperabilityCheckerImpl) validateAuctionOwnership(
	ctx context.Context,
	userID uuid.UUID,
	auctionID uuid.UUID,
) error {
	if c.commerce == nil {
		return fmt.Errorf("promotion commerce query contract is not configured")
	}
	facts, err := c.commerce.GetAuctionOperabilityFacts(ctx, nil, auctionID, false)
	if err != nil {
		return fmt.Errorf("failed to validate auction ownership: %w", err)
	}
	if facts == nil {
		return fmt.Errorf("auction not found")
	}
	if facts.SellerID != userID {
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
	if c.commerce == nil || c.identity == nil {
		return nil, fmt.Errorf("promotion operability query authority is not configured")
	}

	result := make(map[uuid.UUID]bool)

	targets, err := c.commerce.GetForSaleOperabilityFactsBatch(ctx, forSaleIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query For Sale operability: %w", err)
	}
	sellerIDs := make([]uuid.UUID, 0, len(targets))
	seenSellers := make(map[uuid.UUID]struct{}, len(targets))
	for _, target := range targets {
		if _, ok := seenSellers[target.SellerID]; !ok {
			seenSellers[target.SellerID] = struct{}{}
			sellerIDs = append(sellerIDs, target.SellerID)
		}
	}
	governance, err := c.commerce.GetSellerGovernanceFacts(ctx, nil, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query For Sale seller governance: %w", err)
	}
	identityFacts, err := c.identity.GetUsersFacts(ctx, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query For Sale seller identity: %w", err)
	}

	for _, id := range forSaleIDs {
		target, ok := targets[id]
		if !ok {
			result[id] = false
			continue
		}
		targetOk := target.Status == string(forsaleEntity.ForSaleStatusActive) &&
			target.Visibility == string(forsaleEntity.ForSaleVisibilityPublic) &&
			target.QuantityAvailable > 0

		sellerFacts := governance[target.SellerID]
		idFacts := identityFacts[target.SellerID]
		sellerOk := seller.EvaluateSellerAuthority(
			seller.ActionMarketEntry,
			idFacts.AccountStatus,
			idFacts.IsDeleted,
			sellerFacts.HasSellerProfile,
			sellerFacts.HasActiveSubscription,
		).Allowed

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
	if c.commerce == nil || c.identity == nil {
		return nil, fmt.Errorf("promotion operability query authority is not configured")
	}

	result := make(map[uuid.UUID]bool)

	targets, err := c.commerce.GetAuctionOperabilityFactsBatch(ctx, auctionIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query auction operability: %w", err)
	}
	sellerIDs := make([]uuid.UUID, 0, len(targets))
	seenSellers := make(map[uuid.UUID]struct{}, len(targets))
	for _, target := range targets {
		if _, ok := seenSellers[target.SellerID]; !ok {
			seenSellers[target.SellerID] = struct{}{}
			sellerIDs = append(sellerIDs, target.SellerID)
		}
	}
	governance, err := c.commerce.GetSellerGovernanceFacts(ctx, nil, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query auction seller governance: %w", err)
	}
	identityFacts, err := c.identity.GetUsersFacts(ctx, sellerIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to query auction seller identity: %w", err)
	}

	now := time.Now()

	for _, id := range auctionIDs {
		target, ok := targets[id]
		if !ok {
			result[id] = false
			continue
		}
		status := auctionEntity.Status(target.Status)
		targetOk := (status == auctionEntity.StatusScheduled || status == auctionEntity.StatusActive) &&
			(status != auctionEntity.StatusActive || now.Before(target.EndAt))

		sellerFacts := governance[target.SellerID]
		idFacts := identityFacts[target.SellerID]
		sellerOk := seller.EvaluateSellerAuthority(
			seller.ActionMarketEntry,
			idFacts.AccountStatus,
			idFacts.IsDeleted,
			sellerFacts.HasSellerProfile,
			sellerFacts.HasActiveSubscription,
		).Allowed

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
