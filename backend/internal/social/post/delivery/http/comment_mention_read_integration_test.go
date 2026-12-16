//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func newCommentMentionReadRouter(handler *CommentHandler, viewerID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", viewerID)
		c.Next()
	})
	router.POST("/posts/:id/comments", handler.CreateComment)
	router.PUT("/comments/:id", handler.UpdateComment)
	router.GET("/posts/:id/comments", handler.ListComments)
	return router
}

type commentEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
}

func decodeCommentResponse(t *testing.T, w *httptest.ResponseRecorder) postapp.CommentResponse {
	t.Helper()
	var env commentEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	var resp postapp.CommentResponse
	require.NoError(t, json.Unmarshal(env.Data, &resp))
	return resp
}

func decodeCommentList(t *testing.T, w *httptest.ResponseRecorder) ([]postapp.CommentResponse, string) {
	t.Helper()
	var env commentEnvelope
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	var payload struct {
		Comments   []postapp.CommentResponse `json:"comments"`
		NextCursor string                    `json:"next_cursor"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &payload))
	return payload.Comments, payload.NextCursor
}

func mentionWireRows(resp postapp.CommentResponse) []postapp.MentionOccurrenceResponse {
	return resp.Mentions
}

func TestCommentMentionRead_CreateAndUpdateResponseCarryMentions(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "read-create-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "read-create-commenter-"+uuid.NewString())
	userA := seedCommentListHTTPUser(t, ctx, appDB, "read-create-a-"+uuid.NewString())
	userB := seedCommentListHTTPUser(t, ctx, appDB, "read-create-b-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionReadRouter(handler, commenterID)

	createResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @a dan @a",
		"mentions": []map[string]any{
			{"user_id": userA.String(), "start_offset": 4, "end_offset": 6},
			{"user_id": userA.String(), "start_offset": 12, "end_offset": 14},
		},
	})
	require.Equal(t, http.StatusCreated, createResponse.Code, "body=%s", createResponse.Body.String())
	created := decodeCommentResponse(t, createResponse)
	require.Len(t, mentionWireRows(created), 2, "create response must carry every occurrence")
	require.Equal(t, userA, mentionWireRows(created)[0].UserID)
	require.Equal(t, 4, mentionWireRows(created)[0].StartOffset)
	require.Equal(t, userA, mentionWireRows(created)[1].UserID)
	require.Equal(t, 12, mentionWireRows(created)[1].StartOffset)
	require.Equal(t, "active", derefString(mentionWireRows(created)[0].Lifecycle))
	require.NotEmpty(t, mentionWireRows(created)[0].Username)

	updateResponse := performCommentMentionRequest(t, router, http.MethodPut, "/comments/"+created.ID.String(), "", map[string]any{
		"body": "baru @a @b",
		"mentions": []map[string]any{
			{"user_id": userA.String(), "start_offset": 5, "end_offset": 7},
			{"user_id": userB.String(), "start_offset": 8, "end_offset": 10},
		},
	})
	require.Equal(t, http.StatusOK, updateResponse.Code, "body=%s", updateResponse.Body.String())
	updated := decodeCommentResponse(t, updateResponse)
	require.Len(t, mentionWireRows(updated), 2, "update response must carry the replaced occurrence set")
	require.Equal(t, userA, mentionWireRows(updated)[0].UserID)
	require.Equal(t, 5, mentionWireRows(updated)[0].StartOffset)
	require.Equal(t, userB, mentionWireRows(updated)[1].UserID)
	require.Equal(t, 8, mentionWireRows(updated)[1].StartOffset)

	bodyOnly := performCommentMentionRequest(t, router, http.MethodPut, "/comments/"+created.ID.String(), "", map[string]any{
		"body": "body saja",
	})
	require.Equal(t, http.StatusOK, bodyOnly.Code, "body=%s", bodyOnly.Body.String())
	kept := decodeCommentResponse(t, bodyOnly)
	require.Len(t, mentionWireRows(kept), 2, "body-only update response must still project the retained relation")
}

func TestCommentMentionRead_ListCarriesNestedReplyMentions(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "read-list-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "read-list-commenter-"+uuid.NewString())
	userA := seedCommentListHTTPUser(t, ctx, appDB, "read-list-a-"+uuid.NewString())
	userB := seedCommentListHTTPUser(t, ctx, appDB, "read-list-b-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionReadRouter(handler, commenterID)

	parentResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "parent @a",
		"mentions": []map[string]any{
			{"user_id": userA.String(), "start_offset": 7, "end_offset": 9},
		},
	})
	require.Equal(t, http.StatusCreated, parentResponse.Code, "body=%s", parentResponse.Body.String())
	parent := decodeCommentResponse(t, parentResponse)

	replyResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body":      "reply @b",
		"parent_id": parent.ID.String(),
		"mentions": []map[string]any{
			{"user_id": userB.String(), "start_offset": 6, "end_offset": 8},
		},
	})
	require.Equal(t, http.StatusCreated, replyResponse.Code, "body=%s", replyResponse.Body.String())
	reply := decodeCommentResponse(t, replyResponse)

	listResponse := performCommentMentionRequest(t, router, http.MethodGet, "/posts/"+postID.String()+"/comments?limit=20", "", nil)
	require.Equal(t, http.StatusOK, listResponse.Code, "body=%s", listResponse.Body.String())
	comments, _ := decodeCommentList(t, listResponse)
	require.Len(t, comments, 2)

	byID := map[uuid.UUID]postapp.CommentResponse{}
	for _, comment := range comments {
		byID[comment.ID] = comment
	}
	require.Len(t, mentionWireRows(byID[parent.ID]), 1)
	require.Equal(t, userA, mentionWireRows(byID[parent.ID])[0].UserID)
	require.Len(t, mentionWireRows(byID[reply.ID]), 1)
	require.Equal(t, userB, mentionWireRows(byID[reply.ID])[0].UserID)
	require.NotNil(t, byID[reply.ID].ParentID)
	require.Equal(t, parent.ID, *byID[reply.ID].ParentID, "nested reply keeps its parent identity alongside mentions")
}

func TestCommentMentionRead_UnavailableAndRemovedStayProjected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "read-lifecycle-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "read-lifecycle-commenter-"+uuid.NewString())
	suspendedID := seedCommentListHTTPUser(t, ctx, appDB, "read-suspended-"+uuid.NewString())
	removedID := seedCommentListHTTPUser(t, ctx, appDB, "read-removed-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionReadRouter(handler, commenterID)

	createResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @suspended @removed",
		"mentions": []map[string]any{
			{"user_id": suspendedID.String(), "start_offset": 4, "end_offset": 14},
			{"user_id": removedID.String(), "start_offset": 15, "end_offset": 23},
		},
	})
	require.Equal(t, http.StatusCreated, createResponse.Code, "body=%s", createResponse.Body.String())

	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET account_status = 'suspended' WHERE id = $1`, suspendedID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE users SET deleted_at = NOW() WHERE id = $1`, removedID)
		return err
	}))

	listResponse := performCommentMentionRequest(t, router, http.MethodGet, "/posts/"+postID.String()+"/comments?limit=20", "", nil)
	require.Equal(t, http.StatusOK, listResponse.Code, "body=%s", listResponse.Body.String())
	comments, _ := decodeCommentList(t, listResponse)
	require.Len(t, comments, 1)
	mentions := mentionWireRows(comments[0])
	require.Len(t, mentions, 2, "unavailable/removed users stay in the relation and projection")

	require.Equal(t, suspendedID, mentions[0].UserID)
	require.Equal(t, "unavailable", derefString(mentions[0].Lifecycle))
	require.Nil(t, mentions[0].AvatarURL, "non-active mention avatar must be suppressed")

	require.Equal(t, removedID, mentions[1].UserID)
	require.Equal(t, "removed", derefString(mentions[1].Lifecycle))
	require.Nil(t, mentions[1].AvatarURL, "removed mention avatar must be suppressed")
}

func TestCommentMentionRead_PaginationKeepsMentions(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "read-page-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "read-page-commenter-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionReadRouter(handler, commenterID)

	var createdIDs []uuid.UUID
	for i := 0; i < 3; i++ {
		target := seedCommentListHTTPUser(t, ctx, appDB, "read-page-target-"+uuid.NewString())
		body := "page @target"
		response := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
			"body": body,
			"mentions": []map[string]any{
				{"user_id": target.String(), "start_offset": 5, "end_offset": 12},
			},
		})
		require.Equal(t, http.StatusCreated, response.Code, "body=%s", response.Body.String())
		createdIDs = append(createdIDs, decodeCommentResponse(t, response).ID)
	}

	firstPage := performCommentMentionRequest(t, router, http.MethodGet, "/posts/"+postID.String()+"/comments?limit=2", "", nil)
	require.Equal(t, http.StatusOK, firstPage.Code, "body=%s", firstPage.Body.String())
	pageOne, cursor := decodeCommentList(t, firstPage)
	require.Len(t, pageOne, 2)
	require.NotEmpty(t, cursor, "a second page must be advertised")
	for _, comment := range pageOne {
		require.Len(t, mentionWireRows(comment), 1, "page 1 comment must carry its mention")
	}

	secondPage := performCommentMentionRequest(t, router, http.MethodGet, "/posts/"+postID.String()+"/comments?limit=2&cursor="+url.QueryEscape(cursor), "", nil)
	require.Equal(t, http.StatusOK, secondPage.Code, "body=%s", secondPage.Body.String())
	pageTwo, _ := decodeCommentList(t, secondPage)
	require.Len(t, pageTwo, 1)
	require.Len(t, mentionWireRows(pageTwo[0]), 1, "page 2 comment must carry its mention")

	seen := map[uuid.UUID]bool{}
	for _, comment := range append(pageOne, pageTwo...) {
		seen[comment.ID] = true
	}
	for _, id := range createdIDs {
		require.True(t, seen[id], "paginated read must cover every created comment")
	}
}

func measureMentionedPageQueryCount(t *testing.T, commentCount int) int64 {
	t.Helper()
	env := newQcEnv(t)
	defer env.cleanup()

	author := env.seedUser("qc-mention-author-" + uuid.NewString())
	mentioned := env.seedUser("qc-mention-target-" + uuid.NewString())
	postID := env.seedPost(author)
	for i := 0; i < commentCount; i++ {
		commentID := env.seedNormalComment(author, postID)
		require.NoError(t, env.appDB.WithTx(env.ctx, func(tx db.Tx) error {
			_, err := tx.Exec(env.ctx, `
				INSERT INTO mention_occurrences (id, comment_id, user_id, start_offset, end_offset)
				VALUES ($1, $2, $3, $4, $5)
			`, uuid.New(), commentID, mentioned, 0, 5)
			return err
		}))
	}

	env.tracer.reset()
	w := env.listComments(postID, author)
	require.Equal(t, http.StatusOK, w.Code, "body=%s", w.Body.String())
	require.NotEmpty(t, w.Body.String())
	return env.tracer.value()
}

func TestCommentMentionRead_NoNPlusOneBatch(t *testing.T) {
	one := measureMentionedPageQueryCount(t, 1)
	twenty := measureMentionedPageQueryCount(t, 20)
	t.Logf("mention list query count: 1-comment=%d 20-comments=%d", one, twenty)
	require.Equal(t, one, twenty,
		"mention projection must be one batch query regardless of comment count")
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
