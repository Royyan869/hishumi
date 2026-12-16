package entity

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/money"
)

func TestParseInventoryModel_CanonicalValues(t *testing.T) {
	for _, value := range []string{"unique", "inventory"} {
		model, err := ParseInventoryModel(value)
		if err != nil {
			t.Fatalf("ParseInventoryModel(%q): %v", value, err)
		}
		if string(model) != value {
			t.Fatalf("ParseInventoryModel(%q) = %q", value, model)
		}
	}
}

func TestParseInventoryModel_RejectsMissingAndUnknown(t *testing.T) {
	for _, value := range []string{"", "mass", "UNIQUE"} {
		if _, err := ParseInventoryModel(value); err == nil {
			t.Fatalf("ParseInventoryModel(%q) must fail", value)
		}
	}
}

func TestNewForSaleSurface_InventoryModelInvariant(t *testing.T) {
	seller := uuid.New()

	unique, err := NewForSaleSurface(seller, money.New(100000), InventoryModelUnique, 1, false)
	if err != nil {
		t.Fatalf("unique qty=1 must be accepted: %v", err)
	}
	if unique.InventoryModel != InventoryModelUnique || unique.QuantityAvailable != 1 {
		t.Fatalf("unique surface = model:%q qty:%d", unique.InventoryModel, unique.QuantityAvailable)
	}

	inventory, err := NewForSaleSurface(seller, money.New(100000), InventoryModelInventory, 5, false)
	if err != nil {
		t.Fatalf("inventory qty=5 must be accepted: %v", err)
	}
	if inventory.InventoryModel != InventoryModelInventory || inventory.QuantityAvailable != 5 {
		t.Fatalf("inventory surface = model:%q qty:%d", inventory.InventoryModel, inventory.QuantityAvailable)
	}

	// Same quantity (1), two different explicit models: quantity never decides.
	inventoryAtOne, err := NewForSaleSurface(seller, money.New(100000), InventoryModelInventory, 1, false)
	if err != nil {
		t.Fatalf("inventory qty=1 must be accepted: %v", err)
	}
	if inventoryAtOne.InventoryModel != InventoryModelInventory {
		t.Fatalf("inventory qty=1 changed model to %q", inventoryAtOne.InventoryModel)
	}

	if _, err := NewForSaleSurface(seller, money.New(100000), InventoryModelUnique, 2, false); err == nil {
		t.Fatal("unique with quantity >1 must be rejected")
	}
	if _, err := NewForSaleSurface(seller, money.New(100000), "", 1, false); err == nil {
		t.Fatal("missing inventory model must be rejected")
	}
}

func TestForSaleInventoryModel_SurvivesStockLifecycle(t *testing.T) {
	sale, err := NewForSaleSurface(uuid.New(), money.New(100000), InventoryModelInventory, 5, false)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := sale.ReduceQuantity(4); err != nil {
		t.Fatalf("reduce to 1: %v", err)
	}
	if sale.QuantityAvailable != 1 || sale.InventoryModel != InventoryModelInventory {
		t.Fatalf("inventory qty=1 must remain inventory: model=%q qty=%d", sale.InventoryModel, sale.QuantityAvailable)
	}

	if err := sale.ReduceQuantity(1); err != nil {
		t.Fatalf("reduce to 0: %v", err)
	}
	if sale.QuantityAvailable != 0 || sale.InventoryModel != InventoryModelInventory {
		t.Fatalf("inventory qty=0 must remain inventory: model=%q qty=%d", sale.InventoryModel, sale.QuantityAvailable)
	}

	if err := sale.RestoreQuantity(1); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if sale.QuantityAvailable != 1 || sale.InventoryModel != InventoryModelInventory {
		t.Fatalf("restore must preserve inventory model: model=%q qty=%d", sale.InventoryModel, sale.QuantityAvailable)
	}

	unique, err := NewForSaleSurface(uuid.New(), money.New(100000), InventoryModelUnique, 1, false)
	if err != nil {
		t.Fatalf("create unique: %v", err)
	}
	if err := unique.ReduceQuantity(1); err != nil {
		t.Fatalf("reduce unique: %v", err)
	}
	if unique.InventoryModel != InventoryModelUnique {
		t.Fatalf("unique model changed after sold out: %q", unique.InventoryModel)
	}
}
