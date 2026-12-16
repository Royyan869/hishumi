//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/graph/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// TASK 4F-5C section 8.1: bilateral Block episode persistence, proven against
// real Postgres with the real SocialService (pair lock held, Block/Unblock
// mutate user_blocks + block_episodes in one tx).
//
// What is proven here:
//   - A blocks B creates exactly one episode row with a DB-generated post-lock start.
//   - B blocks A while active keeps the SAME episode and start (no duplicate).
//   - A unblocks B while B->A is active: row AND start survive (T1-T3 core).
//   - Final unblock (no directions left) deletes the episode row.
//   - A later block after full unblock starts a NEW episode.
//   - Duplicate same-direction Block never duplicates the row.
//   - Pair order (A,B) vs (B,A) resolves to the same canonical row.

func epSetup(t *testing.T) (*pgxpool.Pool, *application.SocialService, func()) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	outbox := &bfOutbox{}
	svc := application.NewSocialServiceWithDefaults(db.NewFromPool(tdb.Pool()), outbox)
	return tdb.Pool(), svc, cleanup
}

func epUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := uuid.New()
	bfInsertUser(t, ctx, pool, id)
	return id
}

// epEpisodeRow reads the raw episode row for the canonical pair.
func epEpisodeRow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userA, userB uuid.UUID) (startedAt *time.Time, found bool) {
	t.Helper()
	lo, hi := userA, userB
	if lo.String() > hi.String() {
		lo, hi = hi, lo
	}
	var started *time.Time
	err := pool.QueryRow(ctx,
		`SELECT started_at FROM block_episodes WHERE user_a = $1 AND user_b = $2`,
		lo, hi).Scan(&started)
	if err != nil {
		require.Contains(t, err.Error(), "no rows in result set")
		return nil, false
	}
	return started, true
}

func epEpisodeCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userA, userB uuid.UUID) int {
	t.Helper()
	lo, hi := userA, userB
	if lo.String() > hi.String() {
		lo, hi = hi, lo
	}
	var n int
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM block_episodes WHERE user_a = $1 AND user_b = $2`,
		lo, hi).Scan(&n))
	return n
}

func TestBlockEpisode_FirstBlockCreatesEpisodeWithPostLockStart(t *testing.T) {
	pool, svc, cleanup := epSetup(t)
	defer cleanup()
	ctx := context.Background()
	a, b := epUser(t, ctx, pool), epUser(t, ctx, pool)

	before := time.Now().UTC()
	require.NoError(t, svc.Block(ctx, a, b))
	after := time.Now().UTC()

	startedAt, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found, "first block must create the episode row")
	require.NotNil(t, startedAt, "new episode must have a trustworthy start")
	require.False(t, startedAt.Before(before.Add(-5*time.Second)), "episode start must not predate the Block call")
	require.False(t, startedAt.After(after.Add(5*time.Second)), "episode start must not be in the future")
	require.Equal(t, 1, epEpisodeCount(t, ctx, pool, a, b))
}

func TestBlockEpisode_SecondDirectionKeepsOriginalStart(t *testing.T) {
	pool, svc, cleanup := epSetup(t)
	defer cleanup()
	ctx := context.Background()
	a, b := epUser(t, ctx, pool), epUser(t, ctx, pool)

	require.NoError(t, svc.Block(ctx, a, b))
	first, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found)
	require.NotNil(t, first)

	require.NoError(t, svc.Block(ctx, b, a))
	require.Equal(t, 1, epEpisodeCount(t, ctx, pool, a, b), "second direction must not create a second episode")
	second, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found)
	require.NotNil(t, second)
	require.True(t, second.Equal(*first), "second direction must preserve the original episode start")
}

func TestBlockEpisode_DirectionalUnblockPreservesStart(t *testing.T) {
	pool, svc, cleanup := epSetup(t)
	defer cleanup()
	ctx := context.Background()
	a, b := epUser(t, ctx, pool), epUser(t, ctx, pool)

	require.NoError(t, svc.Block(ctx, a, b))
	first, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found)
	require.NotNil(t, first)

	require.NoError(t, svc.Block(ctx, b, a))
	require.NoError(t, svc.Unblock(ctx, a, b))

	blocked, err := svc.IsBlocked(ctx, a, b)
	require.NoError(t, err)
	require.True(t, blocked, "B->A must keep the bilateral relationship active")

	require.Equal(t, 1, epEpisodeCount(t, ctx, pool, a, b), "episode row must survive directional unblock")
	kept, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found)
	require.NotNil(t, kept)
	require.True(t, kept.Equal(*first),
		"directional unblock must not move the episode start (this was the MIN(created_at) defect)")
}

func TestBlockEpisode_FinalUnblockClearsEpisode(t *testing.T) {
	pool, svc, cleanup := epSetup(t)
	defer cleanup()
	ctx := context.Background()
	a, b := epUser(t, ctx, pool), epUser(t, ctx, pool)

	require.NoError(t, svc.Block(ctx, a, b))
	require.NoError(t, svc.Block(ctx, b, a))
	require.NoError(t, svc.Unblock(ctx, a, b))
	require.Equal(t, 1, epEpisodeCount(t, ctx, pool, a, b))

	require.NoError(t, svc.Unblock(ctx, b, a))
	require.Equal(t, 0, epEpisodeCount(t, ctx, pool, a, b), "final unblock must delete the episode row")

	blocked, err := svc.IsBlocked(ctx, a, b)
	require.NoError(t, err)
	require.False(t, blocked)
}

func TestBlockEpisode_ReblockStartsNewEpisode(t *testing.T) {
	pool, svc, cleanup := epSetup(t)
	defer cleanup()
	ctx := context.Background()
	a, b := epUser(t, ctx, pool), epUser(t, ctx, pool)

	require.NoError(t, svc.Block(ctx, a, b))
	first, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found)
	require.NotNil(t, first)
	require.NoError(t, svc.Unblock(ctx, a, b))
	require.Equal(t, 0, epEpisodeCount(t, ctx, pool, a, b))

	require.NoError(t, svc.Block(ctx, b, a))
	second, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found, "re-block after full unblock must create a new episode")
	require.NotNil(t, second)
	require.False(t, second.Before(*first), "new episode must not predate the old one")
}

func TestBlockEpisode_DuplicateBlockIsIdempotent(t *testing.T) {
	pool, svc, cleanup := epSetup(t)
	defer cleanup()
	ctx := context.Background()
	a, b := epUser(t, ctx, pool), epUser(t, ctx, pool)

	require.NoError(t, svc.Block(ctx, a, b))
	first, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found)
	require.NotNil(t, first)

	// Idempotent re-block of the same direction.
	require.NoError(t, svc.Block(ctx, a, b))
	require.Equal(t, 1, epEpisodeCount(t, ctx, pool, a, b))
	again, found := epEpisodeRow(t, ctx, pool, a, b)
	require.True(t, found)
	require.True(t, again.Equal(*first), "idempotent re-block must not move the episode start")
}

func TestBlockEpisode_CanonicalPairOrdering(t *testing.T) {
	pool, svc, cleanup := epSetup(t)
	defer cleanup()
	ctx := context.Background()
	a, b := epUser(t, ctx, pool), epUser(t, ctx, pool)

	// Block in reverse lexicographic order first.
	first, second := a, b
	if first.String() < second.String() {
		first, second = second, first
	}
	require.NoError(t, svc.Block(ctx, first, second))

	// Same canonical row regardless of query order.
	startedAB, foundAB := epEpisodeRow(t, ctx, pool, a, b)
	startedBA, foundBA := epEpisodeRow(t, ctx, pool, b, a)
	require.True(t, foundAB)
	require.True(t, foundBA)
	require.NotNil(t, startedAB)
	require.True(t, startedAB.Equal(*startedBA))
	require.Equal(t, 1, epEpisodeCount(t, ctx, pool, a, b))
}
