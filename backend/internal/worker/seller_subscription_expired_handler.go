// Package worker — handler for seller.subscription.expired outbox events.
//
// Seller market-authority lapse: when a seller's subscription expires, their
// SCHEDULED auctions are lapsed (status 'lapsed') — NOT cancelled. The
// cancellation vocabulary is reserved for seller-initiated and moderation/admin
// outcomes; a seller who simply did not renew chose nothing.
//
// The worker does NOT write the auctions table directly. It delegates the
// aggregate mutation to the Commerce/Auction application service
// (AuctionService.LapseScheduledAuctionsForSellerTx), which applies the
// entity state transition inside a transaction.
//
// Deliberately NOT touched:
//   - RUNNING auctions (with or without bids): they continue to completion.
//   - ForSale surfaces: seller-owned inventory stays active and is hidden
//     from viewer surfaces by read-side market-authority filters; renewal
//     makes it sellable again without republishing.
package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	auctionapp "github.com/hishumi/backend/internal/commerce/auction/application"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// SellerSubscriptionExpiredHandler lapses scheduled auctions when a seller's
// subscription transitions to expired. The handler is registered on the
// "seller.subscription.expired" outbox event topic emitted by
// SellerSubscriptionExpiryWorker.
//
// IDEMPOTENT: lapses only rows whose status is still 'scheduled'.
type SellerSubscriptionExpiredHandler struct {
	db             *db.DB
	auctionService *auctionapp.AuctionService
	log            *zap.Logger
}

// NewSellerSubscriptionExpiredHandler constructs the handler with the
// Commerce/Auction application authority.
func NewSellerSubscriptionExpiredHandler(
	database *db.DB,
	auctionService *auctionapp.AuctionService,
	log *zap.Logger,
) *SellerSubscriptionExpiredHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &SellerSubscriptionExpiredHandler{
		db:             database,
		auctionService: auctionService,
		log:            log,
	}
}

// sellerSubscriptionExpiredPayload mirrors the worker's outbox payload
// (see seller_subscription_expiry_worker.go ProcessActiveToExpired).
type sellerSubscriptionExpiredPayload struct {
	SubscriptionID uuid.UUID `json:"subscription_id"`
	UserID         uuid.UUID `json:"user_id"`
}

// Handle parses the payload and delegates the scheduled-auction lapse to the
// Commerce/Auction application service inside one transaction.
func (h *SellerSubscriptionExpiredHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	var p sellerSubscriptionExpiredPayload
	if err := json.Unmarshal(event.Payload, &p); err != nil {
		h.log.Error("seller_subscription_expired_handler: failed to parse payload",
			zap.String("event_id", event.ID.String()),
			zap.Error(err),
		)
		// Parse errors are non-retryable.
		return nil
	}
	if p.UserID == uuid.Nil {
		return nil
	}
	if h.db == nil || h.auctionService == nil {
		return fmt.Errorf("seller subscription expired handler authority not configured")
	}

	var lapsed int64
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		lapsed, err = h.auctionService.LapseScheduledAuctionsForSellerTx(ctx, tx, p.UserID)
		return err
	})
	if err != nil {
		h.log.Error("seller_subscription_expired_handler: lapse scheduled auctions failed",
			zap.String("user_id", p.UserID.String()),
			zap.Error(err),
		)
		return err
	}
	if lapsed > 0 {
		h.log.Info("seller_subscription_expired_handler: lapsed scheduled auctions",
			zap.String("user_id", p.UserID.String()),
			zap.Int64("lapsed_count", lapsed),
		)
	}
	return nil
}

// SetupSellerSubscriptionExpiredHandler registers the handler on the outbox
// dispatcher. Call once during serverboot wiring.
//
// FANOUT-READY: If SetupNotificationHandlers was called before this (i.e.
// seller.subscription.expired already has a notification handler), this method
// composes both handlers via fanout so neither overwrites the other.
func (w *OutboxWorker) SetupSellerSubscriptionExpiredHandler(
	database *db.DB,
	auctionService *auctionapp.AuctionService,
) *OutboxWorker {
	handler := NewSellerSubscriptionExpiredHandler(database, auctionService, w.log)

	const eventType = "seller.subscription.expired"
	if existing, ok := w.dispatcher.handlers[eventType]; ok {
		// Notification handler already registered — compose via fanout.
		w.dispatcher.handlers[eventType] = &fanoutHandler{
			handlers: []EventHandler{handler, existing},
		}
		w.log.Info("Seller subscription expired handler composed with existing notification handler (fanout)")
	} else {
		w.dispatcher.Register(eventType, handler)
		w.log.Info("Seller subscription expired event handler registered")
	}
	return w
}
