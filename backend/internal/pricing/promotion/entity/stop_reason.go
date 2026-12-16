package entity

// StopReason represents why a promotion target became ineligible for
// delivery (target/seller governance vocabulary shared with the canonical
// operability authority).
//
// NOTE: duration-purchase stop reasons ("duration_exhausted",
// "validity_expired") are FORBIDDEN LEGACY (duration-purchase model purged,
// canonical contract §28) and are deliberately absent here. Duration in the
// canonical model is a pacing/planned-finish boundary only — it never
// terminates a promotion as an entitlement.
type StopReason string

const (
	// User-initiated stops
	StopReasonUserCancelled StopReason = "user_cancelled"

	// Admin-initiated stops
	StopReasonAdminCancelled StopReason = "admin_cancelled"

	// For Sale-specific stops
	StopReasonForSaleSold      StopReason = "for_sale_sold"
	StopReasonForSaleHidden    StopReason = "for_sale_hidden"
	StopReasonForSaleDeleted   StopReason = "for_sale_deleted"
	StopReasonForSaleModerated StopReason = "for_sale_moderated"
	StopReasonForSaleExpired   StopReason = "for_sale_expired"

	// Auction-specific stops
	StopReasonAuctionEnded     StopReason = "auction_ended"
	StopReasonAuctionCancelled StopReason = "auction_cancelled"
	StopReasonAuctionDeleted   StopReason = "auction_deleted"
	StopReasonAuctionModerated StopReason = "auction_moderated"

	// Seller governance stops (account-level or verification-level)
	StopReasonSellerGovernance StopReason = "seller_governance"

	// External product stops
	StopReasonExternalInvalid StopReason = "external_invalid"
)

// IsValid returns true if the stop reason is a canonical constant.
func (s StopReason) IsValid() bool {
	switch s {
	case StopReasonUserCancelled, StopReasonAdminCancelled,
		StopReasonForSaleSold, StopReasonForSaleHidden, StopReasonForSaleDeleted,
		StopReasonForSaleModerated, StopReasonForSaleExpired,
		StopReasonAuctionEnded, StopReasonAuctionCancelled, StopReasonAuctionDeleted,
		StopReasonAuctionModerated, StopReasonSellerGovernance, StopReasonExternalInvalid:
		return true
	default:
		return false
	}
}

// String returns the string representation of the stop reason.
func (s StopReason) String() string {
	return string(s)
}

// IsReversibleReason reports whether an operability reason represents a
// TEMPORARY condition that can recover. Finalization must never treat a
// reversible reason as terminal.
//
// REVERSIBLE:
//   - seller_inactive    — subscription expired, can be renewed
//   - seller_profile_missing — active subscription but no store profile yet,
//     recoverable at any time via POST /seller/onboarding
//   - for_sale_hidden    — withdrawn/unpublished, can be re-activated
//   - for_sale_moderated — moderation action, can be restored by appeal
//
// Everything else is treated as PERMANENT by the finalization sweep: sold,
// ended, cancelled, deleted, seller removed/suspended, and any reason outside
// the reversible set above. The canonical operability checker returns this
// finite vocabulary, so a newly introduced reason MUST be classified here.
func IsReversibleReason(reason string) bool {
	switch reason {
	case "seller_inactive", "seller_profile_missing", "for_sale_hidden", "for_sale_moderated":
		return true
	default:
		return false
	}
}

// IsObjectIneligibilityReason reports whether an operability reason describes
// the PROMOTED OBJECT itself becoming ineligible (rather than the seller or a
// commerce lifecycle state).
//
// Owner decision D12: an External campaign whose promoted object becomes
// ineligible is PAUSED, not terminated — the object's review state can be
// restored by an admin, so the campaign's remaining duration and allocation
// must survive. This classifier is the single authority the operability sweep
// uses to distinguish "pause me" from "finalize me".
//
// The vocabulary is exactly what OperabilityCheckerImpl emits for
// external_creative (operability_checker.go) plus the historical
// external_product archive reasons — a new reason MUST be classified here or
// the campaign would be finalized instead of paused.
func IsObjectIneligibilityReason(reason string) bool {
	switch reason {
	case "external_creative_not_found",
		"external_creative_invalid",
		"external_creative_missing_media",
		"external_product_not_found",
		"external_product_deleted",
		"external_product_invalid",
		"external_product_not_approved",
		"external_product_missing_media":
		return true
	default:
		return false
	}
}
