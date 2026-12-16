package worker

import (
	"testing"

	"github.com/hishumi/backend/internal/platform/events"
	"go.uber.org/zap/zaptest"
)

// TestOutboxWorker_SetupNegotiationHandlers_RegistersForSaleLifecycle proves the
// runtime registry actually owns BOTH For Sale-unavailable events and that they
// share ONE canonical handler instance (no SOLD/WITHDRAWN drift).
func TestOutboxWorker_SetupNegotiationHandlers_RegistersForSaleLifecycle(t *testing.T) {
	w := NewOutboxWorker(nil, zaptest.NewLogger(t), DefaultOutboxWorkerConfig())

	w.SetupNegotiationHandlers(nil, nil, nil)

	sold, ok := w.dispatcher.handlers[events.EventForSaleSold]
	if !ok || sold == nil {
		t.Fatal("for_sale.sold negotiation lifecycle handler was not registered")
	}

	withdrawn, ok := w.dispatcher.handlers[events.EventForSaleWithdrawn]
	if !ok || withdrawn == nil {
		t.Fatal("for_sale.withdrawn negotiation lifecycle handler was not registered")
	}

	if sold != withdrawn {
		t.Fatal("for_sale.sold and for_sale.withdrawn must share the SAME canonical handler instance")
	}

	closedMessage, ok := w.dispatcher.handlers[events.EventNegotiationForSaleClosedMessage]
	if !ok || closedMessage == nil {
		t.Fatal("negotiation.for_sale_closed_message durable delivery handler was not registered")
	}
}
