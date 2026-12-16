//go:build integration

package http

// PASS 9 closure — runtime proof of the canonical Content idempotency contract
// split (owner decision, locked):
//
//	PUT  /api/v1/posts/:id  → NO application-level idempotency, NO Idempotency-Key
//	POST /api/v1/posts      → Idempotency-Key REQUIRED, idempotency enforced
//
// This is the executable counterpart to the static removal of the obsolete PUT
// header requirement in post_handler.go (UpdatePost). It fails if a PUT
// key requirement, a key-derived replay, or a key-derived conflict is ever
// reintroduced, or if POST /posts loses its mandatory key.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// putUpdate drives handler.UpdatePost directly. key == "" omits the
// Idempotency-Key header entirely (the keyless canonical path).
func putUpdate(t *testing.T, handler *PostHandler, postID, userID uuid.UUID, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: postID.String()}}
	c.Set("user_id", userID)
	handler.UpdatePost(c)
	return w
}

func TestPostIdempotencyContract_UpdateKeyless_CreateRequiresKey(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)
	userID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx,
			tx,
			userID,
			uuid.NewString(),
			"original caption",
			postentity.VisibilityPublic,
			nil,
			nil, nil,
			nil,
			nil,
			nil,
			nil)
		if err != nil {
			return err
		}
		postID = post.ID
		return nil
	}))

	readCaption := func() string {
		var caption string
		require.NoError(t, tdb.Pool().QueryRow(ctx,
			`SELECT COALESCE(caption, '') FROM posts WHERE id = $1`, postID,
		).Scan(&caption))
		return caption
	}

	// PUT requires no Idempotency-Key: a keyless update is accepted and persisted.
	t.Run("PUT without Idempotency-Key succeeds", func(t *testing.T) {
		w := putUpdate(t, handler, postID, userID, "", `{"caption":"updated without key"}`)
		require.Equal(t, http.StatusOK, w.Code,
			"PUT must succeed without Idempotency-Key (no update idempotency contract)")
		require.Equal(t, "updated without key", readCaption())
	})

	// A supplied key is inert: no consumption, no replay, no conflict.
	t.Run("PUT ignores a supplied Idempotency-Key (no replay/conflict)", func(t *testing.T) {
		w := putUpdate(t, handler, postID, userID, "update-key-1", `{"caption":"updated with key"}`)
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "updated with key", readCaption())

		// Same key replayed with a DIFFERENT payload — must NOT 409, unlike create.
		w = putUpdate(t, handler, postID, userID, "update-key-1", `{"caption":"replayed same key"}`)
		require.Equal(t, http.StatusOK, w.Code,
			"reusing an Idempotency-Key on PUT must not raise an idempotency conflict")
		require.Equal(t, "replayed same key", readCaption())
	})

	// POST /posts keeps its mandatory key (protected create contract).
	t.Run("POST create without Idempotency-Key is rejected", func(t *testing.T) {
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/posts",
			strings.NewReader(`{"caption":"create without key"}`))
		req.Header.Set("Content-Type", "application/json")
		c.Request = req
		c.Set("user_id", userID)

		handler.CreatePost(c)

		require.Equal(t, http.StatusBadRequest, w.Code,
			"POST /posts must still require Idempotency-Key")
		require.Contains(t, w.Body.String(), "Idempotency-Key header required")
	})
}
