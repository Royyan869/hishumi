//go:build integration

package application_test

import (
	"context"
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

// TASK 4F-2B §8C: real-database concurrency proof for the pair-lock protocol.
// Each subtest runs two operations concurrently behind a start gate and then
// asserts the pair-lock serialization invariants (never mock call order):
//   - active block  =>  no actual follow between the pair
//   - no duplicate follows
//   - snapshots exist only while a block is active for the pair
//   - a committed Unfollow can never be resurrected by restoration

func bfConcSetup(t *testing.T) (context.Context, context.Context, *pgxpool.Pool, *application.SocialService) {
	t.Helper()
	// Setup phase uses a generous bound: testdb migrations (full schema
	// reset + 218 migrations + geography seed) can take minutes on slow
	// volumes. The operation ctx below is created AFTER setup so the race
	// and assertions always get their full budget.
	setupCtx, cancelSetup := context.WithTimeout(context.Background(), 15*time.Minute)
	t.Cleanup(cancelSetup)
	tdb, cleanup := testdb.SetupDB(t)
	svc := application.NewSocialServiceWithDefaults(db.NewFromPool(tdb.Pool()), &bfOutbox{})
	t.Cleanup(cleanup)
	opCtx, cancelOp := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancelOp)
	return setupCtx, opCtx, tdb.Pool(), svc
}

// bfRace runs fnA and fnB concurrently behind a shared start gate and
// returns their errors in order.
func bfRace(fnA, fnB func() error) (error, error) {
	start := make(chan struct{})
	errA := make(chan error, 1)
	errB := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); <-start; errA <- fnA() }()
	go func() { defer wg.Done(); <-start; errB <- fnB() }()
	close(start)
	wg.Wait()
	return <-errA, <-errB
}

func TestBlockFollowConcurrencyIntegration(t *testing.T) {
	t.Run("follow vs block converges to blocked without follow", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)

		errF, errB := bfRace(
			func() error { return svc.Follow(ctx, a, b) },
			func() error { return svc.Block(ctx, a, b) },
		)
		require.NoError(t, errB, "block must succeed")
		if errF != nil {
			assert.Contains(t, errF.Error(), "block exists")
		}
		assert.True(t, bfBlocked(t, ctx, svc, a, b))
		assert.False(t, bfFollowing(t, ctx, pool, a, b), "active block => no follow")
		assert.Equal(t, 0, bfPairFollowCount(t, ctx, pool, a, b), "no duplicates possible")
	})

	t.Run("unfollow vs block converges with survivor only", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)
		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Follow(ctx, b, a))

		errU, errB := bfRace(
			func() error { return svc.Unfollow(ctx, a, b) },
			func() error { return svc.Block(ctx, a, b) },
		)
		require.NoError(t, errU)
		require.NoError(t, errB)
		assert.True(t, bfBlocked(t, ctx, svc, a, b))
		// Both orders converge: unfollow-first means the capture never sees
		// A->B; block-first means unfollow cancels the captured A->B.
		// Block always deletes both live directions, so no follow survives
		// under the active block; the snapshot deterministically keeps B->A.
		assert.Equal(t, 0, bfPairFollowCount(t, ctx, pool, a, b))
		assert.Equal(t, [][2]string{{b.String(), a.String()}}, bfSnapshotRows(t, ctx, pool, a, b))
	})

	t.Run("follow vs unblock converges to exactly one follow", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)
		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b))

		errF, errU := bfRace(
			func() error { return svc.Follow(ctx, a, b) },
			func() error { return svc.Unblock(ctx, a, b) },
		)
		// Follow-while-blocked is denied; follow-after-unblock inserts the
		// same edge the restore inserts. Both orders converge.
		if errF != nil {
			assert.Contains(t, errF.Error(), "block exists")
		}
		require.NoError(t, errU)
		assert.False(t, bfBlocked(t, ctx, svc, a, b))
		assert.True(t, bfFollowing(t, ctx, pool, a, b))
		assert.Equal(t, 1, bfPairFollowCount(t, ctx, pool, a, b), "no duplicates")
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
	})

	t.Run("unfollow vs unblock never resurrects", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)
		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b))

		errU, errN := bfRace(
			func() error { return svc.Unfollow(ctx, a, b) },
			func() error { return svc.Unblock(ctx, a, b) },
		)
		require.NoError(t, errU)
		require.NoError(t, errN)
		assert.False(t, bfBlocked(t, ctx, svc, a, b))
		assert.False(t, bfFollowing(t, ctx, pool, a, b),
			"a committed unfollow must never be resurrected by restoration")
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
	})

	t.Run("unblock vs opposite block keeps a valid episode state", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)
		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b))

		errU, errB := bfRace(
			func() error { return svc.Unblock(ctx, a, b) },
			func() error { return svc.Block(ctx, b, a) },
		)
		require.NoError(t, errU)
		require.NoError(t, errB)
		if bfBlocked(t, ctx, svc, a, b) {
			assert.False(t, bfFollowing(t, ctx, pool, a, b), "active block => no follow")
			assert.NotEmpty(t, bfSnapshotRows(t, ctx, pool, a, b), "snapshots kept while blocked")
		} else {
			assert.True(t, bfFollowing(t, ctx, pool, a, b), "clean unblock restores")
			assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
		}
	})

	t.Run("unblock vs unblock is idempotent", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)
		require.NoError(t, svc.Follow(ctx, a, b))
		require.NoError(t, svc.Block(ctx, a, b))

		err1, err2 := bfRace(
			func() error { return svc.Unblock(ctx, a, b) },
			func() error { return svc.Unblock(ctx, a, b) },
		)
		require.NoError(t, err1)
		require.NoError(t, err2)
		assert.True(t, bfFollowing(t, ctx, pool, a, b))
		assert.Equal(t, 1, bfPairFollowCount(t, ctx, pool, a, b))
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
	})

	t.Run("repeated block is idempotent", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)
		require.NoError(t, svc.Follow(ctx, a, b))
		original := bfFollowCreatedAt(t, ctx, pool, a, b)

		err1, err2 := bfRace(
			func() error { return svc.Block(ctx, a, b) },
			func() error { return svc.Block(ctx, a, b) },
		)
		require.NoError(t, err1)
		require.NoError(t, err2)
		assert.True(t, bfBlocked(t, ctx, svc, a, b))
		assert.Equal(t, 0, bfPairFollowCount(t, ctx, pool, a, b))
		// Exactly one snapshot row, still the original edge.
		assert.Len(t, bfSnapshotRows(t, ctx, pool, a, b), 1)

		require.NoError(t, svc.Unblock(ctx, a, b))
		assert.Equal(t, original.Unix(), bfFollowCreatedAt(t, ctx, pool, a, b).Unix())
	})

	t.Run("replay is safe", func(t *testing.T) {
		setupCtx, ctx, pool, svc := bfConcSetup(t)
		a, b := uuid.New(), uuid.New()
		bfInsertUser(t, setupCtx, pool, a)
		bfInsertUser(t, setupCtx, pool, b)

		for i := 0; i < 3; i++ {
			require.NoError(t, svc.Follow(ctx, a, b))
			require.NoError(t, svc.Block(ctx, a, b))
			require.NoError(t, svc.Unblock(ctx, a, b))
		}
		assert.True(t, bfFollowing(t, ctx, pool, a, b))
		assert.Equal(t, 1, bfPairFollowCount(t, ctx, pool, a, b))
		assert.Empty(t, bfSnapshotRows(t, ctx, pool, a, b))
	})
}
