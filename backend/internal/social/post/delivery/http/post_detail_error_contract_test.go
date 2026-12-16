package http

// Error-contract proof for `GET /api/v1/posts/:id` at the HTTP boundary.
//
// These cases are deliberately database-free and deterministic: the
// infrastructure-failure case drives BeginTx against a CLOSED, isolated pool
// (never a shared database), so the handler's classification can be proven
// without any running Postgres.
//
//   - invalid id            -> 400
//   - infrastructure failure -> 500 (NEVER a non-leaking 404)
//
// The not-found -> 404 and success -> 200 halves are proven against a real
// database by the existing integration suites (see
// content_access_visibility_matrix_integration_test.go), which exercise the
// same handler over the canonical sentinel.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	postapp "github.com/hishumi/backend/internal/social/post/application"
	appdb "github.com/hishumi/backend/pkg/db"
)

// closedPoolDB returns a *db.DB whose pool is already closed, so BeginTx fails
// deterministically. It opens no connection and touches no shared database.
func closedPoolDB(t *testing.T) *appdb.DB {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://hishumi:hishumi@127.0.0.1:5432/hishumi_test")
	require.NoError(t, err)
	pool.Close()
	return appdb.NewFromPool(pool)
}

func postHandlerWithDB(t *testing.T, db *appdb.DB) *PostHandler {
	t.Helper()
	// The service is never reached on the invalid-id / closed-pool paths, so a
	// nil-repo service is sufficient and keeps this proof database-free.
	return NewPostHandler(postapp.NewPostService(nil, nil, nil, nil, nil), nil, db, zap.NewNop(), nil)
}

func invokeGetPost(t *testing.T, h *PostHandler, id string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+id, nil)
	c.Params = gin.Params{{Key: "id", Value: id}}
	h.GetPost(c)
	return w
}

func TestGetPost_InvalidID_Returns400(t *testing.T) {
	h := postHandlerWithDB(t, closedPoolDB(t))

	w := invokeGetPost(t, h, "not-a-uuid")

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetPost_InfrastructureFailure_Returns5xx_Not404(t *testing.T) {
	h := postHandlerWithDB(t, closedPoolDB(t))

	w := invokeGetPost(t, h, uuid.NewString())

	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.NotEqual(t, http.StatusNotFound, w.Code,
		"an infrastructure failure must never be reported as a non-leaking 404")

	var body struct {
		Success bool `json:"success"`
		Error   struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.False(t, body.Success)
	require.NotEqual(t, "NOT_FOUND", body.Error.Code)
}
