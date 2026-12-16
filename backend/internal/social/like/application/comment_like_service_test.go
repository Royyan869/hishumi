package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/like/application"
	likeentity "github.com/hishumi/backend/internal/social/like/entity"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockCommentRepository struct {
	getByIDFunc func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error)
}

func (m *mockCommentRepository) GetByID(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, tx, id)
	}
	return nil, errors.New("comment not found")
}

type mockCommentLikeRepository struct {
	insertLikeFunc func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, userID uuid.UUID) error
	deleteLikeFunc func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, userID uuid.UUID) error
	existsLikeFunc func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, userID uuid.UUID) (bool, error)
	countLikesFunc func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType) (int, error)
}

func (m *mockCommentLikeRepository) InsertLike(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, userID uuid.UUID) error {
	if m.insertLikeFunc != nil {
		return m.insertLikeFunc(ctx, tx, targetID, targetType, userID)
	}
	return nil
}

func (m *mockCommentLikeRepository) DeleteLike(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, userID uuid.UUID) error {
	if m.deleteLikeFunc != nil {
		return m.deleteLikeFunc(ctx, tx, targetID, targetType, userID)
	}
	return nil
}

func (m *mockCommentLikeRepository) ExistsLike(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, userID uuid.UUID) (bool, error) {
	if m.existsLikeFunc != nil {
		return m.existsLikeFunc(ctx, tx, targetID, targetType, userID)
	}
	return false, nil
}

func (m *mockCommentLikeRepository) CountLikes(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType) (int, error) {
	if m.countLikesFunc != nil {
		return m.countLikesFunc(ctx, tx, targetID, targetType)
	}
	return 0, nil
}

func TestCommentLikeService_ToggleCommentLike(t *testing.T) {
	t.Run("likes active comment successfully", func(t *testing.T) {
		commentID := uuid.New()
		postID := uuid.New()
		userID := uuid.New()
		commentAuthorID := uuid.New()
		postAuthorID := uuid.New()
		inserted := false

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				return &postentity.Post{
					ID:       postID,
					AuthorID: postAuthorID,
					Status:   postentity.StatusActive,
				}, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				return &postentity.Comment{
					ID:       commentID,
					AuthorID: commentAuthorID,
					TargetID: postID,
				}, nil
			},
		}

		likeRepo := &mockCommentLikeRepository{
			existsLikeFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, uid uuid.UUID) (bool, error) {
				return false, nil
			},
			insertLikeFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, uid uuid.UUID) error {
				inserted = true
				return nil
			},
			countLikesFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType) (int, error) {
				return 1, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, likeRepo, &mockBlockChecker{})

		result, err := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.NoError(t, err)
		assert.True(t, result.Liked)
		assert.Equal(t, 1, result.Count)
		assert.True(t, inserted)
	})

	t.Run("rejects deleted comment", func(t *testing.T) {
		commentID := uuid.New()
		postID := uuid.New()
		userID := uuid.New()
		deletedAt := time.Now()

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				return &postentity.Post{
					ID:     postID,
					Status: postentity.StatusActive,
				}, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				return &postentity.Comment{
					ID:        commentID,
					AuthorID:  uuid.New(),
					TargetID:  postID,
					DeletedAt: &deletedAt,
				}, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, &mockCommentLikeRepository{}, &mockBlockChecker{})

		_, err := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.Error(t, err)
		var notFoundErr *likeentity.ErrTargetNotFound
		assert.ErrorAs(t, err, &notFoundErr)
	})

	t.Run("rejects comment under deleted Post", func(t *testing.T) {
		commentID := uuid.New()
		postID := uuid.New()
		userID := uuid.New()

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				return &postentity.Post{
					ID:     postID,
					Status: postentity.StatusDeleted,
				}, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				return &postentity.Comment{
					ID:       commentID,
					AuthorID: uuid.New(),
					TargetID: postID,
				}, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, &mockCommentLikeRepository{}, &mockBlockChecker{})

		_, err := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.Error(t, err)
		var deletedErr *likeentity.ErrPostDeleted
		assert.ErrorAs(t, err, &deletedErr)
	})

	t.Run("rejects comment under hidden Post", func(t *testing.T) {
		commentID := uuid.New()
		postID := uuid.New()
		userID := uuid.New()

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				return &postentity.Post{
					ID:       postID,
					Status:   postentity.StatusActive,
					IsHidden: true,
				}, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				return &postentity.Comment{
					ID:       commentID,
					AuthorID: uuid.New(),
					TargetID: postID,
				}, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, &mockCommentLikeRepository{}, &mockBlockChecker{})

		_, err := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.Error(t, err)
		var notFoundErr *likeentity.ErrPostNotFound
		assert.ErrorAs(t, err, &notFoundErr, "hidden parent Post must block comment likes via not-found")
	})

	t.Run("rejects when blocked by comment author", func(t *testing.T) {
		commentID := uuid.New()
		postID := uuid.New()
		userID := uuid.New()
		commentAuthorID := uuid.New()
		postAuthorID := uuid.New()

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				return &postentity.Post{
					ID:       postID,
					AuthorID: postAuthorID,
					Status:   postentity.StatusActive,
				}, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				return &postentity.Comment{
					ID:       commentID,
					AuthorID: commentAuthorID,
					TargetID: postID,
				}, nil
			},
		}

		blocker := &mockBlockChecker{
			existsBlockFunc: func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
				return true, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, &mockCommentLikeRepository{}, blocker)

		_, err := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.Error(t, err)
		var notFoundErr *likeentity.ErrTargetNotFound
		assert.ErrorAs(t, err, &notFoundErr)
	})

	t.Run("rejects when blocked by parent Post author", func(t *testing.T) {
		commentID := uuid.New()
		postID := uuid.New()
		userID := uuid.New()
		commentAuthorID := uuid.New()
		postAuthorID := uuid.New()
		blockCalls := 0

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				return &postentity.Post{
					ID:       postID,
					AuthorID: postAuthorID,
					Status:   postentity.StatusActive,
				}, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				return &postentity.Comment{
					ID:       commentID,
					AuthorID: commentAuthorID,
					TargetID: postID,
				}, nil
			},
		}

		blocker := &mockBlockChecker{
			existsBlockFunc: func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
				blockCalls++
				return blockCalls == 2, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, &mockCommentLikeRepository{}, blocker)

		_, err := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.Error(t, err)
		var notFoundErr *likeentity.ErrTargetNotFound
		assert.ErrorAs(t, err, &notFoundErr)
		assert.Equal(t, 2, blockCalls)
	})

	t.Run("unlike remains idempotent even if target is now deleted", func(t *testing.T) {
		commentID := uuid.New()
		userID := uuid.New()
		deleteCount := 0

		likeRepo := &mockCommentLikeRepository{
			existsLikeFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, uid uuid.UUID) (bool, error) {
				return true, nil
			},
			deleteLikeFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, uid uuid.UUID) error {
				deleteCount++
				return nil
			},
			countLikesFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType) (int, error) {
				return 0, nil
			},
		}

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				t.Fatalf("Post lookup should not run on unlike")
				return nil, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				t.Fatalf("comment lookup should not run on unlike")
				return nil, nil
			},
		}

		blocker := &mockBlockChecker{
			existsBlockFunc: func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
				t.Fatalf("block lookup should not run on unlike")
				return false, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, likeRepo, blocker)

		result, err := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.NoError(t, err)
		assert.False(t, result.Liked)
		assert.Equal(t, 1, deleteCount)
	})

	t.Run("duplicate like remains idempotent", func(t *testing.T) {
		commentID := uuid.New()
		postID := uuid.New()
		userID := uuid.New()
		commentAuthorID := uuid.New()
		postAuthorID := uuid.New()
		insertCount := 0

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*postentity.Post, error) {
				return &postentity.Post{
					ID:       postID,
					AuthorID: postAuthorID,
					Status:   postentity.StatusActive,
				}, nil
			},
		}

		commentRepo := &mockCommentRepository{
			getByIDFunc: func(ctx context.Context, tx db.Tx, id uuid.UUID) (*postentity.Comment, error) {
				return &postentity.Comment{
					ID:       commentID,
					AuthorID: commentAuthorID,
					TargetID: postID,
				}, nil
			},
		}

		likeRepo := &mockCommentLikeRepository{
			existsLikeFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, uid uuid.UUID) (bool, error) {
				return false, nil
			},
			insertLikeFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType, uid uuid.UUID) error {
				insertCount++
				return nil
			},
			countLikesFunc: func(ctx context.Context, tx db.Tx, targetID uuid.UUID, targetType likeentity.TargetType) (int, error) {
				return 1, nil
			},
		}

		service := application.NewCommentLikeService(&mockTransactor{}, postRepo, commentRepo, likeRepo, &mockBlockChecker{})

		first, err1 := service.ToggleCommentLike(context.Background(), commentID, userID)
		second, err2 := service.ToggleCommentLike(context.Background(), commentID, userID)

		require.NoError(t, err1)
		require.NoError(t, err2)
		assert.True(t, first.Liked)
		assert.True(t, second.Liked)
		assert.Equal(t, 2, insertCount)
	})
}
