package entity

import "fmt"

// TargetType identifies a promoted object / delivery subject.
//
// Internal targets (selectable by sellers and stored in the internal rolling
// target queue) are ONLY for_sale and auction. External Advertisement is a
// standalone campaign configuration (creative, destination URL, CTA, targeting,
// placement, budget); it is NOT a user-selected target. Its delivery subject
// is represented internally as external_ad so tickets/QVI can reference the
// campaign-owned creative without exposing an external target type.
type TargetType string

const (
	// TargetTypeForSale promotes an internal For Sale.
	TargetTypeForSale TargetType = "for_sale"

	// TargetTypeAuction promotes an internal Auction.
	TargetTypeAuction TargetType = "auction"

	// TargetTypeExternalAd is the internal delivery subject for an External
	// Advertisement's campaign-owned creative. It is never accepted as a
	// seller-selected queue target.
	TargetTypeExternalAd TargetType = "external_ad"
)

// IsValid reports whether t is a valid internal queue target type.
func (t TargetType) IsValid() bool {
	return t == TargetTypeForSale || t == TargetTypeAuction
}

// IsValidDeliverySubject reports whether t may identify a delivery ticket /
// qualified impression subject (internal targets plus external_ad).
func (t TargetType) IsValidDeliverySubject() bool {
	return t.IsValid() || t == TargetTypeExternalAd
}

// RequiresTargetID returns true if this target type needs a target_id reference.
func (t TargetType) RequiresTargetID() bool {
	return t.IsValidDeliverySubject()
}

// IsPublicPromotable returns true when this target type can be shown on public discovery surfaces.
func (t TargetType) IsPublicPromotable() bool {
	return t.IsValidDeliverySubject()
}

// IsV1Billable reports whether this target type is in the V1 QVI billing
// scope for an INTERNAL promotion contract.
func (t TargetType) IsV1Billable() bool {
	return t == TargetTypeForSale || t == TargetTypeAuction
}

// IsBillableForContractKind is the canonical billable-scope authority for
// Delivery Ticket issuance and QVI qualification.
//
// Billability follows the contract kind:
//
//	internal → for_sale | auction
//	external → external_ad (campaign-owned creative subject)
func IsBillableForContractKind(kind string, targetType TargetType) bool {
	switch kind {
	case "internal":
		return targetType == TargetTypeForSale || targetType == TargetTypeAuction
	case "external":
		return targetType == TargetTypeExternalAd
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
