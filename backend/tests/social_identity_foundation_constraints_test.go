//go:build integration

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/testdb"
)

func TestSocialIdentityFoundationConstraints(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	pool := tdb.Pool()

	var tableExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'mention_occurrences'
		)
	`).Scan(&tableExists))
	require.True(t, tableExists)

	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'posts' AND column_name = 'location_label'
		)
	`).Scan(&tableExists))
	require.True(t, tableExists)

	var redundantIndexExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'idx_post_tagged_users_order'
		)
	`).Scan(&redundantIndexExists))
	require.False(t, redundantIndexExists, "redundant (post_id, position) index must not exist")

	var uniqueIndexExists bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'public'
			  AND tablename = 'post_tagged_users'
			  AND indexdef LIKE '%UNIQUE%'
			  AND indexdef LIKE '%post_id%'
			  AND indexdef LIKE '%position%'
		)
	`).Scan(&uniqueIndexExists))
	require.True(t, uniqueIndexExists, "unique (post_id, position) constraint index must exist")

	authorID := uuid.New()
	userID := uuid.New()
	postID := uuid.New()
	commentID := uuid.New()
	now := time.Now().UTC()

	for _, id := range []uuid.UUID{authorID, userID} {
		_, err := pool.Exec(ctx, `
			INSERT INTO users (
				id, firebase_uid, email, email_verified_at,
				phone_verified, account_status, created_at, updated_at
			) VALUES ($1, $2, $3, $4, true, 'active', $4, $4)
		`, id, id.String(), id.String()+"@test.invalid", now)
		require.NoError(t, err)
	}

	_, err := pool.Exec(ctx, `
		INSERT INTO posts (id, author_id, status, caption, is_hidden, visibility, created_at, updated_at)
		VALUES ($1, $2, 'active', 'phase 1', false, 'public', $3, $3)
	`, postID, authorID, now)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO comments (id, author_id, body, target_id, target_type, created_at, updated_at)
		VALUES ($1, $2, 'phase 1', $3, 'post', $4, $4)
	`, commentID, authorID, postID, now)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO mention_occurrences (id, post_id, user_id, start_offset, end_offset, created_at)
		VALUES ($1, $2, $3, 6, 11, $4)
	`, uuid.New(), postID, userID, now)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO mention_occurrences (id, comment_id, user_id, start_offset, end_offset, created_at)
		VALUES ($1, $2, $3, 0, 5, $4)
	`, uuid.New(), commentID, userID, now)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO mention_occurrences (id, post_id, comment_id, user_id, start_offset, end_offset, created_at)
		VALUES ($1, $2, $3, $4, 0, 1, $5)
	`, uuid.New(), postID, commentID, userID, now)
	require.Error(t, err, "both parents must be rejected")

	_, err = pool.Exec(ctx, `
		INSERT INTO mention_occurrences (id, post_id, user_id, start_offset, end_offset, created_at)
		VALUES ($1, $2, $3, 5, 5, $4)
	`, uuid.New(), postID, userID, now)
	require.Error(t, err, "empty/invalid range must be rejected")

	_, err = pool.Exec(ctx, `
		INSERT INTO mention_occurrences (id, post_id, user_id, start_offset, end_offset, created_at)
		VALUES ($1, $2, $3, 6, 9, $4)
	`, uuid.New(), postID, userID, now)
	require.Error(t, err, "duplicate post/start_offset must be rejected")

	_, err = pool.Exec(ctx, `
		INSERT INTO post_tagged_users (post_id, user_id, position, created_at)
		VALUES ($1, $2, 0, $3)
	`, postID, userID, now)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO post_tagged_users (post_id, user_id, position, created_at)
		VALUES ($1, $2, 1, $3)
	`, postID, userID, now)
	require.Error(t, err, "same user tagged twice must be rejected")

	_, err = pool.Exec(ctx, `
		INSERT INTO post_tagged_users (post_id, user_id, position, created_at)
		VALUES ($1, $2, 0, $3)
	`, postID, authorID, now)
	require.Error(t, err, "duplicate position must be rejected")
}
