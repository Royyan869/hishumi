package application

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/money"
)

// Phase 2B.2 — order.shipped routing uses only server-written identity fields.
// The payload must carry buyer/seller identity for user-targeted delivery and
// must not expose tracking numbers, proof media, or financial amounts to the
// realtime layer.
func TestBuildOrderPayload_OrderShippedCarriesRoutingIdentityOnly(t *testing.T) {
	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()
	proofType := orderentity.ProofTypeTracking
	trackingNumber := "JNE-SECRET-123"
	proofMedia := "s3://private/proof.jpg"
	note := "private shipping note"

	order := &orderentity.Order{
		ID:                 orderID,
		BuyerID:            buyerID,
		SellerID:           sellerID,
		SourceType:         orderentity.OrderSourceForSale,
		SourceID:           uuid.New(),
		Status:             orderentity.StatusShipped,
		ProofType:          &proofType,
		TrackingNumber:     &trackingNumber,
		ShippingProofMedia: &proofMedia,
		ShippingNote:       &note,
		Subtotal:           money.New(100_000),
		ShippingTotal:      money.New(10_000),
		CommissionAmount:   money.New(4_000),
		CreatedAt:          time.Now(),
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
	if payload["status"] != string(orderentity.StatusShipped) {
		t.Fatalf("status = %v, want %s", payload["status"], orderentity.StatusShipped)
	}
	for _, private := range []string{
		"tracking_number", "shipping_proof_media", "shipping_note",
		"proof_type", "buyer_funded_base_amount",
	} {
		if _, present := payload[private]; present {
			t.Fatalf("order.shipped outbox payload must not carry %s", private)
		}
	}
}
