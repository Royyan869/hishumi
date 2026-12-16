//go:build integration

package http

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// TestPostMentionLifecycle_TrashRestoreHardDelete proves canonical Mention
// occurrences are preserved by Trash and Restore, then removed by the Post
// cascade on permanent delete. Tag People is asserted independently.
func TestPostMentionLifecycle_TrashRestoreHardDelete(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	mentionA := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	mentionB := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	taggedID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	// Create through the canonical Post create path with a repeated mention
	// and an independent Tag People relation.
	var postID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, createErr := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, uuid.NewString(), "@a @b @a",
			postentity.VisibilityPublic, nil, nil, nil, nil,
			[]postapp.MentionOccurrenceInput{
				{UserID: mentionA, StartOffset: 0, EndOffset: 2},
				{UserID: mentionB, StartOffset: 3, EndOffset: 5},
				{UserID: mentionA, StartOffset: 6, EndOffset: 8},
			},
			[]uuid.UUID{taggedID},
			nil,
		)
		if createErr != nil {
			return createErr
		}
		postID = post.ID
		return nil
	})
	require.NoError(t, err)

	before := listPostMentionRows(t, ctx, appDB, postID)
	require.Len(t, before, 3, "repeated occurrence must exist before Trash")
	require.Equal(t, 1, countPostTaggedRows(t, ctx, appDB, postID))

	// Trash: Post becomes deleted, occurrences stay byte-for-value identical.
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return handler.postService.DeletePost(ctx, tx, authorID, postID)
	})
	require.NoError(t, err)

	require.Equal(t, before, listPostMentionRows(t, ctx, appDB, postID),
		"Trash must not change or remove mention occurrences")
	require.Equal(t, 1, countPostTaggedRows(t, ctx, appDB, postID),
		"Trash must not change Tag People")
	var status string
	var deletedAt *time.Time
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status, deleted_at FROM posts WHERE id = $1`, postID,
	).Scan(&status, &deletedAt))
	require.Equal(t, string(postentity.StatusDeleted), status)
	require.NotNil(t, deletedAt)

	// Restore: same occurrences and same Tag People relation are available.
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return handler.postService.RestorePost(ctx, tx, authorID, postID)
	})
	require.NoError(t, err)

	require.Equal(t, before, listPostMentionRows(t, ctx, appDB, postID),
		"Restore must return the exact same mention occurrences")
	require.Equal(t, 1, countPostTaggedRows(t, ctx, appDB, postID),
		"Restore must not change Tag People")
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status, deleted_at FROM posts WHERE id = $1`, postID,
	).Scan(&status, &deletedAt))
	require.Equal(t, string(postentity.StatusActive), status)
	require.Nil(t, deletedAt)

	// Trash again, then permanently delete. The Post cascade must remove the
	// canonical occurrences and leave no orphan row.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return handler.postService.DeletePost(ctx, tx, authorID, postID)
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return handler.postService.PermanentlyDeletePost(ctx, tx, authorID, postID)
	}))

	var postCount, mentionCount, taggedCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM posts WHERE id = $1`, postID).Scan(&postCount))
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM mention_occurrences WHERE post_id = $1`, postID).Scan(&mentionCount))
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM post_tagged_users WHERE post_id = $1`, postID).Scan(&taggedCount))
	require.Zero(t, postCount)
	require.Zero(t, mentionCount, "hard delete must cascade mention occurrences")
	require.Zero(t, taggedCount, "Tag People cascade behavior remains unchanged")

	var orphanCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM mention_occurrences mo
		LEFT JOIN posts p ON p.id = mo.post_id
		WHERE mo.post_id IS NOT NULL AND p.id IS NULL
	`).Scan(&orphanCount))
	require.Zero(t, orphanCount, "no orphan Post mention occurrence may remain")
}

// TestPostMentionLifecycle_ShareDoesNotCopyMentions proves a share/repost
// creates a new Post with zero occurrences while the source relation survives.
func TestPostMentionLifecycle_ShareDoesNotCopyMentions(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	sourceAuthorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	sharerID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	mentionedID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	sourceID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, sourceAuthorID, uuid.NewString(),
		"source @user",
		[]postapp.MentionOccurrenceInput{
			{UserID: mentionedID, StartOffset: 7, EndOffset: 12},
		},
		nil,
	)
	sourceBefore := listPostMentionRows(t, ctx, appDB, sourceID)
	require.Len(t, sourceBefore, 1)

	var shareID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		share, shareErr := handler.postService.CreateShareToFeed(
			ctx, tx, sharerID,
			&postapp.CreateShareToFeedRequest{
				TargetType: postentity.ShareTargetTypePost,
				TargetID:   sourceID,
				Caption:    "shared",
			},
		)
		if shareErr != nil {
			return shareErr
		}
		shareID = share.ID
		return nil
	})
	require.NoError(t, err)
	require.NotEqual(t, sourceID, shareID)

	require.Empty(t, listPostMentionRows(t, ctx, appDB, shareID),
		"share/repost must not copy source mention occurrences")
	require.Equal(t, sourceBefore, listPostMentionRows(t, ctx, appDB, sourceID),
		"share/repost must not mutate source mention occurrences")
}

func TestPostMentionLifecycle_TransactionRollbackLeavesNoPartialState(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	mentionedID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(),
		"@user",
		[]postapp.MentionOccurrenceInput{
			{UserID: mentionedID, StartOffset: 0, EndOffset: 5},
		},
		nil,
	)
	before := listPostMentionRows(t, ctx, appDB, postID)
	require.Len(t, before, 1)

	rollbackErr := errors.New("force rollback")
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		if deleteErr := handler.postService.DeletePost(ctx, tx, authorID, postID); deleteErr != nil {
			return deleteErr
		}
		return rollbackErr
	})
	require.ErrorIs(t, err, rollbackErr)

	var status string
	var deletedAt *time.Time
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status, deleted_at FROM posts WHERE id = $1`, postID,
	).Scan(&status, &deletedAt))
	require.Equal(t, string(postentity.StatusActive), status,
		"rolled-back Trash must leave the Post active")
	require.Nil(t, deletedAt)
	require.Equal(t, before, listPostMentionRows(t, ctx, appDB, postID),
		"rolled-back Trash must leave occurrences unchanged")

	// Commit the Trash, then force the permanent-delete transaction to roll
	// back. The Post and its occurrences must remain intact.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return handler.postService.DeletePost(ctx, tx, authorID, postID)
	}))
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		if deleteErr := handler.postService.PermanentlyDeletePost(ctx, tx, authorID, postID); deleteErr != nil {
			return deleteErr
		}
		return rollbackErr
	})
	require.ErrorIs(t, err, rollbackErr)

	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT status, deleted_at FROM posts WHERE id = $1`, postID,
	).Scan(&status, &deletedAt))
	require.Equal(t, string(postentity.StatusDeleted), status,
		"rolled-back hard delete must leave the trashed Post intact")
	require.NotNil(t, deletedAt)
	require.Equal(t, before, listPostMentionRows(t, ctx, appDB, postID),
		"rolled-back hard delete must leave occurrences intact")
}

func countPostTaggedRows(t *testing.T, ctx context.Context, pool *db.DB, postID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, pool.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM post_tagged_users WHERE post_id = $1`, postID,
	).Scan(&count))
	return count
}
