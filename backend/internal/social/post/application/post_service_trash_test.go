package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
)

type trashTestRepo struct {
	moderationRestoreRepo

	listAuthorID uuid.UUID
	listItems    []*entity.Post
	listCursor   string

	hardDeleted  bool
	hardDeleteID uuid.UUID
}

var _ postrepo.PostRepository = (*trashTestRepo)(nil)
var _ postrepo.TrashRepository = (*trashTestRepo)(nil)

func (r *trashTestRepo) ListDeletedByAuthor(
	ctx context.Context,
	tx interface{},
	authorID uuid.UUID,
	limit int,
	cursor string,
) ([]*entity.Post, string, error) {
	r.listAuthorID = authorID
	return r.listItems, r.listCursor, nil
}

func (r *trashTestRepo) ListPurgeableIDs(
	ctx context.Context,
	tx interface{},
	cutoff time.Time,
	limit int,
) ([]uuid.UUID, error) {
	return nil, nil
}

func (r *trashTestRepo) HardDelete(
	ctx context.Context,
	tx interface{},
	postID uuid.UUID,
	cutoff time.Time,
) (bool, error) {
	r.hardDeleted = true
	r.hardDeleteID = postID
	return true, nil
}

func newTrashService(post *entity.Post) (*PostService, *trashTestRepo) {
	repo := &trashTestRepo{moderationRestoreRepo: moderationRestoreRepo{post: post}}
	return &PostService{postRepo: repo}, repo
}

func TestListTrashUsesAuthenticatedCaller(t *testing.T) {
	ownerID := uuid.New()
	items := []*entity.Post{{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusDeleted}}
	repo := &trashTestRepo{listItems: items}
	svc := &PostService{postRepo: repo}

	got, cursor, err := svc.ListTrash(context.Background(), nil, ownerID, 20, "")
	if err != nil {
		t.Fatalf("ListTrash() error = %v", err)
	}
	if repo.listAuthorID != ownerID {
		t.Fatalf("repository author = %s, want authenticated caller %s", repo.listAuthorID, ownerID)
	}
	if len(got) != 1 || cursor != "" {
		t.Fatalf("ListTrash() = %d items, cursor %q; want 1 item, empty cursor", len(got), cursor)
	}
}

func TestListTrashRejectsZeroCaller(t *testing.T) {
	repo := &trashTestRepo{}
	svc := &PostService{postRepo: repo}

	if _, _, err := svc.ListTrash(context.Background(), nil, uuid.Nil, 20, ""); err == nil {
		t.Fatal("ListTrash() with zero caller must fail")
	}
	if repo.listAuthorID != uuid.Nil {
		t.Fatal("repository must not be called with a zero caller")
	}
}

func TestRestorePostOwnerOnly(t *testing.T) {
	ownerID := uuid.New()
	otherID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}
	post.Status = entity.StatusDeleted
	deletedAt := time.Now().Add(-time.Hour)
	post.DeletedAt = &deletedAt
	post.DeletionSource = entity.DeletionSourceUser

	svc, repo := newTrashService(post)

	err := svc.RestorePost(context.Background(), nil, otherID, post.ID)
	if !errors.Is(err, auth.ErrOwnerRequired) {
		t.Fatalf("RestorePost() error = %v, want ErrOwnerRequired", err)
	}
	if repo.updateHits != 0 {
		t.Fatalf("Update hits = %d, want 0 for non-owner", repo.updateHits)
	}
}

func TestRestorePostModerationRejected(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}
	post.Status = entity.StatusDeleted
	deletedAt := time.Now().Add(-time.Hour)
	post.DeletedAt = &deletedAt
	post.DeletionSource = entity.DeletionSourceModeration

	svc, repo := newTrashService(post)

	err := svc.RestorePost(context.Background(), nil, ownerID, post.ID)
	if !errors.Is(err, entity.ErrPostDeletedByModeration) {
		t.Fatalf("RestorePost() error = %v, want ErrContentDeletedByModeration", err)
	}
	if repo.updateHits != 0 {
		t.Fatalf("Update hits = %d, want 0 for moderation deletion", repo.updateHits)
	}
}

func TestRestorePostExpiredRejected(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}
	post.Status = entity.StatusDeleted
	deletedAt := time.Now().Add(-entity.TrashRetention - time.Hour)
	post.DeletedAt = &deletedAt
	post.DeletionSource = entity.DeletionSourceUser

	svc, repo := newTrashService(post)

	err := svc.RestorePost(context.Background(), nil, ownerID, post.ID)
	if !errors.Is(err, entity.ErrTrashRetentionExpired) {
		t.Fatalf("RestorePost() error = %v, want ErrTrashRetentionExpired", err)
	}
	if repo.updateHits != 0 {
		t.Fatalf("Update hits = %d, want 0 for expired retention", repo.updateHits)
	}
}

func TestRestorePostWithinWindow(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}
	post.Status = entity.StatusDeleted
	deletedAt := time.Now().Add(-24 * time.Hour)
	post.DeletedAt = &deletedAt
	post.DeletionSource = entity.DeletionSourceUser

	svc, repo := newTrashService(post)

	if err := svc.RestorePost(context.Background(), nil, ownerID, post.ID); err != nil {
		t.Fatalf("RestorePost() error = %v", err)
	}
	if repo.updateHits != 1 {
		t.Fatalf("Update hits = %d, want 1", repo.updateHits)
	}
	if post.Status != entity.StatusActive || post.DeletedAt != nil || post.DeletionSource != "" {
		t.Fatalf("content not fully restored: status=%s deletedAt=%v source=%q",
			post.Status, post.DeletedAt, post.DeletionSource)
	}
}

func TestPermanentlyDeletePostOwnerOnly(t *testing.T) {
	ownerID := uuid.New()
	otherID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}
	post.Status = entity.StatusDeleted
	deletedAt := time.Now().Add(-time.Hour)
	post.DeletedAt = &deletedAt
	post.DeletionSource = entity.DeletionSourceUser

	svc, repo := newTrashService(post)

	err := svc.PermanentlyDeletePost(context.Background(), nil, otherID, post.ID)
	if !errors.Is(err, auth.ErrOwnerRequired) {
		t.Fatalf("PermanentlyDeletePost() error = %v, want ErrOwnerRequired", err)
	}
	if repo.hardDeleted {
		t.Fatal("HardDelete must not run for a non-owner")
	}
}

func TestPermanentlyDeletePostModerationRejected(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}
	post.Status = entity.StatusDeleted
	deletedAt := time.Now().Add(-time.Hour)
	post.DeletedAt = &deletedAt
	post.DeletionSource = entity.DeletionSourceModeration

	svc, repo := newTrashService(post)

	err := svc.PermanentlyDeletePost(context.Background(), nil, ownerID, post.ID)
	if !errors.Is(err, entity.ErrPostDeletedByModeration) {
		t.Fatalf("PermanentlyDeletePost() error = %v, want ErrContentDeletedByModeration", err)
	}
	if repo.hardDeleted {
		t.Fatal("HardDelete must not run for a moderation deletion")
	}
}

func TestPermanentlyDeletePostActiveRejected(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}

	svc, repo := newTrashService(post)

	err := svc.PermanentlyDeletePost(context.Background(), nil, ownerID, post.ID)
	if !errors.Is(err, entity.ErrPostNotDeleted) {
		t.Fatalf("PermanentlyDeletePost() error = %v, want ErrContentNotDeleted", err)
	}
	if repo.hardDeleted {
		t.Fatal("HardDelete must not run for an active Post")
	}
}

func TestPermanentlyDeletePostUserDeleted(t *testing.T) {
	ownerID := uuid.New()
	post := &entity.Post{ID: uuid.New(), AuthorID: ownerID, Status: entity.StatusActive}
	post.Status = entity.StatusDeleted
	deletedAt := time.Now().Add(-time.Hour)
	post.DeletedAt = &deletedAt
	post.DeletionSource = entity.DeletionSourceUser

	svc, repo := newTrashService(post)

	if err := svc.PermanentlyDeletePost(context.Background(), nil, ownerID, post.ID); err != nil {
		t.Fatalf("PermanentlyDeletePost() error = %v", err)
	}
	if !repo.hardDeleted {
		t.Fatal("HardDelete must run for an owner-deleted Post")
	}
	if repo.hardDeleteID != post.ID {
		t.Fatalf("HardDelete id = %s, want %s", repo.hardDeleteID, post.ID)
	}
}
