//go:build integration

package http

import (
	"context"
	"testing"

	"github.com/google/uuid"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type mentionRow struct {
	UserID      uuid.UUID
	StartOffset int
	EndOffset   int
}

func listPostMentionRows(t *testing.T, ctx context.Context, pool *db.DB, postID uuid.UUID) []mentionRow {
	t.Helper()
	rows, err := pool.Pool().Query(ctx, `
		SELECT user_id, start_offset, end_offset
		FROM mention_occurrences
		WHERE post_id = $1
		ORDER BY start_offset ASC
	`, postID)
	require.NoError(t, err)
	defer rows.Close()

	out := []mentionRow{}
	for rows.Next() {
		var row mentionRow
		require.NoError(t, rows.Scan(&row.UserID, &row.StartOffset, &row.EndOffset))
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}

func countMentionOutboxEvents(t *testing.T, ctx context.Context, pool *db.DB, postID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, pool.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox
		WHERE event_type = 'post.mentioned'
		  AND payload->>'post_id' = $1
	`, postID.String()).Scan(&count))
	return count
}

func countTaggedOutboxEvents(t *testing.T, ctx context.Context, pool *db.DB, postID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, pool.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox
		WHERE event_type = 'post.tagged'
		  AND payload->>'post_id' = $1
	`, postID.String()).Scan(&count))
	return count
}

func createIdempotentPostWithMentions(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	svc *postapp.PostService,
	authorID uuid.UUID,
	key string,
	caption string,
	mentions []postapp.MentionOccurrenceInput,
	taggedUserIDs []uuid.UUID,
) (uuid.UUID, bool) {
	t.Helper()
	var postID uuid.UUID
	var created bool
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		post, wasCreated, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, key, caption, postentity.VisibilityPublic,
			nil, nil, nil, nil, mentions, taggedUserIDs, nil,
		)
		if err != nil {
			return err
		}
		postID = post.ID
		created = wasCreated
		return nil
	})
	require.NoError(t, err)
	return postID, created
}

// 1. One occurrence is stored with the exact Unicode code point offsets.
func TestPostMentionWrite_StoresSingleOccurrenceWithOffsets(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")

	postID, created := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "hello @user",
		[]postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 6, EndOffset: 11}},
		nil,
	)
	require.True(t, created)

	rows := listPostMentionRows(t, ctx, appDB, postID)
	require.Len(t, rows, 1)
	require.Equal(t, mentionedID, rows[0].UserID)
	require.Equal(t, 6, rows[0].StartOffset)
	require.Equal(t, 11, rows[0].EndOffset)
}

// 2. The same user at two different offsets produces two occurrences.
func TestPostMentionWrite_RepeatedUserProducesTwoRows(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "@user and @user",
		[]postapp.MentionOccurrenceInput{
			{UserID: mentionedID, StartOffset: 0, EndOffset: 5},
			{UserID: mentionedID, StartOffset: 10, EndOffset: 15},
		},
		nil,
	)

	rows := listPostMentionRows(t, ctx, appDB, postID)
	require.Len(t, rows, 2, "repeated occurrences must not be deduplicated")
	require.Equal(t, mentionRow{UserID: mentionedID, StartOffset: 0, EndOffset: 5}, rows[0])
	require.Equal(t, mentionRow{UserID: mentionedID, StartOffset: 10, EndOffset: 15}, rows[1])
}

// 3. Two different users produce separate occurrences and separate outbox events.
func TestPostMentionWrite_TwoUsersProduceSeparateOccurrences(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	userA := seedIdempotencyUser(t, ctx, appDB, "active")
	userB := seedIdempotencyUser(t, ctx, appDB, "active")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "@a @b",
		[]postapp.MentionOccurrenceInput{
			{UserID: userA, StartOffset: 0, EndOffset: 2},
			{UserID: userB, StartOffset: 3, EndOffset: 5},
		},
		nil,
	)

	rows := listPostMentionRows(t, ctx, appDB, postID)
	require.Len(t, rows, 2)
	require.Equal(t, userA, rows[0].UserID)
	require.Equal(t, userB, rows[1].UserID)
	require.Equal(t, 2, countMentionOutboxEvents(t, ctx, appDB, postID),
		"each distinct mentioned user gets one notification event")
}

// 4. An unknown user ID is rejected before any Post row is written.
func TestPostMentionWrite_InvalidUserIDRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	key := uuid.NewString()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, key, "hello @ghost", postentity.VisibilityPublic,
			nil, nil, nil, nil,
			[]postapp.MentionOccurrenceInput{{UserID: uuid.New(), StartOffset: 6, EndOffset: 12}},
			nil, nil,
		)
		return err
	})
	require.Error(t, err)
	require.ErrorIs(t, err, postentity.ErrInvalidMentionOccurrence)
	require.Equal(t, 0, countPostsForAuthor(t, ctx, appDB, authorID))
	require.Equal(t, 0, countIdempotencyRecord(t, ctx, appDB, authorID, key))
}

// 5. Invalid ranges are rejected.
func TestPostMentionWrite_InvalidRangeRejected(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")

	cases := []postapp.MentionOccurrenceInput{
		{UserID: mentionedID, StartOffset: -1, EndOffset: 5},
		{UserID: mentionedID, StartOffset: 5, EndOffset: 5},
		{UserID: mentionedID, StartOffset: 6, EndOffset: 2},
	}
	for _, mention := range cases {
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			_, _, err := handler.postService.CreatePostIdempotent(
				ctx, tx, authorID, uuid.NewString(), "hello @user", postentity.VisibilityPublic,
				nil, nil, nil, nil, []postapp.MentionOccurrenceInput{mention}, nil, nil,
			)
			return err
		})
		require.Error(t, err)
		require.ErrorIs(t, err, postentity.ErrInvalidMentionOccurrence)
	}
	require.Equal(t, 0, countPostsForAuthor(t, ctx, appDB, authorID))
}

// failingMentionRepo forces a persistence failure after the Post row is written
// so the surrounding transaction must roll the whole creation back.
type failingMentionRepo struct{}

func (failingMentionRepo) ReplaceForPost(context.Context, db.Tx, uuid.UUID, []*postentity.MentionOccurrence) error {
	return context.DeadlineExceeded
}
func (failingMentionRepo) ReplaceForComment(context.Context, db.Tx, uuid.UUID, []*postentity.MentionOccurrence) error {
	return nil
}
func (failingMentionRepo) ListByPostID(context.Context, db.Tx, uuid.UUID) ([]*postentity.MentionOccurrence, error) {
	return nil, nil
}
func (failingMentionRepo) ListProjectionsByPostIDs(context.Context, db.Tx, []uuid.UUID) ([]*postentity.MentionProjection, error) {
	return nil, nil
}
func (failingMentionRepo) ListByCommentID(context.Context, db.Tx, uuid.UUID) ([]*postentity.MentionOccurrence, error) {
	return nil, nil
}
func (failingMentionRepo) ListProjectionsByCommentIDs(context.Context, db.Tx, []uuid.UUID) ([]*postentity.CommentMentionProjection, error) {
	return nil, nil
}

// 6. Mention persistence failure rolls back the entire Post transaction.
func TestPostMentionWrite_PersistenceFailureRollsBackPost(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")
	key := uuid.NewString()

	svc := postapp.NewPostService(
		postrepo.NewPostRepository(),
		visibilityHTTPLikeRepository{},
		visibilityHTTPRoleChecker{},
		visibilityHTTPAccountChecker{},
		nil,
	)
	svc.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	svc.SetOutboxInserter(outboxRepo.NewOutboxRepository(appDB))
	svc.SetMentionRepository(failingMentionRepo{})

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := svc.CreatePostIdempotent(
			ctx, tx, authorID, key, "hello @user", postentity.VisibilityPublic,
			nil, nil, nil, nil,
			[]postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 6, EndOffset: 11}},
			nil, nil,
		)
		return err
	})
	require.Error(t, err)

	require.Equal(t, 0, countPostsForAuthor(t, ctx, appDB, authorID),
		"Post row must be rolled back when mention persistence fails")
	require.Equal(t, 0, countIdempotencyRecord(t, ctx, appDB, authorID, key),
		"idempotency claim must be rolled back too")
}

// 7. Repeated occurrences for one user produce exactly one notification event.
func TestPostMentionWrite_OneOutboxEventPerTargetUser(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "@user @user",
		[]postapp.MentionOccurrenceInput{
			{UserID: mentionedID, StartOffset: 0, EndOffset: 5},
			{UserID: mentionedID, StartOffset: 6, EndOffset: 11},
		},
		nil,
	)

	require.Len(t, listPostMentionRows(t, ctx, appDB, postID), 2)
	require.Equal(t, 1, countMentionOutboxEvents(t, ctx, appDB, postID),
		"notification dedup is by target user, not by occurrence")
}

// 8. Self-mention persists the occurrence but emits no notification event.
func TestPostMentionWrite_SelfMentionEmitsNoEvent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "@self",
		[]postapp.MentionOccurrenceInput{{UserID: authorID, StartOffset: 0, EndOffset: 5}},
		nil,
	)

	require.Len(t, listPostMentionRows(t, ctx, appDB, postID), 1)
	require.Equal(t, 0, countMentionOutboxEvents(t, ctx, appDB, postID),
		"self-mention must not produce a post.mentioned event")
}

// 9. Mention and Tag People remain independent for the same user.
func TestPostMentionWrite_MentionAndTagSameUserEmitSeparateEvents(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	targetID := seedIdempotencyUser(t, ctx, appDB, "active")

	postID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, uuid.NewString(), "@target",
		[]postapp.MentionOccurrenceInput{{UserID: targetID, StartOffset: 0, EndOffset: 7}},
		[]uuid.UUID{targetID},
	)

	require.Equal(t, 1, countMentionOutboxEvents(t, ctx, appDB, postID))
	require.Equal(t, 1, countTaggedOutboxEvents(t, ctx, appDB, postID))

	var mentionCount, taggedCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM mention_occurrences WHERE post_id = $1`, postID).Scan(&mentionCount))
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM post_tagged_users WHERE post_id = $1`, postID).Scan(&taggedCount))
	require.Equal(t, 1, mentionCount)
	require.Equal(t, 1, taggedCount)
}

// 10. Identical replay does not duplicate Posts, occurrences, or outbox events.
func TestPostMentionWrite_IdempotentReplayDoesNotDuplicate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")
	key := uuid.NewString()
	mentions := []postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 6, EndOffset: 11}}

	firstID, created := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, key, "hello @user", mentions, nil)
	require.True(t, created)

	secondID, created := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, key, "hello @user", mentions, nil)
	require.False(t, created)
	require.Equal(t, firstID, secondID)

	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID))
	require.Len(t, listPostMentionRows(t, ctx, appDB, firstID), 1)
	require.Equal(t, 1, countMentionOutboxEvents(t, ctx, appDB, firstID))
}

// 11. A changed occurrence payload is a different request, not a replay.
func TestPostMentionWrite_DifferentOccurrencePayloadIsNotIdentical(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")
	key := uuid.NewString()

	firstID, _ := createIdempotentPostWithMentions(
		t, ctx, tdb, handler.postService, authorID, key, "hello @user",
		[]postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 6, EndOffset: 11}},
		nil,
	)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, _, err := handler.postService.CreatePostIdempotent(
			ctx, tx, authorID, key, "hello @user", postentity.VisibilityPublic,
			nil, nil, nil, nil,
			[]postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 7, EndOffset: 12}},
			nil, nil,
		)
		return err
	})
	require.Error(t, err)
	require.ErrorIs(t, err, postentity.ErrIdempotencyConflict)

	require.Equal(t, 1, countPostsForAuthor(t, ctx, appDB, authorID))
	require.Len(t, listPostMentionRows(t, ctx, appDB, firstID), 1)
}

// 12. Both Post creation service paths persist through the canonical
// MentionRepository.
func TestPostMentionWrite_AllCreationPathsUseCanonicalRepository(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newIdempotentHandlerFromPool(appDB)
	authorID := seedIdempotencyUser(t, ctx, appDB, "active")
	mentionedID := seedIdempotencyUser(t, ctx, appDB, "active")
	profileTarget := seedIdempotencyUser(t, ctx, appDB, "active")

	t.Run("non-idempotent resource-occurrence path", func(t *testing.T) {
		var postID uuid.UUID
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			post, err := handler.postService.CreatePostWithResourceOccurrence(
				ctx, tx, authorID, "hello @user", postentity.VisibilityPublic,
				nil, nil, nil, nil, nil,
				[]postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 6, EndOffset: 11}},
			)
			if err != nil {
				return err
			}
			postID = post.ID
			return nil
		})
		require.NoError(t, err)
		rows := listPostMentionRows(t, ctx, appDB, postID)
		require.Len(t, rows, 1)
		require.Equal(t, mentionRow{UserID: mentionedID, StartOffset: 6, EndOffset: 11}, rows[0])
	})

	t.Run("idempotent resource-occurrence path", func(t *testing.T) {
		occurrence := &postentity.PostResourceOccurrenceIdentity{
			Operation:    postentity.PostResourceOccurrenceOperationShareToFeed,
			ResourceType: postentity.PostResourceOccurrenceResourceTypeProfile,
			ResourceID:   profileTarget,
		}
		var postID uuid.UUID
		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			post, _, err := handler.postService.CreatePostWithResourceOccurrenceIdempotent(
				ctx, tx, authorID, uuid.NewString(), "hello @user", postentity.VisibilityPublic,
				nil, nil, nil, occurrence, nil,
				[]postapp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 6, EndOffset: 11}},
				nil, nil,
			)
			if err != nil {
				return err
			}
			postID = post.ID
			return nil
		})
		require.NoError(t, err)
		rows := listPostMentionRows(t, ctx, appDB, postID)
		require.Len(t, rows, 1)
		require.Equal(t, mentionedID, rows[0].UserID)
	})
}
