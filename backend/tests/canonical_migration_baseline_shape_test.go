package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

// TestCanonicalMigrationChain_HasNoLegacyKYCColumnsOrDropMigration locks the
// clean-from-zero baseline contract: the current schema is built directly by a
// single canonical baseline, without historical create-then-drop steps or
// compatibility migrations.
func TestCanonicalMigrationChain_HasNoLegacyKYCColumnsOrDropMigration(t *testing.T) {
	dir, err := migration.ResolveDir(".")
	if err != nil {
		t.Fatalf("resolve migration chain: %v", err)
	}

	migrations, err := migration.LoadMigrations(dir)
	if err != nil {
		t.Fatalf("load migration chain: %v", err)
	}

	if len(migrations) != 1 || migrations[0].Version != 1 || migrations[0].Name != "canonical_schema" {
		t.Fatalf("expected single canonical baseline 000001_canonical_schema, got %#v", migrations)
	}
	upper := strings.ToUpper(migrations[0].UpSQL)
	for _, forbidden := range []string{"DROP COLUMN", "DROP TABLE"} {
		if strings.Contains(upper, forbidden) {
			t.Fatalf("canonical baseline still contains %q", forbidden)
		}
	}

	baselinePath := filepath.Join(dir, "000001_canonical_schema.up.sql")
	baselineBytes, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatalf("read baseline migration: %v", err)
	}
	baseline := string(baselineBytes)
	for _, legacyColumn := range []string{
		"is_id_verified",
		"is_farm_verified",
		"id_verified_at",
		"farm_verified_at",
	} {
		if strings.Contains(baseline, legacyColumn) {
			t.Fatalf("canonical baseline still creates legacy KYC column %q", legacyColumn)
		}
	}
}
