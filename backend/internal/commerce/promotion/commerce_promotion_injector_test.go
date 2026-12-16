package commercepromotion

import (
	"testing"

	"github.com/google/uuid"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// TAB SEPARATION â€” the owner rule "no For Sale ad in Auction, or vice versa"
//
// This is the first of two enforced layers. DeliveryService already refuses a
// ticket whose placement/target pair is wrong (PlacementTargetTypes); this
// layer refuses to even ASSEMBLE a cross-tab card, so no hydration, ticket, or
// exposure can ever happen for it.
// ============================================================================

func TestPlacementForSale_AcceptsForSaleAndExternalOnly(t *testing.T) {
	p := PlacementForSale

	require.True(t, p.accepts(string(promoentity.TargetTypeForSale)))
	require.True(t, p.accepts(string(promoentity.TargetTypeExternalCreative)),
		"an external creative is a generic business ad and is eligible in both tabs")

	require.False(t, p.accepts(string(promoentity.TargetTypeAuction)),
		"CRITICAL: an auction must never appear on the For Sale tab")
	require.False(t, p.accepts("unknown"))
	require.False(t, p.accepts(""))
}

func TestPlacementAuction_AcceptsAuctionAndExternalOnly(t *testing.T) {
	p := PlacementAuction

	require.True(t, p.accepts(string(promoentity.TargetTypeAuction)))
	require.True(t, p.accepts(string(promoentity.TargetTypeExternalCreative)))

	require.False(t, p.accepts(string(promoentity.TargetTypeForSale)),
		"CRITICAL: a For Sale listing must never appear on the Auction tab")
	require.False(t, p.accepts("unknown"))
	require.False(t, p.accepts(""))
}

// The two tabs must be mutually exclusive for COMMERCE listings while sharing
// exactly the external creative.
func TestPlacements_CommerceListingsAreMutuallyExclusive(t *testing.T) {
	forSale := PlacementForSale.acceptedTargets()
	auction := PlacementAuction.acceptedTargets()

	require.NotContains(t, forSale, string(promoentity.TargetTypeAuction))
	require.NotContains(t, auction, string(promoentity.TargetTypeForSale))

	for _, tt := range []promoentity.TargetType{
		promoentity.TargetTypeForSale,
		promoentity.TargetTypeAuction,
		promoentity.TargetTypeExternalCreative,
	} {
		onForSale := PlacementForSale.accepts(string(tt))
		onAuction := PlacementAuction.accepts(string(tt))
		if tt == promoentity.TargetTypeExternalCreative {
			require.True(t, onForSale && onAuction, "external creative must be eligible on both tabs")
			continue
		}
		require.False(t, onForSale && onAuction,
			"a commerce listing must never be eligible on both tabs (%s)", tt)
	}
}

// Both placements map to the single canonical marketplace surface, and both are
// registered as billable placements. If either drifts, ticket issuance fails.
func TestPlacements_UseCanonicalMarketplaceSurface(t *testing.T) {
	require.Equal(t, "marketplace", PlacementForSale.surface())
	require.Equal(t, "marketplace", PlacementAuction.surface())
	require.Equal(t, "marketplace_for_sale", string(PlacementForSale))
	require.Equal(t, "marketplace_auction", string(PlacementAuction))
}

// The wire contract: exactly one card per page, with an explicit inject_at.
func TestToWire_EmitsOneCardWithInjectAt(t *testing.T) {
	items := []PromotedItem{{
		InjectAt: 2,
		Payload:  map[string]interface{}{"type": "promoted_for_sale", "contract_id": "abc"},
	}}

	wire := ToWire(items)
	require.Len(t, wire, 1)
	require.Equal(t, 2, wire[0]["inject_at"])
	require.Equal(t, "promoted_for_sale", wire[0]["type"])
	require.Equal(t, "abc", wire[0]["contract_id"])
}

func TestToWire_EmptyIsNil(t *testing.T) {
	require.Nil(t, ToWire(nil))
	require.Nil(t, ToWire([]PromotedItem{}))
}

// Slot policy: one card maximum, deduped by target and by seller.
func TestApplySlotPolicy_OnePerPageAndDeduped(t *testing.T) {
	sellerA := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	sellerB := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	target1 := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	target2 := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	view := func(seller, target uuid.UUID) *promoTargetView {
		return &promoTargetView{
			SellerID:   seller,
			TargetType: promoentity.TargetTypeForSale,
			TargetID:   target,
		}
	}

	items := []hydratedPromotion{
		{View: view(sellerA, target1), SellerID: sellerA},
		{View: view(sellerA, target2), SellerID: sellerA}, // same seller â†’ dropped
		{View: view(sellerB, target2), SellerID: sellerB}, // would be second card â†’ dropped
	}

	out := applySlotPolicy(items)
	require.Len(t, out, 1, "owner decision: exactly one promoted card per page")
	require.Equal(t, sellerA, out[0].SellerID)
}
