package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/promotionlock"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// PromotionFinancePort is the consumer-side contract of Finance/Ledger for
// Promotion lifecycle money commands and read queries. Every command executes
// in Finance's own local transaction; Promotion never opens or shares a
// cross-domain database transaction with ledger state.
type PromotionFinancePort interface {
	EnsurePromotionAllocationAccount(ctx context.Context, contractID, sellerID uuid.UUID) (uuid.UUID, error)
	ApplyPromotionCreditToBudgetLocal(ctx context.Context, contractID, sellerID uuid.UUID, budget int64) (int64, uuid.UUID, error)
	ReversePromotionCreditAllocationLocal(ctx context.Context, contractID, sellerID uuid.UUID, amount int64) error
	PromotionCreditBalance(ctx context.Context, sellerID uuid.UUID) (int64, error)
	PromotionAllocationBalance(ctx context.Context, contractID, sellerID uuid.UUID) (int64, error)
	PromotionAllocationBalanceByAccount(ctx context.Context, accountID uuid.UUID) (int64, error)
	RecordPromotionContractFundingLocal(ctx context.Context, contractID, sellerID uuid.UUID, amount int64) error
	ReversePromotionContractFundingLocal(ctx context.Context, contractID, sellerID uuid.UUID, amount int64) error
	RecordPromotionAllocationReleaseSplitLocal(ctx context.Context, contractID, sellerID uuid.UUID, releaseToCredit, moveToRefundPending int64) error
	RecordPromotionLateCaptureRefundLocal(ctx context.Context, paymentID, contractID, sellerID uuid.UUID, amount int64) error
	RecordBillingPaymentFeeRevenueLocal(ctx context.Context, paymentID, billingID uuid.UUID, serviceFeeAmount int64) error
}

const (
	promotionProcessKindApproval          = "approval"
	promotionProcessKindFinalization      = "finalization"
	promotionProcessKindFundingSettlement = "funding_settlement"

	promotionProcessPending      = "pending"
	promotionProcessCompleted    = "completed"
	promotionProcessCompensating = "compensating"
	promotionProcessFailed       = "failed"
)

var (
	// ErrPromotionProcessBusy means another durable promotion lifecycle process
	// currently holds the per-contract lease.
	ErrPromotionProcessBusy = errors.New("promotion lifecycle process is busy")
)

type promotionProcess struct {
	ID                 uuid.UUID
	ContractID         uuid.UUID
	Kind               string
	IdempotencyKey     string
	RequestFingerprint string
	Payload            []byte
	Status             string
	Attempts           int
	LastError          string
	NextAttemptAt      time.Time
}

type approvalProcessPayload struct {
	ContractID   string `json:"contract_id"`
	SellerID     string `json:"seller_id"`
	BudgetRupiah int64  `json:"budget_rupiah"`
	AdminID      string `json:"admin_id"`
}

type finalizationProcessPayload struct {
	ContractID            string         `json:"contract_id"`
	ContractSellerID      string         `json:"contract_seller_id,omitempty"`
	Reason                string         `json:"reason"`
	SellerID              *string        `json:"seller_id,omitempty"`
	HistoryAction         string         `json:"history_action,omitempty"`
	ActorType             string         `json:"actor_type,omitempty"`
	ActorID               *string        `json:"actor_id,omitempty"`
	AuditActorType        string         `json:"audit_actor_type,omitempty"`
	AuditActorID          *string        `json:"audit_actor_id,omitempty"`
	AuditActorRef         string         `json:"audit_actor_ref,omitempty"`
	AuditAction           string         `json:"audit_action"`
	AuditMetadata         map[string]any `json:"audit_metadata,omitempty"`
	ExtraFundingFailAudit bool           `json:"extra_funding_fail_audit,omitempty"`
	BillingPaidOverride   *bool          `json:"billing_paid_override,omitempty"`
	Committed             bool           `json:"committed,omitempty"`
	SplitCredit           int64          `json:"split_credit,omitempty"`
	SplitRefund           int64          `json:"split_refund,omitempty"`
	BillingID             *string        `json:"billing_id,omitempty"`
	BillingPending        bool           `json:"billing_pending,omitempty"`
	BillingPaid           bool           `json:"billing_paid,omitempty"`
}

type settlementProcessPayload struct {
	BillingID          string  `json:"billing_id"`
	PaymentID          *string `json:"payment_id,omitempty"`
	PaymentMethodCode  *string `json:"payment_method_code,omitempty"`
	ServiceFeeAmount   int64   `json:"service_fee_amount,omitempty"`
	SettledFromPending bool    `json:"settled_from_pending,omitempty"`
	LateCapture        bool    `json:"late_capture,omitempty"`
	CompletedPaid      bool    `json:"completed_paid,omitempty"`
}

type finalizationResult struct {
	Contract        *entity.Contract
	CreditRemaining int64
	DirectRemaining int64
	BillingID       *uuid.UUID
	BillingPending  bool
	BillingPaid     bool
}

type approvalAbortError struct {
	cause error
}

func (e *approvalAbortError) Error() string { return e.cause.Error() }
func (e *approvalAbortError) Unwrap() error { return e.cause }

func processFingerprint(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func scanPromotionProcess(row interface{ Scan(...any) error }) (*promotionProcess, error) {
	var p promotionProcess
	err := row.Scan(
		&p.ID, &p.ContractID, &p.Kind, &p.IdempotencyKey, &p.RequestFingerprint,
		&p.Payload, &p.Status, &p.Attempts, &p.LastError, &p.NextAttemptAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

const promotionProcessColumns = `id, contract_id, kind, idempotency_key, request_fingerprint,
	payload, status, attempts, COALESCE(last_error, ''), next_attempt_at`

func getPromotionProcessByIDTx(ctx context.Context, tx db.Tx, id uuid.UUID) (*promotionProcess, error) {
	p, err := scanPromotionProcess(tx.QueryRow(ctx, `
		SELECT `+promotionProcessColumns+`
		FROM promotion_lifecycle_processes WHERE id = $1
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get promotion process by id: %w", err)
	}
	return p, nil
}

func getPromotionProcessByKeyTx(ctx context.Context, tx db.Tx, key string) (*promotionProcess, error) {
	p, err := scanPromotionProcess(tx.QueryRow(ctx, `
		SELECT `+promotionProcessColumns+`
		FROM promotion_lifecycle_processes WHERE idempotency_key = $1
	`, key))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get promotion process by key: %w", err)
	}
	return p, nil
}

func (s *PromotionContractService) ensurePromotionProcess(
	ctx context.Context,
	contractID uuid.UUID,
	kind string,
	key string,
	fingerprint string,
	payload any,
) (*promotionProcess, bool, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, false, fmt.Errorf("marshal promotion process payload: %w", err)
	}
	var out *promotionProcess
	created := false
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		existing, err := getPromotionProcessByKeyTx(ctx, tx, key)
		if err != nil {
			return err
		}
		if existing != nil {
			if existing.RequestFingerprint != "" && fingerprint != "" &&
				existing.RequestFingerprint != fingerprint && existing.Status == promotionProcessPending {
				return ErrPromotionIdempotencyConflict
			}
			out = existing
			return nil
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO promotion_lifecycle_processes (
				contract_id, kind, idempotency_key, request_fingerprint, payload, status
			) VALUES ($1, $2, $3, $4, $5::jsonb, $6)
			ON CONFLICT (idempotency_key) DO NOTHING
			RETURNING id
		`, contractID, kind, key, fingerprint, string(raw), promotionProcessPending).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			existing, loadErr := getPromotionProcessByKeyTx(ctx, tx, key)
			if loadErr != nil {
				return loadErr
			}
			if existing == nil {
				return fmt.Errorf("promotion process upsert raced without row")
			}
			out = existing
			return nil
		}
		if err != nil {
			return fmt.Errorf("insert promotion process: %w", err)
		}
		created = true
		out, err = getPromotionProcessByIDTx(ctx, tx, id)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return out, created, nil
}

func updatePromotionProcessPayloadTx(ctx context.Context, tx db.Tx, id uuid.UUID, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal promotion process payload: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE promotion_lifecycle_processes
		SET payload = $2::jsonb, updated_at = clock_timestamp()
		WHERE id = $1
	`, id, string(raw)); err != nil {
		return fmt.Errorf("update promotion process payload: %w", err)
	}
	return nil
}

func markPromotionProcessCompletedTx(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `
		UPDATE promotion_lifecycle_processes
		SET status = $2, last_error = NULL, updated_at = clock_timestamp()
		WHERE id = $1 AND status <> $3
	`, id, promotionProcessCompleted, promotionProcessFailed)
	if err != nil {
		return fmt.Errorf("mark promotion process completed: %w", err)
	}
	return nil
}

func markPromotionProcessFailedTx(ctx context.Context, tx db.Tx, id uuid.UUID, cause error) error {
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	_, err := tx.Exec(ctx, `
		UPDATE promotion_lifecycle_processes
		SET status = $2, last_error = $3, updated_at = clock_timestamp()
		WHERE id = $1
	`, id, promotionProcessFailed, msg)
	if err != nil {
		return fmt.Errorf("mark promotion process failed: %w", err)
	}
	return nil
}

func (s *PromotionContractService) markPromotionProcessCompleted(ctx context.Context, id uuid.UUID) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return markPromotionProcessCompletedTx(ctx, tx, id)
	})
}

func (s *PromotionContractService) markPromotionProcessFailed(ctx context.Context, id uuid.UUID, cause error) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		return markPromotionProcessFailedTx(ctx, tx, id, cause)
	})
}

func (s *PromotionContractService) recordPromotionProcessRetry(ctx context.Context, id uuid.UUID, cause error) {
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE promotion_lifecycle_processes
			SET attempts = attempts + 1,
			    last_error = $2,
			    next_attempt_at = clock_timestamp(),
			    updated_at = clock_timestamp()
			WHERE id = $1 AND status = $3
		`, id, msg, promotionProcessPending)
		return err
	}); err != nil && s.log != nil {
		s.log.Warn("record promotion process retry failed", zap.Error(err))
	}
}

// ACQUIRE PROMOTION CONTRACT LEASE
//
// acquirePromotionContractLock serializes multi-step lifecycle processes per
// contract with the durable lease in promotion_contract_locks. It is a
// coordination lock only; each step still commits in its owning domain's
// local transaction.
func (s *PromotionContractService) acquirePromotionContractLock(
	ctx context.Context,
	contractID uuid.UUID,
	kind string,
	wait time.Duration,
) (uuid.UUID, error) {
	owner, err := promotionlock.Acquire(ctx, s.db, contractID, kind, wait)
	if errors.Is(err, promotionlock.ErrBusy) {
		return uuid.Nil, ErrPromotionProcessBusy
	}
	return owner, err
}

func (s *PromotionContractService) releasePromotionContractLock(ctx context.Context, contractID, owner uuid.UUID) {
	promotionlock.Release(ctx, s.db, contractID, owner)
}

// ============================================================================
// APPROVAL PROCESS
// ============================================================================

func (s *PromotionContractService) Approve(
	ctx context.Context,
	adminID uuid.UUID,
	contractID uuid.UUID,
) (*entity.Contract, error) {
	if adminID == uuid.Nil {
		return nil, fmt.Errorf("ApprovePromotion: admin_id required")
	}
	if contractID == uuid.Nil {
		return nil, fmt.Errorf("ApprovePromotion: contract_id required")
	}
	lockOwner, err := s.acquirePromotionContractLock(ctx, contractID, promotionProcessKindApproval, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer s.releasePromotionContractLock(ctx, contractID, lockOwner)

	var pre *entity.Contract
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetForUpdate(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if c.Status != entity.StatusPendingReview {
			return ErrPromotionNotPendingReview
		}
		eligible, err := s.fundingEligible(ctx, tx, c)
		if err != nil {
			return fmt.Errorf("approval eligibility evaluation: %w", err)
		}
		if !eligible {
			return &ErrPromotionApprovalPreconditionFailed{
				Reason: "seller or promoted target/creative is not currently eligible",
			}
		}
		pre = c
		return nil
	}); err != nil {
		return nil, err
	}
	if s.promotionFinance == nil {
		return nil, fmt.Errorf("promotion finance port is not configured")
	}

	payload := approvalProcessPayload{
		ContractID:   pre.ID.String(),
		SellerID:     pre.SellerID.String(),
		BudgetRupiah: pre.BudgetRupiah,
		AdminID:      adminID.String(),
	}
	key := "promotion.approve:" + contractID.String()
	fp := processFingerprint(payload)
	proc, _, err := s.ensurePromotionProcess(
		ctx, contractID, promotionProcessKindApproval, key, fp, payload,
	)
	if err != nil {
		return nil, err
	}
	if proc.Status == promotionProcessCompleted {
		return nil, ErrPromotionNotPendingReview
	}
	if proc.Status != promotionProcessPending {
		return nil, ErrPromotionNotPendingReview
	}
	approved, err := s.runApprovalProcessLocked(ctx, proc)
	if err != nil {
		var abort *approvalAbortError
		if errors.As(err, &abort) {
			_ = s.markPromotionProcessFailed(ctx, proc.ID, abort.cause)
			return nil, abort.cause
		}
		s.recordPromotionProcessRetry(ctx, proc.ID, err)
		return nil, err
	}
	return approved, nil
}

func (s *PromotionContractService) runApprovalProcessLocked(
	ctx context.Context,
	proc *promotionProcess,
) (*entity.Contract, error) {
	var payload approvalProcessPayload
	if err := json.Unmarshal(proc.Payload, &payload); err != nil {
		return nil, fmt.Errorf("decode approval process payload: %w", err)
	}
	sellerID, err := uuid.Parse(payload.SellerID)
	if err != nil {
		return nil, fmt.Errorf("decode approval seller id: %w", err)
	}
	adminID, err := uuid.Parse(payload.AdminID)
	if err != nil {
		return nil, fmt.Errorf("decode approval admin id: %w", err)
	}

	applied, allocationID, err := s.promotionFinance.ApplyPromotionCreditToBudgetLocal(
		ctx, proc.ContractID, sellerID, payload.BudgetRupiah,
	)
	if err != nil {
		return nil, fmt.Errorf("apply promotion credit at approval: %w", err)
	}
	due := payload.BudgetRupiah - applied
	if due < 0 {
		return nil, fmt.Errorf("promotion approval: credit applied (%d) exceeds budget (%d)", applied, payload.BudgetRupiah)
	}
	var fundingBilling *billingentity.BillingTransaction
	if due > 0 {
		if s.billing == nil {
			return nil, ErrPromotionBillingNotConfig
		}
		fundingBilling, err = s.billing.EnsurePromotionFundingBillingLocal(
			ctx, sellerID, proc.ContractID, due,
		)
		if err != nil {
			return nil, fmt.Errorf("create promotion contract funding billing: %w", err)
		}
	}

	var approved *entity.Contract
	var abortErr error
	err = s.db.WithTx(ctx, func(tx db.Tx) error {
		cur, err := getPromotionProcessByIDTx(ctx, tx, proc.ID)
		if err != nil {
			return err
		}
		if cur == nil {
			return fmt.Errorf("promotion approval process disappeared")
		}
		if cur.Status == promotionProcessCompleted {
			c, err := s.repo.GetByID(ctx, tx, proc.ContractID)
			if err != nil {
				return err
			}
			approved = c
			return nil
		}
		c, err := s.repo.GetForUpdate(ctx, tx, proc.ContractID)
		if err != nil {
			return err
		}
		if c.Status != entity.StatusPendingReview {
			if c.Status.IsApproved() && c.CreditAppliedRupiah == applied &&
				c.AmountDueRupiah == due && c.ApprovedBy != nil && *c.ApprovedBy == adminID {
				if err := markPromotionProcessCompletedTx(ctx, tx, proc.ID); err != nil {
					return err
				}
				approved = c
				return nil
			}
			abortErr = &approvalAbortError{cause: ErrPromotionNotPendingReview}
			return abortErr
		}
		eligible, err := s.fundingEligible(ctx, tx, c)
		if err != nil {
			return fmt.Errorf("approval eligibility evaluation: %w", err)
		}
		if !eligible {
			abortErr = &approvalAbortError{cause: &ErrPromotionApprovalPreconditionFailed{
				Reason: "seller or promoted target/creative is not currently eligible",
			}}
			return abortErr
		}

		now, err := s.repo.GetDBTime(ctx, tx)
		if err != nil {
			return fmt.Errorf("read db time: %w", err)
		}
		c.AllocationAccountID = allocationID
		c.CreditAppliedRupiah = applied
		c.AmountDueRupiah = due
		c.ApprovedAt = &now
		c.ApprovedBy = &adminID
		c.ReviewedAt = &now
		c.ApprovalSource = entity.ApprovalSourceAdmin
		c.FundingExpiresAt = now.Add(promotionFundingWindow)
		c.UpdatedAt = now
		if due > 0 {
			c.Status = entity.StatusPrepared
			c.PlannedStart = time.Time{}
			c.PlannedFinish = time.Time{}
		} else {
			c.Status = entity.StatusActive
			c.PlannedStart = now
			c.PlannedFinish = now.Add(time.Duration(c.DurationDays) * 24 * time.Hour)
		}
		if err := s.repo.Approve(ctx, tx, c); err != nil {
			return err
		}
		if err := s.recordReviewDecision(ctx, tx, c, entity.StatusPendingReview,
			"approve", "admin", &adminID, nil); err != nil {
			return err
		}
		requiresPayment := due > 0
		if err := s.emitCampaignEvent(ctx, tx, "promotion.campaign.approved", c, map[string]any{
			"contract_id":        c.ID.String(),
			"seller_id":          c.SellerID.String(),
			"kind":               string(c.Kind),
			"status":             string(c.Status),
			"requires_payment":   requiresPayment,
			"amount_due_rupiah":  due,
			"funding_expires_at": c.FundingExpiresAt.UTC().Format(time.RFC3339),
			"activated":          !requiresPayment,
		}); err != nil {
			return err
		}
		if err := s.recordAuditTx(ctx, tx, audit.AdminEntry(
			adminID,
			audit.ActionPromotionContractApproved,
			audit.TargetTypePromotionContract,
			c.ID,
			map[string]any{
				"kind":                  string(c.Kind),
				"status":                string(c.Status),
				"seller_id":             c.SellerID.String(),
				"budget_rupiah":         c.BudgetRupiah,
				"credit_applied_rupiah": applied,
				"amount_due_rupiah":     due,
				"requires_payment":      requiresPayment,
				"funding_expires_at":    c.FundingExpiresAt.UTC().Format(time.RFC3339),
			},
		)); err != nil {
			return fmt.Errorf("audit promotion approval: %w", err)
		}
		if err := markPromotionProcessCompletedTx(ctx, tx, proc.ID); err != nil {
			return err
		}
		approved = c
		s.log.Info("promotion_campaign_approved",
			zap.String("contract_id", c.ID.String()),
			zap.String("seller_id", c.SellerID.String()),
			zap.String("admin_id", adminID.String()),
			zap.String("status", string(c.Status)),
			zap.Int64("credit_applied_rupiah", applied),
			zap.Int64("amount_due_rupiah", due),
		)
		return nil
	})
	if err != nil {
		if abortErr != nil {
			// Approval aborted before the lifecycle transition committed:
			// compensate any Finance/Billing side effects in their own local
			// commands so no orphan funding allocation remains.
			if applied > 0 && s.promotionFinance != nil {
				_ = s.promotionFinance.ReversePromotionCreditAllocationLocal(ctx, proc.ContractID, sellerID, applied)
			}
			if fundingBilling != nil && s.billing != nil {
				_ = s.billing.DeletePendingPromotionFundingBillingLocal(ctx, fundingBilling.ID)
			}
			return nil, abortErr
		}
		// Commit errors can be ambiguous (e.g. connection lost after COMMIT).
		// Re-read the Promotion-owned process/contract before compensating: if
		// the transition committed, converge on the approved contract and do not
		// reverse a live allocation.
		var committed *entity.Contract
		_ = s.db.WithTx(ctx, func(readTx db.Tx) error {
			p, e := getPromotionProcessByIDTx(ctx, readTx, proc.ID)
			if e != nil || p == nil || p.Status != promotionProcessCompleted {
				return nil
			}
			c, e := s.repo.GetByID(ctx, readTx, proc.ContractID)
			if e == nil && c != nil && c.Status.IsApproved() {
				committed = c
			}
			return nil
		})
		if committed != nil {
			return committed, nil
		}
		// The promotion transition (contract + review history + outbox +
		// mandatory audit) rolled back atomically. Compensate the pre-commit
		// Finance/Billing steps so an audit/outbox failure leaves no funded
		// allocation or phantom obligation behind; the pending process replays
		// all idempotent steps on retry/recovery.
		if applied > 0 && s.promotionFinance != nil {
			_ = s.promotionFinance.ReversePromotionCreditAllocationLocal(ctx, proc.ContractID, sellerID, applied)
		}
		if fundingBilling != nil && s.billing != nil {
			_ = s.billing.DeletePendingPromotionFundingBillingLocal(ctx, fundingBilling.ID)
		}
		return nil, err
	}
	return approved, nil
}

// ============================================================================
// FINALIZATION PROCESS
// ============================================================================

func (s *PromotionContractService) newFinalizationRequestPayload(
	contractID uuid.UUID,
	reason entity.TerminalReason,
	sellerID *uuid.UUID,
	historyAction, actorType string,
	actorID *uuid.UUID,
	auditActorType string,
	auditActorID *uuid.UUID,
	auditActorRef string,
	auditAction string,
	auditMetadata map[string]any,
	extraFundingFailAudit bool,
	billingPaidOverride *bool,
) finalizationProcessPayload {
	p := finalizationProcessPayload{
		ContractID:            contractID.String(),
		Reason:                string(reason),
		HistoryAction:         historyAction,
		ActorType:             actorType,
		AuditActorType:        auditActorType,
		AuditActorRef:         auditActorRef,
		AuditAction:           auditAction,
		AuditMetadata:         auditMetadata,
		ExtraFundingFailAudit: extraFundingFailAudit,
		BillingPaidOverride:   billingPaidOverride,
	}
	if sellerID != nil {
		v := sellerID.String()
		p.SellerID = &v
	}
	if actorID != nil {
		v := actorID.String()
		p.ActorID = &v
	}
	if auditActorID != nil {
		v := auditActorID.String()
		p.AuditActorID = &v
	}
	return p
}

func (s *PromotionContractService) ensureAndRunFinalizationLocked(
	ctx context.Context,
	payload finalizationProcessPayload,
) (*finalizationResult, bool, error) {
	contractID, err := uuid.Parse(payload.ContractID)
	if err != nil {
		return nil, false, fmt.Errorf("decode finalization contract id: %w", err)
	}
	key := "promotion.finalize:" + contractID.String()
	fp := processFingerprint(payload)
	proc, created, err := s.ensurePromotionProcess(
		ctx, contractID, promotionProcessKindFinalization, key, fp, payload,
	)
	if err != nil {
		return nil, false, err
	}
	if proc.Status == promotionProcessCompleted {
		return nil, false, ErrPromotionAlreadyFinalized
	}
	if proc.Status == promotionProcessFailed {
		return nil, false, ErrPromotionAlreadyFinalized
	}
	res, err := s.runFinalizationProcessLocked(ctx, proc)
	if err != nil {
		s.recordPromotionProcessRetry(ctx, proc.ID, err)
		return nil, created, err
	}
	return res, created, nil
}

func (s *PromotionContractService) runPublicFinalization(
	ctx context.Context,
	payload finalizationProcessPayload,
) error {
	contractID, err := uuid.Parse(payload.ContractID)
	if err != nil {
		return fmt.Errorf("decode finalization contract id: %w", err)
	}
	lockOwner, err := s.acquirePromotionContractLock(ctx, contractID, promotionProcessKindFinalization, 5*time.Second)
	if err != nil {
		return err
	}
	defer s.releasePromotionContractLock(ctx, contractID, lockOwner)

	// Preflight validation before creating a durable process.
	var existingProcess *promotionProcess
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		c, err := s.repo.GetByID(ctx, tx, contractID)
		if err != nil {
			return err
		}
		if payload.SellerID != nil {
			sid, err := uuid.Parse(*payload.SellerID)
			if err != nil {
				return fmt.Errorf("decode seller id: %w", err)
			}
			if c.SellerID != sid {
				return ErrPromotionContractNotOwned
			}
		}
		reason := entity.TerminalReason(payload.Reason)
		if !reason.IsValid() {
			return fmt.Errorf("promotion finalization: invalid terminal reason %q", reason)
		}
		if c.Status.IsFinalized() || c.Status == entity.StatusFinalizing {
			proc, err := getPromotionProcessByKeyTx(ctx, tx, "promotion.finalize:"+contractID.String())
			if err != nil {
				return err
			}
			if proc != nil && proc.Status == promotionProcessPending {
				existingProcess = proc
				return nil
			}
			return ErrPromotionAlreadyFinalized
		}
		if !reason.IsValidForStatus(c.Status) {
			return fmt.Errorf("promotion finalization: reason %q is not valid for status %q", reason, c.Status)
		}
		return nil
	}); err != nil {
		return err
	}
	if existingProcess != nil {
		if _, err := s.runFinalizationProcessLocked(ctx, existingProcess); err != nil {
			s.recordPromotionProcessRetry(ctx, existingProcess.ID, err)
			return err
		}
		return nil
	}
	_, _, err = s.ensureAndRunFinalizationLocked(ctx, payload)
	return err
}

func (s *PromotionContractService) Finalize(ctx context.Context, input FinalizePromotionInput) error {
	if input.SellerID == uuid.Nil || input.ContractID == uuid.Nil {
		return fmt.Errorf("FinalizePromotion: seller_id and contract_id required")
	}
	payload := s.newFinalizationRequestPayload(
		input.ContractID, entity.TerminalSellerStopped, &input.SellerID,
		"withdraw", "seller", &input.SellerID,
		string(audit.ActorTypeUser), &input.SellerID, "", audit.ActionPromotionContractFinalized,
		map[string]any{"terminal_reason": entity.TerminalSellerStopped.String()},
		false, nil,
	)
	return s.runPublicFinalization(ctx, payload)
}

func (s *PromotionContractService) FinalizeBySystem(ctx context.Context, contractID uuid.UUID, reason entity.TerminalReason) error {
	if contractID == uuid.Nil {
		return fmt.Errorf("FinalizeBySystem: contract_id required")
	}
	payload := s.newFinalizationRequestPayload(
		contractID, reason, nil,
		"", "", nil,
		string(audit.ActorTypeSystem), nil, "worker.promotion_finalizer",
		audit.ActionPromotionContractFinalized,
		map[string]any{"terminal_reason": reason.String()},
		false, nil,
	)
	return s.runPublicFinalization(ctx, payload)
}

func (s *PromotionContractService) StopByAdmin(ctx context.Context, input AdminStopInput) error {
	if input.ContractID == uuid.Nil {
		return fmt.Errorf("StopByAdmin: contract_id required")
	}
	action := ""
	actorType := "system"
	var actorID *uuid.UUID
	auditType := string(audit.ActorTypeSystem)
	auditRef := "promotion.admin_stop"
	var auditID *uuid.UUID
	auditAction := audit.ActionPromotionContractAdminStopped
	meta := map[string]any{"terminal_reason": entity.TerminalAdminStopped.String()}
	if input.AdminID != uuid.Nil {
		action = "admin_stop"
		actorType = "admin"
		actorID = &input.AdminID
		auditType = string(audit.ActorTypeAdmin)
		auditRef = ""
		auditID = &input.AdminID
	}
	payload := s.newFinalizationRequestPayload(
		input.ContractID, entity.TerminalAdminStopped, nil,
		action, actorType, actorID,
		auditType, auditID, auditRef, auditAction, meta,
		false, nil,
	)
	return s.runPublicFinalization(ctx, payload)
}

func (s *PromotionContractService) runFinalizationProcessLocked(
	ctx context.Context,
	proc *promotionProcess,
) (*finalizationResult, error) {
	var payload finalizationProcessPayload
	if err := json.Unmarshal(proc.Payload, &payload); err != nil {
		return nil, fmt.Errorf("decode finalization process payload: %w", err)
	}
	contractID, err := uuid.Parse(payload.ContractID)
	if err != nil {
		return nil, fmt.Errorf("decode finalization contract id: %w", err)
	}

	if !payload.Committed {
		var abortErr error
		err = s.db.WithTx(ctx, func(tx db.Tx) error {
			cur, err := getPromotionProcessByIDTx(ctx, tx, proc.ID)
			if err != nil {
				return err
			}
			if cur == nil {
				return fmt.Errorf("promotion finalization process disappeared")
			}
			if cur.Status == promotionProcessCompleted {
				return nil
			}
			c, err := s.repo.GetForUpdate(ctx, tx, contractID)
			if err != nil {
				return err
			}
			if payload.SellerID != nil {
				sid, err := uuid.Parse(*payload.SellerID)
				if err != nil {
					return fmt.Errorf("decode seller id: %w", err)
				}
				if c.SellerID != sid {
					abortErr = ErrPromotionContractNotOwned
					return abortErr
				}
			}
			if c.Status.IsFinalized() || c.Status == entity.StatusFinalizing {
				abortErr = ErrPromotionAlreadyFinalized
				return abortErr
			}
			if err := s.ensureNoPendingQualificationChargesTx(ctx, tx, contractID); err != nil {
				return err
			}
			reason := entity.TerminalReason(payload.Reason)
			if !reason.IsValid() {
				return fmt.Errorf("promotion finalization: invalid terminal reason %q", reason)
			}
			if !reason.IsValidForStatus(c.Status) {
				return fmt.Errorf("promotion finalization: reason %q is not valid for status %q", reason, c.Status)
			}

			var billing *billingentity.BillingTransaction
			if c.AmountDueRupiah > 0 {
				if s.billing == nil {
					return ErrPromotionBillingNotConfig
				}
				billing, err = s.billing.PromotionFundingBillingLocal(ctx, c.ID)
				if err != nil {
					return fmt.Errorf("read promotion funding billing: %w", err)
				}
			}
			billingPaid := billing != nil && billing.Status == billingentity.StatusPaid
			if payload.BillingPaidOverride != nil {
				billingPaid = *payload.BillingPaidOverride
			}
			if s.promotionFinance == nil {
				return fmt.Errorf("promotion finance port is not configured")
			}
			allocationBalance, err := s.promotionFinance.PromotionAllocationBalance(ctx, c.ID, c.SellerID)
			if err != nil {
				return fmt.Errorf("read promotion allocation balance: %w", err)
			}

			if err := s.delivery.InvalidateIssuedForContract(ctx, tx, c.ID); err != nil {
				return fmt.Errorf("invalidate outstanding delivery tickets: %w", err)
			}
			now, err := s.repo.GetDBTime(ctx, tx)
			if err != nil {
				return fmt.Errorf("read db time: %w", err)
			}

			directFunded := int64(0)
			if billingPaid {
				switch {
				case c.Status == entity.StatusActive || c.Status == entity.StatusPaused:
					directFunded = c.AmountDueRupiah
				case c.Status == entity.StatusPrepared && allocationBalance == c.BudgetRupiah:
					directFunded = c.AmountDueRupiah
				case c.Status == entity.StatusPrepared && allocationBalance == c.CreditAppliedRupiah:
					directFunded = 0
				default:
					return fmt.Errorf("promotion finalization: cannot infer direct funding for status=%s allocation=%d", c.Status, allocationBalance)
				}
			}
			totalFunded := c.CreditAppliedRupiah + directFunded
			spent := totalFunded - allocationBalance
			if spent < 0 {
				return fmt.Errorf("promotion finalization: negative spent (%d funded, %d remaining)", totalFunded, allocationBalance)
			}
			creditConsumed := spent
			if creditConsumed > c.CreditAppliedRupiah {
				creditConsumed = c.CreditAppliedRupiah
			}
			creditRemaining := c.CreditAppliedRupiah - creditConsumed
			directConsumed := spent - creditConsumed
			directRemaining := directFunded - directConsumed
			if directRemaining < 0 {
				return fmt.Errorf("promotion finalization: direct remainder negative (funded=%d consumed=%d)", directFunded, directConsumed)
			}
			if creditRemaining+directRemaining != allocationBalance {
				return fmt.Errorf("promotion finalization split mismatch: credit=%d refund=%d allocation=%d",
					creditRemaining, directRemaining, allocationBalance)
			}

			fromStatus := c.Status
			c.Status = entity.StatusFinalized
			c.FinalizedAt = &now
			c.TerminalReason = reason
			if err := s.repo.Update(ctx, tx, c); err != nil {
				return err
			}
			var finalEvent string
			switch reason {
			case entity.TerminalPaymentExpired:
				finalEvent = "promotion.campaign.funding_expired"
			case entity.TerminalScheduleCompleted:
				finalEvent = "promotion.campaign.completed"
			case entity.TerminalAdminStopped:
				finalEvent = "promotion.campaign.admin_stopped"
			}
			if finalEvent != "" {
				if err := s.emitCampaignEvent(ctx, tx, finalEvent, c, map[string]any{
					"contract_id":     c.ID.String(),
					"seller_id":       c.SellerID.String(),
					"kind":            string(c.Kind),
					"status":          string(c.Status),
					"terminal_reason": reason.String(),
				}); err != nil {
					return err
				}
			}
			if payload.HistoryAction != "" {
				if err := s.recordReviewDecision(ctx, tx, c, fromStatus,
					payload.HistoryAction, payload.ActorType, parseOptionalUUID(payload.ActorID), nil); err != nil {
					return err
				}
			}
			auditEntry, err := buildFinalizationAuditEntry(payload, c, reason)
			if err != nil {
				return err
			}
			if err := s.recordAuditTx(ctx, tx, auditEntry); err != nil {
				return fmt.Errorf("audit promotion finalization: %w", err)
			}
			if payload.ExtraFundingFailAudit {
				if err := s.recordAuditTx(ctx, tx, audit.SystemEntry(
					audit.ActorTypeSystem, "finance.promotion_funding_finalizer",
					audit.ActionPromotionContractFundingFailed, audit.TargetTypePromotionContract, c.ID,
					map[string]any{
						"kind":             string(c.Kind),
						"status":           string(c.Status),
						"terminal_reason":  reason.String(),
						"refund_liability": directRemaining > 0 || !billingPaid,
					},
				)); err != nil {
					return fmt.Errorf("audit promotion funding failure: %w", err)
				}
			}
			payload.Committed = true
			payload.ContractSellerID = c.SellerID.String()
			payload.SplitCredit = creditRemaining
			payload.SplitRefund = directRemaining
			payload.BillingPending = billing != nil && billing.Status == billingentity.StatusPending
			payload.BillingPaid = billingPaid
			if billing != nil {
				bid := billing.ID.String()
				payload.BillingID = &bid
			}
			if err := updatePromotionProcessPayloadTx(ctx, tx, proc.ID, payload); err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			var abort *approvalAbortError
			if errors.As(err, &abort) {
				return nil, abort.cause
			}
			if abortErr != nil {
				return nil, abortErr
			}
			// Persist the committed split only if the transaction committed.
			if cur, loadErr := s.loadPromotionProcess(ctx, proc.ID); loadErr == nil && cur != nil {
				proc = cur
				if err := json.Unmarshal(proc.Payload, &payload); err != nil {
					return nil, fmt.Errorf("decode committed finalization payload: %w", err)
				}
			}
			return nil, err
		}
	}

	if !payload.Committed {
		return nil, fmt.Errorf("promotion finalization did not commit")
	}
	// Post-commit local domain commands (each in its own transaction and
	// idempotent). The process stays pending until all complete.
	sellerID, err := uuid.Parse(payload.ContractSellerID)
	if err != nil {
		return nil, fmt.Errorf("decode finalization seller id: %w", err)
	}
	if payload.SplitCredit > 0 || payload.SplitRefund > 0 {
		if err := s.promotionFinance.RecordPromotionAllocationReleaseSplitLocal(
			ctx, contractID, sellerID, payload.SplitCredit, payload.SplitRefund,
		); err != nil {
			return nil, fmt.Errorf("release remaining allocation: %w", err)
		}
	}
	if payload.BillingID != nil && payload.BillingPending && !payload.BillingPaid {
		billingID, err := uuid.Parse(*payload.BillingID)
		if err != nil {
			return nil, fmt.Errorf("decode finalization billing id: %w", err)
		}
		if s.billing == nil {
			return nil, ErrPromotionBillingNotConfig
		}
		if err := s.billing.MarkPromotionFundingBillingFailedLocal(ctx, billingID); err != nil {
			return nil, fmt.Errorf("close promotion funding billing: %w", err)
		}
	}
	if err := s.markPromotionProcessCompleted(ctx, proc.ID); err != nil {
		return nil, err
	}
	var c *entity.Contract
	if err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		c, err = s.repo.GetByID(ctx, tx, contractID)
		return err
	}); err != nil {
		return nil, err
	}
	var billingID *uuid.UUID
	if payload.BillingID != nil {
		if parsed, err := uuid.Parse(*payload.BillingID); err == nil {
			billingID = &parsed
		}
	}
	return &finalizationResult{
		Contract:        c,
		CreditRemaining: payload.SplitCredit,
		DirectRemaining: payload.SplitRefund,
		BillingID:       billingID,
		BillingPending:  payload.BillingPending,
		BillingPaid:     payload.BillingPaid,
	}, nil
}

func parseOptionalUUID(raw *string) *uuid.UUID {
	if raw == nil || *raw == "" {
		return nil
	}
	v, err := uuid.Parse(*raw)
	if err != nil {
		return nil
	}
	return &v
}

func buildFinalizationAuditEntry(
	payload finalizationProcessPayload,
	c *entity.Contract,
	reason entity.TerminalReason,
) (audit.Entry, error) {
	meta := map[string]any{"terminal_reason": reason.String()}
	for k, v := range payload.AuditMetadata {
		meta[k] = v
	}
	action := payload.AuditAction
	if action == "" {
		action = audit.ActionPromotionContractFinalized
	}
	switch audit.ActorType(payload.AuditActorType) {
	case audit.ActorTypeAdmin:
		id := parseOptionalUUID(payload.AuditActorID)
		if id == nil {
			return audit.Entry{}, fmt.Errorf("admin finalization audit requires actor id")
		}
		return audit.AdminEntry(*id, action, audit.TargetTypePromotionContract, c.ID, meta), nil
	case audit.ActorTypeUser:
		id := parseOptionalUUID(payload.AuditActorID)
		if id == nil {
			return audit.Entry{}, fmt.Errorf("user finalization audit requires actor id")
		}
		return audit.UserEntry(*id, action, audit.TargetTypePromotionContract, c.ID, meta), nil
	default:
		return audit.SystemEntry(
			audit.ActorTypeSystem, payload.AuditActorRef, action,
			audit.TargetTypePromotionContract, c.ID, meta,
		), nil
	}
}

func (s *PromotionContractService) loadPromotionProcess(ctx context.Context, id uuid.UUID) (*promotionProcess, error) {
	var out *promotionProcess
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = getPromotionProcessByIDTx(ctx, tx, id)
		return err
	})
	return out, err
}

func (s *PromotionContractService) loadPromotionProcessByKey(ctx context.Context, key string) (*promotionProcess, error) {
	var out *promotionProcess
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		out, err = getPromotionProcessByKeyTx(ctx, tx, key)
		return err
	})
	return out, err
}
