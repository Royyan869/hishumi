package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/like/entity"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// CommentRepository defines the minimum comment persistence needed for comment likes.
type CommentRepository interface {
	GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error)
}

// CommentLikeRepository defines the target-like persistence needed for comment likes.
type CommentLikeRepository interface {
	InsertLike(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType entity.TargetType, userID uuid.UUID) error
	DeleteLike(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType entity.TargetType, userID uuid.UUID) error
	ExistsLike(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType entity.TargetType, userID uuid.UUID) (bool, error)
	CountLikes(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType entity.TargetType) (int, error)
}

// CommentLikeService handles governed like toggles for comments.
//
// Comment likes share the same mutation pattern as Post likes, but the
// validation surface is narrower:
//   - comment must exist
//   - comment must not be soft-deleted
//   - parent Post must exist and not be deleted
//   - block checks must be enforced against the comment author and parent
//     Post author
//   - unlike remains idempotent and skips validation
type CommentLikeService struct {
	db           Transactor
	likeRepo     CommentLikeRepository
	postRepo     PostRepository
	commentRepo  CommentRepository
	blockChecker BlockChecker
}

// NewCommentLikeService creates a new comment like service with the provided dependencies.
func NewCommentLikeService(
	db Transactor,
	postRepo PostRepository,
	commentRepo CommentRepository,
	likeRepo CommentLikeRepository,
	blockChecker BlockChecker,
) *CommentLikeService {
	return &CommentLikeService{
		db:           db,
		likeRepo:     likeRepo,
		postRepo:     postRepo,
		commentRepo:  commentRepo,
		blockChecker: blockChecker,
	}
}

// ToggleCommentLike atomically toggles a like on a comment.
//
// The unlike path intentionally skips validation so a user can remove a like
// even if the comment or parent Post has since been deleted or blocked.
func (s *CommentLikeService) ToggleCommentLike(ctx context.Context, commentID, userID uuid.UUID) (ToggleResult, error) {
	var result ToggleResult

	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		isLiked, err := s.likeRepo.ExistsLike(ctx, tx, commentID, entity.TargetTypeComment, userID)
		if err != nil {
			return fmt.Errorf("check like exists failed: %w", err)
		}

		if isLiked {
			if err := s.likeRepo.DeleteLike(ctx, tx, commentID, entity.TargetTypeComment, userID); err != nil {
				return fmt.Errorf("delete like failed: %w", err)
			}
			result.Liked = false
		} else {
			if err := s.validateCommentLikeTarget(ctx, tx, commentID, userID); err != nil {
				return err
			}

			if err := s.likeRepo.InsertLike(ctx, tx, commentID, entity.TargetTypeComment, userID); err != nil {
				return fmt.Errorf("insert like failed: %w", err)
			}
			result.Liked = true
		}

		count, err := s.likeRepo.CountLikes(ctx, tx, commentID, entity.TargetTypeComment)
		if err != nil {
			return fmt.Errorf("count likes failed: %w", err)
		}
		result.Count = count

		return nil
	})

	return result, err
}

func (s *CommentLikeService) validateCommentLikeTarget(ctx context.Context, tx db.Tx, commentID, userID uuid.UUID) error {
	comment, err := s.commentRepo.GetByID(ctx, tx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &entity.ErrTargetNotFound{TargetID: commentID, TargetType: entity.TargetTypeComment}
		}
		return fmt.Errorf("get comment failed: %w", err)
	}

	if comment.DeletedAt != nil {
		return &entity.ErrTargetNotFound{TargetID: commentID, TargetType: entity.TargetTypeComment}
	}

	post, err := s.postRepo.GetByID(ctx, tx, comment.TargetID)
	if err != nil {
		if errors.Is(err, postentity.ErrPostNotFound) {
			return &entity.ErrPostNotFound{PostID: comment.TargetID}
		}
		return fmt.Errorf("get post failed: %w", err)
	}

	if post.Status == postentity.StatusDeleted {
		return &entity.ErrPostDeleted{PostID: comment.TargetID}
	}

	// Hidden (moderated/private) parent Post is not publicly accessible:
	// mirror the comment-list / Post-detail authority by treating it as
	// not-found so no existence info leaks through the like surface.
	if post.IsHidden {
		return &entity.ErrPostNotFound{PostID: comment.TargetID}
	}

	if s.blockChecker != nil {
		if userID != comment.AuthorID {
			blocked, err := s.blockChecker.ExistsBlock(ctx, tx, userID, comment.AuthorID)
			if err != nil {
				return fmt.Errorf("failed to check block status: %w", err)
			}
			if blocked {
				return &entity.ErrTargetNotFound{TargetID: commentID, TargetType: entity.TargetTypeComment}
			}
		}

		if comment.AuthorID != post.AuthorID && userID != post.AuthorID {
			blocked, err := s.blockChecker.ExistsBlock(ctx, tx, userID, post.AuthorID)
			if err != nil {
				return fmt.Errorf("failed to check block status: %w", err)
			}
			if blocked {
				return &entity.ErrTargetNotFound{TargetID: commentID, TargetType: entity.TargetTypeComment}
			}
		}
	}

	return nil
}

// IsCommentLikeReadable reports whether like metadata for a comment may be
// disclosed to a viewer. Uses the same visibility authority as
// validateCommentLikeTarget (comment exists, not soft-deleted, parent Post
// visible, no blocks) but read-oriented with viewerID (uuid.Nil = anonymous).
// Used to gate GET /likes/stats.
func (s *CommentLikeService) IsCommentLikeReadable(ctx context.Context, tx db.Tx, commentID, viewerID uuid.UUID) (bool, error) {
	comment, err := s.commentRepo.GetByID(ctx, tx, commentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("get comment failed: %w", err)
	}

	if comment.DeletedAt != nil {
		return false, nil
	}

	post, err := s.postRepo.GetByID(ctx, tx, comment.TargetID)
	if err != nil {
		if errors.Is(err, postentity.ErrPostNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("get post failed: %w", err)
	}

	if post.Status == postentity.StatusDeleted || post.IsHidden {
		return false, nil
	}

	if viewerID == uuid.Nil || (viewerID == comment.AuthorID && viewerID == post.AuthorID) {
		return true, nil
	}

	if s.blockChecker != nil {
		if viewerID != comment.AuthorID {
			blocked, err := s.blockChecker.ExistsBlock(ctx, tx, viewerID, comment.AuthorID)
			if err != nil {
				return false, fmt.Errorf("failed to check block status: %w", err)
			}
			if blocked {
				return false, nil
			}
		}

		if comment.AuthorID != post.AuthorID && viewerID != post.AuthorID {
			blocked, err := s.blockChecker.ExistsBlock(ctx, tx, viewerID, post.AuthorID)
			if err != nil {
				return false, fmt.Errorf("failed to check block status: %w", err)
			}
			if blocked {
				return false, nil
			}
		}
	}

	return true, nil
}
