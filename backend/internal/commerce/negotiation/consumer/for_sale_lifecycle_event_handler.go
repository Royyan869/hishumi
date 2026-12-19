package consumer

// DOMAIN: Negotiation Event Consumer
//
// CANONICAL FOR SALE-UNAVAILABLE LIFECYCLE (owner decision, Step 7A):
// when a For Sale becomes unavailable — sold OR withdrawn — every
// negotiation that can no longer continue is closed by the SAME rule:
//
//   - active   AND order_id IS NULL       -> cancelled
//   - accepted AND order_id IS NULL       -> cancelled
//   - ANY session WITH order_id           -> preserved (order is settled truth)
//   - cancelled / expired (terminal)      -> preserved
//
// A listing restored by moderation never reopens old sessions: closure is
// terminal, so a later negotiation must start a new session.
//
// DURABLE DELIVERY (Step 7C): the closure transaction ALSO records one
// delivery obligation per session it actually cancelled. The obligation is an
// outbox row (negotiation.for_sale_closed_message.<session_id>) inserted in the
// SAME transaction as the status update. The outbox row is the durable
// authority for message delivery; a separate canonical outbox consumer sends
// the system message. This handler never sends chat messages itself, so a
// crash between closure and message creation cannot lose the obligation, and
// event redelivery cannot reopen or re-notify a terminal session.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"

	"github.com/google/uuid"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsaleImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	negotiationEntity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationImpl "github.com/hishumi/backend/internal/commerce/negotiation/infrastructure/repository"
	negotiationRepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	platformevents "github.com/hishumi/backend/internal/platform/events"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// DeliveryObligationRecorder records the durable system-message obligation for
// a session that the closure transaction actually cancelled. Implementations
// MUST write inside the caller's transaction so closure and obligation commit
// (or roll back) together.
type DeliveryObligationRecorder interface {
	RecordForSaleClosedMessage(
		ctx context.Context,
		tx db.Tx,
		session *negotiationEntity.NegotiationSession,
		reason string,
	) error
}

// forSaleClosedMessagePayload is the durable payload of one delivery
// obligation. It carries everything the message consumer needs; it never
// depends on the negotiation session still being readable.
type forSaleClosedMessagePayload struct {
	NegotiationID string `json:"negotiation_id"`
	ChatRoomID    string `json:"chat_room_id"`
	BuyerID       string `json:"buyer_id"`
	SellerID      string `json:"seller_id"`
	ForSaleID     string `json:"for_sale_id"`
	Reason        string `json:"reason"`
	Body          string `json:"body"`
}

// ForSaleLifecycleEventHandler is the ONE consumer for both
// for_sale.sold and for_sale.withdrawn.
//
// Responsibilities:
//  1. Close every closable negotiation for the affected listing (single
//     repository rule, no duplication between SOLD and WITHDRAWN).
//  2. In the SAME transaction, record one durable system-message obligation
//     for every session actually cancelled. It does not send the message.
//
// Idempotency: at-least-once delivery is safe. The repository UPDATE only
// matches active or accepted-without-order rows, so re-delivery updates zero
// rows and therefore records zero new obligations. Obligations that were
// already recorded remain independently processable.
type ForSaleLifecycleEventHandler struct {
	db              *db.DB
	negotiationRepo negotiationRepo.Repository
	forSaleRepo     forsaleRepo.ForSaleRepository
	obligations     DeliveryObligationRecorder
	log             *zap.Logger
}

// NewForSaleLifecycleEventHandler creates the canonical sold/withdrawn consumer.
func NewForSaleLifecycleEventHandler(
	db *db.DB,
	log *zap.Logger,
) *ForSaleLifecycleEventHandler {
	return NewForSaleLifecycleEventHandlerWithRecorder(
		db,
		newOutboxDeliveryObligationRecorder(db),
		log,
	)
}

// NewForSaleLifecycleEventHandlerWithRecorder is the dependency-injection
// constructor used by the delivery-failure proof. Production wiring uses
// NewForSaleLifecycleEventHandler, which supplies the outbox-backed recorder.
func NewForSaleLifecycleEventHandlerWithRecorder(
	db *db.DB,
	obligations DeliveryObligationRecorder,
	log *zap.Logger,
) *ForSaleLifecycleEventHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &ForSaleLifecycleEventHandler{
		db:              db,
		negotiationRepo: negotiationImpl.NewNegotiationRepository(),
		forSaleRepo:     forsaleImpl.NewForSaleRepository(),
		obligations:     obligations,
		log:             log,
	}
}

// Handle adapts the handler to the outbox worker's EventHandler interface.
func (h *ForSaleLifecycleEventHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	switch event.EventType {
	case platformevents.EventForSaleSold, platformevents.EventForSaleWithdrawn:
		return h.handle(ctx, event.EventType, event.Payload)
	default:
		return fmt.Errorf("unsupported for_sale lifecycle event: %s", event.EventType)
	}
}

// handle processes one For Sale-unavailable event.
//
// Wire contract:
//   - for_sale_id, seller_id are always present
//   - lifecycle_seq is the transition identity written by the producer. It is
//     REQUIRED for closure: an event whose sequence/status does not match the
//     current listing state is stale and must be a successful no-op.
//   - buyer_id is present on WIRED sold events; absent on withdrawn/historical
//     sold events → notification exclusion is skipped, but closure is NOT
//     affected by buyer identity.
func (h *ForSaleLifecycleEventHandler) handle(
	ctx context.Context,
	eventType string,
	payload []byte,
) error {
	var event struct {
		ForSaleID    string `json:"for_sale_id"`
		SellerID     string `json:"seller_id"`
		BuyerID      string `json:"buyer_id"`
		LifecycleSeq int64  `json:"lifecycle_seq"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("failed to parse %s payload: %w", eventType, err)
	}

	forSaleID, err := uuid.Parse(event.ForSaleID)
	if err != nil {
		return fmt.Errorf("invalid for_sale_id: %w", err)
	}
	if _, err := uuid.Parse(event.SellerID); err != nil {
		return fmt.Errorf("invalid seller_id: %w", err)
	}
	if event.LifecycleSeq < 1 {
		h.log.Info("skipped for_sale lifecycle event without transition identity",
			zap.String("event_type", eventType),
			zap.String("for_sale_id", event.ForSaleID),
		)
		return nil
	}
	if h.obligations == nil {
		return fmt.Errorf("delivery obligation recorder is not configured")
	}

	winningBuyerID := uuid.Nil
	if event.BuyerID != "" {
		winningBuyerID, err = uuid.Parse(event.BuyerID)
		if err != nil {
			return fmt.Errorf("invalid buyer_id: %w", err)
		}
		if winningBuyerID == uuid.Nil {
			return fmt.Errorf("invalid buyer_id: nil uuid")
		}
	}

	// AUTHORITATIVE CLOSURE + OBLIGATION. The listing row is locked FIRST, in
	// the SAME transaction as the session closure. This is the staleness
	// barrier: a lifecycle transition/restore must hold the same row lock, so
	// the sequence/status read here cannot change before the closure commits.
	//
	// The event is applicable ONLY when it matches BOTH:
	//   - the current lifecycle sequence (the exact transition), and
	//   - the current terminal status for this event type.
	//
	// Status is required because restore does not advance lifecycle_seq: an old
	// SOLD event replayed immediately after restore would still match seq 1,
	// but the listing is active again, so it must be a no-op.
	expectedStatus := forsaleEntity.ForSaleStatusSold
	if eventType == platformevents.EventForSaleWithdrawn {
		expectedStatus = forsaleEntity.ForSaleStatusWithdrawn
	}

	var closed []*negotiationEntity.NegotiationSession
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		forSale, err := h.forSaleRepo.GetForUpdate(ctx, tx, forSaleID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				h.log.Info("skipped for_sale lifecycle event: For Sale not found",
					zap.String("event_type", eventType),
					zap.String("for_sale_id", event.ForSaleID),
				)
				return nil
			}
			return fmt.Errorf("failed to lock for_sale lifecycle state: %w", err)
		}

		if forSale.LifecycleSequence != event.LifecycleSeq || forSale.Status != expectedStatus {
			h.log.Info("skipped stale for_sale lifecycle event",
				zap.String("event_type", eventType),
				zap.String("for_sale_id", event.ForSaleID),
				zap.Int64("event_lifecycle_seq", event.LifecycleSeq),
				zap.Int64("current_lifecycle_seq", forSale.LifecycleSequence),
				zap.String("current_status", string(forSale.Status)),
			)
			return nil
		}

		closed, err = h.negotiationRepo.BulkCancelClosableByForSale(ctx, tx, forSaleID)
		if err != nil {
			return fmt.Errorf("failed to close negotiations: %w", err)
		}

		for _, neg := range closed {
			// No room means there is nowhere to deliver a chat message; the
			// session is still closed, but no delivery obligation is needed.
			if neg.ChatRoomID == nil {
				continue
			}
			// The buyer who actually won the sold listing receives no "sold to
			// another buyer" message. Their order-backed session is protected by
			// order_id anyway; this filter only covers the no-order edge case.
			if eventType == platformevents.EventForSaleSold &&
				winningBuyerID != uuid.Nil && neg.BuyerID == winningBuyerID {
				continue
			}
			if err := h.obligations.RecordForSaleClosedMessage(ctx, tx, neg, eventType); err != nil {
				return fmt.Errorf("failed to record for-sale-closed message obligation: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to process %s event: %w", eventType, err)
	}

	h.log.Info("processed for_sale lifecycle event",
		zap.String("event_type", eventType),
		zap.String("for_sale_id", event.ForSaleID),
		zap.Int("negotiations_closed", len(closed)),
	)

	return nil
}

// outboxDeliveryObligationRecorder writes one durable obligation row into the
// canonical outbox. The outbox row's id/status/retry columns are the delivery
// state authority; no parallel delivery table is needed.
type outboxDeliveryObligationRecorder struct {
	outbox *outboxRepo.OutboxRepository
}

func newOutboxDeliveryObligationRecorder(database *db.DB) *outboxDeliveryObligationRecorder {
	return &outboxDeliveryObligationRecorder{
		outbox: outboxRepo.NewOutboxRepository(database),
	}
}

func (r *outboxDeliveryObligationRecorder) RecordForSaleClosedMessage(
	ctx context.Context,
	tx db.Tx,
	session *negotiationEntity.NegotiationSession,
	reason string,
) error {
	if session == nil {
		return fmt.Errorf("cannot record for-sale-closed obligation for nil session")
	}
	if session.ChatRoomID == nil {
		return fmt.Errorf("cannot record for-sale-closed obligation without chat room: session=%s", session.ID)
	}

	payload, err := json.Marshal(forSaleClosedMessagePayload{
		NegotiationID: session.ID.String(),
		ChatRoomID:    session.ChatRoomID.String(),
		BuyerID:       session.BuyerID.String(),
		SellerID:      session.SellerID.String(),
		ForSaleID:     session.ForSaleID.String(),
		Reason:        reason,
		Body:          buildForSaleClosedMessage(reason, session.ForSaleID),
	})
	if err != nil {
		return fmt.Errorf("marshal for-sale-closed message obligation: %w", err)
	}

	// Key = one obligation per negotiation session. A session can only be
	// closed once (closure is terminal), so redelivery of the same lifecycle
	// event cannot create a second obligation.
	if err := r.outbox.Append(ctx, tx, outboxpkg.NewEnvelope(platformevents.EventNegotiationForSaleClosedMessage, session.ID, payload)); err != nil {
		return fmt.Errorf("insert for-sale-closed message obligation: %w", err)
	}
	return nil
}

func buildForSaleClosedMessage(eventType string, forSaleID uuid.UUID) string {
	switch eventType {
	case platformevents.EventForSaleSold:
		return fmt.Sprintf(
			"Item Sold: For Sale %s has been sold to another buyer. Your negotiation is automatically closed.",
			forSaleID,
		)
	case platformevents.EventForSaleWithdrawn:
		return fmt.Sprintf(
			"For Sale Withdrawn: %s has been withdrawn by the seller. Your negotiation is automatically closed.",
			forSaleID,
		)
	default:
		return fmt.Sprintf("For Sale Unavailable: %s is no longer available. Your negotiation is automatically closed.", forSaleID)
	}
}
