package entity

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/money"
)

// TestForSale_LifecycleSequence_AdvancesOnlyOnTerminalTransitions locks the
// Step 7E identity contract: the sequence identifies ONE terminal lifecycle
// transition, survives restore unchanged, and advances again on the next
// terminal transition.
func TestForSale_LifecycleSequence_AdvancesOnlyOnTerminalTransitions(t *testing.T) {
	t.Run("sold", func(t *testing.T) {
		sale, err := NewForSaleSurface(uuid.New(), money.New(100_000), InventoryModelUnique, 1, true)
		if err != nil {
			t.Fatalf("NewForSaleSurface: %v", err)
		}
		if sale.LifecycleSequence != 0 {
			t.Fatalf("new For Sale sequence = %d, want 0", sale.LifecycleSequence)
		}

		if err := sale.ReduceQuantity(1); err != nil {
			t.Fatalf("first ReduceQuantity: %v", err)
		}
		if sale.Status != ForSaleStatusSold {
			t.Fatalf("status after sell-out = %s, want sold", sale.Status)
		}
		if sale.LifecycleSequence != 1 {
			t.Fatalf("first sold sequence = %d, want 1", sale.LifecycleSequence)
		}

		// Partial reductions before the sold-out transition must not advance
		// the lifecycle identity.
		if err := sale.RestoreQuantity(1); err != nil {
			t.Fatalf("RestoreQuantity: %v", err)
		}
		if sale.LifecycleSequence != 1 {
			t.Fatalf("restore changed sequence to %d, want 1", sale.LifecycleSequence)
		}
		if err := sale.ReduceQuantity(1); err != nil {
			t.Fatalf("second ReduceQuantity: %v", err)
		}
		if sale.LifecycleSequence != 2 {
			t.Fatalf("second sold sequence = %d, want 2", sale.LifecycleSequence)
		}
	})

	t.Run("withdrawn", func(t *testing.T) {
		sale, err := NewForSaleSurface(uuid.New(), money.New(100_000), InventoryModelUnique, 1, true)
		if err != nil {
			t.Fatalf("NewForSaleSurface: %v", err)
		}
		if err := sale.MarkWithdrawn(); err != nil {
			t.Fatalf("first MarkWithdrawn: %v", err)
		}
		if sale.LifecycleSequence != 1 {
			t.Fatalf("first withdrawn sequence = %d, want 1", sale.LifecycleSequence)
		}
		if err := sale.MarkActiveFromModeration(); err != nil {
			t.Fatalf("MarkActiveFromModeration: %v", err)
		}
		if sale.LifecycleSequence != 1 {
			t.Fatalf("restore changed sequence to %d, want 1", sale.LifecycleSequence)
		}
		if err := sale.MarkWithdrawn(); err != nil {
			t.Fatalf("second MarkWithdrawn: %v", err)
		}
		if sale.LifecycleSequence != 2 {
			t.Fatalf("second withdrawn sequence = %d, want 2", sale.LifecycleSequence)
		}
	})
}
