// Command promotion-legacy-dryrun inspects a Promotion database against the
// canonical rules of migrations 000210/000211 and reports whether the legacy
// snapshot is safe to migrate.
//
// READ-ONLY BY CONSTRUCTION: every statement runs inside a single
// REPEATABLE READ, READ ONLY, DEFERRABLE transaction that is always rolled
// back. PostgreSQL rejects any write in that mode (SQLSTATE 25006), so the
// tool cannot modify data even if a future check is written incorrectly.
// It never runs migrations, seeds, cleans, or touches the freeze flag.
//
// Usage (from backend/):
//
//	go run ./cmd/promotion-legacy-dryrun [--out report.json]
//
// Exit codes: 0 READY, 2 BLOCKED, 3 INCONCLUSIVE, 1 operational error.
// The report contains only counts, UUIDs, and reasons — no secrets.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
)

func main() {
	outFlag := flag.String("out", "", "write the JSON report artifact to this path (in addition to stdout)")
	budget := flag.Duration("timeout", 10*time.Minute, "overall budget for the read-only inspection")
	flag.Parse()

	if err := run(*outFlag, *budget); err != nil {
		log.Fatalf("dry-run failed: %v", err)
	}
}

func run(out string, budget time.Duration) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load database configuration: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.Database.GetDSN())
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("reach database: %w", err)
	}
	log.Printf("dry-run target: %s:%s/%s (read-only snapshot, rolled back)",
		cfg.Database.Host, cfg.Database.Port, cfg.Database.Name)

	report, err := cutover.RunLegacyDryRun(ctx, pool)
	if err != nil {
		if cutover.IsInconclusive(err) {
			fmt.Printf("verdict: %s (%v)\n", cutover.DryRunInconclusive, err)
			os.Exit(3)
		}
		return err
	}

	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	fmt.Println(string(raw))
	if out != "" {
		if err := os.WriteFile(out, append(raw, '\n'), 0o600); err != nil {
			return fmt.Errorf("write report artifact: %w", err)
		}
		log.Printf("report artifact: %s", out)
	}
	fmt.Printf("verdict: %s (blockers=%d warnings=%d)\n",
		report.Verdict, len(report.Blockers), len(report.Warnings))

	switch report.Verdict {
	case cutover.DryRunBlocked:
		os.Exit(2)
	case cutover.DryRunInconclusive:
		os.Exit(3)
	}
	return nil
}
