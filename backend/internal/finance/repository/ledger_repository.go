package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// LedgerRepository handles double-entry ledger operations.
type LedgerRepository interface {
	// CreateTransaction creates a new ledger transaction with its entries.
	//
	// Idempotency: the idempotency key denotes exactly one canonical
	// payload. A repeat with the same key AND the same canonical payload
	// returns (false, <authoritative transaction id>, nil) without writing.
	// The same key with a different payload returns (false, uuid.Nil,
	// *IdempotencyConflictError) and writes nothing.
	//
	// Double-entry invariant: Σ(entries) must equal zero.
	CreateTransaction(
		ctx context.Context,
		tx db.Tx,
		idempotencyKey string,
		referenceType string,
		referenceID uuid.UUID,
		orderID *uuid.UUID,
		paymentID *uuid.UUID,
		entries []Entry,
	) (created bool, transactionID uuid.UUID, err error)

	// GetAccountBalance retrieves the current balance of an account.
	GetAccountBalance(ctx context.Context, tx db.Tx, accountID uuid.UUID) (money.Money, error)

	// GetAccountBalanceForUpdate retrieves the current balance of an account with FOR UPDATE lock.
	// This MUST be used before balance checks to prevent race conditions.
	GetAccountBalanceForUpdate(ctx context.Context, tx db.Tx, accountID uuid.UUID) (money.Money, error)

	// GetSystemAccountID retrieves a system account by type.
	GetSystemAccountID(ctx context.Context, tx db.Tx, accountType string) (uuid.UUID, error)

	// GetUserAccountID retrieves a user account by type and owner ID.
	GetUserAccountID(ctx context.Context, tx db.Tx, accountType string, userID uuid.UUID) (uuid.UUID, error)

	// GetOrCreateUserAccount retrieves or creates a user account.
	GetOrCreateUserAccount(ctx context.Context, tx db.Tx, accountType string, userID uuid.UUID) (uuid.UUID, error)

	// CountTransactionsByEntityID returns the number of ledger transactions for a given entity ID.
	CountTransactionsByEntityID(ctx context.Context, tx db.Tx, entityID uuid.UUID) (int, error)

	// GetSellerEarningsLedger returns the seller's lifetime earnings and current
	// SELLER_PAYABLE balance. Lifetime earnings = release credits
	// (order_release, partial_refund_release) minus post-release refund debits
	// (refund_reversal). Withdrawal movements are excluded. A seller without a
	// SELLER_PAYABLE account returns zero values, not an error.
	GetSellerEarningsLedger(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (lifetimeEarnings int64, availableBalance int64, err error)
}

// IdempotencyConflictError reports that a ledger transaction already exists
// for the idempotency key but with a different canonical payload.
//
// The existing transaction is authoritative and is never modified. The
// conflicting request writes nothing. DifferingFields names the canonical
// payload components that diverge (a subset of: reference_type,
// reference_id, order_id, payment_id, total_debit, total_credit, entries).
// Use errors.As to detect it; it must never be swallowed as success.
type IdempotencyConflictError struct {
	IdempotencyKey  string
	ReferenceType   string
	ReferenceID     uuid.UUID
	DifferingFields []string
}

func (e *IdempotencyConflictError) Error() string {
	return fmt.Sprintf("ledger: idempotency key %q already maps to a different transaction (type=%s ref=%s differs on: %s)",
		e.IdempotencyKey, e.ReferenceType, e.ReferenceID.String(), strings.Join(e.DifferingFields, ","))
}

// Entry represents a single ledger entry.
// Positive amount = debit
// Negative amount = credit
type Entry struct {
	AccountID uuid.UUID
	Amount    money.Money
}

// Constants for system account types — re-exported aliases of the canonical
// values defined in package finance (internal/finance/account_types.go).
//
// SINGLE SOURCE OF TRUTH (TASK 40): financial_accounts.account_type values
// are stored as canonical UPPERCASE enum-style strings ("GATEWAY_CLEARING",
// "SELLER_PAYABLE", …). The bootstrap inserts uppercase; every lookup must
// query with uppercase. Earlier copies of this block held lowercase string
// literals which silently broke any GetSystemAccountID call routed through
// these symbols. Do NOT reintroduce lowercase string literals here.
const (
	AccountGatewayClearing        = finance.AccountGatewayClearing
	AccountSellerPayable          = finance.AccountSellerPayable
	AccountBuyerRefundable        = finance.AccountBuyerRefundable
	AccountPlatformRevenue        = finance.AccountPlatformRevenue
	AccountBankSettlement         = finance.AccountBankSettlement
	AccountPromotionCredit        = finance.AccountPromotionCredit
	AccountPromotionAllocation    = finance.AccountPromotionAllocation
	AccountPromotionRefundPending = finance.AccountPromotionRefundPending
)
