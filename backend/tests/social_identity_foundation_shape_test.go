package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

// TestSocialIdentityFoundationShape is a structural contract
// proof. It intentionally does not connect to a database. The canonical
// baseline carries the social-identity tables; this test pins their presence
// in the baseline file.
func TestSocialIdentityFoundationShape(t *testing.T) {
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

	for _, token := range []string{
		"CREATE TABLE public.mention_occurrences",
		"CREATE TABLE public.post_tagged_users",
		"mention_occurrences_exactly_one_parent",
		"num_nonnulls(post_id, comment_id) = 1",
		"mention_occurrences_start_offset_non_negative",
		"mention_occurrences_end_after_start",
		"uq_mention_occurrences_post_start",
		"uq_mention_occurrences_comment_start",
		"idx_mention_occurrences_post_user",
		"idx_mention_occurrences_comment_user",
		"idx_mention_occurrences_user",
		"post_tagged_users_position_unique",
		"post_tagged_users_position_non_negative",
		"posts_location_label_length_check",
		"char_length(location_label) <= 200",
		"ON DELETE CASCADE",
	} {
		if !strings.Contains(up, token) {
			t.Fatalf("baseline missing required token: %q", token)
		}
	}

	if strings.Contains(up, "DROP TABLE post_mentioned_users") {
		t.Fatal("baseline must not drop post_mentioned_users")
	}
	if strings.Contains(up, "idx_post_tagged_users_order") {
		t.Fatal("idx_post_tagged_users_order is redundant with the (post_id, position) unique constraint")
	}
}
