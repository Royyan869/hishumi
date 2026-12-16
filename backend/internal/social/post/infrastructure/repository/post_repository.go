package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
)

var ErrDuplicatePostResourceOccurrence = errors.New("duplicate content resource occurrence")

// PostRepository defines the interface for content persistence.
type TrendingPost struct {
	Post  *entity.Post
	Score int
}

type TrendingRepository interface {
	ListTrending(ctx context.Context, tx interface{}, viewerID uuid.UUID, limit int, cursor string, since time.Time) ([]TrendingPost, string, error)
}

// TrashRepository is the owner-scoped Trash persistence authority.
//
// It is intentionally separate from PostRepository so existing read/write
// fakes keep their minimal surface; the canonical PostRepositoryImpl
// implements both.
type TrashRepository interface {
	// ListDeletedByAuthor returns owner-deleted Posts for one author, newest
	// deletion first. Moderation deletions are never included.
	ListDeletedByAuthor(ctx context.Context, tx interface{}, authorID uuid.UUID, limit int, cursor string) ([]*entity.Post, string, error)

	// ListPurgeableIDs returns owner-deleted Post IDs whose retention window
	// has elapsed. Rows are locked FOR UPDATE SKIP LOCKED for the duration of
	// the caller's transaction.
	ListPurgeableIDs(ctx context.Context, tx interface{}, cutoff time.Time, limit int) ([]uuid.UUID, error)

	// HardDelete permanently removes an owner-deleted Post together with the
	// related data that has no meaning without it. A zero cutoff means "no age
	// requirement" (owner-initiated permanent delete). Returns false when the
	// row is absent or no longer eligible.
	HardDelete(ctx context.Context, tx interface{}, postID uuid.UUID, cutoff time.Time) (bool, error)
}

type PostRepository interface {
	// Create persists a new content within a transaction.
	Create(ctx context.Context, tx interface{}, post *entity.Post) error

	// CreateMedia persists media attachments within a transaction.
	CreateMedia(ctx context.Context, tx interface{}, media []*entity.PostMedia) error

	// GetByID retrieves content without locking (for read-only operations).
	GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error)

	// GetForUpdate retrieves content with FOR UPDATE lock.
	// This prevents concurrent modifications and must be used within a transaction.
	GetForUpdate(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error)

	// Update persists content changes within a transaction.
	Update(ctx context.Context, tx interface{}, post *entity.Post) error

	// ListByAuthor retrieves content by author ID with cursor-based pagination.
	// Returns active, non-deleted content by the author, filtered by viewer-aware
	// visibility: owner sees all; followers see public+followers_only; strangers
	// see public only. Pass uuid.Nil as viewerID for anonymous callers.
	ListByAuthor(ctx context.Context, tx interface{}, authorID uuid.UUID, viewerID uuid.UUID, limit int, cursor string) ([]*entity.Post, string, error)

	// GetMedia retrieves all media for a content.
	GetMedia(ctx context.Context, tx interface{}, postID uuid.UUID) ([]*entity.PostMedia, error)

	// GetTagsByPostID retrieves hashtags for a content item.
	// Returns an empty (non-nil) slice when the content has no tags.
	GetTagsByPostID(ctx context.Context, tx interface{}, postID uuid.UUID) ([]string, error)

	// InsertTags persists hashtags for a content item within a transaction.
	// Each tag string is stored as-is (caller responsible for normalisation).
	// Idempotent: duplicate (post_id, hashtag) rows are ignored via ON CONFLICT DO NOTHING.
	InsertTags(ctx context.Context, tx interface{}, postID uuid.UUID, tags []string) error
}
