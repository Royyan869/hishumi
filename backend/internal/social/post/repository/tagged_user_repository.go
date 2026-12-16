package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// TaggedUserRepository is the single persistence authority for Tag People on
// Posts.
//
// Tag People and Mention are independent. This repository never reads or
// writes mention_occurrences.
type TaggedUserRepository interface {
	// ReplaceForPost replaces the complete ordered Tag People set for one Post
	// inside the caller's transaction.
	ReplaceForPost(ctx context.Context, tx db.Tx, postID uuid.UUID, tagged []*entity.PostTaggedUser) error

	// ListByPostID returns tagged users ordered by selection position.
	ListByPostID(ctx context.Context, tx db.Tx, postID uuid.UUID) ([]*entity.PostTaggedUser, error)

	// ListProjectionsByPostIDs returns tagged-user projections for one or more
	// Posts, ordered by (post_id, position). perPostLimit <= 0 means all users;
	// a positive value returns at most that many users per Post for previews.
	ListProjectionsByPostIDs(ctx context.Context, tx db.Tx, postIDs []uuid.UUID, perPostLimit int) ([]*entity.TaggedUserProjection, error)
}
