package application

import (
	"context"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/social/like"
	likeentity "github.com/hishumi/backend/internal/social/like/entity"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
)

// Transactor represents the ability to execute functions within transactions.
type Transactor interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}

// BlockChecker defines the interface for checking block relationships.
type BlockChecker interface {
	ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error)
}

// PostRepository interface for dependency injection.
type PostRepository interface {
	GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error)
}

// OutboxInserter defines the interface for inserting outbox events.
type OutboxInserter interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// LikeNotificationScrubber removes the post.liked notification a liker
// produced on a Post. Called on UNLIKE within the same transaction as the
// like-row deletion so a later LIKE is a new occurrence and can re-notify.
// Nil-safe: a nil scrubber skips the scrub (notification correctness requires
// the real dependency at the composition root).
type LikeNotificationScrubber interface {
	DeletePostLikedNotification(ctx context.Context, tx interface{}, likerID, postID uuid.UUID) error
}

// likeLikedIdempotencyKey scopes the post.liked outbox key to a LIKE
// occurrence. The created_at is the (post, user) like row's singleton
// timestamp; within one occurrence concurrent/retry inserts read the same
// value (dedup preserved) while a LIKE after an UNLIKE has a fresh created_at
// (new key => new delivery).
func likeLikedIdempotencyKey(postID, userID uuid.UUID, createdAt time.Time) string {
	return fmt.Sprintf("post.liked.%s.%s.%d", postID, userID, createdAt.UnixNano())
}

// Service handles like business logic.
type Service struct {
	db                   Transactor
	likeRepo             like.Repository
	postRepo             PostRepository
	outboxRepo           OutboxInserter
	blockChecker         BlockChecker             // For filtering likes from blocked users
	invariantLogger      InvariantLogger          // Logs invariant violations for monitoring
	notificationScrubber LikeNotificationScrubber // Removes stale like notifications on unlike
}

// NewService creates a new LikeService with explicit dependencies.
// blockChecker can be nil - if nil, no block filtering will be performed.
// invariantLogger is optional - if nil, no invariant violation logging will occur.
// notificationScrubber is optional but required for re-like notification
// correctness (see LikeNotificationScrubber).
func NewService(db Transactor, postRepo PostRepository, likeRepo like.Repository, outboxRepo OutboxInserter, blockChecker BlockChecker, invariantLogger InvariantLogger, notificationScrubber LikeNotificationScrubber) *Service {
	return &Service{
		db:                   db,
		likeRepo:             likeRepo,
		postRepo:             postRepo,
		outboxRepo:           outboxRepo,
		blockChecker:         blockChecker,
		invariantLogger:      invariantLogger,
		notificationScrubber: notificationScrubber,
	}
}

// Like creates a like on a Post by a user.
//
// Transaction flow:
// 1. BEGIN
// 2. Validate Post exists
// 3. Reject if deleted
// 4. Check block relationship
// 5. Insert like
// 6. Insert outbox event for notification
// 7. COMMIT
//
// Validates:
// - Post exists
// - Post status is not deleted
// - No block exists between user and post author
// Returns nil on success (idempotent - can be called multiple times).
func (s *Service) Like(ctx context.Context, postID, userID uuid.UUID) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Validate Post exists and is not deleted
		post, err := s.postRepo.GetByID(ctx, tx, postID)
		if err != nil {
			if errors.Is(err, entity.ErrPostNotFound) {
				return &likeentity.ErrPostNotFound{PostID: postID}
			}
			return fmt.Errorf("get post failed: %w", err)
		}

		// Validate Post is not deleted
		if post.Status == entity.StatusDeleted {
			LikeOnDeletedPostViolation(ctx, s.invariantLogger, userID, postID)
			return &likeentity.ErrPostDeleted{PostID: postID}
		}

		// Validate Post is not hidden (moderated/private). Mirrors the
		// canonical Post visibility authority: hidden Post is treated as
		// not-found so its existence is not leaked through the like surface.
		if post.IsHidden {
			return &likeentity.ErrPostNotFound{PostID: postID}
		}

		// BLOCK FILTERING: Check if user is blocked by post author
		// Don't allow liking own Post (that's fine), but check for blocks
		if s.blockChecker != nil && userID != post.AuthorID {
			blocked, err := s.blockChecker.ExistsBlock(ctx, tx, userID, post.AuthorID)
			if err != nil {
				return fmt.Errorf("failed to check block status: %w", err)
			}
			if blocked {
				return &likeentity.ErrPostNotFound{PostID: postID} // Treat as not found to avoid leaking block info
			}
		}

		// Insert like (idempotent via ON CONFLICT DO NOTHING)
		if err := s.likeRepo.InsertLike(ctx, tx, postID, userID); err != nil {
			return fmt.Errorf("insert like failed: %w", err)
		}

		// Read back the like occurrence timestamp. Under concurrent double
		// toggles both transactions settle on the same committed row, so
		// retries dedup to a single outbox event.
		createdAt, err := s.likeRepo.GetLikeCreatedAt(ctx, tx, postID, userID)
		if err != nil {
			return fmt.Errorf("get like created_at failed: %w", err)
		}

		// Insert outbox event for notification delivery
		// EventType: events.EventPostLiked
		// AggregateType: "post"
		// AggregateID: postID
		payload := map[string]any{
			"actor_id":      userID,
			"recipient_id":  post.AuthorID,
			"post_id":       postID,
			"occurrence_at": createdAt.Format(time.RFC3339Nano),
		}
		// Idempotency key: post.liked.{postID}.{userID}.{likeCreatedAt}
		idempotencyKey := likeLikedIdempotencyKey(postID, userID, createdAt)
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventPostLiked, uuid.Nil, payload, idempotencyKey)); err != nil {
			return fmt.Errorf("insert outbox event failed: %w", err)
		}

		return nil
	})
}

// Unlike removes a like on a Post by a user.
// Idempotent - returns nil even if like doesn't exist.
//
// Notification lifecycle: removing the like also removes any post.liked
// notification this user produced on the Post, so a later LIKE is a new
// occurrence that can notify again. The scrub is atomic with the row delete.
func (s *Service) Unlike(ctx context.Context, postID, userID uuid.UUID) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Capture the like occurrence BEFORE deleting the row so the realtime
		// unlike event keeps the same occurrence identity as post.liked.
		// A missing like (idempotent unlike) produces no event.
		createdAt, likeErr := s.likeRepo.GetLikeCreatedAt(ctx, tx, postID, userID)

		if err := s.likeRepo.DeleteLike(ctx, tx, postID, userID); err != nil {
			return fmt.Errorf("delete like failed: %w", err)
		}

		if s.notificationScrubber != nil {
			if err := s.notificationScrubber.DeletePostLikedNotification(ctx, tx, userID, postID); err != nil {
				return fmt.Errorf("delete like notification failed: %w", err)
			}
		}

		if likeErr == nil {
			if err := s.emitPostUnlikedEvent(ctx, tx, postID, userID, createdAt); err != nil {
				return err
			}
		}

		return nil
	})
}

// postUnlikedIdempotencyKey scopes the realtime-only unlike event to ONE like
// occurrence (the same created_at used by post.liked). Retries of the same
// transaction dedupe; a later unlike after a new like has a fresh key.
func postUnlikedIdempotencyKey(postID, userID uuid.UUID, createdAt time.Time) string {
	return fmt.Sprintf("post.unliked.%s.%s.%d", postID, userID, createdAt.UnixNano())
}

// emitPostUnlikedEvent writes the realtime-only engagement invalidation for an
// unlike. There is intentionally no unlike notification; this event exists so
// the post owner's engagement count converges over WS + REST.
//
// A missing post (hard-delete) has no recipient: skip, never fail the unlike.
func (s *Service) emitPostUnlikedEvent(
	ctx context.Context,
	tx db.Tx,
	postID, userID uuid.UUID,
	createdAt time.Time,
) error {
	if s.outboxRepo == nil || s.postRepo == nil {
		return nil
	}
	post, err := s.postRepo.GetByID(ctx, tx, postID)
	if err != nil {
		return nil
	}
	payload := map[string]any{
		"actor_id":      userID,
		"recipient_id":  post.AuthorID,
		"post_id":       postID,
		"occurrence_at": createdAt.Format(time.RFC3339Nano),
	}
	if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventPostUnliked, uuid.Nil, payload, postUnlikedIdempotencyKey(postID, userID, createdAt))); err != nil {
		return fmt.Errorf("insert outbox event failed: %w", err)
	}
	return nil
}

// ToggleResult holds the outcome of a Post like toggle.
type ToggleResult struct {
	Liked bool
	Count int
}

// TogglePostLike atomically toggles a like on a Post.
//
// Transaction flow:
// 1. BEGIN
// 2. Check if user already liked this Post
// 3. If liked → delete like (unlike) — no validation needed
// 4. If not liked → validate Post exists + not deleted + not blocked → insert like → emit outbox
// 5. Count likes
// 6. COMMIT
//
// The unlike path skips Post/block validation intentionally: a user who
// previously liked a Post that was later deleted or whose author blocked them
// should still be able to unlike.
func (s *Service) TogglePostLike(ctx context.Context, postID, userID uuid.UUID) (ToggleResult, error) {
	var result ToggleResult
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		isLiked, err := s.likeRepo.ExistsLike(ctx, tx, postID, userID)
		if err != nil {
			return fmt.Errorf("check like exists failed: %w", err)
		}

		if isLiked {
			// Unlike path: no validation needed (idempotent delete). Capture the
			// occurrence timestamp before deleting so the realtime unlike event
			// keeps the same identity as post.liked.
			createdAt, err := s.likeRepo.GetLikeCreatedAt(ctx, tx, postID, userID)
			if err != nil {
				return fmt.Errorf("get like created_at failed: %w", err)
			}

			if err := s.likeRepo.DeleteLike(ctx, tx, postID, userID); err != nil {
				return fmt.Errorf("delete like failed: %w", err)
			}

			// Release the like occurrence: scrub the post.liked notification
			// so a later LIKE can notify again (atomic with the row delete).
			if s.notificationScrubber != nil {
				if err := s.notificationScrubber.DeletePostLikedNotification(ctx, tx, userID, postID); err != nil {
					return fmt.Errorf("delete like notification failed: %w", err)
				}
			}

			if err := s.emitPostUnlikedEvent(ctx, tx, postID, userID, createdAt); err != nil {
				return err
			}

			result.Liked = false
		} else {
			// Like path: full validation.
			post, err := s.postRepo.GetByID(ctx, tx, postID)
			if err != nil {
				if errors.Is(err, entity.ErrPostNotFound) {
					return &likeentity.ErrPostNotFound{PostID: postID}
				}
				return fmt.Errorf("get post failed: %w", err)
			}

			if post.Status == entity.StatusDeleted {
				LikeOnDeletedPostViolation(ctx, s.invariantLogger, userID, postID)
				return &likeentity.ErrPostDeleted{PostID: postID}
			}

			if post.IsHidden {
				return &likeentity.ErrPostNotFound{PostID: postID}
			}

			if s.blockChecker != nil && userID != post.AuthorID {
				blocked, err := s.blockChecker.ExistsBlock(ctx, tx, userID, post.AuthorID)
				if err != nil {
					return fmt.Errorf("failed to check block status: %w", err)
				}
				if blocked {
					return &likeentity.ErrPostNotFound{PostID: postID}
				}
			}

			if err := s.likeRepo.InsertLike(ctx, tx, postID, userID); err != nil {
				return fmt.Errorf("insert like failed: %w", err)
			}

			createdAt, err := s.likeRepo.GetLikeCreatedAt(ctx, tx, postID, userID)
			if err != nil {
				return fmt.Errorf("get like created_at failed: %w", err)
			}

			payload := map[string]any{
				"actor_id":      userID,
				"recipient_id":  post.AuthorID,
				"post_id":       postID,
				"occurrence_at": createdAt.Format(time.RFC3339Nano),
			}
			idempotencyKey := likeLikedIdempotencyKey(postID, userID, createdAt)
			if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventPostLiked, uuid.Nil, payload, idempotencyKey)); err != nil {
				return fmt.Errorf("insert outbox event failed: %w", err)
			}

			result.Liked = true
		}

		count, err := s.likeRepo.CountLikes(ctx, tx, postID)
		if err != nil {
			return fmt.Errorf("count likes failed: %w", err)
		}
		result.Count = count

		return nil
	})
	return result, err
}

// IsPostLikeReadable reports whether like metadata (count, is_liked) for a
// Post may be disclosed to a viewer. Mirrors the canonical Post
// visibility authority used by Post detail / feed / profile: visible iff
// the Post exists, is not deleted, is not hidden, and no block exists
// between the viewer and the author. viewerID may be uuid.Nil (anonymous
// viewers are never in a block relationship). Used to gate GET /likes/stats.
func (s *Service) IsPostLikeReadable(ctx context.Context, tx db.Tx, postID, viewerID uuid.UUID) (bool, error) {
	post, err := s.postRepo.GetByID(ctx, tx, postID)
	if err != nil {
		if errors.Is(err, entity.ErrPostNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("get post failed: %w", err)
	}

	if post.Status == entity.StatusDeleted || post.IsHidden {
		return false, nil
	}

	if viewerID == uuid.Nil || viewerID == post.AuthorID {
		return true, nil
	}

	if s.blockChecker != nil {
		blocked, err := s.blockChecker.ExistsBlock(ctx, tx, viewerID, post.AuthorID)
		if err != nil {
			return false, fmt.Errorf("failed to check block status: %w", err)
		}
		if blocked {
			return false, nil
		}
	}

	return true, nil
}
