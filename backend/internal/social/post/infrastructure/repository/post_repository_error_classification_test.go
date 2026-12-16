package repository

// Error-classification lock for PostRepositoryImpl.GetByID / GetForUpdate.
//
// A missing content row must be classified by ERROR TYPE
// (errors.Is(err, pgx.ErrNoRows)), never by matching the pgx error text, and it
// must surface the canonical entity.ErrPostNotFound sentinel so the delivery
// layer can distinguish not-found (404) from an infrastructure failure (5xx).
//
// Source-inspection (no DB required), mirroring content_author_lifecycle_test.go.

import (
	"strings"
	"testing"
)

func TestPostRepository_MissingRowUsesTypedClassification(t *testing.T) {
	src := readPostImplFile(t)

	if strings.Contains(src, `err.Error() == "no rows in result set"`) {
		t.Fatal("post_repository_impl.go still classifies a missing row by error TEXT — use errors.Is(err, pgx.ErrNoRows)")
	}
	if !strings.Contains(src, "errors.Is(err, pgx.ErrNoRows)") {
		t.Fatal("post_repository_impl.go does not classify a missing row with errors.Is(err, pgx.ErrNoRows)")
	}
	if !strings.Contains(src, "entity.ErrPostNotFound") {
		t.Fatal("post_repository_impl.go does not return entity.ErrPostNotFound for a missing row")
	}
}
