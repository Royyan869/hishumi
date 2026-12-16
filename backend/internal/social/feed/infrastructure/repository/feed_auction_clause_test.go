package repository

// SLICE A1 — Commerce-share governance contract lock.
//
// Owner decision: commerce-share (for_sale/auction) entries are NOT excluded
// from the feed when the source object is unavailable. The sharer's feed row
// stays; the ResourceProjection resolver emits the canonical tombstone.
// original_author_id is content-attribution only and must not gate
// commerce-share visibility.
//
// This test locks the NEGATIVE contract: the feed SQL must not contain the
// former FIX-3/FIX-4 exclusion predicates that required original_author_id
// AND a non-active commerce source. If these tokens reappear, the rejected
// design has been resurrected.

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGetFeed_CommerceShareNotExcludedBySourceLifecycle(t *testing.T) {
	_, thisFile, _, _ := runtime.Caller(0)
	implPath := filepath.Join(filepath.Dir(thisFile), "feed_repository_impl.go")
	b, err := os.ReadFile(implPath)
	if err != nil {
		t.Fatalf("cannot read feed_repository_impl.go: %v", err)
	}
	src := string(b)

	// Negative contract: the former FIX-3/FIX-4 commerce-share exclusion
	// predicates must not return. These tokens are the signature of the
	// rejected design that ANDed original_author_id with commerce source
	// availability.
	forbidden := []struct {
		description string
		token       string
	}{
		{
			"FIX-3 for_sale commerce-share exclusion (occ.for_sale_source_id governance)",
			"occ.for_sale_source_id IS NOT NULL",
		},
		{
			"FIX-4 auction commerce-share exclusion (occ.auction_source_id governance)",
			"occ.auction_source_id IS NOT NULL",
		},
		{
			"FIX-3 for_sale status exclusion predicate",
			"fps.status != 'active'",
		},
		{
			"FIX-4 auction status exclusion predicate",
			"a.status NOT IN ('scheduled', 'active')",
		},
	}

	for _, tt := range forbidden {
		if strings.Contains(src, tt.token) {
			t.Errorf(
				"feed SQL contains forbidden commerce-share exclusion token %q (%s) — "+
					"commerce-share entries must stay in feed; tombstone is projection-only",
				tt.token, tt.description,
			)
		}
	}

	// The feed SQL must not reference nonexistent auctions.deleted_at.
	if strings.Contains(src, "a.deleted_at") {
		t.Fatal("feed SQL still references nonexistent auctions.deleted_at")
	}

	// Positive contract: FIX-1 content-type repost governance must remain.
	if !strings.Contains(src, "occ.post_source_id IS NOT NULL") {
		t.Fatal("feed SQL missing FIX-1 content-type repost governance (occ.post_source_id)")
	}
	if !strings.Contains(src, "orig.status != 'active'") {
		t.Fatal("feed SQL missing FIX-1 content-type repost governance (orig.status predicate)")
	}
}
