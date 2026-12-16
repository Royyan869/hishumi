package entity

import (
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/money"
)

// OrderItem represents a line item within an order.
// It captures the product relationship, transaction identity and price
// snapshot at order time.
//
// HISTORICAL IDENTITY: Variety/SizeCM/InventoryModel are immutable Order
// snapshots. Read surfaces never re-query a listing or Product to reconstruct
// what the buyer purchased.
type OrderItem struct {
	ID                uuid.UUID
	OrderID           uuid.UUID
	ProductID         uuid.UUID
	UnitPriceSnapshot money.Money // Price per unit at time of order (immutable snapshot, required)
	Quantity          int         // Quantity purchased
	Name              string      // Product title snapshot at order time
	Variety           string      // Resolved Product variety display at order time
	SizeCM            *int        // Product size_cm at order time; nil = absent
	InventoryModel    *string     // unique|inventory at order time; Auction snapshots unique
	CreatedAt         time.Time
}

// NewOrderItem creates a new order item with product-based pricing and the
// immutable identity/model snapshot used by Order Detail.
func NewOrderItem(
	orderID, productID uuid.UUID,
	unitPriceSnapshot money.Money,
	quantity int,
	name, variety string,
	sizeCM *int,
	inventoryModel *string,
) *OrderItem {
	return &OrderItem{
		ID:                uuid.New(),
		OrderID:           orderID,
		ProductID:         productID,
		UnitPriceSnapshot: unitPriceSnapshot,
		Quantity:          quantity,
		Name:              name,
		Variety:           variety,
		SizeCM:            sizeCM,
		InventoryModel:    inventoryModel,
		CreatedAt:         time.Now(),
	}
}
