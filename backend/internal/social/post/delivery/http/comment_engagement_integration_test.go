//go:build integration

package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// ── Helpers ──────────────────────────────────────────────────────────────────

// seedEngagementComment inserts a comment row directly (bypasses the service
// so depth>1 nesting and specific timestamps are expressible in fixtures).
func seedEngagementComment(t *testing.T, ctx context.Context, appDB *db.DB, postID, authorID uuid.UUID, body string, parentID *uuid.UUID) uuid.UUID {
	t.Helper()
	commentID := uuid.New()
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO comments (id, author_id, body, target_id, target_type, parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'post', $5, NOW(), NOW())
	`, commentID, authorID, body, postID, parentID)
	require.NoError(t, err)
	return commentID
}

// seedEngagementReply creates a depth-1 reply through the service (valid path).
func seedEngagementReply(t *testing.T, ctx context.Context, appDB *db.DB, handler *CommentHandler, postID, authorID uuid.UUID, parentID uuid.UUID, body string) uuid.UUID {
	t.Helper()
	var commentID uuid.UUID
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		c, err := handler.commentService.AddComment(ctx, tx, authorID, postID, body, &parentID, uuid.NewString(), nil)
		if err != nil {
			return err
		}
		commentID = c.ID
		return nil
	})
	require.NoError(t, err)
	return commentID
}

func seedCommentLike(t *testing.T, ctx context.Context, appDB *db.DB, commentID, userID uuid.UUID) {
	t.Helper()
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO comment_likes (comment_id, user_id, created_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT DO NOTHING
	`, commentID, userID)
	require.NoError(t, err)
}

func performAnonymousCommentList(t *testing.T, handler *CommentHandler, postID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/v1/posts/:id/comments", handler.ListComments)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+postID.String()+"/comments?limit=50", nil)
	router.ServeHTTP(w, req)
	return w
}

// engagementByID maps comment id -> raw engagement object (or nil when absent).
func engagementByID(t *testing.T, w *httptest.ResponseRecorder) map[string]map[string]any {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code)
	env := decodeEnvelope(t, w.Body.Bytes())
	data := env["data"].(map[string]any)
	out := make(map[string]map[string]any)
	for _, c := range data["comments"].([]any) {
		cm := c.(map[string]any)
		id := cm["id"].(string)
		if eng, ok := cm["engagement"]; ok && eng != nil {
			out[id] = eng.(map[string]any)
		} else {
			out[id] = nil
		}
	}
	return out
}

// ── Counts ───────────────────────────────────────────────────────────────────

func TestCommentEngagement_TopLevelLikeAndReplyCounts_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "eng-author")
	liker1 := seedCommentListHTTPUser(t, ctx, appDB, "eng-liker1")
	liker2 := seedCommentListHTTPUser(t, ctx, appDB, "eng-liker2")
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)

	top := seedEngagementComment(t, ctx, appDB, postID, author, "top", nil)
	r1 := seedEngagementReply(t, ctx, appDB, handler, postID, author, top, "reply one")
	r2 := seedEngagementReply(t, ctx, appDB, handler, postID, author, top, "reply two")
	// Depth-2 nested reply (service rejects this; inserted directly to prove
	// the aggregate counts parent_id matches only, never descendants).
	nested := seedEngagementComment(t, ctx, appDB, postID, author, "nested", &r1)

	seedCommentLike(t, ctx, appDB, top, liker1)
	seedCommentLike(t, ctx, appDB, top, liker2)
	seedCommentLike(t, ctx, appDB, r1, liker1)

	w := performCommentListRequest(t, handler, postID, liker1)
	eng := engagementByID(t, w)

	// Top-level: 2 likes, 2 direct replies (nested depth-2 excluded).
	require.NotNil(t, eng[top.String()])
	require.Equal(t, float64(2), eng[top.String()]["likeCount"], "top-level likeCount")
	require.Equal(t, float64(2), eng[top.String()]["replyCount"], "top-level replyCount excludes nested descendant")
	require.Equal(t, true, eng[top.String()]["isLiked"], "liker sees isLiked=true")

	// Reply with a like and a nested child: like counted, replyCount zero.
	require.NotNil(t, eng[r1.String()])
	require.Equal(t, float64(1), eng[r1.String()]["likeCount"], "reply likeCount")
	require.Equal(t, float64(0), eng[r1.String()]["replyCount"], "reply never reports child replies")

	// Plain reply: zeros, not missing.
	require.NotNil(t, eng[r2.String()])
	require.Equal(t, float64(0), eng[r2.String()]["likeCount"])
	require.Equal(t, float64(0), eng[r2.String()]["replyCount"])

	// Nested depth-2 row itself: uniform zero shape.
	require.NotNil(t, eng[nested.String()])
	require.Equal(t, float64(0), eng[nested.String()]["likeCount"])
	require.Equal(t, float64(0), eng[nested.String()]["replyCount"])
}

func TestCommentEngagement_SoftDeletedReplyExcluded_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "eng-del-author")
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)

	top := seedEngagementComment(t, ctx, appDB, postID, author, "top", nil)
	keep := seedEngagementReply(t, ctx, appDB, handler, postID, author, top, "keep me")
	gone := seedEngagementReply(t, ctx, appDB, handler, postID, author, top, "delete me")
	_ = keep

	_, err := appDB.Pool().Exec(ctx, `UPDATE comments SET deleted_at = NOW() WHERE id = $1`, gone)
	require.NoError(t, err)

	w := performCommentListRequest(t, handler, postID, author)
	eng := engagementByID(t, w)

	require.Equal(t, float64(1), eng[top.String()]["replyCount"], "soft-deleted reply excluded")
	require.NotContains(t, eng, gone.String(), "deleted reply absent from list")
}

func TestCommentEngagement_AnonymousSeesCountsWithoutIsLiked_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "eng-anon-author")
	liker := seedCommentListHTTPUser(t, ctx, appDB, "eng-anon-liker")
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)

	top := seedEngagementComment(t, ctx, appDB, postID, author, "top", nil)
	seedEngagementReply(t, ctx, appDB, handler, postID, author, top, "reply")
	seedCommentLike(t, ctx, appDB, top, liker)

	w := performAnonymousCommentList(t, handler, postID)
	eng := engagementByID(t, w)

	require.NotNil(t, eng[top.String()])
	require.Equal(t, float64(1), eng[top.String()]["likeCount"])
	require.Equal(t, float64(1), eng[top.String()]["replyCount"])
	_, hasIsLiked := eng[top.String()]["isLiked"]
	require.False(t, hasIsLiked, "anonymous must not receive isLiked")
}

func TestCommentEngagement_AuthenticatedNonLikerSeesFalse_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "eng-nl-author")
	liker := seedCommentListHTTPUser(t, ctx, appDB, "eng-nl-liker")
	stranger := seedCommentListHTTPUser(t, ctx, appDB, "eng-nl-stranger")
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)

	top := seedEngagementComment(t, ctx, appDB, postID, author, "top", nil)
	seedCommentLike(t, ctx, appDB, top, liker)

	w := performCommentListRequest(t, handler, postID, stranger)
	eng := engagementByID(t, w)

	require.NotNil(t, eng[top.String()])
	require.Equal(t, float64(1), eng[top.String()]["likeCount"])
	require.Equal(t, false, eng[top.String()]["isLiked"], "non-liker sees explicit false")
}

func TestCommentEngagement_BlockedOrBannedLikerStillCounted_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "eng-pol-author")
	liker := seedCommentListHTTPUser(t, ctx, appDB, "eng-pol-liker")
	other := seedCommentListHTTPUser(t, ctx, appDB, "eng-pol-other")
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)

	top := seedEngagementComment(t, ctx, appDB, postID, author, "top", nil)
	seedCommentLike(t, ctx, appDB, top, liker)
	seedCommentLike(t, ctx, appDB, top, other)

	// Author blocks the liker: the like row remains, the count must not move.
	_, err := appDB.Pool().Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, author, liker)
	require.NoError(t, err)

	// The other liker is banned: the like row remains (CASCADE only on hard
	// delete), the count must not move.
	_, err = appDB.Pool().Exec(ctx, `UPDATE users SET account_status = 'banned' WHERE id = $1`, other)
	require.NoError(t, err)

	// Viewer is the post author (not blocked by anyone relevant): the comment
	// stays listed and both likes are counted.
	w := performCommentListRequest(t, handler, postID, author)
	eng := engagementByID(t, w)

	require.NotNil(t, eng[top.String()])
	require.Equal(t, float64(2), eng[top.String()]["likeCount"], "blocked/banned likers still counted")
}

func TestCommentEngagement_InaccessibleParentLeaksNothing_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	author := seedCommentListHTTPUser(t, ctx, appDB, "eng-priv-author")
	stranger := seedCommentListHTTPUser(t, ctx, appDB, "eng-priv-stranger")

	var privatePostID uuid.UUID
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx, tx, author, uuid.NewString(), "private content",
			postentity.VisibilityPrivate, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		privatePostID = post.ID
		return nil
	})
	require.NoError(t, err)

	top := seedEngagementComment(t, ctx, appDB, privatePostID, author, "secret top", nil)
	liker := seedCommentListHTTPUser(t, ctx, appDB, "eng-priv-liker")
	seedCommentLike(t, ctx, appDB, top, liker)

	w := performCommentListRequest(t, handler, privatePostID, stranger)
	require.Equal(t, http.StatusNotFound, w.Code)
	require.NotContains(t, w.Body.String(), `"engagement"`, "inaccessible parent must not leak engagement")
	require.NotContains(t, w.Body.String(), `"comments"`, "inaccessible parent must not leak comments")
}

// ── Batch mapping: one page, many comments, per-id correctness ──────────────

func TestCommentEngagement_BatchMappingPerComment_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentListHTTPHandler(appDB)

	// 5 top-level comments: comment i gets i likes (distinct likers) and
	// i replies. One list call must map every count to the right comment.
	likers := make([]uuid.UUID, 0, 5)
	for i := 0; i < 5; i++ {
		likers = append(likers, seedCommentListHTTPUser(t, ctx, appDB, "eng-batch-liker-"+strconv.Itoa(i)))
	}
	author := seedCommentListHTTPUser(t, ctx, appDB, "eng-batch-author")
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)

	tops := make([]uuid.UUID, 0, 5)
	for i := 0; i < 5; i++ {
		top := seedEngagementComment(t, ctx, appDB, postID, author, "top", nil)
		tops = append(tops, top)
		for j := 0; j < i; j++ {
			seedEngagementReply(t, ctx, appDB, handler, postID, author, top, "reply")
			seedCommentLike(t, ctx, appDB, top, likers[j])
		}
	}

	w := performCommentListRequest(t, handler, postID, likers[0])
	eng := engagementByID(t, w)

	for i, top := range tops {
		require.NotNil(t, eng[top.String()], "comment %d has engagement", i)
		require.Equal(t, float64(i), eng[top.String()]["likeCount"], "comment %d likeCount", i)
		require.Equal(t, float64(i), eng[top.String()]["replyCount"], "comment %d replyCount", i)
	}
}

// ── Partial failure: merge helper keeps successful aggregates ──────────────
// Pure unit coverage (no DB): a failed aggregate is a nil map and must leave
// its field nil while the successful aggregate is preserved.

func TestBuildCommentEngagement_PartialFailure(t *testing.T) {
	id := uuid.New()
	other := uuid.New()

	likes := map[uuid.UUID]int{id: 3}
	full := buildCommentEngagement(id, likes, map[uuid.UUID]int{id: 2}, map[uuid.UUID]bool{id: true}, true)
	require.NotNil(t, full)
	require.Equal(t, 3, *full.LikeCount)
	require.Equal(t, 2, *full.ReplyCount)
	require.Equal(t, true, *full.IsLiked)

	// Q1 failed: likeCount nil, replyCount kept.
	partial := buildCommentEngagement(id, nil, map[uuid.UUID]int{id: 2}, map[uuid.UUID]bool{id: true}, true)
	require.NotNil(t, partial)
	require.Nil(t, partial.LikeCount)
	require.Equal(t, 2, *partial.ReplyCount)
	require.Equal(t, true, *partial.IsLiked)

	// Q2 failed: replyCount nil, likeCount kept.
	partial2 := buildCommentEngagement(id, likes, nil, map[uuid.UUID]bool{id: true}, true)
	require.NotNil(t, partial2)
	require.Equal(t, 3, *partial2.LikeCount)
	require.Nil(t, partial2.ReplyCount)

	// Q3 failed (or anonymous): isLiked omitted, counts kept.
	anon := buildCommentEngagement(id, likes, map[uuid.UUID]int{id: 2}, nil, false)
	require.NotNil(t, anon)
	require.Equal(t, 3, *anon.LikeCount)
	require.Equal(t, 2, *anon.ReplyCount)
	require.Nil(t, anon.IsLiked)

	// All failed: whole object nil (key omitted from JSON).
	require.Nil(t, buildCommentEngagement(id, nil, nil, nil, false))

	// Empty (non-nil) maps mean the aggregates succeeded with no rows:
	// genuine zeros, not missing.

	// Missing key in a successful map is a genuine zero, not missing.
	zero := buildCommentEngagement(other, map[uuid.UUID]int{}, map[uuid.UUID]int{}, map[uuid.UUID]bool{}, true)
	require.NotNil(t, zero)
	require.Equal(t, 0, *zero.LikeCount)
	require.Equal(t, 0, *zero.ReplyCount)
	require.Equal(t, false, *zero.IsLiked)
}
