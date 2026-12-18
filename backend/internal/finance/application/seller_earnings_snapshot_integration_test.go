//go:build integration

package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financerepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerentryrepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type sellerEarningsFixture struct {
	tdb    *testdb.TestDB
	svc    *FinanceService
	ledger *financerepo.LedgerRepository
	system map[string]uuid.UUID
}

func setupSellerEarningsFixture(t *testing.T) *sellerEarningsFixture {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	system := make(map[string]uuid.UUID)
	err := tdb.WithTx(context.Background(), func(tx db.Tx) error {
		accounts := []struct {
			accountType string
			balance     int64
		}{
			{finance.AccountGatewayClearing, 10_000_000},
			{finance.AccountPlatformRevenue, 0},
			{finance.AccountWithdrawalPending, 0},
			{finance.AccountWithdrawalCommitted, 0},
			{finance.AccountPlatformBank, 10_000_000},
		}
		for _, account := range accounts {
			id := uuid.New()
			system[account.accountType] = id
			if _, err := tx.Exec(context.Background(), `
				INSERT INTO financial_accounts (
					id, user_id, account_type, balance, currency, name, is_active, created_at, updated_at
				) VALUES ($1, NULL, $2, $3, 'IDR', $4, true, NOW(), NOW())
			`, id, account.accountType, account.balance, account.accountType+" Account"); err != nil {
				return err
			}
		}
		return nil
	})
	require.NoError(t, err)

	return &sellerEarningsFixture{
		tdb:    tdb,
		svc:    NewFinanceService(),
		ledger: financerepo.NewLedgerRepository(),
		system: system,
	}
}

func (f *sellerEarningsFixture) withTx(t *testing.T, fn func(db.Tx) error) {
	t.Helper()
	require.NoError(t, f.tdb.WithTx(context.Background(), fn))
}

func (f *sellerEarningsFixture) release(t *testing.T, orderID, sellerID uuid.UUID, gross, commission, sellerNet int64) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		return f.svc.RecordOrderRelease(context.Background(), tx, orderID, sellerID, gross, commission, sellerNet)
	})
}

func (f *sellerEarningsFixture) partialRelease(t *testing.T, refundID, orderID, sellerID uuid.UUID, remainder, sellerNet, commission int64) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		_, err := f.svc.RecordPartialRefundRelease(context.Background(), tx, RecordPartialRefundReleaseInput{
			RefundID:   refundID,
			OrderID:    orderID,
			SellerID:   sellerID,
			Remainder:  remainder,
			SellerNet:  sellerNet,
			Commission: commission,
		})
		return err
	})
}

func (f *sellerEarningsFixture) refundReversal(
	t *testing.T,
	refundID, orderID, buyerID, sellerID uuid.UUID,
	refundAmount, sellerComponent, commissionComponent int64,
	afterRelease bool,
) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		_, err := f.svc.RecordRefundReversal(context.Background(), tx, RecordRefundReversalInput{
			RefundID:            refundID,
			OrderID:             orderID,
			BuyerID:             buyerID,
			SellerID:            sellerID,
			RefundAmount:        refundAmount,
			SellerComponent:     sellerComponent,
			CommissionComponent: commissionComponent,
			OrderGross:          refundAmount,
			CumulativeRefunded:  refundAmount,
			AfterRelease:        afterRelease,
		})
		return err
	})
}

func (f *sellerEarningsFixture) withdrawalRequest(t *testing.T, sellerID uuid.UUID, amount int64) uuid.UUID {
	t.Helper()
	withdrawalID := uuid.New()
	f.withTx(t, func(tx db.Tx) error {
		return f.svc.RecordWithdrawalRequest(context.Background(), tx, sellerID, amount, 0, withdrawalID)
	})
	return withdrawalID
}

func (f *sellerEarningsFixture) withdrawalCommit(t *testing.T, sellerID uuid.UUID, withdrawalID uuid.UUID, amount int64) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		return f.svc.RecordWithdrawalCommit(context.Background(), tx, sellerID, amount, 0, withdrawalID)
	})
}

func (f *sellerEarningsFixture) withdrawalRestore(t *testing.T, sellerID uuid.UUID, withdrawalID uuid.UUID, amount int64) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		return f.svc.RecordWithdrawalRestore(context.Background(), tx, sellerID, amount, 0, withdrawalID)
	})
}

func (f *sellerEarningsFixture) withdrawalReject(t *testing.T, sellerID uuid.UUID, withdrawalID uuid.UUID, amount int64) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		return f.svc.RecordWithdrawalReject(context.Background(), tx, sellerID, amount, 0, withdrawalID)
	})
}

func (f *sellerEarningsFixture) withdrawalComplete(t *testing.T, sellerID uuid.UUID, withdrawalID uuid.UUID, amount, fee int64) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		return f.svc.RecordWithdrawalComplete(context.Background(), tx, sellerID, amount, fee, withdrawalID)
	})
}

func (f *sellerEarningsFixture) withdrawalFailureReturn(t *testing.T, sellerID uuid.UUID, withdrawalID uuid.UUID, amount int64) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		sellerPayableID, err := f.ledger.GetOrCreateUserAccount(context.Background(), tx, finance.AccountSellerPayable, sellerID)
		if err != nil {
			return err
		}
		_, _, err = f.ledger.CreateTransaction(
			context.Background(),
			tx,
			"withdrawal_gateway_restore_"+withdrawalID.String(),
			finance.ReferenceTypeWithdrawalFailureReturn,
			withdrawalID,
			nil,
			nil,
			[]ledgerentryrepo.Entry{
				{AccountID: f.system[finance.AccountWithdrawalCommitted], Amount: money.New(amount)},
				{AccountID: sellerPayableID, Amount: money.New(-amount)},
			},
		)
		return err
	})
}

func (f *sellerEarningsFixture) insertWithdrawal(t *testing.T, sellerID uuid.UUID, amount, fee int64, status string) {
	t.Helper()
	f.withTx(t, func(tx db.Tx) error {
		ctx := context.Background()
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email)
			VALUES ($1, $2, $3)
			ON CONFLICT (id) DO NOTHING
		`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@snapshot.test"); err != nil {
			return err
		}
		bankAccountID := uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO bank_accounts (
				id, user_id, bank_name, bank_code, account_number, account_holder_name,
				is_default, status
			) VALUES ($1, $2, 'Bank Central Asia', 'BCA', '1234567890', 'Test Seller', false, 'approved')
		`, bankAccountID, sellerID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO withdrawals (id, seller_id, bank_account_id, amount, fee_amount, status, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		`, uuid.New(), sellerID, bankAccountID, amount, fee, status)
		return err
	})
}

func (f *sellerEarningsFixture) snapshot(t *testing.T, sellerID uuid.UUID) *SellerEarningsSnapshot {
	t.Helper()
	var snapshot *SellerEarningsSnapshot
	f.withTx(t, func(tx db.Tx) error {
		var err error
		snapshot, err = f.svc.GetSellerEarningsSnapshot(context.Background(), tx, sellerID)
		return err
	})
	require.NotNil(t, snapshot)
	return snapshot
}

func assertSellerEarningsSnapshot(
	t *testing.T,
	snapshot *SellerEarningsSnapshot,
	wantLifetime, wantAvailable, wantWithdrawn, netWithdrawalOutflow int64,
) {
	t.Helper()
	require.Equal(t, wantLifetime, snapshot.LifetimeEarnings)
	require.Equal(t, wantAvailable, snapshot.AvailableBalance)
	require.Equal(t, wantWithdrawn, snapshot.TotalWithdrawn)

	require.GreaterOrEqual(t, snapshot.LifetimeEarnings, snapshot.AvailableBalance)
	require.GreaterOrEqual(t, snapshot.LifetimeEarnings, snapshot.TotalWithdrawn)
	require.GreaterOrEqual(t, snapshot.LifetimeEarnings, int64(0))
	require.GreaterOrEqual(t, snapshot.AvailableBalance, int64(0))
	require.Equal(t, snapshot.AvailableBalance+netWithdrawalOutflow, snapshot.LifetimeEarnings)
}

// TestSellerEarningsSnapshotLifecycle proves the canonical snapshot against a
// real PostgreSQL ledger. Each scenario uses a fresh seller so ledger history
// remains isolated. Dispute release/refund/partial are the same ledger
// primitives as order release / pre-release refund / partial release.
func TestSellerEarningsSnapshotLifecycle(t *testing.T) {
	f := setupSellerEarningsFixture(t)

	t.Run("missing seller payable account returns zero snapshot", func(t *testing.T) {
		snapshot := f.snapshot(t, uuid.New())
		assertSellerEarningsSnapshot(t, snapshot, 0, 0, 0, 0)
	})

	t.Run("order release creates lifetime earnings and available balance", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 115_000, 0, 0)
	})

	t.Run("withdrawal request reduces available but not lifetime earnings", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		f.insertWithdrawal(t, sellerID, 50_000, 5_000, "REQUESTED")
		f.withdrawalRequest(t, sellerID, 50_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 65_000, 0, 50_000)
	})

	t.Run("withdrawal rejection restores available but is not earnings", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		withdrawalID := f.withdrawalRequest(t, sellerID, 50_000)
		f.withdrawalReject(t, sellerID, withdrawalID, 50_000)
		f.insertWithdrawal(t, sellerID, 50_000, 5_000, "FAILED")
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 115_000, 0, 0)
	})

	t.Run("withdrawal restore restores available but is not earnings", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		withdrawalID := f.withdrawalRequest(t, sellerID, 50_000)
		f.withdrawalCommit(t, sellerID, withdrawalID, 50_000)
		f.withdrawalRestore(t, sellerID, withdrawalID, 50_000)
		f.insertWithdrawal(t, sellerID, 50_000, 5_000, "FAILED")
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 115_000, 0, 0)
	})

	t.Run("permanent failure return restores available but is not earnings", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		withdrawalID := f.withdrawalRequest(t, sellerID, 50_000)
		f.withdrawalCommit(t, sellerID, withdrawalID, 50_000)
		f.withdrawalFailureReturn(t, sellerID, withdrawalID, 50_000)
		f.insertWithdrawal(t, sellerID, 50_000, 5_000, "FAILED_FINAL")
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 115_000, 0, 0)
	})

	t.Run("completed withdrawal counts gross amount and does not reduce lifetime earnings", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		withdrawalID := f.withdrawalRequest(t, sellerID, 50_000)
		f.withdrawalCommit(t, sellerID, withdrawalID, 50_000)
		f.insertWithdrawal(t, sellerID, 50_000, 5_000, "SETTLED")
		f.withdrawalComplete(t, sellerID, withdrawalID, 50_000, 5_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 65_000, 50_000, 50_000)
	})

	t.Run("partial refund release counts only the released remainder", func(t *testing.T) {
		sellerID := uuid.New()
		f.partialRelease(t, uuid.New(), uuid.New(), sellerID, 60_000, 55_000, 5_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 55_000, 55_000, 0, 0)
	})

	t.Run("full refund before release creates no seller earnings", func(t *testing.T) {
		sellerID := uuid.New()
		f.refundReversal(t, uuid.New(), uuid.New(), uuid.New(), sellerID, 50_000, 45_000, 5_000, false)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 0, 0, 0, 0)
	})

	t.Run("parked post-release ledger mechanics reduce earnings and available (policy-forbidden input)", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		f.refundReversal(t, uuid.New(), uuid.New(), uuid.New(), sellerID, 40_000, 35_000, 5_000, true)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 80_000, 80_000, 0, 0)
	})

	t.Run("dispute release uses the same release credit", func(t *testing.T) {
		sellerID := uuid.New()
		f.release(t, uuid.New(), sellerID, 120_000, 5_000, 115_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 115_000, 0, 0)
	})

	t.Run("dispute full refund before release uses the same pre-release reversal", func(t *testing.T) {
		sellerID := uuid.New()
		f.refundReversal(t, uuid.New(), uuid.New(), uuid.New(), sellerID, 50_000, 45_000, 5_000, false)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 0, 0, 0, 0)
	})

	t.Run("dispute partial release uses the same partial release credit", func(t *testing.T) {
		sellerID := uuid.New()
		f.partialRelease(t, uuid.New(), uuid.New(), sellerID, 60_000, 55_000, 5_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 55_000, 55_000, 0, 0)
	})

	t.Run("two sellers remain isolated", func(t *testing.T) {
		sellerA := uuid.New()
		sellerB := uuid.New()
		f.release(t, uuid.New(), sellerA, 120_000, 5_000, 115_000)
		f.release(t, uuid.New(), sellerB, 80_000, 5_000, 75_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerA), 115_000, 115_000, 0, 0)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerB), 75_000, 75_000, 0, 0)
	})

	t.Run("idempotent release replay does not double count", func(t *testing.T) {
		sellerID := uuid.New()
		orderID := uuid.New()
		f.release(t, orderID, sellerID, 120_000, 5_000, 115_000)
		f.release(t, orderID, sellerID, 120_000, 5_000, 115_000)
		assertSellerEarningsSnapshot(t, f.snapshot(t, sellerID), 115_000, 115_000, 0, 0)
	})
}
