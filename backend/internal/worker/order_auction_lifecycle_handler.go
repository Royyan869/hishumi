package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	"go.uber.org/zap"
)

// OrderAuctionLifecycleHandler applies order lifecycle events to the Auction
// domain in the Auction domain's own local transaction. This replaces inline
// cross-domain writes from OrderCompletionService (AP-04). At-least-once
// delivery is safe because every Auction command is state-guarded/idempotent
// and the outbox dispatcher stores a durable consumer-inbox marker.
type OrderAuctionLifecycleHandler struct {
	auction *auctionApp.AuctionService
	log     *zap.Logger
}

func NewOrderAuctionLifecycleHandler(auctionService *auctionApp.AuctionService, log *zap.Logger) *OrderAuctionLifecycleHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &OrderAuctionLifecycleHandler{auction: auctionService, log: log}
}

func (h *OrderAuctionLifecycleHandler) Handle(ctx context.Context, event platformevent.OutboxEvent) error {
	if h.auction == nil {
		return fmt.Errorf("auction service not configured for order lifecycle handler")
	}
	var payload struct {
		OrderID    string `json:"order_id"`
		BuyerID    string `json:"buyer_id"`
		SourceType string `json:"source_type"`
		SourceID   string `json:"source_id"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return fmt.Errorf("decode order lifecycle payload: %w", err)
	}
	if payload.SourceType != "auction" {
		return nil
	}
	orderID, err := uuid.Parse(payload.OrderID)
	if err != nil {
		return fmt.Errorf("invalid order_id in order lifecycle payload: %w", err)
	}
	auctionID, err := uuid.Parse(payload.SourceID)
	if err != nil {
		return fmt.Errorf("invalid source_id in order lifecycle payload: %w", err)
	}
	switch event.EventType {
	case events.EventOrderPaid:
		return h.auction.SettleOrderPaid(ctx, orderID, auctionID)
	case events.EventOrderCancelled, events.EventOrderCancelledTimeout, events.EventOrderExpired:
		buyerID, err := uuid.Parse(payload.BuyerID)
		if err != nil {
			return fmt.Errorf("invalid buyer_id in order lifecycle payload: %w", err)
		}
		return h.auction.ReleaseUnpaidOrder(ctx, orderID, auctionID, buyerID)
	default:
		return nil
	}
}

// SetupOrderAuctionLifecycleHandler composes the Auction lifecycle consumer
// with any existing handlers (e.g. notification fanout) for order events.
func (w *OutboxWorker) SetupOrderAuctionLifecycleHandler(auctionService *auctionApp.AuctionService) *OutboxWorker {
	handler := NewOrderAuctionLifecycleHandler(auctionService, w.log)
	for _, eventType := range []string{
		events.EventOrderPaid,
		events.EventOrderCancelled,
		events.EventOrderCancelledTimeout,
		events.EventOrderExpired,
	} {
		if existing, ok := w.dispatcher.handlers[eventType]; ok {
			w.dispatcher.handlers[eventType] = &fanoutHandler{handlers: []EventHandler{existing, handler}}
		} else {
			w.dispatcher.Register(eventType, handler)
		}
	}
	w.log.Info("Order -> Auction lifecycle outbox handler registered")
	return w
}

// OrderCheckoutRecoveryWorker polls the durable checkout intents and resumes
// pending/compensating workflows. All steps are idempotent.
type OrderCheckoutRecoveryWorker struct {
	resume   func(ctx context.Context, limit int) (int, int, error)
	interval time.Duration
	log      *zap.Logger
	stopCh   chan struct{}
	running  bool
}

func (w *OrderCheckoutRecoveryWorker) IsRunning() bool { return w.running }

func NewOrderCheckoutRecoveryWorker(
	process func(ctx context.Context, limit int) (int, int, error),
	interval time.Duration,
	log *zap.Logger,
) *OrderCheckoutRecoveryWorker {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if log == nil {
		log = zap.NewNop()
	}
	return &OrderCheckoutRecoveryWorker{
		resume:   process,
		interval: interval,
		log:      log,
		stopCh:   make(chan struct{}),
	}
}

func (w *OrderCheckoutRecoveryWorker) Start() {
	if w.running {
		return
	}
	w.running = true
	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-w.stopCh:
				return
			case <-ticker.C:
				if w.resume == nil {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_, failed, err := w.resume(ctx, 50)
				cancel()
				if err != nil {
					w.log.Warn("order checkout recovery scan failed", zap.Error(err))
				} else if failed > 0 {
					w.log.Warn("order checkout recovery had failures", zap.Int("failed", failed))
				}
			}
		}
	}()
}

func (w *OrderCheckoutRecoveryWorker) Stop() {
	if !w.running {
		return
	}
	w.running = false
	select {
	case <-w.stopCh:
	default:
		close(w.stopCh)
	}
}
