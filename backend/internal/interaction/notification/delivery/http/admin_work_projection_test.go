package http

// Phase 2D.1B unit proof: capability-gated, batch-lookup status projection.
// No database, no HTTP. The fake store counts batch calls to prove the
// per-category (never per-item) query discipline and the restricted path
// performing zero domain lookups.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	notificationEntity "github.com/hishumi/backend/internal/interaction/notification/entity"
	notificationrepoimpl "github.com/hishumi/backend/internal/interaction/notification/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type fakeWorkStore struct {
	calls         map[string]int
	verifications map[uuid.UUID]string
	cases         map[uuid.UUID]string
	appeals       map[uuid.UUID]string
	tickets       map[uuid.UUID]notificationrepoimpl.TicketWorkState
	resolutions   map[uuid.UUID]notificationrepoimpl.ResolutionWorkState
	withdrawals   map[uuid.UUID]string
	errOn         map[string]bool
}

func newFakeWorkStore() *fakeWorkStore {
	return &fakeWorkStore{
		calls:         map[string]int{},
		verifications: map[uuid.UUID]string{},
		cases:         map[uuid.UUID]string{},
		appeals:       map[uuid.UUID]string{},
		tickets:       map[uuid.UUID]notificationrepoimpl.TicketWorkState{},
		resolutions:   map[uuid.UUID]notificationrepoimpl.ResolutionWorkState{},
		withdrawals:   map[uuid.UUID]string{},
		errOn:         map[string]bool{},
	}
}

func (f *fakeWorkStore) BatchVerificationStatus(_ context.Context, _ db.Tx, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	f.calls["verification"]++
	if f.errOn["verification"] {
		return nil, errFakeStore
	}
	return f.verifications, nil
}

func (f *fakeWorkStore) BatchModerationCaseStatus(_ context.Context, _ db.Tx, _ []uuid.UUID) (map[uuid.UUID]string, error) {
	f.calls["moderation"]++
	if f.errOn["moderation"] {
		return nil, errFakeStore
	}
	return f.cases, nil
}

func (f *fakeWorkStore) BatchAppealStatus(_ context.Context, _ db.Tx, _ []uuid.UUID) (map[uuid.UUID]string, error) {
	f.calls["appeal"]++
	if f.errOn["appeal"] {
		return nil, errFakeStore
	}
	return f.appeals, nil
}

func (f *fakeWorkStore) BatchSupportTicketState(_ context.Context, _ db.Tx, _ []uuid.UUID) (map[uuid.UUID]notificationrepoimpl.TicketWorkState, error) {
	f.calls["support"]++
	if f.errOn["support"] {
		return nil, errFakeStore
	}
	return f.tickets, nil
}

func (f *fakeWorkStore) BatchResolutionCaseState(_ context.Context, _ db.Tx, _ []uuid.UUID) (map[uuid.UUID]notificationrepoimpl.ResolutionWorkState, error) {
	f.calls["resolution"]++
	if f.errOn["resolution"] {
		return nil, errFakeStore
	}
	return f.resolutions, nil
}

func (f *fakeWorkStore) BatchWithdrawalStatus(_ context.Context, _ db.Tx, _ []uuid.UUID) (map[uuid.UUID]string, error) {
	f.calls["withdrawal"]++
	if f.errOn["withdrawal"] {
		return nil, errFakeStore
	}
	return f.withdrawals, nil
}

type fakeStoreError string

func (e fakeStoreError) Error() string { return string(e) }

const errFakeStore = fakeStoreError("fake store failure")

func testHandlerWithStore(store workStatusBatchStore) *NotificationHandler {
	return &NotificationHandler{repo: nil, db: nil, log: zap.NewNop(), workStore: store}
}

func workNotif(t *testing.T, notifyType string, data map[string]interface{}, entityID uuid.UUID) *notificationEntity.Notification {
	t.Helper()
	if data == nil {
		data = map[string]interface{}{}
	}
	return &notificationEntity.Notification{
		ID:          uuid.New(),
		RecipientID: uuid.New(),
		Actor:       notificationEntity.SystemActor(),
		Audience:    notificationEntity.AudienceAdminWork,
		Type:        notificationEntity.NotificationType(notifyType),
		EntityID:    entityID,
		Data:        data,
	}
}

func fullCaps() workDomainCapabilities {
	return workDomainCapabilities{
		verification: true, moderation: true, appeal: true,
		support: true, resolution: true, withdrawal: true,
	}
}

func noCaps() workDomainCapabilities { return workDomainCapabilities{} }

func TestProjection_AllSixDomainsAvailable(t *testing.T) {
	adminID := uuid.New()
	kycUser := uuid.New()
	caseID := uuid.New()
	appealID := uuid.New()
	ticketMe := uuid.New()
	ticketOther := uuid.New()
	otherAdmin := uuid.New()
	resolutionID := uuid.New()
	withdrawalSettled := uuid.New()
	withdrawalCompleted := uuid.New()

	store := newFakeWorkStore()
	store.verifications[kycUser] = "pending_review"
	store.cases[caseID] = "open"
	store.appeals[appealID] = "approved"
	store.tickets[ticketMe] = notificationrepoimpl.TicketWorkState{Status: "in_progress", AssignedAdminID: &adminID}
	store.tickets[ticketOther] = notificationrepoimpl.TicketWorkState{Status: "open", AssignedAdminID: &otherAdmin}
	store.resolutions[resolutionID] = notificationrepoimpl.ResolutionWorkState{
		Status: "resolved_product_refund", SettlementStatus: "pending", Closed: false,
	}
	store.withdrawals[withdrawalSettled] = "SETTLED"
	store.withdrawals[withdrawalCompleted] = "COMPLETED"

	h := testHandlerWithStore(store)
	notifications := []*notificationEntity.Notification{
		workNotif(t, "seller.verification.submitted", map[string]interface{}{"sellerId": kycUser.String()}, kycUser),
		workNotif(t, "moderation.report.submitted", map[string]interface{}{"caseId": caseID.String()}, uuid.New()),
		workNotif(t, "moderation.appeal.submitted", map[string]interface{}{"appealId": appealID.String()}, appealID),
		workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": ticketMe.String()}, ticketMe),
		workNotif(t, "support.ticket.user_responded", map[string]interface{}{"ticketId": ticketOther.String()}, ticketOther),
		// Settlement row: entity_id is a per-attempt UUID, data.caseId is canonical.
		workNotif(t, "resolution.settlement_failed", map[string]interface{}{"caseId": resolutionID.String()}, uuid.New()),
		workNotif(t, "withdrawal.requested", map[string]interface{}{"withdrawalId": withdrawalSettled.String()}, withdrawalSettled),
		workNotif(t, "withdrawal.requested", map[string]interface{}{"withdrawalId": withdrawalCompleted.String()}, withdrawalCompleted),
	}

	got := h.projectWorkStatuses(context.Background(), nil, adminID, fullCaps(), notifications)
	require.Len(t, got, len(notifications))

	kyc := got[notifications[0].ID]
	require.Equal(t, WorkStatusAvailable, kyc.State)
	require.Equal(t, "verification", kyc.Domain)
	require.Equal(t, "pending_review", kyc.Status)
	require.NotNil(t, kyc.Terminal)
	require.False(t, *kyc.Terminal)

	mod := got[notifications[1].ID]
	require.Equal(t, WorkStatusAvailable, mod.State)
	require.Equal(t, "open", mod.Status)
	require.True(t, *mod.Terminal == false)

	app := got[notifications[2].ID]
	require.Equal(t, WorkStatusAvailable, app.State)
	require.Equal(t, "approved", app.Status)
	require.True(t, *app.Terminal)

	supMe := got[notifications[3].ID]
	require.Equal(t, WorkStatusAvailable, supMe.State)
	require.Equal(t, "in_progress", supMe.Status)
	require.Equal(t, AssignmentAssignedToMe, supMe.Assignment)

	supOther := got[notifications[4].ID]
	require.Equal(t, AssignmentAssignedToOther, supOther.Assignment)

	res := got[notifications[5].ID]
	require.Equal(t, WorkStatusAvailable, res.State)
	require.Equal(t, "resolution", res.Domain)
	require.Equal(t, "resolved_product_refund", res.CaseStatus)
	require.Equal(t, "pending", res.SettlementStatus)
	require.NotNil(t, res.Closed)
	require.False(t, *res.Closed)
	require.NotNil(t, res.Terminal)
	require.False(t, *res.Terminal)
	require.Empty(t, res.Status, "resolution must not collapse to a single status")

	settled := got[notifications[6].ID]
	require.Equal(t, "SETTLED", settled.Status)
	require.True(t, *settled.Terminal)
	completed := got[notifications[7].ID]
	require.Equal(t, "COMPLETED", completed.Status, "SETTLED and COMPLETED stay distinct")
	require.True(t, *completed.Terminal)
}

func TestProjection_RestrictedPerformsZeroLookups(t *testing.T) {
	adminID := uuid.New()
	store := newFakeWorkStore()
	h := testHandlerWithStore(store)
	notifications := []*notificationEntity.Notification{
		workNotif(t, "seller.verification.submitted", map[string]interface{}{"sellerId": uuid.New().String()}, uuid.New()),
		workNotif(t, "moderation.report.submitted", map[string]interface{}{"caseId": uuid.New().String()}, uuid.New()),
		workNotif(t, "moderation.appeal.submitted", map[string]interface{}{"appealId": uuid.New().String()}, uuid.New()),
		workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": uuid.New().String()}, uuid.New()),
		workNotif(t, "resolution.admin_review", map[string]interface{}{"caseId": uuid.New().String()}, uuid.New()),
		workNotif(t, "withdrawal.requested", map[string]interface{}{"withdrawalId": uuid.New().String()}, uuid.New()),
	}

	got := h.projectWorkStatuses(context.Background(), nil, adminID, noCaps(), notifications)
	require.Len(t, got, len(notifications))
	for _, n := range notifications {
		require.Equal(t, WorkStatusRestricted, got[n.ID].State, "type %s", n.Type)
		require.NotEmpty(t, got[n.ID].Domain)
		require.Empty(t, got[n.ID].Status)
		require.Nil(t, got[n.ID].Terminal)
	}
	require.Empty(t, store.calls, "restricted projection must not run any domain lookup")
}

func TestProjection_RevokedCapabilityRestrictsWithoutLookup(t *testing.T) {
	adminID := uuid.New()
	ticketID := uuid.New()
	store := newFakeWorkStore()
	store.tickets[ticketID] = notificationrepoimpl.TicketWorkState{Status: "open"}
	h := testHandlerWithStore(store)
	notifications := []*notificationEntity.Notification{
		workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": ticketID.String()}, ticketID),
	}
	caps := fullCaps()
	caps.support = false // revoked

	got := h.projectWorkStatuses(context.Background(), nil, adminID, caps, notifications)
	require.Equal(t, WorkStatusRestricted, got[notifications[0].ID].State)
	require.Empty(t, store.calls)
}

func TestProjection_ReadWithoutActionSeesStatus(t *testing.T) {
	// Capabilities encode read only; action capabilities are never
	// consulted. An admin holding read but no action capability still
	// receives available projections.
	adminID := uuid.New()
	ticketID := uuid.New()
	store := newFakeWorkStore()
	store.tickets[ticketID] = notificationrepoimpl.TicketWorkState{Status: "resolved"}
	h := testHandlerWithStore(store)
	notifications := []*notificationEntity.Notification{
		workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": ticketID.String()}, ticketID),
	}
	caps := noCaps()
	caps.support = true

	got := h.projectWorkStatuses(context.Background(), nil, adminID, caps, notifications)
	p := got[notifications[0].ID]
	require.Equal(t, WorkStatusAvailable, p.State)
	require.Equal(t, "resolved", p.Status)
	require.NotNil(t, p.Terminal)
	require.False(t, *p.Terminal, "resolved is reopenable, only closed is terminal")
}

func TestProjection_MissingUnavailableAndUnknownType(t *testing.T) {
	adminID := uuid.New()
	store := newFakeWorkStore()
	store.cases[uuid.New()] = "open"
	store.withdrawals[uuid.New()] = "SOME_FUTURE_STATUS"
	h := testHandlerWithStore(store)

	missingCase := workNotif(t, "moderation.report.submitted", map[string]interface{}{"caseId": uuid.New().String()}, uuid.New())
	badKey := workNotif(t, "withdrawal.requested", map[string]interface{}{"withdrawalId": "not-a-uuid"}, uuid.Nil)
	unknownStatusWithdrawal := uuid.New()
	store.withdrawals[unknownStatusWithdrawal] = "SOME_FUTURE_STATUS"
	unknownStatus := workNotif(t, "withdrawal.requested", map[string]interface{}{"withdrawalId": unknownStatusWithdrawal.String()}, unknownStatusWithdrawal)
	unknownType := workNotif(t, "some.future.admin_work", map[string]interface{}{}, uuid.New())
	// Resolution with unparseable caseId: attempt entity must not be used.
	attemptRow := workNotif(t, "resolution.settlement_pending", map[string]interface{}{"caseId": "broken"}, uuid.New())

	notifications := []*notificationEntity.Notification{missingCase, badKey, unknownStatus, unknownType, attemptRow}
	got := h.projectWorkStatuses(context.Background(), nil, adminID, fullCaps(), notifications)

	require.Equal(t, WorkStatusMissing, got[missingCase.ID].State)
	require.Equal(t, WorkStatusUnavailable, got[badKey.ID].State)
	require.Equal(t, WorkStatusUnavailable, got[unknownStatus.ID].State)
	require.Nil(t, got[unknownStatus.ID].Terminal, "unknown status is never assumed terminal")
	require.Equal(t, WorkStatusUnavailable, got[unknownType.ID].State)
	require.Equal(t, WorkStatusUnavailable, got[attemptRow.ID].State)
}

func TestProjection_SupportAssignmentNeverLeaksUUID(t *testing.T) {
	adminID := uuid.New()
	otherAdmin := uuid.New()
	unassignedTicket := uuid.New()
	otherTicket := uuid.New()
	store := newFakeWorkStore()
	store.tickets[unassignedTicket] = notificationrepoimpl.TicketWorkState{Status: "open", AssignedAdminID: nil}
	store.tickets[otherTicket] = notificationrepoimpl.TicketWorkState{Status: "open", AssignedAdminID: &otherAdmin}
	h := testHandlerWithStore(store)
	notifications := []*notificationEntity.Notification{
		workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": unassignedTicket.String()}, unassignedTicket),
		workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": otherTicket.String()}, otherTicket),
	}

	got := h.projectWorkStatuses(context.Background(), nil, adminID, fullCaps(), notifications)
	require.Equal(t, AssignmentUnassigned, got[notifications[0].ID].Assignment)
	require.Equal(t, AssignmentAssignedToOther, got[notifications[1].ID].Assignment)
	for _, n := range notifications {
		raw, err := json.Marshal(got[n.ID])
		require.NoError(t, err)
		require.NotContains(t, string(raw), otherAdmin.String(), "assignee UUID must never appear in projection JSON")
		require.NotContains(t, string(raw), "assigned_admin_id")
	}
}

func TestProjection_BatchDisciplineAndDedup(t *testing.T) {
	adminID := uuid.New()
	sharedCase := uuid.New()
	sharedTicket := uuid.New()
	store := newFakeWorkStore()
	store.cases[sharedCase] = "resolved"
	store.tickets[sharedTicket] = notificationrepoimpl.TicketWorkState{Status: "closed"}
	h := testHandlerWithStore(store)

	var notifications []*notificationEntity.Notification
	for i := 0; i < 20; i++ {
		notifications = append(notifications,
			workNotif(t, "moderation.report.submitted", map[string]interface{}{"caseId": sharedCase.String()}, uuid.New()))
	}
	for i := 0; i < 20; i++ {
		notifications = append(notifications,
			workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": sharedTicket.String()}, sharedTicket))
	}

	caps := noCaps()
	caps.moderation = true
	caps.support = true
	got := h.projectWorkStatuses(context.Background(), nil, adminID, caps, notifications)
	require.Len(t, got, 40)
	require.Len(t, store.calls, 2, "exactly one batch query per present category, got %v", store.calls)
	require.Equal(t, 1, store.calls["moderation"])
	require.Equal(t, 1, store.calls["support"])
	for _, n := range notifications {
		require.Equal(t, WorkStatusAvailable, got[n.ID].State)
	}
}

func TestProjection_StoreFailureDegradesToUnavailable(t *testing.T) {
	adminID := uuid.New()
	caseID := uuid.New()
	ticketID := uuid.New()
	store := newFakeWorkStore()
	store.errOn["moderation"] = true
	store.tickets[ticketID] = notificationrepoimpl.TicketWorkState{Status: "open"}
	h := testHandlerWithStore(store)
	notifications := []*notificationEntity.Notification{
		workNotif(t, "moderation.report.submitted", map[string]interface{}{"caseId": caseID.String()}, uuid.New()),
		workNotif(t, "support.ticket.created", map[string]interface{}{"ticketId": ticketID.String()}, ticketID),
	}

	got := h.projectWorkStatuses(context.Background(), nil, adminID, fullCaps(), notifications)
	require.Equal(t, WorkStatusUnavailable, got[notifications[0].ID].State)
	require.Equal(t, WorkStatusAvailable, got[notifications[1].ID].State)
}

func TestProjection_EmptyPageNoQueries(t *testing.T) {
	store := newFakeWorkStore()
	h := testHandlerWithStore(store)
	got := h.projectWorkStatuses(context.Background(), nil, uuid.New(), fullCaps(), nil)
	require.Empty(t, got)
	require.Empty(t, store.calls)
}

func TestProjection_KYCShowsCurrentStatusNotHistorical(t *testing.T) {
	// The row carries no historical status; projection always reads the
	// live verification row (e.g. approved long after a stale
	// pending_review-era notification was created).
	adminID := uuid.New()
	userID := uuid.New()
	store := newFakeWorkStore()
	store.verifications[userID] = "approved"
	h := testHandlerWithStore(store)
	n := workNotif(t, "seller.verification.submitted",
		map[string]interface{}{"sellerId": userID.String(), "status": "pending_review"}, userID)

	got := h.projectWorkStatuses(context.Background(), nil, adminID, fullCaps(), []*notificationEntity.Notification{n})
	p := got[n.ID]
	require.Equal(t, WorkStatusAvailable, p.State)
	require.Equal(t, "approved", p.Status, "payload snapshot must not override the canonical row")
}

func TestProjection_ModerationIgnoresReportEntityID(t *testing.T) {
	// entity_id carries the report ID; only data.caseId identifies the case.
	adminID := uuid.New()
	caseID := uuid.New()
	reportID := uuid.New()
	store := newFakeWorkStore()
	store.cases[caseID] = "resolved"
	h := testHandlerWithStore(store)
	n := workNotif(t, "moderation.report.submitted",
		map[string]interface{}{"reportId": reportID.String(), "caseId": caseID.String()}, reportID)

	got := h.projectWorkStatuses(context.Background(), nil, adminID, fullCaps(), []*notificationEntity.Notification{n})
	p := got[n.ID]
	require.Equal(t, WorkStatusAvailable, p.State)
	require.Equal(t, "resolved", p.Status)
	require.True(t, *p.Terminal)
}

func TestProjection_ResolutionTerminalOnlyWhenClosed(t *testing.T) {
	adminID := uuid.New()
	openCase := uuid.New()
	closedCase := uuid.New()
	store := newFakeWorkStore()
	store.resolutions[openCase] = notificationrepoimpl.ResolutionWorkState{
		Status: "resolved_refund", SettlementStatus: "failed", Closed: false,
	}
	store.resolutions[closedCase] = notificationrepoimpl.ResolutionWorkState{
		Status: "resolved_refund", SettlementStatus: "succeeded", Closed: true,
	}
	h := testHandlerWithStore(store)
	notifications := []*notificationEntity.Notification{
		workNotif(t, "resolution.settlement_failed", map[string]interface{}{"caseId": openCase.String()}, uuid.New()),
		workNotif(t, "resolution.admin_review", map[string]interface{}{"caseId": closedCase.String()}, closedCase),
	}
	got := h.projectWorkStatuses(context.Background(), nil, adminID, fullCaps(), notifications)
	open := got[notifications[0].ID]
	require.Equal(t, WorkStatusAvailable, open.State)
	require.False(t, *open.Terminal, "failed settlement stays retryable; case open")
	require.False(t, *open.Closed)
	closed := got[notifications[1].ID]
	require.True(t, *closed.Terminal)
	require.True(t, *closed.Closed)
}
