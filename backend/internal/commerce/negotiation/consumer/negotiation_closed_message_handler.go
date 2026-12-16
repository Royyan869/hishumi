package consumer

// DOMAIN: Negotiation Event Consumer — durable system-message delivery.
//
// One negotiation.for_sale_closed_message outbox event represents exactly one
// closure notification obligation (one cancelled negotiation session). The
// obligation is created atomically with the session closure (Step 7C) and is
// processed here by the canonical outbox worker.
//
// DELIVERY CONTRACT:
//   - The handler returns nil only after the system message row is durably
//     committed (or was already committed by an earlier attempt).
//   - Any send failure returns an error, so the outbox worker applies its
//     canonical retry/backoff/dead-letter policy. The obligation row remains.
//   - The chat idempotency key is deterministic and derived from the
//     negotiation session, so replay never creates a second message.
//   - This handler NEVER mutates negotiation session state.

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	chatApp "github.com/hishumi/backend/internal/interaction/chat/application"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	"go.uber.org/zap"
)

// forSaleClosedNotificationType is the EXISTING canonical notification for a
// cancelled negotiation. It is used instead of chat_message because its dedupe
// identity is per session (entity_id = negotiation session), while chat_message
// dedupes per room + sender and can therefore suppress a closure notice that
// follows earlier chat activity in the same room.
const forSaleClosedNotificationType = "negotiation.cancelled"

// ForSaleClosedMessageSender delivers one persisted system message. The
// canonical implementation is *chatApp.Service.SendSystemMessage.
type ForSaleClosedMessageSender interface {
	SendSystemMessage(
		ctx context.Context,
		roomID uuid.UUID,
		senderID uuid.UUID,
		body string,
		idempotencyKey string,
		notification *chatApp.SystemMessageNotification,
	) error
}

// NegotiationClosedMessageHandler consumes
// negotiation.for_sale_closed_message delivery obligations.
type NegotiationClosedMessageHandler struct {
	sender ForSaleClosedMessageSender
	log    *zap.Logger
}

// NewNegotiationClosedMessageHandler creates the canonical delivery consumer.
func NewNegotiationClosedMessageHandler(
	sender ForSaleClosedMessageSender,
	log *zap.Logger,
) *NegotiationClosedMessageHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &NegotiationClosedMessageHandler{
		sender: sender,
		log:    log,
	}
}

// Handle adapts the handler to the outbox worker's EventHandler interface.
func (h *NegotiationClosedMessageHandler) Handle(
	ctx context.Context,
	event platformevent.OutboxEvent,
) error {
	if event.EventType != platformevents.EventNegotiationForSaleClosedMessage {
		return fmt.Errorf("unsupported negotiation closed-message event: %s", event.EventType)
	}
	if h.sender == nil {
		return fmt.Errorf("negotiation closed-message sender is not configured")
	}

	var payload forSaleClosedMessagePayload
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("failed to parse for-sale-closed message payload: %w", err)
	}

	negotiationID, err := uuid.Parse(payload.NegotiationID)
	if err != nil {
		return fmt.Errorf("invalid negotiation_id: %w", err)
	}
	roomID, err := uuid.Parse(payload.ChatRoomID)
	if err != nil {
		return fmt.Errorf("invalid chat_room_id: %w", err)
	}
	buyerID, err := uuid.Parse(payload.BuyerID)
	if err != nil {
		return fmt.Errorf("invalid buyer_id: %w", err)
	}
	senderID, err := uuid.Parse(payload.SellerID)
	if err != nil {
		return fmt.Errorf("invalid seller_id: %w", err)
	}
	if _, err := uuid.Parse(payload.ForSaleID); err != nil {
		return fmt.Errorf("invalid for_sale_id: %w", err)
	}
	if payload.Body == "" {
		return fmt.Errorf("for-sale-closed message body cannot be empty")
	}

	// Deterministic per obligation. The same session closure always resolves
	// to the same key, so chat_messages UNIQUE(sender_id, idempotency_key)
	// turns a replay into a no-op instead of a duplicate message.
	idempotencyKey := fmt.Sprintf("system.for_sale_closed.%s", negotiationID.String())

	// The canonical notification for a cancelled negotiation is addressed to
	// the BUYER. seller_id is deliberately omitted: the seller is the actor /
	// For Sale owner and must not receive a push for their own For Sale closure.
	// actor_id is omitted so the notification is truthfully system-caused.
	// entity_id for notification dedupe is the negotiation session.
	notificationPayload := map[string]string{
		"session_id":    negotiationID.String(),
		"chat_room_id":  roomID.String(),
		"buyer_id":      buyerID.String(),
		"resource_type": "for_sale",
		"resource_id":   payload.ForSaleID,
		"status":        "cancelled",
	}
	notification := &chatApp.SystemMessageNotification{
		EventType:      forSaleClosedNotificationType,
		Payload:        notificationPayload,
		IdempotencyKey: negotiationID.String(),
	}

	if err := h.sender.SendSystemMessage(ctx, roomID, senderID, payload.Body, idempotencyKey, notification); err != nil {
		return fmt.Errorf("failed to send for-sale-closed system message: %w", err)
	}

	h.log.Info("delivered for-sale-closed system message",
		zap.String("event_id", event.ID.String()),
		zap.String("negotiation_id", negotiationID.String()),
		zap.String("chat_room_id", roomID.String()),
		zap.String("for_sale_id", payload.ForSaleID),
		zap.String("reason", payload.Reason),
	)
	return nil
}
