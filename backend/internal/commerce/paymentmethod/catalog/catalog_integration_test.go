//go:build integration

package catalog

import (
	"context"
	"testing"

	"github.com/hishumi/backend/pkg/testdb"
)

// TestCatalog_EnsureCreatesEveryMissingEntry proves the catalog can rebuild a
// completely empty payment_methods table. This is the exact state the Owner's
// database was in: migrations recorded as applied, zero rows, and no way back.
func TestCatalog_EnsureCreatesEveryMissingEntry(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()

	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM payment_methods`); err != nil {
		t.Fatalf("clear payment_methods: %v", err)
	}

	created, err := Ensure(ctx, testDB.Pool())
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if created != len(Codes()) {
		t.Fatalf("Ensure created %d rows, want %d (one per catalog entry)", created, len(Codes()))
	}

	present, err := Present(ctx, testDB.Pool())
	if err != nil {
		t.Fatalf("Present: %v", err)
	}
	for _, code := range Codes() {
		if !present[code] {
			t.Errorf("catalog code %q is still missing after Ensure", code)
		}
	}
}

// TestCatalog_EnsureIsIdempotent proves a second Ensure creates nothing. The
// boot path calls this on EVERY start, so a non-idempotent Ensure would write
// on every boot.
func TestCatalog_EnsureIsIdempotent(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM payment_methods`); err != nil {
		t.Fatalf("clear payment_methods: %v", err)
	}

	if _, err := Ensure(ctx, testDB.Pool()); err != nil {
		t.Fatalf("first Ensure: %v", err)
	}
	second, err := Ensure(ctx, testDB.Pool())
	if err != nil {
		t.Fatalf("second Ensure: %v", err)
	}
	if second != 0 {
		t.Fatalf("second Ensure created %d rows, want 0 — Ensure must be idempotent", second)
	}
}

// TestCatalog_EnsureNeverOverwritesAdminManagedState is the critical
// non-destruction proof. Owner explicitly required that initialization must NOT
// silently reset admin-managed fees, display names, ordering, channels, or
// disabled state on every boot.
func TestCatalog_EnsureNeverOverwritesAdminManagedState(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM payment_methods`); err != nil {
		t.Fatalf("clear payment_methods: %v", err)
	}
	if _, err := Ensure(ctx, testDB.Pool()); err != nil {
		t.Fatalf("initial Ensure: %v", err)
	}

	// An operator configures one method: enabled, custom fee, custom name/order.
	const code = "bank_transfer"
	if _, err := testDB.Pool().Exec(ctx, `
		UPDATE payment_methods
		SET enabled = true,
		    display_name = 'Admin Edited Name',
		    fee_type = 'percent',
		    percent_bps = 275,
		    sort_order = 999,
		    rate_source = 'manual_override'
		WHERE method_code = $1
	`, code); err != nil {
		t.Fatalf("simulate admin edit: %v", err)
	}

	// Boot again.
	created, err := Ensure(ctx, testDB.Pool())
	if err != nil {
		t.Fatalf("Ensure after admin edit: %v", err)
	}
	if created != 0 {
		t.Fatalf("Ensure created %d rows after admin edit, want 0", created)
	}

	var enabled bool
	var displayName, feeType, rateSource string
	var percentBps, sortOrder int
	if err := testDB.Pool().QueryRow(ctx, `
		SELECT enabled, display_name, fee_type, percent_bps, sort_order, rate_source
		FROM payment_methods WHERE method_code = $1
	`, code).Scan(&enabled, &displayName, &feeType, &percentBps, &sortOrder, &rateSource); err != nil {
		t.Fatalf("re-read admin-edited row: %v", err)
	}

	if !enabled {
		t.Error("REGRESSION: Ensure disabled an admin-enabled method")
	}
	if displayName != "Admin Edited Name" {
		t.Errorf("REGRESSION: Ensure overwrote display_name, got %q", displayName)
	}
	if feeType != "percent" || percentBps != 275 {
		t.Errorf("REGRESSION: Ensure overwrote the fee formula, got type=%q bps=%d", feeType, percentBps)
	}
	if sortOrder != 999 {
		t.Errorf("REGRESSION: Ensure overwrote sort_order, got %d", sortOrder)
	}
	if rateSource != "manual_override" {
		t.Errorf("REGRESSION: Ensure overwrote rate_source, got %q", rateSource)
	}
}

// TestCatalog_RestoredEntriesConvergeOnCanonicalSeed pins the recovery contract:
// a restored row must be indistinguishable from the row migration 000006 / 000007
// / 000088 seeds — enabled, carrying the canonical public-baseline formula.
//
// The previous behaviour restored rows DISABLED with a zero fee. Both halves were
// the same defect from opposite directions: the migration chain says "all eight
// methods are available and priced", so a repaired database that reported zero
// available and zero priced methods permanently disagreed with a fresh one. Every
// payment surface then rendered "no payment method available" on a database whose
// only problem was that its rows had once been deleted.
func TestCatalog_RestoredEntriesConvergeOnCanonicalSeed(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM payment_methods`); err != nil {
		t.Fatalf("clear payment_methods: %v", err)
	}
	if _, err := Ensure(ctx, testDB.Pool()); err != nil {
		t.Fatalf("Ensure: %v", err)
	}

	byCode := map[string]entry{}
	for _, e := range Entries() {
		byCode[e.MethodCode] = e
	}

	rows, err := testDB.Pool().Query(ctx, `
		SELECT method_code, enabled, fee_type, flat_amount_rupiah, percent_bps, min_fee_rupiah, max_fee_rupiah
		FROM payment_methods
	`)
	if err != nil {
		t.Fatalf("read restored rows: %v", err)
	}
	defer rows.Close()

	seen := 0
	for rows.Next() {
		var code, feeType string
		var enabled bool
		var flat, bps int64
		var minFee, maxFee *int64
		if err := rows.Scan(&code, &enabled, &feeType, &flat, &bps, &minFee, &maxFee); err != nil {
			t.Fatalf("scan: %v", err)
		}
		seen++
		e, ok := byCode[code]
		if !ok {
			t.Errorf("%s: restored a row that is not in the catalog", code)
			continue
		}
		if enabled != e.Enabled {
			t.Errorf("%s: enabled = %t, want the canonical seed value %t",
				code, enabled, e.Enabled)
		}
		if feeType != e.FeeType || flat != e.FlatAmount || bps != e.PercentBps {
			t.Errorf("%s: fee formula = %s/%d/%d, want canonical %s/%d/%d",
				code, feeType, flat, bps, e.FeeType, e.FlatAmount, e.PercentBps)
		}
		assertNullableFee(t, code, "min_fee", e.MinFee, minFee)
		assertNullableFee(t, code, "max_fee", e.MaxFee, maxFee)
	}
	if seen != len(Codes()) {
		t.Fatalf("read %d restored rows, want %d", seen, len(Codes()))
	}
}

// TestCatalog_EnsureNeverReenablesAnOperatorDisabledRow is the negative contract
// for the availability fix. Ensure now writes enabled=true on INSERT, so the only
// thing preventing an operator's deliberate disable from being resurrected on
// every boot is that DO NOTHING skips existing rows. This test fails if that
// guard is ever lost — e.g. if someone "repairs" the catalog with an UPDATE.
func TestCatalog_EnsureNeverReenablesAnOperatorDisabledRow(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM payment_methods`); err != nil {
		t.Fatalf("clear payment_methods: %v", err)
	}
	if _, err := Ensure(ctx, testDB.Pool()); err != nil {
		t.Fatalf("initial Ensure: %v", err)
	}

	// An operator deliberately switches a method off.
	const code = "gopay"
	if _, err := testDB.Pool().Exec(ctx,
		`UPDATE payment_methods SET enabled = false WHERE method_code = $1`, code,
	); err != nil {
		t.Fatalf("simulate operator disable: %v", err)
	}

	// Every subsequent boot must leave it off.
	for i := 0; i < 3; i++ {
		if _, err := Ensure(ctx, testDB.Pool()); err != nil {
			t.Fatalf("Ensure (boot %d): %v", i+1, err)
		}
	}

	var enabled bool
	if err := testDB.Pool().QueryRow(ctx,
		`SELECT enabled FROM payment_methods WHERE method_code = $1`, code,
	).Scan(&enabled); err != nil {
		t.Fatalf("re-read row: %v", err)
	}
	if enabled {
		t.Fatal("REGRESSION: Ensure resurrected an operator-disabled method; a boot must never override availability")
	}
}

// assertNullableFee compares a catalog *int64 against a scanned nullable column.
func assertNullableFee(t *testing.T, code, column string, want, got *int64) {
	switch {
	case want == nil && got != nil:
		t.Errorf("%s: %s = %d, want NULL", code, column, *got)
	case want != nil && got == nil:
		t.Errorf("%s: %s = NULL, want %d", code, column, *want)
	case want != nil && *want != *got:
		t.Errorf("%s: %s = %d, want %d", code, column, *got, *want)
	}
}
