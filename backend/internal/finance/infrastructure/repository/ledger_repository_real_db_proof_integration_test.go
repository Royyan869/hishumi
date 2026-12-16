//go:build integration

package repository

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// S-2 acceptance: one idempotency key denotes exactly one canonical payload.
// Same key + same payload → replay returns the authoritative transaction.
// Same key + different payload → typed IdempotencyConflictError, nothing
// written, caller transaction stays healthy.
func TestLedgerRepositoryRealDBIdempotencyAuthority(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	repo := NewLedgerRepository()
	debit, credit := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{debit, credit} {
		_, err := tdb.Pool().Exec(ctx, `INSERT INTO financial_accounts (id, account_type, name, balance) VALUES ($1, $2, $3, 10000)`, id, "proof_"+id.String(), id.String())
		require.NoError(t, err)
	}
	orderID, paymentID, referenceID := uuid.New(), uuid.New(), uuid.New()

	call := func(key string, ref uuid.UUID, order, payment *uuid.UUID, amount int64, a, b uuid.UUID) (bool, uuid.UUID, error) {
		var created bool
		var txID uuid.UUID
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			var err error
			created, txID, err = repo.CreateTransaction(ctx, tx, key, "proof", ref, order, payment, []repository.Entry{{AccountID: a, Amount: money.New(amount)}, {AccountID: b, Amount: money.New(-amount)}})
			return err
		})
		return created, txID, err
	}

	key := "ledger-proof-" + uuid.NewString()
	created, firstID, err := call(key, referenceID, &orderID, &paymentID, 1000, debit, credit)
	require.NoError(t, err)
	require.True(t, created, "first write must report created=true")
	require.NotEqual(t, uuid.Nil, firstID)

	// 1. Replay: same key + same payload → authoritative id, created=false.
	created, replayID, err := call(key, referenceID, &orderID, &paymentID, 1000, debit, credit)
	require.NoError(t, err)
	require.False(t, created, "replay must report created=false")
	require.Equal(t, firstID, replayID, "replay must return the authoritative transaction")

	// 2-7. Divergent payload dimensions → typed conflict, nothing written.
	for name, fn := range map[string]func() error{
		"amount": func() error {
			_, _, err := call(key, referenceID, &orderID, &paymentID, 1001, debit, credit)
			return err
		},
		"reference": func() error {
			_, _, err := call(key, uuid.New(), &orderID, &paymentID, 1000, debit, credit)
			return err
		},
		"order": func() error {
			v := uuid.New()
			_, _, err := call(key, referenceID, &v, &paymentID, 1000, debit, credit)
			return err
		},
		"payment": func() error {
			v := uuid.New()
			_, _, err := call(key, referenceID, &orderID, &v, 1000, debit, credit)
			return err
		},
		"debit account": func() error {
			_, _, err := call(key, referenceID, &orderID, &paymentID, 1000, credit, debit)
			return err
		},
		"credit account": func() error {
			_, _, err := call(key, referenceID, &orderID, &paymentID, 1000, debit, uuid.New())
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := fn()
			require.Error(t, err, "divergent payload must not succeed")
			var conflict *repository.IdempotencyConflictError
			require.True(t, errors.As(err, &conflict), "divergent payload must be the typed conflict, got %T: %v", err, err)
			require.Equal(t, key, conflict.IdempotencyKey)
			require.NotEmpty(t, conflict.DifferingFields)
		})
	}
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key=$1`, key).Scan(&count))
	require.Equal(t, 1, count, "conflicts must not create rows")

	// 8. Reordered entries with an identical multiset → replay, not conflict.
	// Same signed multiset {(debit,+1000),(credit,-1000)} in reverse order.
	var reorderedCreated bool
	var reorderedID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		reorderedCreated, reorderedID, err = repo.CreateTransaction(ctx, tx, key, "proof", referenceID, &orderID, &paymentID, []repository.Entry{{AccountID: credit, Amount: money.New(-1000)}, {AccountID: debit, Amount: money.New(1000)}})
		return err
	}))
	require.False(t, reorderedCreated, "entry order must not affect identity (multiset compare)")
	require.Equal(t, firstID, reorderedID)

	// 9. Different key → distinct transaction.
	otherKey := "ledger-proof-other-" + uuid.NewString()
	created, otherID, err := call(otherKey, referenceID, &orderID, &paymentID, 1000, debit, credit)
	require.NoError(t, err)
	require.True(t, created)
	require.NotEqual(t, firstID, otherID)

	// 10. Conflict leaves the caller transaction healthy: a follow-up write
	// in the same tx commits successfully.
	database := db.NewFromPool(tdb.Pool())
	require.NoError(t, database.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := repo.CreateTransaction(ctx, tx, key, "proof", uuid.New(), &orderID, &paymentID, []repository.Entry{{AccountID: debit, Amount: money.New(1000)}, {AccountID: credit, Amount: money.New(-1000)}})
		var conflict *repository.IdempotencyConflictError
		require.True(t, errors.As(err, &conflict), "expected typed conflict, got: %v", err)
		// The transaction is still alive: a follow-up statement works.
		var one int
		require.NoError(t, tx.QueryRow(ctx, `SELECT 1`).Scan(&one))
		require.Equal(t, 1, one)
		return nil
	}))

	// Concurrency, same payload: one row, one created=true, both get the
	// same authoritative id, no double posting.
	sameKey := "ledger-concurrent-same-" + uuid.NewString()
	type concResult struct {
		created bool
		txID    uuid.UUID
		err     error
	}
	sameResults := make(chan concResult, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			created, txID, err := call(sameKey, referenceID, &orderID, &paymentID, 2000, debit, credit)
			sameResults <- concResult{created, txID, err}
		}()
	}
	wg.Wait()
	close(sameResults)
	var sameIDs []uuid.UUID
	createdCount := 0
	for r := range sameResults {
		require.NoError(t, r.err)
		sameIDs = append(sameIDs, r.txID)
		if r.created {
			createdCount++
		}
	}
	require.Len(t, sameIDs, 2)
	require.Equal(t, 1, createdCount, "exactly one concurrent same-payload writer creates")
	require.Equal(t, sameIDs[0], sameIDs[1], "both callers receive the same authoritative id")
	require.NotEqual(t, uuid.Nil, sameIDs[0])
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key=$1`, sameKey).Scan(&count))
	require.Equal(t, 1, count)
	var debitBal, creditBal int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT SUM(CASE WHEN entry_type='debit' THEN amount ELSE 0 END), SUM(CASE WHEN entry_type='credit' THEN amount ELSE 0 END) FROM ledger_entries WHERE transaction_id=$1`, sameIDs[0]).Scan(&debitBal, &creditBal))
	require.Equal(t, int64(2000), debitBal, "no double debit posting")
	require.Equal(t, int64(2000), creditBal, "no double credit posting")

	// Concurrency, divergent payload: one winner, loser gets typed conflict.
	divKey := "ledger-concurrent-div-" + uuid.NewString()
	divResults := make(chan concResult, 2)
	for _, amount := range []int64{3000, 4000} {
		wg.Add(1)
		go func(amount int64) {
			defer wg.Done()
			created, txID, err := call(divKey, referenceID, &orderID, &paymentID, amount, debit, credit)
			divResults <- concResult{created, txID, err}
		}(amount)
	}
	wg.Wait()
	close(divResults)
	createdCount = 0
	conflicts := 0
	for r := range divResults {
		if r.err != nil {
			var conflict *repository.IdempotencyConflictError
			require.True(t, errors.As(r.err, &conflict), "loser must get typed conflict, got: %v", r.err)
			conflicts++
		} else {
			if r.created {
				createdCount++
			}
		}
	}
	require.Equal(t, 1, createdCount, "exactly one divergent writer creates")
	require.Equal(t, 1, conflicts, "the other divergent writer conflicts, never silent success")
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key=$1`, divKey).Scan(&count))
	require.Equal(t, 1, count)
}
