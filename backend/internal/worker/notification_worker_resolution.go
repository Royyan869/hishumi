package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/identity/auth"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"go.uber.org/zap"
)

// resolutionAdminCapability is the SAME capability that gates the canonical
// admin Resolution routes (GET/POST /admin/resolution-cases...). It is not a
// generic alert-reading permission: alert readers cannot decide a case.
const resolutionAdminCapability = "finance.resolution.manage"

// ResolutionPayload is the canonical payload shape emitted by the Resolution
// Case producer. Keys mirror the resolution_case_events / API vocabulary
// (snake_case) while the mobile navigation payload uses the existing camelCase
// orderId convention.
type ResolutionPayload struct {
	CaseID           string `json:"case_id"`
	OrderID          string `json:"order_id"`
	BuyerID          string `json:"buyer_id,omitempty"`
	SellerID         string `json:"seller_id,omitempty"`
	Status           string `json:"status,omitempty"`
	Decision         string `json:"decision,omitempty"`
	RefundType       string `json:"refund_type,omitempty"`
	Amount           int64  `json:"amount,omitempty"`
	Reason           string `json:"reason,omitempty"`
	ReasonCode       string `json:"reason_code,omitempty"`
	Outcome          string `json:"outcome,omitempty"`
	RefundID         string `json:"refund_id,omitempty"`
	AttemptID        string `json:"attempt_id,omitempty"`
	Error            string `json:"error,omitempty"`
	DecidedBy        string `json:"decided_by,omitempty"`
	ActorID          string `json:"actor_id,omitempty"`
	DirectAdmin      bool   `json:"direct_admin,omitempty"`
	SettlementStatus string `json:"settlement_status,omitempty"`
}

// handleResolutionOpened notifies the SELLER that the buyer opened the one
// canonical Resolution Case for the order. The buyer is the actor.
func (h *NotificationEventHandler) handleResolutionOpened(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ResolutionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.opened: unmarshal payload failed: %w", err)
	}
	orderID, caseID, buyerID, sellerID, err := resolutionIdentity(p, "resolution.opened")
	if err != nil {
		return notificationInfo{}, err
	}

	data := resolutionNavigationData(orderID, caseID, map[string]interface{}{
		"reasonCode": p.ReasonCode,
		"status":     p.Status,
	})
	return h.insertResolutionPrimary(
		ctx,
		sellerID,
		notificationentity.UserActor(buyerID),
		notificationentity.TypeResolutionOpened,
		caseID,
		data,
		notificationentity.AudiencePersonal,
	)
}

// handleResolutionSellerResponded routes the seller's ONE response.
//
// accepted -> buyer only (canonical refund type selected).
// rejected -> buyer AND the admins who can actually decide the case. The
// buyer copy must say the case moved to Admin Review, never that a refund was
// approved.
func (h *NotificationEventHandler) handleResolutionSellerResponded(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ResolutionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.seller_responded: unmarshal payload failed: %w", err)
	}
	orderID, caseID, buyerID, sellerID, err := resolutionIdentity(p, "resolution.seller_responded")
	if err != nil {
		return notificationInfo{}, err
	}

	data := resolutionNavigationData(orderID, caseID, map[string]interface{}{
		"decision":   p.Decision,
		"refundType": p.RefundType,
		"status":     p.Status,
	})
	if p.Amount > 0 {
		data["amount"] = p.Amount
	}

	switch p.Decision {
	case "accepted":
		return h.insertResolutionPrimary(
			ctx,
			buyerID,
			notificationentity.UserActor(sellerID),
			notificationentity.TypeResolutionSellerAccepted,
			caseID,
			data,
			notificationentity.AudiencePersonal,
		)
	case "rejected":
		// Buyer: explain escalation, not approval.
		buyerInfo, err := h.insertResolutionPrimary(
			ctx,
			buyerID,
			notificationentity.UserActor(sellerID),
			notificationentity.TypeResolutionSellerRejected,
			caseID,
			data,
			notificationentity.AudiencePersonal,
		)
		if err != nil {
			return notificationInfo{}, fmt.Errorf("resolution.seller_responded: buyer notification failed: %w", err)
		}
		if _, fanoutErr := h.fanoutResolutionAdmins(
			ctx,
			notificationentity.TypeResolutionSellerRejected,
			caseID,
			notificationentity.UserActor(sellerID),
			data,
		); fanoutErr != nil {
			return notificationInfo{}, fmt.Errorf("resolution.seller_responded: %w", fanoutErr)
		}
		return buyerInfo, nil
	default:
		h.log.Warn("resolution.seller_responded: unknown decision — acknowledged without notification",
			zap.String("case_id", p.CaseID),
			zap.String("decision", p.Decision),
		)
		return notificationInfo{}, nil
	}
}

// handleResolutionAdminReview notifies the buyer AND the admins holding the
// Resolution decision capability. It covers seller timeout and system-opened
// admin-review cases; seller rejection is the seller_responded transition and
// is routed by the handler above, so it is never emitted twice.
func (h *NotificationEventHandler) handleResolutionAdminReview(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ResolutionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.admin_review: unmarshal payload failed: %w", err)
	}
	orderID, caseID, buyerID, _, err := resolutionIdentity(p, "resolution.admin_review")
	if err != nil {
		return notificationInfo{}, err
	}

	// Timeout/system review has no human actor. A system/moderation admin who
	// explicitly opened the review carries actor_id and remains the real actor.
	// The canonical system caller sentinel is not a human identity and must be
	// represented as the system actor, never as a user FK.
	actor := notificationentity.ParseUserActor(p.ActorID)
	if actor.IsUser() && actor.UserID() == auth.SystemCallerID {
		actor = notificationentity.SystemActor()
	}
	data := resolutionNavigationData(orderID, caseID, map[string]interface{}{
		"reason":     p.Reason,
		"reasonCode": p.ReasonCode,
		"status":     p.Status,
	})

	buyerInfo, err := h.insertResolutionPrimary(
		ctx,
		buyerID,
		actor,
		notificationentity.TypeResolutionAdminReview,
		caseID,
		data,
		notificationentity.AudiencePersonal,
	)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.admin_review: buyer notification failed: %w", err)
	}
	if _, fanoutErr := h.fanoutResolutionAdmins(
		ctx,
		notificationentity.TypeResolutionAdminReview,
		caseID,
		actor,
		data,
	); fanoutErr != nil {
		return notificationInfo{}, fmt.Errorf("resolution.admin_review: %w", fanoutErr)
	}
	return buyerInfo, nil
}

// handleResolutionAdminDecided notifies BUYER and SELLER of a final refund
// decision. A release decision is intentionally silent here: the canonical
// order.completed notification already owns that final message.
func (h *NotificationEventHandler) handleResolutionAdminDecided(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ResolutionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.admin_decided: unmarshal payload failed: %w", err)
	}
	orderID, caseID, buyerID, sellerID, err := resolutionIdentity(p, "resolution.admin_decided")
	if err != nil {
		return notificationInfo{}, err
	}

	switch p.Decision {
	case "full_refund", "product_price_refund":
		// admin decision is final; refund execution reports its own state later.
	case "release":
		return notificationInfo{}, nil
	default:
		h.log.Warn("resolution.admin_decided: unknown decision — acknowledged without notification",
			zap.String("case_id", p.CaseID),
			zap.String("decision", p.Decision),
		)
		return notificationInfo{}, nil
	}

	actor := notificationentity.ParseUserActor(p.DecidedBy)
	data := resolutionNavigationData(orderID, caseID, map[string]interface{}{
		"decision": p.Decision,
		"status":   p.Status,
	})
	if p.Amount > 0 {
		data["amount"] = p.Amount
	}

	buyerInfo, err := h.insertResolutionPrimary(
		ctx,
		buyerID,
		actor,
		notificationentity.TypeResolutionAdminDecided,
		caseID,
		data,
		notificationentity.AudiencePersonal,
	)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.admin_decided: buyer notification failed: %w", err)
	}
	if sellerID != buyerID {
		if _, sellerErr := h.insertResolutionSecondary(
			ctx,
			sellerID,
			actor,
			notificationentity.TypeResolutionAdminDecided,
			caseID,
			data,
			notificationentity.AudiencePersonal,
		); sellerErr != nil {
			return notificationInfo{}, fmt.Errorf("resolution.admin_decided: seller notification failed: %w", sellerErr)
		}
	}
	return buyerInfo, nil
}

// handleResolutionSettled notifies the BUYER that the refund execution was
// verified as successful. Release is skipped because order.completed already
// produced the final notification for that outcome.
func (h *NotificationEventHandler) handleResolutionSettled(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ResolutionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.settled: unmarshal payload failed: %w", err)
	}
	if p.Outcome == "release" {
		return notificationInfo{}, nil
	}
	orderID, caseID, buyerID, _, err := resolutionIdentity(p, "resolution.settled")
	if err != nil {
		return notificationInfo{}, err
	}

	data := resolutionNavigationData(orderID, caseID, map[string]interface{}{
		"settlementStatus": p.SettlementStatus,
		"status":           p.Status,
	})
	if p.RefundID != "" && p.RefundID != uuid.Nil.String() {
		data["refundId"] = p.RefundID
	}
	return h.insertResolutionPrimary(
		ctx,
		buyerID,
		notificationentity.SystemActor(),
		notificationentity.TypeResolutionSettled,
		caseID,
		data,
		notificationentity.AudiencePersonal,
	)
}

// handleResolutionSettlementPending alerts the Resolution operators that the
// gateway outcome is pending/unknown. No buyer/seller notification is sent:
// the refund is not yet verified.
func (h *NotificationEventHandler) handleResolutionSettlementPending(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ResolutionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.settlement_pending: unmarshal payload failed: %w", err)
	}
	return h.handleResolutionSettlementAdminState(ctx, p, notificationentity.TypeResolutionSettlementPending)
}

// handleResolutionSettlementFailed alerts the Resolution operators that the
// gateway refund failed. The case remains open for the canonical retry path.
func (h *NotificationEventHandler) handleResolutionSettlementFailed(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p ResolutionPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("resolution.settlement_failed: unmarshal payload failed: %w", err)
	}
	return h.handleResolutionSettlementAdminState(ctx, p, notificationentity.TypeResolutionSettlementFailed)
}

func (h *NotificationEventHandler) handleResolutionSettlementAdminState(
	ctx context.Context,
	p ResolutionPayload,
	notifyType notificationentity.NotificationType,
) (notificationInfo, error) {
	orderID, caseID, _, _, err := resolutionIdentity(p, notifyType)
	if err != nil {
		return notificationInfo{}, err
	}

	// Settlement attempts legitimately repeat on one case. The producer carries
	// a per-attempt id in the outbox suffix; using it as the notification entity
	// keeps replayed events deduplicated while preserving distinct failures.
	entityID := caseID
	if p.AttemptID != "" {
		if attemptID, parseErr := uuid.Parse(p.AttemptID); parseErr == nil {
			entityID = attemptID
		}
	}

	data := resolutionNavigationData(orderID, caseID, map[string]interface{}{
		"outcome":          p.Outcome,
		"settlementStatus": p.SettlementStatus,
		"status":           p.Status,
	})
	if p.RefundID != "" && p.RefundID != uuid.Nil.String() {
		data["refundId"] = p.RefundID
	}
	if p.Error != "" {
		data["reason"] = p.Error
	}
	return h.fanoutResolutionAdmins(
		ctx,
		notifyType,
		entityID,
		notificationentity.SystemActor(),
		data,
	)
}

// resolutionIdentity parses the mandatory case/order and participant ids. A
// malformed payload is a producer defect and must fail so the outbox retries
// instead of silently acknowledging a lost notification.
func resolutionIdentity(p ResolutionPayload, eventType notificationentity.NotificationType) (orderID, caseID, buyerID, sellerID uuid.UUID, err error) {
	caseID, err = uuid.Parse(p.CaseID)
	if err != nil {
		return uuid.Nil, uuid.Nil, uuid.Nil, uuid.Nil, fmt.Errorf("%s: invalid case_id: %w", eventType, err)
	}
	orderID, err = uuid.Parse(p.OrderID)
	if err != nil {
		return uuid.Nil, uuid.Nil, uuid.Nil, uuid.Nil, fmt.Errorf("%s: invalid order_id: %w", eventType, err)
	}
	buyerID, err = uuid.Parse(p.BuyerID)
	if err != nil {
		return uuid.Nil, uuid.Nil, uuid.Nil, uuid.Nil, fmt.Errorf("%s: invalid buyer_id: %w", eventType, err)
	}
	if p.SellerID != "" {
		sellerID, err = uuid.Parse(p.SellerID)
		if err != nil {
			return uuid.Nil, uuid.Nil, uuid.Nil, uuid.Nil, fmt.Errorf("%s: invalid seller_id: %w", eventType, err)
		}
	}
	return orderID, caseID, buyerID, sellerID, nil
}

// resolutionNavigationData is the single mobile/navigation payload shape for
// Resolution notifications. orderId is the exact camelCase key the current
// Mobile order navigation contract reads.
func resolutionNavigationData(orderID, caseID uuid.UUID, extra map[string]interface{}) map[string]interface{} {
	data := map[string]interface{}{
		"orderId": orderID.String(),
		"caseId":  caseID.String(),
	}
	for k, v := range extra {
		data[k] = v
	}
	return data
}

// insertResolutionPrimary inserts the notification whose push is dispatched by
// Handle after this method returns. audience is set per insert by the
// caller's recipient role: buyer/seller copies are personal, admin fanout is
// admin_work — never re-derived from the type.
func (h *NotificationEventHandler) insertResolutionPrimary(
	ctx context.Context,
	recipientID uuid.UUID,
	actor notificationentity.Actor,
	notifyType notificationentity.NotificationType,
	entityID uuid.UUID,
	data map[string]interface{},
	audience notificationentity.Audience,
) (notificationInfo, error) {
	// Title/body come from the ONE canonical content authority keyed by
	// (type, data, audience). No caller-supplied copy, no post-insert
	// override: the former per-call literals were identical to the
	// canonical copy and only duplicated it.
	info, err := h.insertNotificationWithAudience(ctx, recipientID, actor, notifyType, entityID, data, audience)
	if err != nil {
		return notificationInfo{}, err
	}
	return info, nil
}

// insertResolutionSecondary inserts an additional recipient and dispatches its
// push inline (the primary's push is dispatched by Handle).
func (h *NotificationEventHandler) insertResolutionSecondary(
	ctx context.Context,
	recipientID uuid.UUID,
	actor notificationentity.Actor,
	notifyType notificationentity.NotificationType,
	entityID uuid.UUID,
	data map[string]interface{},
	audience notificationentity.Audience,
) (notificationInfo, error) {
	info, err := h.insertResolutionPrimary(ctx, recipientID, actor, notifyType, entityID, data, audience)
	if err != nil {
		return notificationInfo{}, err
	}
	if h.pushSender != nil && info.inserted && info.allowPush {
		go h.sendPushAsync(context.Background(), info)
	}
	return info, nil
}

// fanoutResolutionAdmins resolves admins through the SAME capability authority
// that gates the Resolution decision routes. A lookup failure fails the event so
// the outbox retries; partial success is allowed (already inserted recipients
// deduplicate on retry).
func (h *NotificationEventHandler) fanoutResolutionAdmins(
	ctx context.Context,
	notifyType notificationentity.NotificationType,
	entityID uuid.UUID,
	actor notificationentity.Actor,
	data map[string]interface{},
) (notificationInfo, error) {
	if h.capabilityLister == nil {
		return notificationInfo{}, fmt.Errorf("%s: capability lister is not configured", notifyType)
	}
	adminIDs, err := h.capabilityLister.ListUsersByCapability(ctx, resolutionAdminCapability)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("%s: list admins by capability %s: %w", notifyType, resolutionAdminCapability, err)
	}
	if len(adminIDs) == 0 {
		h.log.Warn("resolution notification: no admins hold the Resolution decision capability",
			zap.String("notify_type", string(notifyType)),
			zap.String("capability", resolutionAdminCapability),
			zap.String("entity_id", entityID.String()),
		)
		return notificationInfo{}, nil
	}

	var first notificationInfo
	var delivered, failed int
	for _, adminID := range adminIDs {
		info, insertErr := h.insertResolutionSecondary(ctx, adminID, actor, notifyType, entityID, data, notificationentity.AudienceAdminWork)
		if insertErr != nil {
			failed++
			h.log.Error("resolution notification: admin fanout insert failed",
				zap.String("notify_type", string(notifyType)),
				zap.String("admin_id", adminID.String()),
				zap.String("capability", resolutionAdminCapability),
				zap.Error(insertErr),
			)
			continue
		}
		delivered++
		if first.notificationID == uuid.Nil {
			first = info
		}
	}
	if failed > 0 {
		return notificationInfo{}, fmt.Errorf("%s: %d of %d admin fanout inserts failed", notifyType, failed, delivered+failed)
	}
	return first, nil
}
