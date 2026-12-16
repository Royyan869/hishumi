package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/like"
	"github.com/hishumi/backend/pkg/db"
)

// LikeRepositoryImpl handles like persistence using pgx-based DB layer.
type LikeRepositoryImpl struct{}

// NewLikeRepository creates a new LikeRepository.
func NewLikeRepository() like.Repository {
	return &LikeRepositoryImpl{}
}

// InsertLike creates a new like on a Post.
// Uses ON CONFLICT DO NOTHING for idempotent behavior.
func (r *LikeRepositoryImpl) InsertLike(
	ctx context.Context,
	tx interface{},
	postID, userID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		INSERT INTO post_likes (post_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT (post_id, user_id) DO NOTHING
	`, postID, userID)

	if err != nil {
		return fmt.Errorf("insert like failed: %w", err)
	}

	return nil
}

// DeleteLike removes a like on a Post.
// Returns nil even if like doesn't exist (idempotent).
func (r *LikeRepositoryImpl) DeleteLike(
	ctx context.Context,
	tx interface{},
	postID, userID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		DELETE FROM post_likes
		WHERE post_id = $1 AND user_id = $2
	`, postID, userID)

	if err != nil {
		return fmt.Errorf("delete like failed: %w", err)
	}

	return nil
}

// ExistsLike checks if a user has liked a Post.
func (r *LikeRepositoryImpl) ExistsLike(
	ctx context.Context,
	tx interface{},
	postID, userID uuid.UUID,
) (bool, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return false, fmt.Errorf("invalid transaction type")
	}

	var exists bool
	err := dbTx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM post_likes
			WHERE post_id = $1 AND user_id = $2
		)
	`, postID, userID).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("check like exists failed: %w", err)
	}

	return exists, nil
}

// CountLikes returns the number of likes for a Post.
func (r *LikeRepositoryImpl) CountLikes(
	ctx context.Context,
	tx interface{},
	postID uuid.UUID,
) (int, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return 0, fmt.Errorf("invalid transaction type")
	}

	var count int
	err := dbTx.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM post_likes
		WHERE post_id = $1
	`, postID).Scan(&count)

	if err != nil {
		return 0, fmt.Errorf("count likes failed: %w", err)
	}

	return count, nil
}

// GetLikeCreatedAt returns the created_at of an existing (post, user) like.
func (r *LikeRepositoryImpl) GetLikeCreatedAt(
	ctx context.Context,
	tx interface{},
	postID, userID uuid.UUID,
) (time.Time, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return time.Time{}, fmt.Errorf("invalid transaction type")
	}

	var createdAt time.Time
	err := dbTx.QueryRow(ctx, `
		SELECT created_at
		FROM post_likes
		WHERE post_id = $1 AND user_id = $2
	`, postID, userID).Scan(&createdAt)

	if err != nil {
		return time.Time{}, fmt.Errorf("get like created_at failed: %w", err)
	}

	return createdAt, nil
}
