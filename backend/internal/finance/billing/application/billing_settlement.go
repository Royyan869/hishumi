package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

func (s *BillingService) requireDB(op string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("%s: billing local transaction not configured", op)
	}
	return nil
}

// EnsurePromotionFundingBillingLocal creates/reuses the single pending funding
// obligation in a Billing-local transaction. It is idempotent by contract id
// and validates that an existing obligation matches the expected payer/amount.
func (s *BillingService) EnsurePromotionFundingBillingLocal(
	ctx context.Context,
	payerID uuid.UUID,
	contractID uuid.UUID,
	grossAmount int64,
) (*entity.BillingTransaction, error) {
	if err := s.requireDB("EnsurePromotionFundingBillingLocal"); err != nil {
		return nil, err
	}
	if payerID == uuid.Nil || contractID == uuid.Nil || grossAmount <= 0 {
		return nil, fmt.Errorf("EnsurePromotionFundingBillingLocal: payer_id, contract_id and positive amount required")
	}
	var out *entity.BillingTransaction
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		candidate, err := entity.NewBillingTransaction(
			payerID, contractID, entity.TypePromotionContractFunding,
			money.New(grossAmount), 0,
		)
		if err != nil {
			return err
		}
		out, err = s.billingRepo.EnsurePromotionFundingBilling(ctx, tx, candidate)
		if err != nil {
			return err
		}
		if out == nil {
			return fmt.Errorf("ensure promotion funding billing: no billing row returned")
		}
		if out.Type != entity.TypePromotionContractFunding || out.PayerID != payerID ||
			out.TargetID != contractID || out.GrossAmount.Int64() != grossAmount {
			return fmt.Errorf("promotion funding billing mismatch for contract %s", contractID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DeletePendingPromotionFundingBillingLocal removes a pending funding
// obligation created by an approval process that was compensated before its
// promotion transition committed. Non-pending rows are never deleted.
func (s *BillingService) DeletePendingPromotionFundingBillingLocal(
	ctx context.Context,
	billingID uuid.UUID,
) error {
	if err := s.requireDB("DeletePendingPromotionFundingBillingLocal"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return s.billingRepo.DeletePendingPromotionFundingBilling(ctx, tx, billingID)
	})
}

// PromotionFundingBillingByIDLocal reads one funding billing row in a
// Billing-local read transaction.
func (s *BillingService) GetPromotionFundingBillingByIDLocal(
	ctx context.Context,
	billingID uuid.UUID,
) (*entity.BillingTransaction, error) {
	if err := s.requireDB("GetPromotionFundingBillingByIDLocal"); err != nil {
		return nil, err
	}
	if billingID == uuid.Nil {
		return nil, fmt.Errorf("GetPromotionFundingBillingByIDLocal: billing_id required")
	}
	var out *entity.BillingTransaction
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = s.billingRepo.GetByID(ctx, tx, billingID)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				out = nil
				return nil
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PromotionFundingBillingLocal is the read-only query contract for the single
// funding obligation of a contract. Returns (nil, nil) when absent.
func (s *BillingService) PromotionFundingBillingLocal(
	ctx context.Context,
	contractID uuid.UUID,
) (*entity.BillingTransaction, error) {
	if err := s.requireDB("PromotionFundingBillingLocal"); err != nil {
		return nil, err
	}
	var out *entity.BillingTransaction
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = s.billingRepo.GetFundingByContract(ctx, tx, contractID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// MarkPromotionFundingBillingPaidLocal transitions pending -> paid in a
// Billing-local transaction. Returns newlyPaid=false when already paid.
func (s *BillingService) MarkPromotionFundingBillingPaidLocal(
	ctx context.Context,
	billingID uuid.UUID,
) (bool, error) {
	if err := s.requireDB("MarkPromotionFundingBillingPaidLocal"); err != nil {
		return false, err
	}
	var newlyPaid bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		billing, err := s.billingRepo.GetForUpdate(ctx, tx, billingID)
		if err != nil {
			return err
		}
		if billing.Status == entity.StatusPaid {
			return nil
		}
		if err := billing.MarkPaid(); err != nil {
			return fmt.Errorf("invalid billing status: %w", err)
		}
		if err := s.billingRepo.UpdateStatus(ctx, tx, billing); err != nil {
			return err
		}
		newlyPaid = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return newlyPaid, nil
}

// MarkPromotionFundingBillingFailedLocal transitions pending -> failed in a
// Billing-local transaction. Already failed is an idempotent no-op.
func (s *BillingService) MarkPromotionFundingBillingFailedLocal(
	ctx context.Context,
	billingID uuid.UUID,
) error {
	if err := s.requireDB("MarkPromotionFundingBillingFailedLocal"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		billing, err := s.billingRepo.GetForUpdate(ctx, tx, billingID)
		if err != nil {
			return err
		}
		if billing.Status == entity.StatusFailed {
			return nil
		}
		if err := billing.MarkFailed(); err != nil {
			return fmt.Errorf("invalid billing status: %w", err)
		}
		return s.billingRepo.UpdateStatus(ctx, tx, billing)
	})
}

// SettleBillingPayment is the billing settlement entry point. The caller's
// transaction is intentionally unused: billing never participates in a shared
// transaction with Promotion/Finance. The orchestrator drives each domain's
// local command while this billing row itself is mutated only by Billing local
// commands.
func (s *BillingService) SettleBillingPayment(
	ctx context.Context,
	_ db.Tx,
	billingID uuid.UUID,
	paymentID *uuid.UUID,
	paymentMethodCode *string,
	serviceFeeAmount int64,
	settledFromPending bool,
	lateCapture bool,
) (bool, error) {
	if s.fundingOrchestrator == nil {
		return false, fmt.Errorf("promotion contract funding orchestrator is not configured")
	}
	return s.fundingOrchestrator.SettlePromotionFunding(ctx, PromotionFundingSettlementRequest{
		BillingID:          billingID,
		PaymentID:          paymentID,
		PaymentMethodCode:  paymentMethodCode,
		ServiceFeeAmount:   serviceFeeAmount,
		SettledFromPending: settledFromPending,
		LateCapture:        lateCapture,
	})
}

// HandlePromotionLateCapture records a refund liability for a gateway
// settlement that arrived after the local payment intent was terminal.
// REFUND-ONLY: it never changes billing.status or contract.status.
func (s *BillingService) HandlePromotionLateCapture(
	ctx context.Context,
	_ db.Tx,
	billingID uuid.UUID,
	paymentID uuid.UUID,
	serviceFeeAmount int64,
) error {
	if s.fundingOrchestrator == nil {
		return fmt.Errorf("promotion contract funding orchestrator is not configured")
	}
	return s.fundingOrchestrator.RecordPromotionLateCaptureFunding(ctx, PromotionFundingLateCaptureRequest{
		BillingID:        billingID,
		PaymentID:        paymentID,
		ServiceFeeAmount: serviceFeeAmount,
	})
}
