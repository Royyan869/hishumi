//go:build integration

// PostgreSQL proofs for the Promotion cutover write-freeze authority.
// Mock-free: every claim below is proven against the real lock manager,
// the real transaction engine, and the real migration runner.
package cutover_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func setFrozen(t *testing.T, pool *pgxpool.Pool, frozen bool) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`UPDATE public.promotion_cutover_freeze SET frozen = $1, generation = generation + 1, frozen_at = CASE WHEN $1 THEN clock_timestamp() ELSE NULL END, updated_at = clock_timestamp() WHERE id = 1`,
		frozen,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`UPDATE public.promotion_cutover_freeze SET frozen = false, frozen_at = NULL, updated_at = clock_timestamp() WHERE id = 1`,
		)
	})
}

func TestFreezeGuard_AllowsWhenUnfrozen(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	setFrozen(t, tdb.Pool(), false)
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return cutover.AssertWritable(ctx, tx)
	})
	require.NoError(t, err)
}

func TestFreezeGuard_RejectsWhenFrozen(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	setFrozen(t, tdb.Pool(), true)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		if err := cutover.AssertWritable(ctx, tx); err != nil {
			return err
		}
		_, execErr := tx.Exec(ctx, `SELECT 1`)
		return execErr
	})
	require.ErrorIs(t, err, cutover.ErrPromotionFrozen)
}

func dedicatedPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	// Concurrency proofs hold several open transactions at once. The shared
	// test pool is small and also serves cleanup work, so these tests use a
	// dedicated pool sized for the proof — pool exhaustion must never be
	// mistaken for lock serialization.
	cfg, err := config.Load()
	require.NoError(t, err)
	pcfg, err := pgxpool.ParseConfig(cfg.Database.GetTestDSN())
	require.NoError(t, err)
	pcfg.MaxConns = 16
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func TestFreezeGuard_ConcurrentSharedHolders(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	setFrozen(t, tdb.Pool(), false)
	pool := dedicatedPool(t, ctx)

	const holders = 6
	entered := make(chan struct{}, holders)
	release := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, holders)
	for i := 0; i < holders; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			conn, err := pool.Acquire(ctx)
			if err != nil {
				errs[i] = err
				return
			}
			defer conn.Release()
			tx, err := conn.Begin(ctx)
			if err != nil {
				errs[i] = err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx,
				`SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0))`, cutover.AdvisoryLockKey,
			); err != nil {
				errs[i] = err
				return
			}
			entered <- struct{}{}
			<-release
			if err := tx.Commit(ctx); err != nil {
				errs[i] = err
			}
		}(i)
	}
	for i := 0; i < holders; i++ {
		select {
		case <-entered:
		case <-time.After(30 * time.Second):
			t.Fatal("shared holders did not all acquire concurrently: writers serialize")
		}
	}
	close(release)
	wg.Wait()
	for i, err := range errs {
		require.NoError(t, err, "holder %d", i)
	}
}

// TestFreezeGuard_NewWriterCannotCommitPastFreeze proves the core safety
// property without assuming anything about lock-queue fairness: a writer
// that arrives while the exclusive freeze is waiting either proceeds
// pre-freeze (legal, observed frozen=false) or is rejected post-freeze.
// In NEITHER case may a write commit after the freeze commit.
func TestFreezeGuard_NewWriterCannotCommitPastFreeze(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	setFrozen(t, tdb.Pool(), false)
	pool := dedicatedPool(t, ctx)
	withTx := func(fn func(tx db.Tx) error) error {
		database := db.NewFromPool(pool)
		return database.WithTx(ctx, fn)
	}

	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS cutover_test_markers (
			id serial PRIMARY KEY,
			observed_frozen boolean NOT NULL,
			observed_at timestamptz NOT NULL DEFAULT clock_timestamp()
		)`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS cutover_test_markers`)
	})

	holderTx, err := pool.Begin(ctx)
	require.NoError(t, err)
	_, err = holderTx.Exec(ctx,
		`SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0))`, cutover.AdvisoryLockKey)
	require.NoError(t, err)

	freezeDone := make(chan time.Time, 1)
	freezeErr := make(chan error, 1)
	go func() {
		fctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		conn, err := tdb.Pool().Acquire(fctx)
		if err != nil {
			freezeErr <- err
			return
		}
		defer conn.Release()
		// Explicit transaction: the xact-scoped exclusive lock must survive
		// until the freeze UPDATE commits.
		tx, err := conn.Begin(fctx)
		if err != nil {
			freezeErr <- err
			return
		}
		defer func() { _ = tx.Rollback(fctx) }()
		if _, err := tx.Exec(fctx,
			`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, cutover.AdvisoryLockKey,
		); err != nil {
			freezeErr <- err
			return
		}
		var committed time.Time
		if err := tx.QueryRow(fctx, `
			UPDATE public.promotion_cutover_freeze
			SET frozen = true, generation = generation + 1,
			    frozen_at = clock_timestamp(), updated_at = clock_timestamp()
			WHERE id = 1 RETURNING frozen_at`,
		).Scan(&committed); err != nil {
			freezeErr <- err
			return
		}
		if err := tx.Commit(fctx); err != nil {
			freezeErr <- err
			return
		}
		freezeDone <- committed
	}()

	// Let the freeze request reach the wait queue behind the holder.
	time.Sleep(2 * time.Second)

	newcomerOutcome := make(chan error, 1)
	go func() {
		nctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		newcomerOutcome <- withTx(func(tx db.Tx) error {
			if err := cutover.AssertWritable(nctx, tx); err != nil {
				return err
			}
			_, err := tx.Exec(nctx,
				`INSERT INTO cutover_test_markers (observed_frozen) VALUES (false)`)
			return err
		})
	}()

	// The pre-freeze holder commits legal pre-freeze work; the freeze then
	// proceeds. This is the drain-by-wait half of the protocol.
	_, err = holderTx.Exec(ctx, `INSERT INTO cutover_test_markers (observed_frozen) VALUES (false)`)
	require.NoError(t, err)
	require.NoError(t, holderTx.Commit(ctx))

	var freezeCommit time.Time
	select {
	case freezeCommit = <-freezeDone:
	case err := <-freezeErr:
		t.Fatalf("freeze failed: %v", err)
	case <-time.After(60 * time.Second):
		t.Fatal("freeze did not complete after holder commit")
	}

	select {
	case err := <-newcomerOutcome:
		if err != nil {
			require.ErrorIs(t, err, cutover.ErrPromotionFrozen,
				"newcomer must either commit pre-freeze or be rejected with frozen")
		}
	case <-time.After(60 * time.Second):
		t.Fatal("newcomer transaction did not finish")
	}

	// Hard invariant: no marker may carry a statement timestamp after the
	// freeze commit — no write committed past the freeze, regardless of how
	// the lock queue ordered the newcomer.
	var late int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM cutover_test_markers WHERE observed_at > $1`, freezeCommit,
	).Scan(&late))
	require.Equal(t, 0, late, "a write committed after the freeze commit")

	var observedTrue int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM cutover_test_markers WHERE observed_frozen`).Scan(&observedTrue))
	require.Equal(t, 0, observedTrue)

	// Restore unfrozen for the shared test database.
	setFrozen(t, tdb.Pool(), false)
}

func TestFreezeGuard_MissingAuthorityFailClosed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	// Missing table: DROP inside a transaction and roll back, so no other
	// test observes the outage.
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `DROP TABLE public.promotion_cutover_freeze`); err != nil {
			return err
		}
		assertErr := cutover.AssertWritable(ctx, tx)
		rbErr := tx.Rollback(ctx)
		require.NoError(t, rbErr)
		return assertErr
	})
	require.ErrorIs(t, err, cutover.ErrFreezeAuthorityMissing)

	// Missing row: DELETE inside a transaction and roll back.
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM public.promotion_cutover_freeze WHERE id = 1`); err != nil {
			return err
		}
		assertErr := cutover.AssertWritable(ctx, tx)
		rbErr := tx.Rollback(ctx)
		require.NoError(t, rbErr)
		return assertErr
	})
	require.ErrorIs(t, err, cutover.ErrFreezeAuthorityMissing)

	// The authority is intact after both rolled-back probes.
	var frozen bool
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT frozen FROM public.promotion_cutover_freeze WHERE id = 1`).Scan(&frozen))
	require.False(t, frozen)
}
