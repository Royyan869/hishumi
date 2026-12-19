package application_test

import (
	"context"
	"errors"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/social/like/application"
	likeentity "github.com/hishumi/backend/internal/social/like/entity"
	"github.com/hishumi/backend/internal/social/post/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockLikeTx is a mock implementation of db.Tx for testing.
type mockLikeTx struct{}

func (m *mockLikeTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (m *mockLikeTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return &mockLikeRows{}, nil
}

func (m *mockLikeTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return &mockLikeRow{}
}

func (m *mockLikeTx) Commit(ctx context.Context) error {
	return nil
}

func (m *mockLikeTx) Rollback(ctx context.Context) error {
	return nil
}

// mockTransactor is a mock implementation of Transactor for testing.
type mockTransactor struct{}

func (m *mockTransactor) WithTx(ctx context.Context, fn func(tx db.Tx) error) error {
	return fn(&mockLikeTx{})
}

// mockLikeRows is a mock implementation of pgx.Rows.
type mockLikeRows struct {
	values    [][]any
	nextCall  int
	scanCalls int
	closeCall bool
}

func (m *mockLikeRows) Close() {
	m.closeCall = true
}

func (m *mockLikeRows) Err() error {
	return nil
}

func (m *mockLikeRows) CommandTag() pgconn.CommandTag {
	return pgconn.CommandTag{}
}

func (m *mockLikeRows) FieldDescriptions() []pgconn.FieldDescription {
	return nil
}

func (m *mockLikeRows) Next() bool {
	if m.values == nil {
		return false
	}
	if m.nextCall >= len(m.values) {
		return false
	}
	m.nextCall++
	return true
}

func (m *mockLikeRows) Scan(dest ...any) error {
	m.scanCalls++
	if m.values == nil || m.nextCall > len(m.values) {
		return nil
	}
	row := m.values[m.nextCall-1]
	for i, val := range row {
		if dest[i] != nil {
			if ptr, ok := dest[i].(*uuid.UUID); ok {
				if uid, ok := val.(uuid.UUID); ok {
					*ptr = uid
				}
			}
			if ptr, ok := dest[i].(*int); ok {
				if count, ok := val.(int); ok {
					*ptr = count
				}
			}
		}
	}
	return nil
}

func (m *mockLikeRows) Values() ([]any, error) {
	return nil, nil
}

func (m *mockLikeRows) RawValues() [][]byte {
	return nil
}

func (m *mockLikeRows) Conn() *pgx.Conn {
	return nil
}

// mockLikeRow is a mock implementation of pgx.Row.
type mockLikeRow struct {
	scanFunc func(dest ...any) error
}

func (m *mockLikeRow) Scan(dest ...any) error {
	if m.scanFunc != nil {
		return m.scanFunc(dest...)
	}
	return nil
}

// mockPostRepository is a mock implementation of PostRepository.
type mockPostRepository struct {
	getByIDFunc func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error)
}

func (m *mockPostRepository) Create(ctx context.Context, tx interface{}, post *entity.Post) error {
	return nil
}

func (m *mockPostRepository) CreateMedia(ctx context.Context, tx interface{}, media []*entity.PostMedia) error {
	return nil
}

func (m *mockPostRepository) GetByID(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, tx, id)
	}
	return nil, entity.ErrPostNotFound
}

func (m *mockPostRepository) GetForUpdate(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, tx, id)
	}
	return nil, entity.ErrPostNotFound
}

func (m *mockPostRepository) Update(ctx context.Context, tx interface{}, post *entity.Post) error {
	return nil
}

func (m *mockPostRepository) ListByAuthor(ctx context.Context, tx interface{}, authorID uuid.UUID, viewerID uuid.UUID, limit int, cursor string) ([]*entity.Post, string, error) {
	return nil, "", nil
}

func (m *mockPostRepository) GetMedia(ctx context.Context, tx interface{}, postID uuid.UUID) ([]*entity.PostMedia, error) {
	return nil, nil
}

// mockLikeRepository is a mock implementation of LikeRepository.
type mockLikeRepository struct {
	insertLikeFunc       func(ctx context.Context, tx interface{}, postID, userID uuid.UUID) error
	deleteLikeFunc       func(ctx context.Context, tx interface{}, postID, userID uuid.UUID) error
	existsLikeFunc       func(ctx context.Context, tx interface{}, postID, userID uuid.UUID) (bool, error)
	countLikesFunc       func(ctx context.Context, tx interface{}, postID uuid.UUID) (int, error)
	getLikeCreatedAtFunc func(ctx context.Context, tx interface{}, postID, userID uuid.UUID) (time.Time, error)
}

var mockLikeCreatedAt = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

func (m *mockLikeRepository) InsertLike(ctx context.Context, tx interface{}, postID, userID uuid.UUID) error {
	if m.insertLikeFunc != nil {
		return m.insertLikeFunc(ctx, tx, postID, userID)
	}
	return nil
}

func (m *mockLikeRepository) DeleteLike(ctx context.Context, tx interface{}, postID, userID uuid.UUID) error {
	if m.deleteLikeFunc != nil {
		return m.deleteLikeFunc(ctx, tx, postID, userID)
	}
	return nil
}

func (m *mockLikeRepository) ExistsLike(ctx context.Context, tx interface{}, postID, userID uuid.UUID) (bool, error) {
	if m.existsLikeFunc != nil {
		return m.existsLikeFunc(ctx, tx, postID, userID)
	}
	return false, nil
}

func (m *mockLikeRepository) CountLikes(ctx context.Context, tx interface{}, postID uuid.UUID) (int, error) {
	if m.countLikesFunc != nil {
		return m.countLikesFunc(ctx, tx, postID)
	}
	return 0, nil
}

func (m *mockLikeRepository) GetLikeCreatedAt(ctx context.Context, tx interface{}, postID, userID uuid.UUID) (time.Time, error) {
	if m.getLikeCreatedAtFunc != nil {
		return m.getLikeCreatedAtFunc(ctx, tx, postID, userID)
	}
	return mockLikeCreatedAt, nil
}

// mockLikeNotificationScrubber is a mock implementation of LikeNotificationScrubber.
type mockLikeNotificationScrubber struct {
	deleteFunc func(ctx context.Context, tx interface{}, likerID, postID uuid.UUID) error
	deleted    []uuid.UUID
}

func (m *mockLikeNotificationScrubber) DeletePostLikedNotification(ctx context.Context, tx interface{}, likerID, postID uuid.UUID) error {
	m.deleted = append(m.deleted, postID)
	if m.deleteFunc != nil {
		return m.deleteFunc(ctx, tx, likerID, postID)
	}
	return nil
}

// mockOutboxInserter is a mock implementation of OutboxInserter for testing.
type mockOutboxInserter struct {
	insertTxFunc func(ctx context.Context, tx db.Tx, eventType string, payload any, idempotencyKey string) error
}

func (m *mockOutboxInserter) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	eventType := env.EventType
	payload := env.Payload
	idempotencyKey := env.IdempotencyKey
	if m.insertTxFunc != nil {
		return m.insertTxFunc(ctx, tx, eventType, payload, idempotencyKey)
	}
	return nil
}

// mockBlockChecker is a mock implementation of BlockChecker.
type mockBlockChecker struct {
	existsBlockFunc func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error)
}

func (m *mockBlockChecker) ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
	if m.existsBlockFunc != nil {
		return m.existsBlockFunc(ctx, tx, userA, userB)
	}
	return false, nil
}

// mockInvariantLogger is a mock implementation of InvariantLogger.
type mockInvariantLogger struct{}

func (m *mockInvariantLogger) LogViolation(ctx context.Context, violation application.InvariantViolation) {
	// No-op for tests
}

// TestLikeService_Like tests like operations.
func TestLikeService_Like(t *testing.T) {
	// Shared mock outbox for tests that don't verify outbox behavior
	mockOutbox := &mockOutboxInserter{}

	t.Run("likes Post successfully", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		authorID := uuid.New()
		var insertedLike bool

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
				return &entity.Post{
					ID:       postID,
					AuthorID: authorID,
					Status:   entity.StatusActive,
				}, nil
			},
		}

		likeRepo := &mockLikeRepository{
			insertLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				insertedLike = true
				return nil
			},
		}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, mockOutbox, &mockBlockChecker{}, &mockInvariantLogger{}, &mockLikeNotificationScrubber{})

		err := service.Like(context.Background(), postID, userID)

		require.NoError(t, err)
		assert.True(t, insertedLike)
	})

	t.Run("cannot like deleted Post", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
				return &entity.Post{
					ID:     postID,
					Status: entity.StatusDeleted,
				}, nil
			},
		}

		likeRepo := &mockLikeRepository{}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, mockOutbox, &mockBlockChecker{}, &mockInvariantLogger{}, &mockLikeNotificationScrubber{})

		err := service.Like(context.Background(), postID, userID)

		assert.Error(t, err)
		var deletedErr *likeentity.ErrPostDeleted
		assert.ErrorAs(t, err, &deletedErr)
	})

	t.Run("returns error when Post not found", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
				return nil, entity.ErrPostNotFound
			},
		}

		likeRepo := &mockLikeRepository{}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, mockOutbox, &mockBlockChecker{}, &mockInvariantLogger{}, &mockLikeNotificationScrubber{})

		err := service.Like(context.Background(), postID, userID)

		assert.Error(t, err)
		var notFoundErr *likeentity.ErrPostNotFound
		assert.ErrorAs(t, err, &notFoundErr)
	})

	t.Run("duplicate like is idempotent", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		authorID := uuid.New()
		insertCount := 0

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
				return &entity.Post{
					ID:       postID,
					AuthorID: authorID,
					Status:   entity.StatusActive,
				}, nil
			},
		}

		likeRepo := &mockLikeRepository{
			insertLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				insertCount++
				return nil // ON CONFLICT DO NOTHING makes this idempotent
			},
		}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, mockOutbox, &mockBlockChecker{}, &mockInvariantLogger{}, &mockLikeNotificationScrubber{})

		// Like twice
		err1 := service.Like(context.Background(), postID, userID)
		err2 := service.Like(context.Background(), postID, userID)

		assert.NoError(t, err1)
		assert.NoError(t, err2)
		assert.Equal(t, 2, insertCount, "Insert is called twice (ON CONFLICT handles dupes)")
	})
}

// TestLikeService_Unlike tests unlike operations.
func TestLikeService_Unlike(t *testing.T) {
	t.Run("unlikes Post successfully", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		var deletedLike bool

		likeRepo := &mockLikeRepository{
			deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				deletedLike = true
				return nil
			},
		}

		postRepo := &mockPostRepository{}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, nil, &mockBlockChecker{}, &mockInvariantLogger{}, &mockLikeNotificationScrubber{})

		err := service.Unlike(context.Background(), postID, userID)

		require.NoError(t, err)
		assert.True(t, deletedLike)
	})

	t.Run("unlike is idempotent", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		deleteCount := 0

		likeRepo := &mockLikeRepository{
			deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				deleteCount++
				return nil // No error even if like doesn't exist
			},
		}

		postRepo := &mockPostRepository{}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, nil, &mockBlockChecker{}, &mockInvariantLogger{}, &mockLikeNotificationScrubber{})

		// Unlike twice
		err1 := service.Unlike(context.Background(), postID, userID)
		err2 := service.Unlike(context.Background(), postID, userID)

		assert.NoError(t, err1)
		assert.NoError(t, err2)
		assert.Equal(t, 2, deleteCount)
	})
}

// TestLikeRepository_CountLikes tests counting likes.
func TestLikeRepository_CountLikes(t *testing.T) {
	t.Run("returns accurate count", func(t *testing.T) {
		postID := uuid.New()
		expectedCount := 42

		likeRepo := &mockLikeRepository{
			countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
				return expectedCount, nil
			},
		}

		count, err := likeRepo.CountLikes(context.Background(), &mockLikeTx{}, postID)

		require.NoError(t, err)
		assert.Equal(t, expectedCount, count)
	})

	t.Run("returns zero for Post with no likes", func(t *testing.T) {
		postID := uuid.New()

		likeRepo := &mockLikeRepository{
			countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
				return 0, nil
			},
		}

		count, err := likeRepo.CountLikes(context.Background(), &mockLikeTx{}, postID)

		require.NoError(t, err)
		assert.Equal(t, 0, count)
	})
}

// TestLikeRepository_ExistsLike tests checking if like exists.
func TestLikeRepository_ExistsLike(t *testing.T) {
	t.Run("returns true when like exists", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		likeRepo := &mockLikeRepository{
			existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
				return true, nil
			},
		}

		exists, err := likeRepo.ExistsLike(context.Background(), &mockLikeTx{}, postID, userID)

		require.NoError(t, err)
		assert.True(t, exists)
	})

	t.Run("returns false when like does not exist", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		likeRepo := &mockLikeRepository{
			existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
				return false, nil
			},
		}

		exists, err := likeRepo.ExistsLike(context.Background(), &mockLikeTx{}, postID, userID)

		require.NoError(t, err)
		assert.False(t, exists)
	})
}

// TestLikeRepository_InsertLike tests inserting likes with ON CONFLICT.
func TestLikeRepository_InsertLike(t *testing.T) {
	t.Run("inserts like successfully", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		var inserted bool

		likeRepo := &mockLikeRepository{
			insertLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				inserted = true
				return nil
			},
		}

		err := likeRepo.InsertLike(context.Background(), &mockLikeTx{}, postID, userID)

		require.NoError(t, err)
		assert.True(t, inserted)
	})

	t.Run("handles duplicate via ON CONFLICT DO NOTHING", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		likeRepo := &mockLikeRepository{
			insertLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				return nil // ON CONFLICT DO NOTHING prevents error
			},
		}

		// Insert twice
		err1 := likeRepo.InsertLike(context.Background(), &mockLikeTx{}, postID, userID)
		err2 := likeRepo.InsertLike(context.Background(), &mockLikeTx{}, postID, userID)

		assert.NoError(t, err1)
		assert.NoError(t, err2)
	})
}

// TestLikeRepository_DeleteLike tests deleting likes.
func TestLikeRepository_DeleteLike(t *testing.T) {
	t.Run("deletes like successfully", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		var deleted bool

		likeRepo := &mockLikeRepository{
			deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				deleted = true
				return nil
			},
		}

		err := likeRepo.DeleteLike(context.Background(), &mockLikeTx{}, postID, userID)

		require.NoError(t, err)
		assert.True(t, deleted)
	})

	t.Run("delete is idempotent", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		likeRepo := &mockLikeRepository{
			deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				return nil // No error even if like doesn't exist
			},
		}

		// Delete twice
		err1 := likeRepo.DeleteLike(context.Background(), &mockLikeTx{}, postID, userID)
		err2 := likeRepo.DeleteLike(context.Background(), &mockLikeTx{}, postID, userID)

		assert.NoError(t, err1)
		assert.NoError(t, err2)
	})
}

// TestLikeService_ErrorHandling tests error handling in service.
func TestLikeService_ErrorHandling(t *testing.T) {
	t.Run("returns database error on repository failure", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
				return &entity.Post{
					ID:     postID,
					Status: entity.StatusActive,
				}, nil
			},
		}

		likeRepo := &mockLikeRepository{
			insertLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
				return errors.New("database connection failed")
			},
		}

		mockOutbox := &mockOutboxInserter{}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, mockOutbox, &mockBlockChecker{}, &mockInvariantLogger{}, &mockLikeNotificationScrubber{})

		err := service.Like(context.Background(), postID, userID)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "insert like failed")
	})
}

// TestLikeService_IdempotencyKey tests that idempotency keys follow the correct format.
func TestLikeService_IdempotencyKey(t *testing.T) {
	t.Run("idempotency key format is post.liked.{postID}.{userID}.{likeCreatedAt}", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		authorID := uuid.New()
		var capturedIdempotencyKey string
		var capturedEventType string

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
				return &entity.Post{
					ID:       postID,
					AuthorID: authorID,
					Status:   entity.StatusActive,
				}, nil
			},
		}

		likeRepo := &mockLikeRepository{}

		outboxRepo := &mockOutboxInserter{
			insertTxFunc: func(ctx context.Context, tx db.Tx, eventType string, payload any, idempotencyKey string) error {
				capturedEventType = eventType
				capturedIdempotencyKey = idempotencyKey
				return nil
			},
		}

		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, outboxRepo, nil, nil, nil)

		err := service.Like(context.Background(), postID, userID)

		require.NoError(t, err)
		assert.Equal(t, events.EventPostLiked, capturedEventType)
		// The occurrence-scoped key: events after UNLIKE carry a fresh created_at,
		// so a re-like is never suppressed by the prior (retained) outbox key.
		assert.Equal(t, "post.liked."+postID.String()+"."+userID.String()+"."+strconv.FormatInt(mockLikeCreatedAt.UnixNano(), 10), capturedIdempotencyKey)
	})

	t.Run("LIKE after UNLIKE produces a NEW occurrence key (not the prior one)", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()
		authorID := uuid.New()
		var capturedKeys []string

		postRepo := &mockPostRepository{
			getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
				return &entity.Post{
					ID:       postID,
					AuthorID: authorID,
					Status:   entity.StatusActive,
				}, nil
			},
		}

		firstLike := mockLikeCreatedAt
		secondLike := mockLikeCreatedAt.Add(time.Nanosecond)
		createdAtCalls := 0
		likeRepo := &mockLikeRepository{
			getLikeCreatedAtFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (time.Time, error) {
				createdAtCalls++
				// Calls 1 (like) and 2 (unlike) read the SAME existing like row.
				// Only the re-like (call 3) has the fresh occurrence timestamp.
				if createdAtCalls <= 2 {
					return firstLike, nil
				}
				return secondLike, nil
			},
		}

		outboxRepo := &mockOutboxInserter{
			insertTxFunc: func(ctx context.Context, tx db.Tx, eventType string, payload any, idempotencyKey string) error {
				capturedKeys = append(capturedKeys, idempotencyKey)
				return nil
			},
		}

		scrubber := &mockLikeNotificationScrubber{}
		service := application.NewService(&mockTransactor{}, postRepo, likeRepo, outboxRepo, nil, nil, scrubber)

		// LIKE
		r1, err := service.TogglePostLike(context.Background(), postID, userID)
		require.NoError(t, err)
		assert.True(t, r1.Liked)

		// Unlike path: ExistsLike returns true, DeleteLike removes, scrubber fires.
		likeRepo.existsLikeFunc = func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return true, nil
		}
		r2, err := service.TogglePostLike(context.Background(), postID, userID)
		require.NoError(t, err)
		assert.False(t, r2.Liked)
		require.Len(t, scrubber.deleted, 1, "unlike must scrub the post.liked notification")

		// LIKE AGAIN (new occurrence, new created_at => new key)
		likeRepo.existsLikeFunc = func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return false, nil
		}
		r3, err := service.TogglePostLike(context.Background(), postID, userID)
		require.NoError(t, err)
		assert.True(t, r3.Liked)

		require.Len(t, capturedKeys, 3, "like, unlike, and the re-like each emit exactly one outbox event")
		assert.Equal(t, "post.liked."+postID.String()+"."+userID.String()+"."+strconv.FormatInt(firstLike.UnixNano(), 10), capturedKeys[0])
		assert.Equal(t, "post.unliked."+postID.String()+"."+userID.String()+"."+strconv.FormatInt(firstLike.UnixNano(), 10), capturedKeys[1])
		assert.NotEqual(t, capturedKeys[0], capturedKeys[2], "re-like after unlike must use a different idempotency key")
		assert.Equal(t, "post.liked."+postID.String()+"."+userID.String()+"."+strconv.FormatInt(secondLike.UnixNano(), 10), capturedKeys[2])
	})
}

// =============================================================================
// TogglePostLike tests
// =============================================================================

func TestTogglePostLike_ActivePostCanBeLiked(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()
	authorID := uuid.New()

	postRepo := &mockPostRepository{
		getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
			return &entity.Post{
				ID:       postID,
				AuthorID: authorID,
				Status:   entity.StatusActive,
			}, nil
		},
	}

	likeCount := 0
	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return false, nil
		},
		insertLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
			likeCount++
			return nil
		},
		countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
			return likeCount, nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, postRepo, likeRepo,
		&mockOutboxInserter{}, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	result, err := service.TogglePostLike(context.Background(), postID, userID)

	require.NoError(t, err)
	assert.True(t, result.Liked)
	assert.Equal(t, 1, result.Count)
}

func TestTogglePostLike_UnlikeWhenAlreadyLiked(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return true, nil // already liked
		},
		deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
			return nil
		},
		countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
			return 0, nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, &mockPostRepository{}, likeRepo,
		&mockOutboxInserter{}, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	result, err := service.TogglePostLike(context.Background(), postID, userID)

	require.NoError(t, err)
	assert.False(t, result.Liked)
	assert.Equal(t, 0, result.Count)
}

func TestTogglePostLike_BlockedUserCannotLike(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()
	authorID := uuid.New()

	postRepo := &mockPostRepository{
		getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
			return &entity.Post{
				ID:       postID,
				AuthorID: authorID,
				Status:   entity.StatusActive,
			}, nil
		},
	}

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return false, nil
		},
	}

	blocker := &mockBlockChecker{
		existsBlockFunc: func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
			return true, nil // blocked
		},
	}

	service := application.NewService(
		&mockTransactor{}, postRepo, likeRepo,
		&mockOutboxInserter{}, blocker, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	_, err := service.TogglePostLike(context.Background(), postID, userID)

	require.Error(t, err)
	var notFoundErr *likeentity.ErrPostNotFound
	assert.ErrorAs(t, err, &notFoundErr, "block should surface as Post-not-found to avoid leaking block info")
}

func TestTogglePostLike_DeletedPostCannotBeLiked(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()

	postRepo := &mockPostRepository{
		getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
			return &entity.Post{
				ID:     postID,
				Status: entity.StatusDeleted,
			}, nil
		},
	}

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return false, nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, postRepo, likeRepo,
		&mockOutboxInserter{}, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	_, err := service.TogglePostLike(context.Background(), postID, userID)

	require.Error(t, err)
	var deletedErr *likeentity.ErrPostDeleted
	assert.ErrorAs(t, err, &deletedErr)
}

func TestTogglePostLike_HiddenPostCannotBeLiked(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()

	postRepo := &mockPostRepository{
		getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
			return &entity.Post{
				ID:       postID,
				Status:   entity.StatusActive,
				IsHidden: true,
			}, nil
		},
	}

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return false, nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, postRepo, likeRepo,
		&mockOutboxInserter{}, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	_, err := service.TogglePostLike(context.Background(), postID, userID)

	require.Error(t, err)
	var notFoundErr *likeentity.ErrPostNotFound
	assert.ErrorAs(t, err, &notFoundErr, "hidden (moderated/private) Post must not be likeable, surfaced as not-found")
}

func TestTogglePostLike_UnlikeScrubsLikeNotification(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return true, nil // already liked → unlike path
		},
		deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
			return nil
		},
		countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
			return 0, nil
		},
	}

	scrubber := &mockLikeNotificationScrubber{}
	service := application.NewService(
		&mockTransactor{}, &mockPostRepository{}, likeRepo,
		&mockOutboxInserter{}, &mockBlockChecker{}, &mockInvariantLogger{},
		scrubber,
	)

	result, err := service.TogglePostLike(context.Background(), postID, userID)

	require.NoError(t, err)
	assert.False(t, result.Liked)
	require.Len(t, scrubber.deleted, 1, "unlike must scrub the stale post.liked notification so a re-like can notify")
	assert.Equal(t, postID, scrubber.deleted[0])
}

func TestLikeService_IsPostLikeReadable(t *testing.T) {
	postID := uuid.New()
	authorID := uuid.New()
	viewerID := uuid.New()

	activePost := func() *entity.Post {
		return &entity.Post{ID: postID, AuthorID: authorID, Status: entity.StatusActive}
	}

	t.Run("active Post is readable", func(t *testing.T) {
		service := application.NewService(
			&mockTransactor{}, &mockPostRepository{
				getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
					return activePost(), nil
				},
			}, &mockLikeRepository{}, nil, &mockBlockChecker{}, &mockInvariantLogger{},
			&mockLikeNotificationScrubber{},
		)
		ok, err := service.IsPostLikeReadable(context.Background(), &mockLikeTx{}, postID, viewerID)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("deleted Post is NOT readable", func(t *testing.T) {
		service := application.NewService(
			&mockTransactor{}, &mockPostRepository{
				getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
					return &entity.Post{ID: postID, AuthorID: authorID, Status: entity.StatusDeleted}, nil
				},
			}, &mockLikeRepository{}, nil, &mockBlockChecker{}, &mockInvariantLogger{},
			&mockLikeNotificationScrubber{},
		)
		ok, err := service.IsPostLikeReadable(context.Background(), &mockLikeTx{}, postID, viewerID)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("hidden Post is NOT readable", func(t *testing.T) {
		service := application.NewService(
			&mockTransactor{}, &mockPostRepository{
				getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
					return &entity.Post{ID: postID, AuthorID: authorID, Status: entity.StatusActive, IsHidden: true}, nil
				},
			}, &mockLikeRepository{}, nil, &mockBlockChecker{}, &mockInvariantLogger{},
			&mockLikeNotificationScrubber{},
		)
		ok, err := service.IsPostLikeReadable(context.Background(), &mockLikeTx{}, postID, viewerID)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("blocked relationship is NOT readable", func(t *testing.T) {
		service := application.NewService(
			&mockTransactor{}, &mockPostRepository{
				getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
					return activePost(), nil
				},
			}, &mockLikeRepository{}, nil, &mockBlockChecker{
				existsBlockFunc: func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
					return true, nil
				},
			}, &mockInvariantLogger{},
			&mockLikeNotificationScrubber{},
		)
		ok, err := service.IsPostLikeReadable(context.Background(), &mockLikeTx{}, postID, viewerID)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("Post author is always readable", func(t *testing.T) {
		service := application.NewService(
			&mockTransactor{}, &mockPostRepository{
				getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
					return activePost(), nil
				},
			}, &mockLikeRepository{}, nil, &mockBlockChecker{
				existsBlockFunc: func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
					return true, nil
				},
			}, &mockInvariantLogger{},
			&mockLikeNotificationScrubber{},
		)
		ok, err := service.IsPostLikeReadable(context.Background(), &mockLikeTx{}, postID, authorID)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("anonymous viewer on active Post is readable", func(t *testing.T) {
		service := application.NewService(
			&mockTransactor{}, &mockPostRepository{
				getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
					return activePost(), nil
				},
			}, &mockLikeRepository{}, nil, &mockBlockChecker{}, &mockInvariantLogger{},
			&mockLikeNotificationScrubber{},
		)
		ok, err := service.IsPostLikeReadable(context.Background(), &mockLikeTx{}, postID, uuid.Nil)
		require.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestLikeService_Like_HiddenPostRejected(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()

	postRepo := &mockPostRepository{
		getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
			return &entity.Post{
				ID:       postID,
				Status:   entity.StatusActive,
				IsHidden: true,
			}, nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, postRepo, &mockLikeRepository{},
		&mockOutboxInserter{}, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	err := service.Like(context.Background(), postID, userID)

	require.Error(t, err)
	var notFoundErr *likeentity.ErrPostNotFound
	assert.ErrorAs(t, err, &notFoundErr)
}

func TestTogglePostLike_OutboxEmittedOnLike(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()
	authorID := uuid.New()
	var capturedEventType string
	var capturedKey string

	postRepo := &mockPostRepository{
		getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
			return &entity.Post{
				ID:       postID,
				AuthorID: authorID,
				Status:   entity.StatusActive,
			}, nil
		},
	}

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return false, nil
		},
		countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
			return 1, nil
		},
	}

	outbox := &mockOutboxInserter{
		insertTxFunc: func(ctx context.Context, tx db.Tx, eventType string, payload any, idempotencyKey string) error {
			capturedEventType = eventType
			capturedKey = idempotencyKey
			return nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, postRepo, likeRepo,
		outbox, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	result, err := service.TogglePostLike(context.Background(), postID, userID)

	require.NoError(t, err)
	assert.True(t, result.Liked)
	assert.Equal(t, events.EventPostLiked, capturedEventType)
	assert.Equal(t, "post.liked."+postID.String()+"."+userID.String()+"."+strconv.FormatInt(mockLikeCreatedAt.UnixNano(), 10), capturedKey)
}

func TestTogglePostLike_NoOutboxOnUnlike(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()
	outboxCalled := false

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return true, nil // already liked → unlike path
		},
		deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
			return nil
		},
		countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
			return 0, nil
		},
	}

	outbox := &mockOutboxInserter{
		insertTxFunc: func(ctx context.Context, tx db.Tx, eventType string, payload any, idempotencyKey string) error {
			outboxCalled = true
			return nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, &mockPostRepository{}, likeRepo,
		outbox, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	result, err := service.TogglePostLike(context.Background(), postID, userID)

	require.NoError(t, err)
	assert.False(t, result.Liked)
	assert.False(t, outboxCalled, "outbox must NOT be called on unlike")
}

func TestTogglePostLike_UnlikeSkipsValidation(t *testing.T) {
	// A user who previously liked a Post should be able to unlike even if
	// the block checker would now deny a like. The unlike path intentionally
	// skips Post existence and block checks.
	postID := uuid.New()
	userID := uuid.New()

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return true, nil // already liked
		},
		deleteLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
			return nil
		},
		countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
			return 0, nil
		},
	}

	blocker := &mockBlockChecker{
		existsBlockFunc: func(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error) {
			return true, nil // blocked — should not matter for unlike
		},
	}

	service := application.NewService(
		&mockTransactor{}, &mockPostRepository{}, likeRepo,
		&mockOutboxInserter{}, blocker, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	result, err := service.TogglePostLike(context.Background(), postID, userID)

	require.NoError(t, err)
	assert.False(t, result.Liked)
}

func TestTogglePostLike_DuplicateLikeIdempotent(t *testing.T) {
	postID := uuid.New()
	userID := uuid.New()
	authorID := uuid.New()
	insertCount := 0

	postRepo := &mockPostRepository{
		getByIDFunc: func(ctx context.Context, tx interface{}, id uuid.UUID) (*entity.Post, error) {
			return &entity.Post{
				ID:       postID,
				AuthorID: authorID,
				Status:   entity.StatusActive,
			}, nil
		},
	}

	likeRepo := &mockLikeRepository{
		existsLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) (bool, error) {
			return false, nil // always "not liked" to force insert path
		},
		insertLikeFunc: func(ctx context.Context, tx interface{}, cid, uid uuid.UUID) error {
			insertCount++
			return nil // ON CONFLICT DO NOTHING
		},
		countLikesFunc: func(ctx context.Context, tx interface{}, cid uuid.UUID) (int, error) {
			return 1, nil
		},
	}

	service := application.NewService(
		&mockTransactor{}, postRepo, likeRepo,
		&mockOutboxInserter{}, &mockBlockChecker{}, &mockInvariantLogger{},
		&mockLikeNotificationScrubber{},
	)

	r1, err1 := service.TogglePostLike(context.Background(), postID, userID)
	r2, err2 := service.TogglePostLike(context.Background(), postID, userID)

	require.NoError(t, err1)
	require.NoError(t, err2)
	assert.True(t, r1.Liked)
	assert.True(t, r2.Liked)
	assert.Equal(t, 2, insertCount, "insert called twice; ON CONFLICT handles dedup at DB level")
}
