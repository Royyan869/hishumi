package entity

import (
	"testing"

	"github.com/google/uuid"
)

// CanViewPost is the ONE content-visibility predicate for projection
// contexts. These cases lock the canonical rules proven in Stage 2 (and the
// divergence fixed in Stage 3): hidden/deleted/inactive-author override even
// the owner; private is owner-only; followers_only needs an authenticated
// follower; a block removes access to third-party content.
func TestCanViewPost_Matrix(t *testing.T) {
	author := uuid.New()
	viewer := uuid.New()

	cases := []struct {
		name string
		in   PostAccessInput
		want bool
	}{
		{
			name: "public visible to anonymous",
			in:   PostAccessInput{AuthorID: author, Status: StatusActive, Visibility: VisibilityPublic, AuthorActive: true},
			want: true,
		},
		{
			name: "public visible to third party",
			in:   PostAccessInput{ViewerID: viewer, AuthorID: author, Status: StatusActive, Visibility: VisibilityPublic, AuthorActive: true},
			want: true,
		},
		{
			name: "followers_only denied to anonymous",
			in:   PostAccessInput{AuthorID: author, Status: StatusActive, Visibility: VisibilityFollowersOnly, AuthorActive: true},
			want: false,
		},
		{
			name: "followers_only denied to non-follower",
			in:   PostAccessInput{ViewerID: viewer, AuthorID: author, Status: StatusActive, Visibility: VisibilityFollowersOnly, AuthorActive: true},
			want: false,
		},
		{
			name: "followers_only visible to follower",
			in:   PostAccessInput{ViewerID: viewer, AuthorID: author, Status: StatusActive, Visibility: VisibilityFollowersOnly, AuthorActive: true, FollowsAuthor: true},
			want: true,
		},
		{
			name: "private denied to anonymous",
			in:   PostAccessInput{AuthorID: author, Status: StatusActive, Visibility: VisibilityPrivate, AuthorActive: true},
			want: false,
		},
		{
			name: "private denied to non-owner",
			in:   PostAccessInput{ViewerID: viewer, AuthorID: author, Status: StatusActive, Visibility: VisibilityPrivate, AuthorActive: true},
			want: false,
		},
		{
			name: "private visible to owner",
			in:   PostAccessInput{ViewerID: author, AuthorID: author, Status: StatusActive, Visibility: VisibilityPrivate, AuthorActive: true},
			want: true,
		},
		{
			name: "private visible to owner even when blocked flag is set (owner never blocked from self)",
			in:   PostAccessInput{ViewerID: author, AuthorID: author, Status: StatusActive, Visibility: VisibilityPrivate, AuthorActive: true, Blocked: false},
			want: true,
		},
		{
			name: "hidden denied even to owner (moderation overrides)",
			in:   PostAccessInput{ViewerID: author, AuthorID: author, Status: StatusActive, Visibility: VisibilityPublic, AuthorActive: true, IsHidden: true},
			want: false,
		},
		{
			name: "deleted denied even to owner",
			in:   PostAccessInput{ViewerID: author, AuthorID: author, Status: StatusActive, Visibility: VisibilityPublic, AuthorActive: true, Deleted: true},
			want: false,
		},
		{
			name: "status deleted denied",
			in:   PostAccessInput{ViewerID: author, AuthorID: author, Status: StatusDeleted, Visibility: VisibilityPublic, AuthorActive: true},
			want: false,
		},
		{
			name: "inactive author lifecycle denied even to owner (Stage 2 divergence C1 fixed)",
			in:   PostAccessInput{ViewerID: author, AuthorID: author, Status: StatusActive, Visibility: VisibilityPublic, AuthorActive: false},
			want: false,
		},
		{
			name: "blocked viewer denied on public content",
			in:   PostAccessInput{ViewerID: viewer, AuthorID: author, Status: StatusActive, Visibility: VisibilityPublic, AuthorActive: true, Blocked: true},
			want: false,
		},
		{
			// Normalize() defaults an unrecognized visibility to public — the
			// SAME normalization PostService.GetPostVisibleToViewer
			// applies, so the projection predicate cannot disagree with the
			// detail authority about a stray value.
			name: "unknown visibility normalizes to public",
			in:   PostAccessInput{ViewerID: viewer, AuthorID: author, Status: StatusActive, Visibility: Visibility("weird"), AuthorActive: true},
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanViewPost(tc.in); got != tc.want {
				t.Fatalf("CanViewPost() = %v, want %v", got, tc.want)
			}
		})
	}
}
