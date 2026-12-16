//go:build integration

package http

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsalerepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	idempRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newIdempotentHandlerFromPool(pool *db.DB) *PostHandler {
	cs := postapp.NewPostService(
		postrepo.NewPostRepository(),
		visibilityHTTPLikeRepository{},
		visibilityHTTPRoleChecker{},
		visibilityHTTPAccountChecker{},
		nil,
	)
	cs.SetCommerceReferenceValidator(
		commerceResponse.NewValidator(
			forsalerepo.NewForSaleRepository(),
			auctionRepo.NewAuctionRepository(),
		),
	)
	cs.SetOutboxInserter(outboxRepo.NewOutboxRepository(pool))
	cs.SetIdempotencyRepository(idempRepo.NewRepository())
	cs.SetTaggedUserRepository(postrepo.NewTaggedUserRepository())
	cs.SetMentionRepository(postrepo.NewMentionRepository())
	return NewPostHandler(cs, visibilityHTTPRoleChecker{}, pool, zap.NewNop(), nil)
}

func seedIdempotencyUser(t *testing.T, ctx context.Context, pool *db.DB, status string) uuid.UUID {
	t.Helper()
	return seedVisibilityHTTPUser(t, ctx, pool, status)
}

func countPostsForAuthor(t *testing.T, ctx context.Context, pool *db.DB, authorID uuid.UUID) int {
	t.Helper()
	var cnt int
	err := pool.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM posts WHERE author_id=$1`, authorID).Scan(&cnt)
	require.NoError(t, err)
	return cnt
}

func countIdempotencyRecord(t *testing.T, ctx context.Context, pool *db.DB, actorID uuid.UUID, rawKey string) int {
	t.Helper()
	composite := fmt.Sprintf("post.create:%s:%s", actorID.String(), rawKey)
	var cnt int
	err := pool.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM idempotency_records WHERE idempotency_key=$1`, composite).Scan(&cnt)
	require.NoError(t, err)
	return cnt
}

func countOutboxByKeyPrefix(t *testing.T, ctx context.Context, pool *db.DB, prefix string) int {
	t.Helper()
	var cnt int
	// InsertTx prepends eventType: full key = "post.mentioned." + prefix (which already contains "post.mentioned.")
	// So use contains search on idempotency_key.
	err := pool.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE idempotency_key LIKE $1`, "%"+prefix+"%").Scan(&cnt)
	require.NoError(t, err)
	return cnt
}

func countPostMedia(t *testing.T, ctx context.Context, pool *db.DB, postID uuid.UUID) int {
	t.Helper()
	var cnt int
	err := pool.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM post_media WHERE post_id=$1`, postID).Scan(&cnt)
	require.NoError(t, err)
	return cnt
}

func TestPostCreateIdempotency_FirstRequestAndSequentialReplay(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	rawKey := "test-key-seq-" + uuid.NewString()
	var firstID uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		c, created, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "hello seq", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		if !created {
			return fmt.Errorf("expected created=true on first request")
		}
		firstID = c.ID
		return nil
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, firstID)
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID))
	require.Equal(t, 1, countIdempotencyRecord(t, ctx, appDB, authorID, rawKey))

	var secondID uuid.UUID
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		c, created, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "hello seq", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		if created {
			return fmt.Errorf("expected created=false on replay")
		}
		secondID = c.ID
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, firstID, secondID)
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID), "sequential retry must not create second row")
	require.Equal(t, 1, countIdempotencyRecord(t, ctx, appDB, authorID, rawKey))
}

func TestPostCreateIdempotency_DifferentKeysIndependent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	key1 := "diff-key-1-" + uuid.NewString()
	key2 := "diff-key-2-" + uuid.NewString()
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, key1, "caption 1", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		return err
	})
	require.NoError(t, err)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, key2, "caption 2", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		return err
	})
	require.NoError(t, err)
	require.Equal(t, 2, countPostsForAuthor(t, ctx, appDB, authorID))
}

func TestPostCreateIdempotency_DifferentActorsNoCollision(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	actorA := seedIdempotencyUser(t, ctx, appDB, "active")
	actorB := seedIdempotencyUser(t, ctx, appDB, "active")
	rawKey := "shared-raw-key-" + uuid.NewString()
	var idA, idB uuid.UUID
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		c, _, err := handler.postService.CreatePostIdempotent(ctx, tx, actorA, rawKey, "from A", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		idA = c.ID
		return nil
	})
	require.NoError(t, err)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		c, _, err := handler.postService.CreatePostIdempotent(ctx, tx, actorB, rawKey, "from B", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		idB = c.ID
		return nil
	})
	require.NoError(t, err)
	require.NotEqual(t, idA, idB)
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, actorA))
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, actorB))
	require.Equal(t, 1, countIdempotencyRecord(t, ctx, appDB, actorA, rawKey))
	require.Equal(t, 1, countIdempotencyRecord(t, ctx, appDB, actorB, rawKey))
}

func TestPostCreateIdempotency_SameKeyDifferentPayloadConflict(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	rawKey := "conflict-key-" + uuid.NewString()
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "original caption", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		return err
	})
	require.NoError(t, err)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "different caption", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		return err
	})
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "idempotency conflict") || strings.Contains(strings.ToLower(err.Error()), "conflict"), "expected conflict got %v", err)
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID))
}

func TestPostCreateIdempotency_ConcurrentRetry(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	rawKey := "concurrent-key-" + uuid.NewString()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	ids := make([]uuid.UUID, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			err := appDB.WithTx(ctx, func(tx db.Tx) error {
				c, _, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "concurrent caption", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
				if err != nil {
					return err
				}
				ids[idx] = c.ID
				return nil
			})
			errs[idx] = err
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		require.NoError(t, e, "concurrent idx %d should not error", i)
		require.NotEqual(t, uuid.Nil, ids[i])
	}
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID), "concurrent retry must create exactly one row")
	require.Equal(t, ids[0], ids[1], "both concurrent callers must resolve to same content ID")
}

func TestPostCreateIdempotency_FailureRollbackNoPoison(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	// First attempt with invalid mention (non-existent user) should fail and not poison key
	invalidMention := uuid.New()
	rawKey := "rollback-key-" + uuid.NewString()
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "rollback test", postentity.VisibilityPublic, nil, nil, nil, nil, []postapp.MentionOccurrenceInput{{UserID: invalidMention, StartOffset: 0, EndOffset: 5}}, nil, nil)
		return err
	})
	require.Error(t, err)
	require.Equal(t, 0, countPostsForAuthor(t, ctx, appDB, authorID))
	require.Equal(t, 0, countIdempotencyRecord(t, ctx, appDB, authorID, rawKey), "failed tx must not leave idempotency record")
	// Retry with valid payload and same fingerprint as originally intended (no mention) should succeed
	// Use same caption etc but without invalid mention — fingerprint differs, but since previous failed, it should be allowed
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		_, created, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "rollback test", postentity.VisibilityPublic, nil, nil, nil, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		if !created {
			return fmt.Errorf("expected created on retry after rollback")
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID))
}

func TestPostCreateIdempotency_SideEffectsNotDuplicated(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")
	media := []postapp.PostCreateMediaInput{{URL: "https://example.com/a.jpg", Type: postentity.MediaTypeImage}, {URL: "https://example.com/b.mp4", Type: postentity.MediaTypeVideo}}
	rawKey := "sideeffect-key-" + uuid.NewString()
	tags := []string{"golang", "hishumi"}
	var firstID uuid.UUID
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		c, _, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "side effect cap", postentity.VisibilityPublic, nil, nil, nil, tags, []postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 0, EndOffset: 5}}, nil, media)
		if err != nil {
			return err
		}
		firstID = c.ID
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 2, countPostMedia(t, ctx, appDB, firstID))
	require.Equal(t, 1, countOutboxByKeyPrefix(t, ctx, appDB, "post.mentioned."+firstID.String()))

	// Replay same key same payload
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		c, created, err := handler.postService.CreatePostIdempotent(ctx, tx, authorID, rawKey, "side effect cap", postentity.VisibilityPublic, nil, nil, nil, tags, []postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 0, EndOffset: 5}}, nil, media)
		if err != nil {
			return err
		}
		if created {
			return fmt.Errorf("expected replay")
		}
		if c.ID != firstID {
			return fmt.Errorf("replay ID mismatch")
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 2, countPostMedia(t, ctx, appDB, firstID), "replay must not duplicate media")
	require.Equal(t, 1, countOutboxByKeyPrefix(t, ctx, appDB, "post.mentioned."+firstID.String()), "replay must not duplicate mention outbox")
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID))
}

func TestPostCreateIdempotency_WithResourceOccurrence(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	targetID := seedIdempotencyUser(t, ctx, appDB, "active")
	rawKey := "occ-key-" + uuid.NewString()
	occ := &postentity.PostResourceOccurrenceIdentity{
		Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
		ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
		ResourceID:   targetID,
	}
	var firstID uuid.UUID
	err := appDB.WithTx(ctx, func(tx db.Tx) error {
		c, created, err := handler.postService.CreatePostWithResourceOccurrenceIdempotent(ctx, tx, authorID, rawKey, "occ caption", postentity.VisibilityPublic, nil, nil, nil, occ, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		if !created {
			return fmt.Errorf("expected created")
		}
		firstID = c.ID
		return nil
	})
	require.NoError(t, err)
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		c, created, err := handler.postService.CreatePostWithResourceOccurrenceIdempotent(ctx, tx, authorID, rawKey, "occ caption", postentity.VisibilityPublic, nil, nil, nil, occ, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		if created {
			return fmt.Errorf("expected replay")
		}
		if c.ID != firstID {
			return fmt.Errorf("id mismatch")
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID))
}
