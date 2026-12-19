package application

import (
	"context"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/social/graph"
	infraRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
)

// Sentinel errors for Follow business-rule denials. Handlers classify
// failures with errors.Is instead of comparing err.Error() to string
// literals, so wrapping with %w keeps the classification stable.
var (
	// ErrFollowBlocked is returned when a block exists in either direction
	// between follower and target, preventing the follow.
	ErrFollowBlocked = errors.New("cannot follow: block exists between users")

	// ErrFollowTargetNotFound is returned when the follow INSERT is rejected
	// by the user_follows → users foreign key: the target (or, in a rare
	// mid-request hard-delete race, the authenticated actor) does not exist
	// as a users row. The database FK remains the integrity defense; this
	// mapping only translates the violation into a typed domain error so
	// delivery can answer 404 instead of 500.
	ErrFollowTargetNotFound = errors.New("follow target user not found")
)

// SocialService handles social graph operations.
//
// STRICT BOUNDARY RULES:
// - NO direct financial mutations
// - NO ledger modifications
// - NO trade/offer/withdraw mutations
// - Emits outbox events for notification delivery
// - Only manages follow and block relationships
// - Block overrides follow (atomic cleanup)
type SocialService struct {
	db         Transactor
	repo       social.SocialRepository
	outboxRepo OutboxInserter
}

// OutboxInserter defines the interface for inserting outbox events.
type OutboxInserter interface {
	Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error
}

// Transactor represents the ability to execute functions within transactions.
type Transactor interface {
	WithTx(ctx context.Context, fn func(tx db.Tx) error) error
}

// NewSocialService creates a new SocialService.
func NewSocialService(
	db Transactor,
	repo social.SocialRepository,
	outboxRepo OutboxInserter,
) *SocialService {
	return &SocialService{
		db:         db,
		repo:       repo,
		outboxRepo: outboxRepo,
	}
}

// Follow creates a follow relationship.
//
// Transaction flow:
// 1. BEGIN
// 2. Acquire advisory lock on relationship (A,B)
// 3. Check block A->B OR B->A (normal SELECT)
// 4. Insert follow
// 5. Insert outbox event for notification
// 6. COMMIT (advisory lock auto-released)
//
// Business rules:
// - Cannot follow if blocked in either direction
// - Duplicate follow is safe (no error)
// - Self-follow is prevented by CHECK constraint
// - Uses advisory locks to prevent race conditions between block and follow
func (s *SocialService) Follow(
	ctx context.Context,
	followerID, followingID uuid.UUID,
) error {
	if followerID == followingID {
		return fmt.Errorf("cannot follow self")
	}

	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Step 1: Acquire advisory lock on the relationship
		// This prevents concurrent follow/block operations between the same users
		if err := s.repo.AcquireFollowLock(ctx, tx, followerID, followingID); err != nil {
			return fmt.Errorf("failed to acquire follow lock: %w", err)
		}

		// Step 2: Check for existing block (either direction)
		// Safe now because we hold the advisory lock
		blocked, err := s.repo.ExistsBlock(ctx, tx, followerID, followingID)
		if err != nil {
			return fmt.Errorf("failed to check block: %w", err)
		}
		if blocked {
			return ErrFollowBlocked
		}

		// Step 3: Insert follow (idempotent due to ON CONFLICT)
		if err := s.repo.InsertFollow(ctx, tx, followerID, followingID); err != nil {
			// FK violation (SQLSTATE 23503) on user_follows means one of the
			// referenced users rows is missing. The actor is guaranteed by
			// UserLookupMiddleware, so in practice this is the target user.
			// The whole transaction rolls back: no follow row, no outbox event.
			if db.IsForeignKeyViolation(err) {
				return fmt.Errorf("insert follow rejected: %w", ErrFollowTargetNotFound)
			}
			return fmt.Errorf("failed to insert follow: %w", err)
		}

		// Step 4: Insert outbox event for notification delivery
		// EventType: events.EventUserFollowed
		// AggregateType: "user"
		// AggregateID: followingID (the user being followed)
		payload := map[string]any{
			"actor_id":     followerID,
			"recipient_id": followingID,
		}
		// Idempotency key format: user.followed.{recipientID}.{actorID}
		idempotencyKey := fmt.Sprintf("user.followed.%s.%s", followingID, followerID)
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventUserFollowed, uuid.Nil, payload, idempotencyKey)); err != nil {
			return fmt.Errorf("insert outbox event failed: %w", err)
		}

		return nil
	})
}

// Unfollow removes a follow relationship.
//
// Transaction flow:
//  1. BEGIN
//  2. Acquire advisory lock on the relationship (A,B)
//  3. Cancel the snapshot row for follower -> following (no-op outside a block
//     episode), so a later Unblock does not resurrect an explicitly
//     cancelled relationship
//  4. Delete follow
//  5. Insert outbox event for notification
//  6. COMMIT
//
// Business rules:
// - Idempotent (no error if follow doesn't exist)
// - Valid during an active block: cancels restoration for this direction only
// - Emits event for notification delivery
func (s *SocialService) Unfollow(
	ctx context.Context,
	followerID, followingID uuid.UUID,
) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Step 1: Acquire advisory lock on the relationship.
		// Serializes with Block/Unblock snapshot capture, cancel, and restore.
		if err := s.repo.AcquireFollowLock(ctx, tx, followerID, followingID); err != nil {
			return fmt.Errorf("failed to acquire follow lock: %w", err)
		}

		// Step 2: Cancel the snapshot direction. No-op when no block episode
		// is active; never touches the opposite direction.
		if err := s.repo.CancelFollowSnapshotDirection(ctx, tx, followerID, followingID); err != nil {
			return fmt.Errorf("failed to cancel follow snapshot: %w", err)
		}

		if err := s.repo.DeleteFollow(ctx, tx, followerID, followingID); err != nil {
			return fmt.Errorf("failed to delete follow: %w", err)
		}

		// Insert outbox event for notification delivery
		// EventType: events.EventUserUnfollowed
		// AggregateType: "user"
		// AggregateID: followingID (the user being unfollowed)
		payload := map[string]any{
			"actor_id":     followerID,
			"recipient_id": followingID,
		}
		// Idempotency key format: user.unfollowed.{recipientID}.{actorID}
		idempotencyKey := fmt.Sprintf("user.unfollowed.%s.%s", followingID, followerID)
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventUserUnfollowed, uuid.Nil, payload, idempotencyKey)); err != nil {
			return fmt.Errorf("insert outbox event failed: %w", err)
		}

		return nil
	})
}

// Block creates a block relationship and removes existing follows.
//
// Transaction flow:
// 1. BEGIN
// 2. Acquire advisory lock on the relationship (A,B)
// 3. Capture the pre-block follow snapshot (both directions, first-write-wins)
// 4. Insert block
// 5. Delete follow A->B (if exists)
// 6. Delete follow B->A (if exists)
// 7. Insert outbox event for notification
// 8. COMMIT
//
// Business rules:
// - Block overrides follow (both directions cleaned up atomically)
// - Snapshot capture precedes follow deletion: the pre-block truth is kept
// - Duplicate block is safe (no error)
// - Self-block is prevented by CHECK constraint
// - Emits event for notification delivery
func (s *SocialService) Block(
	ctx context.Context,
	blockerID, blockedID uuid.UUID,
) error {
	if blockerID == blockedID {
		return fmt.Errorf("cannot block self")
	}

	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Step 1: Acquire advisory lock on the relationship.
		// Serializes with Follow (check-then-insert), Unfollow (snapshot
		// cancel), and Unblock (bilateral gate + restore).
		if err := s.repo.AcquireFollowLock(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to acquire follow lock: %w", err)
		}

		// Step 2: Snapshot the follows that exist right now, before deletion.
		// First-write-wins: repeated or opposite-direction blocks within one
		// episode never overwrite the original rows.
		if err := s.repo.CaptureFollowSnapshot(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to capture follow snapshot: %w", err)
		}

		// Insert block (idempotent due to ON CONFLICT)
		if err := s.repo.InsertBlock(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to insert block: %w", err)
		}

		// Record the bilateral episode start. First-writer-wins: a second
		// directional block within the same episode keeps the original
		// start. The timestamp is generated post-lock by the database.
		if err := s.repo.EnsureBlockEpisode(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to ensure block episode: %w", err)
		}

		// Remove follow relationships in both directions
		if err := s.repo.DeleteFollowBothDirections(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to delete follows: %w", err)
		}

		// Insert outbox event for notification delivery
		// EventType: events.EventUserBlocked
		// AggregateType: "user"
		// AggregateID: blockedID (the user being blocked)
		payload := map[string]any{
			"actor_id":     blockerID,
			"recipient_id": blockedID,
		}
		// Idempotency key format: user.blocked.{recipientID}.{actorID}
		idempotencyKey := fmt.Sprintf("user.blocked.%s.%s", blockedID, blockerID)
		if err := s.outboxRepo.Append(ctx, tx, outboxpkg.NewEnvelopeWithKey(events.EventUserBlocked, uuid.Nil, payload, idempotencyKey)); err != nil {
			return fmt.Errorf("insert outbox event failed: %w", err)
		}

		return nil
	})
}

// Unblock removes a block relationship and restores the follows that existed
// before the block episode (minus directions explicitly cancelled by Unfollow
// during the block).
//
// Transaction flow:
// 1. BEGIN
// 2. Acquire advisory lock on the relationship (A,B)
// 3. Delete block for the requested direction
// 4. Check for a remaining block in either direction
// 5. If a block remains, keep the snapshots and stop (no restore)
// 6. If no block remains, restore surviving snapshots and clear them
// 7. COMMIT
//
// Business rules:
// - Idempotent (no error if block doesn't exist)
// - Restores exactly the pre-block follows that were not cancelled
// - No user.followed events on restore; unblock stays silent
func (s *SocialService) Unblock(
	ctx context.Context,
	blockerID, blockedID uuid.UUID,
) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		// Step 1: Acquire advisory lock on the relationship.
		// Serializes with Block (capture), Unfollow (cancel), and an
		// opposite-direction Block racing this Unblock.
		if err := s.repo.AcquireFollowLock(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to acquire follow lock: %w", err)
		}

		if err := s.repo.DeleteBlock(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to delete block: %w", err)
		}

		// If a block is still active in either direction, the episode is not
		// over: keep the snapshots (minus cancelled directions) and restore
		// nothing.
		stillBlocked, err := s.repo.ExistsBlock(ctx, tx, blockerID, blockedID)
		if err != nil {
			return fmt.Errorf("failed to check remaining block: %w", err)
		}
		if stillBlocked {
			return nil
		}

		// No block remains: restore surviving snapshots (original timestamps,
		// idempotent) and clear the pair's snapshot rows atomically.
		// No outbox: unblock is silent and restoration emits no user.followed.
		if err := s.repo.RestoreAndClearFollowSnapshots(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to restore follow snapshots: %w", err)
		}
		// The bilateral episode is over: clear its temporal authority so a
		// later Block starts a new episode. A remaining directional block
		// keeps the episode (and its original start) intact.
		if err := s.repo.DeleteBlockEpisode(ctx, tx, blockerID, blockedID); err != nil {
			return fmt.Errorf("failed to delete block episode: %w", err)
		}
		return nil
	})
}

// IsFollowing checks if user A follows user B.
func (s *SocialService) IsFollowing(
	ctx context.Context,
	followerID, followingID uuid.UUID,
) (bool, error) {
	var following bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		following, err = s.repo.ExistsFollow(ctx, tx, followerID, followingID)
		return err
	})

	if err != nil {
		return false, err
	}
	return following, nil
}

// IsBlocked checks if a block exists between two users (either direction).
func (s *SocialService) IsBlocked(
	ctx context.Context,
	userA, userB uuid.UUID,
) (bool, error) {
	var blocked bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		blocked, err = s.repo.ExistsBlock(ctx, tx, userA, userB)
		return err
	})

	if err != nil {
		return false, err
	}
	return blocked, nil
}

// ListFollowers retrieves follow edges into the given user (followers),
// ordered (created_at DESC, follower_id DESC) newest first. The repository
// fetches up to limit+1 edges so the delivery layer can detect a further
// page. Use cursor to continue strictly after a previously delivered edge.
func (s *SocialService) ListFollowers(
	ctx context.Context,
	userID uuid.UUID,
	limit int,
	cursor *social.FollowCursor,
) ([]social.FollowEdge, error) {
	var followers []social.FollowEdge
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		followers, err = s.repo.ListFollowers(ctx, tx, userID, limit, cursor)
		return err
	})

	if err != nil {
		return nil, err
	}
	return followers, nil
}

// ListFollowing retrieves follow edges from the given user (following).
// Same ordering, cursor, and limit+1 semantics as ListFollowers.
func (s *SocialService) ListFollowing(
	ctx context.Context,
	userID uuid.UUID,
	limit int,
	cursor *social.FollowCursor,
) ([]social.FollowEdge, error) {
	var following []social.FollowEdge
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		following, err = s.repo.ListFollowing(ctx, tx, userID, limit, cursor)
		return err
	})

	if err != nil {
		return nil, err
	}
	return following, nil
}

// Mute creates a mute relationship.
//
// Business rules:
// - Mute hides content but does NOT prevent interactions
// - Duplicate mute is safe (no error)
// - Self-mute is prevented by CHECK constraint
func (s *SocialService) Mute(
	ctx context.Context,
	muterID, mutedID uuid.UUID,
) error {
	if muterID == mutedID {
		return fmt.Errorf("cannot mute self")
	}

	return s.db.WithTx(ctx, func(tx db.Tx) error {
		if err := s.repo.InsertMute(ctx, tx, muterID, mutedID); err != nil {
			return fmt.Errorf("failed to insert mute: %w", err)
		}
		return nil
	})
}

// Unmute removes a mute relationship.
//
// Business rules:
// - Simple delete operation
// - Idempotent (no error if mute doesn't exist)
func (s *SocialService) Unmute(
	ctx context.Context,
	muterID, mutedID uuid.UUID,
) error {
	return s.db.WithTx(ctx, func(tx db.Tx) error {
		if err := s.repo.DeleteMute(ctx, tx, muterID, mutedID); err != nil {
			return fmt.Errorf("failed to delete mute: %w", err)
		}
		return nil
	})
}

// IsMuted checks if user A has muted user B.
func (s *SocialService) IsMuted(
	ctx context.Context,
	muterID, mutedID uuid.UUID,
) (bool, error) {
	var muted bool
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		muted, err = s.repo.ExistsMute(ctx, tx, muterID, mutedID)
		return err
	})

	if err != nil {
		return false, err
	}
	return muted, nil
}

// ListMuted retrieves user IDs that the given user has muted.
// Returns muted users ordered by created_at DESC (newest first).
func (s *SocialService) ListMuted(
	ctx context.Context,
	userID uuid.UUID,
	limit int,
	cursor *time.Time,
) ([]uuid.UUID, error) {
	var muted []uuid.UUID
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		muted, err = s.repo.ListMuted(ctx, tx, userID, limit, cursor)
		return err
	})

	if err != nil {
		return nil, err
	}
	return muted, nil
}

// ListBlocked retrieves user IDs that the given user has blocked.
// Returns blocked users ordered by created_at DESC (newest first).
func (s *SocialService) ListBlocked(
	ctx context.Context,
	userID uuid.UUID,
	limit int,
	cursor *time.Time,
) ([]uuid.UUID, error) {
	var blocked []uuid.UUID
	err := s.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		blocked, err = s.repo.ListBlocked(ctx, tx, userID, limit, cursor)
		return err
	})

	if err != nil {
		return nil, err
	}
	return blocked, nil
}

// NewSocialServiceWithDefaults creates a SocialService with default repository.
// Convenience function for common usage pattern.
func NewSocialServiceWithDefaults(db Transactor, outboxRepo OutboxInserter) *SocialService {
	return NewSocialService(
		db,
		infraRepo.NewSocialRepository(),
		outboxRepo,
	)
}
