//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newCommentMentionTestHandler(pool *db.DB) *CommentHandler {
	postService := postapp.NewPostService(
		postrepo.NewPostRepository(),
		nil,
		commentListHTTPRoleChecker{},
		commentListHTTPAccountChecker{},
		nil,
	)
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	postService.SetOutboxInserter(outboxRepo.NewOutboxRepository(pool))
	postService.SetMentionRepository(postrepo.NewMentionRepository())

	commentService := postapp.NewCommentService(
		postrepo.NewPostRepository(),
		postrepo.NewCommentRepository(),
		nil, // forSaleService
		nil, // auctionValidator
		postService,
		outboxRepo.NewOutboxRepository(pool),
		idempotencyRepo.NewRepository(),
		nil, // blockChecker
		nil, // invariantLogger
	)
	commentService.SetMentionRepository(postrepo.NewMentionRepository())
	return NewCommentHandler(commentService, postService, pool, zap.NewNop())
}

func newCommentMentionRouter(handler *CommentHandler, actorID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/posts/:id/comments", func(c *gin.Context) {
		c.Set("user_id", actorID)
		handler.CreateComment(c)
	})
	router.PUT("/comments/:id", func(c *gin.Context) {
		c.Set("user_id", actorID)
		handler.UpdateComment(c)
	})
	return router
}

func performCommentMentionRequest(
	t *testing.T,
	router *gin.Engine,
	method, path, key string,
	payload map[string]any,
) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func listCommentMentionRows(t *testing.T, ctx context.Context, pool *db.DB, commentID uuid.UUID) []mentionRow {
	t.Helper()
	rows, err := pool.Pool().Query(ctx, `
		SELECT user_id, start_offset, end_offset
		FROM mention_occurrences
		WHERE comment_id = $1
		ORDER BY start_offset ASC
	`, commentID)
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

func countCommentMentionOutbox(t *testing.T, ctx context.Context, pool *db.DB, commentID uuid.UUID, eventType string) int {
	t.Helper()
	var count int
	require.NoError(t, pool.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox
		WHERE event_type = $1
		  AND payload->>'comment_id' = $2
	`, eventType, commentID.String()).Scan(&count))
	return count
}

func commentIDFromResponse(t *testing.T, w *httptest.ResponseRecorder) uuid.UUID {
	t.Helper()
	data := decodeWireCreateResponse(t, w)
	rawID, ok := data["id"].(string)
	require.True(t, ok, "create response must carry comment id")
	id, err := uuid.Parse(rawID)
	require.NoError(t, err)
	return id
}

func countCommentsForMentionTest(t *testing.T, ctx context.Context, pool *db.DB, postID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, pool.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM comments WHERE target_id = $1`, postID).Scan(&count))
	return count
}

func TestCommentMentionWrite_CreatePersistsAndNotifiesOncePerTarget(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "mention-post-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "mention-commenter-"+uuid.NewString())
	mentionedA := seedCommentListHTTPUser(t, ctx, appDB, "mention-a-"+uuid.NewString())
	mentionedB := seedCommentListHTTPUser(t, ctx, appDB, "mention-b-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)

	payload := map[string]any{
		"body": "hai @a dan @b serta @a lagi",
		"mentions": []map[string]any{
			{"user_id": mentionedA.String(), "start_offset": 4, "end_offset": 6},
			{"user_id": mentionedB.String(), "start_offset": 11, "end_offset": 13},
			{"user_id": mentionedA.String(), "start_offset": 20, "end_offset": 22},
		},
	}
	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), payload)
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	commentID := commentIDFromResponse(t, w)

	rows := listCommentMentionRows(t, ctx, appDB, commentID)
	require.Len(t, rows, 3, "repeated occurrences must be stored separately")
	require.Equal(t, mentionRow{UserID: mentionedA, StartOffset: 4, EndOffset: 6}, rows[0])
	require.Equal(t, mentionRow{UserID: mentionedB, StartOffset: 11, EndOffset: 13}, rows[1])
	require.Equal(t, mentionRow{UserID: mentionedA, StartOffset: 20, EndOffset: 22}, rows[2])

	require.Equal(t, 2, countCommentMentionOutbox(t, ctx, appDB, commentID, "comment.mentioned"),
		"one comment.mentioned event per distinct target user")
	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, commentID, "comment.created"),
		"the post author is not mentioned, so the generic notification survives")
}

func TestCommentMentionWrite_PrecedenceSuppressesGenericForMentionedPostAuthor(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "precedence-post-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "precedence-commenter-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)

	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @author",
		"mentions": []map[string]any{
			{"user_id": authorID.String(), "start_offset": 4, "end_offset": 11},
		},
	})
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	commentID := commentIDFromResponse(t, w)

	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, commentID, "comment.mentioned"))
	require.Equal(t, 0, countCommentMentionOutbox(t, ctx, appDB, commentID, "comment.created"),
		"a mentioned post author must not also receive the generic comment notification")
}

func TestCommentMentionWrite_ReplyPrecedenceSuppressesGenericReply(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "reply-post-author-"+uuid.NewString())
	parentAuthorID := seedCommentListHTTPUser(t, ctx, appDB, "reply-parent-author-"+uuid.NewString())
	replierID := seedCommentListHTTPUser(t, ctx, appDB, "reply-replier-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)

	parentRouter := newCommentMentionRouter(handler, parentAuthorID)
	parentResponse := performCommentMentionRequest(t, parentRouter, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{"body": "parent"})
	require.Equal(t, http.StatusCreated, parentResponse.Code, "body=%s", parentResponse.Body.String())
	parentID := commentIDFromResponse(t, parentResponse)

	replierRouter := newCommentMentionRouter(handler, replierID)
	w := performCommentMentionRequest(t, replierRouter, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body":      "balas @parent",
		"parent_id": parentID.String(),
		"mentions": []map[string]any{
			{"user_id": parentAuthorID.String(), "start_offset": 6, "end_offset": 13},
		},
	})
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	replyID := commentIDFromResponse(t, w)

	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, replyID, "comment.mentioned"))
	require.Equal(t, 0, countCommentMentionOutbox(t, ctx, appDB, replyID, "comment.reply"),
		"a mentioned parent author must not also receive the generic reply notification")
	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, replyID, "comment.created"),
		"the post author is not mentioned and keeps the generic reply-on-content notification")
}

func TestCommentMentionWrite_SelfMentionProducesNoEvent(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "self-mention-author-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, authorID)

	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @me",
		"mentions": []map[string]any{
			{"user_id": authorID.String(), "start_offset": 4, "end_offset": 7},
		},
	})
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	commentID := commentIDFromResponse(t, w)

	require.Len(t, listCommentMentionRows(t, ctx, appDB, commentID), 1, "the occurrence itself is still persisted")
	require.Equal(t, 0, countCommentMentionOutbox(t, ctx, appDB, commentID, "comment.mentioned"),
		"self-mention must not produce a notification event")
}

func TestCommentMentionWrite_InvalidMentionRollsBackWholeCreate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "invalid-mention-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "invalid-mention-commenter-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)

	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @ghost",
		"mentions": []map[string]any{
			{"user_id": uuid.New().String(), "start_offset": 4, "end_offset": 10},
		},
	})
	require.Equal(t, http.StatusBadRequest, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForMentionTest(t, ctx, appDB, postID),
		"an invalid mention must roll back the comment row")
}

type failingCommentMentionRepo struct{}

func (failingCommentMentionRepo) ReplaceForPost(context.Context, db.Tx, uuid.UUID, []*postentity.MentionOccurrence) error {
	return nil
}

func (failingCommentMentionRepo) ReplaceForComment(context.Context, db.Tx, uuid.UUID, []*postentity.MentionOccurrence) error {
	return context.DeadlineExceeded
}

func (failingCommentMentionRepo) ListByPostID(context.Context, db.Tx, uuid.UUID) ([]*postentity.MentionOccurrence, error) {
	return nil, nil
}

func (failingCommentMentionRepo) ListProjectionsByPostIDs(context.Context, db.Tx, []uuid.UUID) ([]*postentity.MentionProjection, error) {
	return nil, nil
}

func (failingCommentMentionRepo) ListByCommentID(context.Context, db.Tx, uuid.UUID) ([]*postentity.MentionOccurrence, error) {
	return nil, nil
}

func (failingCommentMentionRepo) ListProjectionsByCommentIDs(context.Context, db.Tx, []uuid.UUID) ([]*postentity.CommentMentionProjection, error) {
	return nil, nil
}

func TestCommentMentionWrite_PersistenceFailureRollsBackComment(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	handler.commentService.SetMentionRepository(failingCommentMentionRepo{})
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "mention-failure-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "mention-failure-commenter-"+uuid.NewString())
	mentionedID := seedCommentListHTTPUser(t, ctx, appDB, "mention-failure-target-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)

	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @target",
		"mentions": []map[string]any{
			{"user_id": mentionedID.String(), "start_offset": 4, "end_offset": 11},
		},
	})
	require.Equal(t, http.StatusInternalServerError, w.Code, "body=%s", w.Body.String())
	require.Equal(t, 0, countCommentsForMentionTest(t, ctx, appDB, postID),
		"a mention persistence failure must roll back the comment row")
}

func TestCommentMentionWrite_IdempotentReplayAndFingerprintConflict(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "mention-idem-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "mention-idem-commenter-"+uuid.NewString())
	mentionedA := seedCommentListHTTPUser(t, ctx, appDB, "mention-idem-a-"+uuid.NewString())
	mentionedB := seedCommentListHTTPUser(t, ctx, appDB, "mention-idem-b-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)
	key := uuid.NewString()

	payload := map[string]any{
		"body": "hai @a",
		"mentions": []map[string]any{
			{"user_id": mentionedA.String(), "start_offset": 4, "end_offset": 6},
		},
	}
	first := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", key, payload)
	require.Equal(t, http.StatusCreated, first.Code, "body=%s", first.Body.String())
	firstID := commentIDFromResponse(t, first)

	replay := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", key, payload)
	require.Equal(t, http.StatusCreated, replay.Code, "body=%s", replay.Body.String())
	require.Equal(t, firstID, commentIDFromResponse(t, replay), "replay must return the same comment")
	require.Len(t, listCommentMentionRows(t, ctx, appDB, firstID), 1, "replay must not duplicate occurrences")
	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, firstID, "comment.mentioned"),
		"replay must not duplicate the mention event")

	conflicting := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", key, map[string]any{
		"body": "hai @b",
		"mentions": []map[string]any{
			{"user_id": mentionedB.String(), "start_offset": 4, "end_offset": 6},
		},
	})
	require.Equal(t, http.StatusConflict, conflicting.Code, "body=%s", conflicting.Body.String())
	require.Equal(t, 1, countCommentsForMentionTest(t, ctx, appDB, postID),
		"a conflicting replay must not create a second comment")
}

func TestCommentMentionWrite_UpdateOnlyNotifiesNewlyAddedRecipients(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "update-mention-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "update-mention-commenter-"+uuid.NewString())
	keptUser := seedCommentListHTTPUser(t, ctx, appDB, "update-mention-kept-"+uuid.NewString())
	removedUser := seedCommentListHTTPUser(t, ctx, appDB, "update-mention-removed-"+uuid.NewString())
	addedUser := seedCommentListHTTPUser(t, ctx, appDB, "update-mention-added-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)

	createResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "awal @kept @removed",
		"mentions": []map[string]any{
			{"user_id": keptUser.String(), "start_offset": 5, "end_offset": 10},
			{"user_id": removedUser.String(), "start_offset": 11, "end_offset": 19},
		},
	})
	require.Equal(t, http.StatusCreated, createResponse.Code, "body=%s", createResponse.Body.String())
	commentID := commentIDFromResponse(t, createResponse)
	require.Equal(t, 2, countCommentMentionOutbox(t, ctx, appDB, commentID, "comment.mentioned"))

	updateResponse := performCommentMentionRequest(t, router, http.MethodPut, "/comments/"+commentID.String(), "", map[string]any{
		"body": "baru @kept @added",
		"mentions": []map[string]any{
			{"user_id": keptUser.String(), "start_offset": 5, "end_offset": 10},
			{"user_id": addedUser.String(), "start_offset": 11, "end_offset": 17},
		},
	})
	require.Equal(t, http.StatusOK, updateResponse.Code, "body=%s", updateResponse.Body.String())

	rows := listCommentMentionRows(t, ctx, appDB, commentID)
	require.Len(t, rows, 2, "edit must atomically replace the occurrence set")
	require.Equal(t, mentionRow{UserID: keptUser, StartOffset: 5, EndOffset: 10}, rows[0])
	require.Equal(t, mentionRow{UserID: addedUser, StartOffset: 11, EndOffset: 17}, rows[1])

	require.Equal(t, 3, countCommentMentionOutbox(t, ctx, appDB, commentID, "comment.mentioned"),
		"only the newly added recipient gets a new event; the retained mention does not")
}

func TestCommentMentionWrite_UpdateWithoutMentionsKeepsRelation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "keep-mention-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "keep-mention-commenter-"+uuid.NewString())
	mentionedID := seedCommentListHTTPUser(t, ctx, appDB, "keep-mention-target-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)

	createResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "awal @target",
		"mentions": []map[string]any{
			{"user_id": mentionedID.String(), "start_offset": 5, "end_offset": 12},
		},
	})
	require.Equal(t, http.StatusCreated, createResponse.Code, "body=%s", createResponse.Body.String())
	commentID := commentIDFromResponse(t, createResponse)

	updateResponse := performCommentMentionRequest(t, router, http.MethodPut, "/comments/"+commentID.String(), "", map[string]any{
		"body": "body saja",
	})
	require.Equal(t, http.StatusOK, updateResponse.Code, "body=%s", updateResponse.Body.String())
	require.Len(t, listCommentMentionRows(t, ctx, appDB, commentID), 1,
		"a body-only edit keeps the existing mention relation")
}

func TestCommentMentionWrite_UpdateEmptyMentionsClearsRelation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "clear-mention-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "clear-mention-commenter-"+uuid.NewString())
	mentionedID := seedCommentListHTTPUser(t, ctx, appDB, "clear-mention-target-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionRouter(handler, commenterID)

	createResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "awal @target",
		"mentions": []map[string]any{
			{"user_id": mentionedID.String(), "start_offset": 5, "end_offset": 12},
		},
	})
	require.Equal(t, http.StatusCreated, createResponse.Code, "body=%s", createResponse.Body.String())
	commentID := commentIDFromResponse(t, createResponse)

	updateResponse := performCommentMentionRequest(t, router, http.MethodPut, "/comments/"+commentID.String(), "", map[string]any{
		"body":     "tanpa mention",
		"mentions": []map[string]any{},
	})
	require.Equal(t, http.StatusOK, updateResponse.Code, "body=%s", updateResponse.Body.String())
	require.Empty(t, listCommentMentionRows(t, ctx, appDB, commentID),
		"an explicit empty mentions array removes every occurrence")
}
