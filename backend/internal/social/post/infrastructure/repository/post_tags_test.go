package repository

// POST_TAGS_JSONB_FIX — source-inspection regression lock for Post hashtag wiring.
//
// Invariants locked:
// 1. GetTagsByPostID is present in the Post repository interface.
// 2. InsertTags is present in the Post repository interface.
// 3. GetTagsByPostID query references post_hashtags table.
// 4. InsertTags query references post_hashtags table with ON CONFLICT DO NOTHING.
// 5. GetByID populates post.Tags via GetTagsByPostID.
// 6. ToPostResponse uses post.Tags (not hardcoded []string{}).
// 7. Canonical baseline carries post_hashtags (converged Post terminology).

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hishumi/backend/pkg/migration"
)

func readPostRepoImpl(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(file)
	data, err := os.ReadFile(filepath.Join(dir, "post_repository_impl.go"))
	if err != nil {
		t.Fatalf("read post_repository_impl.go: %v", err)
	}
	return string(data)
}

func readPostHandlerFile(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// Navigate from infrastructure/repository → delivery/http
	dir := filepath.Dir(file)
	p := filepath.Join(dir, "..", "..", "delivery", "http", "post_handler.go")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read post_handler.go: %v", err)
	}
	return string(data)
}

func readPostSchemaMigration(t *testing.T) string {
	t.Helper()
	dir, err := migration.ResolveDir(".")
	if err != nil {
		t.Fatalf("resolve migration chain: %v", err)
	}
	p := filepath.Join(dir, "000001_canonical_schema.up.sql")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read canonical baseline: %v", err)
	}
	return string(data)
}

func TestPostTags_GetTagsByPostID_QueryReferencesTable(t *testing.T) {
	src := readPostRepoImpl(t)
	if !strings.Contains(src, "GetTagsByPostID") {
		t.Fatal("GetTagsByPostID not found in post_repository_impl.go")
	}
	if !strings.Contains(src, "FROM post_hashtags") {
		t.Fatal("GetTagsByPostID does not query post_hashtags table")
	}
}

func TestPostTags_InsertTags_QueryReferencesTable(t *testing.T) {
	src := readPostRepoImpl(t)
	if !strings.Contains(src, "InsertTags") {
		t.Fatal("InsertTags not found in post_repository_impl.go")
	}
	if !strings.Contains(src, "INSERT INTO post_hashtags") {
		t.Fatal("InsertTags does not INSERT INTO post_hashtags")
	}
}

func TestPostTags_InsertTags_IdempotentOnConflict(t *testing.T) {
	src := readPostRepoImpl(t)
	if !strings.Contains(src, "ON CONFLICT") {
		t.Fatal("InsertTags missing ON CONFLICT DO NOTHING — not idempotent")
	}
}

func TestPostTags_GetByID_PopulatesTagsFromRepo(t *testing.T) {
	src := readPostRepoImpl(t)
	// GetByID must call GetTagsByPostID and assign post.Tags
	if !strings.Contains(src, "GetTagsByPostID") {
		t.Fatal("GetByID does not call GetTagsByPostID")
	}
	if !strings.Contains(src, "post.Tags = tags") {
		t.Fatal("GetByID does not assign post.Tags from tag fetch result")
	}
}

func TestPostTags_Handler_UsesEntityTags_NotHardcoded(t *testing.T) {
	src := readPostHandlerFile(t)

	// The old hardcoded stub must be gone
	if strings.Contains(src, `[]string{}, // TODO: Populate from entity`) {
		t.Fatal("post_handler.go still has the hardcoded []string{} TODO stub — not fixed")
	}

	// The new wiring must reference post.Tags
	if !strings.Contains(src, "post.Tags") {
		t.Fatal("post_handler.go does not use post.Tags in ToPostResponse")
	}
}

func TestPostTags_CanonicalSchema_RenamesHashtagsTable(t *testing.T) {
	sql := readPostSchemaMigration(t)

	// The canonical baseline carries the converged Post terminology:
	// post_hashtags with post_id, and no content_hashtags residue.
	if !strings.Contains(sql, "CREATE TABLE public.post_hashtags") {
		t.Fatal("canonical baseline must define the post_hashtags table")
	}
	if !strings.Contains(sql, "post_id uuid") {
		t.Fatal("canonical baseline post_hashtags must carry post_id")
	}
	if strings.Contains(sql, "content_hashtags") {
		t.Fatal("canonical baseline must not reference the retired content_hashtags vocabulary")
	}
}

func TestPostTags_PostRepoInterface_HasTagMethods(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(file)
	data, err := os.ReadFile(filepath.Join(dir, "post_repository.go"))
	if err != nil {
		t.Fatalf("read post_repository.go: %v", err)
	}
	src := string(data)

	if !strings.Contains(src, "GetTagsByPostID") {
		t.Fatal("PostRepository interface missing GetTagsByPostID")
	}
	if !strings.Contains(src, "InsertTags") {
		t.Fatal("PostRepository interface missing InsertTags")
	}
}
