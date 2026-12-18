package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

// TestCanonicalMigrationChain_HasNoLegacyKYCColumnsOrDropMigration locks the
// Stage 4E baseline cleanup: the final schema is created directly, without a
// historical create-then-drop step for legacy KYC columns.
func TestCanonicalMigrationChain_HasNoLegacyKYCColumnsOrDropMigration(t *testing.T) {
	dir, err := migration.ResolveDir(".")
	if err != nil {
		t.Fatalf("resolve migration chain: %v", err)
	}

	migrations, err := migration.LoadMigrations(dir)
	if err != nil {
		t.Fatalf("load migration chain: %v", err)
	}

	versions := map[int]bool{}
	for _, item := range migrations {
		versions[item.Version] = true
		upper := strings.ToUpper(item.UpSQL)
		if strings.Contains(upper, "DROP COLUMN") {
			t.Fatalf("migration %d_%s still drops columns (create-then-drop residue)", item.Version, item.Name)
		}
	}
	if !versions[1] {
		t.Fatal("canonical baseline version 1 is missing")
	}
	if !versions[3] {
		t.Fatal("terms acceptance migration version 3 is missing")
	}
	if versions[2] {
		t.Fatal("retired migration version 2 (legacy KYC column drop) must not be present")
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
