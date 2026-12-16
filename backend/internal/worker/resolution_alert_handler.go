package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	alertapp "github.com/hishumi/backend/internal/platform/alert/application"
	alertentity "github.com/hishumi/backend/internal/platform/alert/entity"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"go.uber.org/zap"
)

// ResolutionAlertCreator is the minimal alert-write authority used by the
// Resolution alert handler. Satisfied by *alertapp.AlertService.
type ResolutionAlertCreator interface {
	CreateAlert(
		ctx context.Context,
		alertType alertentity.AlertType,
		severity alertentity.AlertSeverity,
		entityType string,
		entityID uuid.UUID,
		message string,
		metadata alertentity.AlertMetadata,
		groupKey *string,
	) (*alertapp.CreateAlertResult, error)
}

const (
	resolutionAlertEntityType = "resolution_case"

	resolutionAlertReviewMessage   = "Resolution case requires Admin Review."
	resolutionAlertPendingMessage  = "Resolution settlement is pending."
	resolutionAlertFailedMessage   = "Resolution settlement failed."
	resolutionAlertReviewGroupKey  = "resolution_admin_review"
	resolutionAlertPendingGroupKey = "resolution_settlement_pending"
	resolutionAlertFailedGroupKey  = "resolution_settlement_failed"
)

// ResolutionAlertHandler converts canonical Resolution lifecycle events into
// operator-visible system_alerts rows.
//
// Trigger scope is deliberately narrow:
//   - seller rejection (resolution.seller_responded, decision=rejected)
//   - seller timeout (resolution.admin_review, reason=seller_timeout)
//   - system/moderation review (resolution.admin_review, reason=system)
//   - settlement pending/unknown (resolution.settlement_pending)
//   - settlement failed (resolution.settlement_failed)
//
// It is NOT triggered by intake, acceptance, refund decisions, or release.
//
// IDEMPOTENCY: entity_id is always the Resolution Case id, and AlertService
// deduplicates by (alert_type, entity_type, entity_id) within its window. The
// group key additionally keeps one active alert per class/case. A new
// settlement attempt updates the existing active alert with the latest
// metadata instead of creating a second row for the same class.
type ResolutionAlertHandler struct {
	alertService ResolutionAlertCreator
	log          *zap.Logger
}

// NewResolutionAlertHandler creates the Resolution operator-alert handler.
func NewResolutionAlertHandler(alertService ResolutionAlertCreator, log *zap.Logger) *ResolutionAlertHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &ResolutionAlertHandler{
		alertService: alertService,
		log:          log,
	}
}

// Handle processes the four Resolution events that can require operator
// visibility. Unknown event types are acknowledged without side effects.
func (h *ResolutionAlertHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	switch event.EventType {
	case "resolution.seller_responded":
		return h.handleSellerResponded(ctx, event)
	case "resolution.admin_review":
		return h.handleAdminReview(ctx, event)
	case "resolution.settlement_pending":
		return h.handleSettlementPending(ctx, event)
	case "resolution.settlement_failed":
		return h.handleSettlementFailed(ctx, event)
	default:
		h.log.Warn("resolution_alert: unexpected event type acknowledged without alert",
			zap.String("event_type", event.EventType),
			zap.String("event_id", event.ID.String()),
		)
		return nil
	}
}

func (h *ResolutionAlertHandler) handleSellerResponded(ctx context.Context, event platformevent.OutboxEvent) error {
	p, ok := h.decode(event)
	if !ok {
		return nil
	}
	// Acceptance is not an operator problem.
	if p.Decision != "rejected" {
		return nil
	}
	caseID, ok := h.caseID(event, p)
	if !ok {
		return nil
	}
	return h.createAlert(ctx, event, p, caseID,
		alertentity.AlertTypeResolutionAdminReview,
		alertentity.SeverityHigh,
		resolutionAlertReviewMessage,
		resolutionAlertReviewGroupKey,
	)
}

func (h *ResolutionAlertHandler) handleAdminReview(ctx context.Context, event platformevent.OutboxEvent) error {
	p, ok := h.decode(event)
	if !ok {
		return nil
	}
	// Only the two operator-relevant review causes.
	if p.Reason != "seller_timeout" && p.Reason != "system" {
		return nil
	}
	caseID, ok := h.caseID(event, p)
	if !ok {
		return nil
	}
	return h.createAlert(ctx, event, p, caseID,
		alertentity.AlertTypeResolutionAdminReview,
		alertentity.SeverityHigh,
		resolutionAlertReviewMessage,
		resolutionAlertReviewGroupKey,
	)
}

func (h *ResolutionAlertHandler) handleSettlementPending(ctx context.Context, event platformevent.OutboxEvent) error {
	p, ok := h.decode(event)
	if !ok {
		return nil
	}
	caseID, ok := h.caseID(event, p)
	if !ok {
		return nil
	}
	return h.createAlert(ctx, event, p, caseID,
		alertentity.AlertTypeResolutionSettlementPending,
		alertentity.SeverityWarning,
		resolutionAlertPendingMessage,
		resolutionAlertPendingGroupKey,
	)
}

func (h *ResolutionAlertHandler) handleSettlementFailed(ctx context.Context, event platformevent.OutboxEvent) error {
	p, ok := h.decode(event)
	if !ok {
		return nil
	}
	caseID, ok := h.caseID(event, p)
	if !ok {
		return nil
	}
	// The same event covers refund failure AND release execution failure.
	// Never hardcode "gateway refund failed" here.
	return h.createAlert(ctx, event, p, caseID,
		alertentity.AlertTypeResolutionSettlementFailed,
		alertentity.SeverityCritical,
		resolutionAlertFailedMessage,
		resolutionAlertFailedGroupKey,
	)
}

func (h *ResolutionAlertHandler) decode(event platformevent.OutboxEvent) (ResolutionPayload, bool) {
	var p ResolutionPayload
	if err := json.Unmarshal(event.Payload, &p); err != nil {
		h.log.Error("resolution_alert: malformed payload acknowledged",
			zap.String("event_type", event.EventType),
			zap.String("event_id", event.ID.String()),
			zap.Error(err),
		)
		// A permanently malformed payload must not retry forever.
		return ResolutionPayload{}, false
	}
	return p, true
}

// caseID resolves the canonical case identity. Older queued events may not
// carry case_id, so the outbox aggregate id is the fallback.
func (h *ResolutionAlertHandler) caseID(event platformevent.OutboxEvent, p ResolutionPayload) (uuid.UUID, bool) {
	if id, err := uuid.Parse(p.CaseID); err == nil && id != uuid.Nil {
		return id, true
	}
	if event.AggregateID != uuid.Nil {
		return event.AggregateID, true
	}
	h.log.Warn("resolution_alert: missing case identity acknowledged without alert",
		zap.String("event_type", event.EventType),
		zap.String("event_id", event.ID.String()),
	)
	return uuid.Nil, false
}

func (h *ResolutionAlertHandler) createAlert(
	ctx context.Context,
	event platformevent.OutboxEvent,
	p ResolutionPayload,
	caseID uuid.UUID,
	alertType alertentity.AlertType,
	severity alertentity.AlertSeverity,
	message string,
	groupPrefix string,
) error {
	groupKey := fmt.Sprintf("%s:%s", groupPrefix, caseID.String())
	result, err := h.alertService.CreateAlert(
		ctx,
		alertType,
		severity,
		resolutionAlertEntityType,
		caseID,
		message,
		h.metadata(event, p, caseID),
		&groupKey,
	)
	if err != nil {
		return fmt.Errorf("resolution_alert: create %s: %w", alertType, err)
	}
	if result.Created {
		h.log.Warn("resolution_alert: operator alert created",
			zap.String("alert_type", string(alertType)),
			zap.String("case_id", caseID.String()),
			zap.String("order_id", p.OrderID),
			zap.String("event_type", event.EventType),
		)
	} else {
		h.log.Info("resolution_alert: deduplicated into active alert",
			zap.String("alert_type", string(alertType)),
			zap.String("case_id", caseID.String()),
			zap.String("reason", result.Reason),
		)
	}
	return nil
}

// metadata builds the canonical alert payload. Required keys are always
// present; optional fields are added only when the event actually carries a
// non-empty value. buyer_id/seller_id are never required.
func (h *ResolutionAlertHandler) metadata(event platformevent.OutboxEvent, p ResolutionPayload, caseID uuid.UUID) alertentity.AlertMetadata {
	m := alertentity.AlertMetadata{
		"case_id":    caseID.String(),
		"order_id":   p.OrderID,
		"event_type": event.EventType,
		"event_id":   event.ID.String(),
	}

	addString := func(key, value string) {
		if value != "" {
			m[key] = value
		}
	}
	addString("buyer_id", p.BuyerID)
	addString("seller_id", p.SellerID)
	addString("status", p.Status)
	addString("reason", p.Reason)
	addString("reason_code", p.ReasonCode)
	addString("decision", p.Decision)
	addString("refund_type", p.RefundType)
	addString("settlement_status", p.SettlementStatus)
	addString("attempt_id", p.AttemptID)
	addString("outcome", p.Outcome)
	addString("error", p.Error)
	if p.Amount != 0 {
		m["amount"] = p.Amount
	}
	if p.RefundID != "" && p.RefundID != uuid.Nil.String() {
		m["refund_id"] = p.RefundID
	}
	return m
}

// SetupResolutionAlertHandler registers Resolution operator alerts.
//
// Shared events already have the T5A notification handler. This method composes
// via fanout in the required order: notification FIRST, alert SECOND. A failed
// alert creation therefore returns an error to the outbox, and a retry safely
// deduplicates the already-created notification.
func (w *OutboxWorker) SetupResolutionAlertHandler(alertService ResolutionAlertCreator) *OutboxWorker {
	alertHandler := NewResolutionAlertHandler(alertService, w.log)

	for _, eventType := range []string{
		"resolution.seller_responded",
		"resolution.admin_review",
		"resolution.settlement_pending",
		"resolution.settlement_failed",
	} {
		if existing, ok := w.dispatcher.handlers[eventType]; ok {
			w.dispatcher.handlers[eventType] = &fanoutHandler{
				handlers: []EventHandler{existing, alertHandler},
			}
			w.log.Info("Resolution alert handler composed after existing notification handler (fanout)",
				zap.String("event_type", eventType),
			)
			continue
		}
		w.dispatcher.Register(eventType, alertHandler)
		w.log.Info("Resolution alert handler registered",
			zap.String("event_type", eventType),
		)
	}
	return w
}
