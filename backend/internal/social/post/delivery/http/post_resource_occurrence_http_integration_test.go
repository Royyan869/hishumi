//go:build integration

package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	postentity "github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestCreatePost_CanonicalResourceOccurrenceBindingAndNegativeContracts(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newVisibilityHTTPHandlerFromPool(appDB)

	actorID := seedVisibilityHTTPUser(t, ctx, appDB, "active")
	targetID := seedVisibilityHTTPUser(t, ctx, appDB, "active")

	gin.SetMode(gin.TestMode)

	t.Run("CW13 share_to_feed is rejected on create-content (canonical endpoint owns it)", func(t *testing.T) {
		body := `{
			"caption":"canonical share",
			"resource_occurrence":{
				"operation":"share_to_feed",
				"resource_type":"profile",
				"resource_id":"` + targetID.String() + `"
			}
		}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "canonical-resource-occurrence")
		c.Request = req
		c.Set("user_id", actorID)

		handler.CreatePost(c)

		// Share to Feed has exactly one canonical write path: POST /api/v1/shares.
		// The generic content-create endpoint must refuse share_to_feed.
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "/api/v1/shares")
	})

	t.Run("preview field inside resource_occurrence is rejected", func(t *testing.T) {
		body := `{
			"caption":"canonical share",
			"resource_occurrence":{
				"operation":"share_to_feed",
				"resource_type":"profile",
				"resource_id":"` + targetID.String() + `",
				"preview":{"title":"forbidden"}
			}
		}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "canonical-resource-occurrence-preview")
		c.Request = req
		c.Set("user_id", actorID)

		handler.CreatePost(c)

		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "Invalid request")
	})

	t.Run("CW14 dual authority rejected", func(t *testing.T) {
		body := `{
			"caption":"canonical share",
			"share_reference":{
				"targetType":"profile",
				"targetId":"` + targetID.String() + `",
				"preview":{"title":"legacy"}
			},
			"resource_occurrence":{
				"operation":"share_to_feed",
				"resource_type":"profile",
				"resource_id":"` + targetID.String() + `"
			}
		}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/posts", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "canonical-resource-occurrence-dual")
		c.Request = req
		c.Set("user_id", actorID)

		handler.CreatePost(c)

		require.Equal(t, http.StatusBadRequest, w.Code)
		// share_reference is legacy and rejected by bindStrictContentJSON before
		// any mutual-exclusion check. The canonical dual-authority rejection is
		// implicit: the legacy field is blocked as unsupported.
		require.Contains(t, w.Body.String(), "not supported")
	})

	t.Run("CW20 update content cannot mutate canonical occurrence", func(t *testing.T) {
		var postID uuid.UUID
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			post, _, err := handler.postService.CreatePostIdempotent(
				ctx,
				tx,
				actorID,
				uuid.NewString(),
				"update target",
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

		body := `{
			"caption":"updated",
			"resource_occurrence":{
				"operation":"share_to_feed",
				"resource_type":"profile",
				"resource_id":"` + targetID.String() + `"
			}
		}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "update-with-resource-occurrence")
		c.Request = req
		c.Params = gin.Params{{Key: "id", Value: postID.String()}}
		c.Set("user_id", actorID)

		handler.UpdatePost(c)

		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "Invalid request")
	})

	t.Run("CW20 update content rejects all canonical mutation attempts", func(t *testing.T) {
		var postID uuid.UUID
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			post, _, err := handler.postService.CreatePostIdempotent(
				ctx,
				tx,
				actorID,
				uuid.NewString(),
				"update target matrix",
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

		cases := []struct {
			name string
			body string
		}{
			{
				name: "attach",
				body: `{"caption":"updated","resource_occurrence":{"operation":"share_to_feed","resource_type":"profile","resource_id":"` + targetID.String() + `"}}`,
			},
			{
				name: "replace",
				body: `{"caption":"updated","resource_occurrence":{"operation":"share_to_feed","resource_type":"post","resource_id":"` + uuid.NewString() + `"}}`,
			},
			{
				name: "clear",
				body: `{"caption":"updated","resource_occurrence":null}`,
			},
			{
				name: "change_operation",
				body: `{"caption":"updated","resource_occurrence":{"operation":"direct_commerce_insert_post","resource_type":"profile","resource_id":"` + targetID.String() + `"}}`,
			},
			{
				name: "change_resource_id",
				body: `{"caption":"updated","resource_occurrence":{"operation":"share_to_feed","resource_type":"profile","resource_id":"` + uuid.NewString() + `"}}`,
			},
		}

		for _, tc := range cases {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				req := httptest.NewRequest(http.MethodPut, "/api/v1/posts/"+postID.String(), strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Idempotency-Key", "update-with-resource-occurrence-"+tc.name)
				c.Request = req
				c.Params = gin.Params{{Key: "id", Value: postID.String()}}
				c.Set("user_id", actorID)

				handler.UpdatePost(c)

				require.Equal(t, http.StatusBadRequest, w.Code)
				require.Contains(t, w.Body.String(), "Invalid request")
			})
		}
	})
}
