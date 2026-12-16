package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap/zaptest"

	"github.com/hishumi/backend/internal/identity/auth"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepository "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/hishumi/backend/internal/interaction/notification/policy"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	dbpkg "github.com/hishumi/backend/pkg/db"
)

// resolutionInsertRecord is one row the canonical repository attempted to
// insert. Dedup semantics are simulated by resolutionRecordingDB.
type resolutionInsertRecord struct {
	Recipient uuid.UUID
	ActorKind notificationentity.ActorKind
	ActorID   uuid.UUID
	Type      string
	EntityID  uuid.UUID
	Data      map[string]interface{}
}

type resolutionRecordingDB struct {
	inserts []resolutionInsertRecord
	seen    map[string]bool
}

func newResolutionRecordingDB() *resolutionRecordingDB {
	return &resolutionRecordingDB{seen: make(map[string]bool)}
}

func (r *resolutionRecordingDB) WithTx(ctx context.Context, fn func(tx dbpkg.Tx) error) error {
	tx := &mockTxForNotification{
		QueryRowFunc: func(_ context.Context, sql string, args ...any) pgx.Row {
			if !strings.Contains(sql, "INSERT INTO notifications") {
				return &mockRowForNotification{scanValue: uuid.New()}
			}
			view := insertArg(args)
			key := fmt.Sprintf("%s|%s|%s|%s|%s",
				view.Recipient, view.ActorKind, view.ActorIDValue(), view.TypeString(), view.EntityID)
			if r.seen[key] {
				return &mockRowForNotification{err: pgx.ErrNoRows}
			}
			r.seen[key] = true
			r.inserts = append(r.inserts, resolutionInsertRecord{
				Recipient: view.Recipient,
				ActorKind: view.ActorKind,
				ActorID:   view.ActorIDValue(),
				Type:      view.TypeString(),
				EntityID:  view.EntityID,
				Data:      view.Data,
			})
			return &mockRowForNotification{scanValue: view.ID}
		},
	}
	return fn(tx)
}

func (r *resolutionRecordingDB) byRecipient(id uuid.UUID) []resolutionInsertRecord {
	var out []resolutionInsertRecord
	for _, rec := range r.inserts {
		if rec.Recipient == id {
			out = append(out, rec)
		}
	}
	return out
}

func (r *resolutionRecordingDB) recipients() map[uuid.UUID]bool {
	out := make(map[uuid.UUID]bool, len(r.inserts))
	for _, rec := range r.inserts {
		out[rec.Recipient] = true
	}
	return out
}

func newResolutionHandler(t *testing.T, db *resolutionRecordingDB, adminIDs ...uuid.UUID) *NotificationEventHandler {
	t.Helper()
	h := NewNotificationEventHandler(
		db,
		&mockBlockCheckerForNotification{},
		notificationrepository.NewNotificationRepository(),
		nil,
		&mockAccountStatusCheckerForNotification{},
		zaptest.NewLogger(t),
	)
	if len(adminIDs) > 0 {
		h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{
			resolutionAdminCapability: adminIDs,
		}})
	}
	return h
}

func resolutionPayloadBytes(p ResolutionPayload) []byte {
	b, _ := json.Marshal(p)
	return b
}

func resolutionBasePayload(caseID, orderID, buyerID, sellerID uuid.UUID) ResolutionPayload {
	return ResolutionPayload{
		CaseID:   caseID.String(),
		OrderID:  orderID.String(),
		BuyerID:  buyerID.String(),
		SellerID: sellerID.String(),
		Status:   "awaiting_seller",
	}
}

func handleResolutionEvent(t *testing.T, h *NotificationEventHandler, eventType string, payload ResolutionPayload) {
	t.Helper()
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID:        uuid.New(),
		EventType: eventType,
		Payload:   resolutionPayloadBytes(payload),
	}); err != nil {
		t.Fatalf("Handle(%s) error = %v", eventType, err)
	}
}

// -----------------------------------------------------------------------------
// RECIPIENT MATRIX
// -----------------------------------------------------------------------------

func TestResolutionNotification_Opened_NotifiesSellerOnly(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db)

	handleResolutionEvent(t, h, "resolution.opened", resolutionBasePayload(caseID, orderID, buyerID, sellerID))

	if len(db.inserts) != 1 {
		t.Fatalf("insert count = %d, want 1 (seller only)", len(db.inserts))
	}
	rec := db.inserts[0]
	if rec.Recipient != sellerID {
		t.Errorf("recipient = %s, want seller %s", rec.Recipient, sellerID)
	}
	if rec.Type != string(notificationentity.TypeResolutionOpened) {
		t.Errorf("type = %q, want %q", rec.Type, notificationentity.TypeResolutionOpened)
	}
	if rec.ActorKind != notificationentity.ActorKindUser || rec.ActorID != buyerID {
		t.Errorf("actor = %s/%s, want user buyer %s", rec.ActorKind, rec.ActorID, buyerID)
	}
	if got := rec.Data["orderId"]; got != orderID.String() {
		t.Errorf("data.orderId = %v, want %s", got, orderID.String())
	}
	if got := rec.Data["caseId"]; got != caseID.String() {
		t.Errorf("data.caseId = %v, want %s", got, caseID.String())
	}
	if db.recipients()[buyerID] {
		t.Error("buyer must not be notified when the seller is the recipient")
	}
}

func TestResolutionNotification_SellerAccepted_NotifiesBuyerOnly(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Decision = "accepted"
	p.RefundType = "full_refund"
	p.Status = "resolved_refund"
	p.Amount = 15000
	handleResolutionEvent(t, h, "resolution.seller_responded", p)

	if len(db.inserts) != 1 {
		t.Fatalf("insert count = %d, want 1", len(db.inserts))
	}
	rec := db.inserts[0]
	if rec.Recipient != buyerID {
		t.Errorf("recipient = %s, want buyer %s", rec.Recipient, buyerID)
	}
	if rec.Type != string(notificationentity.TypeResolutionSellerAccepted) {
		t.Errorf("type = %q, want %q", rec.Type, notificationentity.TypeResolutionSellerAccepted)
	}
	if rec.ActorID != sellerID {
		t.Errorf("actor = %s, want seller %s", rec.ActorID, sellerID)
	}
	if db.recipients()[sellerID] {
		t.Error("seller must not be notified of their own acceptance")
	}
}

func TestResolutionNotification_SellerRejected_NotifiesBuyerAndResolutionAdmins(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin1, admin2 := uuid.New(), uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin1, admin2)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Decision = "rejected"
	p.Status = "admin_review"
	info, err := h.handleResolutionSellerResponded(context.Background(), resolutionPayloadBytes(p))
	if err != nil {
		t.Fatalf("handleResolutionSellerResponded error = %v", err)
	}

	if len(db.inserts) != 3 {
		t.Fatalf("insert count = %d, want 3 (buyer + 2 admins)", len(db.inserts))
	}
	recipients := db.recipients()
	for _, want := range []uuid.UUID{buyerID, admin1, admin2} {
		if !recipients[want] {
			t.Errorf("missing recipient %s", want)
		}
	}
	if recipients[sellerID] {
		t.Error("seller must not be notified of their own rejection")
	}
	if got := db.byRecipient(buyerID); len(got) != 1 || got[0].Type != string(notificationentity.TypeResolutionSellerRejected) {
		t.Fatalf("buyer notification = %+v, want one seller_rejected", got)
	}
	if !strings.Contains(info.title, "Ditolak") || !strings.Contains(info.body, "Admin Review") {
		t.Errorf("buyer copy = %q / %q, must explain Admin Review (not approval)", info.title, info.body)
	}
}

func TestResolutionNotification_AdminReview_NotifiesBuyerAndResolutionAdmins(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Status = "admin_review"
	p.Reason = "seller_timeout"
	handleResolutionEvent(t, h, "resolution.admin_review", p)

	if len(db.inserts) != 2 {
		t.Fatalf("insert count = %d, want 2 (buyer + admin)", len(db.inserts))
	}
	recipients := db.recipients()
	if !recipients[buyerID] || !recipients[admin] {
		t.Errorf("recipients = %v, want buyer %s and admin %s", recipients, buyerID, admin)
	}
	if recipients[sellerID] {
		t.Error("timed-out seller must not be notified as a Resolution recipient")
	}
	for _, rec := range db.inserts {
		if rec.Type != string(notificationentity.TypeResolutionAdminReview) {
			t.Errorf("type = %q, want %q", rec.Type, notificationentity.TypeResolutionAdminReview)
		}
		if rec.ActorKind != notificationentity.ActorKindSystem {
			t.Errorf("actor kind = %q, want system for timeout", rec.ActorKind)
		}
	}
}

func TestResolutionNotification_AdminReview_AdminOpenedCaseUsesRealAdminActor(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	actor := uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Status = "admin_review"
	p.Reason = "system"
	p.ActorID = actor.String()
	handleResolutionEvent(t, h, "resolution.admin_review", p)

	for _, rec := range db.inserts {
		if rec.ActorKind != notificationentity.ActorKindUser || rec.ActorID != actor {
			t.Errorf("actor = %s/%s, want the actual admin %s", rec.ActorKind, rec.ActorID, actor)
		}
	}
}

func TestResolutionNotification_AdminReview_SystemCallerUsesSystemActor(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Status = "admin_review"
	p.ActorID = auth.SystemCallerID.String()
	handleResolutionEvent(t, h, "resolution.admin_review", p)

	for _, rec := range db.inserts {
		if rec.ActorKind != notificationentity.ActorKindSystem {
			t.Errorf("actor = %s/%s, want system actor for the system caller sentinel", rec.ActorKind, rec.ActorID)
		}
	}
}

func TestResolutionNotification_AdminDecidedRefund_NotifiesBuyerAndSeller(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	otherAdmin := uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, otherAdmin)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Decision = "full_refund"
	p.DecidedBy = admin.String()
	p.Status = "resolved_refund"
	p.Amount = 20000
	handleResolutionEvent(t, h, "resolution.admin_decided", p)

	if len(db.inserts) != 2 {
		t.Fatalf("insert count = %d, want 2 (buyer + seller)", len(db.inserts))
	}
	recipients := db.recipients()
	if !recipients[buyerID] || !recipients[sellerID] {
		t.Errorf("recipients = %v, want buyer and seller", recipients)
	}
	if recipients[otherAdmin] {
		t.Error("unrelated admin must not receive the refund-decision notification")
	}
	for _, rec := range db.inserts {
		if rec.Type != string(notificationentity.TypeResolutionAdminDecided) {
			t.Errorf("type = %q, want %q", rec.Type, notificationentity.TypeResolutionAdminDecided)
		}
		if rec.ActorKind != notificationentity.ActorKindUser || rec.ActorID != admin {
			t.Errorf("actor = %s/%s, want deciding admin %s", rec.ActorKind, rec.ActorID, admin)
		}
	}
}

func TestResolutionNotification_AdminDecidedRelease_ProducesNoFinalNotification(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, uuid.New())

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Decision = "release"
	p.DecidedBy = uuid.New().String()
	p.Status = "resolved_release"
	handleResolutionEvent(t, h, "resolution.admin_decided", p)

	if len(db.inserts) != 0 {
		t.Fatalf("release decision created %d notifications, want 0 (order.completed owns the final message)", len(db.inserts))
	}
}

func TestResolutionNotification_Settled_NotifiesBuyerOnly(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Outcome = "refund"
	p.Status = "resolved_refund"
	p.SettlementStatus = "succeeded"
	p.RefundID = uuid.New().String()
	handleResolutionEvent(t, h, "resolution.settled", p)

	if len(db.inserts) != 1 {
		t.Fatalf("insert count = %d, want 1 (buyer only)", len(db.inserts))
	}
	rec := db.inserts[0]
	if rec.Recipient != buyerID {
		t.Errorf("recipient = %s, want buyer %s", rec.Recipient, buyerID)
	}
	if rec.Type != string(notificationentity.TypeResolutionSettled) {
		t.Errorf("type = %q, want %q", rec.Type, notificationentity.TypeResolutionSettled)
	}
	if rec.ActorKind != notificationentity.ActorKindSystem {
		t.Errorf("actor kind = %q, want system", rec.ActorKind)
	}
	if db.recipients()[sellerID] {
		t.Error("seller must not receive the buyer refund-settled notification")
	}
	if db.recipients()[admin] {
		t.Error("admin must not receive the buyer refund-settled notification")
	}
}

func TestResolutionNotification_SettledRelease_ProducesNoDuplicate(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, uuid.New())

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Outcome = "release"
	p.Status = "resolved_release"
	handleResolutionEvent(t, h, "resolution.settled", p)

	if len(db.inserts) != 0 {
		t.Fatalf("release settled created %d notifications, want 0", len(db.inserts))
	}
}

func TestResolutionNotification_SettlementPending_NotifiesResolutionAdminsOnly(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	attemptID := uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Outcome = "pending"
	p.AttemptID = attemptID.String()
	p.SettlementStatus = "pending"
	handleResolutionEvent(t, h, "resolution.settlement_pending", p)

	if len(db.inserts) != 1 {
		t.Fatalf("insert count = %d, want 1 (admin only)", len(db.inserts))
	}
	rec := db.inserts[0]
	if rec.Recipient != admin {
		t.Errorf("recipient = %s, want admin %s", rec.Recipient, admin)
	}
	if rec.Type != string(notificationentity.TypeResolutionSettlementPending) {
		t.Errorf("type = %q, want %q", rec.Type, notificationentity.TypeResolutionSettlementPending)
	}
	if rec.EntityID != attemptID {
		t.Errorf("entity = %s, want attempt %s", rec.EntityID, attemptID)
	}
	if db.recipients()[buyerID] || db.recipients()[sellerID] {
		t.Error("pending settlement must not notify buyer or seller")
	}
}

func TestResolutionNotification_SettlementFailed_NotifiesResolutionAdminsOnly(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	attemptID := uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	p.Outcome = "failed"
	p.AttemptID = attemptID.String()
	p.SettlementStatus = "failed"
	p.Error = "gateway_declined"
	handleResolutionEvent(t, h, "resolution.settlement_failed", p)

	if len(db.inserts) != 1 {
		t.Fatalf("insert count = %d, want 1 (admin only)", len(db.inserts))
	}
	rec := db.inserts[0]
	if rec.Recipient != admin {
		t.Errorf("recipient = %s, want admin %s", rec.Recipient, admin)
	}
	if rec.Type != string(notificationentity.TypeResolutionSettlementFailed) {
		t.Errorf("type = %q, want %q", rec.Type, notificationentity.TypeResolutionSettlementFailed)
	}
	if rec.EntityID != attemptID {
		t.Errorf("entity = %s, want attempt %s", rec.EntityID, attemptID)
	}
	if db.recipients()[buyerID] || db.recipients()[sellerID] {
		t.Error("failed settlement must not notify buyer or seller")
	}
}

// -----------------------------------------------------------------------------
// DEDUP / REPEATED ATTEMPTS
// -----------------------------------------------------------------------------

func TestResolutionNotification_DuplicateDelivery_DoesNotDuplicate(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db)

	p := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	handleResolutionEvent(t, h, "resolution.opened", p)
	handleResolutionEvent(t, h, "resolution.opened", p)

	if len(db.inserts) != 1 {
		t.Fatalf("insert count = %d, want 1 after duplicate delivery", len(db.inserts))
	}
}

func TestResolutionNotification_RepeatedSettlementAttempts_KeepDistinctFailures(t *testing.T) {
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := uuid.New()
	firstAttempt, secondAttempt := uuid.New(), uuid.New()
	db := newResolutionRecordingDB()
	h := newResolutionHandler(t, db, admin)

	base := resolutionBasePayload(caseID, orderID, buyerID, sellerID)
	first := base
	first.Outcome = "failed"
	first.SettlementStatus = "failed"
	first.AttemptID = firstAttempt.String()
	second := base
	second.Outcome = "failed"
	second.SettlementStatus = "failed"
	second.AttemptID = secondAttempt.String()

	handleResolutionEvent(t, h, "resolution.settlement_failed", first)
	handleResolutionEvent(t, h, "resolution.settlement_failed", first) // replay same attempt
	handleResolutionEvent(t, h, "resolution.settlement_failed", second)

	if len(db.inserts) != 2 {
		t.Fatalf("insert count = %d, want 2 distinct settlement failures", len(db.inserts))
	}
	seen := map[uuid.UUID]bool{}
	for _, rec := range db.inserts {
		seen[rec.EntityID] = true
	}
	if !seen[firstAttempt] || !seen[secondAttempt] {
		t.Errorf("entities = %v, want both attempt ids", seen)
	}
}

// -----------------------------------------------------------------------------
// CONTENT / POLICY CONTRACT
// -----------------------------------------------------------------------------

func TestResolutionNotification_ContentAndPolicy(t *testing.T) {
	// B1: copy is owned by the canonical entity content authority.
	types := []notificationentity.NotificationType{
		notificationentity.TypeResolutionOpened,
		notificationentity.TypeResolutionSellerAccepted,
		notificationentity.TypeResolutionSellerRejected,
		notificationentity.TypeResolutionAdminReview,
		notificationentity.TypeResolutionAdminDecided,
		notificationentity.TypeResolutionSettled,
		notificationentity.TypeResolutionSettlementPending,
		notificationentity.TypeResolutionSettlementFailed,
	}
	for _, notifyType := range types {
		if got := policy.GetCategory(notifyType); got != policy.CommerceCritical {
			t.Errorf("GetCategory(%q) = %q, want %q", notifyType, got, policy.CommerceCritical)
		}
		if !policy.RequiresPushByType(notifyType) {
			t.Errorf("RequiresPushByType(%q) = false, want true", notifyType)
		}
		title, body := notificationentity.NotificationContent(notifyType, nil, notificationentity.AudiencePersonal)
		if title == "Notification" || body == "You have a new notification" {
			t.Errorf("%q uses the generic fallback copy", notifyType)
		}
		if !strings.HasPrefix(string(notifyType), "resolution.") {
			t.Errorf("notification type %q is not in the canonical resolution namespace", notifyType)
		}
	}
}

// -----------------------------------------------------------------------------
// RUNTIME REGISTRATION
// -----------------------------------------------------------------------------

func TestResolutionNotification_RuntimeRegistrationCoversEveryProducedEvent(t *testing.T) {
	w := NewOutboxWorker(nil, zaptest.NewLogger(t), DefaultOutboxWorkerConfig())
	w.SetupNotificationHandlers(nil, nil, nil, nil, nil)

	produced := []string{
		"resolution.opened",
		"resolution.seller_responded",
		"resolution.admin_review",
		"resolution.admin_decided",
		"resolution.settled",
		"resolution.settlement_pending",
		"resolution.settlement_failed",
	}
	for _, eventType := range produced {
		if handler, ok := w.dispatcher.handlers[eventType]; !ok || handler == nil {
			t.Errorf("produced Resolution event %q has no active runtime consumer", eventType)
		}
		if _, allowlisted := AcknowledgedNoHandlerEvents[eventType]; allowlisted {
			t.Errorf("Resolution event %q must not be acknowledged as intentionally handlerless", eventType)
		}
	}
}
