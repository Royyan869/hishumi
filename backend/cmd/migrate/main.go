// Command migrate applies the canonical migration chain to the database
// described by the loaded configuration.
//
// It is a thin CLI over pkg/migration — the single migration executor — and
// deliberately contains no SQL splitting, loading, or version bookkeeping of
// its own. Every path that touches the chain (this CLI, cmd/core_server's
// boot check, pkg/testdb) therefore resolves, applies, and reads migrations
// with identical semantics.
//
// Usage (from backend/):
//
//	go run ./cmd/migrate                 # apply pending migrations
//	go run ./cmd/migrate -dir ../migrations
package main

import (
	"context"
	"flag"
	"log"
	"time"

	paymentmethodcatalog "github.com/hishumi/backend/internal/commerce/paymentmethod/catalog"
	subscriptionbootstrap "github.com/hishumi/backend/internal/commerce/subscription/bootstrap"
	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/pkg/migration"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	dirFlag := flag.String("dir", "", "migration chain directory (default: resolved from the working directory)")
	budget := flag.Duration("timeout", 15*time.Minute, "overall budget for locating, loading, and applying the chain")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load database configuration: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *budget)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.Database.GetDSN())
	if err != nil {
		log.Fatalf("failed to create pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("failed to reach database: %v", err)
	}
	log.Printf("database: %s:%s/%s", cfg.Database.Host, cfg.Database.Port, cfg.Database.Name)

	// Bootstrap the ledger before reading applied rows: LoadApplied queries
	// public.schema_migrations, which does not exist on a freshly created
	// database. EnsureSchemaMigrationsTable creates it when missing (and fails
	// closed on a legacy ledger) so this CLI can migrate an empty database, not
	// only one that has been migrated before. Run() calls it again internally;
	// the call is idempotent.
	if err := migration.EnsureSchemaMigrationsTable(ctx, pool); err != nil {
		log.Fatalf("failed to prepare the schema_migrations ledger: %v", err)
	}

	dir := *dirFlag
	if dir == "" {
		dir, err = migration.ResolveDir(".")
		if err != nil {
			log.Fatalf("failed to locate the migration chain: %v", err)
		}
	}

	migrations, err := migration.LoadMigrations(dir)
	if err != nil {
		log.Fatalf("failed to load the migration chain from %s: %v", dir, err)
	}
	if len(migrations) == 0 {
		log.Fatalf("migration chain at %s is empty", dir)
	}
	head := migrations[len(migrations)-1].Version

	appliedBefore, err := migration.LoadApplied(ctx, pool)
	if err != nil {
		log.Fatalf("failed to read the applied migration ledger: %v", err)
	}
	before := 0
	if len(appliedBefore) > 0 {
		before = appliedBefore[len(appliedBefore)-1].Version
	}
	log.Printf("chain %s: head=%d applied=%d ledger_rows=%d", dir, head, before, len(appliedBefore))

	if err := migration.Run(ctx, pool, dir); err != nil {
		log.Fatalf("migration run failed: %v", err)
	}

	// Seed the ONE canonical Geography Master. Idempotent: a master that is
	// already populated is left untouched. This is seed input only — the
	// embedded dataset never serves as a runtime geography authority.
	if err := geography.Seed(ctx, pool); err != nil {
		log.Fatalf("geography seed failed: %v", err)
	}

	// Ensure the canonical payment method catalog. Payment method rows used to
	// exist only as migration INSERTs, and a migration ledger never replays an
	// applied version — so a removed row was unrecoverable. This restores only
	// MISSING catalog entries and never touches an existing row's fee, display
	// name, ordering, channels, or enabled state.
	created, err := paymentmethodcatalog.Ensure(ctx, pool)
	if err != nil {
		log.Fatalf("payment method catalog ensure failed: %v", err)
	}
	if created > 0 {
		log.Printf("payment method catalog: restored %d missing method(s)", created)
	}

	// Ensure the canonical seller subscription configuration. It was seeded only
	// by migration 000001, so a reset database lost it permanently: the whole
	// seller payment path returned NO_ACTIVE_CONFIG with no recovery path. This
	// restores the Owner-approved baseline only when the table is completely
	// empty; any existing row (even a disabled one) is operator configuration
	// and is never touched.
	cfgCreated, err := subscriptionbootstrap.EnsureActiveConfig(ctx, pool)
	if err != nil {
		log.Fatalf("seller subscription config ensure failed: %v", err)
	}
	if cfgCreated {
		log.Printf("seller subscription config: restored canonical baseline (fee=%d, days=%d)",
			subscriptionbootstrap.CanonicalYearlyFeeRupiah, subscriptionbootstrap.CanonicalDurationDays)
	}

	applied, err := migration.LoadApplied(ctx, pool)
	if err != nil {
		log.Fatalf("failed to read the applied migration ledger after the run: %v", err)
	}
	if err := migration.ValidateApplied(migrations, applied); err != nil {
		log.Fatalf("applied migration ledger does not match the migration chain after the run: %v", err)
	}
	after := 0
	if len(applied) > 0 {
		after = applied[len(applied)-1].Version
	}
	log.Printf("schema version %d -> %d (chain head %d, ledger verified)", before, after, head)
}
