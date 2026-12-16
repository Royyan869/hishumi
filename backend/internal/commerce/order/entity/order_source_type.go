package entity

// OrderSourceType represents the origin (purchase surface) of an order in the
// unified commerce model.
//
// Canonical source types:
//   - for_sale: purchase of a For Sale surface (direct OR negotiated; a
//     negotiated purchase is a for_sale order whose deal is carried by
//     orders.negotiation_id, never by source_type)
//   - auction: order created from an auction winning bid
//
// SCHEMA NOTE: the database enum order_source_enum still carries a legacy
// 'negotiation' label (kept by migration 000102). No production path produces
// it — negotiation is a price-agreement context (negotiation_id), not a
// purchase source — so this canonical Go set intentionally excludes it.
type OrderSourceType string

const (
	// OrderSourceForSale represents an order created from a For Sale
	// surface. This includes negotiated purchases: the agreed price is carried
	// by negotiation_id, the source identity stays the sale surface.
	OrderSourceForSale OrderSourceType = "for_sale"

	// OrderSourceAuction represents an order created from an auction winning bid.
	// Created automatically when auction ends with a valid winner.
	OrderSourceAuction OrderSourceType = "auction"
)

// IsValid checks if the order source type is a canonical purchase source.
func (o OrderSourceType) IsValid() bool {
	switch o {
	case OrderSourceForSale, OrderSourceAuction:
		return true
	default:
		return false
	}
}

// String returns the string representation of the order source type.
func (o OrderSourceType) String() string {
	return string(o)
}
