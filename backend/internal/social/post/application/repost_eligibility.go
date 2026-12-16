package application

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// ErrRepostOriginalNotPublic is the canonical rejection for a Share-to-Post
// whose original is not public. It is deliberately distinct from access
// errors: a follower may READ a followers_only original and an owner may READ
// a private original, but neither may DISTRIBUTE it through a public repost.
var ErrRepostOriginalNotPublic = errors.New("repost original must be public")

// isPublicRepostOriginal is the repost-facing name of the ONE canonical
// distribution rule. It delegates to the entity authority so Share to Post and
// every other Post share channel can never disagree about eligibility.
func isPublicRepostOriginal(post *entity.Post) bool {
	return entity.CanSharePost(post)
}

// isShareToFeedOfPost reports whether an occurrence describes a public repost
// carrier of a content original. This is the only operation/resource pair that
// creates a share_to_feed repost of a post; commerce shares and direct inserts
// are deliberately excluded.
func isShareToFeedOfPost(occ *entity.PostResourceOccurrenceIdentity) bool {
	return occ != nil &&
		occ.Operation == entity.PostResourceOccurrenceOperationShareToFeed &&
		occ.ResourceType == entity.PostResourceOccurrenceResourceTypePost
}

// validatePublicOnlyRepostTarget is the ONE canonical public-only repost
// eligibility rule. Every service-level creation path that can emit a
// share_to_feed occurrence of a post must call it.
//
// The row is locked with FOR UPDATE because UpdateCaptionAndVisibility (and
// every other post lifecycle mutation) locks the same row before changing it.
// A repost therefore either observes the committed public original, or loses
// the race to the visibility change and is rejected. No unlocked read may be
// treated as authoritative here.
func (s *PostService) validatePublicOnlyRepostTarget(
	ctx context.Context,
	tx db.Tx,
	originalID uuid.UUID,
) error {
	original, err := s.postRepo.GetForUpdate(ctx, tx, originalID)
	if err != nil {
		return err
	}
	if original == nil {
		return entity.ErrPostNotFound
	}
	if !isPublicRepostOriginal(original) {
		return ErrRepostOriginalNotPublic
	}
	return nil
}
