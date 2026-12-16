package entity

import "testing"

// TestMarkRelisted_WithdrawnToActive pins the canonical seller-initiated
// relist transition: withdrawn → active preserves identity (same struct, same
// ID) and bumps the lifecycle sequence. Sold listings can never be relisted;
// active listings are already market-available; deferred listings are not a
// relist source.
func TestMarkRelisted_WithdrawnToActive(t *testing.T) {
	l := newTestForSale(ForSaleStatusWithdrawn)
	id := l.ID
	seq := l.LifecycleSequence

	if err := l.MarkRelisted(); err != nil {
		t.Fatalf("MarkRelisted() from withdrawn: %v", err)
	}
	if l.Status != ForSaleStatusActive {
		t.Fatalf("status = %q, want %q", l.Status, ForSaleStatusActive)
	}
	if l.ID != id {
		t.Fatal("relist must preserve the listing identity (ID)")
	}
	if l.LifecycleSequence != seq+1 {
		t.Fatalf("lifecycle sequence = %d, want %d", l.LifecycleSequence, seq+1)
	}
	if l.PublishedAt == nil {
		t.Fatal("relist must refresh PublishedAt")
	}
}

func TestMarkRelisted_NonWithdrawnRejected(t *testing.T) {
	for _, status := range []ForSaleStatus{
		ForSaleStatusActive,
		ForSaleStatusSold,
		ForSaleStatusDeferred,
	} {
		l := newTestForSale(status)
		if err := l.MarkRelisted(); err == nil {
			t.Fatalf("MarkRelisted() from %q must fail", status)
		}
	}
}

func TestCanTransition_WithdrawnToActiveAllowed(t *testing.T) {
	if !CanTransition(ForSaleStatusWithdrawn, ForSaleStatusActive) {
		t.Fatal("CanTransition(withdrawn, active) must hold for seller relist")
	}
	if CanTransition(ForSaleStatusSold, ForSaleStatusActive) {
		t.Fatal("CanTransition(sold, active) must stay forbidden to ordinary transitions")
	}
}
