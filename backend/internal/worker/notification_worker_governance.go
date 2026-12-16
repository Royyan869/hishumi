package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"go.uber.org/zap"
)

// =============================================================================
// REFUND LIFECYCLE NOTIFICATION HANDLERS
// =============================================================================

// handleRefundOpened processes refund.opened events.
// Buyer requested refund -> Seller gets notified.
func (h *NotificationEventHandler) handleRefundOpened(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p struct {
		RefundID string `json:"refund_id"`
		OrderID  string `json:"order_id"`
		BuyerID  string `json:"buyer_id"`
		SellerID string `json:"seller_id"`
		Reason   string `json:"reason"`
		Status   string `json:"status"`
		Amount   int64  `json:"amount"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	orderID, err := uuid.Parse(p.OrderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid order_id: %w", err)
	}
	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}
	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"orderId": orderID.String(),
	}

	// Notify SELLER (buyer requested refund)
	info, err := h.insertNotificationWithPolicy(
		ctx,
		sellerID, notificationentity.UserActor(buyerID),
		notificationentity.TypeRefundOpened,
		orderID,
		data,
	)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert seller notification failed: %w", err)
	}

	h.log.Debug("Refund opened notification created",
		zap.String("recipient_id", sellerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// handleRefundApproved processes refund.approved events.
// Seller approved refund -> Buyer gets notified.
func (h *NotificationEventHandler) handleRefundApproved(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p struct {
		RefundID string `json:"refund_id"`
		OrderID  string `json:"order_id"`
		BuyerID  string `json:"buyer_id"`
		SellerID string `json:"seller_id"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	orderID, err := uuid.Parse(p.OrderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid order_id: %w", err)
	}
	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}
	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"orderId": orderID.String(),
	}

	// Notify BUYER (seller approved their refund)
	info, err := h.insertNotificationWithPolicy(
		ctx,
		buyerID, notificationentity.UserActor(sellerID),
		notificationentity.TypeRefundApproved,
		orderID,
		data,
	)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert buyer notification failed: %w", err)
	}

	h.log.Debug("Refund approved notification created",
		zap.String("recipient_id", buyerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// handleRefundRejected processes refund.rejected events.
// Seller rejected refund -> Buyer gets notified.
func (h *NotificationEventHandler) handleRefundRejected(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p struct {
		RefundID string `json:"refund_id"`
		OrderID  string `json:"order_id"`
		BuyerID  string `json:"buyer_id"`
		SellerID string `json:"seller_id"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	orderID, err := uuid.Parse(p.OrderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid order_id: %w", err)
	}
	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}
	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"orderId": orderID.String(),
	}

	// Notify BUYER (seller rejected their refund)
	info, err := h.insertNotificationWithPolicy(
		ctx,
		buyerID, notificationentity.UserActor(sellerID),
		notificationentity.TypeRefundRejected,
		orderID,
		data,
	)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert buyer notification failed: %w", err)
	}

	h.log.Debug("Refund rejected notification created",
		zap.String("recipient_id", buyerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// handleOrderConfirmationExtended processes order.confirmation_extended events.
// Order confirmation extended -> Seller gets notified (buyer extended confirmation window).
func (h *NotificationEventHandler) handleOrderConfirmationExtended(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p OrderPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	orderID, err := uuid.Parse(p.OrderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid order_id: %w", err)
	}

	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"orderId": orderID.String(),
	}

	// Notify SELLER (buyer extended confirmation)
	info, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.UserActor(buyerID), notificationentity.TypeOrderConfirmationExtended, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order confirmation extended notification created",
		zap.String("recipient_id", sellerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// =============================================================================
// ORDER OVERDUE REMINDER HANDLERS - OVERDUE ENFORCEMENT CLOSURE
// =============================================================================

// OrderOverdueReminderPayload represents the payload for overdue reminder events.
type OrderOverdueReminderPayload struct {
	OrderID  string `json:"order_id"`
	BuyerID  string `json:"buyer_id"`
	SellerID string `json:"seller_id"`
	Tier     string `json:"tier"` // tier1, tier2, tier3
	DaysLate int    `json:"days_late"`
}

// =============================================================================
// MONEY FAILURE ADMIN NOTIFICATION HANDLERS
// =============================================================================

// handleMoneyRefundFailed processes money.refund_failed events.
// Fans out to all admins holding governance.alert.read so critical gateway
// refund failures are surfaced as notifications, not only as system_alert rows.
//
// No user notifications — this is admin-only. The existing
// RefundFailedAlertHandler (O1A) creates the system_alert row; this handler
// runs in fanout alongside it to provide push-capable admin notifications.
func (h *NotificationEventHandler) handleMoneyRefundFailed(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p struct {
		RefundID uuid.UUID `json:"refund_id"`
		OrderID  uuid.UUID `json:"order_id"`
		Amount   int64     `json:"amount"`
		Error    string    `json:"error"`
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	// EntityID: prefer refund_id, fall back to order_id.
	entityID := p.RefundID
	if entityID == uuid.Nil {
		entityID = p.OrderID
	}

	if h.capabilityLister == nil {
		h.log.Error("money.refund_failed: no capability lister — cannot fanout admin notification",
			zap.String("refund_id", p.RefundID.String()),
			zap.String("order_id", p.OrderID.String()),
		)
		return notificationInfo{}, fmt.Errorf("money.refund_failed: capability lister is not configured for refund %s", p.RefundID)
	}

	adminIDs, lErr := h.capabilityLister.ListUsersByCapability(ctx, "governance.alert.read")
	if lErr != nil {
		h.log.Error("money.refund_failed: failed to list admins by capability",
			zap.String("refund_id", p.RefundID.String()),
			zap.String("order_id", p.OrderID.String()),
			zap.String("capability", "governance.alert.read"),
			zap.Error(lErr),
		)
		return notificationInfo{}, fmt.Errorf("money.refund_failed: list admins by capability: %w", lErr)
	}

	if len(adminIDs) == 0 {
		h.log.Warn("money.refund_failed: no admins hold governance.alert.read",
			zap.String("refund_id", p.RefundID.String()),
			zap.String("order_id", p.OrderID.String()),
		)
		return notificationInfo{}, nil
	}

	data := map[string]interface{}{
		"refundId": p.RefundID.String(),
		"orderId":  p.OrderID.String(),
		"amount":   p.Amount,
		"error":    p.Error,
	}

	var lastInfo notificationInfo
	var delivered, failed int
	for _, adminID := range adminIDs {
		info, insertErr := h.insertNotificationWithAudience(
			ctx,
			adminID, notificationentity.SystemActor(), // gateway failure
			notificationentity.TypeMoneyRefundFailed,
			entityID,
			data,
			notificationentity.AudienceAdminAlert,
		)
		if insertErr != nil {
			failed++
			h.log.Error("money.refund_failed: admin fanout insert failed",
				zap.String("refund_id", p.RefundID.String()),
				zap.String("order_id", p.OrderID.String()),
				zap.String("admin_id", adminID.String()),
				zap.String("capability", "governance.alert.read"),
				zap.Error(insertErr),
			)
			continue
		}
		delivered++
		lastInfo = info
	}

	// Any admin fanout failure → return error so outbox retries.
	// Committed recipients are protected by the notification dedup key
	// on replay.
	if failed > 0 {
		return notificationInfo{}, fmt.Errorf("money.refund_failed: %d of %d admin fanout inserts failed for refund %s", failed, delivered+failed, p.RefundID)
	}

	return lastInfo, nil
}

// =============================================================================
// ORDER OVERDUE REMINDER NOTIFICATION HANDLERS
// =============================================================================

// handleOrderOverdueReminderSeller processes order.overdue_reminder.seller events.
// Notifies seller that an order has exceeded its ready_to_ship_by deadline.
func (h *NotificationEventHandler) handleOrderOverdueReminderSeller(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p OrderOverdueReminderPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	orderID, err := uuid.Parse(p.OrderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid order_id: %w", err)
	}

	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid seller_id: %w", err)
	}

	data := map[string]interface{}{
		"orderId":  orderID.String(),
		"tier":     p.Tier,
		"daysLate": p.DaysLate,
	}

	// Notify SELLER (system-initiated overdue alert)
	info, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.SystemActor(), notificationentity.TypeOrderOverdueReminderSeller, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order overdue reminder notification created for seller",
		zap.String("recipient_id", sellerID.String()),
		zap.String("order_id", orderID.String()),
		zap.String("tier", p.Tier),
		zap.Int("days_late", p.DaysLate),
	)

	return info, nil
}

// handleOrderOverdueReminderBuyer processes order.overdue_reminder.buyer events.
// Notifies buyer that their order is delayed beyond the ready_to_ship_by deadline.
func (h *NotificationEventHandler) handleOrderOverdueReminderBuyer(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p OrderOverdueReminderPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	orderID, err := uuid.Parse(p.OrderID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid order_id: %w", err)
	}

	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid buyer_id: %w", err)
	}

	data := map[string]interface{}{
		"orderId":  orderID.String(),
		"tier":     p.Tier,
		"daysLate": p.DaysLate,
	}

	// Notify BUYER (system-initiated overdue alert)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.SystemActor(), notificationentity.TypeOrderOverdueReminderBuyer, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order overdue reminder notification created for buyer",
		zap.String("recipient_id", buyerID.String()),
		zap.String("order_id", orderID.String()),
		zap.String("tier", p.Tier),
		zap.Int("days_late", p.DaysLate),
	)

	return info, nil
}

// =============================================================================
// MODERATION NOTIFICATION HANDLERS
// =============================================================================

// handleModerationContentRemoved processes moderation.post.removed events.
// Notifies the content owner that their content was removed due to moderation.
