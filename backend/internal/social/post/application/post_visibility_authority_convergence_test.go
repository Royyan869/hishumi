package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/stretchr/testify/require"
)

// The viewer-visibility DECISION has ONE implementation: entity.CanViewPost.
//
// PostService.GetPostVisibleToViewer — the detail gate, the comment-write
// gate and the share-target validator — delegates to it, and the projection
// engine (feed / chat / comment reference / share preview) applies the same
// rule over pre-hydrated batch facts. This test locks the equivalence so the
// two boundaries can never drift apart again: the Stage-2 divergence (the owner
// of an inactive-author content) came from exactly such drift.
//
// The remaining split is structural, not semantic: the LIFECYCLE gate
// (deleted / hidden / inactive author) is enforced by GetPostPublic for the
// service path and by pre-hydrated columns for the batched projection path.
// Both deny to EVERYONE including the owner, and both are locked by
// content_access_test.go.
func TestPostVisibilityAuthority_ServiceAgreesWithDomainRule(t *testing.T) {
	author := uuid.New()
	other := uuid.New()

	cases := []struct {
		name         string
		visibility   entity.Visibility
		viewer       uuid.UUID
		followExists bool
		want         bool
	}{
		{"public anonymous", entity.VisibilityPublic, uuid.Nil, false, true},
		{"public third party", entity.VisibilityPublic, other, false, true},
		{"public owner", entity.VisibilityPublic, author, false, true},
		{"followers_only follower", entity.VisibilityFollowersOnly, other, true, true},
		{"followers_only owner", entity.VisibilityFollowersOnly, author, false, true},
		{"followers_only non-follower", entity.VisibilityFollowersOnly, other, false, false},
		{"followers_only anonymous", entity.VisibilityFollowersOnly, uuid.Nil, true, false},
		{"private owner", entity.VisibilityPrivate, author, false, true},
		{"private non-owner even when following", entity.VisibilityPrivate, other, true, false},
		{"private anonymous", entity.VisibilityPrivate, uuid.Nil, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakePostRepo()
			svc := NewPostService(repo, nil, nil, fakeAccountChecker{}, nil)
			post := storePost(repo, author, tc.visibility, false)

			_, err := svc.GetPostVisibleToViewer(
				context.Background(),
				&fakeTx{followExists: tc.followExists},
				tc.viewer,
				post.ID,
			)
			serviceAllows := err == nil

			ruleAllows := entity.CanViewPost(entity.PostAccessInput{
				ViewerID:      tc.viewer,
				AuthorID:      author,
				Status:        post.Status,
				Visibility:    tc.visibility,
				IsHidden:      post.IsHidden,
				Deleted:       post.DeletedAt != nil,
				AuthorActive:  true, // GetPostPublic enforced this before the rule runs
				FollowsAuthor: tc.followExists && tc.viewer != uuid.Nil,
			})

			require.Equal(t, tc.want, serviceAllows, "service gate result")
			require.Equal(t, ruleAllows, serviceAllows,
				"the service gate MUST be the one domain rule (service=%v rule=%v)",
				serviceAllows, ruleAllows)
		})
	}
}
