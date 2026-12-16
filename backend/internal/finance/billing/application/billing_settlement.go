package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	"github.com/hishumi/backend/pkg/db"
)

// SettleBillingPayment is the ONE canonical billing settlement authority for
// Promotion contract funding (and any other billing type that reaches it).
//
// Lock contract: the caller MUST already hold the payment row (when paymentID is
// non-nil) before this method locks the billing row. This preserves the global
// payment -> billing -> contract order.
//
// lateCapture is true for a gateway settlement of a payment whose local intent
// is already terminal/superseded. Such a settlement is refund-only: it never
// changes billing status and never activates/finalizes the contract.
//
// settledFromPending is true when the caller just transitioned the payment row
// from pending to settlement/capture in this same transaction. If the billing is
// already paid, that proves this is a distinct second settlement: it is
// refund-only, never a second funding entry. A duplicate notification for the
// already-settled funding payment must pass false and is a no-op.
func (s *BillingService) SettleBillingPayment(
	ctx context.Context,
	tx db.Tx,
	billingID uuid.UUID,
	paymentID *uuid.UUID,
	paymentMethodCode *string,
	serviceFeeAmount int64,
	settledFromPending bool,
	lateCapture bool,
) (bool, error) {
	// Cutover freeze. Every production caller already holds the freeze guard
	// from its outer transaction; re-acquiring the shared lock in the same
	// transaction is a no-op success, so this also covers direct callers.
	// The payment row (when present) is already locked by the caller — safe
	// because the freeze transaction never waits on row locks.
	if err := cutover.AssertWritable(ctx, tx); err != nil {
		return false, err
	}
	billing, err := s.billingRepo.GetForUpdate(ctx, tx, billingID)
	if err != nil {
		return false, err
	}
	if billing.Type != entity.TypePromotionContractFunding {
		return false, fmt.Errorf("unsupported billing type: %s", billing.Type)
	}

	if lateCapture {
		if paymentID == nil || *paymentID == uuid.Nil {
			return false, fmt.Errorf("billing late capture: payment_id required")
		}
		if s.fundingFinalizer == nil {
			return false, fmt.Errorf("promotion contract funding finalizer is not configured")
		}
		// REFUND-ONLY: never mutate billing.status here. The contract lifecycle
		// (expiry/cancel/stop/finalizer) owns that status.
		if err := s.fundingFinalizer.RecordPromotionLateCapture(
			ctx, tx, billing, *paymentID, serviceFeeAmount,
		); err != nil {
			return false, err
		}
		if err := s.recordPaymentFee(ctx, tx, paymentID, billing.ID, serviceFeeAmount); err != nil {
			return false, err
		}
		return false, nil
	}

	if billing.Status == entity.StatusFailed {
		// The obligation was closed before this settlement arrived. Record the
		// refund liability; never fund or activate.
		if paymentID != nil && *paymentID != uuid.Nil && s.fundingFinalizer != nil {
			if err := s.fundingFinalizer.RecordPromotionLateCapture(
				ctx, tx, billing, *paymentID, serviceFeeAmount,
			); err != nil {
				return false, err
			}
			if err := s.recordPaymentFee(ctx, tx, paymentID, billing.ID, serviceFeeAmount); err != nil {
				return false, err
			}
		}
		return false, nil
	}

	if billing.Status == entity.StatusPaid {
		// A payment that was pending in this transaction cannot be the payment
		// that already funded the billing (payment + billing commit together).
		// It is therefore a distinct second settlement and is refund-only.
		if settledFromPending && paymentID != nil && *paymentID != uuid.Nil && s.fundingFinalizer != nil {
			if err := s.fundingFinalizer.RecordPromotionLateCapture(
				ctx, tx, billing, *paymentID, serviceFeeAmount,
			); err != nil {
				return false, err
			}
			if err := s.recordPaymentFee(ctx, tx, paymentID, billing.ID, serviceFeeAmount); err != nil {
				return false, err
			}
		}
		return false, nil
	}

	if s.fundingFinalizer == nil {
		return false, fmt.Errorf("promotion contract funding finalizer is not configured")
	}
	outcome, err := s.fundingFinalizer.FinalizePromotionContractFunding(
		ctx, tx, billing, paymentID, paymentMethodCode, serviceFeeAmount,
	)
	if err != nil {
		return false, err
	}

	newlyPaid := false
	switch outcome {
	case PromotionFundingPaid:
		if billing.Status != entity.StatusPaid {
			if err := billing.MarkPaid(); err != nil {
				return false, fmt.Errorf("invalid billing status: %w", err)
			}
			if err := s.billingRepo.UpdateStatus(ctx, tx, billing); err != nil {
				return false, err
			}
			newlyPaid = true
		}
	case PromotionFundingRefundOnly:
		if billing.Status == entity.StatusPending {
			if err := billing.MarkFailed(); err != nil {
				return false, fmt.Errorf("invalid billing status: %w", err)
			}
			if err := s.billingRepo.UpdateStatus(ctx, tx, billing); err != nil {
				return false, err
			}
		}
	case PromotionFundingNoChange:
		// no state change
	default:
		return false, fmt.Errorf("unknown promotion funding outcome: %s", outcome)
	}

	if err := s.recordPaymentFee(ctx, tx, paymentID, billing.ID, serviceFeeAmount); err != nil {
		return false, err
	}
	return newlyPaid, nil
}

func (s *BillingService) recordPaymentFee(
	ctx context.Context,
	tx db.Tx,
	paymentID *uuid.UUID,
	billingID uuid.UUID,
	serviceFeeAmount int64,
) error {
	if paymentID == nil || *paymentID == uuid.Nil || serviceFeeAmount <= 0 || s.financeService == nil {
		return nil
	}
	if err := s.financeService.RecordBillingPaymentFeeRevenue(
		ctx, tx, *paymentID, billingID, serviceFeeAmount,
	); err != nil {
		return fmt.Errorf("record billing payment fee revenue: %w", err)
	}
	return nil
}
