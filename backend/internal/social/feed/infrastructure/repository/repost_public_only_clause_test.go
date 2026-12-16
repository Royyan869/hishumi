package repository

// Canonical public-only repost rule, SQL side: a content repost stops being
// publicly distributed when its original is no longer public. This source
// lock mirrors the service-side rule and the other read surfaces (profile
// feed, search) because SQL predicates cannot be shared as Go functions.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGetFeed_RepostRequiresPublicOriginal(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "feed_repository_impl.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read feed_repository_impl.go: %v", err)
	}
	src := string(b)

	if !strings.Contains(src, "orig.visibility <> 'public'") {
		t.Fatal("feed SQL missing public-only repost original predicate")
	}
	if !strings.Contains(src, "occ.post_source_id IS NOT NULL") {
		// guard against a typo that would make the predicate unreachable
		t.Fatal("feed SQL missing post_source_id correlation")
	}
}
