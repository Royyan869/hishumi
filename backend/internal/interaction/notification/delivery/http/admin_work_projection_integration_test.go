//go:build integration

package http_test

// Phase 2D.1B DB integration proof: Admin Work Inbox status projection
// against the real migrated schema and the production handler + repository +
// WorkStatusStore stack.
//
// The auth middleware is replaced by a fixed user_id plus an explicitly
// injected Actor (capability.WithActor) — the same authority the production
// ActorContextInject middleware resolves per request from the database.
// Capability strings are the canonical platform constants.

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
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityentity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

var projectionAllReadCaps = []string{
	"seller.verification.review",
	"moderation.case.read",
	"moderation.appeal.read",
	"support.ticket.read",
	"finance.resolution.manage",
	"finance.withdraw.read",
}

type projectionWorkStatus struct {
	State            string `json:"state"`
	Domain           string `json:"domain"`
	Status           string `json:"status"`
	Terminal         *bool  `json:"terminal"`
	CaseStatus       string `json:"case_status"`
	SettlementStatus string `json:"settlement_status"`
	Closed           *bool  `json:"closed"`
	Assignment       string `json:"assignment"`
}

type projectionItem struct {
	ID         string                `json:"id"`
	Type       string                `json:"type"`
	IsRead     bool                  `json:"is_read"`
	WorkStatus *projectionWorkStatus `json:"work_status"`
}

type projectionListBody struct {
	Success bool `json:"success"`
	Data    struct {
		Notifications []projectionItem `json:"notifications"`
		TotalCount    int              `json:"total_count"`
		UnreadCount   int              `json:"unread_count"`
	} `json:"data"`
}

type projectionFixture struct {
	appDB   *db.DB
	repo    notificationpkg.Repository
	handler *notificationhttp.NotificationHandler
	adminA  uuid.UUID
}

func setupProjectionFixture(t *testing.T) *projectionFixture {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	appDB := db.NewFromPool(tdb.Pool())
	handler := notificationhttp.NewNotificationHandlerWithDefaults(appDB, zap.NewNop())

	ctx := context.Background()
	adminA := uuid.New()
	_, err := appDB.Pool().Exec(ctx,
		`INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		 VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`,
		adminA, "fb-"+adminA.String(), adminA.String()+"@test.invalid",
	)
	require.NoError(t, err)

	return &projectionFixture{
		appDB:   appDB,
		repo:    notificationrepoimpl.NewNotificationRepository(),
		handler: handler,
		adminA:  adminA,
	}
}

func (f *projectionFixture) insertUser(t *testing.T) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := f.appDB.Pool().Exec(context.Background(),
		`INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		 VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())`,
		id, "fb-"+id.String(), id.String()+"@test.invalid",
	)
	require.NoError(t, err)
	return id
}

func (f *projectionFixture) seedWorkRow(t *testing.T, recipient uuid.UUID, notifyType string, entityID uuid.UUID, data map[string]interface{}) {
	t.Helper()
	n, err := notificationentity.NewNotificationWithAudience(
		recipient,
		notificationentity.SystemActor(),
		notificationentity.NotificationType(notifyType),
		entityID,
		data,
		notificationentity.AudienceAdminWork,
	)
	require.NoError(t, err)
	err = f.appDB.WithTx(context.Background(), func(tx db.Tx) error {
		_, inserted, err := f.repo.Insert(context.Background(), tx, n)
		require.True(t, inserted)
		return err
	})
	require.NoError(t, err)
}

func projectionRouter(userID uuid.UUID, caps []string, handler *notificationhttp.NotificationHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(gin.Recovery())
	actor := &capabilityentity.Actor{ID: userID, Capabilities: append([]string{}, caps...)}
	router.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Request = c.Request.WithContext(capability.WithActor(c.Request.Context(), actor))
		c.Next()
	})
	admin := router.Group("/api/v1/admin")
	admin.GET("/notifications", handler.GetAdminNotifications)
	return router
}

func getProjectionList(t *testing.T, router *gin.Engine) (int, projectionListBody) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/notifications?limit=100", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var body projectionListBody
	if w.Code == http.StatusOK {
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	}
	return w.Code, body
}

func findProjectionItems(body projectionListBody, notifyType string) []projectionItem {
	var out []projectionItem
	for _, it := range body.Data.Notifications {
		if it.Type == notifyType {
			out = append(out, it)
		}
	}
	return out
}

func seedSixDomains(t *testing.T, f *projectionFixture) map[string]uuid.UUID {
	t.Helper()
	ctx := context.Background()
	pool := f.appDB.Pool()
	ids := map[string]uuid.UUID{}

	// KYC: verification row for a user; projection reads CURRENT status.
	kycUser := f.insertUser(t)
	_, err := pool.Exec(ctx, `INSERT INTO user_verifications (user_id, status, full_name) VALUES ($1, 'approved', 'Test KYC User')`, kycUser)
	require.NoError(t, err)
	ids["kycUser"] = kycUser

	// Moderation: resolved case + report correlation is irrelevant to the
	// projection (only data.caseId is read).
	caseID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO cases (id, subject_type, subject_id, status) VALUES ($1, 'post', $2, 'resolved')`,
		caseID, uuid.New())
	require.NoError(t, err)
	ids["case"] = caseID

	// Appeal: case -> decision -> appeal chain.
	appealCaseID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO cases (id, subject_type, subject_id, status) VALUES ($1, 'post', $2, 'open')`,
		appealCaseID, uuid.New())
	require.NoError(t, err)
	moderator := f.insertUser(t)
	var decisionID uuid.UUID
	err = pool.QueryRow(ctx,
		`INSERT INTO decisions (case_id, decided_by, outcome, decision_note) VALUES ($1, $2, 'violation', 'note') RETURNING id`,
		appealCaseID, moderator).Scan(&decisionID)
	require.NoError(t, err)
	var appealID uuid.UUID
	err = pool.QueryRow(ctx,
		`INSERT INTO appeals (appealed_by, message, status, decision_id) VALUES ($1, 'appeal message', 'approved', $2) RETURNING id`,
		f.insertUser(t), decisionID).Scan(&appealID)
	require.NoError(t, err)
	ids["appeal"] = appealID
	ids["decision"] = decisionID

	// Support: one ticket assigned to adminA, one unassigned.
	owner := f.insertUser(t)
	for _, name := range []string{"ticketMe", "ticketOpen"} {
		roomID := uuid.New()
		_, err = pool.Exec(ctx,
			`INSERT INTO chat_rooms (id, room_type, participant_a) VALUES ($1, 'support', $2)`, roomID, owner)
		require.NoError(t, err)
		ticketID := uuid.New()
		if name == "ticketMe" {
			_, err = pool.Exec(ctx,
				`INSERT INTO support_tickets (id, user_id, chat_room_id, category, priority, status, escalation, assigned_admin_id, assigned_at)
				 VALUES ($1, $2, $3, 'order_issue', 'medium', 'in_progress', 'none', $4, NOW())`,
				ticketID, owner, roomID, f.adminA)
		} else {
			_, err = pool.Exec(ctx,
				`INSERT INTO support_tickets (id, user_id, chat_room_id, category, priority, status, escalation)
				 VALUES ($1, $2, $3, 'order_issue', 'medium', 'open', 'none')`,
				ticketID, owner, roomID)
		}
		require.NoError(t, err)
		ids[name] = ticketID
	}

	// Resolution: open refund case (failed settlement) + closed case.
	buyer := f.insertUser(t)
	seller := f.insertUser(t)
	bankAccountID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO bank_accounts (
			id, user_id, bank_name, bank_code, account_number, account_holder_name,
			is_default, status
		) VALUES ($1, $2, 'Bank Central Asia', 'BCA', '1234567890', 'Test Seller', false, 'approved')
	`, bankAccountID, seller)
	require.NoError(t, err)
	orderID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount, total_payable_amount,
			buyer_funded_base_amount, status, payment_expires_at,
			seller_store_name_snapshot, preparation_time_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		) VALUES (
			$1,$2,$3,'for_sale',$1,
			1,10000,10000,5000,
			0,0,15000,
			15000,'shipped',NOW()+INTERVAL '1 hour',
			'Test Store','1_3_days',
			'Seller Name','081200000001','Buyer Name','081200000002'
		)
	`, orderID, buyer, seller)
	require.NoError(t, err)
	openCase := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO resolution_cases (
			id, order_id, buyer_id, seller_id,
			status, settlement_status, reason_code, evidence_urls,
			requested_amount, opened_at, updated_at
		) VALUES ($1,$2,$3,$4,'resolved_product_refund','failed','item_damaged',ARRAY[]::text[],15000,NOW(),NOW())
	`, openCase, orderID, buyer, seller)
	require.NoError(t, err)
	ids["resolutionOpen"] = openCase

	orderID2 := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id,
			quantity, unit_price, subtotal, shipping_total,
			commission_percent, commission_amount, total_payable_amount,
			buyer_funded_base_amount, status, payment_expires_at,
			seller_store_name_snapshot, preparation_time_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		) VALUES (
			$1,$2,$3,'for_sale',$1,
			1,10000,10000,5000,
			0,0,15000,
			15000,'shipped',NOW()+INTERVAL '1 hour',
			'Test Store','1_3_days',
			'Seller Name','081200000001','Buyer Name','081200000002'
		)
	`, orderID2, buyer, seller)
	require.NoError(t, err)
	closedCase := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO resolution_cases (
			id, order_id, buyer_id, seller_id,
			status, settlement_status, reason_code, evidence_urls,
			requested_amount, opened_at, updated_at, closed_at
		) VALUES ($1,$2,$3,$4,'resolved_refund','succeeded','item_damaged',ARRAY[]::text[],15000,NOW(),NOW(),NOW())
	`, closedCase, orderID2, buyer, seller)
	require.NoError(t, err)
	ids["resolutionClosed"] = closedCase

	// Withdrawals: SETTLED and COMPLETED stay distinct, both terminal.
	settledID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO withdrawals (id, seller_id, bank_account_id, amount, fee_amount, status, created_at, updated_at)
		 VALUES ($1, $2, $3, 100000, 4000, 'SETTLED', NOW(), NOW())`, settledID, seller, bankAccountID)
	require.NoError(t, err)
	completedID := uuid.New()
	_, err = pool.Exec(ctx,
		`INSERT INTO withdrawals (id, seller_id, bank_account_id, amount, fee_amount, status, created_at, updated_at)
		 VALUES ($1, $2, $3, 50000, 2000, 'COMPLETED', NOW(), NOW())`, completedID, seller, bankAccountID)
	require.NoError(t, err)
	ids["withdrawalSettled"] = settledID
	ids["withdrawalCompleted"] = completedID

	return ids
}

func seedWorkNotifications(t *testing.T, f *projectionFixture, ids map[string]uuid.UUID) {
	t.Helper()
	a := f.adminA
	f.seedWorkRow(t, a, "seller.verification.submitted", ids["kycUser"],
		map[string]interface{}{"sellerId": ids["kycUser"].String()})
	f.seedWorkRow(t, a, "moderation.report.submitted", uuid.New(),
		map[string]interface{}{"reportId": uuid.New().String(), "caseId": ids["case"].String()})
	f.seedWorkRow(t, a, "moderation.appeal.submitted", ids["appeal"],
		map[string]interface{}{"appealId": ids["appeal"].String(), "decisionId": ids["decision"].String()})
	f.seedWorkRow(t, a, "support.ticket.created", ids["ticketMe"],
		map[string]interface{}{"ticketId": ids["ticketMe"].String()})
	f.seedWorkRow(t, a, "support.ticket.created", ids["ticketOpen"],
		map[string]interface{}{"ticketId": ids["ticketOpen"].String()})
	// Settlement row carries a per-attempt entity_id; data.caseId is canonical.
	f.seedWorkRow(t, a, "resolution.settlement_failed", uuid.New(),
		map[string]interface{}{"caseId": ids["resolutionOpen"].String(), "outcome": "refund"})
	f.seedWorkRow(t, a, "resolution.admin_review", ids["resolutionClosed"],
		map[string]interface{}{"caseId": ids["resolutionClosed"].String()})
	f.seedWorkRow(t, a, "withdrawal.requested", ids["withdrawalSettled"],
		map[string]interface{}{"withdrawalId": ids["withdrawalSettled"].String()})
	f.seedWorkRow(t, a, "withdrawal.requested", ids["withdrawalCompleted"],
		map[string]interface{}{"withdrawalId": ids["withdrawalCompleted"].String()})
}

func TestProjectionIntegration_AllAvailable(t *testing.T) {
	f := setupProjectionFixture(t)
	ids := seedSixDomains(t, f)
	seedWorkNotifications(t, f, ids)

	code, body := getProjectionList(t, projectionRouter(f.adminA, projectionAllReadCaps, f.handler))
	require.Equal(t, http.StatusOK, code)
	require.True(t, body.Success)
	require.Equal(t, 9, body.Data.TotalCount)
	require.Equal(t, 9, body.Data.UnreadCount)
	require.Len(t, body.Data.Notifications, 9)

	byType := map[string][]projectionItem{}
	for _, it := range body.Data.Notifications {
		require.NotNil(t, it.WorkStatus, "every inbox row must carry work_status, type %s", it.Type)
		require.False(t, it.IsRead, "projection must not change read state")
		byType[it.Type] = append(byType[it.Type], it)
	}

	kyc := byType["seller.verification.submitted"]
	require.Len(t, kyc, 1)
	require.Equal(t, "available", kyc[0].WorkStatus.State)
	require.Equal(t, "verification", kyc[0].WorkStatus.Domain)
	require.Equal(t, "approved", kyc[0].WorkStatus.Status)
	require.NotNil(t, kyc[0].WorkStatus.Terminal)
	require.False(t, *kyc[0].WorkStatus.Terminal)

	mod := byType["moderation.report.submitted"]
	require.Len(t, mod, 1)
	require.Equal(t, "available", mod[0].WorkStatus.State)
	require.Equal(t, "resolved", mod[0].WorkStatus.Status)
	require.NotNil(t, mod[0].WorkStatus.Terminal)
	require.True(t, *mod[0].WorkStatus.Terminal)

	app := byType["moderation.appeal.submitted"]
	require.Len(t, app, 1)
	require.Equal(t, "available", app[0].WorkStatus.State)
	require.Equal(t, "appeal", app[0].WorkStatus.Domain)
	require.Equal(t, "approved", app[0].WorkStatus.Status)
	require.True(t, *app[0].WorkStatus.Terminal)

	sup := byType["support.ticket.created"]
	require.Len(t, sup, 2)
	assignments := map[string]string{}
	for _, it := range sup {
		require.Equal(t, "available", it.WorkStatus.State)
		assignments[it.WorkStatus.Assignment] = it.WorkStatus.Status
		raw, err := json.Marshal(it.WorkStatus)
		require.NoError(t, err)
		require.NotContains(t, string(raw), f.adminA.String(), "assignee UUID must never leak")
	}
	require.Equal(t, "in_progress", assignments["assigned_to_me"])
	require.Equal(t, "open", assignments["unassigned"])

	resFail := byType["resolution.settlement_failed"]
	require.Len(t, resFail, 1)
	require.Equal(t, "available", resFail[0].WorkStatus.State)
	require.Equal(t, "resolved_product_refund", resFail[0].WorkStatus.CaseStatus)
	require.Equal(t, "failed", resFail[0].WorkStatus.SettlementStatus)
	require.NotNil(t, resFail[0].WorkStatus.Closed)
	require.False(t, *resFail[0].WorkStatus.Closed)
	require.Empty(t, resFail[0].WorkStatus.Status)

	resReview := byType["resolution.admin_review"]
	require.Len(t, resReview, 1)
	require.Equal(t, "resolved_refund", resReview[0].WorkStatus.CaseStatus)
	require.Equal(t, "succeeded", resReview[0].WorkStatus.SettlementStatus)
	require.True(t, *resReview[0].WorkStatus.Closed)
	require.True(t, *resReview[0].WorkStatus.Terminal)

	wd := byType["withdrawal.requested"]
	require.Len(t, wd, 2)
	statuses := map[string]bool{}
	for _, it := range wd {
		require.Equal(t, "available", it.WorkStatus.State)
		require.True(t, *it.WorkStatus.Terminal)
		statuses[it.WorkStatus.Status] = true
	}
	require.True(t, statuses["SETTLED"] && statuses["COMPLETED"], "SETTLED and COMPLETED stay distinct, got %v", statuses)
}

func TestProjectionIntegration_NoCapabilitiesAllRestricted(t *testing.T) {
	f := setupProjectionFixture(t)
	ids := seedSixDomains(t, f)
	seedWorkNotifications(t, f, ids)

	code, body := getProjectionList(t, projectionRouter(f.adminA, nil, f.handler))
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 9, body.Data.TotalCount)
	require.Equal(t, 9, body.Data.UnreadCount, "restricted projection still counts unread normally")
	for _, it := range body.Data.Notifications {
		require.NotNil(t, it.WorkStatus)
		require.Equal(t, "restricted", it.WorkStatus.State, "type %s", it.Type)
		require.NotEmpty(t, it.WorkStatus.Domain)
		require.Empty(t, it.WorkStatus.Status)
		require.Nil(t, it.WorkStatus.Terminal)
	}
}

func TestProjectionIntegration_PartialCapsMissingAndIsolation(t *testing.T) {
	f := setupProjectionFixture(t)
	ids := seedSixDomains(t, f)
	seedWorkNotifications(t, f, ids)

	// Missing canonical rows: report pointing at a nonexistent case, and a
	// KYC notification for a user with no verification row.
	ghostUser := f.insertUser(t)
	f.seedWorkRow(t, f.adminA, "seller.verification.submitted", ghostUser,
		map[string]interface{}{"sellerId": ghostUser.String()})
	f.seedWorkRow(t, f.adminA, "moderation.report.submitted", uuid.New(),
		map[string]interface{}{"reportId": uuid.New().String(), "caseId": uuid.New().String()})
	// Broken resolution key: unparseable caseId; attempt entity must not rescue it.
	f.seedWorkRow(t, f.adminA, "resolution.settlement_pending", uuid.New(),
		map[string]interface{}{"caseId": "broken"})

	// Recipient isolation: a row for another admin must never appear.
	otherAdmin := f.insertUser(t)
	f.seedWorkRow(t, otherAdmin, "withdrawal.requested", ids["withdrawalSettled"],
		map[string]interface{}{"withdrawalId": ids["withdrawalSettled"].String()})

	// Partial caps: everything except moderation.case.read.
	caps := []string{
		"seller.verification.review",
		"moderation.appeal.read",
		"support.ticket.read",
		"finance.resolution.manage",
		"finance.withdraw.read",
	}
	code, body := getProjectionList(t, projectionRouter(f.adminA, caps, f.handler))
	require.Equal(t, http.StatusOK, code)
	require.Equal(t, 12, body.Data.TotalCount)
	require.Equal(t, 12, body.Data.UnreadCount)
	require.Len(t, body.Data.Notifications, 12)

	seen := map[string]int{}
	for _, it := range body.Data.Notifications {
		require.NotNil(t, it.WorkStatus)
		seen[it.Type+"|"+it.WorkStatus.State]++
	}
	// Both moderation rows restrict (capability gap precedes any lookup),
	// even the one whose case exists.
	require.Equal(t, 2, seen["moderation.report.submitted|restricted"], "capability gap restricts without lookup: %v", seen)
	require.Equal(t, 1, seen["seller.verification.submitted|missing"], "user without verification row maps to missing: %v", seen)
	require.Equal(t, 1, seen["resolution.settlement_pending|unavailable"], "broken caseId maps to unavailable: %v", seen)

	for _, it := range body.Data.Notifications {
		require.False(t, it.IsRead)
	}
}

func TestProjectionIntegration_ReadUnreadUntouched(t *testing.T) {
	f := setupProjectionFixture(t)
	ids := seedSixDomains(t, f)
	seedWorkNotifications(t, f, ids)

	_, before := getProjectionList(t, projectionRouter(f.adminA, projectionAllReadCaps, f.handler))
	require.Equal(t, 9, before.Data.UnreadCount)

	// A second read must return identical counts: projection performs no
	// writes, no mark-read, no audience change.
	_, after := getProjectionList(t, projectionRouter(f.adminA, projectionAllReadCaps, f.handler))
	require.Equal(t, before.Data.UnreadCount, after.Data.UnreadCount)
	require.Equal(t, before.Data.TotalCount, after.Data.TotalCount)
	for i := range after.Data.Notifications {
		require.False(t, after.Data.Notifications[i].IsRead)
		require.NotNil(t, after.Data.Notifications[i].WorkStatus)
	}
}
