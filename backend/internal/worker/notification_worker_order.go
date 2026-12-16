package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"go.uber.org/zap"
)

func (h *NotificationEventHandler) handleOrderCreated(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	// Navigation data for mobile - includes order ID for navigation
	data := map[string]interface{}{
		"orderId": orderID.String(),
	}

	// Notify SELLER: "Order Baru" - new order to fulfill (primary: returned for push dispatch)
	sellerInfo, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.UserActor(buyerID), notificationentity.TypeOrderCreated, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert seller notification failed: %w", err)
	}

	// Notify BUYER: "Pesanan Berhasil Dibuat" - order confirmation (non-blocking)
	buyerInfo, bErr := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.UserActor(buyerID), notificationentity.TypeOrderCreatedBuyer, orderID, data)
	if bErr != nil {
		h.log.Warn("Failed to create buyer notification for order created", zap.Error(bErr))
	} else if h.pushSender != nil && buyerInfo.inserted && buyerInfo.allowPush {
		go h.sendPushAsync(context.Background(), buyerInfo)
	}

	h.log.Debug("Order created notifications created",
		zap.String("order_id", orderID.String()),
	)

	// Return seller info for push dispatch in Handle()
	return sellerInfo, nil
}

// handleOrderPaid processes order.paid events.
// Buyer paid -> Both buyer and seller get notified.
// Seller: "Siap Dikirim" (prepare to ship)
// Buyer: "Pembayaran Berhasil" (payment confirmation - trust moment)
func (h *NotificationEventHandler) handleOrderPaid(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	// Notify SELLER: "Siap Dikirim" - payment received, prepare to ship (primary: returned for push dispatch)
	sellerInfo, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.UserActor(buyerID), notificationentity.TypeOrderPaid, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert seller notification failed: %w", err)
	}

	// Notify BUYER: "Pembayaran Berhasil" - payment confirmation (non-blocking)
	buyerInfo, bErr := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.UserActor(buyerID), notificationentity.TypeOrderPaidBuyer, orderID, data)
	if bErr != nil {
		h.log.Warn("Failed to create buyer notification for order paid", zap.Error(bErr))
	} else if h.pushSender != nil && buyerInfo.inserted && buyerInfo.allowPush {
		go h.sendPushAsync(context.Background(), buyerInfo)
	}

	h.log.Debug("Order paid notifications created",
		zap.String("order_id", orderID.String()),
	)

	// Return seller info for push dispatch in Handle()
	return sellerInfo, nil
}

// handleOrderShipped processes order.shipped events.
// Seller shipped -> Buyer gets notified to expect delivery.
func (h *NotificationEventHandler) handleOrderShipped(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	// Notify BUYER (seller shipped the item)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.UserActor(sellerID), notificationentity.TypeOrderShipped, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order shipped notification created",
		zap.String("recipient_id", buyerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// handleOrderCompleted processes order.completed events.
// Order completed -> Both buyer and seller get notified.
func (h *NotificationEventHandler) handleOrderCompleted(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	// Notify SELLER (escrow released, payment completed — primary: returned for push dispatch)
	sellerInfo, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.UserActor(buyerID), notificationentity.TypeOrderCompleted, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert seller notification failed: %w", err)
	}

	// Notify BUYER (order successfully completed — non-blocking, push triggered inline)
	// NOTE: buyer push was previously missing; this migration restores the correct behavior.
	buyerInfo, bErr := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.UserActor(sellerID), notificationentity.TypeOrderCompleted, orderID, data)
	if bErr != nil {
		h.log.Warn("Failed to create buyer notification for completed", zap.Error(bErr))
	} else if h.pushSender != nil && buyerInfo.inserted && buyerInfo.allowPush {
		go h.sendPushAsync(context.Background(), buyerInfo)
	}

	h.log.Debug("Order completed notifications created",
		zap.String("order_id", orderID.String()),
	)

	// Return seller info for push dispatch in Handle()
	return sellerInfo, nil
}

// handleOrderCancelled processes order.cancelled events.
// Buyer cancelled -> Seller gets notified.
func (h *NotificationEventHandler) handleOrderCancelled(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	// Notify SELLER (buyer cancelled the order)
	info, err := h.insertNotificationWithPolicy(ctx, sellerID, notificationentity.UserActor(buyerID), notificationentity.TypeOrderCancelled, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order cancelled notification created",
		zap.String("recipient_id", sellerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// handleOrderCancelledTimeout processes order.cancelled_timeout events.
// Shipment deadline exceeded -> Both buyer and seller get notified.
// Uses insertNotificationWithPolicy for governance compliance.
func (h *NotificationEventHandler) handleOrderCancelledTimeout(ctx context.Context, payload []byte) (notificationInfo, error) {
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
		"reason":  "timeout",
	}

	// Notify SELLER (shipment deadline exceeded — seller failed to ship)
	sellerInfo, sErr := h.insertNotificationWithPolicy(
		ctx,
		sellerID, notificationentity.SystemActor(), // worker timer
		"order.cancelled_timeout",
		orderID,
		data,
	)
	if sErr != nil {
		h.log.Error("Failed to insert seller cancelled_timeout notification",
			zap.String("order_id", orderID.String()),
			zap.Error(sErr),
		)
		// Continue to buyer notification even if seller notification fails
	}

	// Notify BUYER (their order was auto-cancelled)
	buyerInfo, bErr := h.insertNotificationWithPolicy(
		ctx,
		buyerID, notificationentity.SystemActor(), // worker timer
		"order.cancelled_timeout",
		orderID,
		data,
	)
	if bErr != nil {
		h.log.Error("Failed to insert buyer cancelled_timeout notification",
			zap.String("order_id", orderID.String()),
			zap.Error(bErr),
		)
	}

	// Any obligated recipient insert failure must retry.
	if sErr != nil || bErr != nil {
		if sErr != nil && bErr != nil {
			return notificationInfo{}, fmt.Errorf("order.cancelled_timeout: seller insert failed: %v; buyer insert failed: %w", sErr, bErr)
		}
		if sErr != nil {
			return notificationInfo{}, fmt.Errorf("order.cancelled_timeout: seller insert failed: %w", sErr)
		}
		return notificationInfo{}, fmt.Errorf("order.cancelled_timeout: buyer insert failed: %w", bErr)
	}

	h.log.Debug("Order cancelled_timeout notifications created",
		zap.String("order_id", orderID.String()),
		zap.String("buyer_id", buyerID.String()),
		zap.String("seller_id", sellerID.String()),
	)

	// Keep push dispatch path stable: primary return remains buyer when inserted,
	// otherwise fall back to seller so fresh inserted secondary can still push.
	if buyerInfo.inserted {
		return buyerInfo, nil
	}
	return sellerInfo, nil
}

// handleOrderExpired processes order.expired events.
// Payment expired -> Buyer gets notified.
func (h *NotificationEventHandler) handleOrderExpired(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	data := map[string]interface{}{
		"orderId": orderID.String(),
	}

	// Notify BUYER (payment window expired — system-initiated)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.SystemActor(), notificationentity.TypeOrderExpired, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order expired notification created",
		zap.String("recipient_id", buyerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// handleOrderRefunded processes order.refunded events.
// Order refunded -> Buyer gets notified.
func (h *NotificationEventHandler) handleOrderRefunded(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	// Notify BUYER (order refunded — actor is seller)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.UserActor(sellerID), notificationentity.TypeOrderRefunded, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order refunded notification created",
		zap.String("recipient_id", buyerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}

// handleOrderPartiallyRefunded processes order.partially_refunded events.
// Order partially refunded -> Buyer gets notified.
func (h *NotificationEventHandler) handleOrderPartiallyRefunded(ctx context.Context, payload []byte) (notificationInfo, error) {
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

	// Notify BUYER (partial refund processed — actor is seller)
	info, err := h.insertNotificationWithPolicy(ctx, buyerID, notificationentity.UserActor(sellerID), notificationentity.TypeOrderPartiallyRefunded, orderID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	h.log.Debug("Order partially refunded notification created",
		zap.String("recipient_id", buyerID.String()),
		zap.String("order_id", orderID.String()),
	)

	return info, nil
}
