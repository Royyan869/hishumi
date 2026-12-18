package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/finance/bankaccount/entity"
	bankAccountRepo "github.com/hishumi/backend/internal/finance/bankaccount/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// VerificationChecker is the minimal interface for checking whether a seller
// currently holds payout authority (approved KYC status) inside an existing tx.
type VerificationChecker interface {
	IsUserVerifiedTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error)
}

// ReviewAuthorizer checks the admin capability required to review bank accounts.
type ReviewAuthorizer interface {
	HasCapability(ctx context.Context, userID uuid.UUID, cap capability.Capability) (bool, error)
}

// BankAccountService handles bank account business logic.
type BankAccountService struct {
	repo *bankAccountRepo.BankAccountRepository
	log  *zap.Logger

	verifChecker VerificationChecker
	authorizer   ReviewAuthorizer
	auditLogger  audit.AdminAuditLogger
}

// NewBankAccountService creates a new BankAccountService.
func NewBankAccountService() *BankAccountService {
	return &BankAccountService{
		repo: bankAccountRepo.NewBankAccountRepository(),
		log:  zap.NewNop(),
	}
}

// SetLogger sets the logger for the service.
func (s *BankAccountService) SetLogger(log *zap.Logger) {
	s.log = log
}

// SetReviewDependencies wires the KYC status checker, admin capability
// authorizer, and audit logger required for manual bank-account review.
func (s *BankAccountService) SetReviewDependencies(
	checker VerificationChecker,
	authorizer ReviewAuthorizer,
	auditLogger audit.AdminAuditLogger,
) {
	s.verifChecker = checker
	s.authorizer = authorizer
	s.auditLogger = auditLogger
}

// ErrBankAccountNotFound is returned when the target account does not exist.
type ErrBankAccountNotFound struct{ ID uuid.UUID }

func (e *ErrBankAccountNotFound) Error() string {
	return fmt.Sprintf("bank account %s not found", e.ID)
}

// ErrBankAccountAlreadyReviewed is returned when a review decision targets an
// account that is no longer pending_review.
type ErrBankAccountAlreadyReviewed struct {
	ID     uuid.UUID
	Status entity.Status
}

func (e *ErrBankAccountAlreadyReviewed) Error() string {
	return fmt.Sprintf("bank account %s is not pending review (status=%s)", e.ID, e.Status)
}

// ErrSelfBankAccountReviewForbidden prevents an admin from reviewing their own account.
type ErrSelfBankAccountReviewForbidden struct{ ActorID uuid.UUID }

func (e *ErrSelfBankAccountReviewForbidden) Error() string {
	return fmt.Sprintf("bank account review: admin %s cannot review their own bank account", e.ActorID)
}

// ErrBankAccountReviewForbidden is returned when the caller lacks the review capability.
type ErrBankAccountReviewForbidden struct{ ActorID uuid.UUID }

func (e *ErrBankAccountReviewForbidden) Error() string {
	return fmt.Sprintf("bank account review: actor %s lacks capability %s",
		e.ActorID, capability.CapUserVerificationReview.String())
}

// ErrBankKYCNotApproved blocks bank-account approval until KYC is approved.
type ErrBankKYCNotApproved struct{ UserID uuid.UUID }

func (e *ErrBankKYCNotApproved) Error() string {
	return fmt.Sprintf("bank account review: user %s does not have approved KYC", e.UserID)
}

// ============================================================================
// INPUT TYPES
// ============================================================================

// CreateBankAccountInput contains parameters for creating a bank account.
type CreateBankAccountInput struct {
	UserID            uuid.UUID
	BankName          string
	BankCode          string // Canonical bank code for payout rail integration
	AccountNumber     string
	AccountHolderName string
	IsDefault         bool
}

// ============================================================================
// CREATE BANK ACCOUNT
// ============================================================================

// CreateBankAccount creates a new bank account for a seller.
// Every new account starts pending_review; admin approval is required before
// it can be used for withdrawal.
func (s *BankAccountService) CreateBankAccount(
	ctx context.Context,
	tx db.Tx,
	input CreateBankAccountInput,
) (*entity.BankAccount, error) {
	bankAccount, err := entity.NewBankAccount(
		input.UserID,
		input.BankName,
		input.BankCode,
		input.AccountNumber,
		input.AccountHolderName,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create bank account entity: %w", err)
	}

	if err := s.repo.Create(ctx, tx, bankAccount); err != nil {
		return nil, fmt.Errorf("failed to persist bank account: %w", err)
	}

	if input.IsDefault {
		if err := s.repo.SetDefaultBankAccount(ctx, tx, bankAccount.ID, input.UserID); err != nil {
			return nil, fmt.Errorf("failed to set default bank account: %w", err)
		}
		bankAccount, err = s.repo.GetActiveByID(ctx, tx, bankAccount.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to retrieve updated bank account: %w", err)
		}
	}

	s.log.Info("Bank account created",
		zap.String("bank_account_id", bankAccount.ID.String()),
		zap.String("seller_id", input.UserID.String()),
		zap.String("bank_name", input.BankName),
		zap.Bool("is_default", input.IsDefault),
	)

	return bankAccount, nil
}

// ============================================================================
// GET / LIST BANK ACCOUNTS
// ============================================================================

// GetBankAccount retrieves a bank account by ID and validates ownership.
func (s *BankAccountService) GetBankAccount(
	ctx context.Context,
	tx db.Tx,
	bankAccountID uuid.UUID,
	sellerID uuid.UUID,
) (*entity.BankAccount, error) {
	bankAccount, err := s.repo.GetActiveByID(ctx, tx, bankAccountID)
	if err != nil {
		return nil, fmt.Errorf("bank account not found: %w", err)
	}
	if bankAccount.UserID != sellerID {
		return nil, fmt.Errorf("bank account does not belong to seller %s", sellerID)
	}
	return bankAccount, nil
}

// ListSellerBankAccounts retrieves all non-deleted bank accounts for a seller.
func (s *BankAccountService) ListSellerBankAccounts(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) ([]*entity.BankAccount, error) {
	bankAccounts, err := s.repo.ListActiveAccountsBySeller(ctx, tx, sellerID)
	if err != nil {
		return nil, fmt.Errorf("failed to list seller bank accounts: %w", err)
	}
	return bankAccounts, nil
}

// ListPendingReview returns the admin review queue with KYC identity context.
func (s *BankAccountService) ListPendingReview(
	ctx context.Context,
	tx db.Tx,
	limit, offset int,
) ([]*bankAccountRepo.PendingReviewItem, int, error) {
	items, err := s.repo.ListPendingReview(ctx, tx, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.repo.CountPendingReview(ctx, tx)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ResetApprovedBankAccountsForUserTx returns all approved bank accounts of a
// user to pending_review. Called inside the same transaction as a KYC legal
// name change so old holder-name approvals cannot outlive the identity used to
// approve them.
func (s *BankAccountService) ResetApprovedBankAccountsForUserTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (int64, error) {
	if userID == uuid.Nil {
		return 0, fmt.Errorf("bank account: user_id required for approved-account reset")
	}
	count, err := s.repo.ResetApprovedBankAccountsForUserTx(ctx, tx, userID)
	if err != nil {
		return 0, err
	}
	if count > 0 {
		s.log.Info("Approved bank accounts reset to pending_review after KYC name change",
			zap.String("user_id", userID.String()),
			zap.Int64("count", count),
		)
	}
	return count, nil
}

// ============================================================================
// SET DEFAULT BANK ACCOUNT
// ============================================================================

// SetDefaultBankAccount sets a bank account as the default for a seller.
// Default selection is independent of review status; withdrawal still requires
// the default account to be approved.
func (s *BankAccountService) SetDefaultBankAccount(
	ctx context.Context,
	tx db.Tx,
	bankAccountID uuid.UUID,
	sellerID uuid.UUID,
) error {
	bankAccount, err := s.repo.GetActiveByID(ctx, tx, bankAccountID)
	if err != nil {
		return fmt.Errorf("bank account not found: %w", err)
	}
	if bankAccount.UserID != sellerID {
		return fmt.Errorf("bank account does not belong to seller %s", sellerID)
	}

	if err := s.repo.SetDefaultBankAccount(ctx, tx, bankAccountID, sellerID); err != nil {
		return fmt.Errorf("failed to set default bank account: %w", err)
	}

	s.log.Info("Default bank account set",
		zap.String("bank_account_id", bankAccountID.String()),
		zap.String("seller_id", sellerID.String()),
	)
	return nil
}

// ============================================================================
// DELETE BANK ACCOUNT
// ============================================================================

// DeleteBankAccount soft-deletes a bank account.
func (s *BankAccountService) DeleteBankAccount(
	ctx context.Context,
	tx db.Tx,
	bankAccountID uuid.UUID,
	sellerID uuid.UUID,
) error {
	if err := s.repo.SoftDeleteBankAccount(ctx, tx, bankAccountID, sellerID); err != nil {
		return fmt.Errorf("failed to delete bank account: %w", err)
	}
	s.log.Info("Bank account deleted",
		zap.String("bank_account_id", bankAccountID.String()),
		zap.String("seller_id", sellerID.String()),
	)
	return nil
}

// ============================================================================
// ADMIN REVIEW
// ============================================================================

func (s *BankAccountService) requireReviewAuthority(
	ctx context.Context,
	actorID uuid.UUID,
) error {
	if actorID == uuid.Nil || s.authorizer == nil {
		return &ErrBankAccountReviewForbidden{ActorID: actorID}
	}
	allowed, err := s.authorizer.HasCapability(ctx, actorID, capability.CapUserVerificationReview)
	if err != nil {
		return fmt.Errorf("bank account review: capability check failed: %w", err)
	}
	if !allowed {
		return &ErrBankAccountReviewForbidden{ActorID: actorID}
	}
	return nil
}

// ApproveBankAccount approves a pending bank account after manual admin review.
// The owner must have approved KYC; self-review is forbidden.
func (s *BankAccountService) ApproveBankAccount(
	ctx context.Context,
	tx db.Tx,
	actorID uuid.UUID,
	userID uuid.UUID,
	bankAccountID uuid.UUID,
) error {
	if err := s.requireReviewAuthority(ctx, actorID); err != nil {
		return err
	}
	account, err := s.repo.GetByIDForUpdate(ctx, tx, bankAccountID)
	if err != nil {
		if err.Error() == "bank account: not found" {
			return &ErrBankAccountNotFound{ID: bankAccountID}
		}
		return err
	}
	if account.UserID != userID {
		return &ErrBankAccountNotFound{ID: bankAccountID}
	}
	if account.UserID == actorID {
		return &ErrSelfBankAccountReviewForbidden{ActorID: actorID}
	}
	if account.Status != entity.StatusPendingReview {
		return &ErrBankAccountAlreadyReviewed{ID: account.ID, Status: account.Status}
	}
	if s.verifChecker == nil {
		return fmt.Errorf("bank account review: verification checker not configured")
	}
	kycApproved, err := s.verifChecker.IsUserVerifiedTx(ctx, tx, account.UserID)
	if err != nil {
		return fmt.Errorf("bank account review: check KYC: %w", err)
	}
	if !kycApproved {
		return &ErrBankKYCNotApproved{UserID: account.UserID}
	}
	rows, err := s.repo.UpdateStatusWithCheck(
		ctx, tx, account.ID, entity.StatusPendingReview, entity.StatusApproved,
	)
	if err != nil {
		return err
	}
	if rows == 0 {
		return &ErrBankAccountAlreadyReviewed{ID: account.ID, Status: account.Status}
	}
	return s.auditReviewTx(ctx, tx, actorID, account, audit.ActionBankAccountApproved, "")
}

// RejectBankAccount rejects a pending bank account after manual admin review.
// Self-review is forbidden. Reason is optional and recorded in the audit log.
func (s *BankAccountService) RejectBankAccount(
	ctx context.Context,
	tx db.Tx,
	actorID uuid.UUID,
	userID uuid.UUID,
	bankAccountID uuid.UUID,
	reason string,
) error {
	if err := s.requireReviewAuthority(ctx, actorID); err != nil {
		return err
	}
	account, err := s.repo.GetByIDForUpdate(ctx, tx, bankAccountID)
	if err != nil {
		if err.Error() == "bank account: not found" {
			return &ErrBankAccountNotFound{ID: bankAccountID}
		}
		return err
	}
	if account.UserID != userID {
		return &ErrBankAccountNotFound{ID: bankAccountID}
	}
	if account.UserID == actorID {
		return &ErrSelfBankAccountReviewForbidden{ActorID: actorID}
	}
	if account.Status != entity.StatusPendingReview {
		return &ErrBankAccountAlreadyReviewed{ID: account.ID, Status: account.Status}
	}
	rows, err := s.repo.UpdateStatusWithCheck(
		ctx, tx, account.ID, entity.StatusPendingReview, entity.StatusRejected,
	)
	if err != nil {
		return err
	}
	if rows == 0 {
		return &ErrBankAccountAlreadyReviewed{ID: account.ID, Status: account.Status}
	}
	return s.auditReviewTx(ctx, tx, actorID, account, audit.ActionBankAccountRejected, reason)
}

func (s *BankAccountService) auditReviewTx(
	ctx context.Context,
	tx db.Tx,
	actorID uuid.UUID,
	account *entity.BankAccount,
	action string,
	reason string,
) error {
	if s.auditLogger == nil {
		return nil
	}
	metadata := map[string]interface{}{
		"user_id":             account.UserID.String(),
		"bank_account_id":     account.ID.String(),
		"bank_name":           account.BankName,
		"bank_code":           account.BankCode,
		"account_holder_name": account.AccountHolderName,
		"status_before":       string(entity.StatusPendingReview),
	}
	if action == audit.ActionBankAccountApproved {
		metadata["status_after"] = string(entity.StatusApproved)
	} else {
		metadata["status_after"] = string(entity.StatusRejected)
		if reason != "" {
			metadata["reason"] = reason
		}
	}
	if err := s.auditLogger.LogTx(ctx, tx, actorID, action, audit.TargetTypeBankAccount, account.ID, metadata); err != nil {
		return fmt.Errorf("bank account review: audit log failed: %w", err)
	}
	return nil
}
