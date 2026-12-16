package application

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	bankaccountEntity "github.com/hishumi/backend/internal/finance/bankaccount/entity"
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
//     an admin_audit_logs row and emits the KYC outbox event (wire name deferred to protected notification owner)
//     atomically inside the same transaction.
//   - ApproveVerification snapshots the active bank account IDs at approval time
//     into reviewed_bank_account_ids (migration 000208). WithdrawService GUARD 5
//     enforces that only reviewed accounts can receive payouts.
type VerificationService struct {
	db          Transactor
	repo        *repository.UserVerificationRepository
	auditLogger audit.AdminAuditLogger
	outboxRepo  *outboxrepo.OutboxRepository
	authorizer  CapabilityAuthorizer

	// Optional — wired via SetBankAccountReader after construction.
	// When nil, ApproveVerification stores an empty reviewed_bank_account_ids.
	bankAcctDB     Transactor
	bankAcctReader BankAccountsReader

	// Optional — wired via SetApprovalGuards after construction. Approval is
	// fail-closed when either guard is nil: a production approval can never
	// bypass NIK uniqueness or evidence validation.
	evidenceChecker KYCEvidenceChecker
	nikApproval     NIKApprovalGuard
}

// BankAccountsReader is the minimal interface needed to fetch payout destinations
// for the reviewed-at-approval snapshot. The concrete implementation is
// *bankaccountrepo.BankAccountRepository (the same type used by the admin
// verification handler's BankAccountsReader interface).
type BankAccountsReader interface {
	ListActiveAccountsBySeller(ctx context.Context, tx db.Tx, userID uuid.UUID) ([]*bankaccountEntity.BankAccount, error)
}

// SetBankAccountReader wires the optional bank account reader dependency.
// Must be called in serverboot after NewVerificationService so that
// ApproveVerification can snapshot reviewed bank account IDs at approval time.
// When not wired, approval stores an empty set (backwards-compatible but means
// GUARD 5 blocks all withdrawals for that user until re-approved).
func (s *VerificationService) SetBankAccountReader(transactor Transactor, reader BankAccountsReader) {
	s.bankAcctDB = transactor
	s.bankAcctReader = reader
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

// ErrMarkReviewedNotApproved is returned by MarkBankAccountReviewed when the
// user's verification is not in approved status.
type ErrMarkReviewedNotApproved struct {
	UserID        uuid.UUID
	CurrentStatus entity.Status
}

func (e *ErrMarkReviewedNotApproved) Error() string {
	return fmt.Sprintf(
		"verification: cannot mark bank account reviewed; user %s is not approved (status: %s)",
		e.UserID, e.CurrentStatus,
	)
}

// ErrBankAccountNotFoundForUser is returned by MarkBankAccountReviewed when
// the requested bank account does not exist, is deleted, or belongs to a
// different user.
type ErrBankAccountNotFoundForUser struct {
	UserID        uuid.UUID
	BankAccountID uuid.UUID
}

func (e *ErrBankAccountNotFoundForUser) Error() string {
	return fmt.Sprintf(
		"bank account %s not found or not active for user %s",
		e.BankAccountID, e.UserID,
	)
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
	// ActionBankAccountMarkedReviewed is the audit action for manual post-approval
	// bank account review via POST .../bank-accounts/:id/mark-reviewed.
	ActionBankAccountMarkedReviewed = "seller_bank_account_marked_reviewed"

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
	auditLogger audit.AdminAuditLogger,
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
// In addition to the canonical status flip + audit log + outbox event, this
// method fetches the user's currently active bank accounts (via the optional
// BankAccountsReader) and stores their IDs as reviewed_bank_account_ids on the
// verification row. WithdrawService GUARD 5 enforces that payout is only allowed
// to accounts in this set.
//
// When BankAccountsReader is not wired (bankAcctReader == nil), the reviewed
// set is left empty — this intentionally blocks all withdrawal until the reader
// is wired and a re-approval is performed.
//
// All mutations — status flip, reviewed IDs, audit log, outbox — are atomic
// in a single transaction (STRICT_EVENT_ATOMIC).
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

	// Fetch active bank accounts outside the verification transaction so we
	// do not nest transactions. If the reader is unavailable we proceed with
	// an empty set (fail-open on approval, fail-closed on withdrawal).
	var reviewedIDs []uuid.UUID
	if s.bankAcctDB != nil && s.bankAcctReader != nil {
		_ = s.bankAcctDB.WithTx(ctx, func(tx db.Tx) error {
			accounts, err := s.bankAcctReader.ListActiveAccountsBySeller(ctx, tx, userID)
			if err != nil {
				// Non-fatal: log via structured log at caller; proceed with empty set.
				return nil
			}
			for _, ba := range accounts {
				reviewedIDs = append(reviewedIDs, ba.ID)
			}
			return nil
		})
	}
	if reviewedIDs == nil {
		reviewedIDs = []uuid.UUID{}
	}

	// Build string slice for audit metadata.
	reviewedIDStrs := make([]string, len(reviewedIDs))
	for i, id := range reviewedIDs {
		reviewedIDStrs[i] = id.String()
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
		// Store the reviewed bank account IDs atomically with the approval.
		v.ReviewedBankAccountIDs = reviewedIDs

		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		if err := s.writeAuditTx(ctx, tx, adminID, ActionVerificationApproved, userID, map[string]interface{}{
			"user_id":                     userID.String(),
			"reviewed_bank_account_ids":   reviewedIDStrs,
			"reviewed_bank_account_count": len(reviewedIDs),
			"nik_bound":                   true,
		}); err != nil {
			return err
		}

		return s.emitEventTx(ctx, tx, EventUserVerificationApproved, userID, map[string]interface{}{
			"seller_id":                 userID.String(),
			"approved_by":               adminID.String(),
			"status":                    string(v.Status),
			"reviewed_bank_account_ids": reviewedIDStrs,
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

// MarkBankAccountReviewed appends bankAccountID to the user's
// reviewed_bank_account_ids without requiring a full re-KYC cycle.
//
// Use this when a user adds a new bank account post-approval and an admin
// has manually verified that the account belongs to the same identity. This
// unblocks GUARD 5 in WithdrawService for that specific account.
//
// Validations:
//   - User must be in approved status (ErrMarkReviewedNotApproved).
//   - Bank account must be active and belong to this user
//     (ErrBankAccountNotFoundForUser).
//
// Idempotent: marking an already-reviewed account is a no-op (no audit log
// written on duplicate — the first write already evidences the decision).
//
// All mutations (reviewed IDs update + audit log) are atomic in a single tx.
func (s *VerificationService) MarkBankAccountReviewed(
	ctx context.Context,
	userID uuid.UUID,
	bankAccountID uuid.UUID,
	adminID uuid.UUID,
) error {
	if err := s.requireReviewAuthority(ctx, adminID, "mark_bank_account_reviewed"); err != nil {
		return err
	}
	if s.bankAcctReader == nil {
		return fmt.Errorf("verification: bank account reader not wired; cannot validate account ownership")
	}

	return s.db.WithTx(ctx, func(tx db.Tx) error {
		v, err := s.repo.GetForUpdate(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: get for update failed: %w", err)
		}
		if v == nil {
			return fmt.Errorf("verification: no record found for user %s", userID)
		}
		if !v.HasPayoutAuthority() {
			return &ErrMarkReviewedNotApproved{UserID: userID, CurrentStatus: v.Status}
		}

		// Idempotent: already reviewed → no-op (no duplicate audit log).
		if v.HasReviewedBankAccount(bankAccountID) {
			return nil
		}

		// Validate account exists, is active, and belongs to this user.
		accounts, err := s.bankAcctReader.ListActiveAccountsBySeller(ctx, tx, userID)
		if err != nil {
			return fmt.Errorf("verification: fetch bank accounts: %w", err)
		}
		var target *bankaccountEntity.BankAccount
		for _, ba := range accounts {
			if ba.ID == bankAccountID {
				target = ba
				break
			}
		}
		if target == nil {
			return &ErrBankAccountNotFoundForUser{UserID: userID, BankAccountID: bankAccountID}
		}

		v.AppendReviewedBankAccount(bankAccountID)
		if err := s.repo.Update(ctx, tx, v); err != nil {
			return err
		}

		return s.writeAuditTx(ctx, tx, adminID, ActionBankAccountMarkedReviewed, userID, map[string]interface{}{
			"user_id":             userID.String(),
			"bank_account_id":     bankAccountID.String(),
			"bank_name":           target.BankName,
			"bank_code":           target.BankCode,
			"account_holder_name": target.AccountHolderName,
		})
	})
}

// IsReviewedBankAccountTx reports whether bankAccountID was captured in the
// user's reviewed_bank_account_ids at the most recent KYC approval.
// Satisfies WithdrawVerificationChecker.IsReviewedBankAccountTx (finance domain).
// Returns false when no verification record exists — GUARD 1 handles that case.
func (s *VerificationService) IsReviewedBankAccountTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
	bankAccountID uuid.UUID,
) (bool, error) {
	v, err := s.repo.GetByUserID(ctx, tx, userID)
	if err != nil {
		return false, err
	}
	if v == nil {
		return false, nil
	}
	return v.HasReviewedBankAccount(bankAccountID), nil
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
	if err := s.auditLogger.LogTx(ctx, tx, adminID, action, TargetTypeUserVerification, userID, metadata); err != nil {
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
	if err := s.outboxRepo.InsertEvent(ctx, tx, eventType, userID, payloadBytes); err != nil {
		return fmt.Errorf("outbox %s: %w", eventType, err)
	}
	return nil
}
