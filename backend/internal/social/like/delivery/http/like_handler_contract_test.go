package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	likeentity "github.com/hishumi/backend/internal/social/like/entity"
	"github.com/stretchr/testify/require"
)

func bindToggleLikeRequest(t *testing.T, body string) (ToggleLikeRequest, error) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/likes/toggle", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req

	var parsed ToggleLikeRequest
	err := c.ShouldBindJSON(&parsed)
	return parsed, err
}

func TestToggleLikeRequest_BindingAcceptsOnlyCanonicalTargetTypes(t *testing.T) {
	t.Run("post is accepted", func(t *testing.T) {
		parsed, err := bindToggleLikeRequest(t, `{"target_id":"post-id","target_type":"post"}`)
		require.NoError(t, err)
		require.Equal(t, "post", parsed.TargetType)
		require.True(t, likeentity.IsValidTargetType(likeentity.TargetType(parsed.TargetType)))
	})

	t.Run("comment is accepted", func(t *testing.T) {
		parsed, err := bindToggleLikeRequest(t, `{"target_id":"comment-id","target_type":"comment"}`)
		require.NoError(t, err)
		require.Equal(t, "comment", parsed.TargetType)
		require.True(t, likeentity.IsValidTargetType(likeentity.TargetType(parsed.TargetType)))
	})

	t.Run("content is rejected", func(t *testing.T) {
		_, err := bindToggleLikeRequest(t, `{"target_id":"post-id","target_type":"content"}`)
		require.Error(t, err)
	})

	t.Run("unknown target type is rejected", func(t *testing.T) {
		_, err := bindToggleLikeRequest(t, `{"target_id":"post-id","target_type":"collection"}`)
		require.Error(t, err)
	})
}

func TestToggleLikeHandler_ContentAliasIsRejectedBeforeService(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/likes/toggle",
		strings.NewReader(`{"target_id":"`+uuid.New().String()+`","target_type":"content"}`),
	)
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	c.Set("user_id", uuid.New())

	// Nil services are intentional: the canonical contract must reject the
	// legacy alias before any service call can occur.
	handler := &LikeHandler{}
	handler.ToggleLike(c)

	require.Equal(t, http.StatusBadRequest, w.Code)

	var body struct {
		Success bool `json:"success"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.False(t, body.Success)
}

func TestGetLikeStatsHandler_ContentAliasIsRejectedBeforeDB(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/likes/stats?target_id="+uuid.New().String()+"&target_type=content",
		nil,
	)
	c.Request = req

	// Nil DB is intentional: the legacy alias must be rejected before the
	// handler opens a transaction.
	handler := &LikeHandler{}
	handler.GetLikeStats(c)

	require.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLikeStatsResponse_UsesCanonicalPostTargetType(t *testing.T) {
	encoded, err := json.Marshal(LikeStatsResponse{
		TargetID:   "post-id",
		TargetType: string(likeentity.TargetTypePost),
		Count:      1,
		IsLiked:    true,
	})
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	require.Equal(t, "post", decoded["target_type"])
}
