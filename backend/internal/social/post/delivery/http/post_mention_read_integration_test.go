//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	feedapp "github.com/hishumi/backend/internal/social/feed/application"
	feedhttp "github.com/hishumi/backend/internal/social/feed/delivery/http"
	feedrepo "github.com/hishumi/backend/internal/social/feed/infrastructure/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestPostDetailMentionRead_UsesCanonicalOccurrences(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	activeUser := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	suspendedUser := seedVisibilityHTTPUser(t, ctx, appDB, "suspended")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "@alice @bob @alice",
		[]postapp.MentionOccurrenceInput{
			{UserID: activeUser, StartOffset: 0, EndOffset: 6},
			{UserID: suspendedUser, StartOffset: 7, EndOffset: 11},
			{UserID: activeUser, StartOffset: 12, EndOffset: 18},
		},
		nil,
	)

	// Legacy-only fixture is impossible now: migration 000185 drops
	// post_mentioned_users, so only canonical occurrences can exist.
	w := getPostAsViewer(t, handler, postID, authorID)
	require.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Mentions []postapp.MentionOccurrenceResponse `json:"mentions"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	require.True(t, env.Success)

	mentions := env.Data.Mentions
	require.Len(t, mentions, 3, "every occurrence must survive, including repeated users")
	require.Equal(t, activeUser, mentions[0].UserID)
	require.Equal(t, 0, mentions[0].StartOffset)
	require.Equal(t, 6, mentions[0].EndOffset)
	require.Equal(t, suspendedUser, mentions[1].UserID)
	require.Equal(t, 7, mentions[1].StartOffset)
	require.Equal(t, 11, mentions[1].EndOffset)
	require.Equal(t, activeUser, mentions[2].UserID)
	require.Equal(t, 12, mentions[2].StartOffset)
	require.Equal(t, 18, mentions[2].EndOffset)

	require.NotEmpty(t, mentions[0].Username, "active user identity must be projected")
	require.NotNil(t, mentions[0].Lifecycle)
	require.Equal(t, "active", *mentions[0].Lifecycle)
	require.NotNil(t, mentions[1].Lifecycle)
	require.Equal(t, "unavailable", *mentions[1].Lifecycle,
		"suspended user must remain in the relation with unavailable lifecycle")
	require.Nil(t, mentions[1].AvatarURL,
		"unavailable user avatar must be suppressed for presentation policy")
}

func TestPostUserListMentionRead_UsesCanonicalOccurrences(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	mentionA := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	mentionB := seedVisibilityHTTPUser(t, ctx, appDB, "suspended")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "@a @b",
		[]postapp.MentionOccurrenceInput{
			{UserID: mentionA, StartOffset: 0, EndOffset: 2},
			{UserID: mentionB, StartOffset: 3, EndOffset: 5},
		},
		nil,
	)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/users/"+authorID.String()+"/posts", nil)
	c.Params = gin.Params{{Key: "id", Value: authorID.String()}}
	c.Set("user_id", authorID)
	handler.GetUserPosts(c)
	require.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Data []struct {
				ID       string                              `json:"id"`
				Mentions []postapp.MentionOccurrenceResponse `json:"mentions"`
			} `json:"data"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	require.True(t, env.Success)

	var item *struct {
		ID       string                              `json:"id"`
		Mentions []postapp.MentionOccurrenceResponse `json:"mentions"`
	}
	for i := range env.Data.Data {
		if env.Data.Data[i].ID == postID.String() {
			item = &env.Data.Data[i]
			break
		}
	}
	require.NotNil(t, item, "created post missing from user post list")
	require.Len(t, item.Mentions, 2)
	require.Equal(t, mentionA, item.Mentions[0].UserID)
	require.Equal(t, mentionB, item.Mentions[1].UserID)
	require.NotNil(t, item.Mentions[1].Lifecycle)
	require.Equal(t, "unavailable", *item.Mentions[1].Lifecycle)
}

func TestPostFeedMentionRead_UsesCanonicalOccurrences(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	postHandler := newVisibilityHTTPHandlerFromPool(appDB)

	authorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	activeUser := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	suspendedUser := seedVisibilityHTTPUser(t, ctx, appDB, "suspended")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, postHandler.postService, authorID, uuid.NewString(), "@alice @bob @alice",
		[]postapp.MentionOccurrenceInput{
			{UserID: activeUser, StartOffset: 0, EndOffset: 6},
			{UserID: suspendedUser, StartOffset: 7, EndOffset: 11},
			{UserID: activeUser, StartOffset: 12, EndOffset: 18},
		},
		nil,
	)

	feedHandler := feedhttp.NewFeedHandler(
		feedapp.NewFeedService(feedrepo.NewFeedRepository()),
		appDB,
		zap.NewNop(),
		nil,
		nil,
	)
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/feed?limit=20", nil)
	feedHandler.GetFeed(c)
	require.Equal(t, http.StatusOK, w.Code)

	var env struct {
		Success bool `json:"success"`
		Data    struct {
			Data []struct {
				ID       string                              `json:"id"`
				Mentions []postapp.MentionOccurrenceResponse `json:"mentions"`
			} `json:"data"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	require.True(t, env.Success)

	var item *struct {
		ID       string                              `json:"id"`
		Mentions []postapp.MentionOccurrenceResponse `json:"mentions"`
	}
	for i := range env.Data.Data {
		if env.Data.Data[i].ID == postID.String() {
			item = &env.Data.Data[i]
			break
		}
	}
	require.NotNil(t, item, "created post missing from feed")

	require.Len(t, item.Mentions, 3, "feed must preserve every occurrence")
	require.Equal(t, activeUser, item.Mentions[0].UserID)
	require.Equal(t, 0, item.Mentions[0].StartOffset)
	require.Equal(t, suspendedUser, item.Mentions[1].UserID)
	require.Equal(t, 7, item.Mentions[1].StartOffset)
	require.Equal(t, activeUser, item.Mentions[2].UserID)
	require.Equal(t, 12, item.Mentions[2].StartOffset)
	require.NotNil(t, item.Mentions[1].Lifecycle)
	require.Equal(t, "unavailable", *item.Mentions[1].Lifecycle)
}
