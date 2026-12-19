//go:build integration

package worker

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	alertapp "github.com/hishumi/backend/internal/platform/alert/application"
	alertentity "github.com/hishumi/backend/internal/platform/alert/entity"
	alertrepoimpl "github.com/hishumi/backend/internal/platform/alert/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/outbox"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	dbpkg "github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// T5B — Resolution alerts through the REAL outbox worker and PostgreSQL
// system_alerts table. No mock alert service and no in-memory persistence.

type resolutionAlertIntegration struct {
	tdb    *testdb.TestDB
	appDB  *dbpkg.DB
	worker *OutboxWorker
	outbox *outboxrepo.OutboxRepository
}

func newResolutionAlertIntegration(t *testing.T) *resolutionAlertIntegration {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	appDB := dbpkg.NewFromPool(tdb.Pool())

	alertSvc := alertapp.NewAlertService(
		appDB,
		alertrepoimpl.NewAlertRepository(),
		zap.NewNop(),
	)
	worker := NewOutboxWorker(appDB, zap.NewNop(), DefaultOutboxWorkerConfig())
	worker.SetupResolutionAlertHandler(alertSvc)

	return &resolutionAlertIntegration{
		tdb:    tdb,
		appDB:  appDB,
		worker: worker,
		outbox: outboxrepo.NewOutboxRepository(appDB),
	}
}

func (f *resolutionAlertIntegration) emit(t *testing.T, eventType string, caseID uuid.UUID, p ResolutionPayload, suffix string) {
	t.Helper()
	if p.CaseID == "" {
		p.CaseID = caseID.String()
	}
	payload, err := json.Marshal(p)
	require.NoError(t, err)
	require.NoError(t, f.appDB.WithTx(context.Background(), func(tx dbpkg.Tx) error {
		if suffix == "" {
			return f.outbox.Append(context.Background(), tx, outbox.NewEnvelope(eventType, caseID, payload))
		}
		return f.outbox.Append(context.Background(), tx, outbox.NewEnvelopeWithSuffix(eventType, caseID, payload, suffix))
	}))
}

type resolutionAlertRow struct {
	AlertType  string
	Severity   string
	EntityType string
	EntityID   uuid.UUID
	Message    string
	GroupKey   *string
	Status     string
	Metadata   alertentity.AlertMetadata
}

func (f *resolutionAlertIntegration) alerts(t *testing.T, caseID uuid.UUID) []resolutionAlertRow {
	t.Helper()
	rows, err := f.appDB.Pool().Query(context.Background(), `
		SELECT alert_type, severity, entity_type, entity_id, message,
		       group_key, status, metadata_json
		FROM system_alerts
		WHERE entity_type = 'resolution_case' AND entity_id = $1
		ORDER BY created_at, alert_type
	`, caseID)
	require.NoError(t, err)
	defer rows.Close()

	var out []resolutionAlertRow
	for rows.Next() {
		var row resolutionAlertRow
		var metadata []byte
		require.NoError(t, rows.Scan(
			&row.AlertType, &row.Severity, &row.EntityType, &row.EntityID,
			&row.Message, &row.GroupKey, &row.Status, &metadata,
		))
		row.Metadata = alertentity.FromJSON(metadata)
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestResolutionAlertIntegration_ReviewAlertHasCanonicalContract(t *testing.T) {
	f := newResolutionAlertIntegration(t)
	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	f.emit(t, "resolution.seller_responded", caseID, ResolutionPayload{
		OrderID: orderID.String(), BuyerID: buyerID.String(), SellerID: sellerID.String(),
		Status: "admin_review", Decision: "rejected",
	}, "")

	f.worker.processOutboxBatch()

	alerts := f.alerts(t, caseID)
	require.Len(t, alerts, 1)
	alert := alerts[0]
	assert.Equal(t, string(alertentity.AlertTypeResolutionAdminReview), alert.AlertType)
	assert.Equal(t, string(alertentity.SeverityHigh), alert.Severity)
	assert.Equal(t, "resolution_case", alert.EntityType)
	assert.Equal(t, caseID, alert.EntityID)
	assert.Equal(t, resolutionAlertReviewMessage, alert.Message)
	assert.Equal(t, string(alertentity.StatusOpen), alert.Status)
	require.NotNil(t, alert.GroupKey)
	assert.Equal(t, "resolution_admin_review:"+caseID.String(), *alert.GroupKey)

	assert.Equal(t, caseID.String(), alert.Metadata["case_id"])
	assert.Equal(t, orderID.String(), alert.Metadata["order_id"])
	assert.Equal(t, "resolution.seller_responded", alert.Metadata["event_type"])
	assert.NotEmpty(t, alert.Metadata["event_id"])
	assert.Equal(t, "rejected", alert.Metadata["decision"])
	assert.Equal(t, buyerID.String(), alert.Metadata["buyer_id"])
	assert.Equal(t, sellerID.String(), alert.Metadata["seller_id"])
}

func TestResolutionAlertIntegration_SettlementPendingIsWarning(t *testing.T) {
	f := newResolutionAlertIntegration(t)
	caseID := uuid.New()
	f.emit(t, "resolution.settlement_pending", caseID, ResolutionPayload{
		Status: "resolved_refund", SettlementStatus: "pending", Outcome: "unknown",
		AttemptID: uuid.New().String(),
	}, uuid.New().String())

	f.worker.processOutboxBatch()

	alerts := f.alerts(t, caseID)
	require.Len(t, alerts, 1)
	assert.Equal(t, string(alertentity.AlertTypeResolutionSettlementPending), alerts[0].AlertType)
	assert.Equal(t, string(alertentity.SeverityWarning), alerts[0].Severity)
	assert.Equal(t, resolutionAlertPendingMessage, alerts[0].Message)
	assert.Equal(t, "resolution_settlement_pending:"+caseID.String(), *alerts[0].GroupKey)
}

func TestResolutionAlertIntegration_RepeatedFailuresDedupAndKeepLatestMetadata(t *testing.T) {
	f := newResolutionAlertIntegration(t)
	caseID := uuid.New()
	firstAttempt, secondAttempt := uuid.New(), uuid.New()

	f.emit(t, "resolution.settlement_failed", caseID, ResolutionPayload{
		Status: "resolved_refund", SettlementStatus: "failed", Outcome: "failed",
		AttemptID: firstAttempt.String(), Error: "first failure",
	}, firstAttempt.String())
	f.emit(t, "resolution.settlement_failed", caseID, ResolutionPayload{
		Status: "resolved_refund", SettlementStatus: "failed", Outcome: "failed",
		AttemptID: secondAttempt.String(), Error: "second failure",
	}, secondAttempt.String())

	f.worker.processOutboxBatch()

	alerts := f.alerts(t, caseID)
	require.Len(t, alerts, 1, "same case/class must deduplicate into one active alert")
	alert := alerts[0]
	assert.Equal(t, string(alertentity.AlertTypeResolutionSettlementFailed), alert.AlertType)
	assert.Equal(t, string(alertentity.SeverityCritical), alert.Severity)
	assert.Equal(t, resolutionAlertFailedMessage, alert.Message)
	assert.Equal(t, "resolution_settlement_failed:"+caseID.String(), *alert.GroupKey)
	assert.Equal(t, secondAttempt.String(), alert.Metadata["attempt_id"],
		"dedup must merge the latest attempt metadata")
	assert.Equal(t, "second failure", alert.Metadata["error"])

	var occurrence int
	require.NoError(t, f.appDB.Pool().QueryRow(context.Background(), `
		SELECT (metadata_json->>'occurrence_count')::int
		FROM system_alerts
		WHERE alert_type = 'resolution_settlement_failed' AND entity_id = $1
	`, caseID).Scan(&occurrence))
	assert.Equal(t, 2, occurrence, "repeated attempt must increment occurrence_count")
}

func TestResolutionAlertIntegration_NoAlertForIntakeOrAcceptance(t *testing.T) {
	f := newResolutionAlertIntegration(t)
	caseID := uuid.New()

	f.emit(t, "resolution.opened", caseID, ResolutionPayload{Status: "awaiting_seller"}, "")
	f.emit(t, "resolution.seller_responded", caseID, ResolutionPayload{
		Status: "resolved_refund", Decision: "accepted",
	}, "")

	f.worker.processOutboxBatch()

	assert.Empty(t, f.alerts(t, caseID), "intake and seller acceptance are not operator alerts")
}
