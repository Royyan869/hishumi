//go:build integration

package http

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	commerceResponse "github.com/hishumi/backend/internal/commerce/response"
	shippingrepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	postapp "github.com/hishumi/backend/internal/social/post/application"
	postentity "github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	postdomainrepo "github.com/hishumi/backend/internal/social/post/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func newCommentCommerceMentionHandler(appDB *db.DB) *CommentHandler {
	roleChecker := auth.NewRoleCheckerDB(appDB, nil)
	postService := postapp.NewPostService(
		postrepo.NewPostRepository(),
		nil,
		commentListHTTPRoleChecker{},
		commentListHTTPAccountChecker{},
		nil,
	)
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())
	postService.SetOutboxInserter(outboxRepo.NewOutboxRepository(appDB))
	postService.SetMentionRepository(postrepo.NewMentionRepository())

	forSaleSvc := forsaleApp.NewForSaleService(forsaleApp.ForSaleServiceDependencies{
		ForSaleRepo:         forsaleRepo.NewForSaleRepository(),
		ProductRepo:         productRepoImpl.NewProductRepository(),
		ProductShippingRepo: shippingrepo.NewProductShippingSetupRepository(nil),
		ChatRepo:            chatRepo.NewChatRepository(),
	})
	commentService := postapp.NewCommentService(
		postrepo.NewPostRepository(),
		postrepo.NewCommentRepository(),
		forSaleSvc,
		auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil),
		postService,
		outboxRepo.NewOutboxRepository(appDB),
		idempotencyRepo.NewRepository(),
		nil,
		nil,
	)
	commentService.SetCommerceReferenceValidator(
		commerceResponse.NewValidator(forSaleSvc, auctionRepo.NewAuctionRepository()),
	)
	commentService.SetCommentMediaRepository(postrepo.NewCommentMediaRepository())
	commentService.SetMentionRepository(postrepo.NewMentionRepository())
	return NewCommentHandler(commentService, postService, roleChecker, appDB, zap.NewNop())
}

func newCommerceMentionRouter(handler *CommentHandler, actorID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("user_id", actorID)
		c.Next()
	})
	router.POST("/posts/:id/comments/reference", handler.CreateCommerceReferenceComment)
	router.GET("/posts/:id/comments", handler.ListComments)
	return router
}

// projectionFailingMentionRepo delegates every write to the canonical repo but
// fails only the read projection, modelling a projection-query outage after a
// successful write.
type projectionFailingMentionRepo struct {
	delegate postdomainrepo.MentionRepository
}

func (r projectionFailingMentionRepo) ReplaceForPost(ctx context.Context, tx db.Tx, postID uuid.UUID, occurrences []*postentity.MentionOccurrence) error {
	return r.delegate.ReplaceForPost(ctx, tx, postID, occurrences)
}

func (r projectionFailingMentionRepo) ReplaceForComment(ctx context.Context, tx db.Tx, commentID uuid.UUID, occurrences []*postentity.MentionOccurrence) error {
	return r.delegate.ReplaceForComment(ctx, tx, commentID, occurrences)
}

func (r projectionFailingMentionRepo) ListByPostID(ctx context.Context, tx db.Tx, postID uuid.UUID) ([]*postentity.MentionOccurrence, error) {
	return r.delegate.ListByPostID(ctx, tx, postID)
}

func (r projectionFailingMentionRepo) ListProjectionsByPostIDs(ctx context.Context, tx db.Tx, postIDs []uuid.UUID) ([]*postentity.MentionProjection, error) {
	return r.delegate.ListProjectionsByPostIDs(ctx, tx, postIDs)
}

func (r projectionFailingMentionRepo) ListByCommentID(ctx context.Context, tx db.Tx, commentID uuid.UUID) ([]*postentity.MentionOccurrence, error) {
	return r.delegate.ListByCommentID(ctx, tx, commentID)
}

func (r projectionFailingMentionRepo) ListProjectionsByCommentIDs(context.Context, db.Tx, []uuid.UUID) ([]*postentity.CommentMentionProjection, error) {
	return nil, errors.New("comment mention projection unavailable")
}

func TestCommerceReferenceCommentMention_WritesOccurrencesAndNotifications(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentCommerceMentionHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "cr-mention-author-"+uuid.NewString())
	sellerID := seedCommentListHTTPUser(t, ctx, appDB, "cr-mention-seller-"+uuid.NewString())
	seedCommentSellerAuthority(t, ctx, appDB, sellerID)
	userA := seedCommentListHTTPUser(t, ctx, appDB, "cr-mention-a-"+uuid.NewString())
	userB := seedCommentListHTTPUser(t, ctx, appDB, "cr-mention-b-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, sellerID, "active")
	router := newCommerceMentionRouter(handler, sellerID)

	payload := map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "cek @a @b @a",
		"mentions": []map[string]any{
			{"user_id": userA.String(), "start_offset": 4, "end_offset": 6},
			{"user_id": userB.String(), "start_offset": 7, "end_offset": 9},
			{"user_id": userA.String(), "start_offset": 10, "end_offset": 12},
		},
	}
	key := uuid.NewString()
	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments/reference", key, payload)
	require.Equal(t, http.StatusCreated, w.Code, "body=%s", w.Body.String())
	created := decodeCommentResponse(t, w)
	require.Len(t, created.Mentions, 3, "repeated occurrences must survive the commerce-reference create response")

	rows := listCommentMentionRows(t, ctx, appDB, created.ID)
	require.Len(t, rows, 3)
	require.Equal(t, mentionRow{UserID: userA, StartOffset: 4, EndOffset: 6}, rows[0])
	require.Equal(t, mentionRow{UserID: userB, StartOffset: 7, EndOffset: 9}, rows[1])
	require.Equal(t, mentionRow{UserID: userA, StartOffset: 10, EndOffset: 12}, rows[2])

	require.Equal(t, 2, countCommentMentionOutbox(t, ctx, appDB, created.ID, "comment.mentioned"),
		"one comment.mentioned per distinct target")
	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, created.ID, "seller.response"),
		"the post owner is not mentioned, so the generic seller.response survives")

	// Same key + same payload replays without duplicating occurrences or events.
	replay := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments/reference", key, payload)
	require.Equal(t, http.StatusCreated, replay.Code, "body=%s", replay.Body.String())
	require.Equal(t, created.ID, decodeCommentResponse(t, replay).ID)
	require.Len(t, listCommentMentionRows(t, ctx, appDB, created.ID), 3)
	require.Equal(t, 2, countCommentMentionOutbox(t, ctx, appDB, created.ID, "comment.mentioned"))

	// Same key + different mention set is a conflict, not a silent replacement.
	conflict := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments/reference", key, map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "cek @a @b @a",
		"mentions": []map[string]any{
			{"user_id": userB.String(), "start_offset": 4, "end_offset": 6},
		},
	})
	require.Equal(t, http.StatusConflict, conflict.Code, "body=%s", conflict.Body.String())
}

func TestCommerceReferenceCommentMention_PrecedenceAndSelfMention(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentCommerceMentionHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "cr-prec-author-"+uuid.NewString())
	sellerID := seedCommentListHTTPUser(t, ctx, appDB, "cr-prec-seller-"+uuid.NewString())
	seedCommentSellerAuthority(t, ctx, appDB, sellerID)
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, sellerID, "active")
	router := newCommerceMentionRouter(handler, sellerID)

	// Post owner mentioned: comment.mentioned replaces the generic seller.response.
	precedence := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments/reference", uuid.NewString(), map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "cek @owner",
		"mentions": []map[string]any{
			{"user_id": authorID.String(), "start_offset": 4, "end_offset": 10},
		},
	})
	require.Equal(t, http.StatusCreated, precedence.Code, "body=%s", precedence.Body.String())
	precedenceID := decodeCommentResponse(t, precedence).ID
	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, precedenceID, "comment.mentioned"))
	require.Equal(t, 0, countCommentMentionOutbox(t, ctx, appDB, precedenceID, "seller.response"),
		"a mentioned post owner must not also receive the generic seller response")

	// Self-mention: occurrence is stored, but no self notification is emitted.
	selfMention := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments/reference", uuid.NewString(), map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "cek @self",
		"mentions": []map[string]any{
			{"user_id": sellerID.String(), "start_offset": 4, "end_offset": 9},
		},
	})
	require.Equal(t, http.StatusCreated, selfMention.Code, "body=%s", selfMention.Body.String())
	selfID := decodeCommentResponse(t, selfMention).ID
	require.Len(t, listCommentMentionRows(t, ctx, appDB, selfID), 1)
	require.Equal(t, 0, countCommentMentionOutbox(t, ctx, appDB, selfID, "comment.mentioned"))
	require.Equal(t, 1, countCommentMentionOutbox(t, ctx, appDB, selfID, "seller.response"),
		"self-mention does not suppress the unrelated post-owner notification")
}

func TestCommentMentionRead_ProjectionFailureFailsCreateUpdateList(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentMentionTestHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "proj-fail-author-"+uuid.NewString())
	commenterID := seedCommentListHTTPUser(t, ctx, appDB, "proj-fail-commenter-"+uuid.NewString())
	mentionedID := seedCommentListHTTPUser(t, ctx, appDB, "proj-fail-target-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	router := newCommentMentionReadRouter(handler, commenterID)

	createResponse := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "hai @target",
		"mentions": []map[string]any{
			{"user_id": mentionedID.String(), "start_offset": 4, "end_offset": 11},
		},
	})
	require.Equal(t, http.StatusCreated, createResponse.Code, "body=%s", createResponse.Body.String())
	commentID := decodeCommentResponse(t, createResponse).ID

	handler.commentService.SetMentionRepository(projectionFailingMentionRepo{delegate: postrepo.NewMentionRepository()})

	listResponse := performCommentMentionRequest(t, router, http.MethodGet, "/posts/"+postID.String()+"/comments?limit=20", "", nil)
	require.Equal(t, http.StatusInternalServerError, listResponse.Code,
		"projection failure must fail the list instead of returning comments without mentions")

	updateResponse := performCommentMentionRequest(t, router, http.MethodPut, "/comments/"+commentID.String(), "", map[string]any{
		"body": "body saja",
	})
	require.Equal(t, http.StatusInternalServerError, updateResponse.Code,
		"projection failure must fail the update response")

	createAfterFailure := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments", uuid.NewString(), map[string]any{
		"body": "tanpa mention",
	})
	require.Equal(t, http.StatusInternalServerError, createAfterFailure.Code,
		"projection failure must fail the create response even when no mention was supplied")
}

func TestCommerceReferenceCommentMention_PersistenceFailureRollsBackComment(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentCommerceMentionHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "cr-rollback-author-"+uuid.NewString())
	sellerID := seedCommentListHTTPUser(t, ctx, appDB, "cr-rollback-seller-"+uuid.NewString())
	seedCommentSellerAuthority(t, ctx, appDB, sellerID)
	mentionedID := seedCommentListHTTPUser(t, ctx, appDB, "cr-rollback-target-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, sellerID, "active")
	router := newCommerceMentionRouter(handler, sellerID)

	handler.commentService.SetMentionRepository(failingCommentMentionRepo{})
	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments/reference", uuid.NewString(), map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "cek @target",
		"mentions": []map[string]any{
			{"user_id": mentionedID.String(), "start_offset": 4, "end_offset": 11},
		},
	})
	require.Equal(t, http.StatusInternalServerError, w.Code, "body=%s", w.Body.String())

	require.Equal(t, 0, countCommentsForMentionTest(t, ctx, appDB, postID),
		"mention persistence failure must roll back the commerce-reference comment")
	var referenceCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM comment_commerce_references ccr
		JOIN comments c ON c.id = ccr.comment_id
		WHERE c.target_id = $1
	`, postID).Scan(&referenceCount))
	require.Zero(t, referenceCount, "the commerce reference row must roll back with the comment")
	var mentionCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM mention_occurrences WHERE user_id = $1
	`, mentionedID).Scan(&mentionCount))
	require.Zero(t, mentionCount)
}

func TestCommerceReferenceCommentMention_ProjectionFailureFailsResponse(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	handler := newCommentCommerceMentionHandler(appDB)
	authorID := seedCommentListHTTPUser(t, ctx, appDB, "cr-proj-author-"+uuid.NewString())
	sellerID := seedCommentListHTTPUser(t, ctx, appDB, "cr-proj-seller-"+uuid.NewString())
	seedCommentSellerAuthority(t, ctx, appDB, sellerID)
	mentionedID := seedCommentListHTTPUser(t, ctx, appDB, "cr-proj-target-"+uuid.NewString())
	postID := seedCommentListHTTPPost(t, ctx, appDB, handler, authorID)
	fpsID := seedCommentCommerceFPS(t, ctx, appDB, sellerID, "active")
	router := newCommerceMentionRouter(handler, sellerID)

	handler.commentService.SetMentionRepository(projectionFailingMentionRepo{delegate: postrepo.NewMentionRepository()})
	w := performCommentMentionRequest(t, router, http.MethodPost, "/posts/"+postID.String()+"/comments/reference", uuid.NewString(), map[string]any{
		"resource_reference": map[string]any{
			"resource_type": "for_sale",
			"resource_id":   fpsID.String(),
		},
		"body": "cek @target",
		"mentions": []map[string]any{
			{"user_id": mentionedID.String(), "start_offset": 4, "end_offset": 11},
		},
	})
	require.Equal(t, http.StatusInternalServerError, w.Code,
		"commerce-reference create must not return success without canonical mentions")

	// The write itself is atomic and committed before the failing response
	// projection; the occurrence exists so a retry can hydrate it once the
	// projection authority recovers.
	var count int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM mention_occurrences WHERE user_id = $1
	`, mentionedID).Scan(&count))
	require.Equal(t, 1, count)
}
