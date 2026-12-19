//go:build integration

package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatInfraRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/internal/realtime"
	socialInfraRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/rate"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type unreadIntegrationFixture struct {
	tdb     *testdb.TestDB
	appDB   *db.DB
	service *chatApp.Service
	handler *Handler
	outbox  *recordingUnreadOutbox
}

type unreadOutboxInsert struct {
	eventType string
	payload   map[string]any
	key       string
}

type recordingUnreadOutbox struct {
	mu      sync.Mutex
	inserts []unreadOutboxInsert
}

func (r *recordingUnreadOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	eventType := env.EventType
	payload := env.Payload
	idempotencyKey := env.IdempotencyKey
	data, ok := payload.(map[string]any)
	if !ok {
		return fmt.Errorf("payload type %T, want map[string]any", payload)
	}

	cloned := make(map[string]any, len(data))
	for k, v := range data {
		cloned[k] = v
	}

	r.mu.Lock()
	r.inserts = append(r.inserts, unreadOutboxInsert{
		eventType: eventType,
		payload:   cloned,
		key:       idempotencyKey,
	})
	r.mu.Unlock()

	return nil
}

func (r *recordingUnreadOutbox) snapshot() []unreadOutboxInsert {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]unreadOutboxInsert, len(r.inserts))
	copy(out, r.inserts)
	return out
}

type unreadUpsertFailureRepo struct {
	chatRepo.Repository
	err error
}

func (r *unreadUpsertFailureRepo) AdvanceReadState(context.Context, interface{}, *chatEntity.ChatReadState) (*chatEntity.ChatReadState, error) {
	return nil, r.err
}

func newUnreadIntegrationFixture(t *testing.T) *unreadIntegrationFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())
	outbox := &recordingUnreadOutbox{}

	service := chatApp.NewService(
		appDB,
		chatInfraRepo.NewChatRepository(),
		socialInfraRepo.NewSocialRepository(),
		outbox,
		rate.NewRateLimiter(),
		nil,
		nil,
		nil,
		zap.NewNop(),
	)

	handler := NewHandler(
		service,
		nil,
		nil,
		appDB,
		zap.NewNop(),
	)

	return &unreadIntegrationFixture{
		tdb:     tdb,
		appDB:   appDB,
		service: service,
		handler: handler,
		outbox:  outbox,
	}
}

func insertUnreadTestUser(t *testing.T, ctx context.Context, pool *db.DB) uuid.UUID {
	t.Helper()

	userID := uuid.New()
	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO users (
			id, firebase_uid, email, email_verified_at, phone_verified,
			account_status, created_at, updated_at, role
		)
		VALUES ($1, $2, $3, NOW(), true, 'active', NOW(), NOW(), 'user')
	`, userID, userID.String(), userID.String()+"@test.invalid")
	require.NoError(t, err)
	return userID
}

func insertUnreadTestRoom(t *testing.T, ctx context.Context, pool *db.DB, participantA, participantB uuid.UUID) uuid.UUID {
	t.Helper()

	if participantA.String() > participantB.String() {
		participantA, participantB = participantB, participantA
	}

	roomID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO chat_rooms (
			id, room_type, participant_a, participant_b, created_at, updated_at, last_message_at
		)
		VALUES ($1, 'direct', $2, $3, $4, $4, $4)
	`, roomID, participantA, participantB, now)
	require.NoError(t, err)
	return roomID
}

func insertUnreadTestMessage(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	roomID, senderID uuid.UUID,
	body string,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()

	return insertUnreadTestMessageWithID(t, ctx, pool, uuid.New(), roomID, senderID, body, createdAt)
}

func insertUnreadTestMessageWithID(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	messageID, roomID, senderID uuid.UUID,
	body string,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO chat_messages (
			id, room_id, sender_id, message_type, body, attachment_json,
			idempotency_key, command_fingerprint, created_at
		)
		VALUES ($1, $2, $3, 'text', $4, NULL, $5, $6, $7)
	`, messageID, roomID, senderID, body, uuid.NewString(), chatEntity.ComputeCommandFingerprint(senderID, chatEntity.MessageTypeText, &body, nil, nil), createdAt)
	require.NoError(t, err)
	return messageID
}

func insertUnreadTestMessageWithAttachment(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	roomID, senderID uuid.UUID,
	body *string,
	attachmentJSON string,
	createdAt time.Time,
) uuid.UUID {
	t.Helper()

	messageID := uuid.New()
	var parsedAttachment map[string]interface{}
	if attachmentJSON != "" && attachmentJSON != "null" {
		_ = json.Unmarshal([]byte(attachmentJSON), &parsedAttachment)
	}

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO chat_messages (
			id, room_id, sender_id, message_type, body, attachment_json,
			idempotency_key, command_fingerprint, created_at
		)
		VALUES ($1, $2, $3, 'text', $4, $5::jsonb, $6, $7, $8)
	`, messageID, roomID, senderID, body, attachmentJSON, uuid.NewString(), chatEntity.ComputeCommandFingerprint(senderID, chatEntity.MessageTypeText, body, parsedAttachment, nil), createdAt)
	require.NoError(t, err)
	return messageID
}

func upsertUnreadTestReadState(t *testing.T, ctx context.Context, pool *db.DB, roomID, userID uuid.UUID, lastReadAt time.Time) {
	t.Helper()

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO chat_read_states (room_id, user_id, last_read_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (room_id, user_id)
		DO UPDATE SET last_read_at = EXCLUDED.last_read_at
	`, roomID, userID, lastReadAt)
	require.NoError(t, err)
}

func setUnreadTestReadBoundary(
	t *testing.T,
	ctx context.Context,
	pool *db.DB,
	roomID, userID, messageID uuid.UUID,
	lastReadAt time.Time,
) {
	t.Helper()

	_, err := pool.Pool().Exec(ctx, `
		INSERT INTO chat_read_states (room_id, user_id, last_read_at, last_read_message_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (room_id, user_id)
		DO UPDATE SET last_read_at = EXCLUDED.last_read_at,
		              last_read_message_id = EXCLUDED.last_read_message_id
	`, roomID, userID, lastReadAt, messageID)
	require.NoError(t, err)
}

func getUnreadHTTPCount(t *testing.T, router *gin.Engine, roomID uuid.UUID) int {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/unread", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok, "expected data envelope, got %s", w.Body.String())

	return int(data["unread_count"].(float64))
}

func markReadHTTP(t *testing.T, router *gin.Engine, roomID uuid.UUID) int {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/rooms/"+roomID.String()+"/read", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code
}

func markReadHTTPBody(t *testing.T, router *gin.Engine, roomID uuid.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/rooms/"+roomID.String()+"/read", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func newUnreadAuthRouter(userID uuid.UUID, handler *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})

	chatRoutes := router.Group("/api/v1/chat")
	chatRoutes.POST("/rooms/:room_id/read", handler.MarkAsRead)
	chatRoutes.GET("/rooms/:room_id/unread", handler.GetUnreadCount)

	return router
}

func newChatHTTPRouter(userID uuid.UUID, handler *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})

	chat := router.Group("/api/v1/chat/rooms")
	chat.GET("/:room_id/messages", handler.ListMessages)
	return router
}

func getChatMessagesHTTPResponse(t *testing.T, router *gin.Engine, roomID uuid.UUID) (int, map[string]any) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/messages", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		return w.Code, nil
	}

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return w.Code, resp
}

// TestChatUnreadSummary_PostgresBacked proves the badge projection is
// server-wide: total unread and the non-zero room count come from the SAME
// canonical authority as each room's unread, and are independent of how many
// rooms a client page happens to load.
func TestChatUnreadSummary_PostgresBacked(t *testing.T) {
	ctx := context.Background()
	fixture := newUnreadIntegrationFixture(t)

	userA := insertUnreadTestUser(t, ctx, fixture.appDB)
	userB := insertUnreadTestUser(t, ctx, fixture.appDB)
	userC := insertUnreadTestUser(t, ctx, fixture.appDB)

	roomAB := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
	roomAC := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userC)

	// Two unread messages in room A↔B, one in room A↔C.
	for _, body := range []string{"b1", "b2"} {
		if _, err := fixture.service.SendTextMessage(ctx, roomAB, userB, body, uuid.NewString()); err != nil {
			require.NoError(t, err)
		}
	}
	if _, err := fixture.service.SendTextMessage(ctx, roomAC, userC, "c1", uuid.NewString()); err != nil {
		require.NoError(t, err)
	}

	summaryA, err := fixture.service.GetUnreadSummary(ctx, userA)
	require.NoError(t, err)
	require.Equal(t, 3, summaryA.TotalUnread)
	require.Equal(t, 2, summaryA.UnreadRoomCount)

	// Each individual room still reports its own canonical count.
	countAB, err := fixture.service.GetUnreadCount(ctx, roomAB, userA)
	require.NoError(t, err)
	require.Equal(t, 2, countAB)
	countAC, err := fixture.service.GetUnreadCount(ctx, roomAC, userA)
	require.NoError(t, err)
	require.Equal(t, 1, countAC)

	// Senders have already advanced their own read cursor.
	summaryB, err := fixture.service.GetUnreadSummary(ctx, userB)
	require.NoError(t, err)
	require.Equal(t, 0, summaryB.TotalUnread)
	require.Equal(t, 0, summaryB.UnreadRoomCount)
}

func assertUnreadParity(
	t *testing.T,
	fixture *unreadIntegrationFixture,
	router *gin.Engine,
	roomID, userID uuid.UUID,
	want int,
) {
	t.Helper()

	gotService, err := fixture.service.GetUnreadCount(context.Background(), roomID, userID)
	require.NoError(t, err)
	require.Equal(t, want, gotService)

	summary, err := fixture.service.GetUnreadCountsByRooms(context.Background(), []uuid.UUID{roomID}, userID)
	require.NoError(t, err)
	require.Equal(t, want, summary[roomID])

	gotHTTP := getUnreadHTTPCount(t, router, roomID)
	require.Equal(t, want, gotHTTP)
}

func latestRoomUpdatedForRecipient(t *testing.T, inserts []unreadOutboxInsert, recipientID uuid.UUID) map[string]any {
	t.Helper()

	for i := len(inserts) - 1; i >= 0; i-- {
		insert := inserts[i]
		if insert.eventType != realtime.EventTypeChatRoomUpdated {
			continue
		}
		if insert.payload["recipient_id"] == recipientID.String() {
			return insert.payload
		}
	}

	t.Fatalf("no chat.room.updated event found for recipient %s", recipientID)
	return nil
}

func TestChatUnreadRuntimeClosure_PostgresBacked(t *testing.T) {
	ctx := context.Background()
	fixture := newUnreadIntegrationFixture(t)

	t.Run("visible incoming message and sender invariant", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		message, err := fixture.service.SendTextMessage(ctx, roomID, userB, "hello A", uuid.NewString())
		require.NoError(t, err)

		countA, err := fixture.service.GetUnreadCount(ctx, roomID, userA)
		require.NoError(t, err)
		require.Equal(t, 1, countA)

		countB, err := fixture.service.GetUnreadCount(ctx, roomID, userB)
		require.NoError(t, err)
		require.Equal(t, 0, countB)

		stateB, err := fixture.service.GetReadState(ctx, roomID, userB)
		require.NoError(t, err)
		require.WithinDuration(t, message.CreatedAt, stateB.LastReadAt, time.Microsecond, "sender cursor should advance to the message timestamp")

		events := fixture.outbox.snapshot()
		require.GreaterOrEqual(t, len(events), 3)

		recipientA := latestRoomUpdatedForRecipient(t, events, userA)
		require.Equal(t, 1, recipientA["unread_count"])
		recipientB := latestRoomUpdatedForRecipient(t, events, userB)
		require.Equal(t, 0, recipientB["unread_count"])
	})

	t.Run("sender read-state rollback is atomic", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		repo := &unreadUpsertFailureRepo{
			Repository: chatInfraRepo.NewChatRepository(),
			err:        errors.New("injected read-state failure"),
		}

		service := chatApp.NewService(
			fixture.appDB,
			repo,
			socialInfraRepo.NewSocialRepository(),
			&recordingUnreadOutbox{},
			rate.NewRateLimiter(),
			nil,
			nil,
			nil,
			zap.NewNop(),
		)

		_, err := service.SendTextMessage(ctx, roomID, userB, "must rollback", uuid.NewString())
		require.Error(t, err)

		var messageCount, readStateCount int
		require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM chat_messages WHERE room_id = $1`, roomID).Scan(&messageCount))
		require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM chat_read_states WHERE room_id = $1 AND user_id = $2`, roomID, userB).Scan(&readStateCount))
		require.Equal(t, 0, messageCount)
		require.Equal(t, 0, readStateCount)
	})

	t.Run("multiple unread messages and room summary parity", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		_, err := fixture.service.SendTextMessage(ctx, roomID, userB, "one", uuid.NewString())
		require.NoError(t, err)
		_, err = fixture.service.SendTextMessage(ctx, roomID, userB, "two", uuid.NewString())
		require.NoError(t, err)
		_, err = fixture.service.SendTextMessage(ctx, roomID, userB, "three", uuid.NewString())
		require.NoError(t, err)

		assertUnreadParity(t, fixture, routerA, roomID, userA, 3)
	})

	t.Run("mark read is idempotent and monotonic", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		_, err := fixture.service.SendTextMessage(ctx, roomID, userB, "one", uuid.NewString())
		require.NoError(t, err)
		_, err = fixture.service.SendTextMessage(ctx, roomID, userB, "two", uuid.NewString())
		require.NoError(t, err)

		beforeFirstRead := time.Now().UTC().Add(-time.Second)
		require.Equal(t, http.StatusOK, markReadHTTP(t, routerA, roomID))

		countAfterFirst, err := fixture.service.GetUnreadCount(ctx, roomID, userA)
		require.NoError(t, err)
		require.Equal(t, 0, countAfterFirst)

		stateAfterFirst, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.False(t, stateAfterFirst.LastReadAt.Before(beforeFirstRead),
			"server read time must not be earlier than the request")
		require.False(t, stateAfterFirst.LastReadAt.After(time.Now().UTC()),
			"server read time must not come from the future")

		eventsBeforeRepeat := len(fixture.outbox.snapshot())
		require.Equal(t, http.StatusOK, markReadHTTP(t, routerA, roomID))
		eventsAfterRepeat := len(fixture.outbox.snapshot())
		require.Equal(t, eventsBeforeRepeat, eventsAfterRepeat)

		stateAfterRepeat, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.False(t, stateAfterRepeat.LastReadAt.Before(stateAfterFirst.LastReadAt),
			"read cursor must be monotonically non-decreasing")

		assertUnreadParity(t, fixture, routerA, roomID, userA, 0)
	})

	t.Run("server read time ignores a client supplied timestamp", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		_, err := fixture.service.SendTextMessage(ctx, roomID, userB, "read me", uuid.NewString())
		require.NoError(t, err)

		before := time.Now().UTC().Add(-time.Second)
		future := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339Nano)
		w := markReadHTTPBody(t, routerA, roomID, fmt.Sprintf(`{"timestamp":"%s"}`, future))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var resp map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		data, ok := resp["data"].(map[string]any)
		require.True(t, ok, "expected data envelope, got %s", w.Body.String())
		require.Equal(t, float64(0), data["unread_count"])
		lastReadRaw, ok := data["last_read_at"].(string)
		require.True(t, ok, "read response must carry canonical last_read_at")
		lastReadAt, err := time.Parse(time.RFC3339Nano, lastReadRaw)
		require.NoError(t, err)
		require.False(t, lastReadAt.Before(before), "read time must be server-issued")
		require.False(t, lastReadAt.After(time.Now().UTC()), "client future time must be ignored")

		state, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.False(t, state.LastReadAt.After(time.Now().UTC()),
			"database cursor must never be the client's future timestamp")
	})

	t.Run("message created after the server read instant stays unread", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		// Simulate a message whose creation time is ahead of the server read
		// instant (the class of state a device-clock-ahead client used to be
		// able to mark read prematurely).
		insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "future", time.Now().UTC().Add(time.Hour))

		require.Equal(t, http.StatusOK, markReadHTTP(t, routerA, roomID))
		require.Equal(t, 1, getUnreadHTTPCount(t, routerA, roomID),
			"a message not yet read must not be cleared by the read cursor")

		state, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.False(t, state.LastReadAt.After(time.Now().UTC()),
			"server read cursor cannot advance to a client/message future time")
	})

	t.Run("displayed boundary keeps a newer unseen message unread", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		displayedAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
		displayedID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "displayed", displayedAt)
		insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "unseen", time.Now().UTC().Add(-time.Minute))

		w := markReadHTTPBody(t, routerA, roomID,
			fmt.Sprintf(`{"last_message_id":"%s"}`, displayedID.String()))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var resp map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		data, ok := resp["data"].(map[string]any)
		require.True(t, ok, "expected data envelope, got %s", w.Body.String())
		require.Equal(t, float64(1), data["unread_count"],
			"a message that arrived after the rendered page must stay unread")

		state, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.WithinDuration(t, displayedAt, state.LastReadAt, time.Microsecond,
			"read cursor must be the server-stored displayed message time")
	})

	t.Run("foreign message boundary fails closed", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		userC := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		otherRoom := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userC)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "unread", time.Now().UTC().Add(-time.Minute))
		foreignID := insertUnreadTestMessage(t, ctx, fixture.appDB, otherRoom, userC, "foreign", time.Now().UTC().Add(-time.Minute))

		w := markReadHTTPBody(t, routerA, roomID,
			fmt.Sprintf(`{"last_message_id":"%s"}`, foreignID.String()))
		require.Equal(t, http.StatusNotFound, w.Code, w.Body.String())

		var readStateCount int
		require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `
			SELECT COUNT(*)
			FROM chat_read_states
			WHERE room_id = $1 AND user_id = $2
		`, roomID, userA).Scan(&readStateCount))
		require.Equal(t, 0, readStateCount)
	})

	t.Run("hidden before read exits unread immediately", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		moderator := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		message, err := fixture.service.SendTextMessage(ctx, roomID, userB, "hide me", uuid.NewString())
		require.NoError(t, err)
		require.Equal(t, 1, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))

		err = fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
			return fixture.service.SoftHideForModeration(ctx, tx, message.ID, moderator, "moderation hide", "hide-before-read")
		})
		require.NoError(t, err)

		assertUnreadParity(t, fixture, routerA, roomID, userA, 0)

		recipientA := latestRoomUpdatedForRecipient(t, fixture.outbox.snapshot(), userA)
		require.Equal(t, 0, recipientA["unread_count"])
	})

	t.Run("hidden after read keeps the cursor monotonic", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		moderator := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		message, err := fixture.service.SendTextMessage(ctx, roomID, userB, "read then hide", uuid.NewString())
		require.NoError(t, err)

		require.Equal(t, http.StatusOK, markReadHTTP(t, routerA, roomID))

		stateBeforeHide, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)

		err = fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
			return fixture.service.SoftHideForModeration(ctx, tx, message.ID, moderator, "moderation hide", "hide-after-read")
		})
		require.NoError(t, err)

		countAfterHide, err := fixture.service.GetUnreadCount(ctx, roomID, userA)
		require.NoError(t, err)
		require.Equal(t, 0, countAfterHide)

		stateAfterHide, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.WithinDuration(t, stateBeforeHide.LastReadAt, stateAfterHide.LastReadAt, time.Microsecond)
	})

	t.Run("restore boundary respects last_read_at equality", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		moderator := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		boundary := time.Date(2026, 7, 14, 10, 0, 0, 123456000, time.UTC)
		upsertUnreadTestReadState(t, ctx, fixture.appDB, roomID, userA, boundary)
		messageID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "boundary", boundary)

		require.Equal(t, 0, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))

		err := fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
			return fixture.service.SoftHideForModeration(ctx, tx, messageID, moderator, "boundary hide", "boundary-hide")
		})
		require.NoError(t, err)

		err = fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
			return fixture.service.RestoreFromModeration(ctx, tx, messageID, "boundary-restore")
		})
		require.NoError(t, err)

		assertUnreadParity(t, fixture, routerA, roomID, userA, 0)
	})

	t.Run("restore after cursor boundary re-enters unread", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		moderator := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		lastReadAt := time.Date(2026, 7, 14, 11, 0, 0, 0, time.UTC)
		upsertUnreadTestReadState(t, ctx, fixture.appDB, roomID, userA, lastReadAt)
		messageID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "later", lastReadAt.Add(1*time.Microsecond))

		err := fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
			return fixture.service.SoftHideForModeration(ctx, tx, messageID, moderator, "later hide", "later-hide")
		})
		require.NoError(t, err)
		require.Equal(t, 0, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))

		err = fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
			return fixture.service.RestoreFromModeration(ctx, tx, messageID, "later-restore")
		})
		require.NoError(t, err)

		assertUnreadParity(t, fixture, routerA, roomID, userA, 1)
	})

	t.Run("other-room isolation", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		userC := insertUnreadTestUser(t, ctx, fixture.appDB)
		userD := insertUnreadTestUser(t, ctx, fixture.appDB)

		targetRoom := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		unrelatedRoom := insertUnreadTestRoom(t, ctx, fixture.appDB, userC, userD)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		_, err := fixture.service.SendTextMessage(ctx, unrelatedRoom, userC, "noise", uuid.NewString())
		require.NoError(t, err)

		assertUnreadParity(t, fixture, routerA, targetRoom, userA, 0)
	})

	t.Run("authorization guards unread and read-state writes", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		outsider := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		_, err := fixture.service.SendTextMessage(ctx, roomID, userB, "secret", uuid.NewString())
		require.NoError(t, err)

		routerOutsider := newUnreadAuthRouter(outsider, fixture.handler)

		require.Equal(t, http.StatusForbidden, markReadHTTP(t, routerOutsider, roomID), "outsider must not read")

		req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/rooms/"+roomID.String()+"/unread", nil)
		w := httptest.NewRecorder()
		routerOutsider.ServeHTTP(w, req)
		require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())

		var readStateCount int
		require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `
			SELECT COUNT(*)
			FROM chat_read_states
			WHERE room_id = $1 AND user_id = $2
		`, roomID, outsider).Scan(&readStateCount))
		require.Equal(t, 0, readStateCount)
	})

	t.Run("deterministic commit ordering", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)

		roomA := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)
		_, err := fixture.service.SendTextMessage(ctx, roomA, userB, "committed first", uuid.NewString())
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, markReadHTTP(t, routerA, roomA))
		assertUnreadParity(t, fixture, routerA, roomA, userA, 0)

		userC := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomB := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userC)
		routerB := newUnreadAuthRouter(userA, fixture.handler)
		require.Equal(t, http.StatusOK, markReadHTTP(t, routerB, roomB))
		_, err = fixture.service.SendTextMessage(ctx, roomB, userC, "arrives later", uuid.NewString())
		require.NoError(t, err)
		assertUnreadParity(t, fixture, routerB, roomB, userA, 1)
	})

	t.Run("concurrent hide and mark-read interleaving", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		moderator := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		message, err := fixture.service.SendTextMessage(ctx, roomID, userB, "interleave", uuid.NewString())
		require.NoError(t, err)

		hideTx, err := fixture.appDB.BeginTx(ctx)
		require.NoError(t, err)
		defer hideTx.Rollback(ctx)

		hideDone := make(chan error, 1)
		go func() {
			hideDone <- fixture.service.SoftHideForModeration(ctx, hideTx, message.ID, moderator, "interleave hide", "interleave-hide")
		}()
		require.NoError(t, <-hideDone)

		require.Equal(t, http.StatusOK, markReadHTTP(t, routerA, roomID))
		require.NoError(t, hideTx.Commit(ctx))

		first, err := fixture.service.GetUnreadCount(ctx, roomID, userA)
		require.NoError(t, err)
		second, err := fixture.service.GetUnreadCount(ctx, roomID, userA)
		require.NoError(t, err)
		require.Equal(t, 0, first)
		require.Equal(t, 0, second)

		stateAfter, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.False(t, stateAfter.LastReadAt.Before(message.CreatedAt),
			"server read cursor must be at or after the displayed message")

		assertUnreadParity(t, fixture, routerA, roomID, userA, 0)
	})

	t.Run("postgres timestamp boundary uses microsecond precision", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		lastReadAt := time.Date(2026, 7, 14, 12, 0, 0, 987654000, time.UTC)
		upsertUnreadTestReadState(t, ctx, fixture.appDB, roomID, userA, lastReadAt)

		insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "boundary", lastReadAt)
		require.Equal(t, 0, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))

		insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "after", lastReadAt.Add(1*time.Microsecond))
		require.Equal(t, 1, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))
	})

	t.Run("identical timestamps are distinguished by message identity", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		routerA := newUnreadAuthRouter(userA, fixture.handler)

		at := time.Date(2026, 7, 14, 13, 0, 0, 654321000, time.UTC)
		// The canonical thread order is (created_at DESC, id DESC); a larger id
		// is "newer" for the same timestamp and is therefore the unread one
		// when the displayed boundary is the lower id.
		lowID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
		highID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
		insertUnreadTestMessageWithID(t, ctx, fixture.appDB, lowID, roomID, userB, "displayed tie", at)
		insertUnreadTestMessageWithID(t, ctx, fixture.appDB, highID, roomID, userB, "unseen tie", at)

		w := markReadHTTPBody(t, routerA, roomID,
			fmt.Sprintf(`{"last_message_id":"%s"}`, lowID.String()))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var resp map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		data, ok := resp["data"].(map[string]any)
		require.True(t, ok, "expected data envelope, got %s", w.Body.String())
		require.Equal(t, float64(1), data["unread_count"],
			"the same-timestamp message after the boundary must stay unread")
		require.Equal(t, lowID.String(), data["last_read_message_id"])

		require.Equal(t, 1, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))

		w = markReadHTTPBody(t, routerA, roomID,
			fmt.Sprintf(`{"last_message_id":"%s"}`, highID.String()))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, 0, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))
	})

	t.Run("concurrent read boundaries never move the cursor backwards", func(t *testing.T) {
		for i := 0; i < 5; i++ {
			userA := insertUnreadTestUser(t, ctx, fixture.appDB)
			userB := insertUnreadTestUser(t, ctx, fixture.appDB)
			roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

			oldAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
			newAt := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Microsecond)
			oldID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "old", oldAt)
			newID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "new", newAt)

			start := make(chan struct{})
			errs := make(chan error, 2)
			go func() {
				<-start
				_, err := fixture.service.MarkAsRead(ctx, roomID, userA, &oldID)
				errs <- err
			}()
			go func() {
				<-start
				_, err := fixture.service.MarkAsRead(ctx, roomID, userA, &newID)
				errs <- err
			}()
			close(start)
			require.NoError(t, <-errs)
			require.NoError(t, <-errs)

			state, err := fixture.service.GetReadState(ctx, roomID, userA)
			require.NoError(t, err)
			require.NotNil(t, state.LastReadMessageID)
			require.Equal(t, newID, *state.LastReadMessageID,
				"the newer concurrent boundary must win")
			require.WithinDuration(t, newAt, state.LastReadAt, time.Microsecond)
		}
	})

	t.Run("atomic advance serializes concurrent boundaries at the repository", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		oldAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
		newAt := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Microsecond)
		oldID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "old", oldAt)
		newID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "new", newAt)

		repo := chatInfraRepo.NewChatRepository()
		candidates := []*chatEntity.ChatReadState{
			chatEntity.NewChatReadState(roomID, userA, oldAt, &oldID),
			chatEntity.NewChatReadState(roomID, userA, newAt, &newID),
		}

		// Both goroutines are released immediately before the single atomic
		// write, so the INSERT ... ON CONFLICT ... WHERE is what serializes
		// them — not test sequencing.
		start := make(chan struct{})
		errs := make(chan error, len(candidates))
		for _, candidate := range candidates {
			candidate := candidate
			go func() {
				<-start
				errs <- fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
					_, err := repo.AdvanceReadState(ctx, tx, candidate)
					return err
				})
			}()
		}
		close(start)
		for range candidates {
			require.NoError(t, <-errs)
		}

		state, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.NotNil(t, state.LastReadMessageID)
		require.Equal(t, newID, *state.LastReadMessageID)
		require.WithinDuration(t, newAt, state.LastReadAt, time.Microsecond)
	})

	t.Run("older read response returns the stored canonical cursor", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		oldAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
		newAt := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Microsecond)
		oldID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "old", oldAt)
		newID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "new", newAt)

		first, err := fixture.service.MarkAsRead(ctx, roomID, userA, &newID)
		require.NoError(t, err)
		require.NotNil(t, first.LastReadMessageID)
		require.Equal(t, newID, *first.LastReadMessageID)

		// An older boundary loses the race/ordering: the response must report
		// the state actually stored, never the losing request value.
		second, err := fixture.service.MarkAsRead(ctx, roomID, userA, &oldID)
		require.NoError(t, err)
		require.NotNil(t, second.LastReadMessageID)
		require.Equal(t, newID, *second.LastReadMessageID)
		require.WithinDuration(t, newAt, second.LastReadAt, time.Microsecond)
		require.Equal(t, 0, second.UnreadCount)
	})

	t.Run("concurrent send and read never lower the cursor", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		oldAt := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Microsecond)
		newAt := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Microsecond)
		oldID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "old", oldAt)
		newID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "new", newAt)

		_, err := fixture.service.MarkAsRead(ctx, roomID, userA, &newID)
		require.NoError(t, err)

		start := make(chan struct{})
		errs := make(chan error, 2)
		go func() {
			<-start
			_, err := fixture.service.MarkAsRead(ctx, roomID, userA, &oldID)
			errs <- err
		}()
		go func() {
			<-start
			_, err := fixture.service.SendTextMessage(ctx, roomID, userA, "concurrent send", uuid.NewString())
			errs <- err
		}()
		close(start)
		require.NoError(t, <-errs)
		require.NoError(t, <-errs)

		state, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.False(t, state.LastReadAt.Before(newAt),
			"a concurrent send or an older read must not move the cursor before %s", newAt)
	})

	t.Run("send message cannot lower a stored cursor", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		messageAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
		messageID := insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, userB, "existing", messageAt)
		future := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
		setUnreadTestReadBoundary(t, ctx, fixture.appDB, roomID, userA, messageID, future)

		_, err := fixture.service.SendTextMessage(ctx, roomID, userA, "must not regress", uuid.NewString())
		require.NoError(t, err)

		state, err := fixture.service.GetReadState(ctx, roomID, userA)
		require.NoError(t, err)
		require.WithinDuration(t, future, state.LastReadAt, time.Microsecond)
	})

	t.Run("message and read events share canonical microsecond timestamps", func(t *testing.T) {
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		message, err := fixture.service.SendTextMessage(ctx, roomID, userB, "precision", uuid.NewString())
		require.NoError(t, err)
		require.Zero(t, message.CreatedAt.Nanosecond()%1000,
			"the in-memory message timestamp must use database precision")

		messageEvent := latestRoomUpdatedForRecipient(t, fixture.outbox.snapshot(), userA)
		lastMessagePayload, ok := messageEvent["last_message"].(map[string]any)
		require.True(t, ok)
		messageEventAt, ok := lastMessagePayload["created_at"].(string)
		require.True(t, ok)

		_, err = fixture.service.MarkAsRead(ctx, roomID, userA, &message.ID)
		require.NoError(t, err)

		readEvent := latestRoomUpdatedForRecipient(t, fixture.outbox.snapshot(), userA)
		readEventAt, ok := readEvent["read_at"].(string)
		require.True(t, ok)

		require.Equal(t, messageEventAt, readEventAt,
			"the message event and the read event for the same message must carry the same canonical timestamp")

		parsed, err := time.Parse(time.RFC3339Nano, readEventAt)
		require.NoError(t, err)
		require.True(t, parsed.Equal(message.CreatedAt))
		require.Zero(t, parsed.Nanosecond()%1000)
	})
}

// TestChatModerationLifecycleRuntimeClosure proves the chat runtime projection
// stays safe across moderation hide/restore transitions: unread state drops
// when a message is hidden, hidden content is not exposed through the chat API,
// and restored messages become visible again without reopening authorization.
func TestChatModerationLifecycleRuntimeClosure(t *testing.T) {
	ctx := context.Background()
	fixture := newUnreadIntegrationFixture(t)

	userA := insertUnreadTestUser(t, ctx, fixture.appDB)
	userB := insertUnreadTestUser(t, ctx, fixture.appDB)
	moderator := insertUnreadTestUser(t, ctx, fixture.appDB)
	roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
	routerA := newChatHTTPRouter(userA, fixture.handler)

	message, err := fixture.service.SendTextMessage(ctx, roomID, userB, "moderation runtime body", uuid.NewString())
	require.NoError(t, err)
	require.Equal(t, 1, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))

	err = fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
		return fixture.service.SoftHideForModeration(ctx, tx, message.ID, moderator, "moderation hide", "runtime-hide")
	})
	require.NoError(t, err)

	require.Equal(t, 0, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))

	status, chatResp := getChatMessagesHTTPResponse(t, routerA, roomID)
	require.Equal(t, http.StatusOK, status)
	chatData, ok := chatResp["data"].(map[string]any)
	require.True(t, ok)
	messages, ok := chatData["data"].([]any)
	require.True(t, ok)
	require.Len(t, messages, 1)

	hiddenMessage := messages[0].(map[string]any)
	require.Equal(t, true, hiddenMessage["is_hidden"])
	_, hasBody := hiddenMessage["body"]
	_, hasAttachment := hiddenMessage["attachment_json"]
	_, hasSender := hiddenMessage["sender"]
	require.False(t, hasBody)
	require.False(t, hasAttachment)
	require.False(t, hasSender)

	routerOutsider := newChatHTTPRouter(uuid.New(), fixture.handler)
	outsiderStatus, _ := getChatMessagesHTTPResponse(t, routerOutsider, roomID)
	require.Equal(t, http.StatusForbidden, outsiderStatus)

	err = fixture.appDB.WithTx(ctx, func(tx db.Tx) error {
		return fixture.service.RestoreFromModeration(ctx, tx, message.ID, "runtime-restore")
	})
	require.NoError(t, err)

	require.Equal(t, 1, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, userA))
}

// TestChatRemovedSenderProjectionRuntimeClosure_PostgresBacked proves a soft-
// deleted sender still appears in room history with a coarsened removed
// lifecycle and without exposing private sender fields.
func TestChatRemovedSenderProjectionRuntimeClosure_PostgresBacked(t *testing.T) {
	ctx := context.Background()
	fixture := newUnreadIntegrationFixture(t)

	senderID := insertUnreadTestUser(t, ctx, fixture.appDB)
	recipientID := insertUnreadTestUser(t, ctx, fixture.appDB)
	roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, senderID, recipientID)
	router := newChatHTTPRouter(recipientID, fixture.handler)

	textBody := "sender history body"
	textMessageID := insertUnreadTestMessage(
		t,
		ctx,
		fixture.appDB,
		roomID,
		senderID,
		textBody,
		time.Now().UTC().Truncate(time.Microsecond),
	)
	attachmentBody := "sender attachment body"
	attachmentMessageID := insertUnreadTestMessageWithAttachment(
		t,
		ctx,
		fixture.appDB,
		roomID,
		senderID,
		&attachmentBody,
		`{"type":"image","data":{"url":"private://removed-sender.png","filename":"removed-sender.png"}}`,
		time.Now().UTC().Add(1*time.Microsecond).Truncate(time.Microsecond),
	)

	_, err := fixture.appDB.Pool().Exec(ctx, `
		UPDATE users
		SET deleted_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1
	`, senderID)
	require.NoError(t, err)

	status, chatResp := getChatMessagesHTTPResponse(t, router, roomID)
	require.Equal(t, http.StatusOK, status)

	chatData, ok := chatResp["data"].(map[string]any)
	require.True(t, ok)
	messages, ok := chatData["data"].([]any)
	require.True(t, ok)
	require.Len(t, messages, 2)

	first := messages[0].(map[string]any)
	second := messages[1].(map[string]any)

	assertRemovedSenderMessage := func(msg map[string]any, wantID string) {
		t.Helper()
		require.Equal(t, wantID, msg["id"])
		require.Equal(t, senderID.String(), msg["sender_id"])
		sender, ok := msg["sender"].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "removed", sender["lifecycle"])
		require.Equal(t, senderID.String(), sender["id"])
		require.Empty(t, sender["username"], "profile-less removed sender must not yield a synthetic username")
		_, hasEmail := sender["email"]
		require.False(t, hasEmail)
		_, hasPhone := sender["phone"]
		require.False(t, hasPhone)
	}

	assertRemovedSenderMessage(first, attachmentMessageID.String())
	_, hasAttachment := first["attachment_json"].(map[string]any)
	require.True(t, hasAttachment)
	require.Equal(t, attachmentBody, first["body"])
	_, hasHidden := first["is_hidden"]
	require.False(t, hasHidden)

	assertRemovedSenderMessage(second, textMessageID.String())
	require.Equal(t, textBody, second["body"])
	_, hasAttachment = second["attachment_json"]
	require.False(t, hasAttachment)
	_, hasHidden = second["is_hidden"]
	require.False(t, hasHidden)
}

func mustGetUnreadCountViaService(t *testing.T, service *chatApp.Service, ctx context.Context, roomID, userID uuid.UUID) int {
	t.Helper()

	count, err := service.GetUnreadCount(ctx, roomID, userID)
	require.NoError(t, err)
	return count
}

// Behavioral proof of mute suppression — the previously only source-string
// guarded rule. Muting a sender removes that sender's messages from the
// viewer's unread COUNT; the messages remain in history.
func TestChatUnreadMuteSuppression_PostgresBacked(t *testing.T) {
	ctx := context.Background()
	fixture := newUnreadIntegrationFixture(t)

	viewer := insertUnreadTestUser(t, ctx, fixture.appDB)
	mutedSender := insertUnreadTestUser(t, ctx, fixture.appDB)
	normalSender := insertUnreadTestUser(t, ctx, fixture.appDB)
	roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, viewer, mutedSender)

	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Microsecond)
	insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, mutedSender, "from muted", base.Add(1*time.Minute))
	insertUnreadTestMessage(t, ctx, fixture.appDB, roomID, normalSender, "from normal", base.Add(2*time.Minute))
	upsertUnreadTestReadState(t, ctx, fixture.appDB, roomID, viewer, base)

	// Both senders are unread for the viewer before muting.
	require.Equal(t, 2, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, viewer))

	_, err := fixture.appDB.Pool().Exec(ctx, `
		INSERT INTO user_mutes (muter_id, muted_id, created_at) VALUES ($1, $2, NOW())
	`, viewer, mutedSender)
	require.NoError(t, err)

	// Only the muted sender's message drops out of the count.
	require.Equal(t, 1, mustGetUnreadCountViaService(t, fixture.service, ctx, roomID, viewer))

	// The batch (room-list badge) authority agrees with the single-room authority.
	counts, err := fixture.service.GetUnreadCountsByRooms(ctx, []uuid.UUID{roomID}, viewer)
	require.NoError(t, err)
	require.Equal(t, 1, counts[roomID])

	// Mute suppresses the count only — the muted sender's message is still in history.
	var visible int
	require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM chat_messages WHERE room_id = $1 AND sender_id = $2 AND deleted_at IS NULL
	`, roomID, mutedSender).Scan(&visible))
	require.Equal(t, 1, visible)
}
