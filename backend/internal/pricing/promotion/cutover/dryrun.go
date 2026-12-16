// Package cutover — legacy snapshot dry-run (read-only).
//
// RunLegacyDryRun inspects a Promotion database against the canonical rules
// of migrations 000210 (unified review/payment backfill) and 000211
// (external creative convergence) WITHOUT writing anything:
//
//   - every statement runs inside ONE transaction opened as
//     REPEATABLE READ, READ ONLY, DEFERRABLE. PostgreSQL rejects any write
//     in that mode with SQLSTATE 25006, so a future check that accidentally
//     mutates fails loudly instead of silently corrupting the target.
//   - the transaction is always rolled back; nothing commits, ever.
//   - no migration runs, no seed/cleanup helper is used, the freeze flag is
//     never touched.
//
// Snapshot semantics: REPEATABLE READ observes one stable snapshot taken at
// the first query. Writes committed by other sessions after that instant are
// invisible to this run. The operator should quiesce Promotion writers during
// the run; the report records the database clock at start so evidence can be
// correlated. Counts plus bounded record-ID samples (UUIDs only, no secrets)
// make the report a storable audit artifact.
package cutover

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DryRunFinding is one detected condition. Blocker=true stops a cutover;
// Blocker=false is a warning that is expected, benign, or operator-handled.
type DryRunFinding struct {
	Code      string   `json:"code"`
	Blocker   bool     `json:"blocker"`
	Count     int      `json:"count"`
	RecordIDs []string `json:"record_ids,omitempty"`
	Reason    string   `json:"reason"`
}

// DryRunReport is the complete, storable dry-run artifact. It contains only
// counts, UUIDs, and reasons — no credentials or secrets.
type DryRunReport struct {
	Database      string `json:"database"`
	CheckedAt     string `json:"checked_at"`
	SchemaVersion int    `json:"schema_version"`
	SnapshotMode  string `json:"snapshot_mode"`
	ScopeEmpty    bool   `json:"scope_empty"`

	SourceTotals map[string]int `json:"source_totals"`
	Mapped       map[string]int `json:"mapped"`
	Invalid      map[string]int `json:"invalid"`
	Ambiguous    map[string]int `json:"ambiguous"`
	Duplicates   map[string]int `json:"duplicates"`
	Orphans      map[string]int `json:"orphans"`

	FundingReconciliation map[string]int64 `json:"funding_reconciliation"`
	TicketReconciliation  map[string]int   `json:"ticket_reconciliation"`

	Blockers []DryRunFinding `json:"blockers"`
	Warnings []DryRunFinding `json:"warnings"`

	Verdict string `json:"verdict"`
}

const (
	DryRunReady        = "READY"
	DryRunBlocked      = "BLOCKED"
	DryRunInconclusive = "INCONCLUSIVE"
)

// dryRunMaxIDs bounds record-ID samples per finding; Count always carries
// the full total.
const dryRunMaxIDs = 100

type dryRunChecker struct {
	tx       pgx.Tx
	report   *DryRunReport
	blockers []DryRunFinding
	warnings []DryRunFinding
}

func (c *dryRunChecker) add(blocker bool, code, reason string, count int, ids []string) {
	f := DryRunFinding{Code: code, Blocker: blocker, Count: count, Reason: reason}
	if len(ids) > dryRunMaxIDs {
		ids = ids[:dryRunMaxIDs]
	}
	f.RecordIDs = ids
	if blocker {
		c.blockers = append(c.blockers, f)
	} else {
		c.warnings = append(c.warnings, f)
	}
}

func (c *dryRunChecker) count(table, where string, args ...any) (int, error) {
	var n int
	q := `SELECT COUNT(*) FROM ` + table
	if where != "" {
		q += ` WHERE ` + where
	}
	if err := c.tx.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("dry-run count %s: %w", table, err)
	}
	return n, nil
}

func (c *dryRunChecker) ids(query string, args ...any) ([]string, int, error) {
	rows, err := c.tx.Query(context.Background(), query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []string
	total := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, 0, err
		}
		total++
		if len(out) < dryRunMaxIDs {
			out = append(out, id)
		}
	}
	return out, total, rows.Err()
}

// RunLegacyDryRun executes the full read-only legacy snapshot inspection.
// The caller provides a pool; this function never writes, migrates, seeds,
// or cleans. Any write attempt fails at the database level (25006) because
// the transaction is READ ONLY.
func RunLegacyDryRun(ctx context.Context, pool *pgxpool.Pool) (*DryRunReport, error) {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("dry-run acquire connection: %w", err)
	}
	defer conn.Release()

	tx, err := conn.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:       pgx.RepeatableRead,
		AccessMode:     pgx.ReadOnly,
		DeferrableMode: pgx.Deferrable,
	})
	if err != nil {
		return nil, fmt.Errorf("dry-run begin read-only snapshot: %w", err)
	}
	// Never commit: the report is derived, the database is untouched.
	defer func() { _ = tx.Rollback(ctx) }()

	r := &DryRunReport{
		SnapshotMode:          "repeatable-read read-only deferrable, rolled back",
		SourceTotals:          map[string]int{},
		Mapped:                map[string]int{},
		Invalid:               map[string]int{},
		Ambiguous:             map[string]int{},
		Duplicates:            map[string]int{},
		Orphans:               map[string]int{},
		FundingReconciliation: map[string]int64{},
		TicketReconciliation:  map[string]int{},
	}
	c := &dryRunChecker{tx: tx, report: r}

	if err := c.tx.QueryRow(ctx, `SELECT current_database()`).Scan(&r.Database); err != nil {
		return nil, fmt.Errorf("dry-run database identity: %w", err)
	}
	var now time.Time
	if err := c.tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, fmt.Errorf("dry-run clock: %w", err)
	}
	r.CheckedAt = now.UTC().Format(time.RFC3339)
	r.SchemaVersion, err = currentSchemaVersion(ctx, c)
	if err != nil {
		return nil, err
	}

	for _, step := range []func(*dryRunChecker) error{
		checkSourceTotals,
		checkContractMapping,
		checkMediaKeys,
		checkFundingContinuity,
		checkTicketContinuity,
	} {
		if err := step(c); err != nil {
			return nil, err
		}
	}

	r.Blockers = c.blockers
	r.Warnings = c.warnings
	if r.Blockers == nil {
		r.Blockers = []DryRunFinding{}
	}
	if r.Warnings == nil {
		r.Warnings = []DryRunFinding{}
	}
	r.ScopeEmpty = r.SourceTotals["promotion_contracts"] == 0 && r.SourceTotals["external_products"] == 0
	if len(r.Blockers) > 0 {
		r.Verdict = DryRunBlocked
	} else {
		r.Verdict = DryRunReady
	}
	return r, nil
}

func tableExistsSQL(table string) string {
	return `SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname='public' AND tablename='` + table + `')`
}

// requireTables fails INCONCLUSIVE-fast when the expected legacy tables are
// absent: without them no relation can be proven.

// currentSchemaVersion reads the migration ledger head. A database without
// a ledger carries no evidence at all and is INCONCLUSIVE, never an error.
func currentSchemaVersion(ctx context.Context, c *dryRunChecker) (int, error) {
	var present bool
	if err := c.tx.QueryRow(ctx, `SELECT to_regclass('public.schema_migrations') IS NOT NULL`).Scan(&present); err != nil {
		return -1, fmt.Errorf("dry-run schema probe: %w", err)
	}
	if !present {
		return -1, errDryRunInconclusive("no migration ledger; database holds no migratable schema")
	}
	var v int
	if err := c.tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(version), -1) FROM public.schema_migrations`,
	).Scan(&v); err != nil {
		if isUndefinedTable(err) {
			return -1, errDryRunInconclusive("no migration ledger; database holds no migratable schema")
		}
		return -1, fmt.Errorf("dry-run schema version: %w", err)
	}
	return v, nil
}

func isUndefinedTable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "42P01")
}
func (c *dryRunChecker) requireTables(ctx context.Context, tables ...string) error {
	for _, t := range tables {
		var ok bool
		if err := c.tx.QueryRow(ctx, tableExistsSQL(t)).Scan(&ok); err != nil {
			return fmt.Errorf("dry-run table probe %s: %w", t, err)
		}
		if !ok {
			return errDryRunInconclusive("expected table missing: " + t)
		}
	}
	return nil
}

type dryRunInconclusiveError struct{ reason string }

func (e *dryRunInconclusiveError) Error() string { return "dry-run inconclusive: " + e.reason }

func errDryRunInconclusive(reason string) error { return &dryRunInconclusiveError{reason: reason} }

// IsInconclusive reports whether err means the target lacks the evidence
// needed for any verdict (as opposed to a BLOCKED finding).
func IsInconclusive(err error) bool {
	_, ok := err.(*dryRunInconclusiveError)
	if ok {
		return true
	}
	return strings.Contains(err.Error(), "dry-run inconclusive:")
}
