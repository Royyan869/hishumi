//go:build integration

package application_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	posthttp "github.com/hishumi/backend/internal/social/post/delivery/http"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

type visibilityAccountChecker struct{}

func (visibilityAccountChecker) EnsureActive(ctx context.Context, userID uuid.UUID) error {
	return nil
}

func (visibilityAccountChecker) GetStatus(ctx context.Context, userID uuid.UUID) (string, error) {
	return "active", nil
}

func (visibilityAccountChecker) IsBanned(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

type visibilityRoleChecker struct{}

func (visibilityRoleChecker) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func (visibilityRoleChecker) HasActiveSellerCapability(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func (visibilityRoleChecker) IsSeller(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func newVisibilityService() *postapp.PostService {
	svc := postapp.NewPostService(
		postrepo.NewPostRepository(),
		nil,
		visibilityRoleChecker{},
		visibilityAccountChecker{},
		nil,
	)
	svc.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	return svc
}

func seedVisibilityUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, status string) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, $4, NOW(), NOW())
	`, userID, userID.String(), fmt.Sprintf("%s@test.invalid", userID), status)
	if err == nil {
		_, err = pool.Exec(ctx, `
			INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
		`, uuid.New(), userID, "user-"+strings.ReplaceAll(userID.String(), "-", ""))
	}
	require.NoError(t, err)
	return userID
}

func seedVisibilityFollow(t *testing.T, ctx context.Context, pool *pgxpool.Pool, followerID, followingID uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(ctx, `
		INSERT INTO user_follows (follower_id, following_id, created_at)
		VALUES ($1, $2, NOW())
	`, followerID, followingID)
	require.NoError(t, err)
}

func seedVisibilityPost(
	t *testing.T,
	ctx context.Context,
	tx db.Tx,
	authorID uuid.UUID,
	visibility postentity.Visibility,
	isHidden bool,
	caption string,
) uuid.UUID {
	t.Helper()
	postID := uuid.New()
	_, err := tx.Exec(ctx, `
		INSERT INTO posts (
			id, author_id,status, caption,
			visibility, is_hidden, created_at, updated_at
		)
		VALUES ($1, $2, 'active', $3, $4, $5, NOW(), NOW())
	`, postID, authorID, caption, string(visibility), isHidden)
	require.NoError(t, err)
	return postID
}

func TestCreatePost_PersistsVisibilityAndDefaultsPublic(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	service := newVisibilityService()
	authorID := seedVisibilityUser(t, ctx, tdb.Pool(), "active")

	cases := []struct {
		name              string
		requestVisibility postentity.Visibility
		wantVisibility    postentity.Visibility
		explicit          bool
	}{
		{name: "public", requestVisibility: postentity.VisibilityPublic, wantVisibility: postentity.VisibilityPublic, explicit: true},
		{name: "followers_only", requestVisibility: postentity.VisibilityFollowersOnly, wantVisibility: postentity.VisibilityFollowersOnly, explicit: true},
		{name: "private", requestVisibility: postentity.VisibilityPrivate, wantVisibility: postentity.VisibilityPrivate, explicit: true},
		{name: "omitted defaults to public", requestVisibility: "", wantVisibility: postentity.VisibilityPublic, explicit: false},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			var createdID uuid.UUID
			err := tdb.WithTx(ctx, func(tx db.Tx) error {
				visibility := tc.requestVisibility
				if !tc.explicit {
					visibility = ""
				}
				post, _, createErr := service.CreatePostIdempotent(
					ctx,
					tx,
					authorID,
					uuid.NewString(),
					"visibility test",
					visibility,
					nil,
					nil,
					nil,
					nil,
					nil,
					nil,
					nil)
				if createErr != nil {
					return createErr
				}
				createdID = post.ID
				require.Equal(t, string(tc.wantVisibility), string(post.Visibility))

				resp := posthttp.ToPostResponse(post, nil)
				require.Equal(t, string(tc.wantVisibility), string(resp.Visibility))
				return nil
			})
			require.NoError(t, err)

			var storedVisibility string
			var isHidden bool
			require.NoError(t, tdb.Pool().QueryRow(ctx, `
				SELECT visibility, is_hidden
				FROM posts
				WHERE id = $1
			`, createdID).Scan(&storedVisibility, &isHidden))
			require.Equal(t, string(tc.wantVisibility), storedVisibility)
			require.False(t, isHidden)
		})
	}
}

func TestUpdateCaptionAndVisibility_TransitionsVisibilityWithoutTouchingIsHidden(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	service := newVisibilityService()
	authorID := seedVisibilityUser(t, ctx, tdb.Pool(), "active")

	cases := []struct {
		name          string
		from          postentity.Visibility
		to            postentity.Visibility
		initialHidden bool
	}{
		{name: "public to followers_only", from: postentity.VisibilityPublic, to: postentity.VisibilityFollowersOnly},
		{name: "followers_only to private", from: postentity.VisibilityFollowersOnly, to: postentity.VisibilityPrivate},
		{name: "private to public", from: postentity.VisibilityPrivate, to: postentity.VisibilityPublic},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			var postID uuid.UUID
			err := tdb.WithTx(ctx, func(tx db.Tx) error {
				post, _, createErr := service.CreatePostIdempotent(
					ctx,
					tx,
					authorID,
					uuid.NewString(),
					"update visibility",
					tc.from,
					nil,
					nil,
					nil,
					nil,
					nil,
					nil,
					nil,
				)
				if createErr != nil {
					return createErr
				}
				postID = post.ID

				visibility := string(tc.to)
				if updateErr := service.UpdateCaptionAndVisibility(ctx, tx, authorID, postID, nil, &visibility); updateErr != nil {
					return updateErr
				}

				updated, loadErr := postrepo.NewPostRepository().GetByID(ctx, tx, postID)
				if loadErr != nil {
					return loadErr
				}
				require.Equal(t, string(tc.to), string(updated.Visibility))
				require.Equal(t, post.IsHidden, updated.IsHidden, "visibility transition must not touch moderation is_hidden")

				resp := posthttp.ToPostResponse(updated, nil)
				require.Equal(t, string(tc.to), string(resp.Visibility))
				return nil
			})
			require.NoError(t, err)

			var storedVisibility string
			var isHidden bool
			require.NoError(t, tdb.Pool().QueryRow(ctx, `
				SELECT visibility, is_hidden
				FROM posts
				WHERE id = $1
			`, postID).Scan(&storedVisibility, &isHidden))
			require.Equal(t, string(tc.to), storedVisibility)
			require.False(t, isHidden, "visibility transition must not touch moderation is_hidden")
		})
	}
}

func TestListByAuthor_RespectsVisibilityAndExcludesHiddenAndDeleted(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	service := newVisibilityService()

	authorID := seedVisibilityUser(t, ctx, tdb.Pool(), "active")
	base := time.Date(2026, time.July, 23, 12, 0, 0, 0, time.UTC)
	mustInsert := func(tx db.Tx, visibility postentity.Visibility, isHidden bool, status string, createdAt time.Time, caption string) uuid.UUID {
		t.Helper()
		postID := uuid.New()
		_, err := tx.Exec(ctx, `
			INSERT INTO posts (
				id, author_id,status, caption,
				visibility, is_hidden, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
		`, postID, authorID, status, caption, string(visibility), isHidden, createdAt)
		require.NoError(t, err)
		return postID
	}

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		publicID := mustInsert(tx, postentity.VisibilityPublic, false, "active", base, "public")
		followersOnlyID := mustInsert(tx, postentity.VisibilityFollowersOnly, false, "active", base.Add(-1*time.Minute), "followers")
		privateID := mustInsert(tx, postentity.VisibilityPrivate, false, "active", base.Add(-2*time.Minute), "private")
		_ = mustInsert(tx, postentity.VisibilityPublic, true, "active", base.Add(-3*time.Minute), "hidden")
		_ = mustInsert(tx, postentity.VisibilityPublic, false, "deleted", base.Add(-4*time.Minute), "deleted")

		got, nextCursor, err := service.ListByAuthor(ctx, tx, authorID, authorID, 20, "")
		require.NoError(t, err)
		require.Empty(t, nextCursor)
		require.Len(t, got, 3)
		require.Equal(t, publicID, got[0].ID)
		require.Equal(t, followersOnlyID, got[1].ID)
		require.Equal(t, privateID, got[2].ID)

		return nil
	})
	require.NoError(t, err)
}

// TestListByAuthor_ViewerAwareVisibilityMatrix proves, with real rows and the
// exact returned content ids, the canonical viewer-aware authority of the
// profile listing (GET /users/:id/posts → ListByAuthor):
//
//	author   -> public + followers_only + private
//	follower -> public + followers_only (private excluded)
//	stranger -> public only (followers_only and private excluded)
func TestListByAuthor_ViewerAwareVisibilityMatrix(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	service := newVisibilityService()

	authorID := seedVisibilityUser(t, ctx, tdb.Pool(), "active")
	followerID := seedVisibilityUser(t, ctx, tdb.Pool(), "active")
	strangerID := seedVisibilityUser(t, ctx, tdb.Pool(), "active")
	seedVisibilityFollow(t, ctx, tdb.Pool(), followerID, authorID)

	base := time.Date(2026, time.July, 23, 12, 0, 0, 0, time.UTC)
	idsOf := func(items []*postentity.Post) []uuid.UUID {
		ids := make([]uuid.UUID, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		return ids
	}

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		mustInsert := func(visibility postentity.Visibility, createdAt time.Time, caption string) uuid.UUID {
			t.Helper()
			postID := uuid.New()
			_, err := tx.Exec(ctx, `
				INSERT INTO posts (
					id, author_id, status, caption, visibility, is_hidden, created_at, updated_at
				)
				VALUES ($1, $2, 'active', $3, $4, false, $5, $5)
			`, postID, authorID, caption, string(visibility), createdAt)
			require.NoError(t, err)
			return postID
		}

		publicID := mustInsert(postentity.VisibilityPublic, base, "profile public")
		followersOnlyID := mustInsert(postentity.VisibilityFollowersOnly, base.Add(-1*time.Minute), "profile followers only")
		privateID := mustInsert(postentity.VisibilityPrivate, base.Add(-2*time.Minute), "profile private")

		ownerItems, _, err := service.ListByAuthor(ctx, tx, authorID, authorID, 20, "")
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{publicID, followersOnlyID, privateID}, idsOf(ownerItems),
			"the author must see own public + followers_only + private rows")

		followerItems, _, err := service.ListByAuthor(ctx, tx, authorID, followerID, 20, "")
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{publicID, followersOnlyID}, idsOf(followerItems),
			"a follower must see public + followers_only and must NOT see private")

		strangerItems, _, err := service.ListByAuthor(ctx, tx, authorID, strangerID, 20, "")
		require.NoError(t, err)
		require.Equal(t, []uuid.UUID{publicID}, idsOf(strangerItems),
			"a non-follower must see public only")

		return nil
	})
	require.NoError(t, err)
}
