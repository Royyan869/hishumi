package application

import (
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/governance/verification/entity"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// VerificationService handles global user KYC lifecycle operations.
//
// Canonical statuses (8) live in entity.Status with the transition map
// defined next to it. `approved`
// opens payout authority; suspended / under_investigation / revoked are
// admin-initiated downgrades that close the gate without mutating balance,
// history, or active obligations (see Revocable Trust Model).
//
// Invariants:
//   - UNIQUE(user_id) enforced at DB level
//   - `approved` is NOT terminal; downgrade transitions are part of the machine
//   - Payout authority predicate (HasPayoutAuthority / IsUserVerified) is the
//     single source of truth consulted by WithdrawService
//   - Every admin transition (approve / reject / request_resubmission) writes
//     an audit_records row and emits the KYC outbox event (wire name deferred to protected notification owner)
//     atomically inside the same transaction.
//   - The canonical legal name lives on user_verifications.full_name and is
//     frozen after approval.
//
// Bank-account review is deliberately NOT part of this service: bank_accounts
// owns its own pending_review -> approved/rejected lifecycle.
type VerificationService struct {
	db          Transactor
	repo        *repository.UserVerificationRepository
	auditLogger audit.Port
	outboxRepo  *outboxrepo.OutboxRepository
	authorizer  CapabilityAuthorizer

	// Optional — wired via SetApprovalGuards after construction. Approval is
	// fail-closed when either guard is nil: a production approval can never
	// bypass NIK uniqueness or evidence validation.
	evidenceChecker KYCEvidenceChecker
	nikApproval     NIKApprovalGuard
}

// SetApprovalGuards wires the evidence and NIK uniqueness gates used by
// ApproveVerification. Both are required in production; approval fails closed
// when either is missing.
func (s *VerificationService) SetApprovalGuards(evidence KYCEvidenceChecker, nik NIKApprovalGuard) {
	s.evidenceChecker = evidence
	s.nikApproval = nik
}

// CapabilityAuthorizer is the minimal capability lookup surface required by
// admin verification transitions.
type CapabilityAuthorizer interface {
	HasCapability(ctx context.Context, userID uuid.UUID, capability capability.Capability) (bool, error)
}

// ErrVerificationAuthorityRequired is returned when the caller lacks the
// required KYC review capability.
type ErrVerificationAuthorityRequired struct {
	ActorID    uuid.UUID
	Capability string
	Operation  string
}

func (e *ErrVerificationAuthorityRequired) Error() string {
	return fmt.Sprintf("actor %s lacks capability %s for %s", e.ActorID, e.Capability, e.Operation)
}

// NIKApprovalGuard is the atomic uniqueness surface used only at approval.
// It is an interface so approval behaviour can be unit-tested without a
// database, while production is wired to the concrete repository.
type NIKApprovalGuard interface {
	GetNIKStateTx(ctx context.Context, tx db.Tx, userID uuid.UUID) (*entity.NIKState, error)
	BindNIKTx(ctx context.Context, tx db.Tx, fingerprint string, userID uuid.UUID, verifiedAt time.Time) (bool, error)
	MarkNIKVerifiedTx(ctx context.Context, tx db.Tx, userID uuid.UUID, verifiedAt time.Time) error
}

// KYCEvidenceChecker is the approval-time evidence existence check.
type KYCEvidenceChecker interface {
	HasRequiredKYCEvidenceTx(ctx context.Context, tx db.Tx, userID uuid.UUID) (bool, error)
}

// Transactor represents the ability to execute functions within transactions.
type Transactor interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}

// ErrIdentityNameRequired is returned when approval is attempted on a KYC row
// without a canonical legal name.
type ErrIdentityNameRequired struct{}

func (e *ErrIdentityNameRequired) Error() string {
	return "verification: canonical legal name is required before approval"
}

// ErrNIKAlreadyVerified is returned when the normalized NIK fingerprint is
// already permanently bound to another account. It never carries the NIK value
// or fingerprint.
type ErrNIKAlreadyVerified struct{}

func (e *ErrNIKAlreadyVerified) Error() string {
	return "verification: this NIK is already bound to another verified account"
}

// ErrNIKRequired is returned when a pending row has no NIK fingerprint, e.g. a
// pre-migration pending row. The user must resubmit with a NIK.
type ErrNIKRequired struct{}

func (e *ErrNIKRequired) Error() string {
	return "verification: NIK is required before approval"
}

// ErrEvidenceIncomplete is returned when KTP and selfie evidence are not both
// present for the user.
type ErrEvidenceIncomplete struct{}

func (e *ErrEvidenceIncomplete) Error() string {
	return "verification: KTP and selfie evidence are required before approval"
}

// ErrSelfApprovalForbidden is returned when an admin attempts to approve their
// own KYC row.
type ErrSelfApprovalForbidden struct {
	ActorID uuid.UUID
}

func (e *ErrSelfApprovalForbidden) Error() string {
	return fmt.Sprintf("verification: self-approval is forbidden for actor %s", e.ActorID)
}

// ErrKYCApprovalNotConfigured is returned when approval guards were not wired.
// It is a fail-closed configuration error, never a silent bypass.
type ErrKYCApprovalNotConfigured struct{}

func (e *ErrKYCApprovalNotConfigured) Error() string {
	return "verification: approval guards are not configured"
}

// Audit / outbox event type constants. Kept here so call sites in tests and
// handlers stay aligned with the worker dispatcher subscriptions.
const (
	// Admin audit action types — written to admin_audit_logs.action_type.
	ActionVerificationApproved             = "user_verification_approved"
	ActionVerificationRejected             = "user_verification_rejected"
	ActionVerificationResubmissionRequired = "user_verification_resubmission_required"
	ActionVerificationSuspended            = "user_verification_suspended"
	ActionVerificationRevoked              = "user_verification_revoked"
	ActionVerificationUnderInvestigation   = "user_verification_under_investigation"
	ActionVerificationRestored             = "user_verification_restored"

	// Outbox event types — written to outbox.event_type.
	//
	// WIRE CONTRACT DEFERRED: the values remain seller.verification.* because
	// the notification worker owns that contract and is protected active work.
	// The KYC producer/authority itself is user-scoped; rename these wire values
	// only in coordination with the notification owner.
	EventUserVerificationSubmitted          = "seller.verification.submitted"
	EventUserVerificationApproved           = "seller.verification.approved"
	EventUserVerificationRejected           = "seller.verification.rejected"
	EventUserVerificationNeedsResubmission  = "seller.verification.needs_resubmission"
	EventUserVerificationSuspended          = "seller.verification.suspended"
	EventUserVerificationRevoked            = "seller.verification.revoked"
	EventUserVerificationUnderInvestigation = "seller.verification.under_investigation"
	EventUserVerificationRestored           = "seller.verification.restored"

	// Audit / outbox target type for user_verifications.
	TargetTypeUserVerification = "user_verification"
)

// NewVerificationService creates a new VerificationService. auditLogger and
// outboxRepo may be nil during local tests; in production they are required
// for doctrine compliance (trust escalation attribution + notification
// continuity).
func NewVerificationService(
	db Transactor,
	repo *repository.UserVerificationRepository,
	auditLogger audit.Port,
	outboxRepo *outboxrepo.OutboxRepository,
	authorizer CapabilityAuthorizer,
) *VerificationService {
	return &VerificationService{
		db:          db,
		repo:        repo,
		auditLogger: auditLogger,
		outboxRepo:  outboxRepo,
		authorizer:  authorizer,
	}
}

func (s *VerificationService) requireReviewAuthority(ctx context.Context, adminID uuid.UUID, operation string) error {
	if adminID == uuid.Nil {
		return &ErrVerificationAuthorityRequired{
			ActorID:    adminID,
			Capability: capability.CapUserVerificationReview.String(),
			Operation:  operation,
		}
	}
	if s.authorizer == nil {
		return &ErrVerificationAuthorityRequired{
			ActorID:    adminID,
			Capability: capability.CapUserVerificationReview.String(),
			Operation:  operation,
		}
	}
	hasAuthority, err := s.authorizer.HasCapability(ctx, adminID, capability.CapUserVerificationReview)
	if err != nil {
		return fmt.Errorf("verification: capability check failed: %w", err)
	}
	if !hasAuthority {
		return &ErrVerificationAuthorityRequired{
			ActorID:    adminID,
			Capability: capability.CapUserVerificationReview.String(),
			Operation:  operation,
		}
	}
	return nil
}

// ApproveVerification approves a pending_review submission.
//
// The canonical KYC full_name is frozen by this transition. Bank-account
// review is a separate authority on bank_accounts and is not snapshotted here.
//
// All mutations — status flip, NIK binding, audit log, outbox — are atomic in
// a single transaction (STRICT_EVENT_ATOMIC).
func (s *VerificationService) ApproveVerification(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "approve"); err != nil {
		return err
	}
	if adminID == userID {
		return &ErrSelfApprovalForbidden{ActorID: adminID}
	}
	if s.evidenceChecker == nil || s.nikApproval == nil {
		return &ErrKYCApprovalNotConfigured{}
	}

	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}
		// Approve is the pending-review decision. Restore handles suspended /
		// under-investigation rows and must not re-run NIK binding.
		if !v.IsPendingReview() {
			return &entity.WrongStatusError{
				CurrentStatus:  v.Status,
				RequiredStatus: entity.StatusPendingReview,
				Operation:      "approve",
			}
		}
		if strings.TrimSpace(v.FullName) == "" {
			return &ErrIdentityNameRequired{}
		}

		// Evidence and NIK uniqueness are part of approval, not a separate
		// document-level authority.
		hasEvidence, err := s.evidenceChecker.HasRequiredKYCEvidenceTx(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: evidence check failed: %w", err)
		}
		if !hasEvidence {
			return &ErrEvidenceIncomplete{}
		}
		nikState, err := s.nikApproval.GetNIKStateTx(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: NIK state read failed: %w", err)
		}
		if nikState == nil || nikState.Fingerprint == nil || *nikState.Fingerprint == "" {
			return &ErrNIKRequired{}
		}

		now := time.Now()
		bound, err := s.nikApproval.BindNIKTx(ctx, tx, *nikState.Fingerprint, userID, now)
		if err != nil {
			return fmt.Errorf("verification: NIK binding failed: %w", err)
		}
		if !bound {
			return &ErrNIKAlreadyVerified{}
		}
		if err := s.nikApproval.MarkNIKVerifiedTx(ctx, tx, userID, now); err != nil {
			return fmt.Errorf("verification: NIK verification stamp failed: %w", err)
		}

		if err := v.Approve(adminID); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationApproved, userID, map[string]interface{}{
			"user_id":   userID.String(),
			"nik_bound": true,
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationApproved, userID, map[string]interface{}{
			"seller_id":   userID.String(),
			"approved_by": adminID.String(),
			"status":      string(v.Status),
		})
	})
}

// RejectVerification rejects a pending_review submission. Reason is mandatory.
func (s *VerificationService) RejectVerification(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
	reason string,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "reject"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}

		if err := v.Reject(adminID, reason); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationRejected, userID, map[string]interface{}{
			"user_id": userID.String(),
			"reason":  reason,
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationRejected, userID, map[string]interface{}{
			"seller_id":   userID.String(),
			"rejected_by": adminID.String(),
			"reason":      reason,
			"status":      string(v.Status),
		})
	})
}

// RequestResubmission moves a pending_review submission to needs_resubmission.
// Reason is mandatory.
func (s *VerificationService) RequestResubmission(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
	reason string,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "request_resubmission"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}

		if err := v.RequestResubmission(adminID, reason); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationResubmissionRequired, userID, map[string]interface{}{
			"user_id": userID.String(),
			"reason":  reason,
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationNeedsResubmission, userID, map[string]interface{}{
			"seller_id":    userID.String(),
			"requested_by": adminID.String(),
			"reason":       reason,
			"status":       string(v.Status),
		})
	})
}

// SuspendVerification suspends a user's verification (reversible trust pause).
// Reason is mandatory. Closes both selling and payout authority.
func (s *VerificationService) SuspendVerification(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
	reason string,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "suspend"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}

		if err := v.Suspend(adminID, reason); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationSuspended, userID, map[string]interface{}{
			"user_id": userID.String(),
			"reason":  reason,
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationSuspended, userID, map[string]interface{}{
			"seller_id":    userID.String(),
			"suspended_by": adminID.String(),
			"reason":       reason,
			"status":       string(v.Status),
		})
	})
}

// RevokeVerification revokes a user's verification (terminal trust withdrawal).
// Reason is mandatory. Closes both selling and payout authority permanently.
func (s *VerificationService) RevokeVerification(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
	reason string,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "revoke"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}

		if err := v.Revoke(adminID, reason); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationRevoked, userID, map[string]interface{}{
			"user_id": userID.String(),
			"reason":  reason,
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationRevoked, userID, map[string]interface{}{
			"seller_id":  userID.String(),
			"revoked_by": adminID.String(),
			"reason":     reason,
			"status":     string(v.Status),
		})
	})
}

// InvestigateVerification moves a user to under_investigation.
// Reason is mandatory. Payout authority closed; selling authority preserved
// per Option C doctrine (investigation != conviction).
func (s *VerificationService) InvestigateVerification(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
	reason string,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "investigate"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}

		if err := v.Investigate(adminID, reason); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationUnderInvestigation, userID, map[string]interface{}{
			"user_id": userID.String(),
			"reason":  reason,
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationUnderInvestigation, userID, map[string]interface{}{
			"seller_id":       userID.String(),
			"investigated_by": adminID.String(),
			"reason":          reason,
			"status":          string(v.Status),
		})
	})
}

// RestoreVerification restores a user from suspended or under_investigation
// back to approved. Reason is optional. Reopens both selling and payout authority.
func (s *VerificationService) RestoreVerification(
	ctx context.Context,
	userID uuid.UUID,
	adminID uuid.UUID,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "restore"); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}

		if err := v.Restore(adminID); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationRestored, userID, map[string]interface{}{
			"user_id": userID.String(),
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationRestored, userID, map[string]interface{}{
			"seller_id":   userID.String(),
			"restored_by": adminID.String(),
			"status":      string(v.Status),
		})
	})
}

// GetVerificationTx returns the full UserVerification entity using the
// supplied tx. Returns nil when the user has no record.
func (s *VerificationService) GetVerificationTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (*entity.UserVerification, error) {
	return s.repo.GetByUserID(ctx, tx, userID)
}

// IsUserVerifiedTx checks whether a user currently holds payout authority
// inside an existing transaction.
func (s *VerificationService) IsUserVerifiedTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (bool, error) {
	v, err := s.repo.GetByUserID(ctx, tx, userID)
	if err != nil {
		return false, err
	}
	if v == nil {
		return false, nil
	}
	return v.HasPayoutAuthority(), nil
}

// IsUserVerified is the convenience (non-tx-shared) form of IsUserVerifiedTx.
func (s *VerificationService) IsUserVerified(
	ctx context.Context,
	userID uuid.UUID,
) (bool, error) {
	var verified bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetByUserID(ctx, tx, userID)
		if err != nil {
			return err
		}
		if v == nil {
			verified = false
			return nil
		}
		verified = v.HasPayoutAuthority()
		return nil
	})
	if err != nil {
		return false, err
	}
	return verified, nil
}

// GetStatus returns the current verification status for a user.
func (s *VerificationService) GetStatus(
	ctx context.Context,
	userID uuid.UUID,
) (entity.Status, error) {
	var status entity.Status
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetByUserID(ctx, tx, userID)
		if err != nil {
			return err
		}
		if v == nil {
			status = entity.StatusNotSubmitted
			return nil
		}
		status = v.Status
		return nil
	})
	if err != nil {
		return "", err
	}
	return status, nil
}

// GetVerification retrieves the full verification record for a user.
// Returns nil if not found.
func (s *VerificationService) GetVerification(
	ctx context.Context,
	userID uuid.UUID,
) (*entity.UserVerification, error) {
	var v *entity.UserVerification
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		v, err = s.repo.GetByUserID(ctx, tx, userID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

// GetVerificationWithUsername retrieves the full verification record together
// with the user's public username and farm/store name for admin display.
func (s *VerificationService) GetVerificationWithUsername(
	ctx context.Context,
	userID uuid.UUID,
) (*repository.VerificationIdentityRow, error) {
	var row *repository.VerificationIdentityRow
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		row, err = s.repo.GetByUserIDWithUsername(ctx, tx, userID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return row, nil
}

// ResolveConflictingBinding returns the permanent identity binding when the
// given account submitted a NIK fingerprint that is already bound to a
// DIFFERENT account, or nil when there is no conflict (no NIK submitted yet,
// no binding exists, or the binding already belongs to this account).
//
// This is the canonical anti-abuse resolution path: the returned UserID is the
// original verified account, whose user_id-keyed sanction records (warnings,
// commerce restrictions/violations, account status) remain queryable even
// after that account is deleted, because verified_nik_bindings deliberately
// has no users FK. It never returns NIK plaintext or the HMAC fingerprint to
// callers outside the review boundary; the handler exposes only the bound
// account id and binding time.
func (s *VerificationService) ResolveConflictingBinding(
	ctx context.Context,
	userID uuid.UUID,
) (*repository.IdentityBinding, error) {
	var state *entity.NIKState
	var binding *repository.IdentityBinding
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		state, err = s.repo.GetNIKStateTx(ctx, tx, userID)
		if err != nil {
			return err
		}
		if state == nil || state.Fingerprint == nil || *state.Fingerprint == "" {
			return nil
		}
		binding, err = s.repo.FindBindingByFingerprint(ctx, tx, *state.Fingerprint)
		return err
	})
	if err != nil {
		return nil, err
	}
	if binding == nil || binding.UserID == userID {
		return nil, nil
	}
	return binding, nil
}

// ListPendingVerifications retrieves all submissions awaiting admin review.
func (s *VerificationService) ListPendingVerifications(
	ctx context.Context,
) ([]*entity.UserVerification, error) {
	var verifications []*entity.UserVerification
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		verifications, err = s.repo.ListByStatus(ctx, tx, entity.StatusPendingReview)
		return err
	})
	if err != nil {
		return nil, err
	}
	return verifications, nil
}

// ListPendingVerificationsWithUsername retrieves all pending_review submissions
// joined with each user's public username for the admin review queue.
func (s *VerificationService) ListPendingVerificationsWithUsername(
	ctx context.Context,
) ([]repository.PendingVerificationRow, error) {
	var result []repository.PendingVerificationRow
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		result, err = s.repo.ListPendingWithUsername(ctx, tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// ListVerificationsByStatusWithUsername retrieves a page of verifications
// matching the given status, joined with each user's public username from
// user_profiles. Ordered by created_at DESC.
func (s *VerificationService) ListVerificationsByStatusWithUsername(
	ctx context.Context,
	status entity.Status,
	limit, offset int,
) ([]repository.PendingVerificationRow, error) {
	var result []repository.PendingVerificationRow
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		result, err = s.repo.ListByStatusWithUsername(ctx, tx, status, limit, offset)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// CountVerificationsByStatus returns the truthful total for a status filter.
func (s *VerificationService) CountVerificationsByStatus(
	ctx context.Context,
	status entity.Status,
) (int, error) {
	var total int
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		total, err = s.repo.CountByStatus(ctx, tx, status)
		return err
	})
	return total, err
}

func (s *VerificationService) writeAuditTx(
	ctx context.Context,
	tx db.Tx,
	adminID uuid.UUID,
	action string,
	userID uuid.UUID,
	metadata map[string]interface{},
) error {
	if s.auditLogger == nil {
		return nil
	}
	if err := s.auditLogger.RecordTx(ctx, tx, audit.AdminEntry(adminID, action, TargetTypeUserVerification, userID, metadata)); err != nil {
		return fmt.Errorf("verification: audit log failed: %w", err)
	}
	return nil
}

func (s *VerificationService) emitEventTx(
	ctx context.Context,
	tx db.Tx,
	eventType string,
	userID uuid.UUID,
	payload map[string]interface{},
) error {
	if s.outboxRepo == nil {
		return nil
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("verification: marshal event payload: %w", err)
	}
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelope(eventType, userID, payloadBytes)); err != nil {
		return fmt.Errorf("outbox %s: %w", eventType, err)
	}
	return nil
}
