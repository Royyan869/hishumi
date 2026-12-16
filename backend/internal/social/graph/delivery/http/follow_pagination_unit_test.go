package http

import (
	"encoding/json"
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

func TestFollowCursorCodec_RoundTrip(t *testing.T) {
	edge := social.FollowEdge{
		UserID:    uuid.New(),
		CreatedAt: time.Date(2026, 10, 17, 12, 30, 45, 123456000, time.UTC),
	}

	encoded := encodeFollowCursor(edge)
	// Opaque to clients: not the raw timestamp/uuid pair.
	assert.NotContains(t, encoded, edge.UserID.String())
	assert.NotContains(t, encoded, "2026-10-17")

	decoded, err := decodeFollowCursor(encoded)
	require.NoError(t, err)
	assert.Equal(t, edge.UserID, decoded.UserID)
	assert.True(t, edge.CreatedAt.Equal(decoded.CreatedAt),
		"roundtrip must preserve the exact timestamp")
}

func TestFollowCursorCodec_Malformed(t *testing.T) {
	for _, raw := range []string{
		"",
		"not-base64!!",
		"bm90LWpzb24",  // base64("not-json")
		"eyJhIjoxfQ",   // base64('{"a":1}') — missing fields
		"b25seS11dWlk", // base64("only-uuid")
	} {
		_, err := decodeFollowCursor(raw)
		assert.Error(t, err, "cursor %q must not decode", raw)
	}
}

func TestSplitFollowEdges(t *testing.T) {
	edge := func(i int) social.FollowEdge {
		return social.FollowEdge{
			UserID:    uuid.New(),
			CreatedAt: time.Now().UTC().Add(-time.Duration(i) * time.Minute),
		}
	}

	t.Run("fewer than limit: no next cursor", func(t *testing.T) {
		edges := []social.FollowEdge{edge(0), edge(1)}
		page, next := splitFollowEdges(edges, 20)
		assert.Len(t, page, 2)
		assert.Nil(t, next)
	})

	t.Run("exactly limit with no extra row: no next cursor", func(t *testing.T) {
		edges := []social.FollowEdge{edge(0), edge(1)}
		page, next := splitFollowEdges(edges, 2)
		assert.Len(t, page, 2)
		assert.Nil(t, next)
	})

	t.Run("limit+1 fetched: trims page and cursor points at last delivered edge", func(t *testing.T) {
		edges := []social.FollowEdge{edge(0), edge(1), edge(2)}
		page, next := splitFollowEdges(edges, 2)
		require.Len(t, page, 2)
		require.NotNil(t, next)

		decoded, err := decodeFollowCursor(*next)
		require.NoError(t, err)
		assert.Equal(t, page[1].UserID, decoded.UserID,
			"next cursor must reference the LAST item actually delivered")
		assert.True(t, page[1].CreatedAt.Equal(decoded.CreatedAt))
	})
}

func TestListFollowers_EmptyPage_ReturnsNullNextCursor(t *testing.T) {
	handler := newFollowErrHandler(&followErrStubRepo{})
	actor := uuid.New()
	target := uuid.New()
	c, w := newFollowErrGin("GET", "/api/v1/users/"+target.String()+"/followers", "id", target.String(), actor)

	handler.ListFollowers(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	assert.Equal(t, float64(20), data["limit"])
	assert.Nil(t, data["next_cursor"], "last page must carry next_cursor:null")
	assert.IsType(t, []any{}, data["followers"])
}

func TestListFollowing_EmptyPage_ReturnsNullNextCursor(t *testing.T) {
	handler := newFollowErrHandler(&followErrStubRepo{})
	actor := uuid.New()
	target := uuid.New()
	c, w := newFollowErrGin("GET", "/api/v1/users/"+target.String()+"/following", "id", target.String(), actor)

	handler.ListFollowing(c)

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	data := body["data"].(map[string]any)
	assert.Equal(t, float64(20), data["limit"])
	assert.Nil(t, data["next_cursor"])
	assert.IsType(t, []any{}, data["following"])
}

func TestListFollowers_MalformedCursor_Returns400(t *testing.T) {
	handler := newFollowErrHandler(&followErrStubRepo{})
	actor := uuid.New()
	target := uuid.New()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req, _ := http.NewRequest("GET", "/api/v1/users/"+target.String()+"/followers?cursor=garbage!!", nil)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: target.String()}}
	c.Set("user_id", actor)

	handler.ListFollowers(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "BAD_REQUEST", body["error"].(map[string]any)["code"])
}
