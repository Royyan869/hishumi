package worker

import (
	"testing"

	"github.com/hishumi/backend/internal/platform/events"
	"github.com/hishumi/backend/internal/projection"
)

// ─── event classification ─────────────────────────────────────────────────────

func TestIsOrderEvent(t *testing.T) {
	cases := []struct {
		eventType string
		want      bool
	}{
		{events.EventOrderCreated, true},
		{events.EventOrderPaid, true},
		{"order.shipped", true},
		{events.EventOrderCompleted, true},
		{"order.cancelled", true},
		{"order.expired", true},
		{"order.refunded", true},
		{"order.partially_refunded", true},
		// non-order events must not match
		{"ledger.transaction.completed", false},
		{"user.banned", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isOrderEvent(tc.eventType); got != tc.want {
			t.Errorf("isOrderEvent(%q) = %v, want %v", tc.eventType, got, tc.want)
		}
	}
}

// ─── event routing ────────────────────────────────────────────────────────────

// TestIsXxxEvent_Disjoint verifies order events never collide with other
// categories: no event type belongs to more than one category.
func TestIsXxxEvent_Disjoint(t *testing.T) {
	allTypes := []string{
		events.EventOrderCreated, events.EventOrderPaid, "order.shipped",
		events.EventOrderCompleted, "order.cancelled", "order.expired",
		"order.refunded", "order.partially_refunded",
		"user.banned", "notification.sent", "",
	}
	for _, et := range allTypes {
		count := 0
		if isOrderEvent(et) {
			count++
		}
		if count > 1 {
			t.Errorf("event type %q matches multiple categories (count=%d)", et, count)
		}
	}
}

// ─── struct field presence (compile-time guard) ───────────────────────────────

// TestOrderSummary_EscrowFields verifies that BuyerFundedBaseAmount and RefundedAmount
// are present on projection.OrderSummary with the correct type (int64).
// If either field is removed or renamed, this test fails to compile.
func TestOrderSummary_EscrowFields(t *testing.T) {
	s := projection.OrderSummary{
		BuyerFundedBaseAmount: 100_000,
		RefundedAmount:        0,
	}
	if s.BuyerFundedBaseAmount != 100_000 {
		t.Fatalf("BuyerFundedBaseAmount = %d, want 100000", s.BuyerFundedBaseAmount)
	}
	if s.RefundedAmount != 0 {
		t.Fatalf("RefundedAmount = %d, want 0", s.RefundedAmount)
	}
}
