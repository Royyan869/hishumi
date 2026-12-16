package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

// TestPostMentionedUsersAbsenceShape locks the final purge
// contract against the canonical baseline: the legacy table is absent,
// nothing is backfilled, and the canonical Mention/Tag People tables exist.
func TestPostMentionedUsersAbsenceShape(t *testing.T) {
	dir, err := migration.ResolveDir(".")
	if err != nil {
		t.Fatalf("resolve migration chain: %v", err)
	}
	migrations, err := migration.LoadMigrations(dir)
	if err != nil {
		t.Fatalf("load migration chain: %v", err)
	}

	found := false
	for _, item := range migrations {
		if item.Version == 1 {
			found = true
			if item.Name != "canonical_schema" {
				t.Fatalf("unexpected migration name: %q", item.Name)
			}
		}
	}
	if !found {
		t.Fatal("canonical baseline 000001_canonical_schema is not loaded")
	}

	upBytes, err := os.ReadFile(filepath.Join(dir, "000001_canonical_schema.up.sql"))
	if err != nil {
		t.Fatalf("read baseline migration: %v", err)
	}
	up := string(upBytes)
	if strings.Contains(up, "post_mentioned_users") {
		t.Fatal("baseline must not contain the legacy post_mentioned_users table")
	}
	for _, required := range []string{
		"CREATE TABLE public.mention_occurrences",
		"CREATE TABLE public.post_tagged_users",
	} {
		if !strings.Contains(up, required) {
			t.Fatalf("baseline must contain %q", required)
		}
	}
}
