//go:build integration

package http

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// FINAL CONVERGENCE — Comment Mention lifecycle.
//
// Soft delete and moderation restore keep the relation; the only hard delete is
// the Post permanent-delete cascade, which removes Comment rows and therefore
// their mention_occurrences (FK ON DELETE CASCADE).
func TestCommentMentionLifecycle_SoftRestoreAndPostHardDeleteCascade(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "lifecycle-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "lifecycle-commenter-"+uuid.NewString())
	mentionedID := seedCommentListHTTPUser(t, ctx, appDB, "lifecycle-mentioned-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionReadRouter(handler, commenterID)

	// Post Mention fixture proves the Post cascade in the same hard delete.
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO mention_occurrences (id, post_id, user_id, start_offset, end_offset, created_at)
			VALUES ($1, $2, $3, 0, 5, NOW())
		`, uuid.New(), postID, mentionedID)
		return err
	}))

	createResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @target",
		"mentions": []map[string]any{
			{"user_id": mentionedID.String(), "start_offset": 4, "end_offset": 11},
		},
	})
	require.Equal(t, http.StatusCreated, createResponse.Code, "body=%s", createResponse.Body.String())
	commentID := decodeCommentResponse(t, createResponse).ID
	require.Len(t, listCommentMentionRows(t, ctx, appDB, commentID), 1)

	// Soft delete keeps the relation.
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return handler.commentService.DeleteComment(ctx, tx, commentID, commenterID)
	}))
	require.Len(t, listCommentMentionRows(t, ctx, appDB, commentID), 1,
		"soft delete must retain mention_occurrences")

	listHidden := performCommentMentionRequest(t, router, http.MethodGet, "/posts/"+postID.String()+"/comments?limit=20", "", nil)
	require.Equal(t, http.StatusOK, listHidden.Code, "body=%s", listHidden.Body.String())
	hiddenComments, _ := decodeCommentList(t, listHidden)
	require.Empty(t, hiddenComments, "soft-deleted Comment is not listed")

	// Moderation restore keeps the relation and the Comment becomes visible again.
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return handler.commentService.RestoreFromModeration(ctx, tx, commentID)
	}))
	require.Len(t, listCommentMentionRows(t, ctx, appDB, commentID), 1,
		"restore must retain mention_occurrences")

	listRestored := performCommentMentionRequest(t, router, http.MethodGet, "/posts/"+postID.String()+"/comments?limit=20", "", nil)
	require.Equal(t, http.StatusOK, listRestored.Code, "body=%s", listRestored.Body.String())
	restoredComments, _ := decodeCommentList(t, listRestored)
	require.Len(t, restoredComments, 1)
	require.Len(t, restoredComments[0].Mentions, 1)

	// Post permanent delete is the only hard delete; it cascades Comment rows
	// and both Post/Comment mention occurrences.
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE posts
			SET status = 'deleted', deletion_source = 'user', deleted_at = NOW() - INTERVAL '31 days'
			WHERE id = $1
		`, postID)
		return err
	}))
	var deleted bool
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		var err error
		deleted, err = postrepo.NewPostRepository().HardDelete(
			ctx, tx, postID, time.Now().Add(-30*24*time.Hour),
		)
		return err
	}))
	require.True(t, deleted)

	var commentMentions, postMentions, commentRows int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM mention_occurrences WHERE comment_id = $1`, commentID).Scan(&commentMentions))
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM mention_occurrences WHERE post_id = $1`, postID).Scan(&postMentions))
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM comments WHERE id = $1`, commentID).Scan(&commentRows))
	require.Zero(t, commentMentions, "Post hard delete must cascade Comment mention_occurrences")
	require.Zero(t, postMentions, "Post hard delete must cascade Post mention_occurrences")
	require.Zero(t, commentRows)

	var postExists bool
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM posts WHERE id = $1)`, postID).Scan(&postExists))
	require.False(t, postExists)
}
