package entity

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/money"
)

// GEO-2.2A-1: locks the governed restoration API (sold → active | deferred).
// Pure entity tests — no DB needed.

func newSoldForSale() *ForSale {
	now := time.Now()
	soldAt := now.Add(-time.Hour)
	return &ForSale{
		ID:                uuid.New(),
		PricePerUnit:      money.New(100000),
		InventoryModel:    InventoryModelInventory,
		QuantityAvailable: 0,
		Status:            ForSaleStatusSold,
		Visibility:        ForSaleVisibilityPublic,
		SoldAt:            &soldAt,
		LifecycleSequence: 4,
	}
}

func TestRestoreAndReactivate_FromSold_Activates(t *testing.T) {
	l := newSoldForSale()
	if err := l.RestoreAndReactivate(2); err != nil {
		t.Fatalf("RestoreAndReactivate(2): %v", err)
	}
	if l.Status != ForSaleStatusActive {
		t.Fatalf("status = %q, want active", l.Status)
	}
	if l.QuantityAvailable != 2 {
		t.Fatalf("quantity = %d, want 2", l.QuantityAvailable)
	}
}

func TestRestoreAndDefer_FromSold_Parks(t *testing.T) {
	l := newSoldForSale()
	if err := l.RestoreAndDefer(3); err != nil {
		t.Fatalf("RestoreAndDefer(3): %v", err)
	}
	if l.Status != ForSaleStatusDeferred {
		t.Fatalf("status = %q, want deferred", l.Status)
	}
	if l.QuantityAvailable != 3 {
		t.Fatalf("quantity = %d, want 3", l.QuantityAvailable)
	}
}

func TestRestoreMethods_RejectNonSoldSources(t *testing.T) {
	for _, status := range []ForSaleStatus{
		ForSaleStatusActive,
		ForSaleStatusWithdrawn,
		ForSaleStatusDeferred,
		ForSaleStatus("bogus"),
	} {
		l := newSoldForSale()
		l.Status = status
		l.QuantityAvailable = 5
		if err := l.RestoreAndReactivate(1); err == nil {
			t.Fatalf("RestoreAndReactivate from %q must fail", status)
		}
		if err := l.RestoreAndDefer(1); err == nil {
			t.Fatalf("RestoreAndDefer from %q must fail", status)
		}
		if l.QuantityAvailable != 5 {
			t.Fatalf("rejected restore from %q mutated quantity to %d", status, l.QuantityAvailable)
		}
		if l.Status != status {
			t.Fatalf("rejected restore from %q mutated status to %q", status, l.Status)
		}
	}
}

func TestRestoreMethods_DeferredCannotReactivate(t *testing.T) {
	l := newSoldForSale()
	if err := l.RestoreAndDefer(1); err != nil {
		t.Fatalf("setup RestoreAndDefer: %v", err)
	}
	// Ordinary stock restoration must not reactivate a deferred listing.
	if err := l.RestoreAndReactivate(1); err == nil {
		t.Fatal("RestoreAndReactivate on deferred must fail")
	}
	if l.Status != ForSaleStatusDeferred {
		t.Fatalf("status = %q, want deferred (unchanged)", l.Status)
	}
	if l.QuantityAvailable != 1 {
		t.Fatalf("quantity = %d, want 1 (no double-count)", l.QuantityAvailable)
	}
}

func TestRestoreMethods_InvalidQuantityWithoutPartialMutation(t *testing.T) {
	for _, amount := range []int{0, -2} {
		for name, fn := range map[string]func(*ForSale, int) error{
			"reactivate": (*ForSale).RestoreAndReactivate,
			"defer":      (*ForSale).RestoreAndDefer,
		} {
			l := newSoldForSale()
			if err := fn(l, amount); err == nil {
				t.Fatalf("%s(%d) must fail", name, amount)
			}
			if l.Status != ForSaleStatusSold {
				t.Fatalf("%s(%d) mutated status to %q", name, amount, l.Status)
			}
			if l.QuantityAvailable != 0 {
				t.Fatalf("%s(%d) mutated quantity to %d", name, amount, l.QuantityAvailable)
			}
			if l.SoldAt == nil {
				t.Fatalf("%s(%d) cleared SoldAt on failed call", name, amount)
			}
		}
	}
}

func TestRestoreMethods_ClearSoldAt(t *testing.T) {
	l := newSoldForSale()
	if l.SoldAt == nil {
		t.Fatal("precondition: SoldAt must be stamped on sold")
	}
	if err := l.RestoreAndReactivate(1); err != nil {
		t.Fatalf("RestoreAndReactivate: %v", err)
	}
	if l.SoldAt != nil {
		t.Fatalf("SoldAt = %v, want nil after sold -> active", l.SoldAt)
	}

	d := newSoldForSale()
	if err := d.RestoreAndDefer(1); err != nil {
		t.Fatalf("RestoreAndDefer: %v", err)
	}
	if d.SoldAt != nil {
		t.Fatalf("SoldAt = %v, want nil after sold -> deferred", d.SoldAt)
	}
}

func TestRestoreMethods_LifecycleSequenceUnchanged(t *testing.T) {
	l := newSoldForSale()
	if err := l.RestoreAndReactivate(1); err != nil {
		t.Fatalf("RestoreAndReactivate: %v", err)
	}
	if l.LifecycleSequence != 4 {
		t.Fatalf("LifecycleSequence = %d, want 4 (restore never advances)", l.LifecycleSequence)
	}

	d := newSoldForSale()
	if err := d.RestoreAndDefer(1); err != nil {
		t.Fatalf("RestoreAndDefer: %v", err)
	}
	if d.LifecycleSequence != 4 {
		t.Fatalf("LifecycleSequence = %d, want 4 (restore never advances)", d.LifecycleSequence)
	}
}

func TestMarkWithdrawn_FromDeferred_Allowed(t *testing.T) {
	l := newSoldForSale()
	if err := l.RestoreAndDefer(1); err != nil {
		t.Fatalf("setup RestoreAndDefer: %v", err)
	}
	seq := l.LifecycleSequence
	if err := l.MarkWithdrawn(); err != nil {
		t.Fatalf("MarkWithdrawn from deferred: %v", err)
	}
	if l.Status != ForSaleStatusWithdrawn {
		t.Fatalf("status = %q, want withdrawn", l.Status)
	}
	if l.LifecycleSequence != seq+1 {
		t.Fatalf("LifecycleSequence = %d, want %d (withdrawal is terminal)", l.LifecycleSequence, seq+1)
	}
	if l.WithdrawnAt == nil {
		t.Fatal("WithdrawnAt must be stamped on deferred -> withdrawn")
	}
}

func TestDeferred_CannotOrdinarilyActivate(t *testing.T) {
	if CanTransition(ForSaleStatusDeferred, ForSaleStatusActive) {
		t.Fatal("deferred -> active must not be an ordinary transition")
	}
	if CanTransition(ForSaleStatusActive, ForSaleStatusDeferred) {
		t.Fatal("active -> deferred must not be an ordinary transition")
	}
	if !CanTransition(ForSaleStatusDeferred, ForSaleStatusWithdrawn) {
		t.Fatal("deferred -> withdrawn must be an ordinary transition")
	}
	if !ForSaleStatusDeferred.IsValid() {
		t.Fatal("deferred must be a valid status")
	}
}

func TestDeferred_AvailabilityRepostLifecycle(t *testing.T) {
	l := newSoldForSale()
	if err := l.RestoreAndDefer(2); err != nil {
		t.Fatalf("setup RestoreAndDefer: %v", err)
	}
	if l.IsAvailable() {
		t.Fatal("deferred listing must not be available")
	}
	if l.Status.IsRepostable() {
		t.Fatal("deferred listing must not be repostable")
	}
	if got := l.Status.PublicLifecycle(); got != "unavailable" {
		t.Fatalf("PublicLifecycle = %q, want unavailable", got)
	}
	// ReduceQuantity must keep rejecting non-active (deferred included).
	if err := l.ReduceQuantity(1); err == nil {
		t.Fatal("ReduceQuantity on deferred must fail")
	}
}
