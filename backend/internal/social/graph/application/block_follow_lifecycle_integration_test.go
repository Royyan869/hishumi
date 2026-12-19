//go:build integration

package application_test

import (
	"context"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/graph/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TASK 4F-2B §8B: real-database proof for block-follow lifecycle convergence.
// Uses testdb (hishumi_test, never dev) with real SocialService + repository.

// bfOutbox records emitted outbox event types for silence assertions.
type bfOutbox struct {
	mu     sync.Mutex
	events []string
}

func (o *bfOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	eventType := env.EventType
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, eventType)
	return nil
}

func (o *bfOutbox) count(eventType string) int {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for _, e := range o.events {
		if e == eventType {
			n++
		}
	}
	return n
}

func bfSetup(t *testing.T) (*pgxpool.Pool, *application.SocialService, *bfOutbox, func()) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	outbox := &bfOutbox{}
	svc := application.NewSocialServiceWithDefaults(db.NewFromPool(tdb.Pool()), outbox)
	return tdb.Pool(), svc, outbox, cleanup
}

func bfInsertUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) {
	t.Helper()
	now := time.Now().UTC()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, deleted_at, created_at, updated_at, role)
		VALUES ($1,$2,$3,'active',NULL,$4,$4,'user')`,
		id, "fb-"+id.String(), id.String()+"@test.local", now)
	require.NoError(t, err)
}

func bfFollowing(t *testing.T, ctx context.Context, pool *pgxpool.Pool, follower, following uuid.UUID) bool {
	t.Helper()
	var exists bool
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM user_follows WHERE follower_id=$1 AND following_id=$2)`,
		follower, following).Scan(&exists))
	return exists
}

func bfPairFollowCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, a, b uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_follows WHERE (follower_id=$1 AND following_id=$2) OR (follower_id=$2 AND following_id=$1)`,
		a, b).Scan(&n))
	return n
}

func bfFollowCreatedAt(t *testing.T, ctx context.Context, pool *pgxpool.Pool, follower, following uuid.UUID) time.Time {
	t.Helper()
	var ts time.Time
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT created_at FROM user_follows WHERE follower_id=$1 AND following_id=$2`,
		follower, following).Scan(&ts))
	return ts
}

func bfSnapshotRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, a, b uuid.UUID) [][2]string {
	t.Helper()
	rows, err := pool.Query(ctx,
		`SELECT follower_id, following_id FROM block_follow_snapshots
		 WHERE (user_a=$1 AND user_b=$2) OR (user_a=$2 AND user_b=$1)`,
		a, b)
	require.NoError(t, err)
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var f, g uuid.UUID
		require.NoError(t, rows.Scan(&f, &g))
		out = append(out, [2]string{f.String(), g.String()})
	}
	require.NoError(t, rows.Err())
	return out
}

func bfBlocked(t *testing.T, ctx context.Context, svc *application.SocialService, a, b uuid.UUID) bool {
	t.Helper()
	blocked, err := svc.IsBlocked(ctx, a, b)
	require.NoError(t, err)
	return blocked
}

func TestBlockFollowLifecycleIntegration(t *testing.T) {
	ctx := context.Background()

	t.Run("one-way follow is restored with original timestamp", func(t *testing.T) {
		pool, svc, outbox, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Follow(ctx, a, b))
		original := bfFollowCreatedAt(t, ctx, pool, a, b)

		require.NoError(t, svc.Block(ctx, a, b))
		assert.False(t, bfFollowing(t, ctx, pool, a, b), "block must remove the follow")
		assert.False(t, bfBlocked(t, ctx, svc, a, b) == false, "block must be active")

		beforeFollowed := outbox.count("user.followed") // the setup Follow above emitted one
		require.NoError(t, svc.Unblock(ctx, a, b))
		assert.True(t, bfFollowing(t, ctx, pool, a, b), "unblock must restore the pre-block follow")
		assert.Equal(t, original.Unix(), bfFollowCreatedAt(t, ctx, pool, a, b).Unix(),
			"restored follow must keep the original timestamp")
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b), "snapshots must be cleared after restore")
		assert.Equal(t, beforeFollowed, outbox.count("user.followed"), "restore must not emit user.followed")
	})

	t.Run("mutual follows are both restored", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Follow(ctx, b, a))
		require.NoError(t, svc.Block(ctx, a, b))
		assert.Equal(t, 0, bfPairFollowCount(t, ctx, pool, a, b))

		require.NoError(t, svc.Unblock(ctx, a, b))
		assert.True(t, bfFollowing(t, ctx, pool, a, b))
		assert.True(t, bfFollowing(t, ctx, pool, b, a))
	})

	t.Run("unfollow during block cancels only that direction", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Follow(ctx, b, a))
		require.NoError(t, svc.Block(ctx, a, b))

		// Unfollow is valid during an active block and cancels restoration
		// for that direction only.
		require.NoError(t, svc.Unfollow(ctx, a, b))
		mid := bfSnapshotRows(t, ctx, pool, a, b)
		assert.Len(t, mid, 1, "only the opposite direction snapshot must survive")
		assert.Equal(t, [2]string{b.String(), a.String()}, mid[0])

		require.NoError(t, svc.Unblock(ctx, a, b))
		assert.False(t, bfFollowing(t, ctx, pool, a, b), "cancelled direction must not be restored")
		assert.True(t, bfFollowing(t, ctx, pool, b, a), "surviving direction must be restored")
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
	})

	t.Run("opposite-direction block gates restoration", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b)) // snapshot {A->B}
		require.NoError(t, svc.Block(ctx, b, a)) // captures nothing new

		require.NoError(t, svc.Unblock(ctx, a, b))
		assert.True(t, bfBlocked(t, ctx, svc, a, b), "opposite block still active")
		assert.False(t, bfFollowing(t, ctx, pool, a, b), "no restore while a block remains")
		assert.Len(t, bfSnapshotRows(t, ctx, pool, a, b), 1, "snapshot must be kept for the surviving episode")

		require.NoError(t, svc.Unblock(ctx, b, a))
		assert.False(t, bfBlocked(t, ctx, svc, a, b))
		assert.True(t, bfFollowing(t, ctx, pool, a, b), "last unblock restores the surviving snapshot")
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
	})

	t.Run("repeated block preserves the original snapshot timestamp", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Follow(ctx, a, b))
		original := bfFollowCreatedAt(t, ctx, pool, a, b)

		require.NoError(t, svc.Block(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b)) // repeat: must not overwrite
		require.NoError(t, svc.Block(ctx, b, a)) // opposite: must not overwrite
		require.NoError(t, svc.Unblock(ctx, a, b))
		require.NoError(t, svc.Unblock(ctx, b, a))

		assert.True(t, bfFollowing(t, ctx, pool, a, b))
		assert.Equal(t, original.Unix(), bfFollowCreatedAt(t, ctx, pool, a, b).Unix(),
			"repeated blocks must not overwrite the original snapshot")
	})

	t.Run("repeated unblock never duplicates", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b))
		require.NoError(t, svc.Unblock(ctx, a, b))
		require.NoError(t, svc.Unblock(ctx, a, b))
		require.NoError(t, svc.Unblock(ctx, b, a))
		assert.Equal(t, 1, bfPairFollowCount(t, ctx, pool, a, b))
	})

	t.Run("empty snapshot creates nothing", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Block(ctx, a, b))
		require.NoError(t, svc.Unblock(ctx, a, b))
		assert.Equal(t, 0, bfPairFollowCount(t, ctx, pool, a, b))
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
	})

	t.Run("unfollow without follow or snapshot is idempotent", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Unfollow(ctx, a, b))
		require.NoError(t, svc.Unfollow(ctx, a, b))
		assert.Equal(t, 0, bfPairFollowCount(t, ctx, pool, a, b))
	})

	t.Run("user hard-delete cleans snapshots via cascade", func(t *testing.T) {
		pool, svc, _, cleanup := bfSetup(t)
		defer cleanup()
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, ctx, pool, a)
		bfInsertUser(t, ctx, pool, b)

		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b))
		require.Len(t, bfSnapshotRows(t, ctx, pool, a, b), 1)

		_, err := pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, a)
		require.NoError(t, err)
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b), "snapshots must cascade with the user")
	})
}
