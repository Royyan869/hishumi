// ============================================================================
// DISCOUNT SERVICE - DISCOUNT VALIDATION SOURCE OF TRUTH
// ============================================================================
//
// CANONICAL MODEL (DISCOUNT-003):
// - Discount is seller-funded and seller-created
// - Discount applicability is by SELLING SURFACE ONLY (for_sale / auction / both)
// - No specific item/surface targeting
// - Discount types: percentage, flat_amount
// - Validity: expiry-only (valid_until)
// - Usage: optional total_usage_limit (0 = unlimited)
// - Minimum purchase: optional min_purchase against final transaction price P
// - Anyone who knows the code may attempt to use it
// - PricingToken is the sole transaction-pricing authority
// - Discount does NOT modify forSale.price or auction price
// - Discount is ONLY calculated at checkout time, server-side
// - Discount applies to the FINAL TRANSACTION PRICE, not starting/reference price
//
// BUSINESS RULES:
// - ECONOMIC SAFETY: Discount percentage capped at 50% (MaxDiscountPercentage)
// - COMMISSION SAFETY: final_order_value >= commission_amount (enforced at PricingToken layer)
// - DUPLICATE PREVENTION: One discount per order (database constraint)
// - USAGE LIMITS: Total usage limit enforced
// - MIN PURCHASE: Evaluated against P (final product transaction price)
//
// NO DISCOUNT LOGIC SHALL EXIST OUTSIDE THIS SERVICE.
// ============================================================================
package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/discount/entity"
	repositoryImpl "github.com/hishumi/backend/internal/pricing/discount/infrastructure/repository"
	discountRepo "github.com/hishumi/backend/internal/pricing/discount/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/shopspring/decimal"
)

// DiscountService handles discount operations.
type DiscountService struct {
	repo discountRepo.DiscountRepository
}

// NewDiscountService creates a NewDiscountService.
func NewDiscountService() *DiscountService {
	return &DiscountService{
		repo: repositoryImpl.NewDiscountRepository(),
	}
}

// ============================================================================
// CREATE
// ============================================================================

// CreateDiscountInput contains parameters for creating a discount.
type CreateDiscountInput struct {
	Code            string
	Description     string
	Type            entity.DiscountType
	Value           decimal.Decimal
	MinPurchase     decimal.Decimal
	AppliesTo       entity.DiscountAppliesTo
	SellerID        *uuid.UUID
	ValidUntil      time.Time
	TotalUsageLimit int
}

// CreateDiscount creates a new discount.
//
// The code is canonicalized (ASCII TRIM + ASCII UPPER) and validated (A-Z/0-9,
// 3-20) at this backend boundary before storage, so every writer — mobile,
// direct API, or internal caller — persists the same canonical form.
func (s *DiscountService) CreateDiscount(ctx context.Context, tx db.Tx, input CreateDiscountInput) (*entity.Discount, error) {
	input.Code = entity.CanonicalDiscountCode(input.Code)
	if err := entity.ValidateDiscountCode(input.Code); err != nil {
		return nil, err
	}

	discount, err := entity.NewDiscount(
		input.Code,
		input.Type,
		input.Value,
		input.MinPurchase,
		input.AppliesTo,
		input.SellerID,
		input.ValidUntil,
		input.TotalUsageLimit,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create discount: %w", err)
	}
	discount.Description = input.Description

	if err := s.repo.Create(ctx, tx, discount); err != nil {
		return nil, fmt.Errorf("failed to save discount: %w", err)
	}

	return discount, nil
}

// ============================================================================
// UPDATE
// ============================================================================

// UpdateDiscountInput contains parameters for updating a discount.
//
// IsActive is a tri-state: nil = "do not change the status" (regular edit),
// non-nil = an explicit activation/deactivation action. This lets a regular
// edit preserve the stored status instead of flipping it as a side effect.
type UpdateDiscountInput struct {
	ID              uuid.UUID
	Code            string
	Description     string
	Type            entity.DiscountType
	Value           decimal.Decimal
	MinPurchase     decimal.Decimal
	AppliesTo       entity.DiscountAppliesTo
	SellerID        *uuid.UUID
	ValidUntil      time.Time
	TotalUsageLimit int
	IsActive        *bool
}

// UpdateDiscount updates an existing discount.
//
// IMMUTABILITY (Owner decision, DISCOUNT-007): once a discount has been used
// (current_usage_count > 0), code, type, value, applies_to and min_purchase are
// frozen. The stored discount is read with a row lock so a concurrent order
// recording usage cannot commit between this check and the write.
func (s *DiscountService) UpdateDiscount(ctx context.Context, tx db.Tx, input UpdateDiscountInput) (*entity.Discount, error) {
	// Canonicalize before the immutability comparison so an ASCII case- or
	// surrounding-whitespace-only variant of the stored code is recognized as
	// the SAME canonical code (a no-op), while a genuinely different canonical
	// code is still rejected. Invalid codes are rejected before any DB access.
	input.Code = entity.CanonicalDiscountCode(input.Code)
	if err := entity.ValidateDiscountCode(input.Code); err != nil {
		return nil, err
	}

	existing, err := s.repo.GetByIDForUpdate(ctx, tx, input.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get discount: %w", err)
	}
	if existing == nil {
		return nil, fmt.Errorf("discount not found: id=%s", input.ID)
	}

	// Ownership authority: only the owning seller may update. Enforced here, on
	// the same locked row the write uses, so the delivery layer needs no second
	// (non-locking) read for the same rule.
	if existing.SellerID == nil || input.SellerID == nil || *existing.SellerID != *input.SellerID {
		return nil, fmt.Errorf("forbidden: you can only update your own discounts")
	}

	if err := enforceImmutableFields(existing, input); err != nil {
		return nil, err
	}

	updated, err := entity.NewDiscount(
		input.Code,
		input.Type,
		input.Value,
		input.MinPurchase,
		input.AppliesTo,
		input.SellerID,
		input.ValidUntil,
		input.TotalUsageLimit,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create updated discount: %w", err)
	}

	updated.ID = existing.ID
	updated.Description = input.Description
	updated.CurrentUsageCount = existing.CurrentUsageCount
	updated.CreatedAt = existing.CreatedAt

	// Status changes only when the caller explicitly requests one; otherwise the
	// stored status is preserved.
	updated.IsActive = existing.IsActive
	if input.IsActive != nil {
		updated.IsActive = *input.IsActive
	}

	if err := s.repo.Update(ctx, tx, updated); err != nil {
		return nil, fmt.Errorf("failed to update discount: %w", err)
	}

	return updated, nil
}

// enforceImmutableFields rejects changes to Owner-frozen fields once a discount
// has been used. It is the canonical backend authority that UI locking cannot
// replace.
func enforceImmutableFields(existing *entity.Discount, input UpdateDiscountInput) error {
	if existing.CurrentUsageCount <= 0 {
		return nil
	}
	// input.Code is already canonical (UpdateDiscount canonicalizes it). The
	// stored side is canonicalized here too so identity is capitalization-
	// insensitive: a case variant of the SAME canonical code is a no-op, not a
	// change.
	if input.Code != entity.CanonicalDiscountCode(existing.Code) {
		return &entity.DiscountImmutableFieldError{Code: existing.Code, Field: "code"}
	}
	if input.Type != existing.Type {
		return &entity.DiscountImmutableFieldError{Code: existing.Code, Field: "type"}
	}
	if !input.Value.Equal(existing.Value) {
		return &entity.DiscountImmutableFieldError{Code: existing.Code, Field: "value"}
	}
	if input.AppliesTo != existing.AppliesTo {
		return &entity.DiscountImmutableFieldError{Code: existing.Code, Field: "applies_to"}
	}
	if !input.MinPurchase.Equal(existing.MinPurchase) {
		return &entity.DiscountImmutableFieldError{Code: existing.Code, Field: "min_purchase"}
	}
	return nil
}

// ============================================================================
// DEACTIVATE
// ============================================================================

// DeactivateDiscount deactivates a discount by ID.
func (s *DiscountService) DeactivateDiscount(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if err := s.repo.Deactivate(ctx, tx, id); err != nil {
		return fmt.Errorf("failed to deactivate discount: %w", err)
	}
	return nil
}

// ============================================================================
// GET
// ============================================================================

// GetDiscountByCode retrieves a discount by code. The lookup input is
// canonicalized (ASCII TRIM + ASCII UPPER) and validated against the same
// A-Z/0-9 contract before querying, so any canonical-equivalent input resolves
// to the same row and a contract violation is invalid input, not "not found".
func (s *DiscountService) GetDiscountByCode(ctx context.Context, tx db.Tx, code string) (*entity.Discount, error) {
	code = entity.CanonicalDiscountCode(code)
	// Reject contract violations before touching the database. An invalid
	// input is an invalid-input outcome, never a "not found" outcome.
	if err := entity.ValidateDiscountCode(code); err != nil {
		return nil, err
	}

	discount, err := s.repo.GetByCode(ctx, tx, code)
	if err != nil {
		return nil, fmt.Errorf("failed to get discount by code: %w", err)
	}
	if discount == nil {
		return nil, &entity.DiscountNotFoundError{Code: code}
	}
	return discount, nil
}

// GetDiscountByID retrieves a discount by ID.
func (s *DiscountService) GetDiscountByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*entity.Discount, error) {
	discount, err := s.repo.GetByID(ctx, tx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get discount: %w", err)
	}
	if discount == nil {
		return nil, fmt.Errorf("discount not found: id=%s", id)
	}
	return discount, nil
}

// GetDiscountsBySeller retrieves all discounts for a seller.
func (s *DiscountService) GetDiscountsBySeller(ctx context.Context, tx db.Tx, sellerID uuid.UUID) ([]*entity.Discount, error) {
	discounts, err := s.repo.GetBySeller(ctx, tx, sellerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get seller discounts: %w", err)
	}
	return discounts, nil
}

// ListActiveDiscounts retrieves all currently active discounts.
func (s *DiscountService) ListActiveDiscounts(ctx context.Context, tx db.Tx) ([]*entity.Discount, error) {
	discounts, err := s.repo.ListActive(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to list active discounts: %w", err)
	}
	return discounts, nil
}

// ============================================================================
// VALIDATION
// ============================================================================

// ValidateDiscountInput contains parameters for validating a discount.
type ValidateDiscountInput struct {
	UserID      uuid.UUID
	Code        string
	Subtotal    int64
	ContextType entity.DiscountContextType
	SellerID    *uuid.UUID
}

// ValidateDiscountResult contains the result of discount validation.
type ValidateDiscountResult struct {
	Valid           bool
	Discount        *entity.Discount
	ValidationError error
}

// ValidateDiscount validates if a discount can be used by a user.
//
// Validation order:
// 0. Canonical code contract (canonicalize, then A-Z/0-9, 3-20)
// 1. Code exists
// 2. Active + not expired
// 3. Economic safety (50% cap)
// 4. Seller ownership
// 5. Surface applicability (for_sale/auction/both)
// 6. Min purchase met (against P)
// 7. Usage limits
func (s *DiscountService) ValidateDiscount(ctx context.Context, tx db.Tx, input ValidateDiscountInput) (*ValidateDiscountResult, error) {
	if !input.ContextType.IsValid() {
		return nil, fmt.Errorf("invalid discount context type: %s", input.ContextType)
	}

	// Canonical lookup: a buyer-entered code resolves ignoring capitalization and
	// surrounding ASCII whitespace. Contract violations are reported as invalid
	// input before any query runs; they are never disguised as "not found".
	input.Code = entity.CanonicalDiscountCode(input.Code)
	if err := entity.ValidateDiscountCode(input.Code); err != nil {
		return &ValidateDiscountResult{
			Valid:           false,
			Discount:        nil,
			ValidationError: err,
		}, nil
	}

	discount, err := s.repo.GetByCode(ctx, tx, input.Code)
	if err != nil {
		return nil, fmt.Errorf("failed to get discount: %w", err)
	}
	if discount == nil {
		return &ValidateDiscountResult{
			Valid:    false,
			Discount: nil,
			ValidationError: &entity.DiscountValidationError{
				Code:   input.Code,
				Reason: "discount not found",
			},
		}, nil
	}

	// Active + expiry check
	if !discount.IsActiveNow() {
		var validationError error
		if !discount.IsActive {
			validationError = &entity.DiscountNotActiveError{Code: discount.Code}
		} else {
			now := time.Now()
			if now.After(discount.ValidUntil) {
				validationError = &entity.DiscountExpiredError{Code: discount.Code, ValidUntil: discount.ValidUntil}
			}
		}
		return &ValidateDiscountResult{
			Valid:           false,
			Discount:        discount,
			ValidationError: validationError,
		}, nil
	}

	// Economic safety
	if err := discount.ValidateEconomicSafety(); err != nil {
		return &ValidateDiscountResult{
			Valid:           false,
			Discount:        discount,
			ValidationError: err,
		}, nil
	}

	// Seller ownership
	if discount.SellerID == nil {
		return &ValidateDiscountResult{
			Valid:           false,
			Discount:        discount,
			ValidationError: &entity.DiscountValidationError{Code: discount.Code, Reason: "discount is missing seller ownership"},
		}, nil
	}
	if input.SellerID == nil || *input.SellerID != *discount.SellerID {
		return &ValidateDiscountResult{
			Valid:           false,
			Discount:        discount,
			ValidationError: &entity.DiscountValidationError{Code: discount.Code, Reason: "discount is only valid for the owning seller"},
		}, nil
	}

	// Surface applicability
	if !discount.AppliesTo.AllowsContext(input.ContextType) {
		return &ValidateDiscountResult{
			Valid:    false,
			Discount: discount,
			ValidationError: &entity.DiscountValidationError{
				Code:   discount.Code,
				Reason: fmt.Sprintf("discount is not applicable to %s checkout", input.ContextType),
			},
		}, nil
	}

	// Min purchase check against P (final transaction product price)
	subtotalDec := decimal.NewFromInt(input.Subtotal)
	if err := discount.MeetsMinPurchase(subtotalDec); err != nil {
		return &ValidateDiscountResult{
			Valid:           false,
			Discount:        discount,
			ValidationError: err,
		}, nil
	}

	// Usage limits
	if err := discount.CanBeUsedBy(); err != nil {
		return &ValidateDiscountResult{
			Valid:           false,
			Discount:        discount,
			ValidationError: err,
		}, nil
	}

	return &ValidateDiscountResult{
		Valid:    true,
		Discount: discount,
	}, nil
}

// ============================================================================
// CALCULATION
// ============================================================================

// CalculateDiscount calculates the discount amount for a given discount and subtotal (P).
func (s *DiscountService) CalculateDiscount(discount *entity.Discount, subtotal int64) (*entity.DiscountApplicationResult, error) {
	subtotalDec := decimal.NewFromInt(subtotal)
	discountAmount := discount.CalculateDiscountAmount(subtotalDec)

	return entity.NewDiscountApplicationResult(discount, discountAmount, subtotalDec), nil
}

// ============================================================================
// USAGE RECORDING
// ============================================================================

// RecordUsage records a discount usage after successful order creation.
//
// ORDER-TIME REVALIDATION: the discount row is locked FOR UPDATE and its
// active/expiry/usage-limit rules are re-checked at the moment the pricing
// token is consumed. This closes the window between preview and order creation:
// a discount that was deactivated, expired, or exhausted after the preview can
// no longer be honored. The row lock also serializes concurrent consumption, so
// two orders cannot both take the last remaining quota.
func (s *DiscountService) RecordUsage(ctx context.Context, tx db.Tx, discountID, userID, orderID uuid.UUID) error {
	discount, err := s.repo.GetByIDForUpdate(ctx, tx, discountID)
	if err != nil {
		return fmt.Errorf("failed to lock discount for usage: %w", err)
	}
	if discount == nil {
		return &entity.DiscountValidationError{Reason: "discount no longer exists"}
	}
	if err := discount.CanBeUsedBy(); err != nil {
		return err
	}

	existing, err := s.repo.GetUsageByUserAndOrder(ctx, tx, userID, orderID)
	if err != nil {
		return fmt.Errorf("failed to check existing usage: %w", err)
	}
	if existing != nil {
		return nil
	}

	usage := entity.NewDiscountUsage(discountID, userID, orderID)
	if err := s.repo.RecordUsage(ctx, tx, usage); err != nil {
		return fmt.Errorf("failed to record usage: %w", err)
	}

	if err := s.repo.IncrementUsageCount(ctx, tx, discountID); err != nil {
		return fmt.Errorf("failed to increment usage count: %w", err)
	}

	return nil
}

// ReleaseUsage compensates a previously recorded usage for one order. It is
// idempotent and must run inside the Pricing domain's local transaction.
func (s *DiscountService) ReleaseUsage(ctx context.Context, tx db.Tx, discountID, userID, orderID uuid.UUID) error {
	discount, err := s.repo.GetByIDForUpdate(ctx, tx, discountID)
	if err != nil {
		return fmt.Errorf("failed to lock discount for usage release: %w", err)
	}
	if discount == nil {
		return nil
	}
	if _, err := s.repo.ReleaseUsage(ctx, tx, discountID, userID, orderID); err != nil {
		return fmt.Errorf("failed to release discount usage: %w", err)
	}
	return nil
}

// ============================================================================
// CHECKOUT INTEGRATION
// ============================================================================

// ApplyDiscountAtCheckout applies a discount at checkout time.
func (s *DiscountService) ApplyDiscountAtCheckout(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	code string,
	subtotal int64,
	contextType entity.DiscountContextType,
	sellerID *uuid.UUID,
) (*entity.DiscountApplicationResult, error) {
	validation, err := s.ValidateDiscount(ctx, tx, ValidateDiscountInput{
		UserID:      userID,
		Code:        code,
		Subtotal:    subtotal,
		ContextType: contextType,
		SellerID:    sellerID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to validate discount: %w", err)
	}

	if !validation.Valid {
		return nil, validation.ValidationError
	}

	result, err := s.CalculateDiscount(validation.Discount, subtotal)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate discount: %w", err)
	}

	return result, nil
}
