//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/identity/auth"
	notificationrepository "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	socialrepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	postEntity "github.com/hishumi/backend/internal/social/post/entity"
	postRepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// mentionRoundtripFixture holds production-composition dependencies for the
// full lifecycle test. No mocks — real DB, real repos, real worker handler.
type mentionRoundtripFixture struct {
	appDB         *db.DB
	contentSvc    *postApp.PostService
	workerHandler *NotificationEventHandler
}

func setupMentionRoundtripFixture(t *testing.T) *mentionRoundtripFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())

	contentRepository := postRepo.NewPostRepository()
	outboxRepository := outboxRepo.NewOutboxRepository(appDB)
	blockChecker := &mentionRoundtripBlockChecker{
		db:   appDB,
		repo: socialrepo.NewSocialRepository(),
	}
	accountStatusChecker := auth.NewAccountStatusCheckerDB(appDB)

	postService := postApp.NewPostService(
		contentRepository,
		nil, // likeRepo — not needed
		nil, // roleChecker — not needed for create
		accountStatusChecker,
		nil, // invariantLogger
	)
	postService.SetOutboxInserter(outboxRepository)
	postService.SetIdempotencyRepository(idempotencyRepo.NewRepository())

	workerHandler := NewNotificationEventHandler(
		appDB,
		blockChecker,
		notificationrepository.NewNotificationRepository(),
		nil, // pushSender — not needed
		accountStatusChecker,
		zaptest.NewLogger(t),
	)

	return &mentionRoundtripFixture{
		appDB:         appDB,
		contentSvc:    postService,
		workerHandler: workerHandler,
	}
}

// --- Test doubles ---

type mentionRoundtripBlockChecker struct {
	db   *db.DB
	repo interface {
		ExistsBlock(ctx context.Context, tx interface{}, userA, userB uuid.UUID) (bool, error)
	}
}

func (b *mentionRoundtripBlockChecker) ExistsBlock(ctx context.Context, userA, userB uuid.UUID) (bool, error) {
	var blocked bool
	err := b.db.WithTx(ctx, func(tx db.Tx) error {
		var innerErr error
		blocked, innerErr = b.repo.ExistsBlock(ctx, tx, userA, userB)
		return innerErr
	})
	return blocked, err
}

// --- Helpers ---

func insertRoundtripUser(t *testing.T, ctx context.Context, pool *db.DB, username string) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO users (
			id, firebase_uid, email, phone_verified, account_status,
			email_verified_at, created_at, updated_at, role
		)
		VALUES ($1, $2, $3, true, 'active', NOW(), $4, $4, 'user')
	`, userID, userID.String(), fmt.Sprintf("%s-%s@test.invalid", username, userID.String()), now)
	require.NoError(t, err)

	_, err = pool.Pool().Exec(ctx, `
		INSERT INTO user_profiles (user_id, username, avatar_url, created_at, updated_at)
		VALUES ($1, $2, NULL, $3, $3)
	`, userID, fmt.Sprintf("%s-%s", username, userID.String()), now)
	require.NoError(t, err)

	return userID
}

// ======================================================================
// TEST: Full DB roundtrip
// Create Content → Mention → Outbox → Worker → Notification
// ======================================================================

func TestMentionLifecycle_DBRoundtrip(t *testing.T) {
	fixture := setupMentionRoundtripFixture(t)
	ctx := context.Background()

	// --- SETUP: Create two users ---
	authorID := insertRoundtripUser(t, ctx, fixture.appDB, "author")
	mentionedID := insertRoundtripUser(t, ctx, fixture.appDB, "mentioned")

	// --- STEP 1: Create content with mention through canonical service ---
	var postID uuid.UUID

	err := fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
		content, _, err := fixture.contentSvc.CreatePostIdempotent(
			ctx,
			tx,
			authorID,
			uuid.NewString(),
			"Hello @mentioned user!",
			postEntity.VisibilityPublic,
			nil, nil, nil, nil,
			[]postApp.MentionOccurrenceInput{{UserID: mentionedID, StartOffset: 6, EndOffset: 16}},
			nil,
			nil,
		)
		if err != nil {
			return fmt.Errorf("CreateContentIdempotent failed: %w", err)
		}
		postID = content.ID
		return nil
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, postID)

	t.Logf("Content ID:       %s", postID)
	t.Logf("Author ID:        %s", authorID)
	t.Logf("Mentioned User ID: %s", mentionedID)

	// --- ASSERT PERSISTENCE: mention_occurrences ---
	var mentionCount int
	err = fixture.appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM mention_occurrences WHERE post_id = $1 AND user_id = $2 AND start_offset = $3 AND end_offset = $4`,
		postID, mentionedID, 6, 16,
	).Scan(&mentionCount)
	require.NoError(t, err)
	require.Equal(t, 1, mentionCount,
		"mention_occurrences must contain the canonical occurrence")
	t.Log("✅ mention_occurrences persisted")

	// --- ASSERT OUTBOX: post.mentioned event ---
	var outboxEventType string
	var outboxPayload []byte
	var outboxIdempotencyKey string
	err = fixture.appDB.Pool().QueryRow(ctx,
		`SELECT event_type, payload, idempotency_key
		 FROM outbox
		 WHERE event_type = $1
		   AND idempotency_key LIKE $2
		 ORDER BY created_at DESC LIMIT 1`,
		events.EventPostMentioned,
		fmt.Sprintf("post.mentioned.post.mentioned.%s.%%", postID.String()),
	).Scan(&outboxEventType, &outboxPayload, &outboxIdempotencyKey)
	require.NoError(t, err)
	require.Equal(t, events.EventPostMentioned, outboxEventType)

	// Parse the outbox payload
	var outboxPayloadParsed map[string]string
	err = json.Unmarshal(outboxPayload, &outboxPayloadParsed)
	require.NoError(t, err)
	require.Equal(t, postID.String(), outboxPayloadParsed["post_id"])
	require.Equal(t, authorID.String(), outboxPayloadParsed["author_id"])
	require.Equal(t, mentionedID.String(), outboxPayloadParsed["mentioned_user_id"])

	t.Logf("✅ outbox event: type=%s idempotencyKey=%s", outboxEventType, outboxIdempotencyKey)
	t.Logf("   post_id=%s author_id=%s mentioned_user_id=%s",
		outboxPayloadParsed["post_id"],
		outboxPayloadParsed["author_id"],
		outboxPayloadParsed["mentioned_user_id"])

	// --- STEP 2: Process through canonical worker handler ---
	workerEvent := event.OutboxEvent{
		ID:        uuid.New(),
		EventType: events.EventPostMentioned,
		Payload:   outboxPayload,
	}

	err = fixture.workerHandler.Handle(ctx, workerEvent)
	require.NoError(t, err, "worker Handle must succeed")
	t.Log("✅ worker processed post.mentioned event")

	// --- ASSERT NOTIFICATION ---
	var notifRecipientID, notifActorID uuid.UUID
	var notifType string
	var notifEntityID uuid.UUID
	var notifData map[string]interface{}

	err = fixture.appDB.Pool().QueryRow(ctx,
		`SELECT recipient_id, actor_id, type, entity_id, data
		 FROM notifications
		 WHERE type = $1
		   AND entity_id = $2
		   AND actor_id = $3
		 ORDER BY created_at DESC LIMIT 1`,
		events.EventPostMentioned,
		postID,
		authorID,
	).Scan(&notifRecipientID, &notifActorID, &notifType, &notifEntityID, &notifData)
	require.NoError(t, err, "notification row must exist")

	// Verify canonical notification contract
	require.Equal(t, mentionedID, notifRecipientID,
		"notification recipient must be the mentioned user")
	require.Equal(t, authorID, notifActorID,
		"notification actor must be the content author")
	require.Equal(t, events.EventPostMentioned, notifType,
		"notification type must be post.mentioned")
	require.Equal(t, postID, notifEntityID,
		"notification entity_id must be the content ID")

	// Canonical data keys
	require.NotNil(t, notifData)
	require.Equal(t, postID.String(), notifData["targetId"],
		"data[targetId] must be content ID")
	require.Equal(t, "post", notifData["targetType"],
		"data[targetType] must be 'post'")

	// No obsolete keys
	_, hasForSaleId := notifData["forSaleId"]
	_, hasAuctionId := notifData["auctionId"]
	_, hasPostId := notifData["contentId"]
	require.False(t, hasForSaleId, "no obsolete key 'forSaleId'")
	require.False(t, hasAuctionId, "no obsolete key 'auctionId'")
	require.False(t, hasPostId, "no old key 'contentId' — must use 'targetId'")

	t.Log("✅ notification persisted with canonical contract")

	// --- RUNTIME VALUES ---
	t.Log("")
	t.Log("=== RUNTIME VALUES ===")
	t.Logf("contentID:       %s", postID)
	t.Logf("authorID:        %s", authorID)
	t.Logf("mentionedUserID: %s", mentionedID)
	t.Logf("eventType:       %s", events.EventPostMentioned)
	t.Logf("idempotencyKey:  %s", outboxIdempotencyKey)
	t.Logf("notifType:       %s", notifType)
	t.Logf("targetId:        %s", notifData["targetId"])
	t.Logf("targetType:      %s", notifData["targetType"])
	t.Log("=== END RUNTIME VALUES ===")
}

// ======================================================================
// TEST: Self-mention persists the mention but emits no outbox event —
// the producer drops the self event (the worker never sees it), so no
// notification can exist either. One authority per concern.
// ======================================================================

func TestMentionLifecycle_SelfMention_NoNotification(t *testing.T) {
	fixture := setupMentionRoundtripFixture(t)
	ctx := context.Background()

	userA := insertRoundtripUser(t, ctx, fixture.appDB, "selfauthor")

	var postID uuid.UUID
	err := fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
		content, _, err := fixture.contentSvc.CreatePostIdempotent(
			ctx, tx, userA,
			uuid.NewString(),
			"Self-mention test",
			postEntity.VisibilityPublic,
			nil, nil, nil, nil,
			[]postApp.MentionOccurrenceInput{{UserID: userA, StartOffset: 0, EndOffset: 4}},
			nil,
			nil,
		)
		if err != nil {
			return err
		}
		postID = content.ID
		return nil
	})
	require.NoError(t, err)

	// Mention persisted in DB
	var mentionCount int
	err = fixture.appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM mention_occurrences WHERE post_id = $1 AND user_id = $2`,
		postID, userA,
	).Scan(&mentionCount)
	require.NoError(t, err)
	require.Equal(t, 1, mentionCount)

	// Producer contract: a self-mention writes the mention row but emits no
	// post.mentioned outbox event, so nothing downstream can notify the
	// author about themselves.
	var outboxCount int
	err = fixture.appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM outbox WHERE event_type = $1 AND idempotency_key LIKE $2`,
		events.EventPostMentioned,
		fmt.Sprintf("post.mentioned.post.mentioned.%s.%%", postID.String()),
	).Scan(&outboxCount)
	require.NoError(t, err)
	require.Equal(t, 0, outboxCount, "self-mention must not emit an outbox event")

	// No notification (belt and braces: read the table directly).
	var notifCount int
	err = fixture.appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM notifications WHERE type = $1 AND entity_id = $2`,
		events.EventPostMentioned, postID,
	).Scan(&notifCount)
	require.NoError(t, err)
	require.Equal(t, 0, notifCount, "self-mention must NOT create notification")

	t.Log("✅ self-mention: mention persisted, no outbox event, no notification")
}
