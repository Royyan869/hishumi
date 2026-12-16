package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	notificationentity "github.com/hishumi/backend/internal/interaction/notification/entity"
	"go.uber.org/zap"
)

func (h *NotificationEventHandler) handleSupportTicketResolved(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p SupportTicketPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	ticketID, err := uuid.Parse(p.TicketID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid ticket_id: %w", err)
	}

	userID, err := uuid.Parse(p.UserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid user_id: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"ticketId":   p.TicketID,
		"chatRoomId": p.ChatRoomID,
	}

	// Notify USER (admin-resolved support ticket). The resolving agent is not
	// carried by the event payload yet, so the actor is the system.
	info, err := h.insertNotificationWithPolicy(ctx, userID, notificationentity.SystemActor(), notificationentity.TypeSupportTicketResolved, ticketID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleSupportTicketClosed processes support.ticket.closed events.
// Notifies the user that their support ticket has been closed.
func (h *NotificationEventHandler) handleSupportTicketClosed(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p SupportTicketPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	ticketID, err := uuid.Parse(p.TicketID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid ticket_id: %w", err)
	}

	userID, err := uuid.Parse(p.UserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid user_id: %w", err)
	}

	// Navigation data for mobile
	data := map[string]interface{}{
		"ticketId":   p.TicketID,
		"chatRoomId": p.ChatRoomID,
	}

	// Notify USER (support ticket closed). The closing agent is not carried by
	// the event payload yet, so the actor is the system.
	info, err := h.insertNotificationWithPolicy(ctx, userID, notificationentity.SystemActor(), notificationentity.TypeSupportTicketClosed, ticketID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleSupportTicketWaitingUser processes support.ticket_waiting_user events.
// Notifies the user that the assigned admin replied and is waiting for the
// user's response.
//
// ACTOR IDENTITY: the actor is the human agent who replied (payload admin_id).
// Legacy events without one are system-caused and still delivered; the same
// rule applies to support.ticket.user_responded (actor = the user).
func (h *NotificationEventHandler) handleSupportTicketWaitingUser(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p SupportTicketPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	ticketID, err := uuid.Parse(p.TicketID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid ticket_id: %w", err)
	}

	userID, err := uuid.Parse(p.UserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid user_id: %w", err)
	}

	// Actor = the agent who replied. Legacy events emitted before admin_id
	// was carried are system-caused and still delivered.
	actor := notificationentity.ParseUserActor(p.AdminID)

	// Navigation data for mobile
	data := map[string]interface{}{
		"ticketId":   p.TicketID,
		"chatRoomId": p.ChatRoomID,
	}

	// Notify USER (the agent is waiting for the user's reply).
	info, err := h.insertNotificationWithPolicy(ctx, userID, actor, notificationentity.TypeSupportTicketWaitingUser, ticketID, data)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}
	return info, nil
}

// handleSupportTicketUserResponded processes support.ticket.user_responded events.
// Notifies the assigned admin that the user has replied to their support ticket.
func (h *NotificationEventHandler) handleSupportTicketUserResponded(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p SupportTicketPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	ticketID, err := uuid.Parse(p.TicketID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid ticket_id: %w", err)
	}

	adminID, err := uuid.Parse(p.AdminID)
	if err != nil {
		// No admin assigned — skip notification
		return notificationInfo{}, nil
	}

	userID, err := uuid.Parse(p.UserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid user_id: %w", err)
	}

	// Navigation data for admin
	data := map[string]interface{}{
		"ticketId":   p.TicketID,
		"chatRoomId": p.ChatRoomID,
	}

	// Notify admin (user replied to their ticket); the user is the actor.
	info, err := h.insertNotificationWithAudience(ctx, adminID, notificationentity.UserActor(userID), notificationentity.TypeSupportTicketUserResponded, ticketID, data, notificationentity.AudienceAdminWork)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("insert notification failed: %w", err)
	}

	return info, nil
}

// handleSupportTicketCreated processes support.ticket.created events.
// If an admin is assigned, notifies that admin directly.
// If unassigned, fans out to admins holding BOTH support.ticket.read and
// support.ticket.claim (Phase 2B: recipients must be able to open the ticket).
func (h *NotificationEventHandler) handleSupportTicketCreated(ctx context.Context, payload []byte) (notificationInfo, error) {
	var p SupportTicketPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return notificationInfo{}, fmt.Errorf("unmarshal payload failed: %w", err)
	}

	ticketID, err := uuid.Parse(p.TicketID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid ticket_id: %w", err)
	}

	userID, err := uuid.Parse(p.UserID)
	if err != nil {
		return notificationInfo{}, fmt.Errorf("invalid user_id: %w", err)
	}

	data := map[string]interface{}{
		"ticketId":   p.TicketID,
		"chatRoomId": p.ChatRoomID,
	}

	// If an admin is assigned, notify them via policy-based insertion.
	if p.AdminID != "" {
		adminID, aErr := uuid.Parse(p.AdminID)
		if aErr == nil {
			return h.insertNotificationWithAudience(
				ctx,
				adminID, notificationentity.UserActor(userID),
				notificationentity.TypeSupportTicketCreated,
				ticketID,
				data,
				notificationentity.AudienceAdminWork,
			)
		}
	}

	// No assigned admin — fanout to admins holding BOTH support.ticket.read
	// AND support.ticket.claim (Phase 2B recipient correction: a claim-only
	// admin cannot open the ticket list/detail, so they must not be nudged).
	// The lister is required: without it the ticket would be silently
	// dropped, so return an error for outbox retry/DLQ instead.
	adminIDs, err := h.listIntersectionAdmins(ctx, "support.ticket.created",
		"support.ticket.read", "support.ticket.claim")
	if err != nil {
		return notificationInfo{}, err
	}

	if len(adminIDs) == 0 {
		// Legitimate zero-recipient ACK: the ticket stays visible and
		// claimable in GET /admin/support/tickets; only the nudge is skipped.
		h.log.Warn("support.ticket.created: no admins hold both support.ticket.read and support.ticket.claim",
			zap.String("ticket_id", p.TicketID),
		)
		return notificationInfo{}, nil
	}

	// Fanout: one notification per admin. insertNotificationWithPolicy handles
	// policy (account status, blocks) per recipient. DISTINCT in the repository
	// query guarantees no duplicate capabilities produce duplicate notifications.
	var lastInfo notificationInfo
	var delivered, failed int
	for _, adminID := range adminIDs {
		info, insertErr := h.insertNotificationWithAudience(
			ctx,
			adminID, notificationentity.UserActor(userID),
			notificationentity.TypeSupportTicketCreated,
			ticketID,
			data,
			notificationentity.AudienceAdminWork,
		)
		if insertErr != nil {
			failed++
			h.log.Error("support.ticket.created: fanout insert failed",
				zap.String("ticket_id", p.TicketID),
				zap.String("admin_id", adminID.String()),
				zap.String("capability", "support.ticket.read+support.ticket.claim"),
				zap.Error(insertErr),
			)
			// Continue fanout — partial delivery is better than none.
			continue
		}
		delivered++
		lastInfo = info
	}

	// Any fanout failure → return error so outbox retries the event.
	// Committed recipients are protected by the notification dedup key
	// on replay.
	if failed > 0 {
		return notificationInfo{}, fmt.Errorf("support.ticket.created: %d of %d fanout inserts failed for ticket %s", failed, delivered+failed, p.TicketID)
	}

	return lastInfo, nil
}

// =============================================================================
// NEGOTIATION NOTIFICATION HANDLERS
// =============================================================================

// handleNegotiationStarted processes negotiation.started events.
// Notifies the seller that a buyer has started a negotiation.
//
// P2-A FIX: The negotiation.started outbox event is emitted before the chat consumer
// creates the room, so chat_room_id is absent from the payload. We enrich it here via
// a fail-soft DB lookup — notification is always delivered; deeplink is best-effort.
