//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	notificationpkg "github.com/hishumi/backend/internal/interaction/notification"
	notificationhttp "github.com/hishumi/backend/internal/interaction/notification/delivery/http"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepoimpl "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// B4 — NOTIFICATION LIFECYCLE & API COMPLETENESS (integration proof).
//
// Covers the B4 contract surface through REAL infrastructure (real Postgres,
// real repository, real HTTP handlers):
//   - B4-A: GET /:id detail retrieval, ownership-scoped, list parity.
//   - B4-B: offset pagination with deterministic ordering, TRUE total_count.
//   - B4-C: read-by-entity state/count/event consistency and idempotency.

// b4OutboxEvent is one captured realtime outbox insert.
type b4OutboxEvent struct {
	EventType string
	Payload   map[string]any
}

// b4RecordingOutbox is the MutationRealtimeEmitter's outbox seam: it records
// every notification.updated insert instead of touching the outbox table, so
// emission count and payload can be asserted exactly.
type b4RecordingOutbox struct {
	mu     sync.Mutex
	events []b4OutboxEvent
}

func (o *b4RecordingOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	eventType := env.EventType
	payload := env.Payload
	o.mu.Lock()
	defer o.mu.Unlock()
	m, _ := payload.(map[string]interface{})
	o.events = append(o.events, b4OutboxEvent{EventType: eventType, Payload: m})
	return nil
}

func (o *b4RecordingOutbox) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.events)
}

func (o *b4RecordingOutbox) updatedEvents() []b4OutboxEvent {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]b4OutboxEvent, 0, len(o.events))
	for _, e := range o.events {
		if e.EventType == "notification.updated" {
			out = append(out, e)
		}
	}
	return out
}

type b4Fixture struct {
	appDB   *db.DB
	repo    notificationpkg.Repository
	handler *notificationhttp.NotificationHandler
	outbox  *b4RecordingOutbox
	userA   uuid.UUID
	userB   uuid.UUID
	sender  uuid.UUID
}

func setupB4Fixture(t *testing.T) *b4Fixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())
	repo := notificationrepoimpl.NewNotificationRepository()
	handler := notificationhttp.NewNotificationHandlerWithDefaults(appDB, zap.NewNop())

	outbox := &b4RecordingOutbox{}
	handler.SetMutationRealtimeEmitter(&notificationpkg.MutationRealtimeEmitter{
		Outbox:  outbox,
		Counter: repo,
	})

	ctx := context.Background()
	seed := func(username string) uuid.UUID {
		id := uuid.New()
		now := time.Now().UTC().Truncate(time.Microsecond)
		_, err := appDB.Pool().Exec(ctx, `
			INSERT INTO users (
				id, firebase_uid, email, phone_verified, account_status,
				email_verified_at, created_at, updated_at, deleted_at, role
			)
			VALUES ($1, $2, $3, true, 'active', NOW(), $4, $4, NULL, 'user')
		`, id, id.String(), fmt.Sprintf("%s-%s@test.invalid", username, id.String()), now)
		require.NoError(t, err, "seed user %s", username)
		_, err = appDB.Pool().Exec(ctx, `
			INSERT INTO user_profiles (user_id, username, avatar_url, created_at, updated_at)
			VALUES ($1, $2, NULL, $3, $3)
		`, id, fmt.Sprintf("%s-%s", username, id.String()), now)
		require.NoError(t, err, "seed profile %s", username)
		return id
	}

	return &b4Fixture{
		appDB:   appDB,
		repo:    repo,
		handler: handler,
		outbox:  outbox,
		userA:   seed("b4-a"),
		userB:   seed("b4-b"),
		sender:  seed("b4-sender"),
	}
}

// router mounts the production notification route shape with auth stubbed to
// the given user — the same pattern as the existing notification suites.
func (f *b4Fixture) router(userID uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Next()
	})

	notifications := router.Group("/api/v1/notifications")
	notifications.GET("", f.handler.GetNotifications)
	notifications.GET("/unread-count", f.handler.GetUnreadCount)
	notifications.GET("/:id", f.handler.GetNotificationByID)
	notifications.POST("/:id/read", f.handler.MarkNotificationAsRead)
	notifications.POST("/read-by-entity", f.handler.MarkAsReadByEntity)
	notifications.POST("/read-all", f.handler.MarkAllAsRead)
	notifications.DELETE("/:id", f.handler.DeleteNotification)
	return router
}

// seed inserts one notification through the canonical repository Insert.
func (f *b4Fixture) seed(
	t *testing.T,
	recipient uuid.UUID,
	actor notificationentity.Actor,
	notifyType notificationentity.NotificationType,
	entityID uuid.UUID,
	data map[string]interface{},
) uuid.UUID {
	t.Helper()

	var id uuid.UUID
	err := f.appDB.WithTx(context.Background(), func(tx db.Tx) error {
		var inserted bool
		var err error
		id, inserted, err = f.repo.Insert(context.Background(), tx,
			notificationentity.NewNotification(recipient, actor, notifyType, entityID, data))
		if err == nil && !inserted {
			err = fmt.Errorf("seed notification deduped unexpectedly")
		}
		return err
	})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
	return id
}

// doJSON executes a request and returns the status plus the unwrapped `data`
// payload (nil when the envelope carries no data, e.g. error responses).
func doB4JSON(t *testing.T, router *gin.Engine, method, path string, body any) (int, map[string]any) {
	t.Helper()

	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, path, reader)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var envelope struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope), "body: %s", w.Body.String())
	return w.Code, envelope.Data
}

func b4List(t *testing.T, router *gin.Engine, limit, offset int) map[string]any {
	t.Helper()

	_, data := doB4JSON(t, router, http.MethodGet,
		fmt.Sprintf("/api/v1/notifications?limit=%d&offset=%d", limit, offset), nil)
	require.NotNil(t, data)
	return data
}

func b4Notifications(t *testing.T, data map[string]any) []any {
	t.Helper()

	raw, ok := data["notifications"].([]any)
	require.True(t, ok, "notifications must be a list, got: %v", data)
	return raw
}

func b4Count(t *testing.T, data map[string]any, key string) int {
	t.Helper()

	raw, ok := data[key].(float64)
	require.True(t, ok, "%s must be numeric, got: %v", key, data)
	return int(raw)
}

// TestB4_ListTotalCountAndDeterministicOrder proves total_count is the TRUE
// recipient total (not the page size) and that offset pages are stable and
// disjoint even when every row shares one timestamp (id DESC tiebreaker).
func TestB4_ListTotalCountAndDeterministicOrder(t *testing.T) {
	f := setupB4Fixture(t)
	router := f.router(f.userA)

	var wantIDs []string
	for _, nt := range []notificationentity.NotificationType{
		notificationentity.TypeUserFollowed,
		notificationentity.TypePostLiked,
		notificationentity.TypeComment,
		notificationentity.TypeOrderShipped,
		notificationentity.TypeAuctionBidPlaced,
	} {
		id := f.seed(t, f.userA, notificationentity.UserActor(f.userB), nt, uuid.New(), map[string]interface{}{})
		wantIDs = append(wantIDs, id.String())
	}

	// Collapse every timestamp to one value: ordering must still be total.
	fixed := time.Now().UTC().Truncate(time.Second)
	_, err := f.appDB.Pool().Exec(context.Background(),
		`UPDATE notifications SET created_at = $1 WHERE recipient_id = $2`, fixed, f.userA)
	require.NoError(t, err)

	// Deterministic: two identical reads return the identical sequence.
	first := b4Notifications(t, b4List(t, router, 10, 0))
	second := b4Notifications(t, b4List(t, router, 10, 0))
	require.Len(t, first, 5)
	require.Len(t, second, 5)
	var firstIDs, secondIDs []string
	for i := range first {
		firstIDs = append(firstIDs, first[i].(map[string]any)["id"].(string))
		secondIDs = append(secondIDs, second[i].(map[string]any)["id"].(string))
	}
	require.Equal(t, firstIDs, secondIDs, "identical reads must return identical order")

	// Tiebreaker is id DESC: the page is the exact descending-id sequence.
	sorted := append([]string(nil), wantIDs...)
	sort.Sort(sort.Reverse(sort.StringSlice(sorted)))
	require.Equal(t, sorted, firstIDs, "created_at tie must break by id DESC")

	// Pagination windows are disjoint and cover every row exactly once.
	p0 := b4Notifications(t, b4List(t, router, 2, 0))
	p1 := b4Notifications(t, b4List(t, router, 2, 2))
	p2 := b4Notifications(t, b4List(t, router, 2, 4))
	p3data := b4List(t, router, 2, 10)
	p3 := b4Notifications(t, p3data)
	require.Len(t, p0, 2)
	require.Len(t, p1, 2)
	require.Len(t, p2, 1)
	require.Len(t, p3, 0, "past-the-end page must be empty, not an error")

	seen := map[string]bool{}
	for _, page := range [][]any{p0, p1, p2} {
		for _, n := range page {
			id := n.(map[string]any)["id"].(string)
			require.False(t, seen[id], "duplicate row %s across pages", id)
			seen[id] = true
		}
	}
	require.Len(t, seen, 5, "pages must cover every row exactly once")

	// total_count is the true total on EVERY page — never the page size.
	for _, data := range []map[string]any{
		b4List(t, router, 2, 0), b4List(t, router, 2, 4), p3data,
	} {
		require.Equal(t, 5, b4Count(t, data, "total_count"), "total_count payload: %v", data)
		require.Equal(t, 5, b4Count(t, data, "unread_count"))
	}
}

// TestB4_DetailOwnNotificationParityWithList proves GET /:id returns the
// owned row with field projection identical to the list path (B1 content,
// actor hydration, audience).
func TestB4_DetailOwnNotificationParityWithList(t *testing.T) {
	f := setupB4Fixture(t)
	router := f.router(f.userA)

	userRow := f.seed(t, f.userA, notificationentity.UserActor(f.userB),
		notificationentity.TypePostLiked, uuid.New(), map[string]interface{}{})
	sysRow := f.seed(t, f.userA, notificationentity.SystemActor(),
		notificationentity.TypeOrderShipped, uuid.New(), map[string]interface{}{"orderId": uuid.NewString()})

	listed := map[string]map[string]any{}
	for _, n := range b4Notifications(t, b4List(t, router, 10, 0)) {
		m := n.(map[string]any)
		listed[m["id"].(string)] = m
	}
	require.Len(t, listed, 2)

	for _, id := range []uuid.UUID{userRow, sysRow} {
		code, data := doB4JSON(t, router, http.MethodGet,
			"/api/v1/notifications/"+id.String(), nil)
		require.Equal(t, http.StatusOK, code, "detail payload: %v", data)
		require.NotNil(t, data)
		listEntry := listed[id.String()]
		require.NotNil(t, listEntry, "detail row must appear in the list")
		for _, key := range []string{
			"id", "user_id", "type", "title", "body",
			"audience", "actor_kind", "is_read", "created_at",
		} {
			require.Equal(t, listEntry[key], data[key], "detail/list parity for %s", key)
		}
		require.Equal(t, listEntry["data"], data["data"], "detail/list data parity")
		require.Equal(t, listEntry["actor"], data["actor"], "detail/list actor parity")
	}

	// The user-actor row hydrates a card; the system row omits it.
	userDetail := listed[userRow.String()]
	require.NotNil(t, userDetail["actor"], "user-actor row must hydrate actor card")
	sysDetail := listed[sysRow.String()]
	require.Nil(t, sysDetail["actor"], "system row must omit actor card")
	require.Equal(t, "system", sysDetail["actor_kind"])
}

// TestB4_DetailOwnershipAndNotFound proves the detail query is
// ownership-scoped: another recipient's row, a missing row, and a malformed
// id never leak existence (404/404/400).
func TestB4_DetailOwnershipAndNotFound(t *testing.T) {
	f := setupB4Fixture(t)
	routerA := f.router(f.userA)
	routerB := f.router(f.userB)

	owned := f.seed(t, f.userA, notificationentity.UserActor(f.userB),
		notificationentity.TypePostLiked, uuid.New(), map[string]interface{}{})

	code, _ := doB4JSON(t, routerB, http.MethodGet, "/api/v1/notifications/"+owned.String(), nil)
	require.Equal(t, http.StatusNotFound, code, "other recipient's row must read as 404")

	code, _ = doB4JSON(t, routerA, http.MethodGet, "/api/v1/notifications/"+uuid.NewString(), nil)
	require.Equal(t, http.StatusNotFound, code, "missing row must read as 404")

	code, _ = doB4JSON(t, routerA, http.MethodGet, "/api/v1/notifications/not-a-uuid", nil)
	require.Equal(t, http.StatusBadRequest, code, "malformed id must read as 400")
}

// TestB4_DetailDeletedIsGone proves a deleted notification reads as 404 on
// the detail endpoint.
func TestB4_DetailDeletedIsGone(t *testing.T) {
	f := setupB4Fixture(t)
	router := f.router(f.userA)

	id := f.seed(t, f.userA, notificationentity.UserActor(f.userB),
		notificationentity.TypePostLiked, uuid.New(), map[string]interface{}{})

	code, _ := doB4JSON(t, router, http.MethodDelete, "/api/v1/notifications/"+id.String(), nil)
	require.Equal(t, http.StatusOK, code)

	code, _ = doB4JSON(t, router, http.MethodGet, "/api/v1/notifications/"+id.String(), nil)
	require.Equal(t, http.StatusNotFound, code, "deleted row must read as 404")
}

// TestB4_ReadByEntityConsistency proves read-by-entity flips ONLY the
// matching recipient rows, returns the authoritative post-mutation
// unread_count, emits exactly one notification.updated on state change, and
// is idempotent on repeat.
func TestB4_ReadByEntityConsistency(t *testing.T) {
	f := setupB4Fixture(t)
	routerA := f.router(f.userA)
	routerB := f.router(f.userB)

	roomX, roomY := uuid.New(), uuid.New()
	chat := notificationentity.TypeChatMessage
	// match2 uses a distinct actor: dedup is on
	// (recipient, actor_key, type, entity_id), so two rows for the same
	// (recipient, room) need distinct actors.
	match1 := f.seed(t, f.userA, notificationentity.UserActor(f.userB), chat, roomX, map[string]interface{}{"chatId": roomX.String()})
	match2 := f.seed(t, f.userA, notificationentity.UserActor(f.sender), chat, roomX, map[string]interface{}{"chatId": roomX.String()})
	otherEntity := f.seed(t, f.userA, notificationentity.UserActor(f.userB), chat, roomY, map[string]interface{}{"chatId": roomY.String()})
	otherType := f.seed(t, f.userA, notificationentity.UserActor(f.userB), notificationentity.TypeOrderCreated, roomX, map[string]interface{}{})
	otherRecipient := f.seed(t, f.userB, notificationentity.UserActor(f.userA), chat, roomX, map[string]interface{}{"chatId": roomX.String()})

	body := map[string]string{"entity_type": string(chat), "entity_id": roomX.String()}
	code, data := doB4JSON(t, routerA, http.MethodPost, "/api/v1/notifications/read-by-entity", body)
	require.Equal(t, http.StatusOK, code, "payload: %v", data)
	require.Equal(t, true, data["success"])
	require.Equal(t, 2, b4Count(t, data, "unread_count"), "only the 2 matching rows flip; 2 of A's 4 stay unread")

	// Canonical authority agrees.
	_, countData := doB4JSON(t, routerA, http.MethodGet, "/api/v1/notifications/unread-count", nil)
	require.Equal(t, 2, b4Count(t, countData, "count"))

	// Exactly one realtime event carrying the post-mutation count.
	events := f.outbox.updatedEvents()
	require.Len(t, events, 1, "state change must emit exactly one notification.updated")
	var eventCount int
	switch raw := events[0].Payload["unread_count"].(type) {
	case float64:
		eventCount = int(raw)
	case int:
		eventCount = raw
	default:
		t.Fatalf("event unread_count must be numeric, got %T: %v", events[0].Payload["unread_count"], events[0].Payload)
	}
	require.Equal(t, 2, eventCount)

	// Non-matching rows are untouched: still unread.
	_, detailOther := doB4JSON(t, routerA, http.MethodGet, "/api/v1/notifications/"+otherEntity.String(), nil)
	require.Equal(t, false, detailOther["is_read"])
	_, detailType := doB4JSON(t, routerA, http.MethodGet, "/api/v1/notifications/"+otherType.String(), nil)
	require.Equal(t, false, detailType["is_read"])
	_, detailMatch1 := doB4JSON(t, routerA, http.MethodGet, "/api/v1/notifications/"+match1.String(), nil)
	require.Equal(t, true, detailMatch1["is_read"])
	_, detailMatch2 := doB4JSON(t, routerA, http.MethodGet, "/api/v1/notifications/"+match2.String(), nil)
	require.Equal(t, true, detailMatch2["is_read"])

	// The other recipient's row is untouched.
	_, countB := doB4JSON(t, routerB, http.MethodGet, "/api/v1/notifications/unread-count", nil)
	require.Equal(t, 1, b4Count(t, countB, "count"))
	_, detailOtherRecipient := doB4JSON(t, routerB, http.MethodGet, "/api/v1/notifications/"+otherRecipient.String(), nil)
	require.Equal(t, false, detailOtherRecipient["is_read"])

	// Repeat is idempotent: same count, no further event.
	code, data = doB4JSON(t, routerA, http.MethodPost, "/api/v1/notifications/read-by-entity", body)
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 2, b4Count(t, data, "unread_count"))
	require.Equal(t, 1, f.outbox.count(), "idempotent repeat must emit no further event")

	// Zero-match is a successful no-op with the authoritative count and no event.
	code, data = doB4JSON(t, routerA, http.MethodPost, "/api/v1/notifications/read-by-entity",
		map[string]string{"entity_type": string(chat), "entity_id": uuid.NewString()})
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 2, b4Count(t, data, "unread_count"))
	require.Equal(t, 1, f.outbox.count(), "zero-match must emit no event")
}
