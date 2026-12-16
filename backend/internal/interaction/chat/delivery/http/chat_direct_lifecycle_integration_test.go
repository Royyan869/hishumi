//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/repository"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// DIRECT-CONVERSATION LIFECYCLE — REAL-DATABASE PROOF
//
// The canonical contract proven end-to-end against Postgres:
//   - opening/resolving a direct conversation (GET /chat/direct/:user_id)
//     never persists a room;
//   - the first accepted message (POST /chat/direct/:user_id/messages)
//     persists room + message as ONE atomic unit;
//   - a failed first send leaves NO phantom room;
//   - concurrent first sends converge on ONE room without losing messages.
// ============================================================================

func newDirectLifecycleRouter(userID uuid.UUID, handler *Handler) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})

	chatRoutes := router.Group("/api/v1/chat")
	chatRoutes.GET("/direct/:user_id", handler.GetDirectRoom)
	chatRoutes.POST("/direct/:user_id/messages", handler.SendDirectMessage)
	chatRoutes.GET("/rooms", handler.ListRooms)

	return router
}

func directSendPayload(idempotencyKey, body string) map[string]any {
	return map[string]any{
		"message_type":    "text",
		"body":            body,
		"idempotency_key": idempotencyKey,
	}
}

func postDirectMessageHTTP(t *testing.T, router *gin.Engine, otherUserID uuid.UUID, payload map[string]any) (int, map[string]any) {
	t.Helper()

	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	req := httptest.NewRequest(
		http.MethodPost,
		fmt.Sprintf("/api/v1/chat/direct/%s/messages", otherUserID),
		bytes.NewReader(raw),
	)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		return w.Code, nil
	}

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok, "expected data envelope, got %s", w.Body.String())
	return w.Code, data
}

func getDirectRoomHTTP(t *testing.T, router *gin.Engine, otherUserID uuid.UUID) (int, map[string]any) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/chat/direct/%s", otherUserID), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		return w.Code, nil
	}

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	data, ok := resp["data"].(map[string]any)
	require.True(t, ok, "expected data envelope, got %s", w.Body.String())
	return w.Code, data
}

func countRoomsForPair(t *testing.T, fixture *unreadIntegrationFixture, userA, userB uuid.UUID) int {
	t.Helper()

	var count int
	err := fixture.appDB.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM chat_rooms
		WHERE room_type = 'direct'
		  AND ((participant_a = $1 AND participant_b = $2)
		    OR (participant_a = $2 AND participant_b = $1))
	`, userA, userB).Scan(&count)
	require.NoError(t, err)
	return count
}

func countMessagesInRoom(t *testing.T, fixture *unreadIntegrationFixture, roomID uuid.UUID) int {
	t.Helper()

	var count int
	err := fixture.appDB.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM chat_messages WHERE room_id = $1
	`, roomID).Scan(&count)
	require.NoError(t, err)
	return count
}

// The realtime room summary is the first view a newly created conversation may
// reach a client through. It must carry the SAME canonical `other_user` card
// (identity + lifecycle) as the REST room-list item; otherwise the client
// renders a synthetic or fail-closed participant.
func TestDirectLifecycle_RoomEventCarriesCanonicalParticipantCard(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)

	router := newDirectLifecycleRouter(userA, fixture.handler)
	code, _ := postDirectMessageHTTP(t, router, userB, directSendPayload("identity-1", "halo"))
	require.Equal(t, http.StatusOK, code)

	var found bool
	for _, insert := range fixture.outbox.snapshot() {
		if insert.eventType != "chat.room.updated" {
			continue
		}
		recipient, _ := insert.payload["recipient_id"].(string)
		otherID, _ := insert.payload["other_user_id"].(string)
		rawCard, ok := insert.payload["other_user"]
		require.True(t, ok, "room.updated must carry other_user: %+v", insert.payload)
		card, ok := rawCard.(publiccard.UserCard)
		require.True(t, ok, "other_user must be a canonical publiccard.UserCard, got %T", rawCard)

		switch recipient {
		case userA.String():
			require.Equal(t, userB.String(), otherID)
			require.Equal(t, userB, card.ID)
		case userB.String():
			require.Equal(t, userA.String(), otherID)
			require.Equal(t, userA, card.ID)
		default:
			t.Fatalf("unexpected room.updated recipient %q", recipient)
		}
		require.Empty(t, card.Username, "profile-less participant must not yield a synthetic username")
		require.NotNil(t, card.Lifecycle, "lifecycle must be present")
		require.Equal(t, "active", *card.Lifecycle)
		found = true
	}
	require.True(t, found, "expected viewer-scoped chat.room.updated events")
}

// Opening (resolving) a conversation by user id is strictly read-only: a
// missing pair is a 404 and NOTHING is persisted.
func TestDirectLifecycle_OpenWithoutSendNeverPersists(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)

	router := newDirectLifecycleRouter(userA, fixture.handler)

	code, _ := getDirectRoomHTTP(t, router, userB)
	require.Equal(t, http.StatusNotFound, code)
	require.Equal(t, 0, countRoomsForPair(t, fixture, userA, userB),
		"opening a chat must not create a persistent empty conversation")

	// Repeated opens stay read-only.
	code, _ = getDirectRoomHTTP(t, router, userB)
	require.Equal(t, http.StatusNotFound, code)
	require.Equal(t, 0, countRoomsForPair(t, fixture, userA, userB))
}

// The first accepted message persists the conversation and the message as
// ONE unit; the room then resolves through the read path.
func TestDirectLifecycle_FirstMessagePersistsConversationAtomically(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)

	router := newDirectLifecycleRouter(userA, fixture.handler)

	code, data := postDirectMessageHTTP(t, router, userB, directSendPayload("first-1", "halo"))
	require.Equal(t, http.StatusOK, code)

	message, ok := data["message"].(map[string]any)
	require.True(t, ok, "response must carry the message: %v", data)
	room, ok := data["room"].(map[string]any)
	require.True(t, ok, "response must carry the room: %v", data)

	roomID, err := uuid.Parse(room["id"].(string))
	require.NoError(t, err)
	messageID, err := uuid.Parse(message["id"].(string))
	require.NoError(t, err)

	require.Equal(t, 1, countRoomsForPair(t, fixture, userA, userB))
	require.Equal(t, 1, countMessagesInRoom(t, fixture, roomID))

	var persistedRoomID uuid.UUID
	err = fixture.appDB.Pool().QueryRow(t.Context(), `
		SELECT room_id FROM chat_messages WHERE id = $1
	`, messageID).Scan(&persistedRoomID)
	require.NoError(t, err)
	require.Equal(t, roomID, persistedRoomID)

	// The conversation is now visible through the canonical read paths.
	code, _ = getDirectRoomHTTP(t, router, userB)
	require.Equal(t, http.StatusOK, code)
}

// A FAILED first send (here: bidirectional block enforcement, which runs
// inside the same transaction AFTER the room insert) must leave NO phantom
// conversation behind.
func TestDirectLifecycle_FailedFirstSendLeavesNoPhantomRoom(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)

	insertUserBlock(t, t.Context(), fixture, userB, userA)

	router := newDirectLifecycleRouter(userA, fixture.handler)

	code, _ := postDirectMessageHTTP(t, router, userB, directSendPayload("blocked-1", "halo"))
	require.Equal(t, http.StatusForbidden, code)
	require.Equal(t, 0, countRoomsForPair(t, fixture, userA, userB),
		"a failed first send must not leave a phantom conversation")
}

// Concurrent first-message sends between the same pair converge on ONE room
// (unique participant-pair index) and persist every message.
func TestDirectLifecycle_ConcurrentFirstSendsOneRoomNoLostMessages(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)

	router := newDirectLifecycleRouter(userA, fixture.handler)

	const senders = 4
	var wg sync.WaitGroup
	codes := make([]int, senders)
	for i := 0; i < senders; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code, _ := postDirectMessageHTTP(t, router, userB, directSendPayload(
				fmt.Sprintf("race-%d", i),
				fmt.Sprintf("message %d", i),
			))
			codes[i] = code
		}(i)
	}
	wg.Wait()

	for i, code := range codes {
		require.Equal(t, http.StatusOK, code, "send %d must succeed", i)
	}

	require.Equal(t, 1, countRoomsForPair(t, fixture, userA, userB),
		"concurrent first sends must not create duplicate rooms")

	var roomID uuid.UUID
	err := fixture.appDB.Pool().QueryRow(t.Context(), `
		SELECT id FROM chat_rooms
		WHERE room_type = 'direct'
		  AND ((participant_a = $1 AND participant_b = $2)
		    OR (participant_a = $2 AND participant_b = $1))
	`, userA, userB).Scan(&roomID)
	require.NoError(t, err)
	require.Equal(t, senders, countMessagesInRoom(t, fixture, roomID),
		"no concurrent first message may be lost")
}

// Sending to a pair whose room already exists must reuse it — no duplicate
// room, message lands in the existing conversation.
func TestDirectLifecycle_ExistingRoomIsReused(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	roomID := insertUnreadTestRoom(t, t.Context(), fixture.appDB, userA, userB)
	insertUnreadTestMessage(t, t.Context(), fixture.appDB, roomID, userB, "history", time.Now().UTC())

	router := newDirectLifecycleRouter(userA, fixture.handler)

	code, data := postDirectMessageHTTP(t, router, userB, directSendPayload("existing-1", "lanjut"))
	require.Equal(t, http.StatusOK, code)

	room, ok := data["room"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, roomID.String(), room["id"])

	require.Equal(t, 1, countRoomsForPair(t, fixture, userA, userB))
	require.Equal(t, 2, countMessagesInRoom(t, fixture, roomID),
		"history must stay intact and the new message joins it")
}

// Blocked pairs cannot resolve the room through the read path either —
// parity with the canonical GetRoom block-visibility contract.
func TestDirectLifecycle_BlockedPairReadsAsNotFound(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	insertUnreadTestRoom(t, t.Context(), fixture.appDB, userA, userB)

	insertUserBlock(t, t.Context(), fixture, userB, userA)

	router := newDirectLifecycleRouter(userA, fixture.handler)
	code, _ := getDirectRoomHTTP(t, router, userB)
	require.Equal(t, http.StatusNotFound, code)
}

// The legacy explicit get-or-create endpoint remains the intentional
// start-conversation API; the NEW conversation-open path never calls it —
// FindDirectRoom is the read-only authority and errors with ErrRoomNotFound
// instead of provisioning.
func TestDirectLifecycle_FindDirectRoomIsReadOnly(t *testing.T) {
	fixture := newUnreadIntegrationFixture(t)
	userA := insertUnreadTestUser(t, t.Context(), fixture.appDB)
	userB := insertUnreadTestUser(t, t.Context(), fixture.appDB)

	room, err := fixture.service.FindDirectRoom(t.Context(), userA, userB)
	require.ErrorIs(t, err, chatRepo.ErrRoomNotFound)
	require.Nil(t, room)
	require.Equal(t, 0, countRoomsForPair(t, fixture, userA, userB))
}
