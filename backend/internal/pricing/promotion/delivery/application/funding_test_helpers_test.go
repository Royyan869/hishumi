//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerRepoImpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func seedPromotionCredit(t *testing.T, tdb *testdb.TestDB, seller uuid.UUID, amount int64) {
	t.Helper()
	if amount <= 0 {
		return
	}
	ledger := ledgerRepoImpl.NewLedgerRepository()
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		bankID, err := ledger.GetSystemAccountID(context.Background(), tx, finance.AccountBankSettlement)
		if err != nil {
			return err
		}
		creditID, err := ledger.GetOrCreateUserAccount(context.Background(), tx, finance.AccountPromotionCredit, seller)
		if err != nil {
			return err
		}
		entries := []ledgerepo.Entry{
			{AccountID: bankID, Amount: money.New(amount)},
			{AccountID: creditID, Amount: money.New(-amount)},
		}
		_, _, err = ledger.CreateTransaction(
			context.Background(), tx,
			"test_promotion_credit_"+uuid.New().String(),
			"test_promotion_credit", uuid.New(), nil, nil, entries,
		)
		return err
	}))
}
