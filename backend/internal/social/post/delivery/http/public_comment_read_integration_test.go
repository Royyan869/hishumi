//go:build integration

package http

// S3 — anonymous public comment read contract, proven on real PostgreSQL.
//
// The public comment list must be gated by the SAME parent-content visibility
// authority as GET /posts/:id: a public parent is readable by an anonymous
// viewer, while private / followers_only / hidden / missing parents and deleted
// comments never leak. The GET must not mutate anything, and the write surface
// must stay authenticated.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// listCommentsAnonymous mirrors the real anonymous browse group: the handler is
// reached with NO userID in context (no token ⇒ StrictBrowse injects nothing).
func listCommentsAnonymous(t *testing.T, handler *CommentHandler, postID string) *httptest.ResponseRecorder {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/v1/posts/:id/comments", handler.ListComments)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+postID+"/comments?limit=20", nil)
	router.ServeHTTP(w, req)
	return w
}

func postCommentAnonymous(t *testing.T, handler *CommentHandler, postID string) *httptest.ResponseRecorder {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/api/v1/posts/:id/comments", handler.CreateComment)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/posts/"+postID+"/comments",
		strings.NewReader(`{"body":"anonymous write attempt"}`),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", uuid.NewString())
	router.ServeHTTP(w, req)
	return w
}

func seedCommentReturningID(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	handler *CommentHandler,
	postID uuid.UUID,
	authorID uuid.UUID,
	body string,
) uuid.UUID {
	t.Helper()

	var commentID uuid.UUID
	require.NoError(t, pool.WithTx(ctx, func(tx db.Tx) error {
		comment, err := handler.commentService.AddComment(
			ctx, tx, authorID, postID, body, nil, uuid.NewString(), nil,
		)
		if err != nil {
			return err
		}
		commentID = comment.ID
		return nil
	}))
	return commentID
}

func countCommentsForPost(t *testing.T, ctx context.Context, pool *db.DB, postID uuid.UUID) int {
	t.Helper()

	var n int
	require.NoError(t, pool.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM comments WHERE target_id = $1 AND target_type = 'post'`,
		postID,
	).Scan(&n))
	return n
}

func TestPublicCommentRead_AnonymousBoundary_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "anon-comment-author")
	follower := seedCommentListHTTPUser(t, ctx, appDB, "anon-comment-follower")
	seedMatrixFollow(t, ctx, appDB, follower, author)

	publicPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)
	privatePost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPrivate, false)
	followersPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityFollowersOnly, false)
	hiddenPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, true)

	seedCommentListHTTPComment(t, ctx, appDB, handler, publicPost, author, "public hello")

	t.Run("anonymous reads comments of a public parent", func(t *testing.T) {
		before := countCommentsForPost(t, ctx, appDB, publicPost)

		w := listCommentsAnonymous(t, handler, publicPost.String())
		require.Equal(t, http.StatusOK, w.Code, "body=%s", w.Body.String())

		env := decodeEnvelope(t, w.Body.Bytes())
		require.Equal(t, true, env["success"])
		data := env["data"].(map[string]any)
		comments := data["comments"].([]any)
		require.Len(t, comments, 1)
		require.Equal(t, "public hello", comments[0].(map[string]any)["body"])

		// A public GET must not mutate: no comment rows added/removed.
		require.Equal(t, before, countCommentsForPost(t, ctx, appDB, publicPost),
			"anonymous GET must not create or remove comment rows")
	})

	t.Run("anonymous denied for private parent", func(t *testing.T) {
		w := listCommentsAnonymous(t, handler, privatePost.String())
		require.Equal(t, http.StatusNotFound, w.Code)
		require.NotContains(t, w.Body.String(), `"comments"`,
			"private parent must not leak a comment payload")
	})

	t.Run("anonymous denied for followers_only parent", func(t *testing.T) {
		w := listCommentsAnonymous(t, handler, followersPost.String())
		require.Equal(t, http.StatusNotFound, w.Code,
			"anonymous has no follow state, so followers_only must be denied")
		require.NotContains(t, w.Body.String(), `"comments"`)
	})

	t.Run("anonymous denied for hidden (moderated) parent", func(t *testing.T) {
		w := listCommentsAnonymous(t, handler, hiddenPost.String())
		require.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("missing parent does not leak comments", func(t *testing.T) {
		w := listCommentsAnonymous(t, handler, uuid.NewString())
		require.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("deleted comment is excluded from the anonymous list", func(t *testing.T) {
		commentID := seedCommentReturningID(t, ctx, appDB, handler, publicPost, author, "to be deleted")
		require.Equal(t, 2, countCommentsForPost(t, ctx, appDB, publicPost))

		_, err := appDB.Pool().Exec(ctx, `UPDATE comments SET deleted_at = NOW() WHERE id = $1`, commentID)
		require.NoError(t, err)

		w := listCommentsAnonymous(t, handler, publicPost.String())
		require.Equal(t, http.StatusOK, w.Code)
		require.NotContains(t, w.Body.String(), "to be deleted",
			"a deleted comment must not be served to an anonymous reader")

		env := decodeEnvelope(t, w.Body.Bytes())
		data := env["data"].(map[string]any)
		require.Len(t, data["comments"].([]any), 1)
	})

	t.Run("anonymous write is rejected", func(t *testing.T) {
		w := postCommentAnonymous(t, handler, publicPost.String())
		require.Equal(t, http.StatusUnauthorized, w.Code,
			"the public read route must not open comment creation")
	})
}
