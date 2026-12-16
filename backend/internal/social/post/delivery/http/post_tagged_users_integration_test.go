//go:build integration

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	postdomainrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestPostTaggedUsers_CreatePersistsOrderAndNotificationsIdempotently(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	tagged := []uuid.UUID{
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "suspended"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
	}
	key := "tagged-" + uuid.NewString()

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, created, err := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, key, "tag people", postentity.VisibilityPublic,
			nil, nil, nil, nil, nil, tagged, nil,
		)
		require.NoError(t, err)
		require.True(t, created)
		postID = post.ID
		return nil
	}))

	var rows []struct {
		userID   uuid.UUID
		position int
	}
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		res, err := postrepo.NewTaggedUserRepository().ListProjectionsByPostIDs(ctx, tx, []uuid.UUID{postID}, 0)
		require.NoError(t, err)
		require.Len(t, res, len(tagged))
		for _, row := range res {
			rows = append(rows, struct {
				userID   uuid.UUID
				position int
			}{row.UserID, row.Position})
		}
		return nil
	}))
	for i, row := range rows {
		require.Equal(t, tagged[i], row.userID)
		require.Equal(t, i, row.position)
	}

	require.Equal(t, len(tagged), countOutboxByKeyPrefix(t, ctx, appDB, "post.tagged."+postID.String()))

	// Replay under the same key must not duplicate relations or events.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, created, err := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, key, "tag people", postentity.VisibilityPublic,
			nil, nil, nil, nil, nil, tagged, nil,
		)
		require.NoError(t, err)
		require.False(t, created)
		return nil
	}))
	require.Equal(t, len(tagged), countOutboxByKeyPrefix(t, ctx, appDB, "post.tagged."+postID.String()))
}

func TestPostTaggedUsers_PreviewLimitAndFullCount(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	tagged := []uuid.UUID{
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
	}

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, "tag-preview-"+uuid.NewString(), "preview", postentity.VisibilityPublic,
			nil, nil, nil, nil, nil, tagged, nil,
		)
		require.NoError(t, err)
		postID = post.ID
		return nil
	}))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		res, err := postrepo.NewTaggedUserRepository().ListProjectionsByPostIDs(ctx, tx, []uuid.UUID{postID}, 3)
		require.NoError(t, err)
		require.Len(t, res, 3)
		require.Equal(t, 4, res[0].TotalCount)
		return nil
	}))
}

func TestPostTaggedUsers_ValidationAndRollback(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	validUser := seedIdempotencyUser(t, ctx, appDB, "active")

	create := func(key string, tagged []uuid.UUID) error {
		return tdb.WithTx(ctx, func(tx db.Tx) error {
			_, _, err := handler.postService.CreatePostIdempotent(
				ctx, tx, authorID, key, "validation", postentity.VisibilityPublic,
				nil, nil, nil, nil, nil, tagged, nil,
			)
			return err
		})
	}

	require.ErrorIs(t, create("tag-dup-"+uuid.NewString(), []uuid.UUID{validUser, validUser}), postentity.ErrInvalidTaggedUser)
	require.ErrorIs(t, create("tag-invalid-"+uuid.NewString(), []uuid.UUID{uuid.New()}), postentity.ErrInvalidTaggedUser)

	tooMany := make([]uuid.UUID, postentity.MaxTaggedUsersPerPost+1)
	for i := range tooMany {
		tooMany[i] = uuid.New()
	}
	require.ErrorIs(t, create("tag-max-"+uuid.NewString(), tooMany), postentity.ErrTooManyTaggedUsers)

	// A failing Tag relation must roll back the whole Post creation.
	failing := &failingTaggedRepo{}
	handler.postService.SetTaggedUserRepository(failing)
	err := create("tag-rollback-"+uuid.NewString(), []uuid.UUID{validUser})
	require.Error(t, err)
	require.Equal(t, 0, countPostsForAuthor(t, ctx, appDB, authorID))
}

func TestPostTaggedUsers_UserUnavailableStillListed(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	suspended := seedIdempotencyUser(t, ctx, appDB, "suspended")

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, "tag-unavailable-"+uuid.NewString(), "unavailable", postentity.VisibilityPublic,
			nil, nil, nil, nil, nil, []uuid.UUID{suspended}, nil,
		)
		require.NoError(t, err)
		postID = post.ID
		return nil
	}))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		res, err := postrepo.NewTaggedUserRepository().ListProjectionsByPostIDs(ctx, tx, []uuid.UUID{postID}, 0)
		require.NoError(t, err)
		require.Len(t, res, 1)
		require.Equal(t, 1, res[0].TotalCount)
		require.Equal(t, suspended, res[0].UserID)
		return nil
	}))
}

func TestPostTaggedUsers_FullHTTPListEndpoint(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	tagged := []uuid.UUID{
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "suspended"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
	}

	var postID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		post, _, err := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, "tag-http-"+uuid.NewString(), "full list", postentity.VisibilityPublic,
			nil, nil, nil, nil, nil, tagged, nil,
		)
		require.NoError(t, err)
		postID = post.ID
		return nil
	}))

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", authorID)
		c.Next()
	})
	router.GET("/api/v1/posts/:id/tagged-users", handler.GetPostTaggedUsers)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/posts/"+postID.String()+"/tagged-users", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Data []struct {
				UserID   uuid.UUID `json:"user_id"`
				Position int       `json:"position"`
			} `json:"data"`
			Total int `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.True(t, body.Success)
	require.Equal(t, len(tagged), body.Data.Total)
	require.Len(t, body.Data.Data, len(tagged))
	for i, item := range body.Data.Data {
		require.Equal(t, tagged[i], item.UserID)
		require.Equal(t, i, item.Position)
	}
}

func TestPostTaggedUsers_ConcurrentReplayDeduplicatesTaggedNotifications(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	tagged := []uuid.UUID{
		seedIdempotencyUser(t, ctx, appDB, "active"),
		seedIdempotencyUser(t, ctx, appDB, "active"),
	}
	key := "tag-concurrent-" + uuid.NewString()

	const n = 4
	var wg sync.WaitGroup
	ids := make([]uuid.UUID, n)
	createdFlags := make([]bool, n)
	errs := make([]error, n)
	start := make(chan struct{})

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs[i] = tdb.WithTx(ctx, func(tx db.Tx) error {
				post, created, err := handler.postService.CreatePostIdempotent(
					ctx, tx, authorID, key, "concurrent tags", postentity.VisibilityPublic,
					nil, nil, nil, nil, nil, tagged, nil,
				)
				if err != nil {
					return err
				}
				ids[i] = post.ID
				createdFlags[i] = created
				return nil
			})
		}(i)
	}
	close(start)
	wg.Wait()

	creators := 0
	var postID uuid.UUID
	for i := 0; i < n; i++ {
		require.NoError(t, errs[i])
		if createdFlags[i] {
			creators++
			postID = ids[i]
		}
	}
	require.Equal(t, 1, creators, "exactly one concurrent request may create")
	for i := 0; i < n; i++ {
		require.Equal(t, postID, ids[i], "replays must return the same post")
	}

	var rows int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM post_tagged_users WHERE post_id = $1`, postID).Scan(&rows))
	require.Equal(t, len(tagged), rows)
	require.Equal(t, len(tagged),
		countOutboxByKeyPrefix(t, ctx, appDB, "post.tagged."+postID.String()),
		"one deduplicated notification event per tagged user")
}

type failingTaggedRepo struct{}

func (failingTaggedRepo) ReplaceForPost(context.Context, db.Tx, uuid.UUID, []*postentity.PostTaggedUser) error {
	return context.Canceled
}

func (failingTaggedRepo) ListByPostID(context.Context, db.Tx, uuid.UUID) ([]*postentity.PostTaggedUser, error) {
	return nil, nil
}

func (failingTaggedRepo) ListProjectionsByPostIDs(context.Context, db.Tx, []uuid.UUID, int) ([]*postentity.TaggedUserProjection, error) {
	return nil, nil
}

var _ postdomainrepo.TaggedUserRepository = failingTaggedRepo{}
