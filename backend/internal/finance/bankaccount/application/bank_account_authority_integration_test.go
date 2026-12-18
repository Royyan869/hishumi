//go:build integration

package application

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/bankaccount/entity"
	bankaccountrepo "github.com/hishumi/backend/internal/finance/bankaccount/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/migration"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func setupBankAccountIntegrationService(t *testing.T) (*testdb.TestDB, *BankAccountService, func()) {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	svc := &BankAccountService{
		repo: bankaccountrepo.NewBankAccountRepository(),
		log:  zap.NewNop(),
	}
	return tdb, svc, cleanup
}

func seedBankAccountOwner(t *testing.T, ctx context.Context, tx db.Tx, userID uuid.UUID) {
	t.Helper()

	_, err := tx.Exec(ctx, `
		INSERT INTO users (
			id, firebase_uid, email, account_status, created_at, updated_at, role
		)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, userID, userID.String(), userID.String()+"@example.invalid")
	require.NoError(t, err)
}

func seedBankAccountRow(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
	userID uuid.UUID,
	bankName string,
	bankCode string,
	accountNumber string,
	accountHolder string,
	isDefault bool,
	createdAt time.Time,
) {
	t.Helper()

	_, err := tx.Exec(ctx, `
		INSERT INTO bank_accounts (
			id, user_id, bank_name, bank_code, account_number, account_holder_name,
			is_default, status, deleted_at, created_at, updated_at
		)
		VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, 'pending_review', NULL, $8, $8
		)
	`, id, userID, bankName, bankCode, accountNumber, accountHolder, isDefault, createdAt)
	require.NoError(t, err)
}

func seedActiveWithdrawalRow(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	status string,
) uuid.UUID {
	t.Helper()

	withdrawalID := uuid.New()
	bankAccountID := uuid.New()
	now := time.Now().UTC()
	_, err := tx.Exec(ctx, `
		INSERT INTO bank_accounts (
			id, user_id, bank_name, bank_code, account_number, account_holder_name,
			is_default, status
		) VALUES ($1, $2, 'Bank Central Asia', 'BCA', '1234567890', 'Test Seller', false, 'approved')
	`, bankAccountID, sellerID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `
		INSERT INTO withdrawals (
			id, seller_id, bank_account_id, amount, status, created_at, updated_at, idempotency_key,
			bank_name_snapshot, bank_code_snapshot, account_number_snapshot, account_holder_snapshot,
			external_reference_id, gateway_response, failure_reason, submitted_at, settled_at, retry_count, fee_amount
		)
		VALUES (
			$1, $2, $3, 100000, $4, $5, $5, $6,
			'BCA', 'BCA', '1234567890', 'Test Seller',
			'', '', '', 0, 0, 0, 5000
		)
	`, withdrawalID, sellerID, bankAccountID, status, now, "seed-"+withdrawalID.String())
	require.NoError(t, err)
	return withdrawalID
}

func countActiveDefaultBankAccounts(t *testing.T, ctx context.Context, tx db.Tx, userID uuid.UUID) int64 {
	t.Helper()

	var count int64
	require.NoError(t, tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM bank_accounts
		WHERE user_id = $1
		  AND deleted_at IS NULL
		  AND is_default = true
	`, userID).Scan(&count))
	return count
}

func countSellerBankAccounts(t *testing.T, ctx context.Context, tx db.Tx, userID uuid.UUID) int64 {
	t.Helper()

	var count int64
	require.NoError(t, tx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM bank_accounts
		WHERE user_id = $1
		  AND deleted_at IS NULL
	`, userID).Scan(&count))
	return count
}

func fetchDefaultBankAccountID(t *testing.T, ctx context.Context, tx db.Tx, userID uuid.UUID) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	require.NoError(t, tx.QueryRow(ctx, `
		SELECT id
		FROM bank_accounts
		WHERE user_id = $1
		  AND deleted_at IS NULL
		  AND is_default = true
		LIMIT 1
	`, userID).Scan(&id))
	return id
}

func TestBankAccountPrimaryInvariant_FirstAccountBecomesDefaultAndSecondDoesNotCreateDoublePrimary(t *testing.T) {
	tdb, svc, cleanup := setupBankAccountIntegrationService(t)
	defer cleanup()

	ctx := context.Background()
	sellerID := uuid.New()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		seedBankAccountOwner(t, ctx, tx, sellerID)

		// Default is an EXPLICIT opt-in at creation (canonical contract:
		// NewBankAccount never defaults implicitly). The first account
		// becomes the default by request; a later non-default account must
		// not create a double primary.
		first, err := svc.CreateBankAccount(ctx, tx, CreateBankAccountInput{
			UserID:            sellerID,
			BankName:          "Bank Central Asia",
			BankCode:          "BCA",
			AccountNumber:     "1234567890",
			AccountHolderName: "Seller One",
			IsDefault:         true,
		})
		require.NoError(t, err)
		require.True(t, first.IsDefault)

		second, err := svc.CreateBankAccount(ctx, tx, CreateBankAccountInput{
			UserID:            sellerID,
			BankName:          "Bank Mandiri",
			BankCode:          "MANDIRI",
			AccountNumber:     "9876543210",
			AccountHolderName: "Seller One",
			IsDefault:         false,
		})
		require.NoError(t, err)
		require.False(t, second.IsDefault)

		require.Equal(t, int64(2), countSellerBankAccounts(t, ctx, tx, sellerID))
		require.Equal(t, int64(1), countActiveDefaultBankAccounts(t, ctx, tx, sellerID))
		return nil
	})
	require.NoError(t, err)
}

func TestBankAccountPrimaryInvariant_ConcurrentSetDefaultLeavesAtMostOnePrimary(t *testing.T) {
	tdb, svc, cleanup := setupBankAccountIntegrationService(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	sellerID := uuid.New()
	var firstID uuid.UUID
	var secondID uuid.UUID

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		seedBankAccountOwner(t, ctx, tx, sellerID)

		first, err := svc.CreateBankAccount(ctx, tx, CreateBankAccountInput{
			UserID:            sellerID,
			BankName:          "Bank Central Asia",
			BankCode:          "BCA",
			AccountNumber:     "1234567890",
			AccountHolderName: "Seller One",
			IsDefault:         false,
		})
		require.NoError(t, err)
		firstID = first.ID

		second, err := svc.CreateBankAccount(ctx, tx, CreateBankAccountInput{
			UserID:            sellerID,
			BankName:          "Bank Mandiri",
			BankCode:          "MANDIRI",
			AccountNumber:     "9876543210",
			AccountHolderName: "Seller One",
			IsDefault:         false,
		})
		require.NoError(t, err)
		secondID = second.ID
		return nil
	})
	require.NoError(t, err)

	var wg sync.WaitGroup
	startCh := make(chan struct{})
	errCh := make(chan error, 2)

	for _, accountID := range []uuid.UUID{firstID, secondID} {
		accountID := accountID
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startCh
			errCh <- tdb.WithTx(ctx, func(tx db.Tx) error {
				return svc.SetDefaultBankAccount(ctx, tx, accountID, sellerID)
			})
		}()
	}

	close(startCh)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}

	tx, err := tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)

	require.Equal(t, int64(2), countSellerBankAccounts(t, ctx, tx, sellerID))
	require.Equal(t, int64(1), countActiveDefaultBankAccounts(t, ctx, tx, sellerID))
	defaultID := fetchDefaultBankAccountID(t, ctx, tx, sellerID)
	require.True(t, defaultID == firstID || defaultID == secondID)
}

// TestBankAccountMutations_RejectOtherUserAndBlockActiveWithdrawals proves the
// ownership guards on every supported mutating operation and the active-
// withdrawal block on delete. The service contract has no UpdateBankAccount
// (account detail edits are delete + recreate), so the mutating surface is
// SetDefault + Delete.
func TestBankAccountMutations_RejectOtherUserAndBlockActiveWithdrawals(t *testing.T) {
	tdb, svc, cleanup := setupBankAccountIntegrationService(t)
	defer cleanup()

	ctx := context.Background()
	sellerID := uuid.New()
	otherSellerID := uuid.New()
	accountID := uuid.New()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		seedBankAccountOwner(t, ctx, tx, sellerID)
		seedBankAccountOwner(t, ctx, tx, otherSellerID)
		seedBankAccountRow(t, ctx, tx, accountID, sellerID, "Bank Central Asia", "BCA", "1234567890", "Seller One", true, time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC))
		return nil
	})
	require.NoError(t, err)

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		err := svc.SetDefaultBankAccount(ctx, tx, accountID, otherSellerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "does not belong to seller")

		// The delete path's ownership guard hides non-owned rows entirely.
		err = svc.DeleteBankAccount(ctx, tx, accountID, otherSellerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "not found for seller")

		seedActiveWithdrawalRow(t, ctx, tx, sellerID, "REQUESTED")

		err = svc.DeleteBankAccount(ctx, tx, accountID, sellerID)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot delete while 1 active withdrawal(s) exist")
		return nil
	})
	require.NoError(t, err)
}

// TestBankAccountSetDefault_MutatesExistingRowWithoutCreatingNewOne proves the
// supported mutation path (SetDefault) mutates the existing rows in place —
// the default flag flips on the SAME rows and no new bank_accounts row is
// created.
func TestBankAccountSetDefault_MutatesExistingRowWithoutCreatingNewOne(t *testing.T) {
	tdb, svc, cleanup := setupBankAccountIntegrationService(t)
	defer cleanup()

	ctx := context.Background()
	sellerID := uuid.New()
	accountID := uuid.New()
	secondID := uuid.New()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		seedBankAccountOwner(t, ctx, tx, sellerID)
		seedBankAccountRow(t, ctx, tx, accountID, sellerID, "Bank Central Asia", "BCA", "1234567890", "Seller One", true, time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC))
		seedBankAccountRow(t, ctx, tx, secondID, sellerID, "Bank Mandiri", "MANDIRI", "9876543210", "Seller One", false, time.Date(2026, 8, 2, 10, 0, 0, 0, time.UTC))
		return nil
	})
	require.NoError(t, err)

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		before := countSellerBankAccounts(t, ctx, tx, sellerID)
		require.Equal(t, int64(2), before)
		require.Equal(t, accountID, fetchDefaultBankAccountID(t, ctx, tx, sellerID))

		require.NoError(t, svc.SetDefaultBankAccount(ctx, tx, secondID, sellerID))

		after := countSellerBankAccounts(t, ctx, tx, sellerID)
		require.Equal(t, int64(2), after, "SetDefault must mutate in place, never create a row")
		require.Equal(t, secondID, fetchDefaultBankAccountID(t, ctx, tx, sellerID),
			"the default flag must flip to the requested account on the existing row")
		return nil
	})
	require.NoError(t, err)
}

type testReviewAuthorizer struct{ allowed bool }

func (a testReviewAuthorizer) HasCapability(context.Context, uuid.UUID, capability.Capability) (bool, error) {
	return a.allowed, nil
}

type testKYCStatusChecker struct{ approved bool }

func (c testKYCStatusChecker) IsUserVerifiedTx(context.Context, db.Tx, uuid.UUID) (bool, error) {
	return c.approved, nil
}

func TestBankAccountCreate_AlwaysPendingReview(t *testing.T) {
	tdb, svc, cleanup := setupBankAccountIntegrationService(t)
	defer cleanup()
	ctx := context.Background()
	sellerID := uuid.New()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		seedBankAccountOwner(t, ctx, tx, sellerID)
		_, err := tx.Exec(ctx, `
			INSERT INTO user_verifications (id, user_id, status, full_name)
			VALUES ($1, $2, 'approved', 'Seller One')
		`, uuid.New(), sellerID)
		require.NoError(t, err)
		account, err := svc.CreateBankAccount(ctx, tx, CreateBankAccountInput{
			UserID:            sellerID,
			BankName:          "Bank Central Asia",
			BankCode:          "BCA",
			AccountNumber:     "1234567890",
			AccountHolderName: "Seller One",
			IsDefault:         true,
		})
		require.NoError(t, err)
		require.Equal(t, entity.StatusPendingReview, account.Status)
		require.True(t, account.IsDefault)

		var dbStatus string
		require.NoError(t, tx.QueryRow(ctx, `SELECT status::text FROM bank_accounts WHERE id = $1`, account.ID).Scan(&dbStatus))
		require.Equal(t, string(entity.StatusPendingReview), dbStatus)
		return nil
	})
	require.NoError(t, err)
}

func TestBankAccountReview_ManualApproveRejectRules(t *testing.T) {
	tdb, svc, cleanup := setupBankAccountIntegrationService(t)
	defer cleanup()
	ctx := context.Background()
	sellerID := uuid.New()
	adminID := uuid.New()
	otherUserID := uuid.New()
	approvedAccountID := uuid.New()
	rejectedAccountID := uuid.New()
	now := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)

	svc.SetReviewDependencies(
		testKYCStatusChecker{approved: true},
		testReviewAuthorizer{allowed: true},
		nil,
	)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		seedBankAccountOwner(t, ctx, tx, sellerID)
		_, err := tx.Exec(ctx, `
			INSERT INTO user_verifications (id, user_id, status, full_name)
			VALUES ($1, $2, 'approved', 'Seller One')
		`, uuid.New(), sellerID)
		require.NoError(t, err)
		seedBankAccountRow(t, ctx, tx, approvedAccountID, sellerID, "Bank Central Asia", "BCA", "1234567890", "Seller One", true, now)
		seedBankAccountRow(t, ctx, tx, rejectedAccountID, sellerID, "Bank Mandiri", "MANDIRI", "9876543210", "Seller One", false, now)
		return nil
	})
	require.NoError(t, err)

	// Admin review queue exposes canonical KYC identity plus bank account data.
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		items, total, err := svc.ListPendingReview(ctx, tx, 20, 0)
		require.NoError(t, err)
		require.Equal(t, 2, total)
		require.Len(t, items, 2)
		for _, item := range items {
			require.Equal(t, "Seller One", item.FullName)
			require.Equal(t, "approved", item.KYCStatus)
			require.Equal(t, entity.StatusPendingReview, item.Status)
		}
		return nil
	})
	require.NoError(t, err)

	// Unauthorized admin is rejected.
	svc.SetReviewDependencies(testKYCStatusChecker{approved: true}, testReviewAuthorizer{allowed: false}, nil)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.ApproveBankAccount(ctx, tx, adminID, sellerID, approvedAccountID)
	})
	require.ErrorAs(t, err, new(*ErrBankAccountReviewForbidden))

	svc.SetReviewDependencies(testKYCStatusChecker{approved: true}, testReviewAuthorizer{allowed: true}, nil)

	// Self-review is forbidden.
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.ApproveBankAccount(ctx, tx, sellerID, sellerID, approvedAccountID)
	})
	require.ErrorAs(t, err, new(*ErrSelfBankAccountReviewForbidden))

	// Wrong user relation is rejected (account must belong to :user_id).
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.ApproveBankAccount(ctx, tx, adminID, otherUserID, approvedAccountID)
	})
	require.ErrorAs(t, err, new(*ErrBankAccountNotFound))

	// Approval requires approved KYC.
	svc.SetReviewDependencies(testKYCStatusChecker{approved: false}, testReviewAuthorizer{allowed: true}, nil)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.ApproveBankAccount(ctx, tx, adminID, sellerID, approvedAccountID)
	})
	require.ErrorAs(t, err, new(*ErrBankKYCNotApproved))

	// KYC approved: admin can approve one account and reject another.
	svc.SetReviewDependencies(testKYCStatusChecker{approved: true}, testReviewAuthorizer{allowed: true}, nil)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		require.NoError(t, svc.ApproveBankAccount(ctx, tx, adminID, sellerID, approvedAccountID))
		require.NoError(t, svc.RejectBankAccount(ctx, tx, adminID, sellerID, rejectedAccountID, "holder name mismatch"))
		return nil
	})
	require.NoError(t, err)

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		items, err := svc.ListSellerBankAccounts(ctx, tx, sellerID)
		require.NoError(t, err)
		require.Len(t, items, 2)
		statuses := map[uuid.UUID]entity.Status{}
		for _, item := range items {
			statuses[item.ID] = item.Status
		}
		require.Equal(t, entity.StatusApproved, statuses[approvedAccountID])
		require.Equal(t, entity.StatusRejected, statuses[rejectedAccountID])

		// Decisions are terminal for review state.
		err = svc.ApproveBankAccount(ctx, tx, adminID, sellerID, approvedAccountID)
		require.ErrorAs(t, err, new(*ErrBankAccountAlreadyReviewed))
		err = svc.RejectBankAccount(ctx, tx, adminID, sellerID, rejectedAccountID, "again")
		require.ErrorAs(t, err, new(*ErrBankAccountAlreadyReviewed))
		return nil
	})
	require.NoError(t, err)
}

// Canonical baseline convergence: migrations 000001-000225 were consolidated
// into migrations/000001_canonical_schema.up.sql, so the historical repair
// script 000028 no longer exists as a separate file. Its one-time legacy-data
// repair UPDATEs are meaningless from zero (the baseline creates an empty
// table); the enduring invariant - the partial unique index - lives in the
// baseline. This test proves the baseline enforces it. Live service-level
// enforcement is proven by the four integration tests above against the real
// migrated schema (including the concurrent single-primary proof).
func TestBankAccountPrimaryInvariantIndex_CanonicalBaseline(t *testing.T) {
	dir, err := migration.ResolveDir(".")
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, "000001_canonical_schema.up.sql"))
	require.NoError(t, err)

	body := string(data)
	require.Contains(t, body, "idx_bank_accounts_user_active_default_unique")

	// Scope the guard to the index statement: the baseline legitimately
	// contains other partial indexes.
	var stmts []string
	for _, stmt := range strings.Split(body, ";") {
		if strings.Contains(stmt, "idx_bank_accounts_user_active_default_unique") {
			stmts = append(stmts, stmt)
		}
	}
	require.NotEmpty(t, stmts, "canonical baseline must define the primary-invariant index")
	for _, stmt := range stmts {
		upper := strings.ToUpper(stmt)
		require.Contains(t, upper, "UNIQUE")
		require.Contains(t, upper, "USER_ID")
		require.Contains(t, upper, "WHERE")
		require.Contains(t, upper, "IS_DEFAULT")
		require.Contains(t, upper, "DELETED_AT")
	}
}
