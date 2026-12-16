package application

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/money"
)

// Phase 2B.1 — order.paid routing uses only server-written identity fields.
// The payload must carry buyer/seller identity for user-targeted delivery and
// must not expose the buyer-funded/base financial amount to the realtime layer.
func TestBuildOrderPayload_OrderPaidCarriesRoutingIdentityOnly(t *testing.T) {
	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	order := &orderentity.Order{
		ID:                    orderID,
		BuyerID:               buyerID,
		SellerID:              sellerID,
		SourceType:            orderentity.OrderSourceForSale,
		SourceID:              uuid.New(),
		Status:                orderentity.StatusPaid,
		Subtotal:              money.New(100_000),
		ShippingTotal:         money.New(10_000),
		CommissionAmount:      money.New(4_000),
		BuyerFundedBaseAmount: money.New(110_000),
		CreatedAt:             time.Now(),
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
	if payload["status"] != string(orderentity.StatusPaid) {
		t.Fatalf("status = %v, want %s", payload["status"], orderentity.StatusPaid)
	}
	if _, present := payload["buyer_funded_base_amount"]; present {
		t.Fatal("order.paid outbox payload must not carry buyer_funded_base_amount")
	}
}
