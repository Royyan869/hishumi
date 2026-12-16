package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	social "github.com/hishumi/backend/internal/social/graph"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Actor/target separation tests for GetAdminUserBlockedUsers
// (GET /api/v1/admin/users/:id/blocks).
//
// The stub records which user ID reaches SocialService.ListBlocked so the
// tests prove the TARGET (:id) is queried — never the actor (admin) —
// rather than only asserting HTTP 200.

// Names are prefixed to avoid colliding with helpers in
// follow_handler_error_mapping_test.go (same package).

type adminBlocksStubRepo struct {
	social.SocialRepository
	byUser    map[uuid.UUID][]uuid.UUID
	gotUserID uuid.UUID
	gotLimit  int
	gotCursor *time.Time
	err       error
}

func (r *adminBlocksStubRepo) ListBlocked(ctx context.Context, tx interface{}, userID uuid.UUID, limit int, cursor *time.Time) ([]uuid.UUID, error) {
	r.gotUserID = userID
	r.gotLimit = limit
	r.gotCursor = cursor
	if r.err != nil {
		return nil, r.err
	}
	return r.byUser[userID], nil
}

func newAdminBlocksGin(targetID string, actor *uuid.UUID, rawQuery string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	path := "/api/v1/admin/users/" + targetID + "/blocks"
	if rawQuery != "" {
		path += "?" + rawQuery
	}
	req, _ := http.NewRequest(http.MethodGet, path, nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: targetID}}
	if actor != nil {
		c.Set("user_id", *actor)
	}
	return c, w
}

type adminBlocksBody struct {
	Success bool `json:"success"`
	Data    struct {
		Blocked []string `json:"blocked"`
		Limit   int      `json:"limit"`
	} `json:"data"`
}

func decodeAdminBlocksBody(t *testing.T, w *httptest.ResponseRecorder) adminBlocksBody {
	t.Helper()
	var body adminBlocksBody
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	return body
}

func TestGetAdminUserBlockedUsers_ActorTargetSeparation(t *testing.T) {
	admin := uuid.New()
	userX := uuid.New()
	userY := uuid.New()
	adminBlockedA := uuid.New()
	adminBlockedB := uuid.New()
	xBlocked := uuid.New()
	yBlocked := uuid.New()

	repo := &adminBlocksStubRepo{
		byUser: map[uuid.UUID][]uuid.UUID{
			admin: {adminBlockedA, adminBlockedB},
			userX: {xBlocked},
			userY: {yBlocked},
		},
	}
	handler := newFollowErrHandler(repo)

	t.Run("admin requests X returns X list, not admin list", func(t *testing.T) {
		c, w := newAdminBlocksGin(userX.String(), &admin, "")

		handler.GetAdminUserBlockedUsers(c)

		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, userX, repo.gotUserID, "ListBlocked must receive the :id target, not the actor")
		body := decodeAdminBlocksBody(t, w)
		assert.True(t, body.Success)
		assert.Equal(t, []string{xBlocked.String()}, body.Data.Blocked)
		assert.NotContains(t, body.Data.Blocked, adminBlockedA.String())
		assert.NotContains(t, body.Data.Blocked, adminBlockedB.String())
	})

	t.Run("same admin requests Y returns Y list", func(t *testing.T) {
		c, w := newAdminBlocksGin(userY.String(), &admin, "")

		handler.GetAdminUserBlockedUsers(c)

		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, userY, repo.gotUserID)
		body := decodeAdminBlocksBody(t, w)
		assert.Equal(t, []string{yBlocked.String()}, body.Data.Blocked)
	})

	t.Run("admin requesting self returns own list", func(t *testing.T) {
		c, w := newAdminBlocksGin(admin.String(), &admin, "")

		handler.GetAdminUserBlockedUsers(c)

		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, admin, repo.gotUserID)
		body := decodeAdminBlocksBody(t, w)
		assert.Len(t, body.Data.Blocked, 2)
	})
}

func TestGetAdminUserBlockedUsers_Pagination(t *testing.T) {
	admin := uuid.New()
	userX := uuid.New()
	repo := &adminBlocksStubRepo{byUser: map[uuid.UUID][]uuid.UUID{userX: {uuid.New()}}}
	handler := newFollowErrHandler(repo)

	t.Run("limit is forwarded to ListBlocked and echoed", func(t *testing.T) {
		c, w := newAdminBlocksGin(userX.String(), &admin, "limit=1")

		handler.GetAdminUserBlockedUsers(c)

		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, 1, repo.gotLimit)
		assert.Equal(t, 1, decodeAdminBlocksBody(t, w).Data.Limit)
	})

	t.Run("valid cursor is forwarded", func(t *testing.T) {
		cursor := time.Now().UTC().Truncate(time.Second)
		c, w := newAdminBlocksGin(userX.String(), &admin, "cursor="+cursor.Format(time.RFC3339))

		handler.GetAdminUserBlockedUsers(c)

		require.Equal(t, http.StatusOK, w.Code)
		require.NotNil(t, repo.gotCursor)
		assert.True(t, repo.gotCursor.Equal(cursor))
	})

	t.Run("invalid cursor is ignored, matching self endpoint behavior", func(t *testing.T) {
		c, w := newAdminBlocksGin(userX.String(), &admin, "cursor=not-a-time")

		handler.GetAdminUserBlockedUsers(c)

		require.Equal(t, http.StatusOK, w.Code)
		assert.Nil(t, repo.gotCursor)
	})
}

func TestGetAdminUserBlockedUsers_Negative(t *testing.T) {
	admin := uuid.New()
	userX := uuid.New()

	t.Run("invalid target UUID is rejected", func(t *testing.T) {
		repo := &adminBlocksStubRepo{}
		handler := newFollowErrHandler(repo)
		c, w := newAdminBlocksGin("not-a-uuid", &admin, "")

		handler.GetAdminUserBlockedUsers(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, uuid.Nil, repo.gotUserID, "ListBlocked must not run on invalid target")
	})

	t.Run("missing authentication is rejected", func(t *testing.T) {
		repo := &adminBlocksStubRepo{}
		handler := newFollowErrHandler(repo)
		c, w := newAdminBlocksGin(userX.String(), nil, "")

		handler.GetAdminUserBlockedUsers(c)

		assert.Equal(t, http.StatusUnauthorized, w.Code)
		assert.Equal(t, uuid.Nil, repo.gotUserID)
	})

	t.Run("service error maps to 500", func(t *testing.T) {
		repo := &adminBlocksStubRepo{err: errors.New("db down")}
		handler := newFollowErrHandler(repo)
		c, w := newAdminBlocksGin(userX.String(), &admin, "")

		handler.GetAdminUserBlockedUsers(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		assert.Equal(t, userX, repo.gotUserID)
	})
}

// The self endpoint must keep using the authenticated user as its target.
func TestGetBlockedUsers_SelfEndpointUnchanged(t *testing.T) {
	admin := uuid.New()
	userX := uuid.New()
	repo := &adminBlocksStubRepo{byUser: map[uuid.UUID][]uuid.UUID{
		admin: {uuid.New()},
		userX: {uuid.New()},
	}}
	handler := newFollowErrHandler(repo)

	// Even with an :id route param present, the self handler reads context.
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/blocks", nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: userX.String()}}
	c.Set("user_id", admin)

	handler.GetBlockedUsers(c)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, admin, repo.gotUserID, "self endpoint must still query the authenticated user")
	body := decodeAdminBlocksBody(t, w)
	assert.Len(t, body.Data.Blocked, 1)
	assert.Equal(t, repo.byUser[admin][0].String(), body.Data.Blocked[0])
}
