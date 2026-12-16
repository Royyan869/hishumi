package realtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/governance/evaluator"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/identity/auth"
	"go.uber.org/zap"
)

// orderTransitionOutboxPayload is the subset of ANY order lifecycle outbox
// payload used for realtime
// routing. Financial, escrow and shipping fields are deliberately ignored and
// never forwarded to the WebSocket.
type orderTransitionOutboxPayload struct {
	OrderID  string `json:"order_id"`
	BuyerID  string `json:"buyer_id"`
	SellerID string `json:"seller_id"`
	Status   string `json:"status"`
}

// auctionStateOutboxPayload is the subset of an auction outbox payload used
// for realtime recipient routing. audience_user_ids is server-written delivery
// metadata. No bidder identity, amount, or settlement data is ever forwarded
// to the WebSocket frame.
type auctionStateOutboxPayload struct {
	AuctionID       string   `json:"auction_id"`
	SellerID        string   `json:"seller_id"`
	AudienceUserIDs []string `json:"audience_user_ids,omitempty"`
}

type parsedAuctionRoute struct {
	auctionID  uuid.UUID
	recipients []uuid.UUID
}

type parsedOrderTransitionRoute struct {
	orderID  uuid.UUID
	buyerID  uuid.UUID
	sellerID uuid.UUID
	status   string
}

// Dispatcher converts outbox events to minimal realtime signals and delivers
// them to governance-passing subscribers only.
//
// RESPONSIBILITIES:
// - Deserialize outbox payload
// - Construct fresh per-subscriber ViewerContext inputs at broadcast time
// - Filter subscribers through EvaluateWSBroadcast before delivery
// - Send minimal room-message envelope for message events
// - Send room-summary envelope for room-list events
//
// CONSTRAINTS per ADR-005:
// - No all-subscriber blind fanout
// - Broadcast-time lifecycle is always fresh (never reuse subscribe-time state)
// - No message payload in WS frame; client re-fetches via REST
// - Room-list events are user-targeted and never fan out to unrelated users
// - Evaluator performs no IO; Dispatcher hydrates lifecycle inputs
type Dispatcher struct {
	hub           *Hub
	statusChecker auth.AccountStatusChecker
	log           *zap.Logger
}

// NewDispatcher creates a new Dispatcher instance.
func NewDispatcher(hub *Hub, statusChecker auth.AccountStatusChecker, log *zap.Logger) *Dispatcher {
	if log == nil {
		log = zap.NewNop()
	}
	return &Dispatcher{
		hub:           hub,
		statusChecker: statusChecker,
		log:           log,
	}
}

// Dispatch processes an outbox event and delivers to governance-passing subscribers.
//
// Per-subscriber governance filter (CHAT-3 invariant):
//  1. Fetch fresh account_status for the subscriber from DB
//  2. Coarsen to PublicLifecycleState
//  3. EvaluateWSBroadcast → ALLOW or DROP
//  4. Deliver minimal envelope only on ALLOW
//
// The filter is IO-bound and called outside the hub lock. Stale subscribe-time
// lifecycle MUST NOT be trusted here (ADR-005).
func (d *Dispatcher) Dispatch(ctx context.Context, eventID uuid.UUID, eventType string, payload []byte) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if eventType == EventTypeChatRoomCreated || eventType == EventTypeChatRoomUpdated {
		recipientID, roomPayload, err := d.resolveRoomEventRoute(payload)
		if err != nil {
			return err
		}

		serverMsg := marshalChatRoomSignal(eventID.String(), eventType, roomPayload)
		d.hub.BroadcastToUserFiltered(recipientID, serverMsg, func(userID uuid.UUID) bool {
			status, err := d.statusChecker.GetStatus(ctx, userID)
			if err != nil {
				d.log.Debug("Lifecycle check failed for user-targeted subscriber, dropping broadcast delivery",
					zap.String("user_id", userID.String()),
					zap.String("room_id", roomPayload.RoomID),
					zap.Error(err),
				)
				return false
			}
			lifecycle := viewercontext.CoarsenLifecycle(status, false)
			decision := evaluator.EvaluateWSBroadcast(lifecycle)
			return decision == evaluator.WSBroadcastAllow
		})

		d.log.Debug("Room event dispatched with per-user governance filter",
			zap.String("event_type", eventType),
			zap.String("recipient_id", recipientID.String()),
			zap.String("room_id", roomPayload.RoomID),
		)

		return nil
	}

	if eventType == EventTypeNotificationCreated || eventType == EventTypeNotificationUpdated {
		parsed, err := d.resolveNotificationEventRoute(eventType, payload)
		if err != nil {
			return err
		}

		var serverMsg []byte
		if eventType == EventTypeNotificationUpdated {
			serverMsg = marshalNotificationUpdated(eventID.String(), parsed.unreadCount)
		} else {
			serverMsg = marshalNotificationCreated(eventID.String(), parsed.notificationID, parsed.notifyType, parsed.unreadCount)
		}

		d.hub.BroadcastToUserFiltered(parsed.recipientID, serverMsg, func(userID uuid.UUID) bool {
			status, err := d.statusChecker.GetStatus(ctx, userID)
			if err != nil {
				d.log.Debug("Lifecycle check failed for notification subscriber, dropping broadcast delivery",
					zap.String("user_id", userID.String()),
					zap.String("event_type", eventType),
					zap.Error(err),
				)
				return false
			}
			lifecycle := viewercontext.CoarsenLifecycle(status, false)
			decision := evaluator.EvaluateWSBroadcast(lifecycle)
			return decision == evaluator.WSBroadcastAllow
		})

		d.log.Debug("Notification event dispatched with per-user governance filter",
			zap.String("event_type", eventType),
			zap.String("recipient_id", parsed.recipientID.String()),
		)

		return nil
	}

	if IsOrderLifecycleEvent(eventType) {
		parsed, err := d.resolveOrderTransitionRoute(eventType, payload)
		if err != nil {
			return err
		}

		serverMsg := marshalOrderUpdated(eventID.String(), parsed.orderID, parsed.status)
		seen := make(map[uuid.UUID]struct{}, 2)
		for _, recipientID := range []uuid.UUID{parsed.buyerID, parsed.sellerID} {
			if _, duplicate := seen[recipientID]; duplicate {
				continue
			}
			seen[recipientID] = struct{}{}

			d.hub.BroadcastToUserFiltered(recipientID, serverMsg, func(userID uuid.UUID) bool {
				status, err := d.statusChecker.GetStatus(ctx, userID)
				if err != nil {
					d.log.Debug("Lifecycle check failed for order subscriber, dropping broadcast delivery",
						zap.String("user_id", userID.String()),
						zap.String("order_id", parsed.orderID.String()),
						zap.Error(err),
					)
					return false
				}
				lifecycle := viewercontext.CoarsenLifecycle(status, false)
				decision := evaluator.EvaluateWSBroadcast(lifecycle)
				return decision == evaluator.WSBroadcastAllow
			})
		}

		d.log.Debug("Order transition event dispatched to buyer and seller",
			zap.String("event_type", eventType),
			zap.String("order_id", parsed.orderID.String()),
			zap.String("buyer_id", parsed.buyerID.String()),
			zap.String("seller_id", parsed.sellerID.String()),
		)
		return nil
	}

	if eventType == EventTypeAuctionBidUpdated ||
		eventType == EventTypeAuctionEnded ||
		eventType == EventTypeAuctionWaitingSettlement {
		parsed, err := d.resolveAuctionRoute(eventType, payload)
		if err != nil {
			return err
		}

		serverMsg := marshalAuctionChanged(eventID.String(), eventType, parsed.auctionID)
		for _, recipientID := range parsed.recipients {
			d.hub.BroadcastToUserFiltered(recipientID, serverMsg, func(userID uuid.UUID) bool {
				status, err := d.statusChecker.GetStatus(ctx, userID)
				if err != nil {
					d.log.Debug("Lifecycle check failed for auction subscriber, dropping broadcast delivery",
						zap.String("user_id", userID.String()),
						zap.String("auction_id", parsed.auctionID.String()),
						zap.String("event_type", eventType),
						zap.Error(err),
					)
					return false
				}
				lifecycle := viewercontext.CoarsenLifecycle(status, false)
				decision := evaluator.EvaluateWSBroadcast(lifecycle)
				return decision == evaluator.WSBroadcastAllow
			})
		}

		d.log.Debug("Auction state event dispatched to server-resolved participants",
			zap.String("event_type", eventType),
			zap.String("auction_id", parsed.auctionID.String()),
			zap.Int("recipient_count", len(parsed.recipients)),
		)
		return nil
	}

	if IsSocialEngagementEvent(eventType) {
		parsed, err := resolveSocialEngagementRoute(eventType, payload)
		if err != nil {
			return err
		}
		d.broadcastToUsers(
			ctx,
			parsed.recipients,
			marshalPostEngagementChanged(eventID.String(), parsed.postID),
		)
		d.log.Debug("Social engagement event dispatched to targeted users",
			zap.String("event_type", eventType),
			zap.String("post_id", parsed.postID.String()),
			zap.Int("recipient_count", len(parsed.recipients)),
		)
		return nil
	}

	if IsSocialGraphEvent(eventType) {
		parsed, err := resolveSocialGraphRoute(eventType, payload)
		if err != nil {
			return err
		}
		d.broadcastToUsers(
			ctx,
			[]uuid.UUID{parsed.userID, parsed.actorID},
			marshalUserGraphChanged(eventID.String(), parsed.userID, parsed.actorID, parsed.action),
		)
		d.log.Debug("Social graph event dispatched to both users",
			zap.String("event_type", eventType),
			zap.String("user_id", parsed.userID.String()),
			zap.String("actor_id", parsed.actorID.String()),
		)
		return nil
	}

	// EFFECT SAFETY: the canonical outbox consumer registers this dispatcher
	// only for the event types that carry a WebSocket effect
	// (realtime.DeliveredEventTypes). An unknown type here means the catalog
	// and this dispatcher are out of sync. Failing loudly routes the event
	// through the canonical retry/backoff path instead of silently marking it
	// delivered.
	return fmt.Errorf("realtime dispatcher has no delivery for owned event type %q", eventType)
}

// broadcastToUsers delivers one user-targeted frame to a deduplicated recipient
// set, applying the SAME fresh per-user lifecycle governance as every other
// delivery path.
func (d *Dispatcher) broadcastToUsers(ctx context.Context, recipients []uuid.UUID, payload []byte) {
	seen := make(map[uuid.UUID]struct{}, len(recipients))
	for _, recipientID := range recipients {
		if recipientID == uuid.Nil {
			continue
		}
		if _, duplicate := seen[recipientID]; duplicate {
			continue
		}
		seen[recipientID] = struct{}{}

		d.hub.BroadcastToUserFiltered(recipientID, payload, func(userID uuid.UUID) bool {
			status, err := d.statusChecker.GetStatus(ctx, userID)
			if err != nil {
				d.log.Debug("Lifecycle check failed for targeted subscriber, dropping broadcast delivery",
					zap.String("user_id", userID.String()),
					zap.Error(err),
				)
				return false
			}
			lifecycle := viewercontext.CoarsenLifecycle(status, false)
			return evaluator.EvaluateWSBroadcast(lifecycle) == evaluator.WSBroadcastAllow
		})
	}
}

func marshalChatRoomSignal(eventID, eventType string, payload ChatRoomSummaryPayload) []byte {
	switch eventType {
	case EventTypeChatRoomCreated:
		return marshalChatRoomCreated(eventID, payload)
	default:
		return marshalChatRoomUpdated(eventID, payload)
	}
}

type roomEventRecipientPayload struct {
	RecipientID string `json:"recipient_id"`
}

// notificationCreatedOutboxPayload is the outbox payload shape written by the
// notification worker in the same transaction as the notification INSERT
// (created) and by the mutation emitter in the same transaction as a
// notification-state mutation (updated).
type notificationCreatedOutboxPayload struct {
	RecipientID    string `json:"recipient_id"`
	NotificationID string `json:"notification_id"`
	Type           string `json:"type"`
	UnreadCount    int    `json:"unread_count"`
}

type parsedNotificationRoute struct {
	recipientID    uuid.UUID
	notificationID uuid.UUID
	notifyType     string
	unreadCount    int
}

// resolveOrderTransitionRoute derives routing only from the server-written
// outbox payload. The client never supplies buyer/seller identity. Financial
// and shipping fields in the outbox payload are ignored; the WS frame carries
// only the order id and status hint.
func (d *Dispatcher) resolveOrderTransitionRoute(eventType string, payload []byte) (parsedOrderTransitionRoute, error) {
	var p orderTransitionOutboxPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return parsedOrderTransitionRoute{}, fmt.Errorf("failed to parse %s payload: %w", eventType, err)
	}

	orderID, err := uuid.Parse(p.OrderID)
	if err != nil || orderID == uuid.Nil {
		return parsedOrderTransitionRoute{}, fmt.Errorf("%s requires a valid order_id", eventType)
	}
	buyerID, err := uuid.Parse(p.BuyerID)
	if err != nil || buyerID == uuid.Nil {
		return parsedOrderTransitionRoute{}, fmt.Errorf("%s requires a valid buyer_id", eventType)
	}
	sellerID, err := uuid.Parse(p.SellerID)
	if err != nil || sellerID == uuid.Nil {
		return parsedOrderTransitionRoute{}, fmt.Errorf("%s requires a valid seller_id", eventType)
	}

	status := p.Status
	if status == "" {
		status = strings.TrimPrefix(eventType, "order.")
	}
	return parsedOrderTransitionRoute{
		orderID:  orderID,
		buyerID:  buyerID,
		sellerID: sellerID,
		status:   status,
	}, nil
}

// resolveAuctionRoute derives the delivery audience only from the server-written
// outbox payload. The seller is always included; audience_user_ids is the
// canonical producer-resolved participant set. No bidder is inferred from a
// client payload or from winner comparisons.
func (d *Dispatcher) resolveAuctionRoute(eventType string, payload []byte) (parsedAuctionRoute, error) {
	var p auctionStateOutboxPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return parsedAuctionRoute{}, fmt.Errorf("failed to parse %s payload: %w", eventType, err)
	}

	auctionID, err := uuid.Parse(p.AuctionID)
	if err != nil || auctionID == uuid.Nil {
		return parsedAuctionRoute{}, fmt.Errorf("%s requires a valid auction_id", eventType)
	}

	seen := make(map[uuid.UUID]struct{}, 4)
	recipients := make([]uuid.UUID, 0, 4)
	add := func(raw string) error {
		if raw == "" {
			return nil
		}
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return fmt.Errorf("%s contains an invalid recipient id", eventType)
		}
		if _, duplicate := seen[id]; duplicate {
			return nil
		}
		seen[id] = struct{}{}
		recipients = append(recipients, id)
		return nil
	}

	if p.SellerID == "" {
		return parsedAuctionRoute{}, fmt.Errorf("%s requires a valid seller_id", eventType)
	}
	if err := add(p.SellerID); err != nil {
		return parsedAuctionRoute{}, err
	}

	for _, raw := range p.AudienceUserIDs {
		if err := add(raw); err != nil {
			return parsedAuctionRoute{}, err
		}
	}

	return parsedAuctionRoute{auctionID: auctionID, recipients: recipients}, nil
}

// socialEngagementOutboxPayload is the union of the social-engagement outbox
// payload shapes. Every field is server-written; the client never supplies a
// recipient.
type socialEngagementOutboxPayload struct {
	PostID         string `json:"post_id"`
	RecipientID    string `json:"recipient_id"`
	ActorID        string `json:"actor_id"`
	AuthorID       string `json:"author_id"`
	ParentAuthorID string `json:"parent_author_id"`
}

type parsedSocialEngagementRoute struct {
	postID     uuid.UUID
	recipients []uuid.UUID
}

// resolveSocialEngagementRoute derives the post identity and the targeted
// engagement audience (post owner, actor, reply target) from the server-written
// outbox payload. No viewer enumeration happens here: feed viewers are not
// targeted and refresh on open/pull.
func resolveSocialEngagementRoute(eventType string, payload []byte) (parsedSocialEngagementRoute, error) {
	var p socialEngagementOutboxPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return parsedSocialEngagementRoute{}, fmt.Errorf("failed to parse %s payload: %w", eventType, err)
	}

	postID, err := uuid.Parse(p.PostID)
	if err != nil || postID == uuid.Nil {
		return parsedSocialEngagementRoute{}, fmt.Errorf("%s requires a valid post_id", eventType)
	}

	seen := make(map[uuid.UUID]struct{}, 4)
	recipients := make([]uuid.UUID, 0, 4)
	add := func(raw string) error {
		if raw == "" {
			return nil
		}
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return fmt.Errorf("%s contains an invalid recipient id", eventType)
		}
		if _, duplicate := seen[id]; duplicate {
			return nil
		}
		seen[id] = struct{}{}
		recipients = append(recipients, id)
		return nil
	}
	for _, raw := range []string{p.RecipientID, p.ActorID, p.AuthorID, p.ParentAuthorID} {
		if err := add(raw); err != nil {
			return parsedSocialEngagementRoute{}, err
		}
	}
	if len(recipients) == 0 {
		return parsedSocialEngagementRoute{}, fmt.Errorf("%s requires at least one recipient", eventType)
	}

	return parsedSocialEngagementRoute{postID: postID, recipients: recipients}, nil
}

type socialGraphOutboxPayload struct {
	ActorID     string `json:"actor_id"`
	RecipientID string `json:"recipient_id"`
}

type parsedSocialGraphRoute struct {
	userID  uuid.UUID
	actorID uuid.UUID
	action  string
}

// resolveSocialGraphRoute derives both users in a graph change. The frame is
// delivered to BOTH so each side re-reads its canonical follow stats/lists.
func resolveSocialGraphRoute(eventType string, payload []byte) (parsedSocialGraphRoute, error) {
	var p socialGraphOutboxPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return parsedSocialGraphRoute{}, fmt.Errorf("failed to parse %s payload: %w", eventType, err)
	}

	actorID, err := uuid.Parse(p.ActorID)
	if err != nil || actorID == uuid.Nil {
		return parsedSocialGraphRoute{}, fmt.Errorf("%s requires a valid actor_id", eventType)
	}
	userID, err := uuid.Parse(p.RecipientID)
	if err != nil || userID == uuid.Nil {
		return parsedSocialGraphRoute{}, fmt.Errorf("%s requires a valid recipient_id", eventType)
	}

	return parsedSocialGraphRoute{
		userID:  userID,
		actorID: actorID,
		action:  strings.TrimPrefix(eventType, "user."),
	}, nil
}

func (d *Dispatcher) resolveNotificationEventRoute(eventType string, payload []byte) (parsedNotificationRoute, error) {
	var p notificationCreatedOutboxPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return parsedNotificationRoute{}, fmt.Errorf("failed to parse notification payload: %w", err)
	}
	if p.RecipientID == "" {
		return parsedNotificationRoute{}, fmt.Errorf("recipient_id is required")
	}
	recipientID, err := uuid.Parse(p.RecipientID)
	if err != nil {
		return parsedNotificationRoute{}, fmt.Errorf("invalid recipient_id: %w", err)
	}
	if p.UnreadCount < 0 {
		return parsedNotificationRoute{}, fmt.Errorf("unread_count must be non-negative")
	}
	parsed := parsedNotificationRoute{
		recipientID: recipientID,
		notifyType:  p.Type,
		unreadCount: p.UnreadCount,
	}
	// The created event identifies the new row; the updated event is a
	// user-level state-change signal and deliberately carries no row identity.
	if eventType == EventTypeNotificationCreated {
		if p.NotificationID == "" {
			return parsedNotificationRoute{}, fmt.Errorf("notification_id is required")
		}
		notificationID, err := uuid.Parse(p.NotificationID)
		if err != nil {
			return parsedNotificationRoute{}, fmt.Errorf("invalid notification_id: %w", err)
		}
		parsed.notificationID = notificationID
	}
	return parsed, nil
}

func (d *Dispatcher) resolveRoomEventRoute(payload []byte) (uuid.UUID, ChatRoomSummaryPayload, error) {
	var recipient roomEventRecipientPayload
	if err := json.Unmarshal(payload, &recipient); err != nil {
		return uuid.Nil, ChatRoomSummaryPayload{}, fmt.Errorf("failed to parse room payload recipient: %w", err)
	}
	if recipient.RecipientID == "" {
		return uuid.Nil, ChatRoomSummaryPayload{}, fmt.Errorf("recipient_id is required")
	}
	recipientID, err := uuid.Parse(recipient.RecipientID)
	if err != nil {
		return uuid.Nil, ChatRoomSummaryPayload{}, fmt.Errorf("invalid recipient_id: %w", err)
	}

	var roomPayload ChatRoomSummaryPayload
	if err := json.Unmarshal(payload, &roomPayload); err != nil {
		return uuid.Nil, ChatRoomSummaryPayload{}, fmt.Errorf("failed to parse room payload: %w", err)
	}
	if roomPayload.RoomID == "" {
		return uuid.Nil, ChatRoomSummaryPayload{}, fmt.Errorf("room_id is required")
	}

	return recipientID, roomPayload, nil
}
