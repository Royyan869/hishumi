package entity

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/money"
)

func TestNewOrderItem_BindsProductID(t *testing.T) {
	orderID := uuid.New()
	productID := uuid.New()
	sizeCM := 42
	inventoryModel := "inventory"
	item := NewOrderItem(
		orderID, productID, money.New(1200), 3, "Koi",
		"Kohaku", &sizeCM, &inventoryModel,
	)

	if item.OrderID != orderID {
		t.Fatalf("expected order_id %s, got %s", orderID, item.OrderID)
	}
	if item.ProductID != productID {
		t.Fatalf("expected product_id %s, got %s", productID, item.ProductID)
	}
	if item.Variety != "Kohaku" || item.SizeCM == nil || *item.SizeCM != 42 {
		t.Fatalf("expected identity snapshot Kohaku/42, got %q/%v", item.Variety, item.SizeCM)
	}
	if item.InventoryModel == nil || *item.InventoryModel != "inventory" {
		t.Fatalf("expected inventory snapshot, got %v", item.InventoryModel)
	}
}
