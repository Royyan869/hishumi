// Package testdb provides isolated database testing infrastructure.
//
// It ensures tests use a separate test database (hishumi_test) instead of
// the development database, preventing test data from polluting development.
//
// USAGE:
//
//	testDB, cleanup := testdb.Setup(t)
//	defer cleanup()
//
//	// Use testDB in your tests
//	testDB.WithTx(ctx, func(tx db.Tx) error {
//	    // ... test code
//	    return nil
//	})
package testdb

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/migration"
)

var (
	migrateOnce sync.Once
	migrateErr  error
)

const testDBMigrationLockKey = "hishumi:testdb:migrations"

// appendOnlyTables are immutable history ledgers. Row-level BEFORE DELETE
// triggers reject application deletes by design, so per-test cleanup resets
// them with TRUNCATE — a DDL-level reset that does not execute row triggers —
// keeping the append-only guard intact on every application path.
// TRUNCATE ... CASCADE also clears tables that reference them (e.g.
// commerce_restrictions.last_violation_id).
var appendOnlyTables = map[string]bool{
	"audit_events":        true,
	"commerce_violations": true,
}

// testDBBootstrapBeforeReset is a test hook that fires after the advisory lock
// has been acquired and before the disposable schema is reset.
var testDBBootstrapBeforeReset func()

// TestDB wraps a database connection for testing with cleanup utilities.
type TestDB struct {
	pool     *pgxpool.Pool
	config   *config.Config
	database string
}

// Setup creates and initializes a test database connection.
//
// It:
//  1. Connects to the test database (hishumi_test by default)
//  2. Runs migrations if not already run (cached per test run)
//  3. Returns a cleanup function that truncates all tables
//
// The cleanup function ensures tests don't leave data behind.
//
// IMPORTANT: This will NEVER connect to the development database.
// If test database cannot be used, it will fail the test immediately.
//
// LIFECYCLE LOCK: Setup acquires a PostgreSQL advisory lock that is held for
// the entire lifetime of the test binary (migration + tests + cleanup).
// This prevents a concurrent test binary from dropping the public schema
// while this binary's tests are actively using it. The lock is released
// during cleanup, after TruncateAll completes.
func Setup(t *testing.T, cfg *config.Config) (*TestDB, func()) {
	t.Helper()

	// SAFETY CHECK: Verify we're not accidentally using dev database
	testDBName := cfg.Database.TestName
	if testDBName == "" || testDBName == cfg.Database.Name {
		t.Fatalf("TEST DB SAFETY FAIL: Test database name '%s' conflicts with main database '%s'. Set DB_TEST_NAME environment variable.",
			testDBName, cfg.Database.Name)
	}

	// Parse test DSN
	dsn := cfg.Database.GetTestDSN()

	// Acquire the lifecycle advisory lock BEFORE migrations.
	// This lock is held through migration, test execution, and cleanup,
	// preventing concurrent test binaries from dropping the public schema
	// while this binary's tests are active.
	if err := acquireLifecycleLock(dsn); err != nil {
		if isDatabaseUnreachable(err) {
			// The test database is simply not running: skip fast instead of
			// hanging until the package timeout. CI sets REQUIRE_TEST_DB=true
			// so a missing database still fails the build.
			if os.Getenv("REQUIRE_TEST_DB") == "true" {
				t.Fatalf("Test database unreachable (REQUIRE_TEST_DB=true): %v", err)
			}
			t.Skipf("SKIPPED: test database unreachable — start it with `docker compose up -d postgres`: %v", err)
		}
		t.Fatalf("Failed to acquire lifecycle advisory lock: %v", err)
	}

	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		releaseLifecycleLock()
		t.Fatalf("Failed to parse test DSN: %v\nDSN: %s", err, redactPassword(dsn))
	}

	// Limit connections for tests
	poolConfig.MaxConns = 5
	poolConfig.MinConns = 0

	// Run migrations (once per test run)
	migrateOnce.Do(func() {
		migrateErr = runMigrationsRaw(cfg, t.Logf)
	})
	if migrateErr != nil {
		releaseLifecycleLock()
		// Unreachable or stuck database: skip fast (CI forces a failure with
		// REQUIRE_TEST_DB=true) rather than failing a package for missing infra.
		if isDatabaseUnreachable(migrateErr) {
			if os.Getenv("REQUIRE_TEST_DB") == "true" {
				t.Fatalf("Test database migration failed (REQUIRE_TEST_DB=true): %v", migrateErr)
			}
			t.Skipf("SKIPPED: test database migration did not finish — is another test run holding it? %v", migrateErr)
		}
		t.Fatalf("Failed to run test database migrations: %v", migrateErr)
	}

	poolCtx, poolCancel := context.WithTimeout(context.Background(), connectionTimeout)
	defer poolCancel()

	pool, err := pgxpool.NewWithConfig(poolCtx, poolConfig)
	if err != nil {
		releaseLifecycleLock()
		t.Fatalf("Failed to connect to test database '%s': %v\n\nHINT: Ensure test database exists:\n  createdb -U %s -h %s -p %s %s\n  Or use docker exec:\n  docker exec -it hishumi-postgres createdb -U hishumi hishumi_test",
			testDBName, err, cfg.Database.User, cfg.Database.Host, cfg.Database.Port, testDBName)
	}

	// Verify we're actually connected to test DB (not dev!)
	var currentDB string
	err = pool.QueryRow(poolCtx, "SELECT current_database()").Scan(&currentDB)
	if err != nil {
		releaseLifecycleLock()
		pool.Close()
		t.Fatalf("Failed to verify test database: %v", err)
	}

	if currentDB != testDBName {
		releaseLifecycleLock()
		pool.Close()
		t.Fatalf("TEST DB SAFETY FAIL: Connected to '%s' but expected '%s'. This indicates a configuration error.", currentDB, testDBName)
	}

	tdb := &TestDB{
		pool:     pool,
		config:   cfg,
		database: currentDB,
	}

	// Return cleanup function
	cleanup := func() {
		if t.Failed() {
			// On test failure, keep data for debugging
			t.Logf("Test failed - database '%s' NOT cleaned up for inspection", currentDB)
		} else {
			// On success, truncate all tables.
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), truncateTimeout)
			defer cleanupCancel()
			pool.Close()
			if err := tdb.TruncateAll(cleanupCtx); err != nil {
				// Surface cleanup failures: silent residue contaminates the
				// next test in this binary, so a failed reset is a test failure.
				t.Errorf("test database cleanup failed: %v", err)
			}
			// Release the lifecycle advisory lock after cleanup.
			// This allows a waiting concurrent test binary to proceed.
			releaseLifecycleLock()
			return
		}
		pool.Close()
		releaseLifecycleLock()
	}

	return tdb, cleanup
}

// SetupDB is a convenience wrapper that loads config and calls Setup.
//
// It walks up the directory tree from the test binary's working directory to
// find the backend .env file. When running tests from a nested package such
// as internal/identity/auth/delivery/http, the working directory is that
// package's directory, not backend/. Without this walk the godotenv.Load()
// inside config.Load() silently skips the file, causing DB_NAME to be unset
// and config.Load() to fail with "DB_NAME is required but not set".
func SetupDB(t *testing.T) (*TestDB, func()) {
	t.Helper()

	loadDotEnvFromParents(t)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Failed to load config: %v", err)
	}

	// Check for TEST_MODE env var
	if os.Getenv("TEST_MODE") == "true" {
		t.Log("TEST_MODE=true - using isolated test database")
	}

	return Setup(t, cfg)
}

// loadDotEnvFromParents walks up from the current working directory looking
// for a .env file (up to 8 levels). This is needed because go test sets the
// working directory to the package directory, not the module/backend root where
// .env lives.
//
// Only the first .env found is loaded. If none is found, the function returns
// silently — callers rely on explicit environment variables in that case (e.g.
// CI).
func loadDotEnvFromParents(t *testing.T) {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		return
	}

	for i := 0; i < 8; i++ {
		candidate := filepath.Join(dir, ".env")
		if _, statErr := os.Stat(candidate); statErr == nil {
			if loadErr := godotenv.Load(candidate); loadErr != nil {
				t.Logf("testdb: loaded .env from %s", candidate)
			}
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
}

// WithTx executes a function within a transaction.
//
// Goexit-safe (PASS_19D): fn commonly calls testify's require.* (or
// t.Fatal), which aborts the calling goroutine via runtime.Goexit rather
// than a normal return. When that happens mid-call, the assignment that
// would have captured fn's returned error never executes — so a rollback
// guarded by checking that outer error variable never fires, and the
// transaction (and its pooled connection) leaks forever. That leak then
// hangs any later pgxpool.Pool.Close() in test cleanup, waiting forever for
// a connection that will never be released (observed as a 600s test hang in
// TestForSaleStockRoundTrip_MultiQty). Guarding the deferred rollback with a
// "committed" flag set only after a successful Commit fixes this: the defer
// still runs during Goexit unwinding (it's registered on this function's own
// stack frame, which Goexit unwinds through), and "committed" is false on
// every exit path except an actual commit — normal error return, panic, or
// Goexit alike.
func (tdb *TestDB) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	pgxTx, err := tdb.pool.Begin(ctx)
	if err != nil {
		return err
	}
	tx := &dbTx{tx: pgxTx}

	committed := false
	defer func() {
		if !committed {
			pgxTx.Rollback(ctx)
		}
	}()

	if err := fn(tx); err != nil {
		return err
	}

	if err := pgxTx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

// Pool returns the underlying pgxpool.Pool for direct queries.
func (tdb *TestDB) Pool() *pgxpool.Pool {
	return tdb.pool
}

// DatabaseName returns the name of the test database.
func (tdb *TestDB) DatabaseName() string {
	return tdb.database
}

// TruncateAll clears per-test data from the disposable test database.
//
// Ordinary tables are cleaned with targeted DELETEs in FK-safe order (children
// before parents) so cleanup cost tracks the data a test wrote rather than the
// whole schema. Immutable ledgers (appendOnlyTables) reject DELETE by design:
// they are reset with a single TRUNCATE ... CASCADE, which does not execute
// row-level triggers, so the append-only guard stays intact on every
// application path. If the FK graph among dirty tables has a cycle, cleanup
// falls back to TRUNCATE ... CASCADE with session_replication_role='replica'.
//
// This is called automatically by the cleanup function on test success.
func (tdb *TestDB) TruncateAll(ctx context.Context) error {
	// Use a fresh cleanup connection so teardown does not depend on the
	// live test pool being able to hand out an idle connection. Repeated
	// integration runs can briefly exhaust the test pool if a test leaks a
	// connection; cleanup still needs to succeed so the next iteration starts
	// from a clean database.
	cleanupDB, err := db.New(ctx, db.Config{ConnString: tdb.config.Database.GetTestDSN()})
	if err != nil {
		return fmt.Errorf("open cleanup database: %w", err)
	}
	defer cleanupDB.Close()

	pool := cleanupDB.Pool()

	// Collect all user table names. schema_migrations is the ledger,
	// canonical_geographies is the ONE Geography Master, and
	// promotion_cutover_freeze is the cutover authority — all three are
	// reference/environment state that must survive per-test truncation
	// (the freeze row is seeded once per test binary and individual tests
	// toggle it; truncation must never delete it).
	rows, err := pool.Query(ctx, `
		SELECT tablename
		FROM pg_tables
		WHERE schemaname = 'public'
		  AND tablename NOT IN ('schema_migrations', 'canonical_geographies', 'promotion_cutover_freeze')
		ORDER BY tablename;
	`)
	if err != nil {
		return fmt.Errorf("query tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return fmt.Errorf("scan table name: %w", err)
		}
		tables = append(tables, table)
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate tables: %w", err)
	}

	if len(tables) == 0 {
		return nil
	}

	// Only clean tables that actually contain rows. A TRUNCATE statement has
	// a fixed per-relation cost (observed ~0.5s per relation on
	// Docker-Desktop-grade volumes); worse, TRUNCATE ... CASCADE from a core
	// table such as `users` walks the entire FK graph (~100 relations ≈ 50s
	// of cleanup per test). Probing each table with a cheap EXISTS (~3ms)
	// keeps the steady-state cleanup at the handful of tables a typical
	// test actually dirties.
	dirty, err := nonEmptyTables(ctx, pool, tables)
	if err != nil {
		return err
	}
	if len(dirty) == 0 {
		return nil
	}

	// Immutable ledgers reject DELETE by design; reset them with TRUNCATE,
	// which does not fire row-level triggers, then re-probe so the DELETE
	// pass only covers tables that still hold rows (CASCADE may have cleared
	// referencing tables such as commerce_restrictions).
	var immutable []string
	for _, table := range dirty {
		if appendOnlyTables[table] {
			immutable = append(immutable, table)
		}
	}
	if len(immutable) > 0 {
		quoted := make([]string, len(immutable))
		for i, table := range immutable {
			quoted[i] = fmt.Sprintf("%q", table)
		}
		if _, err := pool.Exec(ctx,
			fmt.Sprintf("TRUNCATE TABLE %s CASCADE;", strings.Join(quoted, ", ")),
		); err != nil {
			return fmt.Errorf("truncate append-only tables: %w", err)
		}
		dirty, err = nonEmptyTables(ctx, pool, dirty)
		if err != nil {
			return err
		}
		if len(dirty) == 0 {
			return nil
		}
	}

	// Clean the dirty tables with targeted DELETEs in FK-safe order
	// (children before parents) instead of TRUNCATE ... CASCADE. DELETE only
	// touches tables that hold rows, and ON DELETE CASCADE actions fire
	// per-row (tiny here), so cleanup cost tracks actual data instead of
	// the whole schema. If the dependency graph cannot be ordered (cycle
	// among dirty tables), fall back to the original TRUNCATE CASCADE.
	ordered, orderErr := topoSortTablesByFK(ctx, pool, dirty)
	if orderErr != nil {
		tableList := strings.Join(dirty, ", ")
		if _, err := pool.Exec(ctx, "SET session_replication_role = 'replica';"); err != nil {
			return fmt.Errorf("disable triggers: %w", err)
		}
		if _, err := pool.Exec(ctx, fmt.Sprintf("TRUNCATE TABLE %s CASCADE;", tableList)); err != nil {
			return fmt.Errorf("truncate all tables: %w", err)
		}
		if _, err := pool.Exec(ctx, "SET session_replication_role = 'origin';"); err != nil {
			return fmt.Errorf("enable triggers: %w", err)
		}
		return nil
	}

	// Delete children first so per-row FK checks (NO ACTION / RESTRICT) and
	// ON DELETE CASCADE actions always see an empty or self-owned child.
	// The session runs with triggers enabled (origin) on purpose: ON DELETE
	// CASCADE is a trigger and must fire.
	for i, table := range ordered {
		if _, err := pool.Exec(ctx, fmt.Sprintf("DELETE FROM %q;", table)); err != nil {
			return fmt.Errorf("delete from %s (%d/%d): %w", table, i+1, len(ordered), err)
		}
	}

	return nil
}

// nonEmptyTables returns the candidate tables that currently hold at least
// one row. Probing with EXISTS keeps cleanup proportional to the data a test
// actually wrote instead of the whole schema.
func nonEmptyTables(ctx context.Context, pool *pgxpool.Pool, candidates []string) ([]string, error) {
	nonEmpty := make([]string, 0, len(candidates))
	for _, table := range candidates {
		var exists bool
		if err := pool.QueryRow(ctx,
			fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %q LIMIT 1)", table),
		).Scan(&exists); err != nil {
			return nil, fmt.Errorf("probe table %s: %w", table, err)
		}
		if exists {
			nonEmpty = append(nonEmpty, table)
		}
	}
	return nonEmpty, nil
}

// topoSortTablesByFK returns the given tables ordered so that any table
// referencing another (via a foreign key) comes BEFORE the referenced one —
// the safe DELETE order for children-before-parents cleanup.
func topoSortTablesByFK(ctx context.Context, pool *pgxpool.Pool, tables []string) ([]string, error) {
	inSet := make(map[string]bool, len(tables))
	for _, t := range tables {
		inSet[t] = true
	}

	rows, err := pool.Query(ctx, `
		SELECT child.relname AS child_table, parent.relname AS parent_table
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON kcu.constraint_name = tc.constraint_name
		 AND kcu.table_schema = tc.table_schema
		JOIN information_schema.constraint_column_usage ccu
		  ON ccu.constraint_name = tc.constraint_name
		 AND ccu.table_schema = tc.table_schema
		JOIN pg_class child
		  ON child.relname = tc.table_name
		 AND child.relnamespace = to_regnamespace(tc.table_schema)
		JOIN pg_class parent
		  ON parent.relname = ccu.table_name
		 AND parent.relnamespace = to_regnamespace(ccu.table_schema)
		WHERE tc.constraint_type = 'FOREIGN KEY'
		  AND tc.table_schema = 'public'
	`)
	if err != nil {
		return nil, fmt.Errorf("query fk edges: %w", err)
	}
	defer rows.Close()

	// parentsOf[child] lists the (in-set) tables the child references —
	// when a child is ordered, each parent's outstanding-child count drops.
	parentsOf := make(map[string][]string)
	inDegree := make(map[string]int, len(tables))
	for _, t := range tables {
		inDegree[t] = 0
	}
	for rows.Next() {
		var child, parent string
		if err := rows.Scan(&child, &parent); err != nil {
			return nil, fmt.Errorf("scan fk edge: %w", err)
		}
		if child == parent || !inSet[child] || !inSet[parent] {
			continue
		}
		// child must be deleted BEFORE parent.
		parentsOf[child] = append(parentsOf[child], parent)
		inDegree[parent]++
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate fk edges: %w", err)
	}

	// Kahn: repeatedly take a table whose children are all already ordered.
	ordered := make([]string, 0, len(tables))
	remaining := make(map[string]int, len(inDegree))
	for k, v := range inDegree {
		remaining[k] = v
	}
	for len(ordered) < len(tables) {
		progressed := false
		for _, t := range tables {
			if _, done := remaining[t]; !done || remaining[t] != 0 {
				continue
			}
			ordered = append(ordered, t)
			delete(remaining, t)
			for _, parent := range parentsOf[t] {
				remaining[parent]--
			}
			progressed = true
		}
		if !progressed {
			// Cycle among dirty tables — caller falls back to TRUNCATE.
			return nil, fmt.Errorf("fk cycle among dirty tables")
		}
	}
	return ordered, nil
}

// dbTx wraps pgx.Tx to implement db.Tx interface
type dbTx struct {
	tx pgx.Tx
}

func (t *dbTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return t.tx.QueryRow(ctx, sql, args...)
}

func (t *dbTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return t.tx.Query(ctx, sql, args...)
}

func (t *dbTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return t.tx.Exec(ctx, sql, args...)
}

func (t *dbTx) Commit(ctx context.Context) error {
	return t.tx.Commit(ctx)
}

func (t *dbTx) Rollback(ctx context.Context) error {
	return t.tx.Rollback(ctx)
}

// runMigrations runs database migrations on the test database using the
// canonical migration executor.
func runMigrations(cfg *config.Config, t *testing.T) error {
	return runMigrationsWithLogger(cfg, t.Logf)
}

// runMigrationsWithLogger resets the test database schema and applies all
// pending migrations. It acquires its own advisory lock to serialize
// concurrent callers across test binaries that share hishumi_test.
//
// NOTE: This function is also called directly by
// TestConcurrentBootstrapSerialization, so it must retain its own lock
// acquisition. For the normal Setup path, the lifecycle lock in Setup
// provides broader protection (see runMigrationsRaw).
func runMigrationsWithLogger(cfg *config.Config, logf func(string, ...any)) error {
	// Acquire a per-call advisory lock so concurrent callers serialize.
	resetPool, err := pgxpool.New(context.Background(), cfg.Database.GetTestDSN())
	if err != nil {
		return fmt.Errorf("open migration lock pool: %w", err)
	}
	defer resetPool.Close()

	lockConn, err := resetPool.Acquire(context.Background())
	if err != nil {
		return fmt.Errorf("acquire migration lock connection: %w", err)
	}
	defer lockConn.Release()

	if _, err := lockConn.Exec(context.Background(), `SELECT pg_advisory_lock(hashtextextended($1, 0))`, testDBMigrationLockKey); err != nil {
		return fmt.Errorf("acquire migration bootstrap lock: %w", err)
	}
	defer func() {
		_, _ = lockConn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, testDBMigrationLockKey)
	}()

	return runMigrationsRaw(cfg, logf)
}

// lifecycleLockPool holds the pool created by acquireLifecycleLock.
// It is closed in releaseLifecycleLock after the connection is released,
// preventing a connection leak per Setup() call.
var lifecycleLockPool *pgxpool.Pool

// lifecycleLockConn holds the advisory lock connection for the entire
// test binary lifecycle (migration + test execution + cleanup).
var lifecycleLockConn *pgxpool.Conn

// acquireLifecycleLock acquires the advisory lock that spans the entire
// test binary lifecycle (migration + test execution + cleanup).
// This prevents a concurrent test binary from dropping the public schema
// while this binary's tests are actively using it.
func acquireLifecycleLock(dsn string) error {
	// BOUNDED DIAL: without a deadline, acquiring against an unreachable
	// host blocks until the whole package times out — the suite reads as a
	// hang instead of an answer. Every wait here shares connectionTimeout.
	ctx, cancel := context.WithTimeout(context.Background(), connectionTimeout)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("open lifecycle lock connection: %w", err)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		pool.Close()
		return fmt.Errorf("acquire lifecycle lock connection: %w", err)
	}

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1, 0))`, testDBMigrationLockKey); err != nil {
		conn.Release()
		pool.Close()
		return fmt.Errorf("acquire lifecycle advisory lock: %w", err)
	}
	lifecycleLockPool = pool
	lifecycleLockConn = conn
	return nil
}

// isDatabaseUnreachable reports whether err means the database is simply not
// running (dial refused, DNS dead, timeout) rather than a misconfiguration
// such as a wrong test-DB name — the first must skip fast, the second must
// fail loudly.
func isDatabaseUnreachable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "connect: ")
}

// releaseLifecycleLock releases the advisory lock acquired by
// acquireLifecycleLock. It is safe to call even if no lock is held.
func releaseLifecycleLock() {
	if lifecycleLockConn != nil {
		_, _ = lifecycleLockConn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, testDBMigrationLockKey)
		lifecycleLockConn.Release()
		lifecycleLockConn = nil
	}
	if lifecycleLockPool != nil {
		lifecycleLockPool.Close()
		lifecycleLockPool = nil
	}
}

// runMigrationsRaw resets the test database schema and applies all pending
// migrations. It does NOT manage advisory locks — the caller is
// responsible for serialization.
func runMigrationsRaw(cfg *config.Config, logf func(string, ...any)) error {
	// Resolve the chain through pkg/migration — the single authority for where
	// the migration chain lives. A missing chain is a hard error: silently
	// skipping migrations leaves every testdb-backed test running against an
	// empty schema, which surfaces as unrelated failures instead of a setup bug.
	migrationsDir, err := migration.ResolveDir(".")
	if err != nil {
		return fmt.Errorf("locate migration chain: %w", err)
	}

	// Discard any stale public-schema objects and the extensions that the
	// canonical migration chain recreates. This keeps the disposable test
	// database alive while still giving us a clean bootstrap state.
	// BOUNDED: every wait below shares one deadline so a blocked DDL lock
	// surfaces as an error instead of an infinite hang.
	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancelMigrate()

	resetPool, err := pgxpool.New(context.Background(), cfg.Database.GetTestDSN())
	if err != nil {
		return fmt.Errorf("open migration cleanup connection: %w", err)
	}
	defer resetPool.Close()

	conn, err := resetPool.Acquire(migrateCtx)
	if err != nil {
		return fmt.Errorf("acquire migration cleanup connection: %w", err)
	}
	defer conn.Release()

	if testDBBootstrapBeforeReset != nil {
		testDBBootstrapBeforeReset()
	}

	for _, stmt := range []string{
		`DROP EXTENSION IF EXISTS btree_gist CASCADE`,
		`DROP EXTENSION IF EXISTS "uuid-ossp" CASCADE`,
		`DROP EXTENSION IF EXISTS pgcrypto CASCADE`,
		`DROP SCHEMA IF EXISTS public CASCADE`,
		`CREATE SCHEMA IF NOT EXISTS public`,
	} {
		if _, err := conn.Exec(migrateCtx, stmt); err != nil {
			return fmt.Errorf("reset statement %q: %w", stmt, err)
		}
	}
	resetPool.Reset()

	// Start a fresh pool for the actual migration run so the executor sees
	// the rebuilt schema through brand-new sessions.
	runPool, err := pgxpool.New(context.Background(), cfg.Database.GetTestDSN())
	if err != nil {
		return fmt.Errorf("open migration run connection: %w", err)
	}
	defer runPool.Close()

	// Cutover freeze authority: the canonical baseline carries
	// public.promotion_cutover_freeze (table + unfrozen seed row), so no
	// pre-migration operator bootstrap is needed. The flag is normalized to
	// unfrozen after the run; tests toggle it per test. (Pre-baseline, the
	// standalone ops artifact had to be applied first because migration
	// 000211 asserted the authority before creating anything.)
	if err := migration.Run(migrateCtx, runPool, migrationsDir); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	if _, err := runPool.Exec(migrateCtx,
		`UPDATE public.promotion_cutover_freeze SET frozen = false, generation = generation + 1, frozen_at = NULL, reason = 'testdb bootstrap', updated_at = clock_timestamp() WHERE id = 1`,
	); err != nil {
		return fmt.Errorf("unfreeze after migration: %w", err)
	}

	// Seed the ONE canonical Geography Master so every testdb-backed test
	// runs against the real reference data. Idempotent.
	if err := geography.Seed(migrateCtx, runPool); err != nil {
		return fmt.Errorf("seed canonical geography: %w", err)
	}

	if logf != nil {
		logf("Test database migrations completed using canonical runner")
	}
	return nil
}

// Connection timeout for test database
const connectionTimeout = 10 * time.Second

// migrationTimeout bounds the schema reset + migration run. Without it a
// stale session holding a DDL lock blocks the suite forever — which reads as
// a hang, not as a failure.
//
// The bound must cover the FULL canonical chain on cold hardware: the chain
// has grown past 130 migrations (including the full Geography Master) and a
// full run measured ~220s on a Windows dev box (2026-10). The old 60s/180s
// budgets aborted mid-chain on every bootstrap, which skipped every
// testdb-backed integration test.
const migrationTimeout = 420 * time.Second

// truncateTimeout bounds the post-test TruncateAll cleanup. The cleanup issues
// ONE `TRUNCATE ... CASCADE` across every public table (~110+) with
// session_replication_role=replica; on a slow Docker/Windows volume this
// measured ~102s (2026-10), which the previous 120s budget intermittently
// exceeded — so the teardown timed out and orphaned test rows in hishumi_test.
// The budget is raised so a slow-but-healthy teardown completes instead of
// leaving residue for the next run.
const truncateTimeout = 300 * time.Second

// redactPassword removes password from DSN for safe logging
func redactPassword(dsn string) string {
	// Simple regex replacement for password field
	result := ""
	passIdx := indexOf(dsn, "password=")
	if passIdx == -1 {
		return dsn
	}
	result = dsn[:passIdx+9] // "password="

	// Find end of password value
	endIdx := passIdx + 9
	for endIdx < len(dsn) && dsn[endIdx] != ' ' && dsn[endIdx] != '\'' {
		endIdx++
	}

	result += "*****"
	if endIdx < len(dsn) {
		result += dsn[endIdx:]
	}
	return result
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
