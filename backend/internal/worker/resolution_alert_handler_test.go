package worker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	alertentity "github.com/hishumi/backend/internal/platform/alert/entity"
	platformevent "github.com/hishumi/backend/internal/platform/event"
)

func resolutionAlertEvent(t *testing.T, eventType string, caseID uuid.UUID, p ResolutionPayload) platformevent.OutboxEvent {
	t.Helper()
	if p.CaseID == "" {
		p.CaseID = caseID.String()
	}
	payload, err := json.Marshal(p)
	require.NoError(t, err)
	return platformevent.OutboxEvent{
		ID:          uuid.New(),
		AggregateID: caseID,
		EventType:   eventType,
		Payload:     payload,
	}
}

func singleAlert(t *testing.T, mock *MockAlertService) alertentity.Alert {
	t.Helper()
	alerts := mock.GetAlertsCreated()
	require.Len(t, alerts, 1)
	return alerts[0]
}

func TestResolutionAlertHandler_SellerRejectedCreatesReviewAlert(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))

	caseID, orderID, buyerID, sellerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	event := resolutionAlertEvent(t, "resolution.seller_responded", caseID, ResolutionPayload{
		OrderID: orderID.String(), BuyerID: buyerID.String(), SellerID: sellerID.String(),
		Status: "admin_review", Decision: "rejected",
	})
	require.NoError(t, h.Handle(context.Background(), event))

	alert := singleAlert(t, mock)
	assert.Equal(t, alertentity.AlertTypeResolutionAdminReview, alert.AlertType)
	assert.Equal(t, alertentity.SeverityHigh, alert.Severity)
	assert.Equal(t, resolutionAlertEntityType, alert.EntityType)
	assert.Equal(t, caseID, alert.EntityID)
	assert.Equal(t, resolutionAlertReviewMessage, alert.Message)
	require.NotNil(t, alert.GroupKey)
	assert.Equal(t, "resolution_admin_review:"+caseID.String(), *alert.GroupKey)

	assert.Equal(t, caseID.String(), alert.Metadata["case_id"])
	assert.Equal(t, orderID.String(), alert.Metadata["order_id"])
	assert.Equal(t, "resolution.seller_responded", alert.Metadata["event_type"])
	assert.Equal(t, event.ID.String(), alert.Metadata["event_id"])
	assert.Equal(t, "rejected", alert.Metadata["decision"])
	assert.Equal(t, buyerID.String(), alert.Metadata["buyer_id"])
	assert.Equal(t, sellerID.String(), alert.Metadata["seller_id"])
}

func TestResolutionAlertHandler_SellerAcceptedCreatesNoAlert(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID := uuid.New()

	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.seller_responded", caseID, ResolutionPayload{
			Decision: "accepted", Status: "resolved_refund",
		})))
	assert.Empty(t, mock.GetAlertsCreated())

	// Intake is never an operator alert either.
	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.opened", caseID, ResolutionPayload{
			Status: "awaiting_seller",
		})))
	assert.Empty(t, mock.GetAlertsCreated())
}

func TestResolutionAlertHandler_AdminReviewRelevantReasonsCreateReviewAlert(t *testing.T) {
	for _, reason := range []string{"seller_timeout", "system"} {
		t.Run(reason, func(t *testing.T) {
			mock := NewMockAlertService()
			h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
			caseID := uuid.New()

			require.NoError(t, h.Handle(context.Background(),
				resolutionAlertEvent(t, "resolution.admin_review", caseID, ResolutionPayload{
					Status: "admin_review", Reason: reason,
				})))

			alert := singleAlert(t, mock)
			assert.Equal(t, alertentity.AlertTypeResolutionAdminReview, alert.AlertType)
			assert.Equal(t, alertentity.SeverityHigh, alert.Severity)
			assert.Equal(t, reason, alert.Metadata["reason"])
		})
	}
}

func TestResolutionAlertHandler_AdminReviewOtherReasonCreatesNoAlert(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))

	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.admin_review", uuid.New(), ResolutionPayload{
			Status: "admin_review", Reason: "operator_manual",
		})))
	assert.Empty(t, mock.GetAlertsCreated())
}

func TestResolutionAlertHandler_SettlementPendingCreatesWarningAlert(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID, orderID, attemptID := uuid.New(), uuid.New(), uuid.New()

	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.settlement_pending", caseID, ResolutionPayload{
			OrderID: orderID.String(), Status: "resolved_refund",
			SettlementStatus: "pending", Outcome: "pending",
			AttemptID: attemptID.String(),
		})))

	alert := singleAlert(t, mock)
	assert.Equal(t, alertentity.AlertTypeResolutionSettlementPending, alert.AlertType)
	assert.Equal(t, alertentity.SeverityWarning, alert.Severity)
	assert.Equal(t, resolutionAlertPendingMessage, alert.Message)
	require.NotNil(t, alert.GroupKey)
	assert.Equal(t, "resolution_settlement_pending:"+caseID.String(), *alert.GroupKey)
	assert.Equal(t, attemptID.String(), alert.Metadata["attempt_id"])
	assert.Equal(t, "pending", alert.Metadata["outcome"])
}

func TestResolutionAlertHandler_SettlementFailedCreatesCriticalAlert(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID, attemptID := uuid.New(), uuid.New()

	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.settlement_failed", caseID, ResolutionPayload{
			Status: "resolved_refund", SettlementStatus: "failed", Outcome: "failed",
			AttemptID: attemptID.String(), Error: "refund_failed",
		})))

	alert := singleAlert(t, mock)
	assert.Equal(t, alertentity.AlertTypeResolutionSettlementFailed, alert.AlertType)
	assert.Equal(t, alertentity.SeverityCritical, alert.Severity)
	assert.Equal(t, resolutionAlertFailedMessage, alert.Message)
	require.NotNil(t, alert.GroupKey)
	assert.Equal(t, "resolution_settlement_failed:"+caseID.String(), *alert.GroupKey)
	assert.Equal(t, attemptID.String(), alert.Metadata["attempt_id"])
	assert.Equal(t, "refund_failed", alert.Metadata["error"])
}

func TestResolutionAlertHandler_FailedReleaseUsesNeutralMessage(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID := uuid.New()

	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.settlement_failed", caseID, ResolutionPayload{
			Status: "resolved_release", SettlementStatus: "failed", Outcome: "release",
			Error: "escrow release failed",
		})))

	alert := singleAlert(t, mock)
	assert.Equal(t, resolutionAlertFailedMessage, alert.Message)
	lower := strings.ToLower(alert.Message)
	assert.NotContains(t, lower, "gateway refund")
	assert.NotContains(t, lower, "refund failed")
	assert.Equal(t, "release", alert.Metadata["outcome"])
}

func TestResolutionAlertHandler_RepeatedFailuresDeduplicateByCaseAndClass(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID := uuid.New()

	first := resolutionAlertEvent(t, "resolution.settlement_failed", caseID, ResolutionPayload{
		SettlementStatus: "failed", AttemptID: uuid.New().String(), Error: "first",
	})
	second := resolutionAlertEvent(t, "resolution.settlement_failed", caseID, ResolutionPayload{
		SettlementStatus: "failed", AttemptID: uuid.New().String(), Error: "second",
	})

	require.NoError(t, h.Handle(context.Background(), first))
	require.NoError(t, h.Handle(context.Background(), second))

	alert := singleAlert(t, mock)
	assert.Equal(t, alertentity.AlertTypeResolutionSettlementFailed, alert.AlertType)
	assert.Equal(t, 2, alert.Metadata["occurrence_count"])
}

func TestResolutionAlertHandler_DifferentClassesAreNotMerged(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID := uuid.New()

	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.settlement_pending", caseID, ResolutionPayload{Outcome: "pending"})))
	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.settlement_failed", caseID, ResolutionPayload{Outcome: "failed"})))

	alerts := mock.GetAlertsCreated()
	require.Len(t, alerts, 2)
	assert.NotEqual(t, alerts[0].AlertType, alerts[1].AlertType)
}

func TestResolutionAlertHandler_MalformedPayloadAcknowledged(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))

	event := platformevent.OutboxEvent{
		ID:          uuid.New(),
		AggregateID: uuid.New(),
		EventType:   "resolution.settlement_failed",
		Payload:     []byte(`{invalid json`),
	}
	require.NoError(t, h.Handle(context.Background(), event))
	assert.Empty(t, mock.GetAlertsCreated())
}

func TestResolutionAlertHandler_AlertServiceFailureReturnsError(t *testing.T) {
	mock := NewMockAlertService()
	mock.SetFailure(true)
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))

	err := h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.settlement_pending", uuid.New(), ResolutionPayload{Outcome: "pending"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "resolution_alert")
}

func TestResolutionAlertHandler_CaseIDFallsBackToAggregateID(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID := uuid.New()

	event := resolutionAlertEvent(t, "resolution.seller_responded", caseID, ResolutionPayload{
		Decision: "rejected",
	})
	// Simulate an older queued event with no case_id payload field.
	var p ResolutionPayload
	require.NoError(t, json.Unmarshal(event.Payload, &p))
	p.CaseID = ""
	payload, err := json.Marshal(p)
	require.NoError(t, err)
	event.Payload = payload

	require.NoError(t, h.Handle(context.Background(), event))

	alert := singleAlert(t, mock)
	assert.Equal(t, caseID, alert.EntityID)
	assert.Equal(t, caseID.String(), alert.Metadata["case_id"])
}

func TestResolutionAlertHandler_DoesNotRequireParticipantIDs(t *testing.T) {
	mock := NewMockAlertService()
	h := NewResolutionAlertHandler(mock, zaptest.NewLogger(t))
	caseID, orderID := uuid.New(), uuid.New()

	require.NoError(t, h.Handle(context.Background(),
		resolutionAlertEvent(t, "resolution.seller_responded", caseID, ResolutionPayload{
			OrderID: orderID.String(), Decision: "rejected",
		})))

	alert := singleAlert(t, mock)
	assert.Equal(t, caseID.String(), alert.Metadata["case_id"])
	assert.Equal(t, orderID.String(), alert.Metadata["order_id"])
	_, hasBuyer := alert.Metadata["buyer_id"]
	_, hasSeller := alert.Metadata["seller_id"]
	assert.False(t, hasBuyer, "absent buyer_id must be omitted, not required")
	assert.False(t, hasSeller, "absent seller_id must be omitted, not required")
}

func TestSetupResolutionAlertHandler_ComposesAfterNotificationHandler(t *testing.T) {
	mock := NewMockAlertService()
	w := NewOutboxWorker(nil, zaptest.NewLogger(t), DefaultOutboxWorkerConfig())
	_, notificationHandler := w.SetupNotificationHandlers(nil, nil, nil, nil, nil)

	w.SetupResolutionAlertHandler(mock)

	for _, eventType := range []string{
		"resolution.seller_responded",
		"resolution.admin_review",
		"resolution.settlement_pending",
		"resolution.settlement_failed",
	} {
		registered, ok := w.dispatcher.handlers[eventType]
		require.True(t, ok, "event %s must remain registered", eventType)
		fanout, ok := registered.(*fanoutHandler)
		require.True(t, ok, "event %s must be composed, not replaced", eventType)
		require.Len(t, fanout.handlers, 2)
		assert.Same(t, notificationHandler, fanout.handlers[0],
			"notification handler must execute first")
		assert.IsType(t, &ResolutionAlertHandler{}, fanout.handlers[1],
			"alert handler must execute second")
	}
}
