package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/bankaccount/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// BankAccountRepository handles bank account persistence operations.
// All mutations use FOR UPDATE to prevent race conditions.
type BankAccountRepository struct{}

// NewBankAccountRepository creates a new BankAccountRepository.
func NewBankAccountRepository() *BankAccountRepository {
	return &BankAccountRepository{}
}

// Create creates a new bank account.
// Does NOT set default - use SetDefaultBankAccount for that.
func (r *BankAccountRepository) Create(
	ctx context.Context,
	tx db.Tx,
	ba *entity.BankAccount,
) error {
	now := time.Now()
	_, err := tx.Exec(ctx, `
		INSERT INTO bank_accounts (
			id, user_id, bank_name, bank_code, account_number, account_holder_name,
			is_default, status, deleted_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, ba.ID, ba.UserID, ba.BankName, ba.BankCode, ba.AccountNumber, ba.AccountHolderName,
		ba.IsDefault, ba.Status, nil, now, now)

	if err != nil {
		return fmt.Errorf("bank account: create failed: %w", err)
	}

	return nil
}

// GetByID retrieves a bank account by ID (including deleted).
func (r *BankAccountRepository) GetByID(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*entity.BankAccount, error) {
	return r.scanOne(ctx, tx, `
		SELECT id, user_id, bank_name, bank_code, account_number, account_holder_name,
		       is_default, status, deleted_at, created_at, updated_at
		FROM bank_accounts WHERE id = $1
	`, id)
}

// GetActiveByID retrieves an active bank account by ID.
func (r *BankAccountRepository) GetActiveByID(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*entity.BankAccount, error) {
	return r.scanOne(ctx, tx, `
		SELECT id, user_id, bank_name, bank_code, account_number, account_holder_name,
		       is_default, status, deleted_at, created_at, updated_at
		FROM bank_accounts WHERE id = $1 AND deleted_at IS NULL
	`, id)
}

// GetDefaultBySeller retrieves the default bank account for a seller.
// Locks the row FOR UPDATE to prevent concurrent modifications.
func (r *BankAccountRepository) GetDefaultBySeller(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (*entity.BankAccount, error) {
	var ba entity.BankAccount
	var deletedAt *time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, user_id, bank_name, bank_code, account_number, account_holder_name,
		       is_default, status, deleted_at, created_at, updated_at
		FROM bank_accounts
		WHERE user_id = $1 AND is_default = true AND deleted_at IS NULL
		FOR UPDATE
	`, sellerID).Scan(
		&ba.ID, &ba.UserID, &ba.BankName, &ba.BankCode, &ba.AccountNumber, &ba.AccountHolderName,
		&ba.IsDefault, &ba.Status, &deletedAt, &ba.CreatedAt, &ba.UpdatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("bank account: no default account found for seller %s", sellerID)
		}
		return nil, fmt.Errorf("bank account: get default failed: %w", err)
	}

	ba.DeletedAt = deletedAt
	return &ba, nil
}

// ListActiveAccountsBySeller retrieves all active bank accounts for a seller.
// Ordered by default first, then by creation date (newest first).
func (r *BankAccountRepository) ListActiveAccountsBySeller(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) ([]*entity.BankAccount, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, user_id, bank_name, bank_code, account_number, account_holder_name,
		       is_default, status, deleted_at, created_at, updated_at
		FROM bank_accounts
		WHERE user_id = $1 AND deleted_at IS NULL
		ORDER BY is_default DESC, created_at DESC
	`, sellerID)
	if err != nil {
		return nil, fmt.Errorf("bank account: list failed: %w", err)
	}
	defer rows.Close()

	var accounts []*entity.BankAccount
	for rows.Next() {
		ba, err := r.scanRow(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, ba)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("bank account: scan failed: %w", rows.Err())
	}

	return accounts, nil
}

// SetDefaultBankAccount sets a bank account as default.
// Uses FOR UPDATE to prevent concurrent modifications.
// Ensures only ONE default per seller:
// 1. Locks ALL active accounts for seller FOR UPDATE (prevents concurrent SetDefault)
// 2. Verifies target account exists and is active
// 3. Unsets any existing default for the seller
// 4. Sets the new account as default
func (r *BankAccountRepository) SetDefaultBankAccount(
	ctx context.Context,
	tx db.Tx,
	accountID uuid.UUID,
	sellerID uuid.UUID,
) error {
	// CRITICAL: Lock ALL active accounts for this seller first
	// This prevents concurrent SetDefaultBankAccount calls from racing
	rows, err := tx.Query(ctx, `
		SELECT id, user_id, bank_name, bank_code, account_number, account_holder_name,
		       is_default, status, deleted_at, created_at, updated_at
		FROM bank_accounts
		WHERE user_id = $1 AND deleted_at IS NULL
		FOR UPDATE
	`, sellerID)
	if err != nil {
		return fmt.Errorf("bank account: lock seller accounts failed: %w", err)
	}
	defer rows.Close()

	// Find the target account and check if already default
	var targetAccount *entity.BankAccount
	var existingDefaultID *uuid.UUID

	for rows.Next() {
		ba, scanErr := r.scanRow(rows)
		if scanErr != nil {
			return scanErr
		}
		if ba.ID == accountID {
			targetAccount = ba
		}
		if ba.IsDefault {
			existingDefaultID = &ba.ID
		}
	}

	if rows.Err() != nil {
		return fmt.Errorf("bank account: scan accounts failed: %w", rows.Err())
	}

	// Verify target account exists
	if targetAccount == nil {
		return fmt.Errorf("bank account: not found or not active for seller %s", sellerID)
	}

	// If already default, nothing to do
	if targetAccount.IsDefault {
		return nil
	}

	// Unset any existing default for this seller
	now := time.Now()
	if existingDefaultID != nil {
		_, err = tx.Exec(ctx, `
			UPDATE bank_accounts
			SET is_default = false, updated_at = $1
			WHERE id = $2
		`, now, *existingDefaultID)
		if err != nil {
			return fmt.Errorf("bank account: unset existing default failed: %w", err)
		}
	}

	// Set the new account as default
	_, err = tx.Exec(ctx, `
		UPDATE bank_accounts
		SET is_default = true, updated_at = $1
		WHERE id = $2
	`, now, accountID)
	if err != nil {
		return fmt.Errorf("bank account: set default failed: %w", err)
	}

	return nil
}

// SoftDeleteBankAccount soft deletes a bank account.
// Uses FOR UPDATE to prevent concurrent modifications.
// Returns error if:
// - Account is already deleted
// - Active withdrawals exist for the seller in REQUESTED or PROCESSING status
func (r *BankAccountRepository) SoftDeleteBankAccount(
	ctx context.Context,
	tx db.Tx,
	accountID uuid.UUID,
	sellerID uuid.UUID,
) error {
	// Lock the account first
	var ba entity.BankAccount
	var deletedAt *time.Time

	err := tx.QueryRow(ctx, `
		SELECT id, user_id, bank_name, bank_code, account_number, account_holder_name,
		       is_default, status, deleted_at, created_at, updated_at
		FROM bank_accounts
		WHERE id = $1 AND user_id = $2
		FOR UPDATE
	`, accountID, sellerID).Scan(
		&ba.ID, &ba.UserID, &ba.BankName, &ba.BankCode, &ba.AccountNumber, &ba.AccountHolderName,
		&ba.IsDefault, &ba.Status, &deletedAt, &ba.CreatedAt, &ba.UpdatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return fmt.Errorf("bank account: not found for seller %s", sellerID)
		}
		return fmt.Errorf("bank account: lock failed: %w", err)
	}

	ba.DeletedAt = deletedAt

	// Check if already deleted
	if ba.Status == entity.StatusDeleted {
		return fmt.Errorf("bank account: already deleted")
	}

	// Check for active withdrawals BEFORE deleting
	// This prevents deletion while a withdrawal is in progress
	var activeWithdrawalCount int
	err = tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM withdrawals
		WHERE seller_id = $1
		  AND status IN ('REQUESTED', 'PROCESSING')
	`, sellerID).Scan(&activeWithdrawalCount)
	if err != nil {
		return fmt.Errorf("bank account: check active withdrawals failed: %w", err)
	}

	if activeWithdrawalCount > 0 {
		return fmt.Errorf("bank account: cannot delete while %d active withdrawal(s) exist", activeWithdrawalCount)
	}

	// Perform soft delete
	now := time.Now()
	_, err = tx.Exec(ctx, `
		UPDATE bank_accounts
		SET status = 'deleted', is_default = false, deleted_at = $1, updated_at = $2
		WHERE id = $3
	`, now, now, accountID)
	if err != nil {
		return fmt.Errorf("bank account: soft delete failed: %w", err)
	}

	return nil
}

// PendingReviewItem is the admin review-queue projection for one bank account.
// Identity fields come from the canonical KYC row and public profile; they are
// read-only context for the manual admin comparison.
type PendingReviewItem struct {
	entity.BankAccount
	FullName  string
	KYCStatus string
	Username  string
}

// GetByIDForUpdate locks a bank account row for admin review.
func (r *BankAccountRepository) GetByIDForUpdate(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (*entity.BankAccount, error) {
	var ba entity.BankAccount
	var deletedAt *time.Time
	err := tx.QueryRow(ctx, `
		SELECT id, user_id, bank_name, bank_code, account_number, account_holder_name,
		       is_default, status, deleted_at, created_at, updated_at
		FROM bank_accounts
		WHERE id = $1
		FOR UPDATE
	`, id).Scan(
		&ba.ID, &ba.UserID, &ba.BankName, &ba.BankCode, &ba.AccountNumber, &ba.AccountHolderName,
		&ba.IsDefault, &ba.Status, &deletedAt, &ba.CreatedAt, &ba.UpdatedAt,
	)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("bank account: not found")
		}
		return nil, fmt.Errorf("bank account: lock failed: %w", err)
	}
	ba.DeletedAt = deletedAt
	return &ba, nil
}

// UpdateStatusWithCheck performs a compare-and-set status transition.
func (r *BankAccountRepository) UpdateStatusWithCheck(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
	expected entity.Status,
	next entity.Status,
) (int64, error) {
	result, err := tx.Exec(ctx, `
		UPDATE bank_accounts
		SET status = $1, updated_at = $2
		WHERE id = $3 AND status = $4 AND deleted_at IS NULL
	`, next, time.Now(), id, expected)
	if err != nil {
		return 0, fmt.Errorf("bank account: update status failed: %w", err)
	}
	return result.RowsAffected(), nil
}

// ResetApprovedBankAccountsForUserTx returns every admin-approved bank account
// of userID to pending_review. It is used atomically when the canonical KYC
// legal name changes, invalidating prior holder-name approvals. Only rows with
// status='approved' are changed; rejected, pending_review, deleted, and other
// users' rows are untouched.
func (r *BankAccountRepository) ResetApprovedBankAccountsForUserTx(
	ctx context.Context,
	tx db.Tx,
	userID uuid.UUID,
) (int64, error) {
	result, err := tx.Exec(ctx, `
		UPDATE bank_accounts
		SET status = 'pending_review', updated_at = $2
		WHERE user_id = $1 AND status = 'approved'
	`, userID, time.Now())
	if err != nil {
		return 0, fmt.Errorf("bank account: reset approved accounts failed: %w", err)
	}
	return result.RowsAffected(), nil
}

// ListPendingReview returns non-deleted pending accounts for admin review,
// joined with canonical KYC legal name and public username.
func (r *BankAccountRepository) ListPendingReview(
	ctx context.Context,
	tx db.Tx,
	limit, offset int,
) ([]*PendingReviewItem, error) {
	rows, err := tx.Query(ctx, `
		SELECT ba.id, ba.user_id, ba.bank_name, ba.bank_code, ba.account_number,
		       ba.account_holder_name, ba.is_default, ba.status, ba.deleted_at,
		       ba.created_at, ba.updated_at,
		       COALESCE(uv.full_name, ''), COALESCE(uv.status::text, ''), COALESCE(up.username, '')
		FROM bank_accounts ba
		LEFT JOIN user_verifications uv ON uv.user_id = ba.user_id
		LEFT JOIN user_profiles up ON up.user_id = ba.user_id
		WHERE ba.deleted_at IS NULL
		  AND ba.status = 'pending_review'
		ORDER BY ba.created_at ASC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("bank account: list pending review failed: %w", err)
	}
	defer rows.Close()

	var items []*PendingReviewItem
	for rows.Next() {
		var item PendingReviewItem
		var deletedAt *time.Time
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.BankName, &item.BankCode, &item.AccountNumber,
			&item.AccountHolderName, &item.IsDefault, &item.Status, &deletedAt,
			&item.CreatedAt, &item.UpdatedAt,
			&item.FullName, &item.KYCStatus, &item.Username,
		); err != nil {
			return nil, fmt.Errorf("bank account: scan pending review failed: %w", err)
		}
		item.DeletedAt = deletedAt
		items = append(items, &item)
	}
	if rows.Err() != nil {
		return nil, fmt.Errorf("bank account: pending review rows failed: %w", rows.Err())
	}
	return items, nil
}

// CountPendingReview returns the total pending-review account count.
func (r *BankAccountRepository) CountPendingReview(
	ctx context.Context,
	tx db.Tx,
) (int, error) {
	var total int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM bank_accounts
		WHERE deleted_at IS NULL AND status = 'pending_review'
	`).Scan(&total); err != nil {
		return 0, fmt.Errorf("bank account: count pending review failed: %w", err)
	}
	return total, nil
}

// scanOne scans a single bank account from a query.
func (r *BankAccountRepository) scanOne(
	ctx context.Context,
	tx db.Tx,
	query string,
	args ...interface{},
) (*entity.BankAccount, error) {
	var ba entity.BankAccount
	var deletedAt *time.Time

	err := tx.QueryRow(ctx, query, args...).Scan(
		&ba.ID, &ba.UserID, &ba.BankName, &ba.BankCode, &ba.AccountNumber, &ba.AccountHolderName,
		&ba.IsDefault, &ba.Status, &deletedAt, &ba.CreatedAt, &ba.UpdatedAt,
	)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, fmt.Errorf("bank account: not found")
		}
		return nil, fmt.Errorf("bank account: scan failed: %w", err)
	}

	ba.DeletedAt = deletedAt
	return &ba, nil
}

// scanRow scans a bank account from a row.
func (r *BankAccountRepository) scanRow(rows pgx.Rows) (*entity.BankAccount, error) {
	var ba entity.BankAccount
	var deletedAt *time.Time

	// rows implements the same scanning interface as tx
	err := rows.Scan(
		&ba.ID, &ba.UserID, &ba.BankName, &ba.BankCode, &ba.AccountNumber, &ba.AccountHolderName,
		&ba.IsDefault, &ba.Status, &deletedAt, &ba.CreatedAt, &ba.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("bank account: scan row failed: %w", err)
	}

	ba.DeletedAt = deletedAt
	return &ba, nil
}
