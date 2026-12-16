package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// MentionRepositoryImpl handles Mention occurrence persistence using pgx.
type MentionRepositoryImpl struct{}

// NewMentionRepository creates a new MentionRepository.
func NewMentionRepository() *MentionRepositoryImpl {
	return &MentionRepositoryImpl{}
}

// ReplaceForPost replaces all Mention occurrences for one Post.
func (r *MentionRepositoryImpl) ReplaceForPost(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
	occurrences []*entity.MentionOccurrence,
) error {
	if postID == uuid.Nil {
		return fmt.Errorf("post_id is required")
	}
	if err := validatePostOccurrences(postID, occurrences); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM mention_occurrences WHERE post_id = $1`, postID); err != nil {
		return fmt.Errorf("delete post mention occurrences failed: %w", err)
	}

	for _, occurrence := range occurrences {
		if _, err := tx.Exec(ctx, `
			INSERT INTO mention_occurrences (
				id, post_id, user_id, start_offset, end_offset, created_at
			) VALUES ($1, $2, $3, $4, $5, $6)
		`,
			occurrence.ID,
			postID,
			occurrence.UserID,
			occurrence.StartOffset,
			occurrence.EndOffset,
			occurrence.CreatedAt,
		); err != nil {
			return fmt.Errorf("insert post mention occurrence failed: %w", err)
		}
	}

	return nil
}

// ReplaceForComment replaces all Mention occurrences for one Comment.
func (r *MentionRepositoryImpl) ReplaceForComment(
	ctx context.Context,
	tx db.Tx,
	commentID uuid.UUID,
	occurrences []*entity.MentionOccurrence,
) error {
	if commentID == uuid.Nil {
		return fmt.Errorf("comment_id is required")
	}
	if err := validateCommentOccurrences(commentID, occurrences); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM mention_occurrences WHERE comment_id = $1`, commentID); err != nil {
		return fmt.Errorf("delete comment mention occurrences failed: %w", err)
	}

	for _, occurrence := range occurrences {
		if _, err := tx.Exec(ctx, `
			INSERT INTO mention_occurrences (
				id, comment_id, user_id, start_offset, end_offset, created_at
			) VALUES ($1, $2, $3, $4, $5, $6)
		`,
			occurrence.ID,
			commentID,
			occurrence.UserID,
			occurrence.StartOffset,
			occurrence.EndOffset,
			occurrence.CreatedAt,
		); err != nil {
			return fmt.Errorf("insert comment mention occurrence failed: %w", err)
		}
	}

	return nil
}

// ListByPostID returns Post mentions ordered by start_offset.
func (r *MentionRepositoryImpl) ListByPostID(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) ([]*entity.MentionOccurrence, error) {
	if postID == uuid.Nil {
		return nil, fmt.Errorf("post_id is required")
	}

	rows, err := tx.Query(ctx, `
		SELECT id, post_id, comment_id, user_id, start_offset, end_offset, created_at
		FROM mention_occurrences
		WHERE post_id = $1
		ORDER BY start_offset ASC, id ASC
	`, postID)
	if err != nil {
		return nil, fmt.Errorf("list post mention occurrences failed: %w", err)
	}
	defer rows.Close()

	return scanMentionOccurrences(rows)
}

// ListProjectionsByPostIDs returns Post mention projections for one or more
// Posts, ordered by text position. Repeated occurrences remain separate rows.
func (r *MentionRepositoryImpl) ListProjectionsByPostIDs(
	ctx context.Context,
	tx db.Tx,
	postIDs []uuid.UUID,
) ([]*entity.MentionProjection, error) {
	if len(postIDs) == 0 {
		return []*entity.MentionProjection{}, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT
			mo.post_id,
			mo.user_id,
			mo.start_offset,
			mo.end_offset,
			COALESCE(up.username, '') AS username,
			up.avatar_url,
			u.account_status,
			(u.deleted_at IS NOT NULL) AS user_deleted
		FROM mention_occurrences mo
		JOIN users u ON u.id = mo.user_id
		LEFT JOIN user_profiles up ON up.user_id = mo.user_id
		WHERE mo.post_id = ANY($1)
		ORDER BY mo.post_id ASC, mo.start_offset ASC, mo.id ASC
	`, postIDs)
	if err != nil {
		return nil, fmt.Errorf("list post mention projections failed: %w", err)
	}
	defer rows.Close()

	out := make([]*entity.MentionProjection, 0)
	for rows.Next() {
		var item entity.MentionProjection
		if err := rows.Scan(
			&item.PostID,
			&item.UserID,
			&item.StartOffset,
			&item.EndOffset,
			&item.Username,
			&item.AvatarURL,
			&item.AccountStatus,
			&item.UserDeleted,
		); err != nil {
			return nil, fmt.Errorf("scan post mention projection failed: %w", err)
		}
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("post mention projection rows error: %w", err)
	}
	return out, nil
}

// ListByCommentID returns Comment mentions ordered by start_offset.
func (r *MentionRepositoryImpl) ListByCommentID(
	ctx context.Context,
	tx db.Tx,
	commentID uuid.UUID,
) ([]*entity.MentionOccurrence, error) {
	if commentID == uuid.Nil {
		return nil, fmt.Errorf("comment_id is required")
	}

	rows, err := tx.Query(ctx, `
		SELECT id, post_id, comment_id, user_id, start_offset, end_offset, created_at
		FROM mention_occurrences
		WHERE comment_id = $1
		ORDER BY start_offset ASC, id ASC
	`, commentID)
	if err != nil {
		return nil, fmt.Errorf("list comment mention occurrences failed: %w", err)
	}
	defer rows.Close()

	return scanMentionOccurrences(rows)
}

// ListProjectionsByCommentIDs returns Comment mention projections for one or
// more Comments, ordered by text position. Repeated occurrences remain
// separate rows.
func (r *MentionRepositoryImpl) ListProjectionsByCommentIDs(
	ctx context.Context,
	tx db.Tx,
	commentIDs []uuid.UUID,
) ([]*entity.CommentMentionProjection, error) {
	if len(commentIDs) == 0 {
		return []*entity.CommentMentionProjection{}, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT
			mo.comment_id,
			mo.user_id,
			mo.start_offset,
			mo.end_offset,
			COALESCE(up.username, '') AS username,
			up.avatar_url,
			u.account_status,
			(u.deleted_at IS NOT NULL) AS user_deleted
		FROM mention_occurrences mo
		JOIN users u ON u.id = mo.user_id
		LEFT JOIN user_profiles up ON up.user_id = mo.user_id
		WHERE mo.comment_id = ANY($1)
		ORDER BY mo.comment_id ASC, mo.start_offset ASC, mo.id ASC
	`, commentIDs)
	if err != nil {
		return nil, fmt.Errorf("list comment mention projections failed: %w", err)
	}
	defer rows.Close()

	out := make([]*entity.CommentMentionProjection, 0)
	for rows.Next() {
		var item entity.CommentMentionProjection
		if err := rows.Scan(
			&item.CommentID,
			&item.UserID,
			&item.StartOffset,
			&item.EndOffset,
			&item.Username,
			&item.AvatarURL,
			&item.AccountStatus,
			&item.UserDeleted,
		); err != nil {
			return nil, fmt.Errorf("scan comment mention projection failed: %w", err)
		}
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("comment mention projection rows error: %w", err)
	}
	return out, nil
}

func scanMentionOccurrences(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]*entity.MentionOccurrence, error) {
	out := make([]*entity.MentionOccurrence, 0)
	for rows.Next() {
		var occurrence entity.MentionOccurrence
		if err := rows.Scan(
			&occurrence.ID,
			&occurrence.PostID,
			&occurrence.CommentID,
			&occurrence.UserID,
			&occurrence.StartOffset,
			&occurrence.EndOffset,
			&occurrence.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan mention occurrence failed: %w", err)
		}
		out = append(out, &occurrence)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mention occurrence rows error: %w", err)
	}
	return out, nil
}

func validatePostOccurrences(postID uuid.UUID, occurrences []*entity.MentionOccurrence) error {
	if len(occurrences) == 0 {
		return nil
	}
	seenStarts := make(map[int]struct{}, len(occurrences))
	for _, occurrence := range occurrences {
		if err := occurrence.Validate(); err != nil {
			return err
		}
		if !occurrence.IsPost() || *occurrence.PostID != postID {
			return fmt.Errorf("mention occurrence parent does not match post_id")
		}
		if occurrence.CommentID != nil {
			return fmt.Errorf("post mention occurrence must not have comment_id")
		}
		if _, duplicate := seenStarts[occurrence.StartOffset]; duplicate {
			return fmt.Errorf("duplicate mention start_offset %d", occurrence.StartOffset)
		}
		seenStarts[occurrence.StartOffset] = struct{}{}
	}
	return nil
}

func validateCommentOccurrences(commentID uuid.UUID, occurrences []*entity.MentionOccurrence) error {
	if len(occurrences) == 0 {
		return nil
	}
	seenStarts := make(map[int]struct{}, len(occurrences))
	for _, occurrence := range occurrences {
		if err := occurrence.Validate(); err != nil {
			return err
		}
		if !occurrence.IsComment() || *occurrence.CommentID != commentID {
			return fmt.Errorf("mention occurrence parent does not match comment_id")
		}
		if occurrence.PostID != nil {
			return fmt.Errorf("comment mention occurrence must not have post_id")
		}
		if _, duplicate := seenStarts[occurrence.StartOffset]; duplicate {
			return fmt.Errorf("duplicate mention start_offset %d", occurrence.StartOffset)
		}
		seenStarts[occurrence.StartOffset] = struct{}{}
	}
	return nil
}
