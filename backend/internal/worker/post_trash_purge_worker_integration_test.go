//go:build integration

package worker

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func seedPurgeUser(t *testing.T, ctx context.Context, tx db.Tx) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := tx.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, 'active', NOW(), NOW())
	`, userID, userID.String(), userID.String()+"@test.invalid")
	require.NoError(t, err)
	return userID
}

func seedPurgePost(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	authorID uuid.UUID,
	source entity.DeletionSource,
	deletedAt time.Time,
) uuid.UUID {
	t.Helper()
	postID := uuid.New()
	_, err := tx.Exec(ctx, `
		INSERT INTO posts (
			id, author_id, status, caption, is_hidden, visibility,
			created_at, updated_at, deleted_at, deletion_source
		)
		VALUES ($1, $2, 'deleted', $3, false, 'public', NOW(), NOW(), $4, $5)
	`, postID, authorID, "purge-test-"+postID.String(), deletedAt, string(source))
	require.NoError(t, err)
	return postID
}

func TestIntegration_PostTrashPurgeWorker_SweepsExpiredOnlyOnce(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	var ownerID uuid.UUID
	var expiredID, recentID, moderationID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		ownerID = seedPurgeUser(t, ctx, tx)
		expiredID = seedPurgePost(t, ctx, tx, ownerID, entity.DeletionSourceUser, time.Now().Add(-31*24*time.Hour))
		recentID = seedPurgePost(t, ctx, tx, ownerID, entity.DeletionSourceUser, time.Now().Add(-time.Hour))
		moderationID = seedPurgePost(t, ctx, tx, ownerID, entity.DeletionSourceModeration, time.Now().Add(-31*24*time.Hour))
		return nil
	}))

	w := NewPostTrashPurgeWorker(appDB, zap.NewNop(), DefaultPostTrashPurgeConfig())

	purged, err := w.SweepExpired(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, purged)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var expiredCount, recentCount, moderationCount int
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM posts WHERE id = $1`, expiredID).Scan(&expiredCount))
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM posts WHERE id = $1`, recentID).Scan(&recentCount))
		require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM posts WHERE id = $1`, moderationID).Scan(&moderationCount))
		require.Zero(t, expiredCount)
		require.Equal(t, 1, recentCount)
		require.Equal(t, 1, moderationCount)
		return nil
	}))

	// Idempotent: a second run has nothing left to purge.
	purged, err = w.SweepExpired(ctx)
	require.NoError(t, err)
	require.Zero(t, purged)
}
