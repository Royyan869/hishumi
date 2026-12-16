package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
)

type moderationRestoreRepo struct {
	post             *entity.Post
	getForUpdateHits int
	updateHits       int
	updatedPost      *entity.Post
}

var _ postrepo.PostRepository = (*moderationRestoreRepo)(nil)

func (r *moderationRestoreRepo) Create(ctx context.Context, tx interface{}, post *entity.Post) error {
	return nil
}

func (r *moderationRestoreRepo) CreateMedia(ctx context.Context, tx interface{}, media []*entity.PostMedia) error {
	return nil
}

func (r *moderationRestoreRepo) GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
	if r.post == nil {
		return nil, errors.New("content not found")
	}
	return r.post, nil
}

func (r *moderationRestoreRepo) GetForUpdate(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
	r.getForUpdateHits++
	if r.post == nil {
		return nil, errors.New("content not found")
	}
	return r.post, nil
}

func (r *moderationRestoreRepo) Update(ctx context.Context, tx interface{}, post *entity.Post) error {
	r.updateHits++
	r.updatedPost = post
	return nil
}

func (r *moderationRestoreRepo) ListByAuthor(ctx context.Context, tx interface{}, authorID uuid.UUID, viewerID uuid.UUID, limit int, cursor string) ([]*entity.Post, string, error) {
	return nil, "", nil
}

func (r *moderationRestoreRepo) GetMedia(ctx context.Context, tx interface{}, postID uuid.UUID) ([]*entity.PostMedia, error) {
	return nil, nil
}

func (r *moderationRestoreRepo) GetTagsByPostID(ctx context.Context, tx interface{}, postID uuid.UUID) ([]string, error) {
	return []string{}, nil
}

func (r *moderationRestoreRepo) InsertTags(ctx context.Context, tx interface{}, postID uuid.UUID, tags []string) error {
	return nil
}

func newModerationRestoreService(post *entity.Post) (*PostService, *moderationRestoreRepo) {
	repo := &moderationRestoreRepo{post: post}
	return &PostService{postRepo: repo}, repo
}

func TestSoftDeleteForModeration_SetsDeletedState(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{
		ID:       uuid.New(),
		AuthorID: ownerID,
		Status:   entity.StatusActive,
	}

	svc, repo := newModerationRestoreService(post)

	if err := svc.SoftDeleteForModeration(context.Background(), nil, post.ID); err != nil {
		t.Fatalf("SoftDeleteForModeration() error = %v", err)
	}
	if repo.getForUpdateHits != 1 {
		t.Fatalf("GetForUpdate hits = %d; want 1", repo.getForUpdateHits)
	}
	if repo.updateHits != 1 {
		t.Fatalf("Update hits = %d; want 1", repo.updateHits)
	}
	if post.Status != entity.StatusDeleted {
		t.Fatalf("Status = %s; want %s", post.Status, entity.StatusDeleted)
	}
	if post.DeletedAt == nil {
		t.Fatal("DeletedAt should be set")
	}
	if post.DeletionSource != entity.DeletionSourceModeration {
		t.Fatalf("DeletionSource = %q, want %q", post.DeletionSource, entity.DeletionSourceModeration)
	}
}

func TestSoftDeleteForModeration_OverridesOwnerProvenance(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{
		ID:             uuid.New(),
		AuthorID:       ownerID,
		Status:         entity.StatusActive,
		DeletionSource: entity.DeletionSourceUser,
	}
	deletedAt := time.Now().Add(-time.Hour)
	post.Status = entity.StatusDeleted
	post.DeletedAt = &deletedAt

	svc, repo := newModerationRestoreService(post)

	if err := svc.SoftDeleteForModeration(context.Background(), nil, post.ID); err != nil {
		t.Fatalf("SoftDeleteForModeration() error = %v", err)
	}
	if repo.updateHits != 1 {
		t.Fatalf("Update hits = %d; want 1", repo.updateHits)
	}
	if post.DeletionSource != entity.DeletionSourceModeration {
		t.Fatalf("DeletionSource = %q, want %q", post.DeletionSource, entity.DeletionSourceModeration)
	}
	if err := svc.RestorePost(context.Background(), nil, ownerID, post.ID); !errors.Is(err, entity.ErrPostDeletedByModeration) {
		t.Fatalf("RestorePost() error = %v, want ErrContentDeletedByModeration", err)
	}
}

func TestRestoreFromModeration_NormalPostClearsDeletedAtAndRestoresActive(t *testing.T) {
	ownerID := uuid.New()
	deletedAt := time.Now().Add(-time.Hour)
	post := &entity.Post{
		ID:             uuid.New(),
		AuthorID:       ownerID,
		Status:         entity.StatusDeleted,
		IsHidden:       false,
		DeletedAt:      &deletedAt,
		DeletionSource: entity.DeletionSourceModeration,
	}

	svc, repo := newModerationRestoreService(post)

	if err := svc.RestoreFromModeration(context.Background(), nil, post.ID); err != nil {
		t.Fatalf("RestoreFromModeration() error = %v", err)
	}
	if repo.updateHits != 1 {
		t.Fatalf("Update hits = %d; want 1", repo.updateHits)
	}
	if post.Status != entity.StatusActive {
		t.Fatalf("Status = %s; want %s", post.Status, entity.StatusActive)
	}
	if post.DeletedAt != nil {
		t.Fatal("DeletedAt should be cleared")
	}
	if post.DeletionSource != "" {
		t.Fatalf("DeletionSource = %q, want empty after moderation restore", post.DeletionSource)
	}
	if post.IsHidden {
		t.Fatal("IsHidden should remain false")
	}
	if post.AuthorID != ownerID {
		t.Fatalf("AuthorID changed: got %s want %s", post.AuthorID, ownerID)
	}
}

func TestRestoreFromModeration_HiddenPostPreservesHiddenFlag(t *testing.T) {
	ownerID := uuid.New()
	deletedAt := time.Now().Add(-time.Hour)
	post := &entity.Post{
		ID:        uuid.New(),
		AuthorID:  ownerID,
		Status:    entity.StatusDeleted,
		IsHidden:  true,
		DeletedAt: &deletedAt,
	}

	svc, _ := newModerationRestoreService(post)

	if err := svc.RestoreFromModeration(context.Background(), nil, post.ID); err != nil {
		t.Fatalf("RestoreFromModeration() error = %v", err)
	}
	if !post.IsHidden {
		t.Fatal("IsHidden should remain true")
	}
}

func TestDeletePost_UserDeleteBehaviorUnchanged(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{
		ID:       uuid.New(),
		AuthorID: ownerID,
		Status:   entity.StatusActive,
	}

	svc, repo := newModerationRestoreService(post)

	if err := svc.DeletePost(context.Background(), nil, ownerID, post.ID); err != nil {
		t.Fatalf("DeletePost() error = %v", err)
	}
	if repo.updateHits != 1 {
		t.Fatalf("Update hits = %d; want 1", repo.updateHits)
	}
	if post.Status != entity.StatusDeleted {
		t.Fatalf("Status = %s; want %s", post.Status, entity.StatusDeleted)
	}
	if post.DeletedAt == nil {
		t.Fatal("DeletedAt should be set")
	}
	if post.DeletionSource != entity.DeletionSourceUser {
		t.Fatalf("DeletionSource = %q, want %q", post.DeletionSource, entity.DeletionSourceUser)
	}
}
