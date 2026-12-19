package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

func (s *PromotionContractService) decodeSettlementPayload(proc *promotionProcess) (settlementProcessPayload, error) {
	var payload settlementProcessPayload
	if err := json.Unmarshal(proc.Payload, &payload); err != nil {
		return payload, fmt.Errorf("decode settlement process payload: %w", err)
	}
	return payload, nil
}

func settlementRequestToPayload(req billingapp.PromotionFundingSettlementRequest) settlementProcessPayload {
	p := settlementProcessPayload{
		BillingID:          req.BillingID.String(),
		PaymentMethodCode:  req.PaymentMethodCode,
		ServiceFeeAmount:   req.ServiceFeeAmount,
		SettledFromPending: req.SettledFromPending,
		LateCapture:        req.LateCapture,
	}
	if req.PaymentID != nil && *req.PaymentID != uuid.Nil {
		v := req.PaymentID.String()
		p.PaymentID = &v
	}
	return p
}

func settlementPayloadToRequest(p settlementProcessPayload) (billingapp.PromotionFundingSettlementRequest, error) {
	billingID, err := uuid.Parse(p.BillingID)
	if err != nil {
		return billingapp.PromotionFundingSettlementRequest{}, fmt.Errorf("decode settlement billing id: %w", err)
	}
	req := billingapp.PromotionFundingSettlementRequest{
		BillingID:          billingID,
		PaymentMethodCode:  p.PaymentMethodCode,
		ServiceFeeAmount:   p.ServiceFeeAmount,
		SettledFromPending: p.SettledFromPending,
		LateCapture:        p.LateCapture,
	}
	if p.PaymentID != nil && *p.PaymentID != "" {
		id, err := uuid.Parse(*p.PaymentID)
		if err != nil {
			return req, fmt.Errorf("decode settlement payment id: %w", err)
		}
		req.PaymentID = &id
	}
	return req, nil
}

// RecordPromotionLateCaptureFunding records a refund liability for a terminal
// late gateway capture. Finance executes its own local transaction; no
// promotion contract state is mutated.
func (s *PromotionContractService) RecordPromotionLateCaptureFunding(
	ctx context.Context,
	req billingapp.PromotionFundingLateCaptureRequest,
) error {
	if req.BillingID == uuid.Nil || req.PaymentID == uuid.Nil {
		return fmt.Errorf("promotion late capture: billing_id and payment_id required")
	}
	if s.billing == nil || s.promotionFinance == nil {
		return fmt.Errorf("promotion late capture: billing/finance authority not configured")
	}
	return s.recordPromotionLateCaptureByBillingID(ctx, req)
}

func (s *PromotionContractService) recordPromotionLateCaptureByBillingID(
	ctx context.Context,
	req billingapp.PromotionFundingLateCaptureRequest,
) error {
	billing, err := s.billing.GetPromotionFundingBillingByIDLocal(ctx, req.BillingID)
	if err != nil {
		return fmt.Errorf("read billing for late capture: %w", err)
	}
	if billing == nil {
		return fmt.Errorf("billing not found: %s", req.BillingID)
	}
	if billing.Type != billingentity.TypePromotionContractFunding {
		return fmt.Errorf("unsupported billing type: %s", billing.Type)
	}
	if err := s.promotionFinance.RecordPromotionLateCaptureRefundLocal(
		ctx, req.PaymentID, billing.TargetID, billing.PayerID, billing.GrossAmount.Int64(),
	); err != nil {
		return err
	}
	if req.ServiceFeeAmount > 0 {
		if err := s.promotionFinance.RecordBillingPaymentFeeRevenueLocal(
			ctx, req.PaymentID, billing.ID, req.ServiceFeeAmount,
		); err != nil {
			return fmt.Errorf("record billing payment fee revenue: %w", err)
		}
	}
	return nil
}

// SettlePromotionFunding is the durable Promotion-side funding settlement
// process. Billing calls this after payment truth; each domain step runs in its
// own local transaction and the process row makes retries/recovery idempotent.
func (s *PromotionContractService) SettlePromotionFunding(
	ctx context.Context,
	req billingapp.PromotionFundingSettlementRequest,
) (bool, error) {
	if req.BillingID == uuid.Nil {
		return false, fmt.Errorf("settle promotion funding: billing_id required")
	}
	if s.billing == nil || s.promotionFinance == nil {
		return false, fmt.Errorf("settle promotion funding: billing/finance authority not configured")
	}
	billing, err := s.billing.GetPromotionFundingBillingByIDLocal(ctx, req.BillingID)
	if err != nil {
		return false, fmt.Errorf("read promotion funding billing: %w", err)
	}
	if billing == nil {
		return false, fmt.Errorf("billing not found: %s", req.BillingID)
	}
	if billing.Type != billingentity.TypePromotionContractFunding {
		return false, fmt.Errorf("unsupported billing type: %s", billing.Type)
	}
	contractID := billing.TargetID
	if contractID == uuid.Nil {
		return false, fmt.Errorf("promotion funding billing has no contract target")
	}

	lockOwner, err := s.acquirePromotionContractLock(ctx, contractID, promotionProcessKindFundingSettlement, 5*time.Second)
	if err != nil {
		return false, err
	}
	defer s.releasePromotionContractLock(ctx, contractID, lockOwner)

	payload := settlementRequestToPayload(req)
	paymentPart := "none"
	if req.PaymentID != nil && *req.PaymentID != uuid.Nil {
		paymentPart = req.PaymentID.String()
	}
	key := fmt.Sprintf("promotion.funding:%s:%s:%t:%t",
		req.BillingID.String(), paymentPart, req.SettledFromPending, req.LateCapture)
	proc, _, err := s.ensurePromotionProcess(
		ctx, contractID, promotionProcessKindFundingSettlement, key,
		processFingerprint(payload), payload,
	)
	if err != nil {
		return false, err
	}
	if proc.Status == promotionProcessCompleted {
		return false, nil
	}
	if proc.Status != promotionProcessPending {
		return false, fmt.Errorf("promotion funding process is in terminal status %s", proc.Status)
	}
	paid, err := s.runSettlementProcessLocked(ctx, proc)
	if err != nil {
		s.recordPromotionProcessRetry(ctx, proc.ID, err)
		return false, err
	}
	return paid, nil
}

func (s *PromotionContractService) runSettlementProcessLocked(
	ctx context.Context,
	proc *promotionProcess,
) (bool, error) {
	payload, err := s.decodeSettlementPayload(proc)
	if err != nil {
		return false, err
	}
	req, err := settlementPayloadToRequest(payload)
	if err != nil {
		return false, err
	}
	billing, err := s.billing.GetPromotionFundingBillingByIDLocal(ctx, req.BillingID)
	if err != nil {
		return false, fmt.Errorf("read promotion funding billing: %w", err)
	}
	if billing == nil {
		return false, fmt.Errorf("billing not found: %s", req.BillingID)
	}
	if billing.Type != billingentity.TypePromotionContractFunding {
		return false, fmt.Errorf("unsupported billing type: %s", billing.Type)
	}

	if req.LateCapture {
		if req.PaymentID == nil || *req.PaymentID == uuid.Nil {
			return false, fmt.Errorf("billing late capture: payment_id required")
		}
		if err := s.promotionFinance.RecordPromotionLateCaptureRefundLocal(
			ctx, *req.PaymentID, billing.TargetID, billing.PayerID, billing.GrossAmount.Int64(),
		); err != nil {
			return false, err
		}
		if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
			return false, err
		}
		if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
			return false, err
		}
		return false, nil
	}

	if billing.Status == billingentity.StatusFailed {
		if req.PaymentID != nil && *req.PaymentID != uuid.Nil {
			if err := s.promotionFinance.RecordPromotionLateCaptureRefundLocal(
				ctx, *req.PaymentID, billing.TargetID, billing.PayerID, billing.GrossAmount.Int64(),
			); err != nil {
				return false, err
			}
			if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
				return false, err
			}
		}
		if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
			return false, err
		}
		return false, nil
	}

	if billing.Status == billingentity.StatusPaid {
		if (req.SettledFromPending || req.LateCapture) && req.PaymentID != nil && *req.PaymentID != uuid.Nil {
			if err := s.promotionFinance.RecordPromotionLateCaptureRefundLocal(
				ctx, *req.PaymentID, billing.TargetID, billing.PayerID, billing.GrossAmount.Int64(),
			); err != nil {
				return false, err
			}
			if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
				return false, err
			}
		}
		if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
			return false, err
		}
		return false, nil
	}
	if billing.Status != billingentity.StatusPending {
		return false, fmt.Errorf("unsupported billing status: %s", billing.Status)
	}

	// Read contract state in Promotion's own local transaction.
	var contract *entity.Contract
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByID(ctx, tx, billing.TargetID)
		if err != nil {
			return err
		}
		contract = c
		return nil
	}); err != nil {
		return false, err
	}
	if contract.SellerID != billing.PayerID {
		return false, ErrPromotionContractNotOwned
	}

	switch contract.Status {
	case entity.StatusFinalized:
		if req.PaymentID != nil && *req.PaymentID != uuid.Nil {
			if err := s.promotionFinance.RecordPromotionLateCaptureRefundLocal(
				ctx, *req.PaymentID, contract.ID, contract.SellerID, billing.GrossAmount.Int64(),
			); err != nil {
				return false, err
			}
		}
		if err := s.billing.MarkPromotionFundingBillingFailedLocal(ctx, billing.ID); err != nil {
			return false, fmt.Errorf("close promotion funding billing after finalization: %w", err)
		}
		if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
			return false, err
		}
		if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
			return false, err
		}
		return false, nil

	case entity.StatusActive:
		balance, err := s.promotionFinance.PromotionAllocationBalance(ctx, contract.ID, contract.SellerID)
		if err != nil {
			return false, err
		}
		if balance != contract.BudgetRupiah {
			return false, fmt.Errorf("active contract %s has partial allocation %d/%d", contract.ID, balance, contract.BudgetRupiah)
		}
		newlyPaid, err := s.billing.MarkPromotionFundingBillingPaidLocal(ctx, billing.ID)
		if err != nil {
			return false, fmt.Errorf("mark billing paid: %w", err)
		}
		if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
			return false, err
		}
		if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
			return false, err
		}
		return newlyPaid, nil

	case entity.StatusPrepared:
		return s.settlePreparedFundingLocked(ctx, proc, req, billing, contract)

	default:
		return false, fmt.Errorf("promotion funding finalizer: contract status %s cannot be funded", contract.Status)
	}
}

func (s *PromotionContractService) recordSettlementFee(
	ctx context.Context,
	req billingapp.PromotionFundingSettlementRequest,
	billingID uuid.UUID,
) error {
	if req.PaymentID == nil || *req.PaymentID == uuid.Nil || req.ServiceFeeAmount <= 0 {
		return nil
	}
	if err := s.promotionFinance.RecordBillingPaymentFeeRevenueLocal(
		ctx, *req.PaymentID, billingID, req.ServiceFeeAmount,
	); err != nil {
		return fmt.Errorf("record billing payment fee revenue: %w", err)
	}
	return nil
}

func (s *PromotionContractService) settlePreparedFundingLocked(
	ctx context.Context,
	proc *promotionProcess,
	req billingapp.PromotionFundingSettlementRequest,
	billing *billingentity.BillingTransaction,
	contract *entity.Contract,
) (bool, error) {
	if contract.ApprovedAt == nil || !contract.ApprovalSource.IsValid() {
		return false, ErrPromotionNotApproved
	}
	var eligible bool
	var now time.Time
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetForUpdate(ctx, tx, contract.ID)
		if err != nil {
			return err
		}
		if c.Status != entity.StatusPrepared {
			contract.Status = c.Status
			return nil
		}
		var eligibleErr error
		eligible, eligibleErr = s.fundingEligible(ctx, tx, c)
		if eligibleErr != nil {
			return eligibleErr
		}
		now, err = s.repo.GetDBTime(ctx, tx)
		return err
	}); err != nil {
		return false, err
	}
	if contract.Status != entity.StatusPrepared {
		return false, fmt.Errorf("promotion funding finalizer: contract status %s cannot be funded", contract.Status)
	}
	deadlinePassed := !now.Before(contract.FundingExpiresAt)
	balance, err := s.promotionFinance.PromotionAllocationBalance(ctx, contract.ID, contract.SellerID)
	if err != nil {
		return false, err
	}

	if balance == contract.BudgetRupiah {
		if !deadlinePassed && eligible {
			if err := s.activatePreparedFromSettlement(ctx, contract.ID); err != nil {
				return false, err
			}
			newlyPaid, err := s.billing.MarkPromotionFundingBillingPaidLocal(ctx, billing.ID)
			if err != nil {
				return false, fmt.Errorf("mark billing paid: %w", err)
			}
			if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
				return false, err
			}
			if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
				return false, err
			}
			return newlyPaid, nil
		}
		reason := entity.TerminalFundingFailed
		if deadlinePassed {
			reason = entity.TerminalPaymentExpired
		}
		paidTrue := true
		finPayload := s.newFinalizationRequestPayload(
			contract.ID, reason, nil, "", "", nil,
			string(audit.ActorTypeSystem), nil, "finance.promotion_funding_finalizer",
			audit.ActionPromotionContractFundingFailed,
			map[string]any{
				"kind":             string(contract.Kind),
				"terminal_reason":  reason.String(),
				"refund_liability": true,
			},
			false, &paidTrue,
		)
		if _, _, err := s.ensureAndRunFinalizationLocked(ctx, finPayload); err != nil {
			return false, err
		}
		newlyPaid, err := s.billing.MarkPromotionFundingBillingPaidLocal(ctx, billing.ID)
		if err != nil {
			return false, fmt.Errorf("mark billing paid: %w", err)
		}
		if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
			return false, err
		}
		if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
			return false, err
		}
		return newlyPaid, nil
	}

	if balance != contract.CreditAppliedRupiah {
		return false, fmt.Errorf("prepared contract %s has unexpected allocation %d (credit=%d)", contract.ID, balance, contract.CreditAppliedRupiah)
	}
	if deadlinePassed || !eligible {
		reason := entity.TerminalFundingFailed
		if deadlinePassed {
			reason = entity.TerminalPaymentExpired
		}
		if req.PaymentID != nil && *req.PaymentID != uuid.Nil {
			if err := s.promotionFinance.RecordPromotionLateCaptureRefundLocal(
				ctx, *req.PaymentID, contract.ID, contract.SellerID, billing.GrossAmount.Int64(),
			); err != nil {
				return false, err
			}
		}
		finPayload := s.newFinalizationRequestPayload(
			contract.ID, reason, nil, "", "", nil,
			string(audit.ActorTypeSystem), nil, "finance.promotion_funding_finalizer",
			audit.ActionPromotionContractFundingFailed,
			map[string]any{
				"kind":            string(contract.Kind),
				"terminal_reason": reason.String(),
				"refund_only":     true,
			},
			false, nil,
		)
		if _, _, err := s.ensureAndRunFinalizationLocked(ctx, finPayload); err != nil {
			return false, err
		}
		if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
			return false, err
		}
		if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
			return false, err
		}
		return false, nil
	}

	if billing.GrossAmount.Int64() != contract.AmountDueRupiah {
		return false, fmt.Errorf("promotion funding amount mismatch: billing=%d due=%d", billing.GrossAmount.Int64(), contract.AmountDueRupiah)
	}
	if err := s.promotionFinance.RecordPromotionContractFundingLocal(
		ctx, contract.ID, contract.SellerID, contract.AmountDueRupiah,
	); err != nil {
		return false, err
	}
	if err := s.activatePreparedFromSettlement(ctx, contract.ID); err != nil {
		// Activation (including its outbox + mandatory audit) rolled back.
		// Reverse the direct funding generation so no phantom allocation
		// remains; retry/recovery re-applies it idempotently.
		_ = s.promotionFinance.ReversePromotionContractFundingLocal(
			ctx, contract.ID, contract.SellerID, contract.AmountDueRupiah,
		)
		return false, err
	}
	newlyPaid, err := s.billing.MarkPromotionFundingBillingPaidLocal(ctx, billing.ID)
	if err != nil {
		return false, fmt.Errorf("mark billing paid: %w", err)
	}
	if err := s.recordSettlementFee(ctx, req, billing.ID); err != nil {
		return false, err
	}
	if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
		return false, err
	}
	return newlyPaid, nil
}

func (s *PromotionContractService) activatePreparedFromSettlement(ctx context.Context, contractID uuid.UUID) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetForUpdate(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.Status == entity.StatusActive {
			return nil
		}
		if c.Status != entity.StatusPrepared {
			return ErrPromotionNotPayable
		}
		if c.ApprovedAt == nil || !c.ApprovalSource.IsValid() {
			return ErrPromotionNotApproved
		}
		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return err
		}
		c.Status = entity.StatusActive
		c.PlannedStart = now
		c.PlannedFinish = now.Add(time.Duration(c.DurationDays) * 24 * time.Hour)
		if err := s.repo.Update(ctx, tx, c); err != nil {
			return fmt.Errorf("activate promotion contract: %w", err)
		}
		if err := s.emitCampaignActivated(ctx, tx, c); err != nil {
			return err
		}
		if err := s.recordAuditTx(ctx, tx, audit.SystemEntry(
			audit.ActorTypeSystem, "finance.promotion_funding_finalizer",
			audit.ActionPromotionContractActivated, audit.TargetTypePromotionContract, c.ID,
			map[string]any{
				"kind":      string(c.Kind),
				"status":    string(c.Status),
				"seller_id": c.SellerID.String(),
			},
		)); err != nil {
			return fmt.Errorf("audit promotion activation: %w", err)
		}
		s.log.Info("promotion_contract_activated",
			zap.String("contract_id", c.ID.String()),
			zap.String("seller_id", c.SellerID.String()),
			zap.Time("planned_start", c.PlannedStart),
			zap.Time("planned_finish", c.PlannedFinish),
		)
		return nil
	})
}

// ============================================================================
// RECOVERY
// ============================================================================

// ResumePromotionProcess replays one durable pending process. Every step is
// idempotent and executes in the owning domain's local transaction.
func (s *PromotionContractService) ResumePromotionProcess(ctx context.Context, processID uuid.UUID) error {
	proc, err := s.loadPromotionProcess(ctx, processID)
	if err != nil {
		return err
	}
	if proc == nil || proc.Status != promotionProcessPending {
		return nil
	}
	lockOwner, err := s.acquirePromotionContractLock(ctx, proc.ContractID, proc.Kind, 5*time.Second)
	if err != nil {
		return err
	}
	defer s.releasePromotionContractLock(ctx, proc.ContractID, lockOwner)

	// Reload after acquiring the lock: another worker may have completed it.
	proc, err = s.loadPromotionProcess(ctx, processID)
	if err != nil {
		return err
	}
	if proc == nil || proc.Status != promotionProcessPending {
		return nil
	}
	switch proc.Kind {
	case promotionProcessKindApproval:
		if _, err := s.runApprovalProcessLocked(ctx, proc); err != nil {
			s.recordPromotionProcessRetry(ctx, proc.ID, err)
			return err
		}
		return nil
	case promotionProcessKindFinalization:
		if _, err := s.runFinalizationProcessLocked(ctx, proc); err != nil {
			s.recordPromotionProcessRetry(ctx, proc.ID, err)
			return err
		}
		return nil
	case promotionProcessKindFundingSettlement:
		if _, err := s.runSettlementProcessLocked(ctx, proc); err != nil {
			s.recordPromotionProcessRetry(ctx, proc.ID, err)
			return err
		}
		return nil
	default:
		return fmt.Errorf("unknown promotion process kind %q", proc.Kind)
	}
}

// ProcessDuePromotionProcesses processes pending promotion lifecycle intents.
func (s *PromotionContractService) ProcessDuePromotionProcesses(ctx context.Context, limit int) (int, int, error) {
	if limit <= 0 {
		limit = 50
	}
	var ids []uuid.UUID
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id FROM promotion_lifecycle_processes
			WHERE status = $1 AND next_attempt_at <= clock_timestamp()
			ORDER BY next_attempt_at ASC
			LIMIT $2
		`, promotionProcessPending, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	}); err != nil {
		return 0, 0, err
	}
	processed, failed := 0, 0
	for _, id := range ids {
		processed++
		if err := s.ResumePromotionProcess(ctx, id); err != nil {
			if errors.Is(err, ErrPromotionProcessBusy) {
				continue
			}
			failed++
		}
	}
	return processed, failed, nil
}
