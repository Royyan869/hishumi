package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSettlementSucceededIsMonotonic(t *testing.T) {
	c := newCase(t, ReasonItemDamaged)
	now := time.Now()

	c.MarkSettlementSucceeded(now)
	closedAt := c.ClosedAt
	if c.SettlementStatus != SettlementSucceeded || closedAt == nil {
		t.Fatalf("successful settlement not recorded: status=%s closed=%v", c.SettlementStatus, c.ClosedAt)
	}

	later := now.Add(time.Minute)
	c.MarkSettlementPending(nil, later)
	if c.SettlementStatus != SettlementSucceeded {
		t.Fatalf("pending must not downgrade succeeded, got %s", c.SettlementStatus)
	}
	c.MarkSettlementFailed(later)
	if c.SettlementStatus != SettlementSucceeded {
		t.Fatalf("failed must not overwrite succeeded, got %s", c.SettlementStatus)
	}
	if c.ClosedAt == nil || !c.ClosedAt.Equal(*closedAt) {
		t.Fatal("closed_at must remain set after a late pending/failed transition")
	}
}

func TestSettlementPendingThenFailedThenSucceeded(t *testing.T) {
	c := newCase(t, ReasonItemDamaged)
	now := time.Now()
	refundID := uuid.New()

	c.MarkSettlementPending(&refundID, now)
	if c.SettlementStatus != SettlementPending {
		t.Fatalf("status=%s, want pending", c.SettlementStatus)
	}
	if c.RefundID == nil || *c.RefundID != refundID {
		t.Fatal("refund id must be attached to pending settlement")
	}

	c.MarkSettlementFailed(now.Add(time.Second))
	if c.SettlementStatus != SettlementFailed || c.ClosedAt != nil {
		t.Fatalf("failed settlement must stay open: status=%s closed=%v", c.SettlementStatus, c.ClosedAt)
	}

	c.MarkSettlementSucceeded(now.Add(2 * time.Second))
	if c.SettlementStatus != SettlementSucceeded || c.ClosedAt == nil {
		t.Fatal("failed -> succeeded must be allowed and close the case")
	}
}
