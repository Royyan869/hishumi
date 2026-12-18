//go:build integration

package application

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	bankaccountapp "github.com/hishumi/backend/internal/finance/bankaccount/application"
	bankaccountentity "github.com/hishumi/backend/internal/finance/bankaccount/entity"
	financerepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	verificationapp "github.com/hishumi/backend/internal/governance/verification/application"
	"github.com/hishumi/backend/internal/governance/verification/infrastructure/nikcrypto"
	verificationrepo "github.com/hishumi/backend/internal/governance/verification/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/capability"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type withdrawBankApprovalFixture struct {
	tdb      *testdb.TestDB
	svc      *WithdrawService
	sellerID uuid.UUID
	bankID   uuid.UUID
	adminID  uuid.UUID
}

func setupWithdrawBankApprovalFixture(t *testing.T) *withdrawBankApprovalFixture {
	t.Helper()
	tdb, svc, sellerID, bankID, cleanup := setupWithdrawalIntegrationService(t, 500_000)
	t.Cleanup(cleanup)

	adminID := uuid.New()
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		for _, accountType := range []string{
			finance.AccountWithdrawalPending,
			finance.AccountWithdrawalCommitted,
		} {
			if _, err := tx.Exec(context.Background(), `
				INSERT INTO financial_accounts (
					id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
				) VALUES ($1, NULL, $2, 0, 'IDR', $3, true, NOW(), NOW())
			`, uuid.New(), accountType, accountType+" System Account"); err != nil {
				return err
			}
		}
		_, err := tx.Exec(context.Background(), `
			INSERT INTO users (id, firebase_uid, email, account_status, role)
			VALUES ($1, $2, $3, 'active', 'admin')
		`, adminID, "fb-"+adminID.String(), adminID.String()+"@withdraw-approval.test")
		return err
	}))

	svc.SetCanonicalAuthority(NewFinanceService())
	svc.outboxRepo = outboxrepo.NewOutboxRepository(db.NewFromPool(tdb.Pool()))

	return &withdrawBankApprovalFixture{
		tdb:      tdb,
		svc:      svc,
		sellerID: sellerID,
		bankID:   bankID,
		adminID:  adminID,
	}
}

func withdrawAdminReviewCtx(adminID uuid.UUID) context.Context {
	return contextWithCapabilities(adminID, "admin", capability.CapFinanceWithdrawReview.String())
}

func (f *withdrawBankApprovalFixture) requestWithdrawal(t *testing.T, amount int64) uuid.UUID {
	t.Helper()
	out, err := f.svc.RequestWithdrawal(context.Background(), CanonicalRequestWithdrawalInput{
		SellerID: f.sellerID,
		Amount:   amount,
	})
	require.NoError(t, err)
	require.NotNil(t, out)
	return out.WithdrawalID
}

func (f *withdrawBankApprovalFixture) setBankStatus(t *testing.T, bankID uuid.UUID, status string, deleted bool) {
	t.Helper()
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			UPDATE bank_accounts
			SET status = $1::public.bank_account_status_enum,
			    deleted_at = CASE WHEN $2 THEN NOW() ELSE NULL END,
			    updated_at = NOW()
			WHERE id = $3
		`, status, deleted, bankID)
		return err
	}))
}

type withdrawalBankSnapshotRow struct {
	Status            string
	BankAccountID     uuid.UUID
	BankName          string
	BankCode          string
	AccountNumber     string
	AccountHolderName string
	Amount            int64
	FeeAmount         int64
}

func (f *withdrawBankApprovalFixture) withdrawalRow(t *testing.T, withdrawalID uuid.UUID) withdrawalBankSnapshotRow {
	t.Helper()
	var row withdrawalBankSnapshotRow
	err := f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT status::text, bank_account_id, bank_name_snapshot, bank_code_snapshot,
			       account_number_snapshot, account_holder_snapshot, amount, fee_amount
			FROM withdrawals
			WHERE id = $1
		`, withdrawalID).Scan(
			&row.Status, &row.BankAccountID, &row.BankName, &row.BankCode,
			&row.AccountNumber, &row.AccountHolderName, &row.Amount, &row.FeeAmount,
		)
	})
	require.NoError(t, err)
	return row
}

func (f *withdrawBankApprovalFixture) ledgerCount(t *testing.T, prefix string) int64 {
	t.Helper()
	var count int64
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key LIKE $1
		`, prefix+"%").Scan(&count)
	}))
	return count
}

func (f *withdrawBankApprovalFixture) ledgerEntryCount(t *testing.T) int64 {
	t.Helper()
	var count int64
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM ledger_entries`).Scan(&count)
	}))
	return count
}

func (f *withdrawBankApprovalFixture) outboxCount(t *testing.T, eventType string, aggregateID uuid.UUID) int64 {
	t.Helper()
	var count int64
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `
			SELECT COUNT(*) FROM outbox WHERE event_type = $1 AND aggregate_id = $2
		`, eventType, aggregateID).Scan(&count)
	}))
	return count
}

func (f *withdrawBankApprovalFixture) outboxTotal(t *testing.T) int64 {
	t.Helper()
	var count int64
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT COUNT(*) FROM outbox`).Scan(&count)
	}))
	return count
}

func (f *withdrawBankApprovalFixture) balance(t *testing.T, accountType string, userID *uuid.UUID) int64 {
	t.Helper()
	var balance int64
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var row pgx.Row
		if userID == nil {
			row = tx.QueryRow(context.Background(), `
				SELECT balance FROM financial_accounts
				WHERE account_type = $1 AND user_id IS NULL
			`, accountType)
		} else {
			row = tx.QueryRow(context.Background(), `
				SELECT balance FROM financial_accounts
				WHERE account_type = $1 AND user_id = $2
			`, accountType, *userID)
		}
		return row.Scan(&balance)
	}))
	return balance
}

func TestWithdrawApproval_CreationBindsBankAccountIDAndSnapshot(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	withdrawalID := f.requestWithdrawal(t, 100_000)

	row := f.withdrawalRow(t, withdrawalID)
	require.Equal(t, f.bankID, row.BankAccountID)
	require.Equal(t, "Bank Central Asia", row.BankName)
	require.Equal(t, "BCA", row.BankCode)
	require.Equal(t, "1234567890", row.AccountNumber)
	require.Equal(t, "Seller One", row.AccountHolderName)
	require.Equal(t, "REQUESTED", row.Status)
}

func TestWithdrawApproval_BlockedWhileLinkedBankPending(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	withdrawalID := f.requestWithdrawal(t, 100_000)
	before := f.withdrawalRow(t, withdrawalID)
	f.setBankStatus(t, f.bankID, "pending_review", false)

	err := f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID)
	var blocked *ErrWithdrawalBankAccountNotApproved
	require.True(t, errors.As(err, &blocked), "expected ErrWithdrawalBankAccountNotApproved, got: %v", err)
	require.Equal(t, bankaccountentity.StatusPendingReview, blocked.Status)
	require.Equal(t, f.bankID, blocked.BankAccountID)

	after := f.withdrawalRow(t, withdrawalID)
	require.Equal(t, before, after, "failed approval must not mutate withdrawal status or snapshot")
	require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_request_"))
	require.Equal(t, int64(0), f.ledgerCount(t, "withdrawal_commit_"))
	require.Equal(t, int64(2), f.ledgerEntryCount(t))
	require.Equal(t, int64(0), f.outboxCount(t, "withdrawal.approved", withdrawalID))
	require.Equal(t, int64(900_000), f.balance(t, finance.AccountSellerPayable, &f.sellerID))
	require.Equal(t, int64(100_000), f.balance(t, finance.AccountWithdrawalPending, nil))
}

func TestWithdrawApproval_SameBankReapprovedAllowsApproval(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	withdrawalID := f.requestWithdrawal(t, 100_000)
	f.setBankStatus(t, f.bankID, "pending_review", false)

	err := f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID)
	var blocked *ErrWithdrawalBankAccountNotApproved
	require.ErrorAs(t, err, &blocked)
	require.Equal(t, "REQUESTED", f.withdrawalRow(t, withdrawalID).Status)

	f.setBankStatus(t, f.bankID, "approved", false)
	require.NoError(t, f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID))

	require.Equal(t, "PROCESSING", f.withdrawalRow(t, withdrawalID).Status)
	require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_request_"))
	require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_commit_"))
	require.Equal(t, int64(4), f.ledgerEntryCount(t))
	require.Equal(t, int64(1), f.outboxCount(t, "withdrawal.approved", withdrawalID))
}

func TestWithdrawApproval_BlockedWhenLinkedBankDeletedOrRejected(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  string
		deleted bool
		want    bankaccountentity.Status
	}{
		{name: "deleted", status: "deleted", deleted: true, want: bankaccountentity.StatusDeleted},
		{name: "rejected", status: "rejected", deleted: false, want: bankaccountentity.StatusRejected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupWithdrawBankApprovalFixture(t)
			withdrawalID := f.requestWithdrawal(t, 100_000)
			before := f.withdrawalRow(t, withdrawalID)
			f.setBankStatus(t, f.bankID, tc.status, tc.deleted)

			err := f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID)
			var blocked *ErrWithdrawalBankAccountNotApproved
			require.True(t, errors.As(err, &blocked), "expected typed bank block, got: %v", err)
			require.Equal(t, tc.want, blocked.Status)
			require.Equal(t, before, f.withdrawalRow(t, withdrawalID))
			require.Equal(t, int64(0), f.ledgerCount(t, "withdrawal_commit_"))
			require.Equal(t, int64(2), f.ledgerEntryCount(t))
			require.Equal(t, int64(0), f.outboxCount(t, "withdrawal.approved", withdrawalID))
		})
	}
}

func TestWithdrawApproval_SchemaRejectsCrossOwnerBankLink(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	withdrawalID := f.requestWithdrawal(t, 100_000)

	otherSeller := uuid.New()
	otherBank := uuid.New()
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO users (id, firebase_uid, email)
			VALUES ($1, $2, $3)
		`, otherSeller, "fb-"+otherSeller.String(), otherSeller.String()+"@other.test"); err != nil {
			return err
		}
		_, err := tx.Exec(context.Background(), `
			INSERT INTO bank_accounts (
				id, user_id, bank_name, bank_code, account_number, account_holder_name,
				is_default, status
			) VALUES ($1, $2, 'Bank Mandiri', 'MANDIRI', '9999999999', 'Other Holder', false, 'approved')
		`, otherBank, otherSeller)
		return err
	}))

	// Cross-owner linkage is rejected by the composite FK.
	err := f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			UPDATE withdrawals SET bank_account_id = $1 WHERE id = $2
		`, otherBank, withdrawalID)
		return err
	})
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr), "expected PostgreSQL FK error, got: %v", err)
	require.Equal(t, "23503", pgErr.Code)

	err = f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO withdrawals (
				id, seller_id, bank_account_id, amount, fee_amount, status, idempotency_key
			) VALUES ($1, $2, $3, 100000, 5000, 'REQUESTED', $4)
		`, uuid.New(), f.sellerID, otherBank, "cross-owner-"+uuid.NewString())
		return err
	})
	require.True(t, errors.As(err, &pgErr), "expected PostgreSQL FK error on insert, got: %v", err)
	require.Equal(t, "23503", pgErr.Code)

	err = f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO withdrawals (
				id, seller_id, bank_account_id, amount, fee_amount, status, idempotency_key
			) VALUES ($1, $2, NULL, 100000, 5000, 'REQUESTED', $3)
		`, uuid.New(), f.sellerID, "missing-bank-"+uuid.NewString())
		return err
	})
	require.True(t, errors.As(err, &pgErr), "expected PostgreSQL NOT NULL error, got: %v", err)
	require.Equal(t, "23502", pgErr.Code)

	row := f.withdrawalRow(t, withdrawalID)
	require.Equal(t, f.bankID, row.BankAccountID, "failed cross-owner update must not change the withdrawal")
	require.NoError(t, f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID))
	require.Equal(t, "PROCESSING", f.withdrawalRow(t, withdrawalID).Status)
}

func TestWithdrawApproval_DefaultBankChangeDoesNotRedirectWithdrawal(t *testing.T) {
	t.Run("changed default with original still approved uses original", func(t *testing.T) {
		f := setupWithdrawBankApprovalFixture(t)
		withdrawalID := f.requestWithdrawal(t, 100_000)
		before := f.withdrawalRow(t, withdrawalID)

		secondBank := uuid.New()
		require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
			if _, err := tx.Exec(context.Background(), `
				UPDATE bank_accounts SET is_default = false, updated_at = NOW() WHERE id = $1
			`, f.bankID); err != nil {
				return err
			}
			_, err := tx.Exec(context.Background(), `
				INSERT INTO bank_accounts (
					id, user_id, bank_name, bank_code, account_number, account_holder_name,
					is_default, status
				) VALUES ($1, $2, 'Bank Mandiri', 'MANDIRI', '9999999999', 'Other Holder', true, 'approved')
			`, secondBank, f.sellerID)
			return err
		}))

		require.NoError(t, f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID))
		after := f.withdrawalRow(t, withdrawalID)
		require.Equal(t, "PROCESSING", after.Status)
		require.Equal(t, f.bankID, after.BankAccountID)
		require.Equal(t, before.BankName, after.BankName)
		require.Equal(t, before.BankCode, after.BankCode)
		require.Equal(t, before.AccountNumber, after.AccountNumber)
		require.Equal(t, before.AccountHolderName, after.AccountHolderName)
	})

	t.Run("new default cannot substitute for unavailable linked bank", func(t *testing.T) {
		f := setupWithdrawBankApprovalFixture(t)
		withdrawalID := f.requestWithdrawal(t, 100_000)

		secondBank := uuid.New()
		require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
			if _, err := tx.Exec(context.Background(), `
				UPDATE bank_accounts
				SET is_default = false, status = 'pending_review', updated_at = NOW()
				WHERE id = $1
			`, f.bankID); err != nil {
				return err
			}
			_, err := tx.Exec(context.Background(), `
				INSERT INTO bank_accounts (
					id, user_id, bank_name, bank_code, account_number, account_holder_name,
					is_default, status
				) VALUES ($1, $2, 'Bank Mandiri', 'MANDIRI', '9999999999', 'Other Holder', true, 'approved')
			`, secondBank, f.sellerID)
			return err
		}))

		err := f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID)
		var blocked *ErrWithdrawalBankAccountNotApproved
		require.True(t, errors.As(err, &blocked), "approval must use linked bank, not latest default: %v", err)
		require.Equal(t, f.bankID, blocked.BankAccountID)
		require.Equal(t, "REQUESTED", f.withdrawalRow(t, withdrawalID).Status)
	})
}

func TestWithdrawApproval_FailureIsAtomicAndEmitsNoApprovedEvent(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	withdrawalID := f.requestWithdrawal(t, 100_000)
	before := f.withdrawalRow(t, withdrawalID)
	beforeEntries := f.ledgerEntryCount(t)
	beforeOutbox := f.outboxTotal(t)
	require.Equal(t, int64(1), f.outboxCount(t, "withdrawal.requested", withdrawalID))

	f.setBankStatus(t, f.bankID, "pending_review", false)
	err := f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID)
	var blocked *ErrWithdrawalBankAccountNotApproved
	require.ErrorAs(t, err, &blocked)

	require.Equal(t, before, f.withdrawalRow(t, withdrawalID))
	require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_request_"))
	require.Equal(t, int64(0), f.ledgerCount(t, "withdrawal_commit_"))
	require.Equal(t, beforeEntries, f.ledgerEntryCount(t))
	require.Equal(t, beforeOutbox, f.outboxTotal(t))
	require.Equal(t, int64(0), f.outboxCount(t, "withdrawal.approved", withdrawalID))
	require.Equal(t, int64(900_000), f.balance(t, finance.AccountSellerPayable, &f.sellerID))
	require.Equal(t, int64(100_000), f.balance(t, finance.AccountWithdrawalPending, nil))
	require.Equal(t, int64(0), f.balance(t, finance.AccountWithdrawalCommitted, nil))
}

func TestWithdrawApproval_ProcessingUnaffectedByBankStatusChange(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	withdrawalID := f.requestWithdrawal(t, 100_000)
	require.NoError(t, f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID))
	before := f.withdrawalRow(t, withdrawalID)
	require.Equal(t, "PROCESSING", before.Status)

	// Simulate the linked account becoming unavailable after the payout is
	// already committed: PROCESSING is an obligation and must stay untouched.
	f.setBankStatus(t, f.bankID, "pending_review", true)

	after := f.withdrawalRow(t, withdrawalID)
	require.Equal(t, "PROCESSING", after.Status)
	require.Equal(t, before, after)
	require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_commit_"))
	require.Equal(t, int64(4), f.ledgerEntryCount(t))
	require.Equal(t, int64(1), f.outboxCount(t, "withdrawal.approved", withdrawalID))
	require.Equal(t, int64(900_000), f.balance(t, finance.AccountSellerPayable, &f.sellerID))
	require.Equal(t, int64(0), f.balance(t, finance.AccountWithdrawalPending, nil))
	require.Equal(t, int64(100_000), f.balance(t, finance.AccountWithdrawalCommitted, nil))

	var eligible []*financerepo.Withdrawal
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		eligible, err = f.svc.withdrawRepo.GetEligibleForSubmission(context.Background(), tx, 10)
		return err
	}))
	found := false
	for _, w := range eligible {
		if w.ID == withdrawalID {
			found = true
		}
	}
	require.True(t, found, "PROCESSING withdrawal must remain eligible for payout submission")
}

func TestRejectWithdraw_BankUnavailable_ReleasesReservationExactlyOnce(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  string
		deleted bool
	}{
		{name: "rejected_bank", status: "rejected", deleted: false},
		{name: "deleted_bank", status: "deleted", deleted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setupWithdrawBankApprovalFixture(t)
			withdrawalID := f.requestWithdrawal(t, 100_000)
			before := f.withdrawalRow(t, withdrawalID)
			f.setBankStatus(t, f.bankID, tc.status, tc.deleted)

			ctx := withdrawAdminReviewCtx(f.adminID)
			require.NoError(t, f.svc.RejectWithdraw(ctx, f.adminID, withdrawalID))

			after := f.withdrawalRow(t, withdrawalID)
			require.Equal(t, "FAILED", after.Status)
			require.Equal(t, before.BankAccountID, after.BankAccountID)
			require.Equal(t, before.BankName, after.BankName)
			require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_request_"))
			require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_reject_"))
			require.Equal(t, int64(4), f.ledgerEntryCount(t))
			require.Equal(t, int64(1_000_000), f.balance(t, finance.AccountSellerPayable, &f.sellerID))
			require.Equal(t, int64(0), f.balance(t, finance.AccountWithdrawalPending, nil))
			require.Equal(t, int64(0), f.balance(t, finance.AccountWithdrawalCommitted, nil))
			require.Equal(t, int64(1), f.outboxCount(t, "withdrawal.rejected", withdrawalID))

			// Repeating rejection must not release the reservation again.
			err := f.svc.RejectWithdraw(ctx, f.adminID, withdrawalID)
			require.Error(t, err)
			require.Equal(t, "FAILED", f.withdrawalRow(t, withdrawalID).Status)
			require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_request_"))
			require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_reject_"))
			require.Equal(t, int64(4), f.ledgerEntryCount(t))
			require.Equal(t, int64(1_000_000), f.balance(t, finance.AccountSellerPayable, &f.sellerID))
			require.Equal(t, int64(0), f.balance(t, finance.AccountWithdrawalPending, nil))
			require.Equal(t, int64(1), f.outboxCount(t, "withdrawal.rejected", withdrawalID))
		})
	}
}

type withdrawBankTestKYCReviewAuthorizer struct{}

func (withdrawBankTestKYCReviewAuthorizer) HasCapability(context.Context, uuid.UUID, capability.Capability) (bool, error) {
	return true, nil
}

func withdrawBankTestNIKCipher(t *testing.T) *nikcrypto.Cipher {
	t.Helper()
	enc := make([]byte, 32)
	fp := make([]byte, 32)
	for i := range enc {
		enc[i] = byte(i + 11)
		fp[i] = byte(i + 71)
	}
	cipher, err := nikcrypto.New(
		base64.StdEncoding.EncodeToString(enc),
		base64.StdEncoding.EncodeToString(fp),
	)
	require.NoError(t, err)
	return cipher
}

// TestWithdrawApproval_F01_KYCNameChangeResetsBankAndBlocksApproval reproduces
// the F-01 sequence end to end: approved KYC + approved bank -> REQUESTED
// withdrawal -> KYC resubmission with a changed legal name resets the linked
// bank to pending_review -> KYC is approved with the new name -> withdrawal
// approval is blocked until the same bank account is approved again.
func TestWithdrawApproval_F01_KYCNameChangeResetsBankAndBlocksApproval(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	ctx := context.Background()

	userRepo := verificationrepo.NewUserVerificationRepository()
	docRepo := verificationrepo.NewVerificationDocumentRepository()
	verificationSvc := verificationapp.NewVerificationService(
		f.tdb, userRepo, nil, nil, withdrawBankTestKYCReviewAuthorizer{},
	)
	verificationSvc.SetApprovalGuards(docRepo, userRepo)
	docSvc := verificationapp.NewVerificationDocumentService(f.tdb, docRepo, userRepo, nil)
	docSvc.SetNIKProtection(withdrawBankTestNIKCipher(t), nil)
	docSvc.SetApprovedBankAccountResetter(bankaccountapp.NewBankAccountService())

	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO user_verifications (id, user_id, status, full_name)
			VALUES ($1, $2, 'approved', 'Nama A')
		`, uuid.New(), f.sellerID)
		return err
	}))
	f.svc.verificationService = verificationSvc

	withdrawalID := f.requestWithdrawal(t, 100_000)
	before := f.withdrawalRow(t, withdrawalID)

	// Admin moves KYC out of approved, then the user resubmits with a new
	// legal name. SubmitKYCDocuments resets the linked bank in the same tx.
	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE user_verifications SET status = 'needs_resubmission', updated_at = NOW()
			WHERE user_id = $1
		`, f.sellerID)
		return err
	}))
	ktpKey := "kyc/" + f.sellerID.String() + "/identity_ktp/resubmit.jpg"
	selfieKey := "kyc/" + f.sellerID.String() + "/identity_selfie/resubmit.jpg"
	require.NoError(t, docSvc.SubmitKYCDocuments(
		ctx, f.sellerID, "Nama B", "1234567890123456", ktpKey, selfieKey,
	))

	var fullName, kycStatus, bankStatus string
	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT full_name, status::text FROM user_verifications WHERE user_id = $1`, f.sellerID).
			Scan(&fullName, &kycStatus); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT status::text FROM bank_accounts WHERE id = $1`, f.bankID).Scan(&bankStatus)
	}))
	require.Equal(t, "Nama B", fullName)
	require.Equal(t, "pending_review", kycStatus)
	require.Equal(t, "pending_review", bankStatus, "KYC name change must reset the approved bank")

	// Admin approves the new KYC identity; the bank stays pending_review.
	require.NoError(t, verificationSvc.ApproveVerification(ctx, f.sellerID, f.adminID))
	require.NoError(t, f.tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT status::text FROM user_verifications WHERE user_id = $1`, f.sellerID).
			Scan(&kycStatus)
	}))
	require.Equal(t, "approved", kycStatus)

	err := f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID)
	var blocked *ErrWithdrawalBankAccountNotApproved
	require.True(t, errors.As(err, &blocked), "F-01 withdrawal approval must be blocked, got: %v", err)
	require.Equal(t, bankaccountentity.StatusPendingReview, blocked.Status)
	require.Equal(t, f.bankID, blocked.BankAccountID)

	after := f.withdrawalRow(t, withdrawalID)
	require.Equal(t, before, after, "blocked approval must preserve withdrawal and snapshot")
	require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_request_"))
	require.Equal(t, int64(0), f.ledgerCount(t, "withdrawal_commit_"))
	require.Equal(t, int64(2), f.ledgerEntryCount(t))
	require.Equal(t, int64(0), f.outboxCount(t, "withdrawal.approved", withdrawalID))

	// Same bank re-approved -> the same REQUESTED withdrawal may now approve.
	f.setBankStatus(t, f.bankID, "approved", false)
	require.NoError(t, f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID))
	require.Equal(t, "PROCESSING", f.withdrawalRow(t, withdrawalID).Status)
	require.Equal(t, int64(1), f.ledgerCount(t, "withdrawal_commit_"))
	require.Equal(t, int64(1), f.outboxCount(t, "withdrawal.approved", withdrawalID))
}

func TestWithdrawApproval_ProcessingStatusTimestampUnchangedByBankMutation(t *testing.T) {
	f := setupWithdrawBankApprovalFixture(t)
	withdrawalID := f.requestWithdrawal(t, 100_000)
	require.NoError(t, f.svc.ApproveWithdraw(withdrawAdminReviewCtx(f.adminID), f.adminID, withdrawalID))

	var updatedAt time.Time
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT updated_at FROM withdrawals WHERE id = $1`, withdrawalID).Scan(&updatedAt)
	}))
	f.setBankStatus(t, f.bankID, "deleted", true)
	var after time.Time
	require.NoError(t, f.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT updated_at FROM withdrawals WHERE id = $1`, withdrawalID).Scan(&after)
	}))
	require.True(t, updatedAt.Equal(after), "bank mutation must not touch PROCESSING withdrawal row")
}
