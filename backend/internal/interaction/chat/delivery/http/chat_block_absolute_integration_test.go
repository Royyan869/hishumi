//go:build integration

package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TASK 4F-3B §5B/§5C/§5E/§5F: real-database proof of absolute chat block
// enforcement. Every human-to-human send path shares one gate (pair lock +
// bilateral ExistsBlock, no room-type or order-link exemptions).

func newBlockAbsoluteRouter(userID uuid.UUID, handler *Handler, isAdmin bool) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		if isAdmin {
			c.Set("isAdmin", true)
		}
		c.Next()
	})

	chatRoutes := router.Group("/api/v1/chat")
	chatRoutes.POST("/direct/:user_id", handler.GetOrCreateDirectRoom)
	chatRoutes.GET("/direct/:user_id", handler.GetDirectRoom)
	chatRoutes.POST("/direct/:user_id/messages", handler.SendDirectMessage)
	chatRoutes.GET("/rooms", handler.ListRooms)
	chatRoutes.GET("/rooms/:room_id", handler.GetRoom)
	chatRoutes.GET("/rooms/:room_id/messages", handler.ListMessages)
	chatRoutes.POST("/rooms/:room_id/messages", handler.SendMessage)
	chatRoutes.GET("/rooms/by-order/:order_id", handler.GetRoomByOrderID)

	return router
}

func postRoomMessageHTTP(t *testing.T, router *gin.Engine, roomID uuid.UUID, msgType, body, key string) int {
	t.Helper()

	payload := map[string]any{
		"message_type":    msgType,
		"body":            body,
		"idempotency_key": key,
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/chat/rooms/%s/messages", roomID), bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code
}

func postDirectRoomHTTP(t *testing.T, router *gin.Engine, otherUserID uuid.UUID) int {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/chat/direct/%s", otherUserID), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code
}

func getRoomByOrderHTTP(t *testing.T, router *gin.Engine, orderID uuid.UUID) int {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/chat/rooms/by-order/%s", orderID), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code
}

func blockAbsoluteInsertOrder(t *testing.T, ctx context.Context, fixture *unreadIntegrationFixture, orderID, buyerID, sellerID uuid.UUID) {
	t.Helper()

	_, err := fixture.appDB.Pool().Exec(ctx, `
		INSERT INTO orders (id, buyer_id, seller_id, source_type, source_id, quantity, unit_price, subtotal, shipping_total, commission_percent, commission_amount, status, seller_store_name_snapshot, sender_name, sender_phone, recipient_name, recipient_phone)
		VALUES ($1, $2, $3, 'for_sale', $4, 1, 100, 100, 0, 0, 0, 'pending_payment', 'Seed Store', 'Sender', '0800000000', 'Recipient', '0811111111')`,
		orderID, buyerID, sellerID, uuid.New())
	require.NoError(t, err)
}

func blockAbsoluteLinkRoom(t *testing.T, ctx context.Context, fixture *unreadIntegrationFixture, roomID, orderID uuid.UUID) {
	t.Helper()

	_, err := fixture.appDB.Pool().Exec(ctx, `UPDATE chat_rooms SET linked_order_id = $2 WHERE id = $1`, roomID, orderID)
	require.NoError(t, err)
}

func blockAbsoluteOrderExists(t *testing.T, ctx context.Context, fixture *unreadIntegrationFixture, orderID uuid.UUID) bool {
	t.Helper()

	var exists bool
	require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1)`, orderID).Scan(&exists))
	return exists
}

// blockAbsoluteRace runs fnA and fnB behind a shared start gate.
func blockAbsoluteRace(fnA, fnB func() error) (error, error) {
	start := make(chan struct{})
	errA := make(chan error, 1)
	errB := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); <-start; errA <- fnA() }()
	go func() { defer wg.Done(); <-start; errB <- fnB() }()
	close(start)
	wg.Wait()
	return <-errA, <-errB
}

func TestBlockAbsoluteRoomLifecycle(t *testing.T) {
	ctx := context.Background()

	t.Run("direct room creation denied in both directions", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		insertUserBlock(t, ctx, fixture, userA, userB)

		routerA := newBlockAbsoluteRouter(userA, fixture.handler, false)
		routerB := newBlockAbsoluteRouter(userB, fixture.handler, false)

		require.Equal(t, http.StatusForbidden, postDirectRoomHTTP(t, routerA, userB))
		require.Equal(t, http.StatusForbidden, postDirectRoomHTTP(t, routerB, userA))
		require.Equal(t, 0, countRoomsForPair(t, fixture, userA, userB))
	})

	t.Run("blocked first send leaves no phantom room", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		insertUserBlock(t, ctx, fixture, userB, userA)

		router := newBlockAbsoluteRouter(userA, fixture.handler, false)
		code, _ := postDirectMessageHTTP(t, router, userB, directSendPayload("abs-1", "halo"))
		require.Equal(t, http.StatusForbidden, code)
		require.Equal(t, 0, countRoomsForPair(t, fixture, userA, userB))
	})

	t.Run("existing room cannot send, retry denied, unblock restores", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		routerA := newBlockAbsoluteRouter(userA, fixture.handler, false)
		routerB := newBlockAbsoluteRouter(userB, fixture.handler, false)
		require.Equal(t, http.StatusOK, postRoomMessageHTTP(t, routerA, roomID, "text", "before", "lifecycle-1"))

		insertUserBlock(t, ctx, fixture, userA, userB)

		// Both directions denied, including the negotiation type and the
		// exact retry of the pre-block message (check precedes replay).
		require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, routerA, roomID, "text", "after", "lifecycle-2"))
		require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, routerB, roomID, "text", "after", "lifecycle-3"))
		require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, routerA, roomID, "negotiation_proposal", "offer", "lifecycle-4"))
		require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, routerA, roomID, "text", "before", "lifecycle-1"))
		require.Equal(t, 1, countMessagesInRoom(t, fixture, roomID))

		// Reads denied for both viewers; list hides the room.
		getRouterA := newChatRoomGetRouter(userA, fixture.handler)
		status, _ := getRoomHTTP(t, getRouterA, roomID.String())
		require.Equal(t, http.StatusNotFound, status)
		require.NotContains(t, listRoomsHTTP(t, getRouterA), roomID.String())

		// Unblock restores access when no block remains.
		deleteUserBlock(t, ctx, fixture, userA, userB)
		require.Equal(t, http.StatusOK, postRoomMessageHTTP(t, routerA, roomID, "text", "resumed", "lifecycle-5"))
	})

	t.Run("opposite-direction block still denies after unblock", func(t *testing.T) {
		// Separate fixture: the per-sender burst rate limiter (5/5s) is
		// orthogonal enforcement and must not be tripped by assertion volume.
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)

		routerA := newBlockAbsoluteRouter(userA, fixture.handler, false)
		routerB := newBlockAbsoluteRouter(userB, fixture.handler, false)

		insertUserBlock(t, ctx, fixture, userB, userA)
		require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, routerA, roomID, "text", "again", "opp-1"))
		require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, routerB, roomID, "text", "again", "opp-2"))
		require.Equal(t, 0, countMessagesInRoom(t, fixture, roomID))
	})
}

func deleteUserBlock(t *testing.T, ctx context.Context, fixture *unreadIntegrationFixture, blockerID, blockedID uuid.UUID) {
	t.Helper()

	_, err := fixture.appDB.Pool().Exec(ctx, `DELETE FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2`, blockerID, blockedID)
	require.NoError(t, err)
}

func TestBlockAbsoluteSupportRooms(t *testing.T) {
	ctx := context.Background()

	t.Run("agent send denied when blocked with owner and vice versa", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		owner := insertUnreadTestUser(t, ctx, fixture.appDB)
		agent := insertUnreadTestUser(t, ctx, fixture.appDB)
		room, err := fixture.handler.chatService.CreateSupportTicketRoom(ctx, owner)
		require.NoError(t, err)
		insertUserBlock(t, ctx, fixture, agent, owner)

		_, err = fixture.handler.chatService.SendSupportMessage(ctx, room.ID, agent, "balasan", uuid.NewString(), owner)
		require.Error(t, err, "agent->owner send must be denied under block")
		_, err = fixture.handler.chatService.SendSupportMessage(ctx, room.ID, owner, "tolong", uuid.NewString(), agent)
		require.Error(t, err, "owner->assigned-admin send must be denied under block")
		require.Equal(t, 0, countMessagesInRoom(t, fixture, room.ID))
	})

	t.Run("owner send to unassigned ticket has no counterpart and is allowed", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		owner := insertUnreadTestUser(t, ctx, fixture.appDB)
		stranger := insertUnreadTestUser(t, ctx, fixture.appDB)
		room, err := fixture.handler.chatService.CreateSupportTicketRoom(ctx, owner)
		require.NoError(t, err)
		insertUserBlock(t, ctx, fixture, owner, stranger)

		msg, err := fixture.handler.chatService.SendSupportMessage(ctx, room.ID, owner, "tolong", uuid.NewString(), uuid.Nil)
		require.NoError(t, err, "unassigned-ticket owner send has no fixed human counterpart")
		require.NotNil(t, msg)
	})

	t.Run("support system path stays gated via room pair", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		insertUserBlock(t, ctx, fixture, userA, userB)

		err := fixture.handler.chatService.SendSystemMessage(ctx, roomID, userA, "closed", uuid.NewString(), nil)
		require.Error(t, err, "party-attributed system message must not bypass the gate")
	})
}

func TestBlockAbsoluteLinkedOrderRooms(t *testing.T) {
	ctx := context.Background()

	t.Run("linked room stays denied and hidden, order untouched", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		buyer := insertUnreadTestUser(t, ctx, fixture.appDB)
		seller := insertUnreadTestUser(t, ctx, fixture.appDB)
		orderID := uuid.New()
		blockAbsoluteInsertOrder(t, ctx, fixture, orderID, buyer, seller)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, buyer, seller)
		blockAbsoluteLinkRoom(t, ctx, fixture, roomID, orderID)

		routerBuyer := newBlockAbsoluteRouter(buyer, fixture.handler, false)
		require.Equal(t, http.StatusOK, postRoomMessageHTTP(t, routerBuyer, roomID, "text", "order talk", "linked-1"))

		insertUserBlock(t, ctx, fixture, buyer, seller)

		// Sends denied despite the order link; reads and list hide the room;
		// by-order lookup denies participants but stays available to admins.
		require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, routerBuyer, roomID, "text", "after block", "linked-2"))
		getRouter := newChatRoomGetRouter(buyer, fixture.handler)
		status, _ := getRoomHTTP(t, getRouter, roomID.String())
		require.Equal(t, http.StatusNotFound, status)
		require.NotContains(t, listRoomsHTTP(t, getRouter), roomID.String())
		require.Equal(t, http.StatusNotFound, getRoomByOrderHTTP(t, routerBuyer, orderID))

		adminRouter := newBlockAbsoluteRouter(buyer, fixture.handler, true)
		require.Equal(t, http.StatusOK, getRoomByOrderHTTP(t, adminRouter, orderID))

		// The existing order itself is untouched (truth #7).
		require.True(t, blockAbsoluteOrderExists(t, ctx, fixture, orderID))
	})

	t.Run("auto-link denied under block, lands after unblock", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		buyer := insertUnreadTestUser(t, ctx, fixture.appDB)
		seller := insertUnreadTestUser(t, ctx, fixture.appDB)
		orderID := uuid.New()
		blockAbsoluteInsertOrder(t, ctx, fixture, orderID, buyer, seller)
		insertUserBlock(t, ctx, fixture, buyer, seller)

		_, err := fixture.handler.chatService.AutoLinkOrderToDirectRoom(ctx, buyer, seller, orderID)
		require.Error(t, err, "auto-link must not create/link a room for a blocked pair")
		require.Equal(t, 0, countRoomsForPair(t, fixture, buyer, seller))

		deleteUserBlock(t, ctx, fixture, buyer, seller)
		room, err := fixture.handler.chatService.AutoLinkOrderToDirectRoom(ctx, buyer, seller, orderID)
		require.NoError(t, err)
		require.NotNil(t, room)
		require.NotNil(t, room.LinkedOrderID)
	})
}

func TestBlockAbsoluteConcurrency(t *testing.T) {
	ctx := context.Background()

	t.Run("create vs block converges without phantom room", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		svc := fixture.handler.chatService

		errCreate, errBlock := blockAbsoluteRace(
			func() error {
				_, err := svc.GetOrCreateDirectRoom(ctx, userA, userB)
				return err
			},
			func() error { return blockAbsoluteServiceBlock(ctx, fixture, userA, userB) },
		)
		if errCreate != nil {
			require.ErrorContains(t, errCreate, "blocked")
		}
		require.NoError(t, errBlock)
		require.LessOrEqual(t, countRoomsForPair(t, fixture, userA, userB), 1)

		// Whatever the order, no message may pass afterwards.
		rooms := countRoomsForPair(t, fixture, userA, userB)
		if rooms == 1 {
			roomID := blockAbsolutePairRoomID(t, ctx, fixture, userA, userB)
			router := newBlockAbsoluteRouter(userA, fixture.handler, false)
			require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, router, roomID, "text", "late", "race-create-1"))
		}
	})

	t.Run("existing-room send vs block converges", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		svc := fixture.handler.chatService

		errSend, errBlock := blockAbsoluteRace(
			func() error {
				_, err := svc.SendMessage(ctx, roomID, userA, "text", strPtr("race"), nil, "race-send-1")
				return err
			},
			func() error { return blockAbsoluteServiceBlock(ctx, fixture, userA, userB) },
		)
		if errSend != nil {
			require.ErrorContains(t, errSend, "blocked")
		}
		require.NoError(t, errBlock)
		assert.LessOrEqual(t, countMessagesInRoom(t, fixture, roomID), 1)
	})

	t.Run("first-message vs block converges atomically", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		svc := fixture.handler.chatService

		errSend, errBlock := blockAbsoluteRace(
			func() error {
				body := "race-first"
				_, _, err := svc.SendDirectMessage(ctx, userA, userB, "text", &body, nil, uuid.NewString(), nil, nil)
				return err
			},
			func() error { return blockAbsoluteServiceBlock(ctx, fixture, userA, userB) },
		)
		if errSend != nil {
			require.ErrorContains(t, errSend, "blocked")
		}
		require.NoError(t, errBlock)
		require.LessOrEqual(t, countRoomsForPair(t, fixture, userA, userB), 1)
	})

	t.Run("link vs block never reopens communication", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		buyer := insertUnreadTestUser(t, ctx, fixture.appDB)
		seller := insertUnreadTestUser(t, ctx, fixture.appDB)
		orderID := uuid.New()
		blockAbsoluteInsertOrder(t, ctx, fixture, orderID, buyer, seller)
		svc := fixture.handler.chatService

		errLink, errBlock := blockAbsoluteRace(
			func() error {
				_, err := svc.AutoLinkOrderToDirectRoom(ctx, buyer, seller, orderID)
				return err
			},
			func() error { return blockAbsoluteServiceBlock(ctx, fixture, buyer, seller) },
		)
		if errLink != nil {
			require.ErrorContains(t, errLink, "blocked")
		}
		require.NoError(t, errBlock)
		require.LessOrEqual(t, countRoomsForPair(t, fixture, buyer, seller), 1)

		// Either order ends blocked; a linked room (if AutoLink won the race)
		// must still deny communication.
		blocked := blockAbsolutePairBlocked(t, ctx, fixture, buyer, seller)
		require.True(t, blocked)
		if countRoomsForPair(t, fixture, buyer, seller) == 1 {
			roomID := blockAbsolutePairRoomID(t, ctx, fixture, buyer, seller)
			router := newBlockAbsoluteRouter(buyer, fixture.handler, false)
			require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, router, roomID, "text", "after race", "race-link-1"))
		}
	})

	t.Run("unblock vs send converges", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		insertUserBlock(t, ctx, fixture, userA, userB)
		svc := fixture.handler.chatService

		errSend, errUnblock := blockAbsoluteRace(
			func() error {
				_, err := svc.SendMessage(ctx, roomID, userA, "text", strPtr("race"), nil, "race-unblock-1")
				return err
			},
			func() error { return blockAbsoluteServiceUnblock(ctx, fixture, userA, userB) },
		)
		if errSend != nil {
			require.ErrorContains(t, errSend, "blocked")
		}
		require.NoError(t, errUnblock)
		assert.LessOrEqual(t, countMessagesInRoom(t, fixture, roomID), 1)
	})

	t.Run("unblock vs opposite block keeps a valid episode state", func(t *testing.T) {
		fixture := newUnreadIntegrationFixture(t)
		userA := insertUnreadTestUser(t, ctx, fixture.appDB)
		userB := insertUnreadTestUser(t, ctx, fixture.appDB)
		roomID := insertUnreadTestRoom(t, ctx, fixture.appDB, userA, userB)
		insertUserBlock(t, ctx, fixture, userA, userB)

		_, _ = blockAbsoluteRace(
			func() error { return blockAbsoluteServiceUnblock(ctx, fixture, userA, userB) },
			func() error { return blockAbsoluteServiceBlock(ctx, fixture, userB, userA) },
		)

		router := newBlockAbsoluteRouter(userA, fixture.handler, false)
		blocked := blockAbsolutePairBlocked(t, ctx, fixture, userA, userB)
		if blocked {
			require.Equal(t, http.StatusForbidden, postRoomMessageHTTP(t, router, roomID, "text", "still blocked", "race-episode-1"))
		} else {
			require.Equal(t, http.StatusOK, postRoomMessageHTTP(t, router, roomID, "text", "episode over", "race-episode-2"))
		}
	})
}

type blockAbsoluteNoopOutbox struct{}

func (*blockAbsoluteNoopOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	return nil
}

func blockAbsoluteSocialService(fixture *unreadIntegrationFixture) *socialApp.SocialService {
	return socialApp.NewSocialServiceWithDefaults(db.NewFromPool(fixture.appDB.Pool()), &blockAbsoluteNoopOutbox{})
}

func blockAbsoluteServiceBlock(ctx context.Context, fixture *unreadIntegrationFixture, blockerID, blockedID uuid.UUID) error {
	return blockAbsoluteSocialService(fixture).Block(ctx, blockerID, blockedID)
}

func blockAbsoluteServiceUnblock(ctx context.Context, fixture *unreadIntegrationFixture, blockerID, blockedID uuid.UUID) error {
	return blockAbsoluteSocialService(fixture).Unblock(ctx, blockerID, blockedID)
}

func blockAbsolutePairBlocked(t *testing.T, ctx context.Context, fixture *unreadIntegrationFixture, a, b uuid.UUID) bool {
	t.Helper()

	var blocked bool
	require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM user_blocks
			WHERE (blocker_id = $1 AND blocked_id = $2) OR (blocker_id = $2 AND blocked_id = $1)
		)`, a, b).Scan(&blocked))
	return blocked
}

func blockAbsolutePairRoomID(t *testing.T, ctx context.Context, fixture *unreadIntegrationFixture, a, b uuid.UUID) uuid.UUID {
	t.Helper()

	var roomID uuid.UUID
	require.NoError(t, fixture.appDB.Pool().QueryRow(ctx, `
		SELECT id FROM chat_rooms
		WHERE room_type = 'direct'
		  AND ((participant_a = $1 AND participant_b = $2) OR (participant_a = $2 AND participant_b = $1))
		LIMIT 1`, a, b).Scan(&roomID))
	return roomID
}

func strPtr(s string) *string { return &s }
