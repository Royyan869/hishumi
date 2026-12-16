package repository

// Profile feed is another public discovery surface: a content repost must not
// appear there once its original is no longer public. The immutable-history
// / Trash queries are deliberately untouched.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestListByAuthor_RepostRequiresPublicOriginal(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "post_repository_impl.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read post_repository_impl.go: %v", err)
	}
	src := string(b)

	if !strings.Contains(src, "orig.visibility <> 'public'") {
		t.Fatal("profile feed SQL missing public-only repost original predicate")
	}
}
