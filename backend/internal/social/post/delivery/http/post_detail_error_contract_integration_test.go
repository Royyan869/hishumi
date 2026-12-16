//go:build integration

package http

// Real-PostgreSQL proof of the canonical error contract for
// GET /api/v1/posts/:id, exercised through the REAL handler → service →
// repository:
//
//   - missing id             -> 404 (repository NO-ROWS → entity.ErrPostNotFound)
//   - non-visible content    -> 404 (non-leaking; same canonical sentinel)
//   - infrastructure failure -> 5xx (closed, isolated pool; NEVER 404)
//   - visible content        -> 200
//
// The not-found cases drive the REAL repository, proving the typed
// pgx.ErrNoRows → entity.ErrPostNotFound classification end to end. The
// infrastructure case uses an isolated closed pool so it never touches a shared
// database.

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	postapp "github.com/hishumi/backend/internal/social/post/application"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestGetPostDetail_ErrorContract_RealDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	t.Run("missing id -> 404", func(t *testing.T) {
		w := getPostAsViewer(t, handler, uuid.New(), uuid.Nil)
		require.Equal(t, http.StatusNotFound, w.Code,
			"a missing content row must be a non-leaking 404")
		require.Contains(t, w.Body.String(), "Post not found")
	})

	t.Run("non-visible content -> 404", func(t *testing.T) {
		author := seedCommentListHTTPUser(t, ctx, appDB, "errcontract-author")
		stranger := seedCommentListHTTPUser(t, ctx, appDB, "errcontract-stranger")
		privatePost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPrivate, false)

		w := getPostAsViewer(t, handler, privatePost, stranger)
		require.Equal(t, http.StatusNotFound, w.Code,
			"a private content must be hidden from a non-owner even when is_hidden = false")
	})

	t.Run("visible content -> 200", func(t *testing.T) {
		author := seedCommentListHTTPUser(t, ctx, appDB, "errcontract-author2")
		publicPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)

		w := getPostAsViewer(t, handler, publicPost, uuid.Nil)
		require.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("infrastructure failure -> 5xx (not 404)", func(t *testing.T) {
		badHandler := NewPostHandler(
			postapp.NewPostService(nil, nil, nil, nil, nil),
			nil, closedPoolDB(t), zap.NewNop(), nil,
		)
		w := getPostAsViewer(t, badHandler, uuid.New(), uuid.Nil)
		require.Equal(t, http.StatusInternalServerError, w.Code)
		require.NotEqual(t, http.StatusNotFound, w.Code,
			"an infrastructure failure must never be reported as a 404")
	})
}
