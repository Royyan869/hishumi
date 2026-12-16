package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerrepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/jackc/pgx/v5"
)

// LedgerRepository handles double-entry ledger operations using pgx-based DB layer.
// It enforces idempotency via unique constraint and double-entry accounting.
type LedgerRepository struct {
	// No DB field needed - repository uses db.Tx passed as parameter
	// This follows the spec: domain only knows db.Tx interface
}

// NewLedgerRepository creates a new LedgerRepository.
func NewLedgerRepository() *LedgerRepository {
	return &LedgerRepository{}
}

// CreateTransaction creates a new ledger transaction with its entries.
//
// Idempotency: the idempotency key denotes exactly one canonical payload.
//   - Same key + same payload  → (false, <authoritative id>, nil). Nothing
//     is written; no balance moves.
//   - Same key + different payload → (false, uuid.Nil,
//     *ledgerepo.IdempotencyConflictError). Nothing is written.
//
// The INSERT uses ON CONFLICT (idempotency_key) DO NOTHING, so a raced
// insert never raises 23505 and never aborts the caller's transaction. On a
// lost race the winning row is re-selected in the same (still healthy)
// transaction and compared before returning.
//
// Double-entry invariant: Σ(entries) must equal zero.
// Panics if the transaction is unbalanced.
//
// This method MUST be called within a transaction for atomicity:
//
//	db.WithTx(ctx, func(tx db.Tx) error {
//	    _, _, err := repo.CreateTransaction(ctx, tx, idempotencyKey, referenceType, referenceID, orderID, paymentID, entries)
//	    return err
//	})
func (r *LedgerRepository) CreateTransaction(
	ctx context.Context,
	tx db.Tx,
	idempotencyKey string,
	referenceType string,
	referenceID uuid.UUID,
	orderID *uuid.UUID,
	paymentID *uuid.UUID,
	entries []ledgerrepo.Entry,
) (bool, uuid.UUID, error) {
	// Validate entries
	if len(entries) == 0 {
		return false, uuid.Nil, fmt.Errorf("ledger: at least one entry required")
	}

	// Step 1: Validate balanced transaction (Σ(debit) = Σ(credit))
	// In our model: positive = debit, negative = credit
	// So Σ(all amounts) must equal zero
	total := money.Zero()
	var totalDebit, totalCredit int64
	for _, entry := range entries {
		total = total.Add(entry.Amount)
		if entry.Amount.Int64() > 0 {
			totalDebit += entry.Amount.Int64()
		} else {
			totalCredit += -entry.Amount.Int64()
		}
	}
	if !total.IsZero() {
		panic(fmt.Sprintf("ledger: unbalanced transaction, total=%d", total.Int64()))
	}

	// Collect unique account IDs
	accountIDs := make([]uuid.UUID, 0, len(entries))
	seen := make(map[uuid.UUID]bool)
	for _, entry := range entries {
		if !seen[entry.AccountID] {
			accountIDs = append(accountIDs, entry.AccountID)
			seen[entry.AccountID] = true
		}
	}

	// CRITICAL: Sort account IDs BEFORE locking to prevent deadlock
	// When concurrent transactions lock accounts in the same order,
	// deadlock cannot occur. This is essential for high concurrency.
	sort.Slice(accountIDs, func(i, j int) bool {
		return accountIDs[i].String() < accountIDs[j].String()
	})

	// Canonical request payload: entry order is irrelevant, so normalize to
	// a sorted multiset of (account, signed amount) for comparison.
	want := canonicalSignedEntries(entries)

	// Step 2: Idempotency check — load the authoritative row when the key
	// exists and compare its canonical payload against this request.
	stored, err := loadLedgerTransaction(ctx, tx, idempotencyKey)
	if err != nil {
		return false, uuid.Nil, fmt.Errorf("ledger: idempotency check failed: %w", err)
	}
	if stored != nil {
		return resolveKeyHit(idempotencyKey, referenceType, referenceID, orderID, paymentID, totalDebit, totalCredit, want, stored)
	}

	// Step 3: Create ledger transaction record. ON CONFLICT DO NOTHING
	// keeps the transaction healthy on a lost race: no 23505 is raised, so
	// the caller's tx is never aborted by this statement.
	transactionID := uuid.New()
	now := time.Now().Unix()

	tag, err := tx.Exec(ctx, `
		INSERT INTO ledger_transactions (id, idempotency_key, reference_type, reference_id, order_id, payment_id, total_debit, total_credit, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (idempotency_key) DO NOTHING
	`, transactionID, idempotencyKey, referenceType, referenceID, orderID, paymentID,
		totalDebit, totalCredit, now)

	if err != nil {
		return false, uuid.Nil, fmt.Errorf("ledger: insert transaction failed: %w", err)
	}

	if tag.RowsAffected() == 0 {
		// Lost the insert race: re-select the winner in this same (still
		// healthy) transaction and compare before returning.
		stored, err := loadLedgerTransaction(ctx, tx, idempotencyKey)
		if err != nil {
			return false, uuid.Nil, fmt.Errorf("ledger: lost race, winner re-select failed: %w", err)
		}
		if stored == nil {
			return false, uuid.Nil, fmt.Errorf("ledger: lost race but no winner row for key %s", idempotencyKey)
		}
		return resolveKeyHit(idempotencyKey, referenceType, referenceID, orderID, paymentID, totalDebit, totalCredit, want, stored)
	}

	// Step 4: Lock accounts with FOR UPDATE
	// This prevents concurrent modifications to the same accounts
	rows, err := tx.Query(ctx, `
		SELECT id, balance FROM financial_accounts
		WHERE id = ANY($1)
		FOR UPDATE
	`, accountIDs)

	if err != nil {
		return false, uuid.Nil, fmt.Errorf("ledger: lock accounts failed: %w", err)
	}
	defer rows.Close()

	// Load account balances
	accountBalances := make(map[uuid.UUID]int64)
	for rows.Next() {
		var id uuid.UUID
		var balance int64
		if err := rows.Scan(&id, &balance); err != nil {
			return false, uuid.Nil, fmt.Errorf("ledger: scan account failed: %w", err)
		}
		accountBalances[id] = balance
	}

	if err := rows.Err(); err != nil {
		return false, uuid.Nil, fmt.Errorf("ledger: iterate accounts failed: %w", err)
	}

	// Verify all accounts exist
	if len(accountBalances) != len(accountIDs) {
		return false, uuid.Nil, fmt.Errorf("ledger: some accounts not found: expected %d, found %d",
			len(accountIDs), len(accountBalances))
	}

	// Step 4b: Load account types for account-aware balance calculation.
	// CANONICAL SIGN ARCHITECTURE: Asset/Expense accounts increase with DR;
	// Liability/Revenue/Equity accounts increase with CR.
	accountTypes := make(map[uuid.UUID]string)
	for accountID := range accountBalances {
		var acctType string
		if err := tx.QueryRow(ctx, `
			SELECT account_type FROM financial_accounts WHERE id = $1;
		`, accountID).Scan(&acctType); err != nil {
			return false, uuid.Nil, fmt.Errorf("ledger: get account type failed for %s: %w", accountID, err)
		}
		accountTypes[accountID] = acctType
	}

	// Step 5: Update account balances and create ledger entries
	for _, entry := range entries {
		// CANONICAL BALANCE FORMULA:
		// Asset/Expense: newBalance = oldBalance + entry.Amount (DR increases)
		// Liability/Revenue/Equity: newBalance = oldBalance - entry.Amount (CR increases)
		oldBalance := accountBalances[entry.AccountID]
		var newBalance int64
		if finance.AccountClassOf(accountTypes[entry.AccountID]).DebitIncreasesBalance() {
			newBalance = oldBalance + entry.Amount.Int64()
		} else {
			newBalance = oldBalance - entry.Amount.Int64()
		}

		// Update account balance
		_, err = tx.Exec(ctx, `
			UPDATE financial_accounts
			SET balance = $1, updated_at = NOW()
			WHERE id = $2
		`, newBalance, entry.AccountID)

		if err != nil {
			return false, uuid.Nil, fmt.Errorf("ledger: update balance failed for account %s: %w",
				entry.AccountID, err)
		}

		// Insert ledger entry
		entryID := uuid.New()
		entryType := "debit"
		amount := entry.Amount.Int64()
		if amount < 0 {
			entryType = "credit"
			amount = -amount // Store as positive for entries
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO ledger_entries (id, transaction_id, account_id, entry_type, amount, balance_after, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, entryID, transactionID, entry.AccountID, entryType, amount, newBalance, now)

		if err != nil {
			return false, uuid.Nil, fmt.Errorf("ledger: insert entry failed: %w", err)
		}

		// Update local balance for subsequent entries to same account
		accountBalances[entry.AccountID] = newBalance
	}

	return true, transactionID, nil
}

// storedLedgerTransaction is the canonical persisted payload for one
// idempotency key: header fields plus the normalized entry multiset.
type storedLedgerTransaction struct {
	id            uuid.UUID
	referenceType string
	referenceID   uuid.UUID
	orderID       *uuid.UUID
	paymentID     *uuid.UUID
	totalDebit    int64
	totalCredit   int64
	entries       []signedLedgerEntry
}

// signedLedgerEntry is one normalized entry: positive amount = debit,
// negative amount = credit.
type signedLedgerEntry struct {
	accountID uuid.UUID
	amount    int64
}

// canonicalSignedEntries normalizes request entries to a sorted multiset so
// entry order never affects payload identity.
func canonicalSignedEntries(entries []ledgerrepo.Entry) []signedLedgerEntry {
	out := make([]signedLedgerEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, signedLedgerEntry{accountID: e.AccountID, amount: e.Amount.Int64()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].accountID != out[j].accountID {
			return out[i].accountID.String() < out[j].accountID.String()
		}
		return out[i].amount < out[j].amount
	})
	return out
}

// loadLedgerTransaction reads the canonical persisted payload for a key.
// Returns (nil, nil) when no row exists. The caller's transaction is never
// modified, so this is safe to call on any path including after ON CONFLICT
// skips an insert.
func loadLedgerTransaction(ctx context.Context, tx db.Tx, idempotencyKey string) (*storedLedgerTransaction, error) {
	var stored storedLedgerTransaction
	var orderID, paymentID *uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id, reference_type, reference_id, order_id, payment_id, total_debit, total_credit
		FROM ledger_transactions
		WHERE idempotency_key = $1
	`, idempotencyKey).Scan(
		&stored.id, &stored.referenceType, &stored.referenceID, &orderID, &paymentID,
		&stored.totalDebit, &stored.totalCredit,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	stored.orderID, stored.paymentID = orderID, paymentID

	rows, err := tx.Query(ctx, `
		SELECT account_id, entry_type, amount
		FROM ledger_entries
		WHERE transaction_id = $1
	`, stored.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var accountID uuid.UUID
		var entryType string
		var amount int64
		if err := rows.Scan(&accountID, &entryType, &amount); err != nil {
			return nil, err
		}
		signed := amount
		if entryType == "credit" {
			signed = -amount
		}
		stored.entries = append(stored.entries, signedLedgerEntry{accountID: accountID, amount: signed})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(stored.entries, func(i, j int) bool {
		if stored.entries[i].accountID != stored.entries[j].accountID {
			return stored.entries[i].accountID.String() < stored.entries[j].accountID.String()
		}
		return stored.entries[i].amount < stored.entries[j].amount
	})
	return &stored, nil
}

// resolveKeyHit compares the request's canonical payload against the stored
// authoritative transaction: identical → replay (false, id, nil) with no
// write; divergent → typed conflict, nothing written, transaction untouched.
func resolveKeyHit(
	idempotencyKey, referenceType string,
	referenceID uuid.UUID,
	orderID, paymentID *uuid.UUID,
	totalDebit, totalCredit int64,
	want []signedLedgerEntry,
	stored *storedLedgerTransaction,
) (bool, uuid.UUID, error) {
	var differing []string
	if stored.referenceType != referenceType {
		differing = append(differing, "reference_type")
	}
	if stored.referenceID != referenceID {
		differing = append(differing, "reference_id")
	}
	if !equalNullableUUID(stored.orderID, orderID) {
		differing = append(differing, "order_id")
	}
	if !equalNullableUUID(stored.paymentID, paymentID) {
		differing = append(differing, "payment_id")
	}
	if stored.totalDebit != totalDebit || stored.totalCredit != totalCredit {
		differing = append(differing, "totals")
	}
	if len(stored.entries) != len(want) {
		differing = append(differing, "entries")
	} else {
		for i := range want {
			if stored.entries[i] != want[i] {
				differing = append(differing, "entries")
				break
			}
		}
	}
	if len(differing) > 0 {
		return false, uuid.Nil, &ledgerrepo.IdempotencyConflictError{
			IdempotencyKey:  idempotencyKey,
			ReferenceType:   referenceType,
			ReferenceID:     referenceID,
			DifferingFields: differing,
		}
	}
	return false, stored.id, nil
}

func equalNullableUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// GetAccountBalance retrieves the current balance of an account.
func (r *LedgerRepository) GetAccountBalance(
	ctx context.Context,
	tx db.Tx,
	accountID uuid.UUID,
) (money.Money, error) {
	var balance int64
	err := tx.QueryRow(ctx, `
		SELECT balance FROM financial_accounts WHERE id = $1
	`, accountID).Scan(&balance)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return money.Zero(), fmt.Errorf("ledger: account not found: %s", accountID)
		}
		return money.Zero(), fmt.Errorf("ledger: get balance failed: %w", err)
	}

	return money.New(balance), nil
}

// GetAccountBalanceForUpdate retrieves the current balance of an account with FOR UPDATE lock.
// This MUST be used before balance checks to prevent race conditions.
// The lock is held until the transaction commits or rolls back.
func (r *LedgerRepository) GetAccountBalanceForUpdate(
	ctx context.Context,
	tx db.Tx,
	accountID uuid.UUID,
) (money.Money, error) {
	var balance int64
	err := tx.QueryRow(ctx, `
		SELECT balance FROM financial_accounts WHERE id = $1 FOR UPDATE
	`, accountID).Scan(&balance)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return money.Zero(), fmt.Errorf("ledger: account not found: %s", accountID)
		}
		return money.Zero(), fmt.Errorf("ledger: get balance for update failed: %w", err)
	}

	return money.New(balance), nil
}

// GetSystemAccountID retrieves a system account by type.
func (r *LedgerRepository) GetSystemAccountID(
	ctx context.Context,
	tx db.Tx,
	accountType string,
) (uuid.UUID, error) {
	var accountID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id FROM financial_accounts
		WHERE account_type = $1 AND user_id IS NULL
	`, accountType).Scan(&accountID)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return uuid.Nil, fmt.Errorf("ledger: system account not found: type=%s", accountType)
		}
		return uuid.Nil, fmt.Errorf("ledger: get system account failed: %w", err)
	}

	return accountID, nil
}

// GetUserAccountID retrieves a user account by type and owner ID.
func (r *LedgerRepository) GetUserAccountID(
	ctx context.Context,
	tx db.Tx,
	accountType string,
	userID uuid.UUID,
) (uuid.UUID, error) {
	var accountID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2
	`, accountType, userID).Scan(&accountID)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return uuid.Nil, fmt.Errorf("ledger: user account not found: type=%s, user_id=%s",
				accountType, userID)
		}
		return uuid.Nil, fmt.Errorf("ledger: get user account failed: %w", err)
	}

	return accountID, nil
}

// GetOrCreateUserAccount retrieves or creates a user account.
func (r *LedgerRepository) GetOrCreateUserAccount(
	ctx context.Context,
	tx db.Tx,
	accountType string,
	userID uuid.UUID,
) (uuid.UUID, error) {
	// Try to get existing account first
	accountID, err := r.GetUserAccountID(ctx, tx, accountType, userID)
	if err == nil {
		return accountID, nil
	}

	// If error is "not found", create new account. ON CONFLICT DO NOTHING
	// keeps the transaction healthy on a lost race: no 23505 is raised, so
	// the re-select below runs in a live transaction.
	errStr := err.Error()
	if contains(errStr, "not found") {
		newID := uuid.New()
		tag, err := tx.Exec(ctx, `
			INSERT INTO financial_accounts (id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), NOW())
			ON CONFLICT (user_id, account_type) WHERE user_id IS NOT NULL AND account_type <> 'PROMOTION_ALLOCATION' DO NOTHING
		`, newID, userID, accountType, 0, "IDR", accountType+" Account", true)

		if err != nil {
			return uuid.Nil, fmt.Errorf("ledger: create account failed: %w", err)
		}
		if tag.RowsAffected() == 0 {
			// Concurrent insert won the race — return the winner.
			return r.GetUserAccountID(ctx, tx, accountType, userID)
		}
		return newID, nil
	}

	return uuid.Nil, err
}

// GetHolderAccountID retrieves a holder-scoped user account by account type,
// owner and holder. Holder-scoped rows (e.g. PROMOTION_ALLOCATION per
// promotion contract) are unique on (user_id, account_type, holder_id) via
// uniq_financial_accounts_promotion_allocation_holder.
func (r *LedgerRepository) GetHolderAccountID(
	ctx context.Context,
	tx db.Tx,
	accountType string,
	userID uuid.UUID,
	holderID uuid.UUID,
) (uuid.UUID, error) {
	var accountID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT id FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2 AND holder_id = $3
	`, accountType, userID, holderID).Scan(&accountID)

	if err != nil {
		if err.Error() == "no rows in result set" {
			return uuid.Nil, fmt.Errorf("ledger: holder account not found: type=%s, user_id=%s, holder_id=%s",
				accountType, userID, holderID)
		}
		return uuid.Nil, fmt.Errorf("ledger: get holder account failed: %w", err)
	}

	return accountID, nil
}

// GetOrCreateHolderAccount retrieves or creates a holder-scoped user account.
// The holder scope (holderType + holderID) is REQUIRED and immutable for the
// account's lifetime; it is enforced at the DB level by the
// financial_accounts_promotion_scope_check CHECK constraint.
func (r *LedgerRepository) GetOrCreateHolderAccount(
	ctx context.Context,
	tx db.Tx,
	accountType string,
	holderType string,
	userID uuid.UUID,
	holderID uuid.UUID,
) (uuid.UUID, error) {
	// Try to get existing account first
	accountID, err := r.GetHolderAccountID(ctx, tx, accountType, userID, holderID)
	if err == nil {
		return accountID, nil
	}

	// If error is "not found", create new account. ON CONFLICT DO NOTHING
	// keeps the transaction healthy on a lost race: no 23505 is raised, so
	// the re-select below runs in a live transaction.
	errStr := err.Error()
	if contains(errStr, "not found") {
		newID := uuid.New()
		tag, err := tx.Exec(ctx, `
			INSERT INTO financial_accounts (id, user_id, account_type, holder_type, holder_id, balance, currency, name, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW(), NOW())
			ON CONFLICT (user_id, account_type, holder_id) WHERE user_id IS NOT NULL AND account_type = 'PROMOTION_ALLOCATION' AND holder_id IS NOT NULL DO NOTHING
		`, newID, userID, accountType, holderType, holderID, 0, "IDR", accountType+" Account", true)

		if err != nil {
			return uuid.Nil, fmt.Errorf("ledger: create holder account failed: %w", err)
		}
		if tag.RowsAffected() == 0 {
			// Concurrent insert won the race — return the winner.
			return r.GetHolderAccountID(ctx, tx, accountType, userID, holderID)
		}
		return newID, nil
	}

	return uuid.Nil, err
}

// TransactionExistsByKey reports whether a ledger transaction with the given
// idempotency key already exists. Used by FinanceService promotion operations
// to skip balance pre-checks on idempotent replays before CreateTransaction.
// CreateTransaction remains the concurrency-safe authority (UNIQUE on
// idempotency_key); this helper is observability/guard-only.
func (r *LedgerRepository) TransactionExistsByKey(
	ctx context.Context,
	tx db.Tx,
	idempotencyKey string,
) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM ledger_transactions WHERE idempotency_key = $1
		)
	`, idempotencyKey).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("ledger: idempotency key check failed: %w", err)
	}
	return exists, nil
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && findSubstring(s, substr)
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// GetSellerEarningsLedger returns the seller's lifetime earnings and current
// SELLER_PAYABLE balance from the ledger.
//
// CANONICAL DEFINITION:
//   - Lifetime earnings = credits from order_release + partial_refund_release
//     minus debits from refund_reversal on SELLER_PAYABLE.
//   - SELLER EARNINGS FINALITY (Owner decision, final): released earnings are
//     FINAL, so no post-release refund_reversal debit may be created. The
//     debit leg below only describes historical rows, if any; production
//     entry points reject post-release acknowledgements fail-closed.
//   - Withdrawal request debits and withdrawal reject/restore/failure-return
//     credits are NOT earnings; they only move the available balance.
//
// A seller without a SELLER_PAYABLE account is a normal zero snapshot, not an
// error. A database/query error is returned to the caller.
func (r *LedgerRepository) GetSellerEarningsLedger(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
) (int64, int64, error) {
	var lifetimeEarnings, availableBalance int64
	err := tx.QueryRow(ctx, `
		SELECT
			COALESCE(fa.balance, 0) AS available_balance,
			COALESCE((
				SELECT SUM(
					CASE
						WHEN le.entry_type = 'credit'
						 AND lt.reference_type = ANY($2::text[])
							THEN le.amount
						WHEN le.entry_type = 'debit'
						 AND lt.reference_type = ANY($3::text[])
							THEN -le.amount
						ELSE 0
					END
				)
				FROM ledger_entries le
				JOIN ledger_transactions lt ON lt.id = le.transaction_id
				WHERE le.account_id = fa.id
			), 0) AS lifetime_earnings
		FROM (VALUES (1)) AS seed(x)
		LEFT JOIN financial_accounts fa
			ON fa.account_type = $1 AND fa.user_id = $4
	`, finance.AccountSellerPayable,
		finance.SellerPayableEarningsCreditReferenceTypes(),
		finance.SellerPayableEarningsDebitReferenceTypes(),
		sellerID,
	).Scan(&availableBalance, &lifetimeEarnings)
	if err != nil {
		return 0, 0, fmt.Errorf("ledger: seller earnings query failed: %w", err)
	}

	return lifetimeEarnings, availableBalance, nil
}

// Constants for system account types - exported for convenience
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

// CountTransactionsByEntityID returns the number of ledger transactions for a given entity ID.
func (r *LedgerRepository) CountTransactionsByEntityID(
	ctx context.Context,
	tx db.Tx,
	entityID uuid.UUID,
) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM ledger_transactions
		WHERE reference_id = $1
	`, entityID).Scan(&count)

	if err != nil {
		return 0, fmt.Errorf("count transactions by entity id: %w", err)
	}

	return count, nil
}
