package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/stretchr/testify/require"
)

// Billability is KIND-AWARE (owner decision: Internal and External differ only
// in the promoted object). These tests pin the placement surface rules that
// still reject work before any DB access, so a nil-service call is enough.

// A non-billable SURFACE is still rejected outright.
func TestIssueTicket_NonBillableSurfaceRejected(t *testing.T) {
	svc := &deliveryapp.DeliveryService{}
	_, err := svc.IssueTicket(context.Background(), deliveryapp.IssueTicketInput{
		ContractID: uuid.New(),
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   uuid.New(),
		ViewerID:   uuid.New(),
		Surface:    "search",
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryapp.ErrPlacementNotBillable)
}

// An unknown placement is still rejected outright.
func TestIssueTicket_UnknownPlacementRejected(t *testing.T) {
	svc := &deliveryapp.DeliveryService{}
	_, err := svc.IssueTicket(context.Background(), deliveryapp.IssueTicketInput{
		ContractID: uuid.New(),
		TargetType: promoentity.TargetTypeAuction,
		TargetID:   uuid.New(),
		ViewerID:   uuid.New(),
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  "feed_slot_99",
	})
	require.ErrorIs(t, err, deliveryapp.ErrPlacementNotBillable)
}

// Nothing may be billed on an unknown surface, including Commerce names that
// were never registered.
func TestIssueTicket_UnregisteredCommerceSurfaceRejected(t *testing.T) {
	svc := &deliveryapp.DeliveryService{}
	_, err := svc.IssueTicket(context.Background(), deliveryapp.IssueTicketInput{
		ContractID: uuid.New(),
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   uuid.New(),
		ViewerID:   uuid.New(),
		Surface:    deliveryapp.SurfaceMarketplace,
		Placement:  "marketplace_home_banner",
	})
	require.ErrorIs(t, err, deliveryapp.ErrPlacementNotBillable)
}

// MUST-PASS billability matrix â€” the single rule that replaced
// TargetType.IsV1Billable for delivery decisions.
func TestBillableForContractKind_Matrix(t *testing.T) {
	internal := "internal"
	external := "external"

	require.True(t, promoentity.IsBillableForContractKind(internal, promoentity.TargetTypeForSale))
	require.True(t, promoentity.IsBillableForContractKind(internal, promoentity.TargetTypeAuction))
	require.False(t, promoentity.IsBillableForContractKind(internal, promoentity.TargetTypeExternalCreative),
		"an internal contract must never bill an external creative")

	require.True(t, promoentity.IsBillableForContractKind(external, promoentity.TargetTypeExternalCreative),
		"an external contract bills its external_creative object")
	require.False(t, promoentity.IsBillableForContractKind(external, promoentity.TargetTypeForSale),
		"an external contract must never bill a for_sale listing")
	require.False(t, promoentity.IsBillableForContractKind(external, promoentity.TargetTypeAuction))

	// Fail closed on an unknown kind.
	require.False(t, promoentity.IsBillableForContractKind("", promoentity.TargetTypeForSale))
	require.False(t, promoentity.IsBillableForContractKind("unknown", promoentity.TargetTypeForSale))
}

// The Commerce surface/placement pair must be registered as billable.
func TestV1Placements_IncludesCommerce(t *testing.T) {
	require.Contains(t, deliveryapp.V1Placements, deliveryapp.PlacementFeedSlot1)
	require.Contains(t, deliveryapp.V1Placements, deliveryapp.PlacementFeedSlot2)
	require.Contains(t, deliveryapp.V1Placements, deliveryapp.PlacementMarketplaceForSale)
	require.Contains(t, deliveryapp.V1Placements, deliveryapp.PlacementMarketplaceAuction)
}
