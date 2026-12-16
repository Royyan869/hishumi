//go:build integration

// Legacy snapshot dry-run proofs. Each test builds a legacy-shaped fixture
// set in the disposable test database, runs the read-only dry-run, and
// asserts the exact verdict plus the exact blocker/warning codes.
package cutover_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/config"
	"github.com/hishumi/backend/internal/pricing/promotion/cutover"
	"github.com/hishumi/backend/pkg/testdb"
)

func findingCodes(fs []cutover.DryRunFinding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

func requireCode(t *testing.T, fs []cutover.DryRunFinding, code string) cutover.DryRunFinding {
	t.Helper()
	for _, f := range fs {
		if f.Code == code {
			require.NotEmpty(t, f.Reason)
			require.Greater(t, f.Count, 0)
			return f
		}
	}
	t.Fatalf("expected finding %s in %v", code, findingCodes(fs))
	return cutover.DryRunFinding{}
}

func requireNoBlockers(t *testing.T, r *cutover.DryRunReport) {
	t.Helper()
	for _, f := range r.Blockers {
		t.Errorf("unexpected blocker %s: %s ids=%v", f.Code, f.Reason, f.RecordIDs)
	}
}

// seedValidExternal builds one fully coherent legacy external campaign:
// prepared, credit applied through the canonical ledger, funding billing
// pending, approved product with one active media, one target.
func seedValidExternal(t *testing.T, f *legacyFixture) (seller, contract, product, billing uuid.UUID) {
	t.Helper()
	seller = f.user("user")
	f.credit(seller, 500_000)
	contract = f.contract(seller, "external", "prepared", 100_000, 60_000, 40_000, 24, false)
	f.creditLedger(contract, seller, 60_000)
	product = f.product(seller, "Toko Kopi", "approved", false)
	f.media(product, "images/commerce/kopi-1.jpg", "https://cdn.test/images/commerce/kopi-1.jpg", "image", false, 0)
	f.target(contract, "external_product", product, 0)
	billing = f.billing(contract, seller, 40_000, "pending")
	return seller, contract, product, billing
}

func TestDryRun_ValidLegacySnapshotReady(t *testing.T) {
	f := newLegacyFixture(t)
	seedValidExternal(t, f)

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	requireNoBlockers(t, r)
	require.Equal(t, cutover.DryRunReady, r.Verdict)
	require.Equal(t, 1, r.SourceTotals["promotion_contracts_external"])
	require.Equal(t, 1, r.Mapped["creatives_would_be_active"])

	// Funding reconciliation lands exactly.
	require.Equal(t, int64(1), r.FundingReconciliation["contracts_checked"])
}

func TestDryRun_ReusedProductWarning(t *testing.T) {
	f := newLegacyFixture(t)
	seller := f.user("user")
	f.credit(seller, 500_000)
	product := f.product(seller, "Warung Reuse", "approved", false)
	f.media(product, "images/commerce/reuse-1.jpg", "https://cdn.test/images/commerce/reuse-1.jpg", "image", false, 0)
	// Reuse over time: a finalized campaign and a live one share the product.
	// (Two live external campaigns per seller are barred by the seller slot.)
	cOld := f.contractAt(seller, "external", "finalized", 50_000, 50_000, 0, -48, false, 96, 120)
	f.creditLedger(cOld, seller, 50_000)
	f.target(cOld, "external_product", product, 0)
	cNew := f.contract(seller, "external", "prepared", 50_000, 50_000, 0, 24, false)
	f.creditLedger(cNew, seller, 50_000)
	f.target(cNew, "external_product", product, 0)

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	requireNoBlockers(t, r)
	require.Equal(t, cutover.DryRunReady, r.Verdict)
	reused := requireCode(t, r.Warnings, "EXT_PRODUCT_REUSED")
	require.Equal(t, 1, reused.Count)
	require.Equal(t, 2, r.Mapped["contracts_sharing_product"])
}

func TestDryRun_MultiTargetBlocked(t *testing.T) {
	f := newLegacyFixture(t)
	seller, contract, _, _ := seedValidExternal(t, f)
	extra := f.product(seller, "Extra", "approved", false)
	f.media(extra, "images/commerce/extra-1.jpg", "https://cdn.test/images/commerce/extra-1.jpg", "image", false, 0)

	// The head unique index structurally forbids this; drop it for the
	// fixture to prove the detector, then restore it.
	_, err := f.tdb.Pool().Exec(context.Background(),
		`DROP INDEX IF EXISTS ux_promotion_contract_targets_single_external`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = f.tdb.Pool().Exec(context.Background(), `
			CREATE UNIQUE INDEX IF NOT EXISTS ux_promotion_contract_targets_single_external
			ON promotion_contract_targets (contract_id)
			WHERE target_type = 'external_product'`)
	})
	f.target(contract, "external_product", extra, 1)

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	require.Equal(t, cutover.DryRunBlocked, r.Verdict)
	blk := requireCode(t, r.Blockers, "EXT_MULTI_TARGET")
	require.Contains(t, strings.Join(blk.RecordIDs, ","), contract.String())
}

func TestDryRun_MediaKeyCollisions(t *testing.T) {
	f := newLegacyFixture(t)
	seller, other := f.user("user"), f.user("user")
	f.credit(seller, 500_000)
	f.credit(other, 500_000)

	// Cross-owner same key: migration preflight failure.
	p1 := f.product(seller, "P1", "approved", false)
	f.media(p1, "images/commerce/shared.jpg", "https://cdn.test/a.jpg", "image", false, 0)
	p2 := f.product(other, "P2", "approved", false)
	f.media(p2, "images/commerce/shared.jpg", "https://cdn.test/a.jpg", "image", false, 0)
	c1 := f.contract(seller, "external", "prepared", 30_000, 30_000, 0, 24, false)
	f.creditLedger(c1, seller, 30_000)
	f.target(c1, "external_product", p1, 0)
	c2 := f.contract(other, "external", "prepared", 30_000, 30_000, 0, 24, false)
	f.creditLedger(c2, other, 30_000)
	f.target(c2, "external_product", p2, 0)

	// Same owner, different bytes: silent earliest-row pick.
	p3 := f.product(seller, "P3", "approved", false)
	f.media(p3, "images/commerce/dup.jpg", "https://cdn.test/v1.jpg", "image", false, 0)
	p4 := f.product(seller, "P4", "approved", false)
	f.media(p4, "images/commerce/dup.jpg", "https://cdn.test/v2.jpg", "image", false, 0)

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	require.Equal(t, cutover.DryRunBlocked, r.Verdict)
	requireCode(t, r.Blockers, "MEDIA_KEY_CROSS_OWNER")
	requireCode(t, r.Blockers, "MEDIA_KEY_DIFF_BYTES")
	requireCode(t, r.Warnings, "MEDIA_KEY_SAME_BYTES")
}

func TestDryRun_MediaOutcomesAndEdges(t *testing.T) {
	f := newLegacyFixture(t)
	seller := f.user("user")
	f.credit(seller, 500_000)

	// Only soft-deleted media.
	pSoft := f.product(seller, "Soft", "approved", false)
	f.media(pSoft, "images/commerce/gone.jpg", "https://cdn.test/gone.jpg", "image", true, 0)
	cSoft := f.contract(seller, "external", "prepared", 30_000, 30_000, 0, 24, false)
	f.creditLedger(cSoft, seller, 30_000)
	f.target(cSoft, "external_product", pSoft, 0)

	// No media at all (own seller to respect the per-seller slot).
	other := f.user("user")
	f.credit(other, 500_000)
	pBare2 := f.product(other, "Bare2", "approved", false)
	cBare2 := f.contract(other, "external", "prepared", 30_000, 30_000, 0, 24, false)
	f.creditLedger(cBare2, other, 30_000)
	f.target(cBare2, "external_product", pBare2, 0)

	// Amount-due-zero + expired prepared (backdated approval/creation, the way
	// a naturally elapsed deadline looks: expires > approved > created, but
	// expires < now).
	seller3 := f.user("user")
	f.credit(seller3, 500_000)
	pZero := f.product(seller3, "Zero", "approved", false)
	f.media(pZero, "images/commerce/zero.jpg", "https://cdn.test/zero.jpg", "image", false, 0)
	cZero := f.contractAt(seller3, "external", "prepared", 40_000, 40_000, 0, -1, false, 48, 72)
	f.creditLedger(cZero, seller3, 40_000)
	f.target(cZero, "external_product", pZero, 0)

	_ = cSoft

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	requireNoBlockers(t, r)
	require.Equal(t, cutover.DryRunReady, r.Verdict)
	requireCode(t, r.Warnings, "EXT_CREATIVE_WOULD_BE_INVALID")
	requireCode(t, r.Warnings, "FUND_PREPARED_DUE_ZERO")
	requireCode(t, r.Warnings, "FUND_PREPARED_EXPIRED")
	requireCode(t, r.Warnings, "MEDIA_SOFT_DELETED_EXCLUDED")
}

func TestDryRun_BillingAnomaliesBlocked(t *testing.T) {
	f := newLegacyFixture(t)
	seller := f.user("user")
	f.credit(seller, 500_000)

	// Funding billing on a zero-due contract.
	pDue := f.product(seller, "Due", "approved", false)
	f.media(pDue, "images/commerce/due.jpg", "https://cdn.test/due.jpg", "image", false, 0)
	cDue := f.contract(seller, "external", "prepared", 40_000, 40_000, 0, 24, false)
	f.creditLedger(cDue, seller, 40_000)
	f.target(cDue, "external_product", pDue, 0)
	f.billing(cDue, seller, 10_000, "pending")

	// Billing gross differs from amount_due (own seller slot: second seller).
	seller2 := f.user("user")
	f.credit(seller2, 500_000)
	pMis := f.product(seller2, "Mis", "approved", false)
	f.media(pMis, "images/commerce/mis.jpg", "https://cdn.test/mis.jpg", "image", false, 0)
	cMis := f.contract(seller2, "external", "prepared", 100_000, 60_000, 40_000, 24, false)
	f.creditLedger(cMis, seller2, 60_000)
	f.target(cMis, "external_product", pMis, 0)
	f.billing(cMis, seller2, 39_999, "pending")

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	require.Equal(t, cutover.DryRunBlocked, r.Verdict)
	requireCode(t, r.Blockers, "FUND_BILLING_WITHOUT_FUNDING")
	requireCode(t, r.Blockers, "FUND_BILLING_AMOUNT_MISMATCH")
}

func TestDryRun_LedgerMismatchBlocked(t *testing.T) {
	f := newLegacyFixture(t)
	seller := f.user("user")
	f.credit(seller, 500_000)

	// Credit applied on the snapshot but never moved through the ledger.
	pNo := f.product(seller, "NoLedger", "approved", false)
	f.media(pNo, "images/commerce/noledger.jpg", "https://cdn.test/noledger.jpg", "image", false, 0)
	cNo := f.contract(seller, "external", "prepared", 80_000, 50_000, 30_000, 24, false)
	f.target(cNo, "external_product", pNo, 0)
	f.billing(cNo, seller, 30_000, "pending")

	// Billing marked paid with no direct-funding ledger entry.
	seller2 := f.user("user")
	f.credit(seller2, 500_000)
	pPaid := f.product(seller2, "PaidNoFund", "approved", false)
	f.media(pPaid, "images/commerce/paidnofund.jpg", "https://cdn.test/paidnofund.jpg", "image", false, 0)
	cPaid := f.contract(seller2, "external", "prepared", 80_000, 50_000, 30_000, 24, false)
	f.creditLedger(cPaid, seller2, 50_000)
	f.target(cPaid, "external_product", pPaid, 0)
	f.billing(cPaid, seller2, 30_000, "paid")

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	require.Equal(t, cutover.DryRunBlocked, r.Verdict)
	requireCode(t, r.Blockers, "FUND_CREDIT_LEDGER_MISMATCH")
	requireCode(t, r.Blockers, "FUND_DIRECT_LEDGER_MISMATCH")
	requireCode(t, r.Blockers, "FUND_SETTLED_NOT_FUNDED")
}

func TestDryRun_TicketsQVI(t *testing.T) {
	f := newLegacyFixture(t)
	seller, contract, product, _ := seedValidExternal(t, f)
	viewer := f.user("user")

	alloc := f.allocOf(contract)
	t1 := f.ticket(contract, "external_product", product, viewer, "consumed")
	f.qvi(t1, contract, alloc, "external_product", product, 1, 250, seller)
	t2 := f.ticket(contract, "external_product", product, viewer, "issued")

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	requireNoBlockers(t, r)
	require.Equal(t, cutover.DryRunReady, r.Verdict)
	require.Equal(t, 2, r.TicketReconciliation["tickets_issued"]+r.TicketReconciliation["tickets_consumed"])
	warn := requireCode(t, r.Warnings, "TICKET_ISSUED_EXTERNAL_WILL_INVALIDATE")
	require.Contains(t, joinIDs(warn.RecordIDs), t2.String())
	_ = t1

	// QVI whose contract disagrees with its ticket: evidence corruption the
	// migration would carry forward.
	otherSeller := f.user("user")
	f.credit(otherSeller, 500_000)
	other := f.contractAt(otherSeller, "external", "finalized", 10_000, 10_000, 0, -48, false, 96, 120)
	f.creditLedger(other, otherSeller, 10_000)
	f.creditLedger(other, otherSeller, 10_000)
	_, err = f.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_qualified_impressions SET contract_id = $1 WHERE id = (
			SELECT id FROM promotion_qualified_impressions WHERE ticket_id = $2
		)`, other, t1)
	require.NoError(t, err)

	r2, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	require.Equal(t, cutover.DryRunBlocked, r2.Verdict)
	requireCode(t, r2.Blockers, "TICKET_QVI_CONTRACT_MISMATCH")
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}

var dryRunReadOnlyTables = []string{
	"promotion_contracts",
	"promotion_contract_targets",
	"external_products",
	"external_product_media",
	"billing_transactions",
	"payments",
	"promotion_delivery_tickets",
	"promotion_qualified_impressions",
	"financial_accounts",
	"ledger_transactions",
	"ledger_entries",
	"promotion_cutover_freeze",
}

func snapshotCounts(t *testing.T, f *legacyFixture) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, table := range dryRunReadOnlyTables {
		var n int64
		require.NoError(t, f.tdb.Pool().QueryRow(context.Background(),
			`SELECT COUNT(*) FROM `+table).Scan(&n))
		out[table] = n
	}
	return out
}

func TestDryRun_ReadOnlyGuarantee(t *testing.T) {
	f := newLegacyFixture(t)
	seedValidExternal(t, f)

	before := snapshotCounts(t, f)
	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	require.Equal(t, cutover.DryRunReady, r.Verdict)
	after := snapshotCounts(t, f)
	require.Equal(t, before, after, "dry-run must not change any row")

	// The transaction mode itself rejects writes: the same READ ONLY options
	// the tool uses turn any mutation into SQLSTATE 25006.
	conn, err := f.tdb.Pool().Acquire(context.Background())
	require.NoError(t, err)
	defer conn.Release()
	tx, err := conn.BeginTx(context.Background(), pgx.TxOptions{
		IsoLevel:       pgx.RepeatableRead,
		AccessMode:     pgx.ReadOnly,
		DeferrableMode: pgx.Deferrable,
	})
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	_, werr := tx.Exec(context.Background(),
		`UPDATE promotion_cutover_freeze SET reason = 'forbidden' WHERE id = 1`)
	require.Error(t, werr)
	require.Contains(t, werr.Error(), "read-only")
}

func TestDryRun_InconclusiveOnMissingSchema(t *testing.T) {
	// A database without the promotion schema carries no evidence at all:
	// the tool must say INCONCLUSIVE, never invent a verdict.
	_, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	cfg, err := config.Load()
	require.NoError(t, err)
	adminDSN := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=postgres sslmode=%s",
		firstNonEmpty(cfg.Database.TestHost, cfg.Database.Host),
		firstNonEmpty(cfg.Database.TestPort, cfg.Database.Port),
		firstNonEmpty(cfg.Database.TestUser, cfg.Database.User),
		firstNonEmpty(cfg.Database.TestPassword, cfg.Database.Password),
		sslModeOrDisable(firstNonEmpty(cfg.Database.TestSSLMode, cfg.Database.SSLMode)),
	)
	ctx := context.Background()
	adminPool, err := pgxpool.New(ctx, adminDSN)
	require.NoError(t, err)
	defer adminPool.Close()

	dbName := "hishumi_cutover_dryrun_empty"
	_, _ = adminPool.Exec(ctx, `DROP DATABASE IF EXISTS `+dbName)
	_, err = adminPool.Exec(ctx, `CREATE DATABASE `+dbName)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = adminPool.Exec(context.Background(), `DROP DATABASE IF EXISTS `+dbName)
	})
	runPool, err := pgxpool.New(ctx, strings.Replace(adminDSN, "dbname=postgres", "dbname="+dbName, 1))
	require.NoError(t, err)
	defer runPool.Close()

	_, err = cutover.RunLegacyDryRun(ctx, runPool)
	require.Error(t, err)
	require.True(t, cutover.IsInconclusive(err), "missing schema must be inconclusive, got %v", err)

	// Nothing was created by the read-only probe.
	var tables int
	require.NoError(t, runPool.QueryRow(ctx,
		`SELECT COUNT(*) FROM pg_tables WHERE schemaname = 'public'`).Scan(&tables))
	require.Equal(t, 0, tables)
}

func TestDryRun_InconclusiveErrorContract(t *testing.T) {
	require.True(t, cutover.IsInconclusive(errors.New("dry-run inconclusive: expected table missing: x")))
	require.False(t, cutover.IsInconclusive(context.DeadlineExceeded))
}

func TestDryRun_OrphansAndOwnerMismatchBlocked(t *testing.T) {
	f := newLegacyFixture(t)
	seller, other := f.user("user"), f.user("user")
	f.credit(seller, 500_000)
	f.credit(other, 500_000)

	// Target references a missing product.
	cOrphan := f.contract(seller, "external", "prepared", 30_000, 30_000, 0, 24, false)
	f.creditLedger(cOrphan, seller, 30_000)
	f.target(cOrphan, "external_product", uuid.New(), 0)

	// Product owned by someone else.
	pForeign := f.product(other, "Foreign", "approved", false)
	f.media(pForeign, "images/commerce/foreign.jpg", "https://cdn.test/foreign.jpg", "image", false, 0)
	cForeign := f.contract(other, "external", "prepared", 30_000, 30_000, 0, 24, false)
	_ = cForeign
	// Second contract for `other` would violate the slot; use a third seller.
	seller3 := f.user("user")
	f.credit(seller3, 500_000)
	cForeign2 := f.contract(seller3, "external", "prepared", 30_000, 30_000, 0, 24, false)
	f.creditLedger(cForeign2, seller3, 30_000)
	f.target(cForeign2, "external_product", pForeign, 0)

	// Internal orphan target.
	cInt := f.contract(seller3, "internal", "prepared", 30_000, 30_000, 0, 24, false)
	_ = cInt
	seller4 := f.user("user")
	f.credit(seller4, 500_000)
	cInt2 := f.contract(seller4, "internal", "prepared", 30_000, 30_000, 0, 24, false)
	f.creditLedger(cInt2, seller4, 30_000)
	f.target(cInt2, "for_sale", uuid.New(), 0)

	r, err := cutover.RunLegacyDryRun(context.Background(), f.tdb.Pool())
	require.NoError(t, err)
	require.Equal(t, cutover.DryRunBlocked, r.Verdict)
	requireCode(t, r.Blockers, "EXT_ORPHAN_TARGET")
	requireCode(t, r.Blockers, "EXT_OWNER_MISMATCH")
	requireCode(t, r.Blockers, "INT_ORPHAN_TARGET")
}


func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func sslModeOrDisable(v string) string {
	if v == "" {
		return "disable"
	}
	return v
}
