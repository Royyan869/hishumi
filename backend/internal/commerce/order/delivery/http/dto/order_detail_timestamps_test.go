package dto

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
)

// ORDER DETAIL LIFECYCLE TIMESTAMPS
//
// The order detail timeline renders "Pembayaran Berhasil" and "Dalam
// Pengiriman" with their real times. Both are derived from authorities the
// order already owns:
//   - paid_at   ← payments.paid_at (gateway acceptance). Absent until settled.
//   - shipped_at ← inverse of MarkShipped() from orders.auto_release_at,
//     accounting for the one-time confirmation extension.
//
// Neither is invented when the underlying fact does not exist.

func timestampTestOrder(status entity.Status) *entity.Order {
	created := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	return &entity.Order{
		ID:        uuid.New(),
		BuyerID:   uuid.New(),
		SellerID:  uuid.New(),
		Status:    status,
		CreatedAt: created,
		UpdatedAt: created,
	}
}

func buildDetailWithPaidAt(order *entity.Order, paidAt *time.Time) *OrderDetailResponse {
	return OrderToDetailResponseWithIdentity(
		order, order.BuyerID,
		"", "", "",
		"", "", "",
		nil,
		nil, false, nil,
		nil, nil,
		nil,
		nil,
		WithPaidAt(paidAt),
	)
}

func TestOrderDetailResponse_PaidAtComesFromSettledPayment(t *testing.T) {
	paidAt := time.Date(2026, 1, 1, 9, 30, 0, 0, time.UTC)

	resp := buildDetailWithPaidAt(timestampTestOrder(entity.StatusPaid), &paidAt)

	if resp.PaidAt == nil {
		t.Fatal("paid_at must be present once the payment settled")
	}
	if *resp.PaidAt != paidAt.Unix() {
		t.Fatalf("paid_at = %d, want %d", *resp.PaidAt, paidAt.Unix())
	}
}

func TestOrderDetailResponse_PaidAtOmittedWhenUnsettled(t *testing.T) {
	resp := buildDetailWithPaidAt(timestampTestOrder(entity.StatusPending), nil)

	if resp.PaidAt != nil {
		t.Fatalf("paid_at must stay absent before settlement, got %d", *resp.PaidAt)
	}
}

func TestOrderDetailResponse_ShippedAtInvertsMarkShipped(t *testing.T) {
	shipTime := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	order := timestampTestOrder(entity.StatusShipped)
	autoRelease := shipTime.Add(entity.AutoReleaseDuration)
	order.AutoReleaseAt = &autoRelease

	resp := buildDetailWithPaidAt(order, nil)

	if resp.ShippedAt == nil {
		t.Fatal("shipped_at must be derived for a shipped order")
	}
	if *resp.ShippedAt != shipTime.Unix() {
		t.Fatalf("shipped_at = %d, want %d", *resp.ShippedAt, shipTime.Unix())
	}
}

func TestOrderDetailResponse_ShippedAtAccountsForExtension(t *testing.T) {
	shipTime := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	order := timestampTestOrder(entity.StatusShipped)
	autoRelease := shipTime.Add(
		entity.AutoReleaseDuration + entity.ConfirmationExtensionDuration,
	)
	order.AutoReleaseAt = &autoRelease
	order.ConfirmationExtensionUsed = true

	resp := buildDetailWithPaidAt(order, nil)

	if resp.ShippedAt == nil || *resp.ShippedAt != shipTime.Unix() {
		t.Fatalf("shipped_at = %v, want %d", resp.ShippedAt, shipTime.Unix())
	}
}

func TestOrderDetailResponse_ShippedAtOmittedBeforeShipment(t *testing.T) {
	resp := buildDetailWithPaidAt(timestampTestOrder(entity.StatusPaid), nil)

	if resp.ShippedAt != nil {
		t.Fatalf("shipped_at must be absent before shipment, got %d", *resp.ShippedAt)
	}
}
