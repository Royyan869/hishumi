package entity

import "fmt"

// TargetType represents the type of object being promoted.
// Only these three types are supported for promotion.
type TargetType string

const (
	// TargetTypeForSale promotes a For Sale.
	TargetTypeForSale TargetType = "for_sale"

	// TargetTypeAuction promotes an auction.
	TargetTypeAuction TargetType = "auction"

	// TargetTypeExternalProduct is the historical External Product target value.
	// It remains only for immutable historical ticket/QVI evidence and the
	// read-only archive. New code must never produce it.
	TargetTypeExternalProduct TargetType = "external_product"

	// TargetTypeExternalCreative is the canonical campaign-owned External
	// creative target produced by new External campaigns.
	TargetTypeExternalCreative TargetType = "external_creative"
)

// IsValid returns true if the target type is a known stored value (including
// the historical external_product value used by immutable evidence rows).
func (t TargetType) IsValid() bool {
	switch t {
	case TargetTypeForSale, TargetTypeAuction, TargetTypeExternalProduct, TargetTypeExternalCreative:
		return true
	default:
		return false
	}
}

// RequiresTargetID returns true if this target type needs a target_id reference.
func (t TargetType) RequiresTargetID() bool {
	return t == TargetTypeForSale || t == TargetTypeAuction ||
		t == TargetTypeExternalProduct || t == TargetTypeExternalCreative
}

// IsPublicPromotable returns true when this target type can be shown on public discovery surfaces.
func (t TargetType) IsPublicPromotable() bool {
	return t == TargetTypeForSale || t == TargetTypeAuction || t == TargetTypeExternalCreative
}

// IsV1Billable reports whether this target type is in the V1 QVI billing
// scope for an INTERNAL promotion contract.
//
// DEPRECATED FOR DELIVERY DECISIONS: delivery and qualification must use
// IsBillableForContractKind, because billability now depends on the CONTRACT
// KIND as well as the target type (an external contract bills its
// external_product target; an internal contract bills for_sale/auction).
// This method remains for legacy readers that genuinely mean "internal scope".
func (t TargetType) IsV1Billable() bool {
	return t == TargetTypeForSale || t == TargetTypeAuction
}

// IsBillableForContractKind is the canonical billable-scope authority for
// Delivery Ticket issuance and QVI qualification.
//
// Owner decision: Internal and External Promotion differ ONLY in the promoted
// object. Billability therefore follows the contract kind:
//
//	internal → for_sale | auction
//	external → external_creative
//
// kind is the plain contract kind string ("internal"/"external") so this
// package stays importable from both the contract and delivery domains without
// an import cycle.
//
// The historical external_product value is NOT billable for a new ticket: old
// outstanding tickets were invalidated at cutover and no new writer emits it.
func IsBillableForContractKind(kind string, targetType TargetType) bool {
	switch kind {
	case "internal":
		return targetType == TargetTypeForSale || targetType == TargetTypeAuction
	case "external":
		return targetType == TargetTypeExternalCreative
	default:
		return false
	}
}

// String returns the string representation of the target type.
func (t TargetType) String() string {
	return string(t)
}

// InvalidTargetTypeError is returned when an invalid target type is provided.
type InvalidTargetTypeError struct {
	TargetType TargetType
}

func (e *InvalidTargetTypeError) Error() string {
	return fmt.Sprintf("invalid target type: %s", e.TargetType)
}
