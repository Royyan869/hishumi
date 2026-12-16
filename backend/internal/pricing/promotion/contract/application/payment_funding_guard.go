package application

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
)

// Compile-time proof that the promotion contract application authority
// implements the billing-side payment funding guard contract.
var _ billingapp.PromotionFundingPaymentGuard = (*PromotionContractService)(nil)

// LockPromotionContractForPayment locks the promotion contract row after
// billing (canonical payment -> billing -> contract order) and validates the
// initiation-time funding predicate:
//   - contract status is prepared;
//   - approval exists with a canonical approval source;
//   - funding deadline exists and is later than the caller's DB clock;
//   - external creatives still have active status, a normalized destination
//     URL, and at least one image/video media asset.
//
// It executes inside the caller's existing transaction and returns the
// contract funding deadline. It deliberately does not apply the finalizer's
// broader seller-eligibility predicate: initiation must preserve the existing
// payment-time semantics.
func (s *PromotionContractService) LockPromotionContractForPayment(
	ctx context.Context,
	tx db.Tx,
	billing *billingentity.BillingTransaction,
	now time.Time,
) (time.Time, error) {
	if billing == nil || billing.Type != billingentity.TypePromotionContractFunding {
		return time.Time{}, fmt.Errorf("promotion funding payment guard requires promotion contract funding billing")
	}

	contract, err := s.repo.GetForUpdate(ctx, tx, billing.TargetID)
	if err != nil {
		return time.Time{}, fmt.Errorf("lock promotion contract for payment: %w", err)
	}
	if contract.Status != contractEntity.StatusPrepared {
		return time.Time{}, ErrPromotionNotPayable
	}
	// Approval authority is required: a billing row alone never authorizes
	// payment. Explicit Admin approval or a legacy implicit approval is valid.
	if contract.ApprovedAt == nil || !contract.ApprovalSource.IsValid() {
		return time.Time{}, ErrPromotionNotApproved
	}
	if contract.FundingExpiresAt.IsZero() || !contract.FundingExpiresAt.After(now) {
		return time.Time{}, ErrPromotionNotPayable
	}
	if contract.Kind == contractEntity.KindExternal {
		if err := s.ensureExternalCreativePayableForPayment(ctx, tx, contract.ID); err != nil {
			return time.Time{}, err
		}
	}
	return contract.FundingExpiresAt, nil
}

func (s *PromotionContractService) ensureExternalCreativePayableForPayment(
	ctx context.Context,
	tx db.Tx,
	contractID uuid.UUID,
) error {
	targets, err := s.targets.ListTargets(ctx, tx, contractID)
	if err != nil {
		return fmt.Errorf("lock promotion creative: %w", err)
	}
	for _, target := range targets {
		if target == nil || target.TargetType != promoentity.TargetTypeExternalCreative {
			continue
		}
		creative, err := s.creatives.GetCreativeByID(ctx, tx, target.TargetID)
		if err != nil {
			return fmt.Errorf("lock promotion creative: %w", err)
		}
		if creative == nil {
			continue
		}
		if creative.Status != contractEntity.CreativeStatusActive || creative.NormalizedDestinationURL == "" {
			continue
		}
		hasMedia, err := s.creatives.CreativeHasActiveMedia(ctx, tx, creative.ID)
		if err != nil {
			return fmt.Errorf("lock promotion creative: %w", err)
		}
		if hasMedia {
			return nil
		}
	}
	return ErrPromotionCreativeInvalidated
}
