package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	escrowEntity "github.com/hishumi/backend/internal/core/escrow/entity"
	"github.com/hishumi/backend/internal/finance/refund/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
	"go.uber.org/zap"
)

// ErrGatewayRefundInquiryNotSupported is returned when the configured gateway
// client has no read-only refund inquiry. Recovery must fail closed rather
// than re-sending a refund that might already have succeeded.
var ErrGatewayRefundInquiryNotSupported = errors.New("gateway refund status inquiry not supported")

// EnsureResolutionRefund is the recovery-safe execution entry point for a
// Resolution Case refund. It:
//   - reuses the stable resolution_case_<caseID> refund_key;
//   - never dispatches a second gateway refund when the gateway already
//     recorded the first one;
//   - reconciles escrow/ledger when the gateway succeeded but the internal
//     webhook acknowledgment was lost;
//   - leaves the case pending (not closed, not failed) when status is unknown.
func (s *RefundService) EnsureResolutionRefund(
	ctx context.Context,
	tx db.Tx,
	in ResolutionRefundInput,
) (*ResolutionRefundResult, error) {
	if s.gatewayClient == nil {
		return nil, ErrGatewayClientNotConfigured
	}
	sys := SystemRefundInput{
		OrderID:        in.OrderID,
		BuyerID:        in.BuyerID,
		SellerID:       in.SellerID,
		AdminID:        in.ReviewerID,
		ProductAmount:  in.ProductAmount,
		ShippingAmount: in.ShippingAmount,
		PD:             in.PD,
		S:              in.S,
		C:              in.C,
		Reason:         in.Reason,
		Description:    in.Description,
		IdempotencyKey: in.IdempotencyKey,
	}
	cashRefund, err := validateSystemRefundInput(sys)
	if err != nil {
		return nil, err
	}

	existing, err := s.refundRepo.GetByGatewayIdempotencyKey(ctx, tx, in.IdempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("resolution refund: idempotency lookup: %w", err)
	}

	refund := existing
	created := false
	if refund == nil {
		candidate := entity.NewSystemRefund(
			in.OrderID, in.BuyerID, in.SellerID, in.ReviewerID,
			in.Reason, in.ProductAmount, in.ShippingAmount, in.Description,
		)
		didCreate, authoritative, err := s.refundRepo.Create(ctx, tx, candidate)
		if err != nil {
			return nil, fmt.Errorf("resolution refund: create: %w", err)
		}
		refund, created = authoritative, didCreate
	}

	// CANONICAL LOCK ORDER: ORDER → REFUND → CASE. Callers (Execute) already
	// hold the ORDER row lock. Lock the refund before any status mutation so a
	// concurrent callback cannot interleave a stale state write.
	locked, err := s.refundRepo.GetForUpdate(ctx, tx, refund.ID)
	if err != nil {
		return nil, fmt.Errorf("resolution refund: lock refund: %w", err)
	}
	if locked == nil {
		return nil, fmt.Errorf("resolution refund: refund %s not found after lock", refund.ID)
	}
	refund = locked

	if refund.GatewayStatus == entity.GatewayRefundSucceeded {
		if err := s.reconcileSucceededResolutionRefund(ctx, tx, refund, cashRefund, chargeIDOf(refund)); err != nil {
			return nil, err
		}
		return resolutionResult(refund, ResolutionRefundSucceeded), nil
	}

	if !created {
		inquiry, inquiryErr := s.queryGatewayRefundStatus(ctx, refund.OrderID, in.IdempotencyKey)
		if inquiryErr != nil {
			s.gatewayLog().Warn("resolution_refund_inquiry_unavailable",
				zap.String("refund_id", refund.ID.String()),
				zap.String("order_id", refund.OrderID.String()),
				zap.String("refund_key", in.IdempotencyKey),
				zap.Error(inquiryErr),
			)
			return resolutionResult(refund, ResolutionRefundUnknown), nil
		}
		if inquiry != nil && inquiry.Found {
			if inquiry.Amount <= 0 || inquiry.Amount != cashRefund {
				s.gatewayLog().Error("resolution_refund_amount_mismatch",
					zap.String("refund_id", refund.ID.String()),
					zap.String("order_id", refund.OrderID.String()),
					zap.String("refund_key", in.IdempotencyKey),
					zap.Int64("gateway_amount", inquiry.Amount),
					zap.Int64("expected_amount", cashRefund),
				)
				return resolutionResult(refund, ResolutionRefundUnknown), nil
			}
			if inquiry.TransactionStatus != string(midtrans.StatusRefund) &&
				inquiry.TransactionStatus != string(midtrans.StatusPartialRefund) {
				// The gateway knows the transaction but the refund is not final.
				return resolutionResult(refund, ResolutionRefundPending), nil
			}
			if err := s.reconcileSucceededResolutionRefund(ctx, tx, refund, cashRefund, inquiry.ChargeID); err != nil {
				return nil, err
			}
			return resolutionResult(refund, ResolutionRefundSucceeded), nil
		}
		// Midtrans documentation: if the attempt is absent from GET Status it
		// was not acknowledged, so retrying the same refund_key is safe and
		// cannot create a second refund for the same decision.
	}

	_, dispatchErr := s.InitiateGatewayRefund(ctx, tx, InitiateGatewayRefundInput{
		RefundID:        refund.ID,
		Amount:          cashRefund,
		Reason:          string(in.Reason),
		IdempotencyKey:  in.IdempotencyKey,
		CallerID:        auth.SystemCallerID,
		CallerType:      GatewayRefundCallerTypeSystem,
		ForceRedispatch: !created,
	})

	refreshed, reloadErr := s.refundRepo.GetByID(ctx, tx, refund.ID)
	if reloadErr != nil {
		return nil, fmt.Errorf("resolution refund: reload after dispatch: %w", reloadErr)
	}
	if refreshed != nil {
		refund = refreshed
	}
	if dispatchErr != nil {
		s.gatewayLog().Warn("resolution_refund_dispatch_failed",
			zap.String("refund_id", refund.ID.String()),
			zap.String("order_id", refund.OrderID.String()),
			zap.Error(dispatchErr),
		)
		return resolutionResult(refund, ResolutionRefundFailed), nil
	}
	return resolutionResult(refund, ResolutionRefundPending), nil
}

func (s *RefundService) reconcileSucceededResolutionRefund(
	ctx context.Context,
	tx db.Tx,
	refund *entity.Refund,
	cashRefund int64,
	chargeID string,
) error {
	order, err := s.orderRepo.GetForUpdate(ctx, tx, refund.OrderID)
	if err != nil {
		return fmt.Errorf("resolution refund reconcile: load order: %w", err)
	}
	escrow, err := s.escrowService.GetEscrowForOrder(ctx, tx, refund.OrderID)
	if err != nil {
		return fmt.Errorf("resolution refund reconcile: load escrow: %w", err)
	}
	if escrow == nil {
		return fmt.Errorf("resolution refund reconcile: no escrow for order %s", refund.OrderID)
	}
	if escrow.Status != escrowEntity.EscrowStatusHolding {
		if refund.GatewayStatus == entity.GatewayRefundSucceeded {
			// Financial reversal already applied by a previous successful
			// acknowledgment/recovery. Do not run it again; only repair the
			// linkage fields if they were left behind.
			if refund.GatewayRefundID == nil && chargeID != "" {
				id := chargeID
				refund.GatewayRefundID = &id
			}
			if refund.FinalRefundAmount == nil {
				amount := cashRefund
				refund.FinalRefundAmount = &amount
			}
			refund.UpdatedAt = time.Now()
			return s.refundRepo.Update(ctx, tx, refund)
		}
		// SELLER EARNINGS FINALITY — CANONICAL BUSINESS RULE (Owner decision,
	// final; see backend/internal/commerce/order/README.md). Released seller
	// earnings are FINAL: a successful gateway refund for an already-released
	// escrow must NOT pull funds from SELLER_PAYABLE. Fail closed here; do
	// not add a clawback or seller-debt recovery path.
	return fmt.Errorf("post-release refund acknowledgement is disabled for unresolved refund %s", refund.ID)
	}
	return s.applySucceededGatewayRefund(ctx, tx, refund, order, cashRefund, chargeID, time.Now(), false)
}

func (s *RefundService) queryGatewayRefundStatus(
	ctx context.Context,
	orderID uuid.UUID,
	refundKey string,
) (*midtrans.RefundInquiry, error) {
	inquirer, ok := s.gatewayClient.(GatewayRefundInquirer)
	if !ok {
		return nil, ErrGatewayRefundInquiryNotSupported
	}
	return inquirer.QueryRefundStatus(ctx, orderID.String(), refundKey)
}

func resolutionResult(refund *entity.Refund, outcome ResolutionRefundOutcome) *ResolutionRefundResult {
	return &ResolutionRefundResult{
		RefundID:      refund.ID,
		GatewayStatus: refund.GatewayStatus,
		Outcome:       outcome,
	}
}

func chargeIDOf(refund *entity.Refund) string {
	if refund != nil && refund.GatewayRefundID != nil {
		return *refund.GatewayRefundID
	}
	return ""
}
