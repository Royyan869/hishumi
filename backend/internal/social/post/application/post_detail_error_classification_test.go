package application

// Error-contract proof for the public content read path (`GET /api/v1/posts/:id`
// → PostService.GetPostVisibleToViewer / GetPostPublic).
//
// The invariant under proof: a missing row and an undisplayable row collapse
// into the ONE canonical sentinel (entity.ErrPostNotFound) the delivery layer
// maps to 404, while a genuine infrastructure failure (query error) is a
// DIFFERENT, non-sentinel error so it can never be mistaken for not-found.

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/social/post/entity"
)

// sentinelRepo mirrors the production PostRepositoryImpl.GetByID contract:
// a missing row returns the canonical wrapped sentinel, not the fake's plain
// error. All other behaviour is inherited from fakeContentRepo.
type sentinelRepo struct{ *fakePostRepo }

func (r sentinelRepo) GetByID(_ context.Context, _ interface{}, id uuid.UUID) (*entity.Post, error) {
	if c, ok := r.stored[id]; ok {
		return c, nil
	}
	return nil, fmt.Errorf("%w: %s", entity.ErrPostNotFound, id)
}

// erroringRow returns a fixed error from Scan, to simulate a query/infra
// failure without a database.
type erroringRow struct{ err error }

func (r *erroringRow) Scan(_ ...any) error { return r.err }

// failingQueryTx fails the author-lifecycle query and/or the follower-check
// query on demand, and returns a valid (active) author row otherwise. It
// implements db.Tx.
type failingQueryTx struct {
	authorErr   error
	followerErr error
}

func (f *failingQueryTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case containsStr(sql, "account_status"):
		if f.authorErr != nil {
			return &erroringRow{err: f.authorErr}
		}
		return &fakeAuthorRow{}
	case containsStr(sql, "user_follows"):
		if f.followerErr != nil {
			return &erroringRow{err: f.followerErr}
		}
		return &fakeExistsRow{exists: false}
	default:
		return &erroringRow{err: fmt.Errorf("unexpected query: %s", sql)}
	}
}

func (f *failingQueryTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	return nil, nil
}

func (f *failingQueryTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (f *failingQueryTx) Commit(_ context.Context) error   { return nil }
func (f *failingQueryTx) Rollback(_ context.Context) error { return nil }

func newClassificationService(repo *fakePostRepo) *PostService {
	return NewPostService(sentinelRepo{repo}, nil, nil, fakeAccountChecker{}, nil)
}

// TestGetContent_NotFoundIsCanonicalSentinel proves every genuinely
// undisplayable / missing outcome surfaces the ONE canonical sentinel.
func TestGetPost_NotFoundIsCanonicalSentinel(t *testing.T) {
	ctx := context.Background()

	t.Run("missing row", func(t *testing.T) {
		svc := newClassificationService(newFakePostRepo())
		_, err := svc.GetPostVisibleToViewer(ctx, &fakeTx{}, uuid.Nil, uuid.New())
		require.Error(t, err)
		require.True(t, errors.Is(err, entity.ErrPostNotFound), "got %v", err)
	})

	t.Run("private denied to anonymous", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := newClassificationService(repo)
		c := entity.NewPost(uuid.New(), "private")
		c.Visibility = entity.VisibilityPrivate
		c.Status = entity.StatusActive
		repo.stored[c.ID] = c

		_, err := svc.GetPostVisibleToViewer(ctx, &fakeTx{}, uuid.Nil, c.ID)
		require.True(t, errors.Is(err, entity.ErrPostNotFound), "got %v", err)
	})

	t.Run("followers-only denied to non-follower", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := newClassificationService(repo)
		c := entity.NewPost(uuid.New(), "followers")
		c.Visibility = entity.VisibilityFollowersOnly
		c.Status = entity.StatusActive
		repo.stored[c.ID] = c

		_, err := svc.GetPostVisibleToViewer(ctx, &fakeTx{followExists: false}, uuid.New(), c.ID)
		require.True(t, errors.Is(err, entity.ErrPostNotFound), "got %v", err)
	})

	t.Run("hidden", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := newClassificationService(repo)
		c := entity.NewPost(uuid.New(), "hidden")
		c.Visibility = entity.VisibilityPublic
		c.Status = entity.StatusActive
		c.IsHidden = true
		repo.stored[c.ID] = c

		_, err := svc.GetPostVisibleToViewer(ctx, &fakeTx{}, uuid.Nil, c.ID)
		require.True(t, errors.Is(err, entity.ErrPostNotFound), "got %v", err)
	})

	t.Run("deleted", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := newClassificationService(repo)
		c := entity.NewPost(uuid.New(), "deleted")
		c.Visibility = entity.VisibilityPublic
		c.Status = entity.StatusDeleted
		repo.stored[c.ID] = c

		_, err := svc.GetPostVisibleToViewer(ctx, &fakeTx{}, uuid.Nil, c.ID)
		require.True(t, errors.Is(err, entity.ErrPostNotFound), "got %v", err)
	})

	t.Run("author row missing (no rows) is undisplayable", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := newClassificationService(repo)
		c := entity.NewPost(uuid.New(), "public, author gone")
		c.Visibility = entity.VisibilityPublic
		c.Status = entity.StatusActive
		repo.stored[c.ID] = c

		_, err := svc.GetPostVisibleToViewer(ctx, &failingQueryTx{authorErr: pgx.ErrNoRows}, uuid.Nil, c.ID)
		require.True(t, errors.Is(err, entity.ErrPostNotFound), "got %v", err)
	})
}

// TestGetContent_InfrastructureFailureIsNotNotFound proves a genuine query
// failure on the author-lifecycle or follower-check path is NOT collapsed into
// the not-found sentinel (so the delivery layer returns 5xx, not 404).
func TestGetPost_InfrastructureFailureIsNotNotFound(t *testing.T) {
	ctx := context.Background()

	t.Run("author lifecycle query failure", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := newClassificationService(repo)
		c := entity.NewPost(uuid.New(), "public")
		c.Visibility = entity.VisibilityPublic
		c.Status = entity.StatusActive
		repo.stored[c.ID] = c

		_, err := svc.GetPostVisibleToViewer(
			ctx, &failingQueryTx{authorErr: errors.New("connection reset by peer")}, uuid.Nil, c.ID,
		)
		require.Error(t, err)
		require.False(t, errors.Is(err, entity.ErrPostNotFound),
			"an infrastructure failure must not be ErrPostNotFound: %v", err)
	})

	t.Run("follower check query failure", func(t *testing.T) {
		repo := newFakePostRepo()
		svc := newClassificationService(repo)
		c := entity.NewPost(uuid.New(), "followers")
		c.Visibility = entity.VisibilityFollowersOnly
		c.Status = entity.StatusActive
		repo.stored[c.ID] = c

		_, err := svc.GetPostVisibleToViewer(
			ctx, &failingQueryTx{followerErr: errors.New("connection reset by peer")}, uuid.New(), c.ID,
		)
		require.Error(t, err)
		require.False(t, errors.Is(err, entity.ErrPostNotFound),
			"a follower-check failure must not be ErrPostNotFound: %v", err)
	})
}
