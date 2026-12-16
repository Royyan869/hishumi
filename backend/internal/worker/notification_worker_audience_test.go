package worker

// Phase 2C.1 producer-audience regression: every admin fanout insert carries
// its audience explicitly per insert — by the caller's recipient role, never
// re-derived from the notification type. Shared types therefore carry
// different audiences per insert (seller copy = personal, admin copy =
// admin_work).

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	dbpkg "github.com/hishumi/backend/pkg/db"
)

// audienceCapture records the full canonical decode of every notifications
// INSERT bound by the repository, including the trailing audience column.
type audienceCapture struct {
	inserts []insertArgView
}

func (c *audienceCapture) withTx() func(context.Context, func(dbpkg.Tx) error) error {
	return func(_ context.Context, fn func(dbpkg.Tx) error) error {
		tx := &mockTxForNotification{
			QueryRowFunc: func(_ context.Context, _ string, args ...any) pgx.Row {
				if len(args) >= 11 {
					c.inserts = append(c.inserts, insertArg(args))
				}
				return &mockRowForNotification{scanValue: uuid.New()}
			},
		}
		return fn(tx)
	}
}

func buildAudienceHandler(t *testing.T, cap *audienceCapture, lister *mockCapabilityLister) *NotificationEventHandler {
	t.Helper()
	mockDB := &mockDBForNotification{WithTxFunc: cap.withTx()}
	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	if lister != nil {
		h.SetCapabilityLister(lister)
	}
	return h
}

func handleAudienceEvent(t *testing.T, h *NotificationEventHandler, eventType string, payload any) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: eventType, Payload: raw,
	}); err != nil {
		t.Fatalf("Handle(%s) error = %v", eventType, err)
	}
}

func audienceByRecipient(inserts []insertArgView) map[uuid.UUID]notificationentity.Audience {
	out := map[uuid.UUID]notificationentity.Audience{}
	for _, in := range inserts {
		out[in.Recipient] = in.Audience
	}
	return out
}

func requireAudience(t *testing.T, byRecipient map[uuid.UUID]notificationentity.Audience, recipient uuid.UUID, want notificationentity.Audience, what string) {
	t.Helper()
	got, ok := byRecipient[recipient]
	if !ok {
		t.Fatalf("%s: no insert for recipient %s", what, recipient)
	}
	if got != want {
		t.Errorf("%s: audience = %q, want %q", what, got, want)
	}
}

// --- MODERATION: report/appeal admin fanout is admin_work -------------------

func TestAudience_ModerationReportFanoutIsAdminWork(t *testing.T) {
	admin1, admin2 := uuid.New(), uuid.New()
	reportID, caseID := uuid.New(), uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.case.read":    {admin1, admin2},
		"moderation.case.resolve": {admin2, admin1},
	}})

	handleAudienceEvent(t, h, "moderation.report.submitted", ReportSubmittedPayload{
		ReportID: reportID.String(), CaseID: caseID.String(),
		SubjectType: "post", ReasonCode: "spam", CreatedAt: "2026-12-12T00:00:00Z",
	})

	if len(cap.inserts) != 2 {
		t.Fatalf("inserts = %d, want 2", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminWork, "report admin1")
	requireAudience(t, byRecipient, admin2, notificationentity.AudienceAdminWork, "report admin2")
}

func TestAudience_ModerationAppealFanoutIsAdminWork(t *testing.T) {
	admin1 := uuid.New()
	appealID, decisionID := uuid.New(), uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.appeal.read":   {admin1},
		"moderation.appeal.review": {admin1},
	}})

	handleAudienceEvent(t, h, "moderation.appeal.submitted", AppealSubmittedPayload{
		AppealID: appealID.String(), DecisionID: decisionID.String(), CreatedAt: "2026-12-12T00:00:00Z",
	})

	if len(cap.inserts) != 1 {
		t.Fatalf("inserts = %d, want 1", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminWork, "appeal admin")
}

// --- SUPPORT: created + user_responded fanout is admin_work -----------------

func TestAudience_SupportCreatedFanoutIsAdminWork(t *testing.T) {
	admin1, userID := uuid.New(), uuid.New()
	ticketID := uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"support.ticket.read":  {admin1},
		"support.ticket.claim": {admin1},
	}})

	handleAudienceEvent(t, h, "support.ticket.created", SupportTicketPayload{
		TicketID: ticketID.String(), UserID: userID.String(), Status: "open",
	})

	if len(cap.inserts) != 1 {
		t.Fatalf("inserts = %d, want 1", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminWork, "support created admin")
}

func TestAudience_SupportUserRespondedIsAdminWork(t *testing.T) {
	adminID, userID := uuid.New(), uuid.New()
	ticketID := uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, nil)

	handleAudienceEvent(t, h, "support.ticket.user_responded", SupportTicketPayload{
		TicketID: ticketID.String(), UserID: userID.String(), AdminID: adminID.String(), Status: "open",
	})

	if len(cap.inserts) != 1 {
		t.Fatalf("inserts = %d, want 1", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, adminID, notificationentity.AudienceAdminWork, "support user_responded admin")
}

// --- WITHDRAWAL: seller personal, admin fanout admin_work -------------------

func TestAudience_WithdrawalRequestedSplit(t *testing.T) {
	withdrawalID, sellerID := uuid.New(), uuid.New()
	admin1 := uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.read":   {admin1},
		"finance.withdraw.review": {admin1},
	}})

	handleAudienceEvent(t, h, "withdrawal.requested", WithdrawalPayload{
		WithdrawalID: withdrawalID.String(), SellerID: sellerID.String(), Amount: 250000,
	})

	if len(cap.inserts) != 2 {
		t.Fatalf("inserts = %d, want 2 (seller + admin)", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, sellerID, notificationentity.AudiencePersonal, "withdrawal seller copy")
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminWork, "withdrawal admin copy")
}

// --- KYC: seller personal, reviewer admin_work ------------------------------

func TestAudience_SellerVerificationSubmittedSplit(t *testing.T) {
	sellerID := uuid.New()
	admin1 := uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"seller.verification.review": {admin1},
	}})

	handleAudienceEvent(t, h, "seller.verification.submitted", SellerVerificationPayload{
		SellerID: sellerID.String(), Status: "pending",
	})

	if len(cap.inserts) != 2 {
		t.Fatalf("inserts = %d, want 2 (seller + admin)", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, sellerID, notificationentity.AudiencePersonal, "verification seller copy")
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminWork, "verification admin copy")
}

// --- RESOLUTION: buyer/seller personal, admin fanout admin_work -------------

func resolutionCaseIDs() (orderID, caseID, buyerID, sellerID uuid.UUID) {
	return uuid.New(), uuid.New(), uuid.New(), uuid.New()
}

func TestAudience_ResolutionSellerRejectedSplit(t *testing.T) {
	orderID, caseID, buyerID, sellerID := resolutionCaseIDs()
	admin1 := uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		resolutionAdminCapability: {admin1},
	}})

	handleAudienceEvent(t, h, "resolution.seller_responded", ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: buyerID.String(), SellerID: sellerID.String(),
		Decision: "rejected", Status: "admin_review",
	})

	if len(cap.inserts) != 2 {
		t.Fatalf("inserts = %d, want 2 (buyer + admin)", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, buyerID, notificationentity.AudiencePersonal, "seller_rejected buyer copy")
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminWork, "seller_rejected admin copy")
}

func TestAudience_ResolutionAdminReviewSplit(t *testing.T) {
	orderID, caseID, buyerID, sellerID := resolutionCaseIDs()
	admin1 := uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		resolutionAdminCapability: {admin1},
	}})

	handleAudienceEvent(t, h, "resolution.admin_review", ResolutionPayload{
		CaseID: caseID.String(), OrderID: orderID.String(),
		BuyerID: buyerID.String(), SellerID: sellerID.String(),
		Status: "admin_review", Reason: "timeout",
	})

	if len(cap.inserts) != 2 {
		t.Fatalf("inserts = %d, want 2 (buyer + admin)", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, buyerID, notificationentity.AudiencePersonal, "admin_review buyer copy")
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminWork, "admin_review admin copy")
}

// --- MONEY: refund_failed is admin_alert ------------------------------------

func TestAudience_MoneyRefundFailedIsAdminAlert(t *testing.T) {
	admin1 := uuid.New()
	cap := &audienceCapture{}
	h := buildAudienceHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"governance.alert.read": {admin1},
	}})

	handleAudienceEvent(t, h, "money.refund_failed", map[string]any{
		"refund_id": uuid.New().String(),
		"order_id":  uuid.New().String(),
		"amount":    100000,
		"error":     "gateway timeout",
	})

	if len(cap.inserts) != 1 {
		t.Fatalf("inserts = %d, want 1", len(cap.inserts))
	}
	byRecipient := audienceByRecipient(cap.inserts)
	requireAudience(t, byRecipient, admin1, notificationentity.AudienceAdminAlert, "refund_failed admin copy")
}
