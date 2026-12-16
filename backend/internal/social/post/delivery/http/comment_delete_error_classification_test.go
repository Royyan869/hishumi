package http

// Error-classification lock for CommentHandler.DeleteComment.
//
// Delivery classifies the service's TYPED sentinels (auth.ErrOwnerRequired →
// 403, entity.ErrCommentNotFound → 404) via errors.Is — never by comparing
// error text. The pre-fix handler compared against
// "only comment author or moderator can delete comment", a string the service
// never returned, so every denial fell through to a 500.
//
// Source-inspection (no DB required), mirroring
// post_repository_error_classification_test.go.

import (
	"os"
	"strings"
	"testing"
)

func TestCommentHandler_DeleteCommentUsesSentinelClassification(t *testing.T) {
	raw, err := os.ReadFile("comment_handler.go")
	if err != nil {
		t.Fatalf("read comment_handler.go: %v", err)
	}
	src := string(raw)

	start := strings.Index(src, "// DeleteComment handles DELETE /api/v1/comments/{id}")
	if start < 0 {
		t.Fatal("comment_handler.go no longer documents DeleteComment — the classification lock needs its body")
	}
	rest := src[start:]
	end := strings.Index(rest, "// UpdateCommentRequest holds body for edit.")
	if end < 0 {
		end = len(rest)
	}
	body := rest[:end]

	if strings.Contains(body, "err.Error() ==") {
		t.Fatal("DeleteComment classifies service errors by error TEXT — use errors.Is on the sentinels")
	}
	if strings.Contains(body, "only comment author or moderator") {
		t.Fatal("DeleteComment still carries the dead 'only comment author or moderator' string — the service never returned it")
	}
	if !strings.Contains(body, "errors.Is(err, auth.ErrOwnerRequired)") {
		t.Fatal("DeleteComment does not map auth.ErrOwnerRequired to 403 via errors.Is")
	}
	if !strings.Contains(body, "errors.Is(err, entity.ErrCommentNotFound)") {
		t.Fatal("DeleteComment does not map entity.ErrCommentNotFound to 404 via errors.Is")
	}
}
