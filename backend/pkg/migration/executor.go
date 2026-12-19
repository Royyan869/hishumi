// Package migration provides the canonical PostgreSQL migration executor.
//
// It is the single authority for the whole migration concern: locating the
// chain (ResolveDir), splitting statements (Split), loading versions
// (LoadMigrations), applying them in order (Run), reading the applied ledger
// (LoadApplied), and validating exact chain/ledger identity (ValidateApplied).
// cmd/migrate is a thin CLI over this package and pkg/testdb bootstraps through
// it, so production, CI, and tests all execute migrations with identical
// semantics.
//
// The SQL statement splitter handles:
//   - $$ dollar-quoted strings (PL/pgSQL function bodies, DO blocks)
//   - -- single-line comments
//   - /* */ multi-line comments
//   - ” escaped quotes inside string literals
//   - ; statement terminators
//
// Migration tracking uses the production-canonical public.schema_migrations table:
//
//	CREATE TABLE IF NOT EXISTS public.schema_migrations (
//	    version    INTEGER PRIMARY KEY,
//	    name       TEXT NOT NULL,
//	    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
//	);
//
// This package does NOT use golang-migrate. It uses pgx directly.
package migration

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migration is one numbered .up.sql file.
type Migration struct {
	Version int
	Name    string
	UpSQL   string
}

// AppliedMigration is one row from the canonical schema_migrations ledger.
type AppliedMigration struct {
	Version   int
	Name      string
	AppliedAt time.Time
}

// Split splits raw SQL into individual executable statements.
//
// It correctly handles:
//   - $$ dollar-quoted strings (including PL/pgSQL function bodies with
//     embedded BEGIN/END and semicolons)
//   - -- single-line comments (stripped)
//   - /* */ multi-line comments (stripped)
//   - ” escaped quotes inside string literals (doubled single-quote preserved)
//   - ; statement terminators
//
// This is the canonical SQL splitter for every migration path.
func Split(sql string) []string {
	var statements []string
	var current strings.Builder

	runes := []rune(sql)
	n := len(runes)

	i := 0
	for i < n {
		r := runes[i]

		// Single-line comment --
		if r == '-' && i+1 < n && runes[i+1] == '-' {
			// Skip until newline
			for i < n && runes[i] != '\n' {
				i++
			}
			continue
		}

		// Multi-line comment /* */
		if r == '/' && i+1 < n && runes[i+1] == '*' {
			i += 2
			for i < n-1 && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			i += 2
			continue
		}

		// String literal
		if r == '\'' {
			current.WriteRune(r)
			i++
			for i < n {
				current.WriteRune(runes[i])
				if runes[i] == '\'' {
					// Check for escaped quote ''
					if i+1 < n && runes[i+1] == '\'' {
						current.WriteRune(runes[i+1]) // write second ' of ''
						i += 2
						continue
					}
					break
				}
				i++
			}
			i++
			continue
		}

		// Dollar-quoted string $$
		if r == '$' && i+1 < n && runes[i+1] == '$' {
			// Find the closing $$
			current.WriteString("$$")
			i += 2
			for i < n-1 && !(runes[i] == '$' && runes[i+1] == '$') {
				current.WriteRune(runes[i])
				i++
			}
			if i < n-1 {
				current.WriteString("$$")
				i += 2
			}
			continue
		}

		// Statement terminator (semicolon)
		if r == ';' {
			current.WriteRune(r)
			stmt := current.String()
			stmt = cleanupStatement(stmt)
			stmt = strings.TrimSpace(stmt)
			if stmt != "" {
				statements = append(statements, stmt)
			}
			current.Reset()
			i++
			continue
		}

		current.WriteRune(r)
		i++
	}

	// Add remaining content
	if stmt := strings.TrimSpace(current.String()); stmt != "" {
		stmt = cleanupStatement(stmt)
		if strings.TrimSpace(stmt) != "" {
			statements = append(statements, strings.TrimSpace(stmt))
		}
	}

	return statements
}

var (
	trailingCommaSemicolon     = regexp.MustCompile(`,\s*\);`)
	trailingCommaNewlineParen  = regexp.MustCompile(`,\s*\n\s*\)`)
	trailingCommaBeforeClosing = regexp.MustCompile(`,(\s*\))\s*;`)
	multipleEmptyLines         = regexp.MustCompile(`\n\s*\n\s*\n+`)
)

// cleanupStatement removes trailing commas before closing parentheses
// and other common SQL cleanup issues.
func cleanupStatement(stmt string) string {
	// First, handle ",);" -> ");"
	stmt = trailingCommaSemicolon.ReplaceAllString(stmt, ");")

	// Then handle ",\n)" -> "\n)" (comma before newline before paren)
	stmt = trailingCommaNewlineParen.ReplaceAllString(stmt, "\n)")

	// Handle ", )" at end of statement
	stmt = trailingCommaBeforeClosing.ReplaceAllString(stmt, "$1;")

	// Clean up multiple empty lines
	stmt = multipleEmptyLines.ReplaceAllString(stmt, "\n")

	return stmt
}

// CurrentVersion returns the highest applied migration version.
// Returns 0 when no migrations have been applied.
//
// It is a summary helper only. Readiness and boot decisions must use
// LoadApplied + ValidateApplied because a higher unknown version is not proof
// that the database matches this binary's migration chain.
func CurrentVersion(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var version int
	err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM public.schema_migrations`).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("query max migration version: %w", err)
	}
	return version, nil
}

// LoadApplied reads the canonical schema_migrations ledger in version order.
func LoadApplied(ctx context.Context, pool *pgxpool.Pool) ([]AppliedMigration, error) {
	rows, err := pool.Query(ctx, `
		SELECT version, name, applied_at
		FROM public.schema_migrations
		ORDER BY version
	`)
	if err != nil {
		return nil, fmt.Errorf("query applied migrations: %w", err)
	}
	defer rows.Close()

	applied := make([]AppliedMigration, 0)
	for rows.Next() {
		var row AppliedMigration
		if err := rows.Scan(&row.Version, &row.Name, &row.AppliedAt); err != nil {
			return nil, fmt.Errorf("scan applied migration: %w", err)
		}
		applied = append(applied, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate applied migrations: %w", err)
	}
	return applied, nil
}

// verifyAppliedPrefix checks that the applied ledger is an exact prefix of the
// migration chain. Unknown, renamed, reordered, or higher-version entries are
// rejected instead of being treated as compatible history.
func verifyAppliedPrefix(migrations []Migration, applied []AppliedMigration) error {
	if len(migrations) == 0 {
		return fmt.Errorf("migration chain is empty; cannot validate %d applied migration(s)", len(applied))
	}
	if len(applied) > len(migrations) {
		extra := applied[len(migrations)]
		return fmt.Errorf(
			"migration ledger contains unknown applied migration %d_%s (chain has %d migration(s) ending at %d)",
			extra.Version, extra.Name, len(migrations), migrations[len(migrations)-1].Version,
		)
	}
	for i, row := range applied {
		expected := migrations[i]
		if row.Version != expected.Version || row.Name != expected.Name {
			return fmt.Errorf(
				"migration ledger entry %d_%s does not match chain migration %d_%s at position %d",
				row.Version, row.Name, expected.Version, expected.Name, i+1,
			)
		}
	}
	return nil
}

// ValidateApplied requires the applied ledger to match the migration chain
// exactly: every chain migration is present, in order, with the same name, and
// the ledger contains no extra or higher-version entries.
func ValidateApplied(migrations []Migration, applied []AppliedMigration) error {
	if err := verifyAppliedPrefix(migrations, applied); err != nil {
		return err
	}
	if len(applied) != len(migrations) {
		next := migrations[len(applied)]
		return fmt.Errorf("schema is behind migration chain: next migration %d_%s is not applied", next.Version, next.Name)
	}
	return nil
}

// DefaultDir is the canonical directory name of the migration chain,
// relative to the backend module root.
const DefaultDir = "migrations"

// canonicalBaselineFile marks a directory as the migration chain. A directory
// named "migrations" that lacks it is not the chain.
const canonicalBaselineFile = "000001_canonical_schema.up.sql"

// ErrMigrationsDirNotFound is returned by ResolveDir when no directory
// containing the canonical baseline can be found.
var ErrMigrationsDirNotFound = fmt.Errorf("no %s directory containing %s found", DefaultDir, canonicalBaselineFile)

// ResolveDir locates the canonical migration chain from startDir upward.
//
// It is the single authority for "where does the chain live": callers never
// build their own candidate lists. At each level it checks <dir>/migrations,
// then <dir>/backend/migrations (so a server started from the repository root
// resolves the same chain as one started from backend/), and finally startDir
// itself when it already is the chain directory.
func ResolveDir(startDir string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", fmt.Errorf("resolve absolute path of %q: %w", startDir, err)
	}

	for {
		candidates := []string{
			filepath.Join(dir, DefaultDir),
			filepath.Join(dir, "backend", DefaultDir),
		}
		if filepath.Base(dir) == DefaultDir {
			candidates = append([]string{dir}, candidates...)
		}

		for _, candidate := range candidates {
			if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
				if _, baseErr := os.Stat(filepath.Join(candidate, canonicalBaselineFile)); baseErr == nil {
					return candidate, nil
				}
			}
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "", fmt.Errorf("%w (searched upward from %s)", ErrMigrationsDirNotFound, startDir)
}

// ErrLegacyMigrationTable is returned when a golang-migrate-format
// schema_migrations table is detected on a non-empty database.
var ErrLegacyMigrationTable = fmt.Errorf("unexpected legacy schema_migrations table (golang-migrate format) — this database may have been migrated by an incompatible tool; recreate the database or manually drop the legacy schema_migrations table and re-run")

// EnsureSchemaMigrationsTable creates the production-canonical
// schema_migrations table if it does not exist. If a canonical table
// already exists this is a no-op.
//
// Safety contract:
//   - Empty database (no table) → CREATE canonical table.
//   - Canonical table present → no-op.
//   - Unexpected table shape (legacy golang-migrate format without a
//     "name" column) → fail closed with ErrLegacyMigrationTable.
//     No schema mutation, no migration execution.
//
// It NEVER drops or alters an existing table. Destructive recovery is
// the caller's responsibility (e.g. pkg/testdb can drop the table before
// calling Run because it owns the disposable database).
func EnsureSchemaMigrationsTable(ctx context.Context, pool *pgxpool.Pool) error {
	var tableExists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_tables
			WHERE schemaname = 'public' AND tablename = 'schema_migrations'
		)
	`).Scan(&tableExists)
	if err != nil {
		return fmt.Errorf("check schema_migrations table existence: %w", err)
	}

	if tableExists {
		var hasNameColumn bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM information_schema.columns
				WHERE table_schema = 'public'
				  AND table_name = 'schema_migrations'
				  AND column_name = 'name'
			)
		`).Scan(&hasNameColumn)
		if err != nil {
			return fmt.Errorf("check schema_migrations columns: %w", err)
		}

		if hasNameColumn {
			// Canonical table already present — no-op.
			return nil
		}

		// Legacy golang-migrate format — fail closed. No DROP, no mutation.
		return ErrLegacyMigrationTable
	}

	_, err = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS public.schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("create schema_migrations table: %w", err)
	}

	return nil
}

// isStandaloneTxControl returns true when stmt is exactly "BEGIN;" or
// "COMMIT;" (case-insensitive, after trimming). The runner manages the outer
// transaction for each migration, so explicit wrapper controls are filtered out.
func isStandaloneTxControl(stmt string) bool {
	s := strings.ToUpper(strings.TrimSpace(stmt))
	return s == "BEGIN;" || s == "COMMIT;"
}

// LoadMigrations reads all top-level *.up.sql files from dir, parses the
// leading version number, and returns them sorted in ascending version
// order. Subdirectories are never recursed into.
func LoadMigrations(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}

	var migrationFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".up.sql") {
			migrationFiles = append(migrationFiles, filepath.Join(dir, name))
		}
	}

	sort.Strings(migrationFiles)

	var migrations []Migration
	seenVersions := make(map[int]string, len(migrationFiles))
	for _, filePath := range migrationFiles {
		filename := filepath.Base(filePath)

		versionStr := strings.Split(filename, "_")[0]
		var version int
		if _, err := fmt.Sscanf(versionStr, "%d", &version); err != nil {
			return nil, fmt.Errorf("parse version from %q: %w", filename, err)
		}
		if version <= 0 {
			return nil, fmt.Errorf("migration version must be positive in %q", filename)
		}
		if previous, duplicate := seenVersions[version]; duplicate {
			return nil, fmt.Errorf("duplicate migration version %d in %q and %q", version, previous, filename)
		}
		seenVersions[version] = filename

		name := strings.TrimPrefix(filename, versionStr+"_")
		name = strings.TrimSuffix(name, ".up.sql")

		upSQL, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("read migration file %q: %w", filePath, err)
		}

		migrations = append(migrations, Migration{
			Version: version,
			Name:    name,
			UpSQL:   string(upSQL),
		})
	}

	return migrations, nil
}

// Run applies every pending migration in version order against pool.
//
// The existing schema_migrations ledger must be an exact prefix of the current
// migration chain. An empty database has an empty prefix; an already-migrated
// database has the complete chain. Unknown, renamed, reordered, or
// higher-version entries are rejected before any new migration runs, so a
// ledger from another migration history can never be mistaken for a current
// schema.
//
// Each pending migration is split into individual statements via Split and
// executed transactionally. Run is idempotent: calling it against an
// already-migrated database is a no-op.
func Run(ctx context.Context, pool *pgxpool.Pool, migrationsDir string) error {
	if err := EnsureSchemaMigrationsTable(ctx, pool); err != nil {
		return err
	}

	migrations, err := LoadMigrations(migrationsDir)
	if err != nil {
		return err
	}
	if len(migrations) == 0 {
		return fmt.Errorf("migration chain %q is empty", migrationsDir)
	}

	applied, err := LoadApplied(ctx, pool)
	if err != nil {
		return fmt.Errorf("load applied migrations: %w", err)
	}
	if err := verifyAppliedPrefix(migrations, applied); err != nil {
		return fmt.Errorf("refuse to run migration chain against incompatible ledger: %w", err)
	}

	// Required by gen_random_uuid() references in the canonical baseline and
	// later migrations. The baseline itself also creates pgcrypto; this keeps
	// the runner able to execute a chain before that statement for future
	// databases.
	if _, err := pool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS pgcrypto"); err != nil {
		return fmt.Errorf("enable pgcrypto extension: %w", err)
	}

	for _, m := range migrations[len(applied):] {
		statements := Split(m.UpSQL)

		// Filter standalone BEGIN;/COMMIT; — the runner manages its own
		// transaction boundaries (see isStandaloneTxControl godoc).
		filtered := statements[:0]
		for _, stmt := range statements {
			if strings.TrimSpace(stmt) == "" || isStandaloneTxControl(stmt) {
				continue
			}
			filtered = append(filtered, stmt)
		}

		hasAddValue := strings.Contains(strings.ToUpper(m.UpSQL), "ADD VALUE")

		if hasAddValue {
			// Non-transactional: each statement executes independently so
			// that ADD VALUE commits before any dependent CREATE INDEX.
			for i, stmt := range filtered {
				if _, err := pool.Exec(ctx, stmt); err != nil {
					return fmt.Errorf("migration %d_%s statement %d (no-tx): %w\nSQL: %s",
						m.Version, m.Name, i+1, err, stmt)
				}
			}
			if _, err := pool.Exec(ctx,
				"INSERT INTO public.schema_migrations (version, name) VALUES ($1, $2)",
				m.Version, m.Name,
			); err != nil {
				return fmt.Errorf("record migration %d_%s: %w", m.Version, m.Name, err)
			}
		} else {
			tx, err := pool.Begin(ctx)
			if err != nil {
				return fmt.Errorf("begin tx for migration %d_%s: %w", m.Version, m.Name, err)
			}

			ok := false
			defer func() {
				if !ok {
					tx.Rollback(ctx)
				}
			}()

			for i, stmt := range filtered {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					return fmt.Errorf("migration %d_%s statement %d: %w\nSQL: %s",
						m.Version, m.Name, i+1, err, stmt)
				}
			}

			if _, err := tx.Exec(ctx,
				"INSERT INTO public.schema_migrations (version, name) VALUES ($1, $2)",
				m.Version, m.Name,
			); err != nil {
				return fmt.Errorf("record migration %d_%s: %w", m.Version, m.Name, err)
			}

			if err := tx.Commit(ctx); err != nil {
				return fmt.Errorf("commit migration %d_%s: %w", m.Version, m.Name, err)
			}
			ok = true
		}
	}

	return nil
}
