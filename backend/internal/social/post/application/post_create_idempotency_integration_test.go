//go:build integration

package application

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	likerepo "github.com/hishumi/backend/internal/social/like/infrastructure/repository"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type idemTestRoleChecker struct{}

func (idemTestRoleChecker) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}
func (idemTestRoleChecker) HasActiveSellerCapability(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}
func (idemTestRoleChecker) IsSeller(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

type idemTestAccountChecker struct{}

func (idemTestAccountChecker) EnsureActive(ctx context.Context, userID uuid.UUID) error {
	return nil
}
func (idemTestAccountChecker) GetStatus(ctx context.Context, userID uuid.UUID) (string, error) {
	return "active", nil
}
func (idemTestAccountChecker) IsBanned(ctx context.Context, userID uuid.UUID) (bool, error) {
	return false, nil
}

func newIdempotencyTestService(pool *db.DB) *PostService {
	_ = pool
	svc := NewPostService(
		postrepo.NewPostRepository(),
		likerepo.NewLikeRepository(),
		idemTestRoleChecker{},
		idemTestAccountChecker{},
		nil,
	)
	svc.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	return svc
}

func seedIdemTestUser(t *testing.T, ctx context.Context, pool *db.DB) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), true, 'active', NOW(), NOW())
	`, userID, userID.String(), userID.String()+"@test.invalid")
	require.NoError(t, err)
	return userID
}

// TestContentCreateIdempotency_RetrySameKeySamePayload_NoSecondEntity is the
// lost-response scenario: first create commits, the client never sees the
// response, retries with the SAME intent key + SAME payload → the ORIGINAL
// content id is returned and no second row is created.
func TestPostCreateIdempotency_RetrySameKeySamePayload_NoSecondEntity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	svc := newIdempotencyTestService(appDB)
	authorID := seedIdemTestUser(t, ctx, appDB)
	key := uuid.NewString()

	var firstID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		post, created, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, key, "caption", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		require.True(t, created)
		firstID = post.ID
		return nil
	})
	require.NoError(t, err)

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		post, created, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, key, "caption", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		require.False(t, created, "retry must replay, not create")
		require.Equal(t, firstID, post.ID)
		return nil
	})
	require.NoError(t, err)

	var count int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM posts WHERE author_id = $1`, authorID).Scan(&count))
	require.Equal(t, 1, count, "exactly ONE content row for one intent")
}

// TestContentCreateIdempotency_SameKeyDifferentPayload_Conflict: the same
// key may not be reused for a different payload.
func TestPostCreateIdempotency_SameKeyDifferentPayload_Conflict(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	svc := newIdempotencyTestService(appDB)
	authorID := seedIdemTestUser(t, ctx, appDB)
	key := uuid.NewString()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, created, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, key, "original", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		require.True(t, created)
		return nil
	})
	require.NoError(t, err)

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, key, "DIFFERENT caption", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil,
		)
		return err
	})
	require.Error(t, err)
	require.True(t, errors.Is(err, postentity.ErrIdempotencyConflict),
		"expected ErrIdempotencyConflict, got %v", err)
}

// TestContentCreateIdempotency_ConcurrentSameKey_OneEntity: two concurrent
// requests with the same intent key cannot both create (DB UNIQUE claim).
func TestPostCreateIdempotency_ConcurrentSameKey_OneEntity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	svc := newIdempotencyTestService(appDB)
	authorID := seedIdemTestUser(t, ctx, appDB)
	key := uuid.NewString()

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
			err := tdb.WithTx(ctx, func(tx db.Tx) error {
				post, created, err := svc.CreatePostIdempotent(
					ctx, tx, authorID, key, "same caption", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil,
				)
				if err != nil {
					return err
				}
				ids[i] = post.ID
				createdFlags[i] = created
				return nil
			})
			errs[i] = err
		}(i)
	}
	close(start)
	wg.Wait()

	creators := 0
	var entityID uuid.UUID
	for i := 0; i < n; i++ {
		require.NoError(t, errs[i])
		if createdFlags[i] {
			creators++
			entityID = ids[i]
		}
	}
	require.Equal(t, 1, creators, "exactly one goroutine may create")
	for i := 0; i < n; i++ {
		if !createdFlags[i] {
			require.Equal(t, entityID, ids[i], "replays must return the same entity")
		}
	}

	var count int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM posts WHERE author_id = $1`, authorID).Scan(&count))
	require.Equal(t, 1, count)
}

// TestContentCreateIdempotency_NewKey_NewEntity: a brand-new intent (new key)
// creates a separate entity — keys are per-intent, not global.
func TestPostCreateIdempotency_NewKey_NewEntity(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	svc := newIdempotencyTestService(appDB)
	authorID := seedIdemTestUser(t, ctx, appDB)

	var a, b uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		post, created, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, uuid.NewString(), "first", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		require.True(t, created)
		a = post.ID
		return nil
	})
	require.NoError(t, err)

	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		post, created, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, uuid.NewString(), "second", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil,
		)
		require.NoError(t, err)
		require.True(t, created)
		b = post.ID
		return nil
	})
	require.NoError(t, err)
	require.NotEqual(t, a, b)
}
