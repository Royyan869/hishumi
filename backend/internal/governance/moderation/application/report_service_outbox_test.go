package application

// Phase 2B: Report submission emits moderation.report.submitted atomically
// with the Report insert. The outbox row commits only if the Report commits.

import (
	"context"
	"encoding/json"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/moderation/entity"
	"github.com/hishumi/backend/internal/governance/moderation/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// recordingReportOutbox records InsertEvent calls with the tx identity, so
// tests prove the event is emitted inside the SAME transaction as the insert.
type recordingReportOutbox struct {
	calls []reportOutboxCall
	err   error
}

type reportOutboxCall struct {
	tx        db.Tx
	eventType string
	entityID  uuid.UUID
	payload   []byte
}

func (m *recordingReportOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	eventType := env.EventType
	aggregateID := env.AggregateID
	payload := outboxpkg.PayloadBytes(env)
	if m.err != nil {
		return m.err
	}
	m.calls = append(m.calls, reportOutboxCall{tx: tx, eventType: eventType, entityID: aggregateID, payload: payload})
	return nil
}

// txCapturingReportRepo records the tx used by Create.
type txCapturingReportRepo struct {
	mockReportRepo
	createTx db.Tx
}

func (m *txCapturingReportRepo) Create(ctx context.Context, tx db.Tx, report *entity.Report) error {
	m.createTx = tx
	return m.mockReportRepo.Create(ctx, tx, report)
}

func validReportInput() CreateReportInput {
	return CreateReportInput{
		ReporterID:  uuid.New(),
		SubjectType: entity.ReportTargetPost,
		SubjectID:   uuid.New(),
		ReasonCode:  entity.ReportReasonScamOrFraud,
	}
}

func TestReportService_CreateReport_EmitsSubmittedEvent(t *testing.T) {
	repo := &txCapturingReportRepo{}
	outbox := &recordingReportOutbox{}
	svc := NewReportService(&mockReportTransactor{}, repo, &mockCaseRepo{}, outbox)

	report, err := svc.CreateReport(context.Background(), validReportInput())
	require.NoError(t, err)
	require.Len(t, outbox.calls, 1)

	call := outbox.calls[0]
	require.Equal(t, EventReportSubmitted, call.eventType)
	require.Equal(t, "moderation.report.submitted", call.eventType)
	require.Equal(t, report.ID, call.entityID, "idempotency entity must be the stable report ID")
	require.NotNil(t, call.tx, "event must be emitted inside a transaction")
	require.Equal(t, fmt.Sprintf("%p", repo.createTx), fmt.Sprintf("%p", call.tx),
		"outbox insert must share the Report insert transaction (atomicity)")

	var payload map[string]any
	require.NoError(t, json.Unmarshal(call.payload, &payload))
	for _, k := range []string{"report_id", "case_id", "subject_type", "reason_code", "created_at"} {
		require.Contains(t, payload, k)
	}
	require.Len(t, payload, 5, "payload must be metadata minimum, got %v", payload)
	require.Equal(t, report.ID.String(), payload["report_id"])
	require.Equal(t, report.CaseID.String(), payload["case_id"])
}

func TestReportService_CreateReport_RepoFailure_EmitsNothing(t *testing.T) {
	repo := &mockReportRepo{
		createFn: func(context.Context, db.Tx, *entity.Report) error {
			return &repository.ErrDuplicateReport{}
		},
	}
	outbox := &recordingReportOutbox{}
	svc := NewReportService(&mockReportTransactor{}, repo, &mockCaseRepo{}, outbox)

	_, err := svc.CreateReport(context.Background(), validReportInput())
	require.Error(t, err)
	require.Empty(t, outbox.calls, "failed transaction must produce no event")
}

func TestReportService_CreateReport_OutboxFailure_FailsTransaction(t *testing.T) {
	outbox := &recordingReportOutbox{err: fmt.Errorf("simulated outbox write failure")}
	svc := NewReportService(&mockReportTransactor{}, &mockReportRepo{}, &mockCaseRepo{}, outbox)

	_, err := svc.CreateReport(context.Background(), validReportInput())
	require.Error(t, err, "outbox failure must fail the transaction so Report does not commit alone")
	require.Contains(t, err.Error(), "outbox")
}
