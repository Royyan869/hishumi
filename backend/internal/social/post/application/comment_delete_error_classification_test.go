package application

// Error-classification lock for CommentService.DeleteComment.
//
// A missing comment row and a non-author caller must be signalled with TYPED
// sentinels (entity.ErrCommentNotFound, auth.ErrOwnerRequired) so the delivery
// layer can map them to 404 / 403 via errors.Is. The old string literal
// ("only comment author can delete comment") never matched the handler's own
// string and collapsed every denial into a 500.
//
// Source-inspection (no DB required), mirroring
// post_repository_error_classification_test.go.

import (
	"os"
	"strings"
	"testing"
)

func TestCommentService_DeleteCommentUsesTypedClassification(t *testing.T) {
	raw, err := os.ReadFile("comment_service.go")
	if err != nil {
		t.Fatalf("read comment_service.go: %v", err)
	}
	src := string(raw)

	// Find the DeleteComment body: from its doc comment to the next method.
	start := strings.Index(src, "// DeleteComment soft deletes a comment.")
	if start < 0 {
		t.Fatal("comment_service.go no longer documents DeleteComment — the classification lock needs its body")
	}
	rest := src[start:]
	end := strings.Index(rest, "// UpdateComment edits a comment body.")
	if end < 0 {
		end = len(rest)
	}
	body := rest[:end]

	if strings.Contains(body, `"only comment author can delete comment"`) {
		t.Fatal("DeleteComment still signals the ownership rule by string literal — return auth.ErrOwnerRequired instead")
	}
	if !strings.Contains(body, "errors.Is(err, pgx.ErrNoRows)") {
		t.Fatal("DeleteComment does not classify a missing row with errors.Is(err, pgx.ErrNoRows)")
	}
	if !strings.Contains(body, "entity.ErrCommentNotFound") {
		t.Fatal("DeleteComment does not surface entity.ErrCommentNotFound for a missing row")
	}
	if !strings.Contains(body, "auth.ErrOwnerRequired") {
		t.Fatal("DeleteComment does not surface auth.ErrOwnerRequired for a non-author caller")
	}
}
