//go:build integration

// S-2-R1 §13.G: real-database proof for migration 000217
// (chk_withdrawals_fee_non_negative, chk_withdrawals_net_payout_minimum).
// Mock tests cannot prove database integrity — this suite inserts directly
// against the disposable test database (testdb resets + migrates the full
// chain, including 000217).
package repository_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func insertWithdrawalFeeProbe(t *testing.T, tdb *testdb.TestDB, amount, fee int64) error {
	t.Helper()
	return tdb.WithTx(context.Background(), func(tx db.Tx) error {
		ctx := context.Background()
		sellerID := uuid.New()
		bankAccountID := uuid.New()
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email)
			VALUES ($1, $2, $3)
		`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@fee-probe.test"); err != nil {
			return err
		}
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
			VALUES ($1, $2, $3, $4, $5, 'REQUESTED', NOW(), NOW())
		`, uuid.New(), sellerID, bankAccountID, amount, fee)
		return err
	})
}

func TestWithdrawalFeeConstraints_RealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	// The migration must be present: both constraints exist on withdrawals.
	err := tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var count int
		row := tx.QueryRow(context.Background(), `
			SELECT COUNT(*) FROM pg_constraint
			WHERE conrelid = 'withdrawals'::regclass
			  AND conname IN ('chk_withdrawals_fee_non_negative', 'chk_withdrawals_net_payout_minimum')`)
		if serr := row.Scan(&count); serr != nil {
			return serr
		}
		if count != 2 {
			t.Fatalf("expected 2 fee CHECK constraints on withdrawals, found %d", count)
		}
		return nil
	})
	require.NoError(t, err)

	rejected := []struct {
		name   string
		amount int64
		fee    int64
	}{
		{name: "negative fee", amount: 100_000, fee: -1},
		{name: "fee equals gross", amount: 5_000, fee: 5_000},
		{name: "fee exceeds gross", amount: 10_000, fee: 20_000},
		{name: "net 9999 below minimum", amount: 14_999, fee: 5_000},
		{name: "net 5000 below minimum", amount: 10_000, fee: 5_000},
	}
	for _, tc := range rejected {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			err := insertWithdrawalFeeProbe(t, tdb, tc.amount, tc.fee)
			require.Error(t, err, "amount=%d fee=%d must violate a CHECK constraint", tc.amount, tc.fee)
		})
	}

	accepted := []struct {
		name   string
		amount int64
		fee    int64
	}{
		{name: "standard fee", amount: 100_000, fee: 5_000},
		{name: "zero fee with gross at min", amount: 10_000, fee: 0},
		{name: "net exactly at minimum", amount: 15_000, fee: 5_000},
		{name: "zero fee large gross", amount: 50_000_000, fee: 0},
	}
	for _, tc := range accepted {
		t.Run("accept_"+tc.name, func(t *testing.T) {
			require.NoError(t, insertWithdrawalFeeProbe(t, tdb, tc.amount, tc.fee),
				"amount=%d fee=%d must satisfy the constraints", tc.amount, tc.fee)
		})
	}
}
