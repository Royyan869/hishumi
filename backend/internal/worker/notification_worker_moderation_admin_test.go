package worker

// Phase 2B recipient-authority tests: moderation report/appeal admin fanout
// uses a read+action capability INTERSECTION, and support/withdrawal fanout
// no longer nudges admins who cannot open the work item.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformevent "github.com/hishumi/backend/internal/platform/event"
	dbpkg "github.com/hishumi/backend/pkg/db"

	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
)

// capturedFanout records notification INSERT recipients + data per Handle call.
type capturedFanout struct {
	recipients []uuid.UUID
	datas      []map[string]interface{}
	types      []string
	actors     []string // actor kind strings
	txCalls    int
}

func (c *capturedFanout) withTx() func(context.Context, func(dbpkg.Tx) error) error {
	return func(_ context.Context, fn func(dbpkg.Tx) error) error {
		c.txCalls++
		tx := &mockTxForNotification{
			QueryRowFunc: func(_ context.Context, _ string, args ...any) pgx.Row {
				if len(args) >= 10 {
					v := insertArg(args)
					c.recipients = append(c.recipients, v.Recipient)
					c.datas = append(c.datas, v.Data)
					c.types = append(c.types, v.TypeString())
					c.actors = append(c.actors, string(v.ActorKind))
				}
				return &mockRowForNotification{scanValue: uuid.New()}
			},
		}
		return fn(tx)
	}
}

func reportSubmittedEvent(reportID, caseID uuid.UUID) platformevent.OutboxEvent {
	payload, _ := json.Marshal(ReportSubmittedPayload{
		ReportID:    reportID.String(),
		CaseID:      caseID.String(),
		SubjectType: "post",
		ReasonCode:  "spam",
		CreatedAt:   "2026-12-12T00:00:00Z",
	})
	return platformevent.OutboxEvent{ID: uuid.New(), EventType: "moderation.report.submitted", Payload: payload}
}

func appealSubmittedEvent(appealID, decisionID uuid.UUID) platformevent.OutboxEvent {
	payload, _ := json.Marshal(AppealSubmittedPayload{
		AppealID:   appealID.String(),
		DecisionID: decisionID.String(),
		CreatedAt:  "2026-12-12T00:00:00Z",
	})
	return platformevent.OutboxEvent{ID: uuid.New(), EventType: "moderation.appeal.submitted", Payload: payload}
}

func buildFanoutHandler(t *testing.T, cap *capturedFanout, lister *mockCapabilityLister) *NotificationEventHandler {
	t.Helper()
	mockDB := &mockDBForNotification{WithTxFunc: cap.withTx()}
	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	if lister != nil {
		h.SetCapabilityLister(lister)
	}
	return h
}

func keysOf(m map[string]interface{}) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func wantKeys(t *testing.T, data map[string]interface{}, want ...string) {
	t.Helper()
	got := keysOf(data)
	if len(got) != len(want) {
		t.Fatalf("data keys = %v, want exactly %v", got, want)
	}
	for _, k := range want {
		if !got[k] {
			t.Fatalf("data keys = %v, missing %q", got, k)
		}
	}
}

// --- REPORT: both capabilities → notified -----------------------------------

func TestReportSubmitted_BothCaps_Notified(t *testing.T) {
	admin1, admin2 := uuid.New(), uuid.New()
	reportID, caseID := uuid.New(), uuid.New()
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.case.read":    {admin1, admin2},
		"moderation.case.resolve": {admin2, admin1},
	}})

	if err := h.Handle(context.Background(), reportSubmittedEvent(reportID, caseID)); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 2 {
		t.Fatalf("recipients = %d, want 2 (intersection, each once)", len(cap.recipients))
	}
	seen := map[uuid.UUID]int{}
	for _, r := range cap.recipients {
		seen[r]++
	}
	if seen[admin1] != 1 || seen[admin2] != 1 {
		t.Fatalf("recipients = %v, want each of {%s %s} exactly once", cap.recipients, admin1, admin2)
	}
	for _, typ := range cap.types {
		if typ != "moderation.report.submitted" {
			t.Errorf("type = %q, want moderation.report.submitted", typ)
		}
	}
	for _, actor := range cap.actors {
		if actor != "system" {
			t.Errorf("actor kind = %q, want system (reporter identity stays out of payload)", actor)
		}
	}
	if len(cap.datas) != 2 {
		t.Fatalf("data captures = %d, want 2", len(cap.datas))
	}
	d := cap.datas[0]
	wantKeys(t, d, "reportId", "caseId", "subjectType", "reasonCode", "createdAt")
	if d["reportId"] != reportID.String() || d["caseId"] != caseID.String() {
		t.Errorf("deep-link ids = %v/%v, want %s/%s", d["reportId"], d["caseId"], reportID, caseID)
	}
}

// --- REPORT: single-cap holders are NOT notified ----------------------------

func TestReportSubmitted_ReadOnly_NotNotified(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.case.read": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), reportSubmittedEvent(uuid.New(), uuid.New())); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0 (read-only admin must not be nudged)", len(cap.recipients))
	}
	if cap.txCalls != 0 {
		t.Errorf("WithTx calls = %d, want 0", cap.txCalls)
	}
}

func TestReportSubmitted_ResolveOnly_NotNotified(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.case.resolve": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), reportSubmittedEvent(uuid.New(), uuid.New())); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0 (action-only admin must not be nudged)", len(cap.recipients))
	}
}

func TestReportSubmitted_NonAdmin_NotNotified(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{}})
	if err := h.Handle(context.Background(), reportSubmittedEvent(uuid.New(), uuid.New())); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0", len(cap.recipients))
	}
}

// --- REPORT: reliability -----------------------------------------------------

func TestReportSubmitted_NoLister_Errors(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, nil)
	if err := h.Handle(context.Background(), reportSubmittedEvent(uuid.New(), uuid.New())); err == nil {
		t.Fatal("missing lister must error (retry/DLQ), got nil")
	}
}

func TestReportSubmitted_ListerError_Errors(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{err: context.DeadlineExceeded})
	if err := h.Handle(context.Background(), reportSubmittedEvent(uuid.New(), uuid.New())); err == nil {
		t.Fatal("lister error must error (retry), got nil")
	}
	// Lookup failure is never conflated with zero recipients: no insert attempted.
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0 on lookup error", len(cap.recipients))
	}
}

func TestReportSubmitted_InvalidPayload_Errors(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{}})
	ev := platformevent.OutboxEvent{ID: uuid.New(), EventType: "moderation.report.submitted", Payload: []byte("{bad")}
	if err := h.Handle(context.Background(), ev); err == nil {
		t.Fatal("invalid payload must error, got nil")
	}
	ev2 := reportSubmittedEvent(uuid.New(), uuid.New())
	var p ReportSubmittedPayload
	_ = json.Unmarshal(ev2.Payload, &p)
	p.CaseID = "not-a-uuid"
	bad, _ := json.Marshal(p)
	ev2.Payload = bad
	if err := h.Handle(context.Background(), ev2); err == nil {
		t.Fatal("invalid case_id must error, got nil")
	}
}

func TestReportSubmitted_PartialFailure_Errors(t *testing.T) {
	admin1, admin2 := uuid.New(), uuid.New()
	call := 0
	mockDB := &mockDBForNotification{
		WithTxFunc: func(_ context.Context, fn func(dbpkg.Tx) error) error {
			call++
			if call == 2 {
				return fmt.Errorf("db connection lost")
			}
			return fn(&mockTxForNotification{
				QueryRowFunc: func(_ context.Context, _ string, _ ...any) pgx.Row {
					return &mockRowForNotification{scanValue: uuid.New()}
				},
			})
		},
	}
	h := buildSocialGovernanceHandler(t, mockDB, &mockAccountStatusControlled{}, &mockBlockCheckerControlled{}, nil)
	h.SetCapabilityLister(&mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.case.read":    {admin1, admin2},
		"moderation.case.resolve": {admin1, admin2},
	}})
	if err := h.Handle(context.Background(), reportSubmittedEvent(uuid.New(), uuid.New())); err == nil {
		t.Fatal("partial fanout failure must error (retry), got nil")
	}
}

func TestReportSubmitted_ReplayDoesNotError(t *testing.T) {
	admin := uuid.New()
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.case.read":    {admin},
		"moderation.case.resolve": {admin},
	}})
	ev := reportSubmittedEvent(uuid.New(), uuid.New())
	if err := h.Handle(context.Background(), ev); err != nil {
		t.Fatalf("first Handle() error = %v", err)
	}
	if err := h.Handle(context.Background(), ev); err != nil {
		t.Fatalf("replay Handle() error = %v", err)
	}
	if len(cap.recipients) != 2 {
		t.Errorf("insert attempts = %d, want 2 (handler re-attempts; DB dedup key absorbs replay)", len(cap.recipients))
	}
}

func TestReportSubmitted_Copy(t *testing.T) {
	// B1: copy is owned by the canonical entity content authority.
	title, body := notificationentity.NotificationContent("moderation.report.submitted", nil, notificationentity.AudienceAdminWork)
	if title == "" || body == "" || title == "Notification" {
		t.Errorf("report copy missing, got %q/%q", title, body)
	}
	title, body = notificationentity.NotificationContent("moderation.appeal.submitted", nil, notificationentity.AudienceAdminWork)
	if title == "" || body == "" || title == "Notification" {
		t.Errorf("appeal copy missing, got %q/%q", title, body)
	}
}

// --- APPEAL ------------------------------------------------------------------

func TestAppealSubmitted_BothCaps_Notified(t *testing.T) {
	admin1 := uuid.New()
	appealID, decisionID := uuid.New(), uuid.New()
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.appeal.read":   {admin1},
		"moderation.appeal.review": {admin1},
	}})

	if err := h.Handle(context.Background(), appealSubmittedEvent(appealID, decisionID)); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 1 || cap.recipients[0] != admin1 {
		t.Fatalf("recipients = %v, want [%s]", cap.recipients, admin1)
	}
	if cap.types[0] != "moderation.appeal.submitted" {
		t.Errorf("type = %q, want moderation.appeal.submitted", cap.types[0])
	}
	wantKeys(t, cap.datas[0], "appealId", "decisionId", "createdAt")
	if cap.datas[0]["appealId"] != appealID.String() || cap.datas[0]["decisionId"] != decisionID.String() {
		t.Errorf("deep-link ids wrong: %v", cap.datas[0])
	}
}

func TestAppealSubmitted_ReadOnly_NotNotified(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.appeal.read": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), appealSubmittedEvent(uuid.New(), uuid.New())); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0 (read-only admin must not be nudged)", len(cap.recipients))
	}
}

func TestAppealSubmitted_ReviewOnly_NotNotified(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"moderation.appeal.review": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), appealSubmittedEvent(uuid.New(), uuid.New())); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0", len(cap.recipients))
	}
}

func TestAppealSubmitted_NoLister_Errors(t *testing.T) {
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, nil)
	if err := h.Handle(context.Background(), appealSubmittedEvent(uuid.New(), uuid.New())); err == nil {
		t.Fatal("missing lister must error, got nil")
	}
}

// --- SUPPORT intersection correction -----------------------------------------

func TestSupportCreated_ClaimOnly_NotNotified(t *testing.T) {
	userID, ticketID := uuid.New(), uuid.New()
	payload, _ := json.Marshal(SupportTicketPayload{
		TicketID: ticketID.String(), UserID: userID.String(), Category: "general",
	})
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"support.ticket.claim": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "support.ticket.created", Payload: payload,
	}); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0 (claim-only admin cannot open ticket)", len(cap.recipients))
	}
}

func TestSupportCreated_ReadOnly_NotNotified(t *testing.T) {
	userID, ticketID := uuid.New(), uuid.New()
	payload, _ := json.Marshal(SupportTicketPayload{
		TicketID: ticketID.String(), UserID: userID.String(), Category: "general",
	})
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"support.ticket.read": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "support.ticket.created", Payload: payload,
	}); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 0 {
		t.Errorf("recipients = %d, want 0", len(cap.recipients))
	}
}

func TestSupportCreated_ReadPlusClaim_Notified(t *testing.T) {
	userID, ticketID, admin := uuid.New(), uuid.New(), uuid.New()
	payload, _ := json.Marshal(SupportTicketPayload{
		TicketID: ticketID.String(), UserID: userID.String(), Category: "general",
	})
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"support.ticket.read":  {admin},
		"support.ticket.claim": {admin},
	}})
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "support.ticket.created", Payload: payload,
	}); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 1 || cap.recipients[0] != admin {
		t.Fatalf("recipients = %v, want [%s]", cap.recipients, admin)
	}
}

// --- WITHDRAWAL intersection correction --------------------------------------

func TestWithdrawalRequested_ReviewOnly_SellerOnly(t *testing.T) {
	sellerID := uuid.New()
	payload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: uuid.New().String(), SellerID: sellerID.String(), Amount: 1000,
	})
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.review": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "withdrawal.requested", Payload: payload,
	}); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	// Seller primary still delivered; review-only admin skipped.
	if len(cap.recipients) != 1 || cap.recipients[0] != sellerID {
		t.Fatalf("recipients = %v, want seller only [%s]", cap.recipients, sellerID)
	}
	if cap.txCalls != 1 {
		t.Errorf("WithTx calls = %d, want 1 (seller only)", cap.txCalls)
	}
}

func TestWithdrawalRequested_ReadOnly_SellerOnly(t *testing.T) {
	sellerID := uuid.New()
	payload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: uuid.New().String(), SellerID: sellerID.String(), Amount: 1000,
	})
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.read": {uuid.New()},
	}})
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "withdrawal.requested", Payload: payload,
	}); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 1 || cap.recipients[0] != sellerID {
		t.Fatalf("recipients = %v, want seller only [%s]", cap.recipients, sellerID)
	}
}

func TestWithdrawalRequested_ReadPlusReview_SellerAndAdmin(t *testing.T) {
	sellerID, admin := uuid.New(), uuid.New()
	payload, _ := json.Marshal(WithdrawalPayload{
		WithdrawalID: uuid.New().String(), SellerID: sellerID.String(), Amount: 1000,
	})
	cap := &capturedFanout{}
	h := buildFanoutHandler(t, cap, &mockCapabilityLister{users: map[string][]uuid.UUID{
		"finance.withdraw.read":   {admin},
		"finance.withdraw.review": {admin},
	}})
	if err := h.Handle(context.Background(), platformevent.OutboxEvent{
		ID: uuid.New(), EventType: "withdrawal.requested", Payload: payload,
	}); err != nil {
		t.Fatalf("Handle() error = %v", err)
	}
	if len(cap.recipients) != 2 || cap.recipients[0] != sellerID || cap.recipients[1] != admin {
		t.Fatalf("recipients = %v, want [seller %s admin %s]", cap.recipients, sellerID, admin)
	}
}
