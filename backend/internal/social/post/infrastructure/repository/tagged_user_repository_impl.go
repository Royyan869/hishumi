package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// TaggedUserRepositoryImpl handles Tag People persistence using pgx.
type TaggedUserRepositoryImpl struct{}

// NewTaggedUserRepository creates a new TaggedUserRepository.
func NewTaggedUserRepository() *TaggedUserRepositoryImpl {
	return &TaggedUserRepositoryImpl{}
}

// ReplaceForPost replaces the complete ordered Tag People set for one Post.
func (r *TaggedUserRepositoryImpl) ReplaceForPost(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
	tagged []*entity.PostTaggedUser,
) error {
	if postID == uuid.Nil {
		return fmt.Errorf("post_id is required")
	}

	seenUsers := make(map[uuid.UUID]struct{}, len(tagged))
	seenPositions := make(map[int]struct{}, len(tagged))
	for _, item := range tagged {
		if err := item.Validate(); err != nil {
			return err
		}
		if item.PostID != postID {
			return fmt.Errorf("tagged user parent does not match post_id")
		}
		if _, duplicate := seenUsers[item.UserID]; duplicate {
			return fmt.Errorf("duplicate tagged user %s", item.UserID)
		}
		if _, duplicate := seenPositions[item.Position]; duplicate {
			return fmt.Errorf("duplicate tagged user position %d", item.Position)
		}
		seenUsers[item.UserID] = struct{}{}
		seenPositions[item.Position] = struct{}{}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM post_tagged_users WHERE post_id = $1`, postID); err != nil {
		return fmt.Errorf("delete post tagged users failed: %w", err)
	}

	for _, item := range tagged {
		if _, err := tx.Exec(ctx, `
			INSERT INTO post_tagged_users (post_id, user_id, position, created_at)
			VALUES ($1, $2, $3, $4)
		`,
			postID,
			item.UserID,
			item.Position,
			item.CreatedAt,
		); err != nil {
			return fmt.Errorf("insert post tagged user failed: %w", err)
		}
	}

	return nil
}

// ListByPostID returns tagged users ordered by selection position.
func (r *TaggedUserRepositoryImpl) ListByPostID(
	ctx context.Context,
	tx db.Tx,
	postID uuid.UUID,
) ([]*entity.PostTaggedUser, error) {
	if postID == uuid.Nil {
		return nil, fmt.Errorf("post_id is required")
	}

	rows, err := tx.Query(ctx, `
		SELECT post_id, user_id, position, created_at
		FROM post_tagged_users
		WHERE post_id = $1
		ORDER BY position ASC, user_id ASC
	`, postID)
	if err != nil {
		return nil, fmt.Errorf("list post tagged users failed: %w", err)
	}
	defer rows.Close()

	out := make([]*entity.PostTaggedUser, 0)
	for rows.Next() {
		var item entity.PostTaggedUser
		if err := rows.Scan(&item.PostID, &item.UserID, &item.Position, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan tagged user failed: %w", err)
		}
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tagged user rows error: %w", err)
	}
	return out, nil
}

// ListProjectionsByPostIDs returns tagged-user projections for one or more
// Posts. perPostLimit <= 0 returns every tagged user; a positive value limits
// each Post to that many preview rows while TotalCount stays the full count.
func (r *TaggedUserRepositoryImpl) ListProjectionsByPostIDs(
	ctx context.Context,
	tx db.Tx,
	postIDs []uuid.UUID,
	perPostLimit int,
) ([]*entity.TaggedUserProjection, error) {
	if len(postIDs) == 0 {
		return []*entity.TaggedUserProjection{}, nil
	}

	rows, err := tx.Query(ctx, `
		WITH ranked AS (
			SELECT
				ptu.post_id,
				ptu.user_id,
				ptu.position,
				COALESCE(up.username, '') AS username,
				up.avatar_url,
				u.account_status,
				(u.deleted_at IS NOT NULL) AS user_deleted,
				ROW_NUMBER() OVER (
					PARTITION BY ptu.post_id
					ORDER BY ptu.position ASC, ptu.user_id ASC
				) AS row_number,
				COUNT(*) OVER (PARTITION BY ptu.post_id) AS total_count
			FROM post_tagged_users ptu
			JOIN users u ON u.id = ptu.user_id
			LEFT JOIN user_profiles up ON up.user_id = ptu.user_id
			WHERE ptu.post_id = ANY($1)
		)
		SELECT
			post_id, user_id, username, avatar_url, position,
			account_status, user_deleted, total_count
		FROM ranked
		WHERE ($2 = 0 OR row_number <= $2)
		ORDER BY post_id ASC, position ASC, user_id ASC
	`, postIDs, perPostLimit)
	if err != nil {
		return nil, fmt.Errorf("list post tagged user projections failed: %w", err)
	}
	defer rows.Close()

	out := make([]*entity.TaggedUserProjection, 0)
	for rows.Next() {
		var item entity.TaggedUserProjection
		if err := rows.Scan(
			&item.PostID,
			&item.UserID,
			&item.Username,
			&item.AvatarURL,
			&item.Position,
			&item.AccountStatus,
			&item.UserDeleted,
			&item.TotalCount,
		); err != nil {
			return nil, fmt.Errorf("scan tagged user projection failed: %w", err)
		}
		out = append(out, &item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tagged user projection rows error: %w", err)
	}
	return out, nil
}
