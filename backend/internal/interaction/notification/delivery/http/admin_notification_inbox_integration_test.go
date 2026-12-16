//go:build integration

package http_test

// Phase 2C.1 Admin Work Inbox HTTP proof, against the real migrated schema
// and the production handler + repository stack: recipient-scoped,
// audience-scoped list with true total and scoped unread, category/status
// filters, scoped unread-count, scoped read-all, and reuse of the existing
// read-one/delete operations with ownership validation.
//
// The auth middleware is replaced by a fixed user_id — the same pattern as
// the existing notification integration suites. Production wires these
// handlers under adminRoutes (RequireAdminMiddleware); the middleware itself
// is covered by the admin authority matrix tests.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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

type adminInboxFixture struct {
	appDB   *db.DB
	repo    notificationpkg.Repository
	handler *notificationhttp.NotificationHandler
	adminA  uuid.UUID
	adminB  uuid.UUID
}

func setupAdminInboxFixture(t *testing.T) *adminInboxFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())
	handler := notificationhttp.NewNotificationHandlerWithDefaults(appDB, zap.NewNop())

	ctx := context.Background()
	adminA, adminB := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{adminA, adminB} {
		_, err := appDB.Pool().Exec(ctx,
			`INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			 VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`,
			id, "fb-"+id.String(), id.String()+"@test.invalid",
		)
		require.NoError(t, err, "seed user %s", id)
	}

	return &adminInboxFixture{
		appDB:   appDB,
		repo:    notificationrepoimpl.NewNotificationRepository(),
		handler: handler,
		adminA:  adminA,
		adminB:  adminB,
	}
}

func (f *adminInboxFixture) seed(t *testing.T, recipient uuid.UUID, audience notificationentity.Audience, notifyType string) uuid.UUID {
	t.Helper()

	n, err := notificationentity.NewNotificationWithAudience(
		recipient,
		notificationentity.SystemActor(),
		notificationentity.NotificationType(notifyType),
		uuid.New(),
		map[string]interface{}{},
		audience,
	)
	require.NoError(t, err)

	var id uuid.UUID
	err = f.appDB.WithTx(context.Background(), func(tx db.Tx) error {
		var inserted bool
		var err error
		id, inserted, err = f.repo.Insert(context.Background(), tx, n)
		require.True(t, inserted)
		return err
	})
	require.NoError(t, err)
	return id
}

// adminInboxRouter mounts the admin inbox routes with a fixed authenticated
// admin, mirroring the production adminRoutes registration (without the
// group-level RequireAdminMiddleware, covered elsewhere).
func adminInboxRouter(userID *uuid.UUID, handler *notificationhttp.NotificationHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(func(c *gin.Context) {
		if userID != nil {
			c.Set("user_id", *userID)
		}
		c.Next()
	})

	admin := router.Group("/api/v1/admin")
	admin.GET("/notifications", handler.GetAdminNotifications)
	admin.GET("/notifications/unread-count", handler.GetAdminUnreadCount)
	admin.POST("/notifications/read-all", handler.MarkAllAdminAsRead)

	// Existing user operations, reused unchanged by the inbox UI.
	user := router.Group("/api/v1/notifications")
	user.POST("/:id/read", handler.MarkNotificationAsRead)
	user.DELETE("/:id", handler.DeleteNotification)
	return router
}

type inboxListBody struct {
	Success bool `json:"success"`
	Data    struct {
		Notifications []struct {
			ID       string `json:"id"`
			UserID   string `json:"user_id"`
			Type     string `json:"type"`
			Audience string `json:"audience"`
			IsRead   bool   `json:"is_read"`
		} `json:"notifications"`
		TotalCount  int    `json:"total_count"`
		UnreadCount int    `json:"unread_count"`
		Limit       int    `json:"limit"`
		Offset      int    `json:"offset"`
		Category    string `json:"category"`
		Status      string `json:"status"`
	} `json:"data"`
}

func getInbox(t *testing.T, router *gin.Engine, path string) (int, inboxListBody) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var body inboxListBody
	if w.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	}
	return w.Code, body
}

func postJSON(t *testing.T, router *gin.Engine, path string) (int, map[string]any) {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	var body map[string]any
	if w.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	}
	return w.Code, body
}

func deleteReq(t *testing.T, router *gin.Engine, path string) int {
	t.Helper()

	req := httptest.NewRequest(http.MethodDelete, path, nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code
}

func TestAdminInbox_ListIsScopedToSelfAndAdminWork(t *testing.T) {
	f := setupAdminInboxFixture(t)
	routerA := adminInboxRouter(&f.adminA, f.handler)
	routerB := adminInboxRouter(&f.adminB, f.handler)

	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested")
	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.created")
	f.seed(t, f.adminA, notificationentity.AudiencePersonal, "withdrawal.requested")
	f.seed(t, f.adminA, notificationentity.AudienceAdminAlert, "money.refund_failed")
	f.seed(t, f.adminB, notificationentity.AudienceAdminWork, "withdrawal.requested")

	code, body := getInbox(t, routerA, "/api/v1/admin/notifications")
	require.Equal(t, http.StatusOK, code)
	require.True(t, body.Success)
	require.Equal(t, 2, body.Data.TotalCount, "only own admin_work rows count")
	require.Len(t, body.Data.Notifications, 2)
	require.Equal(t, 2, body.Data.UnreadCount, "scoped unread excludes personal/admin_alert")
	for _, n := range body.Data.Notifications {
		require.Equal(t, f.adminA.String(), n.UserID)
		require.Equal(t, "admin_work", n.Audience, "every row carries its stored audience")
		require.False(t, n.IsRead)
	}

	// Admin B sees only their own row.
	code, bodyB := getInbox(t, routerB, "/api/v1/admin/notifications")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 1, bodyB.Data.TotalCount)
	require.Equal(t, f.adminB.String(), bodyB.Data.Notifications[0].UserID)
}

func TestAdminInbox_FiltersAndPagination(t *testing.T) {
	f := setupAdminInboxFixture(t)
	router := adminInboxRouter(&f.adminA, f.handler)

	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested")
	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.created")
	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.user_responded")

	code, body := getInbox(t, router, "/api/v1/admin/notifications?category=support")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 2, body.Data.TotalCount)
	require.Equal(t, "support", body.Data.Category)

	code, body = getInbox(t, router, "/api/v1/admin/notifications?limit=1&offset=1")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 3, body.Data.TotalCount, "total is the true match count, not the page size")
	require.Len(t, body.Data.Notifications, 1)
	require.Equal(t, 1, body.Data.Limit)
	require.Equal(t, 1, body.Data.Offset)

	code, _ = getInbox(t, router, "/api/v1/admin/notifications?category=bogus")
	require.Equal(t, http.StatusBadRequest, code)

	code, _ = getInbox(t, router, "/api/v1/admin/notifications?status=bogus")
	require.Equal(t, http.StatusBadRequest, code)

	code, _ = getInbox(t, router, "/api/v1/admin/notifications?limit=1000")
	require.Equal(t, http.StatusBadRequest, code)
}

func TestAdminInbox_UnreadCountScoped(t *testing.T) {
	f := setupAdminInboxFixture(t)
	router := adminInboxRouter(&f.adminA, f.handler)

	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested")
	f.seed(t, f.adminA, notificationentity.AudiencePersonal, "order.created")
	f.seed(t, f.adminA, notificationentity.AudienceAdminAlert, "money.refund_failed")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/notifications/unread-count", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var body struct {
		Data struct {
			Count int `json:"count"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, 1, body.Data.Count)
}

func TestAdminInbox_ReadAllScopesToAdminWork(t *testing.T) {
	f := setupAdminInboxFixture(t)
	router := adminInboxRouter(&f.adminA, f.handler)

	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested")
	f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "support.ticket.created")
	personal := f.seed(t, f.adminA, notificationentity.AudiencePersonal, "order.created")
	alert := f.seed(t, f.adminA, notificationentity.AudienceAdminAlert, "money.refund_failed")

	code, body := postJSON(t, router, "/api/v1/admin/notifications/read-all")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, float64(0), body["data"].(map[string]any)["unread_count"])

	// Personal and admin_alert rows stay unread; global user unread is 2.
	var globalUnread int
	err := f.appDB.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		globalUnread, err = f.repo.CountUnread(context.Background(), tx, f.adminA)
		return err
	})
	require.NoError(t, err)
	require.Equal(t, 2, globalUnread)

	for _, id := range []uuid.UUID{personal, alert} {
		var got *notificationentity.Notification
		err := f.appDB.WithTx(context.Background(), func(tx db.Tx) error {
			var err error
			got, err = f.repo.GetByID(context.Background(), tx, id)
			return err
		})
		require.NoError(t, err)
		require.False(t, got.IsRead)
	}

	// Scoped list status filter reflects the mark-all.
	code, list := getInbox(t, router, "/api/v1/admin/notifications?status=unread")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 0, list.Data.TotalCount)
}

func TestAdminInbox_ReadOneAndDeleteReuseOwnership(t *testing.T) {
	f := setupAdminInboxFixture(t)
	routerA := adminInboxRouter(&f.adminA, f.handler)
	routerB := adminInboxRouter(&f.adminB, f.handler)

	adminRow := f.seed(t, f.adminA, notificationentity.AudienceAdminWork, "withdrawal.requested")

	// Other admin cannot read or delete the row.
	code, _ := postJSON(t, routerB, "/api/v1/notifications/"+adminRow.String()+"/read")
	require.Equal(t, http.StatusNotFound, code)
	require.Equal(t, http.StatusNotFound, deleteReq(t, routerB, "/api/v1/notifications/"+adminRow.String()))

	// Owner read-one works and is reflected in the scoped unread count.
	code, _ = postJSON(t, routerA, "/api/v1/notifications/"+adminRow.String()+"/read")
	require.Equal(t, http.StatusOK, code)

	code, list := getInbox(t, routerA, "/api/v1/admin/notifications?status=read")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 1, list.Data.TotalCount)

	// Owner delete works.
	require.Equal(t, http.StatusOK, deleteReq(t, routerA, "/api/v1/notifications/"+adminRow.String()))
	code, list = getInbox(t, routerA, "/api/v1/admin/notifications")
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 0, list.Data.TotalCount)
}

func TestAdminInbox_UnauthenticatedRejected(t *testing.T) {
	f := setupAdminInboxFixture(t)
	router := adminInboxRouter(nil, f.handler)

	code, _ := getInbox(t, router, "/api/v1/admin/notifications")
	require.Equal(t, http.StatusUnauthorized, code)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/notifications/unread-count", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusUnauthorized, w.Code)

	code, _ = postJSON(t, router, "/api/v1/admin/notifications/read-all")
	require.Equal(t, http.StatusUnauthorized, code)
}
