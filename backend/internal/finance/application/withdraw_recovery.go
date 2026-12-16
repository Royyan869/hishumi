// Operator recovery paths for withdrawals whose automated lifecycle has come
// to a halt without reaching a terminal state:
//
//   - SUBMISSION_UNCERTAIN (gap G4/G5): a payout submission whose external
//     outcome could not be determined. It is intentionally excluded from both
//     automatic submission and automatic retry, and no refund is posted, so it
//     can only move with an authoritative provider callback or an explicit,
//     audited operator action.
//   - FAILED_RETRYABLE at the retry ceiling: after MaxRetries the worker stops
//     retrying but the row is still non-terminal and the funds remain committed
//     in WITHDRAWAL_COMMITTED — a dead-end with no automatic exit.
//
// These methods provide the EXPLICIT operator path. They are deliberately
// conservative and money-safe:
//
//   - refund          : restores the committed reservation to the seller's
//     payable account (canonical RecordWithdrawalRestore, idempotent key
//     "withdrawal_restore_<id>") and marks the row FAILED. It is only permitted
//     for a FAILED_RETRYABLE payout, which by definition is a definitive
//     gateway rejection with no payout at the provider. A SUBMISSION_UNCERTAIN
//     payout MUST be resolved with provider verification instead; a blind refund
//     could pay the seller twice.
//   - retry           : requeues a FAILED_RETRYABLE row for submission. This is
//     safe only because FAILED_RETRYABLE is by definition a definitive gateway
//     rejection (no payout exists), so resubmitting cannot double-pay.
//   - attach_reference: records a provider reference_no the operator found in
//     the provider dashboard on a SUBMISSION_UNCERTAIN row, without changing
//     status or posting ledger entries, so reconciliation/webhook can resolve
//     it.
//
// Provider-verified resolution of a SUBMISSION_UNCERTAIN payout lives in the
// worker reconciliation service (ResolveUncertainSubmission): it queries the
// provider through the trusted status path and applies the matching canonical
// transition. No automatic retry or refund is introduced for
// SUBMISSION_UNCERTAIN.
package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/pkg/db"
)

// WithdrawalRecoveryAction is an explicit operator recovery operation.
type WithdrawalRecoveryAction string

const (
	// RecoveryActionRefund restores the committed reservation to the seller and
	// marks the withdrawal FAILED.
	RecoveryActionRefund WithdrawalRecoveryAction = "refund"
	// RecoveryActionRetry requeues a FAILED_RETRYABLE withdrawal for submission.
	RecoveryActionRetry WithdrawalRecoveryAction = "retry"
	// RecoveryActionAttachReference records a provider reference_no on an
	// ambiguous (SUBMISSION_UNCERTAIN) withdrawal without changing status.
	RecoveryActionAttachReference WithdrawalRecoveryAction = "attach_reference"
)

const (
	recoveryMaxReasonLen = 500
	recoveryMaxRefNoLen  = 100
)

var (
	// ErrRecoveryInvalidAction is returned for an unknown recovery action.
	ErrRecoveryInvalidAction = errors.New("withdraw: invalid recovery action")
	// ErrRecoveryReasonRequired is returned when no operator reason is given.
	ErrRecoveryReasonRequired = errors.New("withdraw: recovery reason is required")
	// ErrRecoveryProviderReferenceRequired is returned when attach_reference is
	// requested without a provider reference_no.
	ErrRecoveryProviderReferenceRequired = errors.New("withdraw: provider reference_no is required")
	// ErrRecoveryNotAllowed is returned when the action is not valid for the
	// withdrawal's current status.
	ErrRecoveryNotAllowed = errors.New("withdraw: recovery action not allowed for current status")
)

// RecoverWithdrawalInput is an explicit operator recovery command.
type RecoverWithdrawalInput struct {
	WithdrawalID uuid.UUID
	Action       WithdrawalRecoveryAction
	// Reason is a mandatory human explanation captured in the audit trail.
	Reason string
	// ProviderReferenceNo is required for attach_reference.
	ProviderReferenceNo string
}

// RecoverWithdrawalResult reports what the recovery action changed.
type RecoverWithdrawalResult struct {
	WithdrawalID uuid.UUID                   `json:"withdrawal_id"`
	Action       WithdrawalRecoveryAction    `json:"action"`
	FromStatus   repository.WithdrawalStatus `json:"from_status"`
	ToStatus     repository.WithdrawalStatus `json:"to_status"`
	LedgerPosted bool                        `json:"ledger_posted"`
}

// RecoverWithdrawal applies an explicit operator recovery action to a
// non-terminal withdrawal that the automated lifecycle can no longer advance.
//
// The whole operation runs in a single transaction with the row locked FOR
// UPDATE, so the status guard and the ledger movement (when any) are atomic and
// concurrent operators cannot double-apply. The action is audit logged in the
// same transaction.
func (s *WithdrawService) RecoverWithdrawal(
	ctx context.Context,
	callerID uuid.UUID,
	input RecoverWithdrawalInput,
) (*RecoverWithdrawalResult, error) {
	if err := auth.ValidateCaller(callerID); err != nil {
		return nil, err
	}

	if !auth.IsSystemCaller(callerID) {
		if !capability.HasCapability(ctx, capability.CapFinanceWithdrawReview.String()) {
			return nil, fmt.Errorf("forbidden: missing capability %s", capability.CapFinanceWithdrawReview.String())
		}
	}

	if s.canonicalAuthority == nil {
		return nil, ErrCanonicalAuthorityNotConfigured
	}

	switch input.Action {
	case RecoveryActionRefund, RecoveryActionRetry, RecoveryActionAttachReference:
	default:
		return nil, ErrRecoveryInvalidAction
	}

	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, ErrRecoveryReasonRequired
	}
	if len(reason) > recoveryMaxReasonLen {
		return nil, fmt.Errorf("%w: reason exceeds %d characters", ErrRecoveryReasonRequired, recoveryMaxReasonLen)
	}

	refNo := strings.TrimSpace(input.ProviderReferenceNo)
	if len(refNo) > recoveryMaxRefNoLen {
		return nil, fmt.Errorf("%w: provider reference_no exceeds %d characters", ErrRecoveryProviderReferenceRequired, recoveryMaxRefNoLen)
	}

	result := &RecoverWithdrawalResult{WithdrawalID: input.WithdrawalID, Action: input.Action}

	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		w, err := s.withdrawRepo.LockForUpdate(ctx, tx, input.WithdrawalID)
		if err != nil {
			return err
		}
		result.FromStatus = w.Status

		switch input.Action {
		case RecoveryActionRefund:
			// A blind refund is only safe for a FAILED_RETRYABLE payout (a
			// definitive gateway rejection: no payout exists at the provider).
			// An ambiguous SUBMISSION_UNCERTAIN payout must be resolved with
			// provider verification, never a declaration.
			if w.Status == repository.WithdrawalStatusSubmissionUncertain {
				return fmt.Errorf("%w: ambiguous submissions must be resolved via provider verification (verify_provider), not a blind refund", ErrRecoveryNotAllowed)
			}
			if w.Status != repository.WithdrawalStatusFailedRetryable {
				return fmt.Errorf("%w: only FAILED_RETRYABLE can be refunded", ErrRecoveryNotAllowed)
			}

			// Canonical reversal: WITHDRAWAL_COMMITTED -> SELLER_PAYABLE.
			// Idempotent key "withdrawal_restore_<id>".
			if err := s.canonicalAuthority.RecordWithdrawalRestore(
				ctx, tx, w.SellerID, w.Amount, w.FeeAmount, input.WithdrawalID,
			); err != nil {
				return fmt.Errorf("restore funds (recovery refund): %w", err)
			}
			rows, err := s.withdrawRepo.UpdateStatusWithCheck(
				ctx, tx, input.WithdrawalID,
				w.Status,
				repository.WithdrawalStatusFailed,
			)
			if err != nil {
				return fmt.Errorf("update status: %w", err)
			}
			if rows == 0 {
				return fmt.Errorf("withdraw: recovery refund status transition failed, likely concurrent modification")
			}
			result.ToStatus = repository.WithdrawalStatusFailed
			result.LedgerPosted = true

		case RecoveryActionRetry:
			if w.Status != repository.WithdrawalStatusFailedRetryable {
				return fmt.Errorf("%w: only FAILED_RETRYABLE can be requeued", ErrRecoveryNotAllowed)
			}
			// Fresh retry budget so the worker does not immediately dead-end
			// again at the retry ceiling.
			if err := s.withdrawRepo.ResetRetryCount(ctx, tx, input.WithdrawalID); err != nil {
				return fmt.Errorf("reset retry count: %w", err)
			}
			rows, err := s.withdrawRepo.UpdateStatusWithCheck(
				ctx, tx, input.WithdrawalID,
				repository.WithdrawalStatusFailedRetryable,
				repository.WithdrawalStatusProcessing,
			)
			if err != nil {
				return fmt.Errorf("update status: %w", err)
			}
			if rows == 0 {
				return fmt.Errorf("withdraw: recovery retry status transition failed, likely concurrent modification")
			}
			result.ToStatus = repository.WithdrawalStatusProcessing

		case RecoveryActionAttachReference:
			if w.Status != repository.WithdrawalStatusSubmissionUncertain {
				return fmt.Errorf("%w: only SUBMISSION_UNCERTAIN can receive a provider reference", ErrRecoveryNotAllowed)
			}
			if refNo == "" {
				return ErrRecoveryProviderReferenceRequired
			}
			rows, err := s.withdrawRepo.AttachProviderReference(
				ctx, tx, input.WithdrawalID, refNo, "",
			)
			if err != nil {
				return fmt.Errorf("attach provider reference: %w", err)
			}
			if rows == 0 {
				return fmt.Errorf("withdraw: attach provider reference affected no rows")
			}
			result.ToStatus = repository.WithdrawalStatusSubmissionUncertain
		}

		if err := s.adminAuditLogger.LogTx(ctx, tx, callerID,
			audit.ActionWithdrawRecovered,
			audit.TargetTypeWithdrawal,
			input.WithdrawalID,
			map[string]interface{}{
				"action":                string(input.Action),
				"reason":                reason,
				"from_status":           string(result.FromStatus),
				"to_status":             string(result.ToStatus),
				"ledger_posted":         result.LedgerPosted,
				"provider_reference_no": refNo,
				"seller_id":             w.SellerID.String(),
				"amount":                w.Amount,
			},
		); err != nil {
			return fmt.Errorf("audit log failed: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}
