package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// MentionRepository is the single persistence authority for Mention
// occurrences on Posts and Comments.
//
// Mention and Tag People are independent. This repository never reads or
// writes post_tagged_users.
type MentionRepository interface {
	// ReplaceForPost replaces all mention occurrences for one Post inside the
	// caller's transaction. The same user may occur multiple times at different
	// offsets.
	ReplaceForPost(ctx context.Context, tx db.Tx, postID uuid.UUID, occurrences []*entity.MentionOccurrence) error

	// ReplaceForComment replaces all mention occurrences for one Comment inside
	// the caller's transaction.
	ReplaceForComment(ctx context.Context, tx db.Tx, commentID uuid.UUID, occurrences []*entity.MentionOccurrence) error

	// ListByPostID returns Post mentions ordered by start_offset.
	ListByPostID(ctx context.Context, tx db.Tx, postID uuid.UUID) ([]*entity.MentionOccurrence, error)

	// ListProjectionsByPostIDs returns Post mention projections for one or more
	// Posts, ordered by (post_id, start_offset). Every occurrence is returned:
	// repeated occurrences of the same user are never deduplicated, and
	// unavailable/suspended users remain in the projection with their raw
	// lifecycle truth for the application layer to coarsen.
	ListProjectionsByPostIDs(ctx context.Context, tx db.Tx, postIDs []uuid.UUID) ([]*entity.MentionProjection, error)

	// ListByCommentID returns Comment mentions ordered by start_offset.
	ListByCommentID(ctx context.Context, tx db.Tx, commentID uuid.UUID) ([]*entity.MentionOccurrence, error)

	// ListProjectionsByCommentIDs returns Comment mention projections for one
	// or more Comments, ordered by (comment_id, start_offset). Every occurrence
	// is returned: repeated occurrences of the same user are never
	// deduplicated, and unavailable/suspended users remain in the projection
	// with their raw lifecycle truth for the application layer to coarsen.
	ListProjectionsByCommentIDs(ctx context.Context, tx db.Tx, commentIDs []uuid.UUID) ([]*entity.CommentMentionProjection, error)
}
