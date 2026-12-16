package entity

import "github.com/google/uuid"

// PostAccessInput is the complete viewer-scoped access snapshot for ONE
// content row in a PROJECTION context (feed / content detail / search / chat
// attachment / comment reference / share preview).
//
// It exists because projection surfaces must answer the SAME visibility
// question as `PostService.GetPostVisibleToViewer` while resolving many
// rows in one batch (no N+1). The service keeps its repo/repost orchestration;
// this struct carries the already-hydrated truth so the rule itself has ONE
// implementation.
type PostAccessInput struct {
	ViewerID uuid.UUID
	AuthorID uuid.UUID

	Status     Status
	Visibility Visibility

	// IsHidden is the moderation flag; Deleted is deleted_at IS NOT NULL.
	IsHidden bool
	Deleted  bool

	// AuthorActive is the coarsened author user-lifecycle == active
	// (viewercontext.CoarsenLifecycle(account_status, deleted_at) == active).
	AuthorActive bool

	// Blocked is true only when viewer != author, viewer != uuid.Nil and a
	// block exists between them (callers compute it; the predicate never
	// invents it).
	Blocked bool

	// FollowsAuthor is true when the authenticated viewer follows the author.
	FollowsAuthor bool
}

// CanViewPost is the ONE content visibility predicate for projection
// contexts. It mirrors, for a single content row, the canonical authority
// composed of PostService.GetPostPublic (lifecycle gate) +
// PostService.GetPostVisibleToViewer (viewer gate) and is locked by the
// same invariants:
//
//   - deleted / hidden / non-active author lifecycle: NOT visible — INCLUDING
//     to the owner (moderation and lifecycle override ownership).
//   - owner: visible (public / followers_only / private).
//   - public: visible to any viewer, including anonymous.
//   - followers_only: visible to an authenticated follower, and to the owner.
//   - private: owner only.
//   - anything else: not visible.
//
// The name is deliberately canonical: there must never be a second content
// visibility predicate. Deviation from the service path (documented): the
// service recurses into a content-type repost target; the projection engine
// resolves the nested target as an INDICATOR (identity + its own visibility
// check) instead of collapsing the outer card, which is the pre-existing
// projection-surface contract.
func CanViewPost(in PostAccessInput) bool {
	if in.IsHidden || in.Deleted || in.Status == StatusDeleted {
		return false
	}
	if !in.AuthorActive {
		return false
	}
	if in.ViewerID != uuid.Nil && in.ViewerID == in.AuthorID {
		return true
	}
	if in.Blocked {
		return false
	}
	switch in.Visibility.Normalize() {
	case VisibilityPublic:
		return true
	case VisibilityFollowersOnly:
		return in.ViewerID != uuid.Nil && in.FollowsAuthor
	default:
		return false
	}
}
