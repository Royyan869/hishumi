//go:build integration

package bootstrap

import (
	"context"
	"testing"

	"github.com/hishumi/backend/pkg/testdb"
)

// TestEnsureActiveConfig_RestoresCanonicalBaselineOnEmptyTable proves the
// recovery path for the seller subscription price. That row was seeded only by
// migration 000001, so a reset database lost it permanently: the whole seller
// registration/renewal path returned NO_ACTIVE_CONFIG with no way back. This is
// the exact defect the previous session mis-reported as "config present".
func TestEnsureActiveConfig_RestoresCanonicalBaselineOnEmptyTable(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM seller_subscription_configs`); err != nil {
		t.Fatalf("clear seller_subscription_configs: %v", err)
	}

	created, err := EnsureActiveConfig(ctx, testDB.Pool())
	if err != nil {
		t.Fatalf("EnsureActiveConfig: %v", err)
	}
	if !created {
		t.Fatal("EnsureActiveConfig created nothing on an empty table")
	}

	var fee int64
	var days, reminder int
	var enabled bool
	if err := testDB.Pool().QueryRow(ctx, `
		SELECT yearly_fee_rupiah, duration_days, renewal_reminder_days, enabled
		FROM seller_subscription_configs
	`).Scan(&fee, &days, &reminder, &enabled); err != nil {
		t.Fatalf("read restored config: %v", err)
	}

	if fee != CanonicalYearlyFeeRupiah {
		t.Errorf("yearly_fee_rupiah = %d, want the Owner-approved %d", fee, CanonicalYearlyFeeRupiah)
	}
	if days != CanonicalDurationDays {
		t.Errorf("duration_days = %d, want %d", days, CanonicalDurationDays)
	}
	if reminder != CanonicalRenewalReminderDays {
		t.Errorf("renewal_reminder_days = %d, want %d", reminder, CanonicalRenewalReminderDays)
	}
	if !enabled {
		t.Error("restored config must be enabled so the seller path works without further intervention")
	}
}

// TestEnsureActiveConfig_IsIdempotent proves a second boot creates nothing.
func TestEnsureActiveConfig_IsIdempotent(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM seller_subscription_configs`); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := EnsureActiveConfig(ctx, testDB.Pool()); err != nil {
		t.Fatalf("first EnsureActiveConfig: %v", err)
	}

	created, err := EnsureActiveConfig(ctx, testDB.Pool())
	if err != nil {
		t.Fatalf("second EnsureActiveConfig: %v", err)
	}
	if created {
		t.Fatal("second EnsureActiveConfig created a row; must be idempotent")
	}

	var count int
	if err := testDB.Pool().QueryRow(ctx,
		`SELECT count(*) FROM seller_subscription_configs`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("seller_subscription_configs has %d rows, want exactly 1", count)
	}
}

// TestEnsureActiveConfig_NeverOverwritesOperatorConfiguration is the critical
// non-destruction proof for the price. An operator-changed fee must survive
// every boot untouched, and a deliberately DISABLED config must not be
// resurrected — "disabled" is an explicit operator decision, not missing data.
func TestEnsureActiveConfig_NeverOverwritesOperatorConfiguration(t *testing.T) {
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	if _, err := testDB.Pool().Exec(ctx, `DELETE FROM seller_subscription_configs`); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if _, err := testDB.Pool().Exec(ctx, `
		INSERT INTO seller_subscription_configs
		    (yearly_fee_rupiah, duration_days, renewal_reminder_days, enabled)
		VALUES (123456, 90, 14, false)
	`); err != nil {
		t.Fatalf("seed operator config: %v", err)
	}

	created, err := EnsureActiveConfig(ctx, testDB.Pool())
	if err != nil {
		t.Fatalf("EnsureActiveConfig: %v", err)
	}
	if created {
		t.Fatal("EnsureActiveConfig created a row although configuration existed")
	}

	var fee int64
	var days, reminder int
	var enabled bool
	if err := testDB.Pool().QueryRow(ctx, `
		SELECT yearly_fee_rupiah, duration_days, renewal_reminder_days, enabled
		FROM seller_subscription_configs
	`).Scan(&fee, &days, &reminder, &enabled); err != nil {
		t.Fatalf("re-read config: %v", err)
	}
	if fee != 123456 || days != 90 || reminder != 14 {
		t.Errorf("operator config was overwritten: fee=%d days=%d reminder=%d", fee, days, reminder)
	}
	if enabled {
		t.Error("REGRESSION: EnsureActiveConfig re-enabled a deliberately disabled config")
	}
}
