//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// commentWireTestOutbox is a no-op OutboxInserter so AddComment's event
// emission does not require real outbox rows in these integration tests.
type commentWireTestOutbox struct{}

func (commentWireTestOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	return nil
}

// newCommentWireTestHandler builds a CommentHandler whose CommentService is
// wired with the production idempotency repository (C-IPC) so the canonical
// Idempotency-Key enforcement is exercised end-to-end.
func newCommentWireTestHandler(appDB *db.DB) *CommentHandler {
	postService := postapp.NewPostService(
		postrepo.NewPostRepository(),
		nil,
		commentListHTTPRoleChecker{},
		commentListHTTPAccountChecker{},
		nil,
	)
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	commentService := postapp.NewCommentService(
		postrepo.NewPostRepository(),
		postrepo.NewCommentRepository(),
		nil,                             // forSaleService
		nil,                             // auctionValidator
		postService,                     // visibilityChecker — canonical V-VISIBILITY
		commentWireTestOutbox{},         // outboxRepo (no-op)
		idempotencyRepo.NewRepository(), // idempotencyRepo — wired (C-IPC)
		nil,                             // blockChecker
		nil,                             // invariantLogger
	)
	commentService.SetMentionRepository(postrepo.NewMentionRepository())
	return NewCommentHandler(commentService, postService, appDB, zap.NewNop())
}

// newCommentWireRouter registers the canonical comment routes with a fixed
// authenticated user, bypassing AuthMiddleware (handlers read userID from ctx).
func newCommentWireRouter(handler *CommentHandler, userID uuid.UUID) *gin.Engine {
	router := gin.New()
	router.POST("/posts/:id/comments", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.CreateComment(c)
	})
	router.GET("/posts/:id/comments", handler.ListComments)
	router.DELETE("/comments/:id", func(c *gin.Context) {
		c.Set("user_id", userID)
		handler.DeleteComment(c)
	})
	return router
}

func performWireCreateComment(
	t *testing.T,
	router *gin.Engine,
	postID, body, parentID, key string,
) *httptest.ResponseRecorder {
	t.Helper()
	reqBody := map[string]any{"body": body}
	if parentID != "" {
		reqBody["parent_id"] = parentID
	}
	raw, err := json.Marshal(reqBody)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID+"/comments", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func performWireDeleteComment(t *testing.T, router *gin.Engine, commentID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodDelete, "/comments/"+commentID, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func performWireListComments(t *testing.T, router *gin.Engine, postID, cursor string, limit int) *httptest.ResponseRecorder {
	t.Helper()
	path := "/posts/" + postID + "/comments"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	q := req.URL.Query()
	q.Set("limit", strconv.Itoa(limit))
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	req.URL.RawQuery = q.Encode()
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// decodeWireCreateResponse parses the create response envelope and returns
// the comment payload as a generic map plus the canonical fields.
func decodeWireCreateResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	var data map[string]any
	require.NoError(t, json.Unmarshal(env.Data, &data))
	return data
}

func wireCommentID(t *testing.T, data map[string]any) string {
	t.Helper()
	id, ok := data["id"].(string)
	require.True(t, ok, "created comment missing id: %v", data)
	return id
}

func wireCommentCount(t *testing.T, appDB *db.DB, postID uuid.UUID) int {
	t.Helper()
	var count int
	err := appDB.WithTx(context.Background(), func(tx db.Tx) error {
		var cErr error
		count, cErr = postrepo.NewCommentRepository().CountTopLevelCommentsByPost(context.Background(), tx, postID)
		return cErr
	})
	require.NoError(t, err)
	return count
}

func TestCommentWire_CreateReturnsSnakeCaseCommentResponse_AndEnforcesIdempotency(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())

	ctx := context.Background()
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "wire-author")
	postID := seedCommentListHTTPPost(t, ctx, appDB, newCommentWireTestHandler(appDB), authorID)

	handler := newCommentWireTestHandler(appDB)
	router := newCommentWireRouter(handler, authorID)

	// 1) Top-level create → 201 + snake_case CommentResponse.
	w := performWireCreateComment(t, router, postID.String(), "hello wire", "", "key-create-1")
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	data := decodeWireCreateResponse(t, w)
	require.NotEmpty(t, data["id"])
	require.Equal(t, postID.String(), data["target_id"])
	require.Equal(t, authorID.String(), data["author_id"])
	require.Equal(t, "normal", data["type"])
	require.Nil(t, data["parent_id"])
	// Wire contract: no raw entity PascalCase keys leak.
	for _, pascal := range []string{"TargetID", "AuthorID", "CreatedAt", "Body"} {
		_, present := data[pascal]
		require.False(t, present, "PascalCase key leaked into wire: %s", pascal)
	}
	createdID := wireCommentID(t, data)

	// 2) Same key + same operation → replay, no new row.
	w2 := performWireCreateComment(t, router, postID.String(), "hello wire", "", "key-create-1")
	require.Equal(t, http.StatusCreated, w2.Code, "body=%s", w2.Body.String())
	replayed := decodeWireCreateResponse(t, w2)
	require.Equal(t, createdID, wireCommentID(t, replayed), "replay must return the original comment")
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// 3) Same key + different payload → idempotency conflict (409).
	w3 := performWireCreateComment(t, router, postID.String(), "different body", "", "key-create-1")
	require.Equal(t, http.StatusConflict, w3.Code, "body=%s", w3.Body.String())
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// 4) Same key + different actor → idempotency conflict (409).
	otherID := seedCommentListHTTPUser(t, ctx, appDB, "wire-other")
	otherRouter := newCommentWireRouter(handler, otherID)
	w4 := performWireCreateComment(t, otherRouter, postID.String(), "hello wire", "", "key-create-1")
	require.Equal(t, http.StatusConflict, w4.Code, "body=%s", w4.Body.String())
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))
}

func TestCommentWire_ListCursorAsc_NoDupNoOmission_DeleteAffectsListAndCount(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())

	ctx := context.Background()
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "wire-list-author")
	handler := newCommentWireTestHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentWireRouter(handler, authorID)

	// Create 5 top-level comments in a known order (sequential keys, spaced
	// timestamps so created_at ASC is deterministic).
	ids := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		w := performWireCreateComment(t, router, postID.String(), "comment-"+strconv.Itoa(i), "", "key-list-"+strconv.Itoa(i))
		require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
		ids = append(ids, wireCommentID(t, decodeWireCreateResponse(t, w)))
		time.Sleep(15 * time.Millisecond)
	}

	// Cursor walk with limit=2 must surface every comment once, in ASC order.
	var collected []string
	cursor := ""
	for {
		w := performWireListComments(t, router, postID.String(), cursor, 2)
		require.Equal(t, http.StatusOK, w.Code, "body=%s", w.Body.String())
		var env struct {
			Data struct {
				Comments []struct {
					ID string `json:"id"`
				} `json:"comments"`
				NextCursor *string `json:"next_cursor"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		for _, c := range env.Data.Comments {
			collected = append(collected, c.ID)
		}
		cursor = ""
		if env.Data.NextCursor != nil {
			cursor = *env.Data.NextCursor
		}
		if cursor == "" {
			break
		}
	}
	require.Equal(t, ids, collected, "cursor walk must return all comments once, in ASC order, no dup/omission")

	require.Equal(t, 5, wireCommentCount(t, appDB, postID))

	// Delete the middle comment (author-only soft delete).
	wDel := performWireDeleteComment(t, router, ids[2])
	require.Equal(t, http.StatusOK, wDel.Code, "body=%s", wDel.Body.String())

	// List must omit the deleted comment.
	wAfter := performWireListComments(t, router, postID.String(), "", 50)
	require.Equal(t, http.StatusOK, wAfter.Code)
	var envAfter struct {
		Data struct {
			Comments []struct {
				ID string `json:"id"`
			} `json:"comments"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wAfter.Body.Bytes(), &envAfter))
	seen := make(map[string]bool, len(envAfter.Data.Comments))
	for _, c := range envAfter.Data.Comments {
		seen[c.ID] = true
		require.NotEqual(t, ids[2], c.ID, "deleted comment must disappear from list")
	}
	require.Len(t, envAfter.Data.Comments, 4)

	// Count equals top-level non-deleted rows → decrement after delete.
	require.Equal(t, 4, wireCommentCount(t, appDB, postID))

	// Replay the deleted key: idempotent replay returns the original row; the
	// row count must not increase.
	wReplay := performWireCreateComment(t, router, postID.String(), "comment-2", "", "key-list-2")
	require.Equal(t, http.StatusCreated, wReplay.Code, "body=%s", wReplay.Body.String())
	require.Equal(t, ids[2], wireCommentID(t, decodeWireCreateResponse(t, wReplay)))
	require.Equal(t, 4, wireCommentCount(t, appDB, postID))
}

func TestCommentWire_ReplyRules_GroupingWire_CountExcludesReplies(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())

	ctx := context.Background()
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "wire-reply-author")
	otherID := seedCommentListHTTPUser(t, ctx, appDB, "wire-reply-other")
	handler := newCommentWireTestHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	secondPostID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	authorRouter := newCommentWireRouter(handler, authorID)
	otherRouter := newCommentWireRouter(handler, otherID)

	// Top-level comment from author.
	wTop := performWireCreateComment(t, authorRouter, postID.String(), "top", "", "key-reply-top")
	require.Equal(t, http.StatusCreated, wTop.Code)
	topID := wireCommentID(t, decodeWireCreateResponse(t, wTop))

	// Reply from another user → parent_id present on the wire (grouping hook).
	wReply := performWireCreateComment(t, otherRouter, postID.String(), "reply", topID, "key-reply-1")
	require.Equal(t, http.StatusCreated, wReply.Code, "body=%s", wReply.Body.String())
	replyData := decodeWireCreateResponse(t, wReply)
	require.Equal(t, topID, replyData["parent_id"])

	// Reply-to-reply is rejected (depth max = 1).
	wReply2 := performWireCreateComment(t, otherRouter, postID.String(), "reply2depth", wireCommentID(t, replyData), "key-reply-2")
	require.Equal(t, http.StatusBadRequest, wReply2.Code, "body=%s", wReply2.Body.String())

	// Cross-content parent is rejected.
	wCross := performWireCreateComment(t, otherRouter, secondPostID.String(), "cross", topID, "key-reply-3")
	require.Equal(t, http.StatusBadRequest, wCross.Code, "body=%s", wCross.Body.String())

	// Count excludes replies: 1 top-level (top) counted, reply not counted.
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// Reply to deleted parent is rejected.
	wDel := performWireDeleteComment(t, authorRouter, topID)
	require.Equal(t, http.StatusOK, wDel.Code)
	wDelReply := performWireCreateComment(t, otherRouter, postID.String(), "deletedparent", topID, "key-reply-4")
	require.Equal(t, http.StatusBadRequest, wDelReply.Code, "body=%s", wDelReply.Body.String())
	// Deleting the parent removes the top-level row from the count.
	require.Equal(t, 0, wireCommentCount(t, appDB, postID))
}

func TestCommentWire_DeleteAuthorizesBySentinel_NotFoundIdempotentUnauthenticated(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())

	ctx := context.Background()
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "wire-del-author")
	otherID := seedCommentListHTTPUser(t, ctx, appDB, "wire-del-other")
	handler := newCommentWireTestHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	authorRouter := newCommentWireRouter(handler, authorID)
	otherRouter := newCommentWireRouter(handler, otherID)

	// Author creates the comment to be deleted.
	w := performWireCreateComment(t, authorRouter, postID.String(), "delete me", "", "key-del-1")
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	commentID := wireCommentID(t, decodeWireCreateResponse(t, w))

	// 1) Non-author caller → 403 via auth.ErrOwnerRequired (was a 500: the
	//    handler compared a string the service never returned).
	wDenied := performWireDeleteComment(t, otherRouter, commentID)
	require.Equal(t, http.StatusForbidden, wDenied.Code, "body=%s", wDenied.Body.String())

	// 2) Unknown comment id → 404 via entity.ErrCommentNotFound (was a 500).
	wMissing := performWireDeleteComment(t, authorRouter, uuid.NewString())
	require.Equal(t, http.StatusNotFound, wMissing.Code, "body=%s", wMissing.Body.String())

	// 3) No authenticated user in the request context → 401.
	bare := gin.New()
	bare.DELETE("/comments/:id", handler.DeleteComment)
	wUnauth := httptest.NewRecorder()
	bare.ServeHTTP(wUnauth, httptest.NewRequest(http.MethodDelete, "/comments/"+commentID, nil))
	require.Equal(t, http.StatusUnauthorized, wUnauth.Code, "body=%s", wUnauth.Body.String())

	// The rejected attempts must not have touched the row.
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// 4) Author delete → 200, and the repeat is idempotent → still 200 with
	//    no count churn (SoftDelete of an already-deleted row is a no-op).
	wDel := performWireDeleteComment(t, authorRouter, commentID)
	require.Equal(t, http.StatusOK, wDel.Code, "body=%s", wDel.Body.String())
	require.Equal(t, 0, wireCommentCount(t, appDB, postID))

	wRepeat := performWireDeleteComment(t, authorRouter, commentID)
	require.Equal(t, http.StatusOK, wRepeat.Code, "body=%s", wRepeat.Body.String())
	require.Equal(t, 0, wireCommentCount(t, appDB, postID))
}

// wireListCommentIDs returns every comment id currently visible on the list
// wire for the given viewer (no cursor — limit covers the test fixtures).
func wireListCommentIDs(t *testing.T, router *gin.Engine, postID string) []string {
	t.Helper()
	w := performWireListComments(t, router, postID, "", 50)
	require.Equal(t, http.StatusOK, w.Code, "body=%s", w.Body.String())
	var env struct {
		Data struct {
			Comments []struct {
				ID string `json:"id"`
			} `json:"comments"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	ids := make([]string, 0, len(env.Data.Comments))
	for _, c := range env.Data.Comments {
		ids = append(ids, c.ID)
	}
	return ids
}

// TestCommentWire_ReplyDelete proves the GENERIC DELETE /comments/:id path
// (no reply-specific route) over rows that are replies: row ownership (not
// parent/author-of-post ownership) authorizes the delete, the deleted reply
// leaves the active list, the top-level count is untouched, and the 403 /
// idempotent contracts from the top-level sentinel test hold for replies too.
func TestCommentWire_ReplyDelete_RowOwnership_ListHides_NonAuthor403_Idempotent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	appDB := db.NewFromPool(tdb.Pool())

	ctx := context.Background()
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "wire-replydel-author")
	otherID := seedCommentListHTTPUser(t, ctx, appDB, "wire-replydel-other")
	handler := newCommentWireTestHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	authorRouter := newCommentWireRouter(handler, authorID)
	otherRouter := newCommentWireRouter(handler, otherID)

	// Top-level comment from the post author.
	wTop := performWireCreateComment(t, authorRouter, postID.String(), "replydel top", "", "key-replydel-top")
	require.Equal(t, http.StatusCreated, wTop.Code, "body=%s", wTop.Body.String())
	topID := wireCommentID(t, decodeWireCreateResponse(t, wTop))

	// Two replies from the other user (depth 1, same parent).
	wReplyA := performWireCreateComment(t, otherRouter, postID.String(), "replydel A", topID, "key-replydel-a")
	require.Equal(t, http.StatusCreated, wReplyA.Code, "body=%s", wReplyA.Body.String())
	replyAID := wireCommentID(t, decodeWireCreateResponse(t, wReplyA))
	wReplyB := performWireCreateComment(t, otherRouter, postID.String(), "replydel B", topID, "key-replydel-b")
	require.Equal(t, http.StatusCreated, wReplyB.Code, "body=%s", wReplyB.Body.String())
	replyBID := wireCommentID(t, decodeWireCreateResponse(t, wReplyB))

	// Baseline: top + both replies visible; top-level count = 1 (replies
	// excluded by the count authority).
	require.ElementsMatch(
		t,
		[]string{topID, replyAID, replyBID},
		wireListCommentIDs(t, authorRouter, postID.String()),
	)
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// 1) Reply author deletes their own reply through the generic route → 200.
	wDelA := performWireDeleteComment(t, otherRouter, replyAID)
	require.Equal(t, http.StatusOK, wDelA.Code, "body=%s", wDelA.Body.String())

	// The deleted reply leaves the active list; parent and sibling reply stay.
	afterA := wireListCommentIDs(t, authorRouter, postID.String())
	require.ElementsMatch(t, []string{topID, replyBID}, afterA)
	// Top-level count unchanged by a reply delete.
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// 2) Non-author (the post/parent author, but NOT the reply author) is
	//    denied by row ownership → 403; the reply stays in list and count.
	wDenied := performWireDeleteComment(t, authorRouter, replyBID)
	require.Equal(t, http.StatusForbidden, wDenied.Code, "body=%s", wDenied.Body.String())
	require.ElementsMatch(t, []string{topID, replyBID}, wireListCommentIDs(t, authorRouter, postID.String()))
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// 3) Reply author deletes the second reply → 200, then the repeat is
	//    idempotent → still 200; list collapses to the top-level comment.
	wDelB := performWireDeleteComment(t, otherRouter, replyBID)
	require.Equal(t, http.StatusOK, wDelB.Code, "body=%s", wDelB.Body.String())
	wRepeat := performWireDeleteComment(t, otherRouter, replyBID)
	require.Equal(t, http.StatusOK, wRepeat.Code, "body=%s", wRepeat.Body.String())
	require.Equal(t, []string{topID}, wireListCommentIDs(t, authorRouter, postID.String()))
	require.Equal(t, 1, wireCommentCount(t, appDB, postID))

	// 4) Unknown reply id → same 404 sentinel contract as top-level rows.
	wMissing := performWireDeleteComment(t, otherRouter, uuid.NewString())
	require.Equal(t, http.StatusNotFound, wMissing.Code, "body=%s", wMissing.Body.String())
}
