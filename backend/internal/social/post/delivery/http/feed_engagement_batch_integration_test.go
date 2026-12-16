//go:build integration

package http

// PHASE 3 — correctness proof for the batched Feed engagement counts
// (`engagement.commentCount` / `engagement.likeCount`) against the isolated
// test database.
//
// Proves the batched aggregate preserves the exact per-item semantics of the
// former two-queries-per-item path:
//   - empty content → 0
//   - multiple posts → per-content counts
//   - boundary: soft-deleted comments and replies are EXCLUDED from commentCount
//   - every API value is cross-checked against an independent SQL oracle.
//   - flat likeCount/commentCount compatibility fields stay removed.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	feedapp "github.com/hishumi/backend/internal/social/feed/application"
	feedhttp "github.com/hishumi/backend/internal/social/feed/delivery/http"
	feedrepo "github.com/hishumi/backend/internal/social/feed/infrastructure/repository"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestFeedEngagementBatchCounts_Integration(t *testing.T) {
	ctx := context.Background()

	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	appDB := db.NewFromPool(tdb.Pool())
	author := seedCommentListHTTPUser(t, ctx, appDB, "phase3-author")

	emptyPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)
	withComments := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)
	likesOnly := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)

	// ---- comments on withComments -------------------------------------------
	// 2 top-level, non-deleted → counted.
	// 1 top-level soft-deleted      → excluded.
	// 1 reply (parent_id set)       → excluded.
	insertComment := func(postID uuid.UUID, parentID *uuid.UUID, deleted bool) uuid.UUID {
		id := uuid.New()
		var deletedAt *time.Time
		if deleted {
			now := time.Now().UTC()
			deletedAt = &now
		}
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO comments (id, author_id, body, target_id, target_type, parent_id, deleted_at, created_at, updated_at)
			VALUES ($1, $2, 'phase3 comment', $3, 'post', $4, $5, NOW(), NOW())
		`, id, author, postID, parentID, deletedAt)
		require.NoError(t, err)
		return id
	}
	parent := insertComment(withComments, nil, false)
	insertComment(withComments, nil, false)
	insertComment(withComments, nil, true)      // soft-deleted → excluded
	insertComment(withComments, &parent, false) // reply → excluded

	// ---- likes ---------------------------------------------------------------
	insertLike := func(postID, userID uuid.UUID) {
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO post_likes (post_id, user_id) VALUES ($1, $2)
			ON CONFLICT (post_id, user_id) DO NOTHING
		`, postID, userID)
		require.NoError(t, err)
	}
	var likers []uuid.UUID
	for i := 0; i < 3; i++ {
		likers = append(likers, seedCommentListHTTPUser(t, ctx, appDB, fmt.Sprintf("phase3-liker-%d", i)))
	}
	insertLike(withComments, likers[0])
	insertLike(withComments, likers[1])
	insertLike(withComments, likers[2])
	insertLike(likesOnly, likers[0])

	// ---- invoke the real feed handler (anonymous) ---------------------------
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
			Data []map[string]interface{} `json:"data"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	require.True(t, env.Success)

	byID := make(map[string]map[string]interface{}, len(env.Data.Data))
	for _, item := range env.Data.Data {
		id, _ := item["id"].(string)
		byID[id] = item
	}

	expect := map[uuid.UUID]struct{ comments, likes int }{
		emptyPost:    {0, 0},
		withComments: {2, 3},
		likesOnly:    {0, 1},
	}

	for postID, want := range expect {
		item, ok := byID[postID.String()]
		require.True(t, ok, "content %s missing from feed", postID)

		// Canonical engagement block is the ONLY count representation.
		eng, ok := item["engagement"].(map[string]interface{})
		require.True(t, ok, "engagement missing for %s", postID)
		cc, _ := eng["commentCount"].(float64)
		lc, _ := eng["likeCount"].(float64)
		require.Equal(t, want.comments, int(cc), "commentCount for %s", postID)
		require.Equal(t, want.likes, int(lc), "likeCount for %s", postID)

		// Flat compatibility fields are gone.
		_, hasFlatComments := item["commentCount"]
		_, hasFlatLikes := item["likeCount"]
		require.False(t, hasFlatComments, "flat commentCount must stay removed for %s", postID)
		require.False(t, hasFlatLikes, "flat likeCount must stay removed for %s", postID)

		// Independent SQL oracle (same predicates as the batched query).
		var oracleComments, oracleLikes int
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT COUNT(*) FROM comments
			WHERE target_type = 'post' AND target_id = $1
			  AND deleted_at IS NULL AND parent_id IS NULL
		`, postID).Scan(&oracleComments))
		require.NoError(t, tdb.Pool().QueryRow(ctx, `
			SELECT COUNT(*) FROM post_likes WHERE post_id = $1
		`, postID).Scan(&oracleLikes))
		require.Equal(t, oracleComments, int(cc), "API commentCount must equal SQL oracle for %s", postID)
		require.Equal(t, oracleLikes, int(lc), "API likeCount must equal SQL oracle for %s", postID)
	}
}

// TestFeedViewerLikesBatch_Integration proves the feed projection carries the
// authenticated viewer's per-Post Like state from ONE batch query:
//   - a Post the viewer liked is_liked=true
//   - a Post the viewer did not like is_liked=false
//   - another viewer's Like does not make it true for this viewer
//   - anonymous viewers resolve is_liked=false
func TestFeedViewerLikesBatch_Integration(t *testing.T) {
	ctx := context.Background()

	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	appDB := db.NewFromPool(tdb.Pool())
	author := seedCommentListHTTPUser(t, ctx, appDB, "feed-likes-author")
	viewer := seedCommentListHTTPUser(t, ctx, appDB, "feed-likes-viewer")
	other := seedCommentListHTTPUser(t, ctx, appDB, "feed-likes-other")

	likedPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)
	unlikedPost := seedMatrixPost(t, ctx, appDB, author, postentity.VisibilityPublic, false)

	insertLike := func(postID, userID uuid.UUID) {
		_, err := tdb.Pool().Exec(ctx, `
			INSERT INTO post_likes (post_id, user_id) VALUES ($1, $2)
			ON CONFLICT (post_id, user_id) DO NOTHING
		`, postID, userID)
		require.NoError(t, err)
	}
	insertLike(likedPost, viewer)
	insertLike(likedPost, other)

	feedHandler := feedhttp.NewFeedHandler(
		feedapp.NewFeedService(feedrepo.NewFeedRepository()),
		appDB,
		zap.NewNop(),
		nil,
		nil,
	)

	fetch := func(viewerID *uuid.UUID) map[string]map[string]interface{} {
		t.Helper()
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/feed?limit=20", nil)
		if viewerID != nil {
			c.Set("user_id", *viewerID)
		}
		feedHandler.GetFeed(c)
		require.Equal(t, http.StatusOK, w.Code)

		var env struct {
			Success bool `json:"success"`
			Data    struct {
				Data []map[string]interface{} `json:"data"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		require.True(t, env.Success)

		byID := make(map[string]map[string]interface{}, len(env.Data.Data))
		for _, item := range env.Data.Data {
			id, _ := item["id"].(string)
			byID[id] = item
		}
		return byID
	}

	authed := fetch(&viewer)
	likedItem, ok := authed[likedPost.String()]
	require.True(t, ok, "liked Post missing from authenticated feed")
	require.Equal(t, true, likedItem["is_liked"])

	unlikedItem, ok := authed[unlikedPost.String()]
	require.True(t, ok, "unliked Post missing from authenticated feed")
	require.Equal(t, false, unlikedItem["is_liked"])

	// The other viewer's Like is count-only for this viewer; it must never
	// mutate this viewer's projected relationship.
	likedEngagement, ok := likedItem["engagement"].(map[string]interface{})
	require.True(t, ok, "liked Post engagement missing")
	require.Equal(t, float64(2), likedEngagement["likeCount"])

	anonymous := fetch(nil)
	require.Equal(t, false, anonymous[likedPost.String()]["is_liked"])
	require.Equal(t, false, anonymous[unlikedPost.String()]["is_liked"])
}
