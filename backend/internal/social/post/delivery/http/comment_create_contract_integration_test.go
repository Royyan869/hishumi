//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func performCreateNormalComment(
	t *testing.T,
	router *gin.Engine,
	postID uuid.UUID,
	payload map[string]any,
	key string,
) *httptest.ResponseRecorder {
	t.Helper()

	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/posts/"+postID.String()+"/comments", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func seedCommentCreateContractPost(t *testing.T) (*db.DB, context.Context, *CommentHandler, uuid.UUID) {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	appDB := db.NewFromPool(tdb.Pool())
	ctx := context.Background()
	author := seedCommentListHTTPUser(t, ctx, appDB, "create-contract-author-"+uuid.NewString())
	handler := newCommentCommerceWireHandler(appDB)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, author)
	return appDB, ctx, handler, postID
}

func TestCommentCreate_TextOnly_Persists(t *testing.T) {
	appDB, ctx, handler, postID := seedCommentCreateContractPost(t)
	author := seedCommentListHTTPUser(t, ctx, appDB, "text-only-author")
	router := newCommentWireRouter(handler, author)

	w := performCreateNormalComment(t, router, postID, map[string]any{"body": "text only"}, "text-only-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 0, countCommentMediaRows(t, ctx, appDB, postID))
}

func TestCommentCreate_MediaOnly_Persists(t *testing.T) {
	appDB, ctx, handler, postID := seedCommentCreateContractPost(t)
	author := seedCommentListHTTPUser(t, ctx, appDB, "media-only-author")
	router := newCommentWireRouter(handler, author)

	w := performCreateNormalComment(t, router, postID, map[string]any{
		"body": "",
		"media": []map[string]any{{
			"storage_key": "images/content/media-only.jpg",
			"media_url":   "https://cdn.example.test/images/content/media-only.jpg",
			"media_type":  "image",
			"position":    0,
		}},
	}, "media-only-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommentMediaRows(t, ctx, appDB, postID))
}

func TestCommentCreate_TextAndMedia_Persists(t *testing.T) {
	appDB, ctx, handler, postID := seedCommentCreateContractPost(t)
	author := seedCommentListHTTPUser(t, ctx, appDB, "text-media-author")
	router := newCommentWireRouter(handler, author)

	w := performCreateNormalComment(t, router, postID, map[string]any{
		"body": "text and media",
		"media": []map[string]any{{
			"storage_key": "images/content/text-media.jpg",
			"media_url":   "https://cdn.example.test/images/content/text-media.jpg",
			"media_type":  "image",
			"position":    0,
		}},
	}, "text-media-key")

	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
	require.Equal(t, 1, countCommentMediaRows(t, ctx, appDB, postID))
}

// Simulates the "server persisted the row but the response was lost" case:
// the exact same request + key is replayed and must return the SAME comment,
// without inserting a second row.
func TestCommentCreate_SameIdempotencyKey_DoesNotDuplicate(t *testing.T) {
	appDB, ctx, handler, postID := seedCommentCreateContractPost(t)
	author := seedCommentListHTTPUser(t, ctx, appDB, "idem-author")
	router := newCommentWireRouter(handler, author)

	payload := map[string]any{"body": "retry me"}
	first := performCreateNormalComment(t, router, postID, payload, "idem-key")
	require.Equal(t, http.StatusCreated, first.Code, "body=%s", first.Body.String())

	second := performCreateNormalComment(t, router, postID, payload, "idem-key")
	require.Equal(t, http.StatusCreated, second.Code, "body=%s", second.Body.String())

	firstData := decodeWireCreateResponse(t, first)
	secondData := decodeWireCreateResponse(t, second)
	require.Equal(t, firstData["id"], secondData["id"], "replay must return the existing comment")
	require.Equal(t, 1, countCommentsForPost(t, ctx, appDB, postID))
}
