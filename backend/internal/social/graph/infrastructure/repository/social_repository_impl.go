package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/graph"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
)

// SocialRepositoryImpl handles social graph persistence using pgx-based DB layer.
type SocialRepositoryImpl struct{}

// generatePairKey creates a deterministic key for a pair of UUIDs.
// The key is always the same regardless of UUID order (A:B == B:A).
// This ensures that advisory locks are consistent for bidirectional relationships.
func generatePairKey(a, b uuid.UUID) string {
	aStr := a.String()
	bStr := b.String()

	// Sort to ensure consistent key regardless of order
	if aStr < bStr {
		return aStr + ":" + bStr
	}
	return bStr + ":" + aStr
}

// NewSocialRepository creates a new SocialRepository.
func NewSocialRepository() social.SocialRepository {
	return &SocialRepositoryImpl{}
}

// canonicalPair returns the two user IDs in deterministic order (lexicographic
// string sort), matching generatePairKey, so snapshot rows (user_a/user_b) and
// advisory locks agree on the canonical pair orientation.
func canonicalPair(a, b uuid.UUID) (uuid.UUID, uuid.UUID) {
	if a.String() < b.String() {
		return a, b
	}
	return b, a
}

// AcquireFollowLock acquires an advisory lock for the relationship between two users.
// Uses pg_advisory_xact_lock which is automatically released at transaction end.
// The lock is bidirectional - AcquireFollowLock(A,B) and AcquireFollowLock(B,A) acquire the same lock.
// This prevents race conditions between follow and block operations.
func (r *SocialRepositoryImpl) AcquireFollowLock(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	// Generate consistent key for the pair
	key := generatePairKey(userA, userB)

	// Acquire advisory lock at transaction level
	// Lock is automatically released when transaction commits/rolls back
	_, err := dbTx.Exec(ctx, `
		SELECT pg_advisory_xact_lock(hashtext($1))
	`, key)

	if err != nil {
		return fmt.Errorf("acquire follow lock failed: %w", err)
	}

	return nil
}

// InsertFollow creates a new follow relationship.
// Uses ON CONFLICT DO NOTHING for idempotent behavior.
func (r *SocialRepositoryImpl) InsertFollow(
	ctx context.Context,
	tx interface{},
	followerID, followingID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		INSERT INTO user_follows (follower_id, following_id)
		VALUES ($1, $2)
		ON CONFLICT (follower_id, following_id) DO NOTHING
	`, followerID, followingID)

	if err != nil {
		return fmt.Errorf("insert follow failed: %w", err)
	}

	return nil
}

// DeleteFollow removes a follow relationship.
func (r *SocialRepositoryImpl) DeleteFollow(
	ctx context.Context,
	tx interface{},
	followerID, followingID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		DELETE FROM user_follows
		WHERE follower_id = $1 AND following_id = $2
	`, followerID, followingID)

	if err != nil {
		return fmt.Errorf("delete follow failed: %w", err)
	}

	return nil
}

// DeleteFollowBothDirections removes follow relationships in both directions.
// Used when block is created to clean up follows atomically.
func (r *SocialRepositoryImpl) DeleteFollowBothDirections(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		DELETE FROM user_follows
		WHERE (follower_id = $1 AND following_id = $2)
		   OR (follower_id = $2 AND following_id = $1)
	`, userA, userB)

	if err != nil {
		return fmt.Errorf("delete follow both directions failed: %w", err)
	}

	return nil
}

// CaptureFollowSnapshot stores the current follow edges between userA and
// userB (both directions) into block_follow_snapshots, preserving the
// original follow timestamps. First-write-wins via ON CONFLICT DO NOTHING:
// captures from repeated or opposite-direction blocks within one block
// episode never overwrite the pre-block truth.
func (r *SocialRepositoryImpl) CaptureFollowSnapshot(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	lo, hi := canonicalPair(userA, userB)

	_, err := dbTx.Exec(ctx, `
		INSERT INTO block_follow_snapshots (user_a, user_b, follower_id, following_id, followed_at)
		SELECT $1, $2, follower_id, following_id, created_at
		FROM user_follows
		WHERE (follower_id = $3 AND following_id = $4)
		   OR (follower_id = $4 AND following_id = $3)
		ON CONFLICT DO NOTHING
	`, lo, hi, userA, userB)

	if err != nil {
		return fmt.Errorf("capture follow snapshot failed: %w", err)
	}

	return nil
}

// CancelFollowSnapshotDirection drops the snapshot row for a single
// follower -> following direction. Used by Unfollow during an active block
// so Unblock does not resurrect an explicitly cancelled relationship.
// No-op when no snapshot row exists; never touches the opposite direction.
func (r *SocialRepositoryImpl) CancelFollowSnapshotDirection(
	ctx context.Context,
	tx interface{},
	followerID, followingID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	lo, hi := canonicalPair(followerID, followingID)

	_, err := dbTx.Exec(ctx, `
		DELETE FROM block_follow_snapshots
		WHERE user_a = $1 AND user_b = $2
		  AND follower_id = $3 AND following_id = $4
	`, lo, hi, followerID, followingID)

	if err != nil {
		return fmt.Errorf("cancel follow snapshot direction failed: %w", err)
	}

	return nil
}

// RestoreAndClearFollowSnapshots re-inserts the surviving snapshot edges for
// the pair into user_follows (preserving original timestamps, idempotent via
// ON CONFLICT DO NOTHING) and deletes the pair's snapshot rows. Both steps
// run in the caller's transaction: if the restore fails, the snapshots are
// kept and the whole transaction rolls back — no partial state.
func (r *SocialRepositoryImpl) RestoreAndClearFollowSnapshots(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	lo, hi := canonicalPair(userA, userB)

	_, err := dbTx.Exec(ctx, `
		INSERT INTO user_follows (follower_id, following_id, created_at)
		SELECT follower_id, following_id, followed_at
		FROM block_follow_snapshots
		WHERE user_a = $1 AND user_b = $2
		ON CONFLICT (follower_id, following_id) DO NOTHING
	`, lo, hi)

	if err != nil {
		return fmt.Errorf("restore follow snapshots failed: %w", err)
	}

	_, err = dbTx.Exec(ctx, `
		DELETE FROM block_follow_snapshots
		WHERE user_a = $1 AND user_b = $2
	`, lo, hi)

	if err != nil {
		return fmt.Errorf("clear follow snapshots failed: %w", err)
	}

	return nil
}

// ExistsFollow checks if a follow relationship exists.
func (r *SocialRepositoryImpl) ExistsFollow(
	ctx context.Context,
	tx interface{},
	followerID, followingID uuid.UUID,
) (bool, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return false, fmt.Errorf("invalid transaction type")
	}

	var exists bool
	err := dbTx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_follows
			WHERE follower_id = $1 AND following_id = $2
		)
	`, followerID, followingID).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("check follow exists failed: %w", err)
	}

	return exists, nil
}

// ListFollowers retrieves follow edges into the given user (followers).
//
// Page order is (created_at DESC, follower_id DESC): newest relationships
// first with a stable tie-breaker so rows sharing a timestamp are never
// skipped or duplicated across pages. The cursor predicate uses row-value
// comparison to continue strictly after the cursor position. Fetches
// limit+1 rows so the caller can detect a further page without counting the
// whole dataset.
func (r *SocialRepositoryImpl) ListFollowers(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
	limit int,
	cursor *social.FollowCursor,
) ([]social.FollowEdge, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	query := `
		SELECT follower_id, created_at
		FROM user_follows
		WHERE following_id = $1
	`
	args := []interface{}{userID}

	if cursor != nil {
		query += ` AND (created_at, follower_id) < ($2, $3)`
		args = append(args, cursor.CreatedAt, cursor.UserID)
	}
	query += ` ORDER BY created_at DESC, follower_id DESC`
	argIdx := len(args) + 1
	query += fmt.Sprintf(` LIMIT $%d`, argIdx)
	args = append(args, limit+1)

	rows, err := dbTx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list followers failed: %w", err)
	}
	defer rows.Close()

	var followers []social.FollowEdge
	for rows.Next() {
		var edge social.FollowEdge
		if err := rows.Scan(&edge.UserID, &edge.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan follower failed: %w", err)
		}
		followers = append(followers, edge)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("list followers scan failed: %w", rows.Err())
	}

	return followers, nil
}

// ListFollowing retrieves follow edges from the given user (following).
// Same page order, row-value cursor, and limit+1 semantics as ListFollowers,
// with following_id as the tie-breaker column.
func (r *SocialRepositoryImpl) ListFollowing(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
	limit int,
	cursor *social.FollowCursor,
) ([]social.FollowEdge, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	query := `
		SELECT following_id, created_at
		FROM user_follows
		WHERE follower_id = $1
	`
	args := []interface{}{userID}

	if cursor != nil {
		query += ` AND (created_at, following_id) < ($2, $3)`
		args = append(args, cursor.CreatedAt, cursor.UserID)
	}
	query += ` ORDER BY created_at DESC, following_id DESC`
	argIdx := len(args) + 1
	query += fmt.Sprintf(` LIMIT $%d`, argIdx)
	args = append(args, limit+1)

	rows, err := dbTx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list following failed: %w", err)
	}
	defer rows.Close()

	var following []social.FollowEdge
	for rows.Next() {
		var edge social.FollowEdge
		if err := rows.Scan(&edge.UserID, &edge.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan following failed: %w", err)
		}
		following = append(following, edge)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("list following scan failed: %w", rows.Err())
	}

	return following, nil
}

// InsertBlock creates a new block relationship.
// Uses ON CONFLICT DO NOTHING for idempotent behavior.
func (r *SocialRepositoryImpl) InsertBlock(
	ctx context.Context,
	tx interface{},
	blockerID, blockedID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id)
		VALUES ($1, $2)
		ON CONFLICT (blocker_id, blocked_id) DO NOTHING
	`, blockerID, blockedID)

	if err != nil {
		return fmt.Errorf("insert block failed: %w", err)
	}

	return nil
}

// DeleteBlock removes a block relationship.
func (r *SocialRepositoryImpl) DeleteBlock(
	ctx context.Context,
	tx interface{},
	blockerID, blockedID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		DELETE FROM user_blocks
		WHERE blocker_id = $1 AND blocked_id = $2
	`, blockerID, blockedID)

	if err != nil {
		return fmt.Errorf("delete block failed: %w", err)
	}

	return nil
}

// ExistsBlock checks if a block relationship exists in either direction.
// Returns true if userA blocked userB OR userB blocked userA.
func (r *SocialRepositoryImpl) ExistsBlock(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) (bool, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return false, fmt.Errorf("invalid transaction type")
	}

	var exists bool
	err := dbTx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_blocks
			WHERE (blocker_id = $1 AND blocked_id = $2)
			   OR (blocker_id = $2 AND blocked_id = $1)
		)
	`, userA, userB).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("check block exists failed: %w", err)
	}

	return exists, nil
}

// EnsureBlockEpisode records the start of the current bilateral block
// episode for the canonical pair. First-writer-wins via ON CONFLICT DO
// NOTHING: a second directional block (or an idempotent re-block) never
// overwrites the original start. started_at uses clock_timestamp() —
// statement execution time, after the caller has acquired the pair
// advisory lock — never transaction-start now().
func (r *SocialRepositoryImpl) EnsureBlockEpisode(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	lo, hi := canonicalPair(userA, userB)

	_, err := dbTx.Exec(ctx, `
		INSERT INTO block_episodes (user_a, user_b, started_at)
		VALUES ($1, $2, clock_timestamp())
		ON CONFLICT DO NOTHING
	`, lo, hi)

	if err != nil {
		return fmt.Errorf("ensure block episode failed: %w", err)
	}

	return nil
}

// DeleteBlockEpisode clears the episode row for the canonical pair. Call
// only when the final active direction has been removed.
func (r *SocialRepositoryImpl) DeleteBlockEpisode(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	lo, hi := canonicalPair(userA, userB)

	_, err := dbTx.Exec(ctx, `
		DELETE FROM block_episodes
		WHERE user_a = $1 AND user_b = $2
	`, lo, hi)

	if err != nil {
		return fmt.Errorf("delete block episode failed: %w", err)
	}

	return nil
}

// GetBlockEpisode returns the start of the currently-active bilateral block
// episode: the episode row for the canonical pair. No row means no active
// episode. A row with NULL started_at is a legacy/unverified episode whose
// true start cannot be proven — callers must treat it as unverifiable and
// deny any timestamp-based exception.
func (r *SocialRepositoryImpl) GetBlockEpisode(
	ctx context.Context,
	tx interface{},
	userA, userB uuid.UUID,
) (*time.Time, bool, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, false, fmt.Errorf("invalid transaction type")
	}

	lo, hi := canonicalPair(userA, userB)

	var startedAt *time.Time
	err := dbTx.QueryRow(ctx, `
		SELECT started_at FROM block_episodes
		WHERE user_a = $1 AND user_b = $2
	`, lo, hi).Scan(&startedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read block episode failed: %w", err)
	}

	return startedAt, true, nil
}

// scanUUIDRow scans a single uuid.UUID from a row.
func (r *SocialRepositoryImpl) scanUUIDRow(rows pgx.Rows) (uuid.UUID, error) {
	var id uuid.UUID
	err := rows.Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("scan uuid failed: %w", err)
	}
	return id, nil
}

// InsertMute creates a new mute relationship.
// Uses ON CONFLICT DO NOTHING for idempotent behavior.
func (r *SocialRepositoryImpl) InsertMute(
	ctx context.Context,
	tx interface{},
	muterID, mutedID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		INSERT INTO user_mutes (muter_id, muted_id)
		VALUES ($1, $2)
		ON CONFLICT (muter_id, muted_id) DO NOTHING
	`, muterID, mutedID)

	if err != nil {
		return fmt.Errorf("insert mute failed: %w", err)
	}

	return nil
}

// DeleteMute removes a mute relationship.
func (r *SocialRepositoryImpl) DeleteMute(
	ctx context.Context,
	tx interface{},
	muterID, mutedID uuid.UUID,
) error {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return fmt.Errorf("invalid transaction type")
	}

	_, err := dbTx.Exec(ctx, `
		DELETE FROM user_mutes
		WHERE muter_id = $1 AND muted_id = $2
	`, muterID, mutedID)

	if err != nil {
		return fmt.Errorf("delete mute failed: %w", err)
	}

	return nil
}

// ExistsMute checks if a mute relationship exists.
func (r *SocialRepositoryImpl) ExistsMute(
	ctx context.Context,
	tx interface{},
	muterID, mutedID uuid.UUID,
) (bool, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return false, fmt.Errorf("invalid transaction type")
	}

	var exists bool
	err := dbTx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_mutes
			WHERE muter_id = $1 AND muted_id = $2
		)
	`, muterID, mutedID).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("check mute exists failed: %w", err)
	}

	return exists, nil
}

// ListMuted retrieves user IDs that the given user has muted.
// Ordered by created_at DESC (newest first).
// If cursor is provided, paginates from that timestamp.
func (r *SocialRepositoryImpl) ListMuted(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
	limit int,
	cursor *time.Time,
) ([]uuid.UUID, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	query := `
		SELECT muted_id
		FROM user_mutes
		WHERE muter_id = $1
	`
	args := []interface{}{userID}

	if cursor != nil {
		query += ` AND created_at < $2`
		args = append(args, *cursor)
		query += ` ORDER BY created_at DESC`
		argIdx := len(args) + 1
		query += fmt.Sprintf(` LIMIT $%d`, argIdx)
	} else {
		argIdx := len(args) + 1
		query += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, argIdx)
	}
	args = append(args, limit)

	rows, err := dbTx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list muted failed: %w", err)
	}
	defer rows.Close()

	var muted []uuid.UUID
	for rows.Next() {
		var mutedID uuid.UUID
		if err := rows.Scan(&mutedID); err != nil {
			return nil, fmt.Errorf("scan muted failed: %w", err)
		}
		muted = append(muted, mutedID)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("list muted scan failed: %w", rows.Err())
	}

	return muted, nil
}

// ListBlocked retrieves user IDs that the given user has blocked.
// Ordered by created_at DESC (newest first).
// If cursor is provided, paginates from that timestamp.
func (r *SocialRepositoryImpl) ListBlocked(
	ctx context.Context,
	tx interface{},
	userID uuid.UUID,
	limit int,
	cursor *time.Time,
) ([]uuid.UUID, error) {
	dbTx, ok := tx.(db.Tx)
	if !ok {
		return nil, fmt.Errorf("invalid transaction type")
	}

	query := `
		SELECT blocked_id
		FROM user_blocks
		WHERE blocker_id = $1
	`
	args := []interface{}{userID}

	if cursor != nil {
		query += ` AND created_at < $2`
		args = append(args, *cursor)
		query += ` ORDER BY created_at DESC`
		argIdx := len(args) + 1
		query += fmt.Sprintf(` LIMIT $%d`, argIdx)
	} else {
		argIdx := len(args) + 1
		query += fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d`, argIdx)
	}
	args = append(args, limit)

	rows, err := dbTx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list blocked failed: %w", err)
	}
	defer rows.Close()

	var blocked []uuid.UUID
	for rows.Next() {
		var blockedID uuid.UUID
		if err := rows.Scan(&blockedID); err != nil {
			return nil, fmt.Errorf("scan blocked failed: %w", err)
		}
		blocked = append(blocked, blockedID)
	}

	if rows.Err() != nil {
		return nil, fmt.Errorf("list blocked scan failed: %w", rows.Err())
	}

	return blocked, nil
}
