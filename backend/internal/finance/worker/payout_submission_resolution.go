package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	midtransPayout "github.com/hishumi/backend/pkg/midtrans"
)

// Operator recovery for SUBMISSION_UNCERTAIN must not rely on an operator's
// declaration that "the provider has no payout". Instead the provider is
// queried through the SAME trusted status path the reconciliation worker uses
// (Midtrans Iris GET /payouts/{reference_no}); the observed status is then
// applied through the SAME canonical transition path the webhook uses
// (WebhookHandler.HandleCallback). This keeps a single source of truth for
// status and ledger effects and never creates a payout.
//
// Policy:
//   - provider says failed/rejected   → canonical failure transition (funds are
//     returned to the seller; the row becomes FAILED_FINAL).
//   - provider says completed         → canonical success transition (SETTLED,
//     settlement ledger posted).
//   - provider says queued/approved/processed → canonical non-terminal
//     transition (AWAITING_APPROVAL / SUBMITTED / SETTLING).
//   - provider returns an unrecognized/empty status, the query fails, or there
//     is no provider reference → NO transition; the row stays non-final.
type SubmissionResolution string

const (
	// SubmissionResolutionFailed means the provider definitively reported
	// failure/rejection and the canonical refund transition was applied.
	SubmissionResolutionFailed SubmissionResolution = "failed"
	// SubmissionResolutionActive means the provider reports the payout is still
	// in flight or awaiting approval and the canonical transition advanced it.
	SubmissionResolutionActive SubmissionResolution = "active"
	// SubmissionResolutionSettled means the provider reports the payout
	// completed and the canonical settlement transition was applied.
	SubmissionResolutionSettled SubmissionResolution = "settled"
	// SubmissionResolutionUnknown means the provider returned an unrecognized or
	// empty status; no transition was applied.
	SubmissionResolutionUnknown SubmissionResolution = "unknown"
)

// ErrSubmissionResolutionMissingReference is returned when a provider-verified
// resolution is requested for a payout that carries no provider reference_no.
// Such a payout cannot be queried and must remain non-final until a reference
// is attached.
var ErrSubmissionResolutionMissingReference = errors.New("withdrawal has no provider reference_no; cannot verify at the provider")

// SubmissionResolutionResult is the outcome of a provider-verified resolution.
type SubmissionResolutionResult struct {
	Resolution     SubmissionResolution
	ProviderStatus string
	LocalStatus    repository.WithdrawalStatus
	Message        string
}

// ResolveUncertainSubmission queries the provider for the definitive status of
// a SUBMISSION_UNCERTAIN payout and applies the matching canonical transition.
//
// SAFETY:
//   - Observe-only: never calls CreatePayout/SubmitPayout.
//   - The provider query happens OUTSIDE any DB transaction; the canonical
//     transition happens INSIDE one transaction via the shared WebhookHandler,
//     so status + ledger effects stay atomic and idempotent.
//   - Unknown/empty provider status, a query error, or a missing reference
//     yield NO transition — the withdrawal keeps its non-final state.
func (r *PayoutReconciliationService) ResolveUncertainSubmission(
	ctx context.Context,
	withdrawal *repository.Withdrawal,
) (*SubmissionResolutionResult, error) {
	if withdrawal == nil {
		return nil, fmt.Errorf("resolve submission: withdrawal is required")
	}
	if withdrawal.Status != repository.WithdrawalStatusSubmissionUncertain {
		return nil, fmt.Errorf(
			"resolve submission: withdrawal %s is not SUBMISSION_UNCERTAIN (status=%s)",
			withdrawal.ID, withdrawal.Status,
		)
	}
	if strings.TrimSpace(withdrawal.GatewayReferenceNo) == "" {
		return nil, ErrSubmissionResolutionMissingReference
	}

	// Step 1: query the provider (outside any transaction).
	status, err := r.QueryGatewayStatus(ctx, withdrawal.GatewayReferenceNo)
	if err != nil {
		return nil, fmt.Errorf("query provider status: %w", err)
	}

	canonical := midtransPayout.CanonicalPayoutStatus(status.Status)
	callback := MapGatewayStatusToCallback(
		withdrawal.ExternalReferenceID,
		withdrawal.GatewayReferenceNo,
		status.Status,
		providerStatusMessage(status),
	)

	// Step 2: an unrecognized/empty status is not proof of anything — leave the
	// payout non-final and surface it for manual review.
	if callback.Status == WebhookStatusUnknown {
		return &SubmissionResolutionResult{
			Resolution:     SubmissionResolutionUnknown,
			ProviderStatus: string(canonical),
			LocalStatus:    withdrawal.Status,
			Message:        "provider returned an unrecognized or empty status; no transition applied",
		}, nil
	}

	// Step 3: apply the canonical transition (same path as webhook/reconciliation).
	if err := r.db.WithTx(ctx, func(tx db.Tx) error {
		return r.webhookHandler.HandleCallback(ctx, tx, callback)
	}); err != nil && !errors.Is(err, ErrDuplicateCallback) {
		return nil, fmt.Errorf("apply canonical transition: %w", err)
	}

	// Step 4: report the authoritative local status after the transition.
	local, err := r.reloadWithdrawalStatus(ctx, withdrawal.ID)
	if err != nil {
		return nil, err
	}

	res := &SubmissionResolutionResult{
		ProviderStatus: string(canonical),
		LocalStatus:    local,
	}
	switch {
	case canonical.IsFailure():
		res.Resolution = SubmissionResolutionFailed
	case canonical.IsSuccess():
		res.Resolution = SubmissionResolutionSettled
	case canonical.IsPending():
		res.Resolution = SubmissionResolutionActive
	default:
		res.Resolution = SubmissionResolutionUnknown
	}
	return res, nil
}

// reloadWithdrawalStatus re-reads the withdrawal status after a transition so
// the caller reports the authoritative persisted state.
func (r *PayoutReconciliationService) reloadWithdrawalStatus(
	ctx context.Context,
	id uuid.UUID,
) (repository.WithdrawalStatus, error) {
	var w *repository.Withdrawal
	if err := r.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		w, e = r.withdrawRepo.GetByID(ctx, tx, id)
		return e
	}); err != nil {
		return "", fmt.Errorf("reload withdrawal: %w", err)
	}
	if w == nil {
		return "", fmt.Errorf("reload withdrawal: %s not found", id)
	}
	return w.Status, nil
}

// providerStatusMessage digests a PayoutStatusCheck's structured error details
// into a single human-readable message.
func providerStatusMessage(status *PayoutStatusCheck) string {
	if status == nil {
		return ""
	}
	message := status.ErrorMessage
	if status.ErrorCode != "" {
		if message == "" {
			message = "error_code=" + status.ErrorCode
		} else {
			message = "error_code=" + status.ErrorCode + ": " + message
		}
	}
	return message
}
