package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	orderRepo "github.com/hishumi/backend/internal/commerce/order/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	shippingEntity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// ProductShippingService handles the canonical product-level shipping
// selection: seller-scoped read for edit prefill, lifecycle validation, and
// the single overwrite writer used by create and edit.
type ProductShippingService struct {
	productRepo         ProductOwnerReader
	shippingSetupRepo   shippingRepo.ShippingSetupRepository
	coverageRepo        shippingRepo.ShippingCoverageRepository
	productShippingRepo shippingRepo.ProductShippingSetupRepository
	orderRepo           orderRepo.OrderRepository
}

// ProductOwnerReader is the narrow product authority used to validate
// ownership. It intentionally reads products.id, never for_sales.id.
type ProductOwnerReader interface {
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*productEntity.Product, error)
}

// NewProductShippingService creates a new ProductShippingService.
func NewProductShippingService(
	productRepo ProductOwnerReader,
	shippingSetupRepo shippingRepo.ShippingSetupRepository,
	coverageRepo shippingRepo.ShippingCoverageRepository,
	productShippingRepo shippingRepo.ProductShippingSetupRepository,
	orderRepo orderRepo.OrderRepository,
) *ProductShippingService {
	return &ProductShippingService{
		productRepo:         productRepo,
		shippingSetupRepo:   shippingSetupRepo,
		coverageRepo:        coverageRepo,
		productShippingRepo: productShippingRepo,
		orderRepo:           orderRepo,
	}
}

// SetProductShippingSetupsInput contains the parameters for setting shipping options.
type SetProductShippingSetupsInput struct {
	// ProductID is the product to set shipping options for
	ProductID uuid.UUID

	// ShippingSetupIDs are the shipping option IDs to link (empty = clear all)
	ShippingSetupIDs []uuid.UUID

	// SellerID is the authenticated seller ID (for ownership check)
	SellerID uuid.UUID
}

// SetProductShippingSetups sets shipping options for a product.
//
// Behavior:
// 1. Validate product exists and belongs to seller
// 2. Enforce the owning surface's lifecycle policy under row lock
// 3. Reject active in-flight orders
// 4. Validate all shippingSetupIDs (ownership + at least one active coverage)
// 5. Replace product_shipping_options deterministically (empty = clear)
//
// This is the ONE product-level write path shared by create and edit.
func (s *ProductShippingService) SetProductShippingSetups(
	ctx context.Context,
	tx db.Tx,
	input SetProductShippingSetupsInput,
) error {
	product, err := s.productRepo.GetByID(ctx, tx, input.ProductID)
	if err != nil {
		return fmt.Errorf("product not found: %w", err)
	}
	if product.SellerID != input.SellerID {
		return fmt.Errorf("forbidden: product does not belong to seller")
	}

	if err := s.checkShippingEditable(ctx, tx, input.ProductID); err != nil {
		return err
	}

	activeOrderCount, err := s.orderRepo.CountActiveOrdersByProduct(ctx, tx, input.ProductID)
	if err != nil {
		return fmt.Errorf("failed to check for active orders: %w", err)
	}
	if activeOrderCount > 0 {
		return fmt.Errorf("%w: %d active order(s) exist", ErrShippingLockedByTransaction, activeOrderCount)
	}

	validated, err := ValidateSellableShippingSelection(
		ctx,
		tx,
		s.shippingSetupRepo,
		s.coverageRepo,
		input.SellerID,
		input.ShippingSetupIDs,
	)
	if err != nil {
		return err
	}

	return ReplaceSellableShippingSelection(ctx, tx, s.productShippingRepo, input.ProductID, validated)
}

// checkShippingEditable applies the owner-approved product shipping lifecycle.
// It runs inside the same transaction as the subsequent DELETE/CREATE and
// locks the owning surface row to prevent TOCTOU against lifecycle transitions.
//
// Allowed:
//   - For Sale: active (no terminal sold/withdrawn).
//   - Auction: scheduled, active, or waiting_settlement with a winner and no
//     order yet.
//   - Unattached product: allowed (no selling surface to protect).
//
// Terminal statuses and any auction with an order already created are locked.
func (s *ProductShippingService) checkShippingEditable(ctx context.Context, tx db.Tx, productID uuid.UUID) error {
	var fsStatus string
	err := tx.QueryRow(ctx, `SELECT status FROM for_sales WHERE product_id = $1 FOR UPDATE`, productID).Scan(&fsStatus)
	if err == nil {
		if forsaleEntity.ForSaleStatus(fsStatus) != forsaleEntity.ForSaleStatusActive {
			return fmt.Errorf("%w: for_sale status=%s", ErrShippingNotEditable, fsStatus)
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("failed to check for_sale shipping editability: %w", err)
	}

	var aucStatus string
	var orderID *uuid.UUID
	var winnerID *uuid.UUID
	err = tx.QueryRow(
		ctx,
		`SELECT status, order_id, current_winner_id FROM auctions WHERE product_id = $1 FOR UPDATE`,
		productID,
	).Scan(&aucStatus, &orderID, &winnerID)
	if err == nil {
		switch auctionEntity.Status(aucStatus) {
		case auctionEntity.StatusScheduled, auctionEntity.StatusActive:
			return nil
		case auctionEntity.StatusWaitingSettlement:
			if winnerID == nil || *winnerID == uuid.Nil {
				return fmt.Errorf("%w: auction status=%s without winner", ErrShippingNotEditable, aucStatus)
			}
			if orderID != nil && *orderID != uuid.Nil {
				return fmt.Errorf("%w: auction order already created", ErrShippingLockedByTransaction)
			}
			return nil
		default:
			return fmt.Errorf("%w: auction status=%s", ErrShippingNotEditable, aucStatus)
		}
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("failed to check auction shipping editability: %w", err)
	}

	// Unattached product (legacy/pre-publish). Selling surface exclusivity
	// guarantees at most one owning surface, so this is safe.
	return nil
}

// GetProductShippingSetups retrieves the current shipping options for a
// seller-owned product. Ownership is checked against products.id.
func (s *ProductShippingService) GetProductShippingSetups(
	ctx context.Context,
	tx db.Tx,
	productID uuid.UUID,
	sellerID uuid.UUID,
) ([]*shippingEntity.ShippingSetup, error) {
	product, err := s.productRepo.GetByID(ctx, tx, productID)
	if err != nil {
		return nil, fmt.Errorf("product not found: %w", err)
	}
	if product.SellerID != sellerID {
		return nil, fmt.Errorf("forbidden: product does not belong to seller")
	}
	return s.productShippingRepo.GetByProduct(ctx, tx, productID)
}

// ValidateSellableShippingSelection is the ONE ownership + active-coverage
// validation for create and edit. Every selected option must belong to the
// seller and have at least one active (is_available=true) coverage row.
// Returns the validated, deduplicated option IDs.
//
// An option with zero active coverages cannot serve any buyer address, so
// linking it to a sellable surface would produce a marketplace item that no
// buyer can ever purchase — blocked only at checkout, with no early feedback.
// Failing here gives the seller actionable signal at the earliest opportunity.
func ValidateSellableShippingSelection(
	ctx context.Context,
	tx db.Tx,
	optionRepo shippingRepo.ShippingSetupRepository,
	coverageRepo shippingRepo.ShippingCoverageRepository,
	sellerID uuid.UUID,
	shippingSetupIDs []uuid.UUID,
) ([]uuid.UUID, error) {
	shippingSetupIDs = uniqueShippingSetupIDs(shippingSetupIDs)
	for _, optionID := range shippingSetupIDs {
		option, err := optionRepo.GetByID(ctx, tx, optionID)
		if err != nil {
			return nil, fmt.Errorf("%w: option %s lookup failed: %v", ErrInvalidSellableCreateShippingSelection, optionID, err)
		}
		if option.SellerID != sellerID {
			return nil, fmt.Errorf("%w: option %s does not belong to seller", ErrInvalidSellableCreateShippingSelection, optionID)
		}
		// Require at least one active coverage so the option can serve buyers.
		coverages, err := coverageRepo.GetByShippingSetup(ctx, tx, optionID)
		if err != nil {
			return nil, fmt.Errorf("%w: option %s coverage lookup failed: %v", ErrInvalidSellableCreateShippingSelection, optionID, err)
		}
		hasActive := false
		for _, c := range coverages {
			if c.IsAvailable {
				hasActive = true
				break
			}
		}
		if !hasActive {
			return nil, fmt.Errorf("%w: option %s has no active coverage configured", ErrInvalidSellableCreateShippingSelection, optionID)
		}
	}
	return shippingSetupIDs, nil
}

// ReplaceSellableShippingSelection is the ONE writer for the product-level
// shipping selection. It replaces the full set deterministically: delete all
// existing links, then insert the new set with sort_order. Empty clears all.
// Callers must pass IDs validated by ValidateSellableShippingSelection.
func ReplaceSellableShippingSelection(
	ctx context.Context,
	tx db.Tx,
	productShippingRepo shippingRepo.ProductShippingSetupRepository,
	productID uuid.UUID,
	shippingSetupIDs []uuid.UUID,
) error {
	if err := productShippingRepo.DeleteByProduct(ctx, tx, productID); err != nil {
		return fmt.Errorf("failed to delete existing shipping options: %w", err)
	}
	shippingSetupIDs = uniqueShippingSetupIDs(shippingSetupIDs)
	if len(shippingSetupIDs) == 0 {
		return nil
	}
	if err := productShippingRepo.CreateBulk(ctx, tx, productID, shippingSetupIDs); err != nil {
		return fmt.Errorf("failed to create shipping options: %w", err)
	}
	return nil
}

func uniqueShippingSetupIDs(in []uuid.UUID) []uuid.UUID {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(in))
	out := make([]uuid.UUID, 0, len(in))
	for _, id := range in {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
