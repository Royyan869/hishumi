//go:build integration

package http

// Real-PostgreSQL proof for the canonical Social Content access authority at
// the HTTP boundary. One test binary, one schema bootstrap, real rows.
//
// Canonical authority under proof:
//   - posts.visibility (public / followers_only / private) is the only
//     business authority deciding who may access a content. A private row is
//     denied to everyone but the owner even when is_hidden = false.
//   - No access to the parent content means no access to its comments, on BOTH
//     the comment list and comment create surfaces.
//   - Bidirectional block (viewer blocks author OR author blocks viewer) is
//     denied consistently.
//   - Reposting / sharing must never create a carrier row pointing at a source
//     the viewer cannot access.

import (
	"context"
	"fmt"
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

func seedMatrixPost(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	authorID uuid.UUID,
	visibility postentity.Visibility,
	isHidden bool,
) uuid.UUID {
	t.Helper()

	postID := uuid.New()
	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO posts (id, author_id, status, caption, visibility, is_hidden, created_at, updated_at)
		VALUES ($1, $2, 'active', 'matrix content', $3::post_visibility_enum, $4, NOW(), NOW())
	`, postID, authorID, string(visibility), isHidden)
	require.NoError(t, err)

	return postID
}

func seedMatrixFollow(t *testing.T, ctx context.Context, pool *db.DB, followerID, followingID uuid.UUID) {
	t.Helper()

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO user_follows (follower_id, following_id, created_at)
		VALUES ($1, $2, NOW())
	`, followerID, followingID)
	require.NoError(t, err)
}

func seedMatrixBlock(t *testing.T, ctx context.Context, pool *db.DB, blockerID, blockedID uuid.UUID) {
	t.Helper()

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, blockerID, blockedID)
	require.NoError(t, err)
}

func getPostAsViewer(
	t *testing.T,
	handler *PostHandler,
	postID uuid.UUID,
	viewerID uuid.UUID,
) *httptest.ResponseRecorder {
	t.Helper()

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+postID.String(), nil)
	c.Params = gin.Params{{Key: "id", Value: postID.String()}}
	c.Set("user_id", viewerID)

	handler.GetPost(c)
	return w
}

func postCommentAsViewer(
	t *testing.T,
	handler *CommentHandler,
	postID uuid.UUID,
	viewerID uuid.UUID,
) *httptest.ResponseRecorder {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", viewerID)
		c.Next()
	})
	router.POST("/api/v1/posts/:id/comments", handler.CreateComment)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/posts/"+postID.String()+"/comments",
		strings.NewReader(`{"body":"matrix comment"}`),
	)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", uuid.New().String())
	router.ServeHTTP(w, req)
	return w
}

func postShareAsViewer(
	t *testing.T,
	handler *PostHandler,
	targetPostID uuid.UUID,
	viewerID uuid.UUID,
) *httptest.ResponseRecorder {
	t.Helper()

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", viewerID)
		c.Next()
	})
	router.POST("/api/v1/shares", handler.ShareToFeed)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/shares",
		strings.NewReader(fmt.Sprintf(
			`{"target_type":"post","target_id":%q,"caption":"matrix share"}`, targetPostID.String(),
		)),
	)
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	return w
}

func countRepostCarriers(t *testing.T, ctx context.Context, pool *db.DB, originalAuthorID uuid.UUID) int {
	t.Helper()

	var count int
	require.NoError(t, pool.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM posts WHERE original_author_id = $1`, originalAuthorID,
	).Scan(&count))
	return count
}

// TestContentAccessVisibilityMatrix_RealDB proves the access matrix with real
// rows across the detail, comment list, comment create and repost surfaces.
func TestPostAccessVisibilityMatrix_RealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	postHandler := newVisibilityHTTPHandlerFromPool(appDB)
	commentHandler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "matrix-author")
	follower := seedCommentListHTTPUser(t, ctx, appDB, "matrix-follower")
	stranger := seedCommentListHTTPUser(t, ctx, appDB, "matrix-stranger")
	blockedViewer := seedCommentListHTTPUser(t, ctx, appDB, "matrix-blocked")

	seedMatrixFollow(t, ctx, appDB, follower, author)
	seedMatrixBlock(t, ctx, appDB, author, blockedViewer)

	privatePost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPrivate, false)
	followersOnlyPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityFollowersOnly, false)
	publicPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)

	t.Run("detail honors visibility", func(t *testing.T) {
		require.Equal(t, http.StatusNotFound, getPostAsViewer(t, postHandler, privatePost, stranger).Code,
			"private detail must be hidden from a non-owner even when is_hidden = false")
		require.Equal(t, http.StatusOK, getPostAsViewer(t, postHandler, privatePost, author).Code,
			"owner must still read own private content")
		require.Equal(t, http.StatusNotFound, getPostAsViewer(t, postHandler, followersOnlyPost, stranger).Code,
			"followers_only detail must be hidden from a non-follower")
		require.Equal(t, http.StatusOK, getPostAsViewer(t, postHandler, followersOnlyPost, follower).Code,
			"followers_only detail must be readable by a follower")
	})

	t.Run("comment list uses the same parent authority", func(t *testing.T) {
		require.Equal(t, http.StatusNotFound, performCommentListRequest(t, commentHandler, privatePost, stranger).Code,
			"non-owner must not enumerate comments of a private parent")
		require.Equal(t, http.StatusNotFound, performCommentListRequest(t, commentHandler, followersOnlyPost, stranger).Code,
			"non-follower must not enumerate comments of a followers_only parent")
		require.Equal(t, http.StatusOK, performCommentListRequest(t, commentHandler, followersOnlyPost, follower).Code,
			"follower must keep access to comments of a followers_only parent")
		require.Equal(t, http.StatusNotFound, performCommentListRequest(t, commentHandler, publicPost, blockedViewer).Code,
			"bidirectional block must deny the comment list on a public parent")
	})

	t.Run("comment create uses the same parent authority", func(t *testing.T) {
		require.Equal(t, http.StatusBadRequest, postCommentAsViewer(t, commentHandler, privatePost, stranger).Code,
			"non-owner must not comment on a private parent")
		require.Equal(t, http.StatusBadRequest, postCommentAsViewer(t, commentHandler, followersOnlyPost, stranger).Code,
			"non-follower must not comment on a followers_only parent")
		require.Equal(t, http.StatusCreated, postCommentAsViewer(t, commentHandler, followersOnlyPost, follower).Code,
			"follower must be able to comment on a followers_only parent")
		require.Equal(t, http.StatusBadRequest, postCommentAsViewer(t, commentHandler, publicPost, blockedViewer).Code,
			"bidirectional block must deny comment creation via the canonical service authorization")
	})

	t.Run("share to post is public-only", func(t *testing.T) {
		before := countRepostCarriers(t, ctx, appDB, author)

		// Control case first: the same endpoint, same caller, same payload —
		// only the source's access class differs. If this is not 201 the gate
		// is not proven, only broken.
		allowedShare := postShareAsViewer(t, postHandler, publicPost, stranger)
		require.Equal(t, http.StatusCreated, allowedShare.Code,
			"a public source must be shareable (gate is not blanket-deny), body=%s", allowedShare.Body.String())
		require.Equal(t, before+1, countRepostCarriers(t, ctx, appDB, author),
			"the public share must create exactly one carrier row")

		for name, tc := range map[string]struct {
			postID   uuid.UUID
			viewerID uuid.UUID
		}{
			"private source, non-owner":           {postID: privatePost, viewerID: stranger},
			"private source, owner":               {postID: privatePost, viewerID: author},
			"followers_only source, non-follower": {postID: followersOnlyPost, viewerID: stranger},
			"followers_only source, follower":     {postID: followersOnlyPost, viewerID: follower},
			"public source, blocked viewer":       {postID: publicPost, viewerID: blockedViewer},
		} {
			w := postShareAsViewer(t, postHandler, tc.postID, tc.viewerID)
			require.NotEqual(t, http.StatusCreated, w.Code,
				"%s must not be shareable (status=%d), body=%s", name, w.Code, w.Body.String())
		}

		require.Equal(t, before+1, countRepostCarriers(t, ctx, appDB, author),
			"no share carrier row may be created for a non-public source")
	})
}
