package evaluator_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/internal/governance/evaluator"
	"github.com/hishumi/backend/internal/governance/viewercontext"
)

// PHASE 3B — EnforceSearchPost helper tests.
//
// These tests pin the helper's behavior across the full pilot decision
// matrix. They use the same test helpers as search_post_shadow_test.go
// (newAnonVC, newAuthVC, newAuthVCWithRelationship, newTargetCtx)
// imported from the same _test package — so the canonical
// EvaluateSearchPost decision precedence is reused verbatim.

// helper — builds a PostPreview with the given IDs. The other fields
// are not consulted by EvaluateSearchPost.
func previewRow(authorID, postID uuid.UUID) *entity.PostPreview {
	return &entity.PostPreview{ID: postID, AuthorID: authorID}
}

// TestEnforceSearchPost_EnforceDropsDenyRow asserts that DENY decisions
// produce row drops in enforce mode. A removed author triggers DENY per
// the canonical evaluator precedence.
func TestEnforceSearchPost_EnforceDropsDenyRow(t *testing.T) {
	authorRemoved := uuid.New()
	authorActive := uuid.New()
	rowRemoved := previewRow(authorRemoved, uuid.New())
	rowActive := previewRow(authorActive, uuid.New())

	tc := newTargetCtx(
		map[uuid.UUID]viewercontext.PublicLifecycleState{
			authorRemoved: viewercontext.PublicLifecycleStateRemoved,
			authorActive:  viewercontext.PublicLifecycleStateActive,
		},
		map[uuid.UUID]viewercontext.PostModerationState{
			rowRemoved.ID: viewercontext.PostModerationStateVisible,
			rowActive.ID:  viewercontext.PostModerationStateVisible,
		},
	)

	res := evaluator.EnforceSearchPost(
		newAnonVC(), tc,
		[]*entity.PostPreview{rowRemoved, rowActive},
	)
	if len(res.Filtered) != 1 {
		t.Fatalf("enforce: expected 1 row after DENY drop, got %d", len(res.Filtered))
	}
	if res.Filtered[0] != rowActive {
		t.Errorf("enforce: surviving row should be active author's row")
	}
	if res.DroppedCount != 1 {
		t.Errorf("enforce: DroppedCount = %d; want 1", res.DroppedCount)
	}
	if res.OverriddenCount != 0 {
		t.Errorf("enforce: OverriddenCount = %d; want 0", res.OverriddenCount)
	}
}

// TestEnforceSearchPost_EnforceTombstoneOverridesLifecycle asserts that
// a hidden content (PostModerationStateHidden) produces a TOMBSTONE
// adapter decision, which keeps the row in the response but coarsens
// its lifecycle to "removed".
func TestEnforceSearchPost_EnforceTombstoneOverridesLifecycle(t *testing.T) {
	authorID := uuid.New()
	rowHidden := previewRow(authorID, uuid.New())

	tc := newTargetCtx(
		map[uuid.UUID]viewercontext.PublicLifecycleState{authorID: viewercontext.PublicLifecycleStateActive},
		map[uuid.UUID]viewercontext.PostModerationState{rowHidden.ID: viewercontext.PostModerationStateHidden},
	)

	res := evaluator.EnforceSearchPost(
		newAnonVC(), tc,
		[]*entity.PostPreview{rowHidden},
	)
	if len(res.Filtered) != 1 {
		t.Fatalf("enforce/tombstone: expected 1 row (kept), got %d", len(res.Filtered))
	}
	if res.LifecycleOverrides == nil {
		t.Fatalf("enforce/tombstone: LifecycleOverrides = nil; want map with row entry")
	}
	got, ok := res.LifecycleOverrides[rowHidden.ID]
	if !ok {
		t.Fatalf("enforce/tombstone: row missing from LifecycleOverrides map")
	}
	if got != evaluator.SearchPostLifecycleRemoved {
		t.Errorf("enforce/tombstone: lifecycle = %q; want %q", got, evaluator.SearchPostLifecycleRemoved)
	}
	if res.OverriddenCount != 1 || res.DroppedCount != 0 {
		t.Errorf("enforce/tombstone: counts = (drop=%d, override=%d); want (0, 1)",
			res.DroppedCount, res.OverriddenCount)
	}
}

// TestEnforceSearchPost_EnforceUnknownOverlayFailsOpen asserts the
// audit doctrine fail-open path: when overlays are missing (a transient
// hydration race), the row is included and no lifecycle override is
// emitted. This is the canonical "incomplete overlay ≠ proof of denial"
// behavior — without it, enforce mode would silently censor on every
// transient hydration glitch.
func TestEnforceSearchPost_EnforceUnknownOverlayFailsOpen(t *testing.T) {
	authorID := uuid.New()
	row := previewRow(authorID, uuid.New())

	// Target context with NO author lifecycle hydrated → evaluator emits
	// UNKNOWN/target_overlay_missing → adapter classifies as
	// unknown_fail_open with Include=true.
	tcEmpty := newTargetCtx(
		map[uuid.UUID]viewercontext.PublicLifecycleState{},
		map[uuid.UUID]viewercontext.PostModerationState{},
	)

	res := evaluator.EnforceSearchPost(
		newAnonVC(), tcEmpty,
		[]*entity.PostPreview{row},
	)
	if len(res.Filtered) != 1 {
		t.Errorf("enforce/unknown overlay: expected fail-open (1 row), got %d", len(res.Filtered))
	}
	if res.LifecycleOverrides != nil {
		t.Errorf("enforce/unknown overlay: LifecycleOverrides = %v; want nil", res.LifecycleOverrides)
	}
	if res.DroppedCount != 0 {
		t.Errorf("enforce/unknown overlay: DroppedCount = %d; want 0", res.DroppedCount)
	}
}

// TestEnforceSearchPost_EnforceInputInvalidFailsClosed asserts the
// other UNKNOWN branch: an evaluator construction defect (nil
// ViewerContext) causes EVERY row to be dropped. This is the safe-
// default — a handler-side bug must not silently expose unmoderated
// content if enforce mode is on.
func TestEnforceSearchPost_EnforceInputInvalidFailsClosed(t *testing.T) {
	authorID := uuid.New()
	row1 := previewRow(authorID, uuid.New())
	row2 := previewRow(authorID, uuid.New())

	res := evaluator.EnforceSearchPost(
		nil, nil, // construction defect — nil VC
		[]*entity.PostPreview{row1, row2},
	)
	if len(res.Filtered) != 0 {
		t.Errorf("enforce/input_invalid: expected fail-closed (0 rows), got %d", len(res.Filtered))
	}
	if res.DroppedCount != 2 {
		t.Errorf("enforce/input_invalid: DroppedCount = %d; want 2 (both rows fail-closed)", res.DroppedCount)
	}
}

// TestEnforceSearchPost_EnforceAllowsHappyPath asserts the dominant
// case is preserved end-to-end: hydrated overlays + active author +
// visible content + non-blocked relationship → row passes through with
// no override.
func TestEnforceSearchPost_EnforceAllowsHappyPath(t *testing.T) {
	authorID := uuid.New()
	row := previewRow(authorID, uuid.New())

	tc := newTargetCtx(
		map[uuid.UUID]viewercontext.PublicLifecycleState{authorID: viewercontext.PublicLifecycleStateActive},
		map[uuid.UUID]viewercontext.PostModerationState{row.ID: viewercontext.PostModerationStateVisible},
	)

	res := evaluator.EnforceSearchPost(
		newAnonVC(), tc,
		[]*entity.PostPreview{row},
	)
	if len(res.Filtered) != 1 || res.Filtered[0] != row {
		t.Errorf("enforce/allow: expected pass-through; got len=%d", len(res.Filtered))
	}
	if res.LifecycleOverrides != nil {
		t.Errorf("enforce/allow: LifecycleOverrides = %v; want nil", res.LifecycleOverrides)
	}
	if res.DroppedCount != 0 || res.OverriddenCount != 0 {
		t.Errorf("enforce/allow: counts = (drop=%d, override=%d); want zero", res.DroppedCount, res.OverriddenCount)
	}
}

// TestEnforceSearchPost_EnforceBlockedAuthorDropsRow asserts the
// authenticated-viewer relationship gate: a row whose author is in the
// viewer's bidirectional block set yields DENY and is dropped.
func TestEnforceSearchPost_EnforceBlockedAuthorDropsRow(t *testing.T) {
	viewerID := uuid.New()
	blockedAuthor := uuid.New()
	allowedAuthor := uuid.New()
	rowBlocked := previewRow(blockedAuthor, uuid.New())
	rowAllowed := previewRow(allowedAuthor, uuid.New())

	vc := newAuthVCWithRelationship(viewerID, []uuid.UUID{blockedAuthor})
	tc := newTargetCtx(
		map[uuid.UUID]viewercontext.PublicLifecycleState{
			blockedAuthor: viewercontext.PublicLifecycleStateActive,
			allowedAuthor: viewercontext.PublicLifecycleStateActive,
		},
		map[uuid.UUID]viewercontext.PostModerationState{
			rowBlocked.ID: viewercontext.PostModerationStateVisible,
			rowAllowed.ID: viewercontext.PostModerationStateVisible,
		},
	)

	res := evaluator.EnforceSearchPost(
		vc, tc,
		[]*entity.PostPreview{rowBlocked, rowAllowed},
	)
	if len(res.Filtered) != 1 {
		t.Fatalf("enforce/blocked: expected 1 row after block drop, got %d", len(res.Filtered))
	}
	if res.Filtered[0] != rowAllowed {
		t.Errorf("enforce/blocked: wrong row survived — expected non-blocked author's row")
	}
}

// TestEnforceSearchPost_NilContents asserts the helper handles a nil
// or empty posts slice without panic.
func TestEnforceSearchPost_NilPosts(t *testing.T) {
	enforce := evaluator.EnforceSearchPost(newAnonVC(), nil, nil)
	if len(enforce.Filtered) != 0 {
		t.Errorf("nil posts: Filtered len = %d; want 0", len(enforce.Filtered))
	}
	if enforce.DroppedCount != 0 || enforce.OverriddenCount != 0 {
		t.Errorf("nil posts: counts = (%d, %d); want zero", enforce.DroppedCount, enforce.OverriddenCount)
	}
}
