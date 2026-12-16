package application

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/money"
)

// Phase 2B.3 — order.completed routing uses only server-written identity
// fields. Release/escrow amounts must not enter the outbox payload used for
// realtime routing; the realtime dispatcher forwards only order_id + status.
func TestBuildOrderPayload_OrderCompletedCarriesRoutingIdentityOnly(t *testing.T) {
	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()

	order := &orderentity.Order{
		ID:               orderID,
		BuyerID:          buyerID,
		SellerID:         sellerID,
		SourceType:       orderentity.OrderSourceForSale,
		SourceID:         uuid.New(),
		Status:           orderentity.StatusCompleted,
		Subtotal:         money.New(100_000),
		ShippingTotal:    money.New(10_000),
		CommissionAmount: money.New(4_000),
		CreatedAt:        time.Now(),
	}

	var payload map[string]any
	if err := json.Unmarshal(buildOrderPayload(order), &payload); err != nil {
		t.Fatalf("unmarshal order payload: %v", err)
	}

	if payload["order_id"] != orderID.String() {
		t.Fatalf("order_id = %v, want %s", payload["order_id"], orderID)
	}
	if payload["buyer_id"] != buyerID.String() {
		t.Fatalf("buyer_id = %v, want %s", payload["buyer_id"], buyerID)
	}
	if payload["seller_id"] != sellerID.String() {
		t.Fatalf("seller_id = %v, want %s", payload["seller_id"], sellerID)
	}
	if payload["status"] != string(orderentity.StatusCompleted) {
		t.Fatalf("status = %v, want %s", payload["status"], orderentity.StatusCompleted)
	}
	for _, financial := range []string{
		"gross", "commission", "seller_net", "newly_released", "released_at",
		"escrow_status", "buyer_funded_base_amount",
	} {
		if _, present := payload[financial]; present {
			t.Fatalf("order.completed outbox payload must not carry %s", financial)
		}
	}
}
