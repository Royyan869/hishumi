package entity

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Status represents the canonical bank-account lifecycle.
// Values MUST match database bank_account_status_enum exactly.
type Status string

const (
	// StatusPendingReview is the mandatory initial state for every new account.
	StatusPendingReview Status = "pending_review"
	// StatusApproved means an admin manually approved the account for withdrawal.
	StatusApproved Status = "approved"
	// StatusRejected means an admin rejected the account for withdrawal.
	StatusRejected Status = "rejected"
	// StatusDeleted indicates the account has been soft-deleted by the owner.
	StatusDeleted Status = "deleted"
)

// BankAccount represents a user's bank account for withdrawals.
type BankAccount struct {
	ID                uuid.UUID
	UserID            uuid.UUID
	BankName          string
	BankCode          string // Canonical bank code for payout rail integration (e.g., "BCA", "BNI")
	AccountNumber     string
	AccountHolderName string
	IsDefault         bool
	Status            Status
	DeletedAt         *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// NewBankAccount creates a new bank account in pending_review state.
// Admin approval is required before the account may be used for withdrawal.
func NewBankAccount(
	userID uuid.UUID,
	bankName string,
	bankCode string,
	accountNumber string,
	accountHolderName string,
) (*BankAccount, error) {
	if userID == uuid.Nil {
		return nil, fmt.Errorf("bank account: user_id cannot be empty")
	}
	if bankName == "" {
		return nil, fmt.Errorf("bank account: bank_name cannot be empty")
	}
	if bankCode == "" {
		return nil, fmt.Errorf("bank account: bank_code cannot be empty")
	}
	if accountNumber == "" {
		return nil, fmt.Errorf("bank account: account_number cannot be empty")
	}
	if accountHolderName == "" {
		return nil, fmt.Errorf("bank account: account_holder_name cannot be empty")
	}

	now := time.Now()
	return &BankAccount{
		ID:                uuid.New(),
		UserID:            userID,
		BankName:          bankName,
		BankCode:          bankCode,
		AccountNumber:     accountNumber,
		AccountHolderName: accountHolderName,
		IsDefault:         false,
		Status:            StatusPendingReview,
		DeletedAt:         nil,
		CreatedAt:         now,
		UpdatedAt:         now,
	}, nil
}
