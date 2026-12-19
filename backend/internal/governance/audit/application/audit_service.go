package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	canonicalaudit "github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/pkg/db"
)

// AuditService is the governance-domain facade over the canonical AuditPort.
// It records mandatory audit entries transactionally (RecordTx) and exposes
// read queries over audit_records. Audit failures are always returned to the
// caller; no error-swallowing path exists.
type AuditService struct {
	port *canonicalaudit.SQLPort
}

// NewAuditService creates the governance audit service over the canonical port.
func NewAuditService(port *canonicalaudit.SQLPort) *AuditService {
	return &AuditService{port: port}
}

func (s *AuditService) recordTx(
	ctx context.Context,
	tx db.Tx,
	entry canonicalaudit.Entry,
) error {
	if s == nil || s.port == nil {
		return fmt.Errorf("audit service is not configured")
	}
	if entity, ok := entry.Metadata["entity_type"].(string); ok && entry.TargetType == "" {
		entry.TargetType = entity
	}
	return s.port.RecordTx(ctx, tx, entry)
}

func userEntry(action string, entityType string, entityID, actorID uuid.UUID, metadata map[string]any) canonicalaudit.Entry {
	return canonicalaudit.Entry{
		ActorType:    canonicalaudit.ActorTypeUser,
		ActorID:      &actorID,
		Action:       action,
		TargetType:   entityType,
		TargetID:     entityID,
		SourceDomain: "governance",
		Metadata:     metadata,
	}
}

func systemEntry(action string, entityType string, entityID uuid.UUID, metadata map[string]any) canonicalaudit.Entry {
	return canonicalaudit.Entry{
		ActorType:    canonicalaudit.ActorTypeSystem,
		ActorRef:     "system",
		Action:       action,
		TargetType:   entityType,
		TargetID:     entityID,
		SourceDomain: "governance",
		Metadata:     metadata,
	}
}

// OrderCreated records order creation audit.
func (s *AuditService) OrderCreated(ctx context.Context, tx db.Tx, orderID, buyerID, sellerID uuid.UUID, amount int64) error {
	return s.recordTx(ctx, tx, userEntry("order.created", "order", orderID, buyerID, map[string]any{
		"seller_id": sellerID.String(),
		"amount":    amount,
	}))
}

// OrderPaid records order payment audit.
func (s *AuditService) OrderPaid(ctx context.Context, tx db.Tx, orderID, buyerID, paymentID uuid.UUID, amount int64) error {
	return s.recordTx(ctx, tx, userEntry("order.paid", "order", orderID, buyerID, map[string]any{
		"payment_id": paymentID.String(),
		"amount":     amount,
	}))
}

// OrderShipped records shipment audit.
func (s *AuditService) OrderShipped(ctx context.Context, tx db.Tx, orderID, sellerID uuid.UUID) error {
	return s.recordTx(ctx, tx, userEntry("order.shipped", "order", orderID, sellerID, nil))
}

// OrderCompleted records order completion audit.
func (s *AuditService) OrderCompleted(ctx context.Context, tx db.Tx, orderID uuid.UUID, completedBy *uuid.UUID) error {
	if completedBy != nil {
		return s.recordTx(ctx, tx, userEntry("order.completed", "order", orderID, *completedBy, nil))
	}
	return s.recordTx(ctx, tx, systemEntry("order.completed", "order", orderID, map[string]any{
		"trigger": "auto_release",
	}))
}

// OrderRefunded records order refund audit.
func (s *AuditService) OrderRefunded(ctx context.Context, tx db.Tx, orderID, refundID uuid.UUID, amount int64, reason string) error {
	return s.recordTx(ctx, tx, systemEntry("order.refunded", "order", orderID, map[string]any{
		"refund_id": refundID.String(),
		"amount":    amount,
		"reason":    reason,
	}))
}

// PaymentCreated records payment creation audit.
func (s *AuditService) PaymentCreated(ctx context.Context, tx db.Tx, paymentID, userID uuid.UUID, amount int64) error {
	return s.recordTx(ctx, tx, userEntry("payment.created", "payment", paymentID, userID, map[string]any{
		"amount": amount,
	}))
}

// PaymentSettled records payment settlement audit.
func (s *AuditService) PaymentSettled(ctx context.Context, tx db.Tx, paymentID uuid.UUID, amount int64) error {
	return s.recordTx(ctx, tx, systemEntry("payment.settled", "payment", paymentID, map[string]any{
		"amount": amount,
	}))
}

// PaymentFailed records payment failure audit.
func (s *AuditService) PaymentFailed(ctx context.Context, tx db.Tx, paymentID uuid.UUID, reason string) error {
	return s.recordTx(ctx, tx, systemEntry("payment.failed", "payment", paymentID, map[string]any{
		"reason": reason,
	}))
}

// ShippingProofSubmitted records shipping proof audit.
func (s *AuditService) ShippingProofSubmitted(ctx context.Context, tx db.Tx, orderID, sellerID uuid.UUID, trackingNumber string) error {
	return s.recordTx(ctx, tx, userEntry("shipment.proof_submitted", "shipping", orderID, sellerID, map[string]any{
		"tracking_number": trackingNumber,
	}))
}

// ShippingMarkedShipped records shipment marking audit.
func (s *AuditService) ShippingMarkedShipped(ctx context.Context, tx db.Tx, orderID, sellerID uuid.UUID) error {
	return s.recordTx(ctx, tx, userEntry("shipment.marked_shipped", "shipping", orderID, sellerID, nil))
}

// ShippingQuoteUsed records successful shipping quote use.
func (s *AuditService) ShippingQuoteUsed(ctx context.Context, tx db.Tx, quoteID, buyerID, sellerID uuid.UUID, cost int64) error {
	return s.recordTx(ctx, tx, userEntry("shipping_quote.used", "shipping_quote", quoteID, buyerID, map[string]any{
		"seller_id": sellerID.String(),
		"cost":      cost,
		"status":    "used",
	}))
}

// ShippingQuoteRejected records rejected shipping quote use.
func (s *AuditService) ShippingQuoteRejected(ctx context.Context, tx db.Tx, quoteID, buyerID uuid.UUID, reason, details string) error {
	return s.recordTx(ctx, tx, userEntry("shipping_quote.rejected", "shipping_quote", quoteID, buyerID, map[string]any{
		"reason":  reason,
		"details": details,
		"status":  "rejected",
	}))
}

// NegotiationStarted records negotiation start audit.
func (s *AuditService) NegotiationStarted(ctx context.Context, tx db.Tx, negotiationID, buyerID, sellerID uuid.UUID, forSaleID *uuid.UUID) error {
	metadata := map[string]any{
		"seller_id": sellerID.String(),
	}
	if forSaleID != nil {
		metadata["for_sale_id"] = forSaleID.String()
	}
	return s.recordTx(ctx, tx, userEntry("negotiation.started", "negotiation", negotiationID, buyerID, metadata))
}

// NegotiationCountered records negotiation counter audit.
func (s *AuditService) NegotiationCountered(ctx context.Context, tx db.Tx, negotiationID uuid.UUID, counteredBy uuid.UUID, newPrice int64) error {
	return s.recordTx(ctx, tx, userEntry("negotiation.countered", "negotiation", negotiationID, counteredBy, map[string]any{
		"new_price": newPrice,
	}))
}

// NegotiationAccepted records negotiation acceptance audit.
func (s *AuditService) NegotiationAccepted(ctx context.Context, tx db.Tx, negotiationID uuid.UUID, acceptedBy uuid.UUID) error {
	return s.recordTx(ctx, tx, userEntry("negotiation.accepted", "negotiation", negotiationID, acceptedBy, nil))
}

// GovernanceDecisionCreated records the mandatory governance decision audit in
// the caller's transaction. The error is never swallowed.
func (s *AuditService) GovernanceDecisionCreated(
	ctx context.Context,
	tx db.Tx,
	decisionID, caseID, adminID uuid.UUID,
	outcome string,
	payload map[string]any,
) error {
	if payload == nil {
		payload = map[string]any{}
	}
	if _, ok := payload["case_id"]; !ok {
		payload["case_id"] = caseID.String()
	}
	if _, ok := payload["outcome"]; !ok {
		payload["outcome"] = outcome
	}
	id := adminID
	entry := canonicalaudit.Entry{
		ActorType:    canonicalaudit.ActorTypeAdmin,
		ActorID:      &id,
		Action:       "governance.decision.created",
		TargetType:   "governance.decision",
		TargetID:     decisionID,
		SourceDomain: "governance",
		Metadata:     payload,
	}
	if canonicalaudit.IsSystemCaller(adminID) {
		entry.ActorType = canonicalaudit.ActorTypeSystem
		entry.ActorRef = "system"
	}
	return s.port.RecordTx(ctx, tx, entry)
}

// GetByEntity retrieves audit records for an affected entity.
func (s *AuditService) GetByEntity(ctx context.Context, entityType string, entityID uuid.UUID, limit int) ([]canonicalaudit.Record, error) {
	return s.port.GetByTarget(ctx, entityType, entityID, limit)
}

// GetByEntityIDs retrieves audit records for multiple entity IDs.
func (s *AuditService) GetByEntityIDs(ctx context.Context, entityType string, entityIDs []uuid.UUID, limit int) ([]canonicalaudit.Record, error) {
	return s.port.GetByTargets(ctx, entityType, entityIDs, limit)
}

// GetByActor retrieves audit records for one actor.
func (s *AuditService) GetByActor(ctx context.Context, actorType string, actorID uuid.UUID, limit int) ([]canonicalaudit.Record, error) {
	return s.port.GetByActor(ctx, canonicalaudit.ActorType(actorType), actorID, limit)
}

// GetByEventType retrieves audit records for one action.
func (s *AuditService) GetByAction(ctx context.Context, action string, limit int) ([]canonicalaudit.Record, error) {
	return s.port.GetByAction(ctx, action, limit)
}
