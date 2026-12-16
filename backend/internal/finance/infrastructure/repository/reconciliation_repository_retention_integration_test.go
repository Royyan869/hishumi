//go:build integration

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func setupReconciliationRetentionTest(t *testing.T) (*testdb.TestDB, *db.DB, func()) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	return tdb, db.NewFromPool(tdb.Pool()), cleanup
}

func insertReconciliationRow(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	id uuid.UUID,
	createdAt time.Time,
	severity string,
	action string,
) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO reconciliation_results (
			id, checked_at, total_accounts, mismatched_accounts,
			severity, details, action_taken, auto_repaired,
			double_check_passed, created_at
		) VALUES ($1, $2, 0, 0, $3, '{}'::jsonb, $4, false, false, $5)
	`, id, createdAt, severity, action, createdAt)
	require.NoError(t, err)
}

func reconciliationRowExists(t *testing.T, ctx context.Context, tdb *testdb.TestDB, id uuid.UUID) bool {
	t.Helper()
	var exists bool
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM reconciliation_results WHERE id = $1)
	`, id).Scan(&exists))
	return exists
}

func TestReconciliationRepository_RetentionCutoffAndIdempotency(t *testing.T) {
	ctx := context.Background()
	tdb, appDB, cleanup := setupReconciliationRetentionTest(t)
	defer cleanup()
	repo := NewReconciliationRepository(*appDB)

	cutoff := time.Now().UTC().Truncate(time.Second)
	oldPassed := uuid.New()
	oldCritical := uuid.New()
	exactCutoff := uuid.New()
	newPassed := uuid.New()
	newCritical := uuid.New()

	insertReconciliationRow(t, ctx, tdb, oldPassed, cutoff.Add(-time.Second), "passed", "none")
	insertReconciliationRow(t, ctx, tdb, oldCritical, cutoff.Add(-24*time.Hour), "critical", "escalated")
	insertReconciliationRow(t, ctx, tdb, exactCutoff, cutoff, "passed", "none")
	insertReconciliationRow(t, ctx, tdb, newPassed, cutoff.Add(time.Second), "passed", "none")
	insertReconciliationRow(t, ctx, tdb, newCritical, cutoff.Add(time.Hour), "critical", "escalated")

	var deleted int
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		deleted, err = repo.DeleteOlderThan(ctx, tx, cutoff)
		return err
	}))
	require.Equal(t, 2, deleted, "both expired rows must be deleted regardless of severity/action")

	require.False(t, reconciliationRowExists(t, ctx, tdb, oldPassed))
	require.False(t, reconciliationRowExists(t, ctx, tdb, oldCritical))
	require.True(t, reconciliationRowExists(t, ctx, tdb, exactCutoff), "row exactly at cutoff must be retained")
	require.True(t, reconciliationRowExists(t, ctx, tdb, newPassed))
	require.True(t, reconciliationRowExists(t, ctx, tdb, newCritical))

	var deletedAgain int
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		deletedAgain, err = repo.DeleteOlderThan(ctx, tx, cutoff)
		return err
	}))
	require.Equal(t, 0, deletedAgain, "repeated cleanup must be idempotent")

	var remaining int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM reconciliation_results`).Scan(&remaining))
	require.Equal(t, 3, remaining)
}

func TestReconciliationRepository_RetentionConcurrentCleanupIsSafe(t *testing.T) {
	ctx := context.Background()
	tdb, appDB, cleanup := setupReconciliationRetentionTest(t)
	defer cleanup()
	repo := NewReconciliationRepository(*appDB)

	cutoff := time.Now().UTC().Truncate(time.Second)
	oldCreatedAt := cutoff.Add(-time.Hour)
	newCreatedAt := cutoff.Add(time.Hour)

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO reconciliation_results (
			id, checked_at, total_accounts, mismatched_accounts,
			severity, details, action_taken, auto_repaired,
			double_check_passed, created_at
		)
		SELECT gen_random_uuid(), $1, 0, 0, 'passed', '{}'::jsonb, 'none', false, false, $1
		FROM generate_series(1, 200)
	`, oldCreatedAt)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO reconciliation_results (
			id, checked_at, total_accounts, mismatched_accounts,
			severity, details, action_taken, auto_repaired,
			double_check_passed, created_at
		)
		SELECT gen_random_uuid(), $1, 0, 0, 'passed', '{}'::jsonb, 'none', false, false, $1
		FROM generate_series(1, 20)
	`, newCreatedAt)
	require.NoError(t, err)

	type result struct {
		deleted int
		err     error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var deleted int
			err := appDB.WithTx(ctx, func(tx db.Tx) error {
				var err error
				deleted, err = repo.DeleteOlderThan(ctx, tx, cutoff)
				return err
			})
			results <- result{deleted: deleted, err: err}
		}()
	}
	wg.Wait()
	close(results)

	totalDeleted := 0
	for item := range results {
		require.NoError(t, item.err)
		totalDeleted += item.deleted
	}
	require.Equal(t, 200, totalDeleted, "concurrent cleanups must collectively delete each expired row exactly once")

	var oldRemaining, newRemaining int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM reconciliation_results WHERE created_at = $1`, oldCreatedAt).Scan(&oldRemaining))
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM reconciliation_results WHERE created_at = $1`, newCreatedAt).Scan(&newRemaining))
	require.Equal(t, 0, oldRemaining)
	require.Equal(t, 20, newRemaining)
}
