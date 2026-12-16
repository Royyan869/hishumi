package entity

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newActivePost() *Post {
	return &Post{
		ID:       uuid.New(),
		AuthorID: uuid.New(),
		Status:   StatusActive,
	}
}

func TestDeleteByUserSetsTrashProvenance(t *testing.T) {
	post := newActivePost()

	if err := post.DeleteByUser(); err != nil {
		t.Fatalf("DeleteByUser() error = %v", err)
	}
	if post.Status != StatusDeleted {
		t.Fatalf("status = %s, want %s", post.Status, StatusDeleted)
	}
	if post.DeletedAt == nil {
		t.Fatal("DeletedAt must be set")
	}
	if post.DeletionSource != DeletionSourceUser {
		t.Fatalf("deletion source = %q, want %q", post.DeletionSource, DeletionSourceUser)
	}
}

func TestDeleteForModerationSetsModerationProvenance(t *testing.T) {
	post := newActivePost()

	if err := post.DeleteForModeration(); err != nil {
		t.Fatalf("DeleteForModeration() error = %v", err)
	}
	if post.Status != StatusDeleted {
		t.Fatalf("status = %s, want %s", post.Status, StatusDeleted)
	}
	if post.DeletionSource != DeletionSourceModeration {
		t.Fatalf("deletion source = %q, want %q", post.DeletionSource, DeletionSourceModeration)
	}
}

func TestRestoreWithinRetention(t *testing.T) {
	post := newActivePost()
	if err := post.DeleteByUser(); err != nil {
		t.Fatalf("DeleteByUser() error = %v", err)
	}
	deletedAt := post.DeletedAt

	restoreAt := deletedAt.Add(TrashRetention - time.Second)
	if err := post.Restore(restoreAt); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}
	if post.Status != StatusActive {
		t.Fatalf("status = %s, want %s", post.Status, StatusActive)
	}
	if post.DeletedAt != nil {
		t.Fatal("DeletedAt must be cleared on restore")
	}
	if post.DeletionSource != "" {
		t.Fatalf("deletion source = %q, want empty", post.DeletionSource)
	}
}

func TestRestoreAtRetentionBoundaryIsAllowed(t *testing.T) {
	post := newActivePost()
	if err := post.DeleteByUser(); err != nil {
		t.Fatalf("DeleteByUser() error = %v", err)
	}

	if err := post.Restore(post.DeletedAt.Add(TrashRetention)); err != nil {
		t.Fatalf("Restore() at boundary error = %v, want nil", err)
	}
}

func TestRestoreAfterRetentionIsRejected(t *testing.T) {
	post := newActivePost()
	if err := post.DeleteByUser(); err != nil {
		t.Fatalf("DeleteByUser() error = %v", err)
	}

	err := post.Restore(post.DeletedAt.Add(TrashRetention + time.Second))
	if !errors.Is(err, ErrTrashRetentionExpired) {
		t.Fatalf("Restore() error = %v, want ErrTrashRetentionExpired", err)
	}
	if post.Status != StatusDeleted {
		t.Fatalf("status = %s, want %s after rejected restore", post.Status, StatusDeleted)
	}
}

func TestRestoreModerationDeletedIsRejected(t *testing.T) {
	post := newActivePost()
	if err := post.DeleteForModeration(); err != nil {
		t.Fatalf("DeleteForModeration() error = %v", err)
	}

	err := post.Restore(time.Now())
	if !errors.Is(err, ErrPostDeletedByModeration) {
		t.Fatalf("Restore() error = %v, want ErrContentDeletedByModeration", err)
	}
	if post.Status != StatusDeleted {
		t.Fatalf("status = %s, want %s after rejected restore", post.Status, StatusDeleted)
	}
}

func TestRestoreActivePostIsRejected(t *testing.T) {
	post := newActivePost()

	err := post.Restore(time.Now())
	if !errors.Is(err, ErrPostNotDeleted) {
		t.Fatalf("Restore() error = %v, want ErrContentNotDeleted", err)
	}
}

func TestModerationDeleteOverridesUserProvenance(t *testing.T) {
	post := newActivePost()
	if err := post.DeleteByUser(); err != nil {
		t.Fatalf("DeleteByUser() error = %v", err)
	}

	if err := post.DeleteForModeration(); err != nil {
		t.Fatalf("DeleteForModeration() after user delete error = %v", err)
	}
	if post.DeletionSource != DeletionSourceModeration {
		t.Fatalf("deletion source = %q, want %q", post.DeletionSource, DeletionSourceModeration)
	}
	if err := post.Restore(time.Now()); !errors.Is(err, ErrPostDeletedByModeration) {
		t.Fatalf("Restore() error = %v, want ErrContentDeletedByModeration", err)
	}
}

func TestDeleteByUserIsIdempotent(t *testing.T) {
	post := newActivePost()
	if err := post.DeleteByUser(); err != nil {
		t.Fatalf("DeleteByUser() error = %v", err)
	}
	if err := post.DeleteByUser(); err != nil {
		t.Fatalf("second DeleteByUser() error = %v", err)
	}
	if post.DeletionSource != DeletionSourceUser {
		t.Fatalf("deletion source = %q, want %q", post.DeletionSource, DeletionSourceUser)
	}
}
