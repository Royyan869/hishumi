package http

import (
	"context"
	"encoding/json"
	"errors"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/response"
	social "github.com/hishumi/backend/internal/social/graph"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// Unit doubles for FollowUser error mapping. Interface embedding keeps the
// stubs minimal; unimplemented methods panic if reached, which fails loudly.
// Names are prefixed to avoid colliding with integration-tagged helpers
// (mockOutbox / newFollowGin) when -tags integration is set.

type followErrStubTx struct{ db.Tx }

type followErrStubTransactor struct{ tx db.Tx }

func (t *followErrStubTransactor) WithTx(ctx context.Context, fn func(db.Tx) error) error {
	return fn(t.tx)
}

type followErrStubRepo struct {
	social.SocialRepository
	existsBlock     bool
	existsBlockErr  error
	existsMuted     bool
	insertFollowErr error
	// existsFollowPairs keys follow edges by (follower, following) order so
	// directional lookups (A→B vs B→A) can be stubbed independently.
	existsFollowPairs map[[2]uuid.UUID]bool
}

func (r *followErrStubRepo) AcquireFollowLock(ctx context.Context, tx interface{}, a, b uuid.UUID) error {
	return nil
}

func (r *followErrStubRepo) ExistsBlock(ctx context.Context, tx interface{}, a, b uuid.UUID) (bool, error) {
	return r.existsBlock, r.existsBlockErr
}

func (r *followErrStubRepo) InsertFollow(ctx context.Context, tx interface{}, fid, tid uuid.UUID) error {
	return r.insertFollowErr
}

func (r *followErrStubRepo) ExistsFollow(ctx context.Context, tx interface{}, fid, tid uuid.UUID) (bool, error) {
	return r.existsFollowPairs[[2]uuid.UUID{fid, tid}], nil
}

func (r *followErrStubRepo) ExistsMute(ctx context.Context, tx interface{}, mid, tid uuid.UUID) (bool, error) {
	return r.existsMuted, nil
}

func (r *followErrStubRepo) ListFollowers(ctx context.Context, tx interface{}, userID uuid.UUID, limit int, cursor *social.FollowCursor) ([]social.FollowEdge, error) {
	return nil, nil
}

func (r *followErrStubRepo) ListFollowing(ctx context.Context, tx interface{}, userID uuid.UUID, limit int, cursor *social.FollowCursor) ([]social.FollowEdge, error) {
	return nil, nil
}

type followErrStubOutbox struct{}

func (followErrStubOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	return nil
}

func newFollowErrHandler(repo social.SocialRepository) *FollowHandler {
	svc := socialApp.NewSocialService(&followErrStubTransactor{tx: followErrStubTx{}}, repo, followErrStubOutbox{})
	return NewFollowHandler(svc, nil, zap.NewNop())
}

func newFollowErrGin(method, path, paramKey, paramVal string, actor uuid.UUID) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, _ := http.NewRequest(method, path, nil)
	c.Request = req
	c.Params = gin.Params{{Key: paramKey, Value: paramVal}}
	c.Set("user_id", actor)
	return c, w
}

func TestFollowUser_ErrorMapping(t *testing.T) {
	actor := uuid.New()
	target := uuid.New()

	t.Run("block denial maps to 403 FORBIDDEN via typed error", func(t *testing.T) {
		handler := newFollowErrHandler(&followErrStubRepo{existsBlock: true})
		c, w := newFollowErrGin("POST", "/api/v1/users/"+target.String()+"/follow", "id", target.String(), actor)

		handler.FollowUser(c)

		assert.Equal(t, http.StatusForbidden, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, "FORBIDDEN", body["error"].(map[string]any)["code"])
	})

	t.Run("FK violation maps to 404 USER_NOT_FOUND", func(t *testing.T) {
		repo := &followErrStubRepo{
			insertFollowErr: &pgconn.PgError{Code: "23503", Message: "user_follows_following_id_fkey"},
		}
		handler := newFollowErrHandler(repo)
		c, w := newFollowErrGin("POST", "/api/v1/users/"+target.String()+"/follow", "id", target.String(), actor)

		handler.FollowUser(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, response.ErrCodeUserNotFound, body["error"].(map[string]any)["code"])
	})

	t.Run("unrelated database error stays 500, never 404", func(t *testing.T) {
		repo := &followErrStubRepo{
			insertFollowErr: errors.New("connection reset by peer"),
		}
		handler := newFollowErrHandler(repo)
		c, w := newFollowErrGin("POST", "/api/v1/users/"+target.String()+"/follow", "id", target.String(), actor)

		handler.FollowUser(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, "INTERNAL_SERVER_ERROR", body["error"].(map[string]any)["code"])
	})

	t.Run("unique violation stays 500, never 404", func(t *testing.T) {
		repo := &followErrStubRepo{
			insertFollowErr: &pgconn.PgError{Code: "23505", Message: "duplicate key"},
		}
		handler := newFollowErrHandler(repo)
		c, w := newFollowErrGin("POST", "/api/v1/users/"+target.String()+"/follow", "id", target.String(), actor)

		handler.FollowUser(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("successful follow response is unchanged", func(t *testing.T) {
		handler := newFollowErrHandler(&followErrStubRepo{})
		c, w := newFollowErrGin("POST", "/api/v1/users/"+target.String()+"/follow", "id", target.String(), actor)

		handler.FollowUser(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, true, body["success"])
		assert.Equal(t, "User followed successfully", body["message"])
		data := body["data"].(map[string]any)
		assert.Equal(t, target.String(), data["user_id"])
	})
}

func TestGetFollowStatus_CanonicalWireKeys(t *testing.T) {
	actor := uuid.New()
	target := uuid.New()

	repo := &followErrStubRepo{
		// Viewer follows target; target does NOT follow viewer.
		existsFollowPairs: map[[2]uuid.UUID]bool{
			{actor, target}: true,
		},
		existsBlock: false,
		existsMuted: false,
	}
	handler := newFollowErrHandler(repo)
	c, w := newFollowErrGin("GET", "/api/v1/follows/status/"+target.String(), "userId", target.String(), actor)

	handler.GetFollowStatus(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, true, body["success"])
	data := body["data"].(map[string]any)

	// Canonical backend wire keys (Owner decision: backend is authority).
	assert.Equal(t, true, data["following"])
	assert.Equal(t, false, data["followed_by"])
	assert.Equal(t, false, data["mutual"])
	assert.Equal(t, false, data["blocked"])
	assert.Equal(t, false, data["muted"])

	// Negative proof: legacy mobile-only keys must not appear.
	assert.NotContains(t, data, "is_following")
	assert.NotContains(t, data, "is_followed_by")
	assert.NotContains(t, data, "is_mutual")
}

// Ensure the stub transactor actually executes the service callback (no
// silent short-circuit that would hide repository errors).
func TestFollowErrStubTransactor_ExecutesCallback(t *testing.T) {
	called := false
	tr := &followErrStubTransactor{tx: followErrStubTx{}}
	err := tr.WithTx(context.Background(), func(tx db.Tx) error {
		called = true
		_, ok := tx.(followErrStubTx)
		assert.True(t, ok)
		return nil
	})
	require.NoError(t, err)
	assert.True(t, called)
}
