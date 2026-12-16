//go:build integration

package commercepromotion_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	commercepromotion "github.com/hishumi/backend/internal/commerce/promotion"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// SELECTION STARVATION â€” finding #2
//
// The narrowing happens INSIDE the selection authority, before the limit is
// applied. A candidate whose target type does not belong on this tab must never
// consume the candidate budget, or an eligible contract would lose its slot.
// ============================================================================

// The FIRST three contracts are for_sale (wrong for the Auction tab); the
// fourth is an auction. The Auction tab must still deliver a card.
func TestSelectionNarrowing_MismatchedCandidatesDoNotStarveTheTab(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	viewer := h.newUser(t)

	// Three internal for_sale contracts from three different sellers (a seller
	// may only hold one non-finalized internal contract).
	var forSaleContracts []uuid.UUID
	for i := 0; i < 3; i++ {
		seller := h.newSeller(t)
		h.seedCredit(t, seller, 30_000)
		forSaleID := h.seedForSale(t, seller)
		c := h.activeContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale")
		forSaleContracts = append(forSaleContracts, c.ID)
	}

	// One eligible auction contract.
	auctionSeller := h.newSeller(t)
	h.seedCredit(t, auctionSeller, 30_000)
	auctionID := h.seedAuction(t, auctionSeller)
	auctionContract := h.activeContract(t, auctionSeller, auctionID, contractEntity.KindInternal, "auction")

	inj := h.buildInjector(t)
	geo := viewercontext.NewGeographyOverlay("", "", "", false, true)

	out := inj.Inject(context.Background(), viewer, geo,
		commercepromotion.PlacementAuction, 10)

	require.Len(t, out, 1,
		"the Auction tab must deliver the eligible auction even though the sample is dominated by for_sale contracts")
	require.Equal(t, auctionContract.ID.String(), out[0].Payload["contract_id"])
	require.Equal(t, "promoted_auction", out[0].Payload["type"])

	// None of the for_sale contracts may appear on the Auction tab.
	for _, id := range forSaleContracts {
		require.NotEqual(t, id.String(), out[0].Payload["contract_id"])
	}
}

// The mirror case: the sample is dominated by auctions and the For Sale tab
// must still find its for_sale contract.
func TestSelectionNarrowing_ForSaleTabFindsForSaleAmongAuctions(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	viewer := h.newUser(t)

	for i := 0; i < 3; i++ {
		seller := h.newSeller(t)
		h.seedCredit(t, seller, 30_000)
		auctionID := h.seedAuction(t, seller)
		h.activeContract(t, seller, auctionID, contractEntity.KindInternal, "auction")
	}

	forSaleSeller := h.newSeller(t)
	h.seedCredit(t, forSaleSeller, 30_000)
	forSaleID := h.seedForSale(t, forSaleSeller)
	forSaleContract := h.activeContract(t, forSaleSeller, forSaleID, contractEntity.KindInternal, "for_sale")

	inj := h.buildInjector(t)
	geo := viewercontext.NewGeographyOverlay("", "", "", false, true)

	out := inj.Inject(context.Background(), viewer, geo,
		commercepromotion.PlacementForSale, 10)

	require.Len(t, out, 1)
	require.Equal(t, forSaleContract.ID.String(), out[0].Payload["contract_id"])
	require.Equal(t, "promoted_for_sale", out[0].Payload["type"])
}

// ============================================================================
// DENSITY â€” exactly one ticketed + exposed card per page per tab
// ============================================================================

// Many eligible contracts are available; the page still receives exactly one
// card, that card carries a ticket AND an exposure, and only one inclusion row
// is written.
func TestCommerceDensity_OneTicketedExposedCardPerPage(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	viewer := h.newUser(t)

	// Four eligible for_sale contracts from four sellers.
	for i := 0; i < 4; i++ {
		seller := h.newSeller(t)
		h.seedCredit(t, seller, 30_000)
		forSaleID := h.seedForSale(t, seller)
		h.activeContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale")
	}

	inj := h.buildInjector(t)
	geo := viewercontext.NewGeographyOverlay("", "", "", false, true)

	out := inj.Inject(context.Background(), viewer, geo,
		commercepromotion.PlacementForSale, 10)

	require.Len(t, out, 1, "owner decision: exactly one promoted card per page")
	require.Equal(t, 1, len(out), "no second card regardless of candidate supply")

	// Exactly one ticket was consumed by this page and it carries an exposure.
	var tickets, inclusions int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM promotion_delivery_tickets WHERE surface = 'marketplace'`).Scan(&tickets))
	require.Equal(t, 1, tickets, "exactly one marketplace ticket per page")

	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM canonical_promotion_delivery_events WHERE event_type = 'included'`).Scan(&inclusions))
	require.Equal(t, 1, inclusions, "exactly one inclusion observation per page")

	require.NotEmpty(t, out[0].Payload["canonical_ticket_id"])
	require.NotEmpty(t, out[0].Payload["canonical_exposure_id"])

	// The sidecar itself must serialize to one wire entry.
	wire := commercepromotion.ToWire(out)
	require.Len(t, wire, 1)
	require.Equal(t, 2, wire[0]["inject_at"])
}

// A second page is an independent delivery event: density is per page, not per
// viewer, and pagination must not accumulate cards within one response.
func TestCommerceDensity_PaginationDoesNotAccumulateWithinAPage(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	viewer := h.newUser(t)
	for i := 0; i < 3; i++ {
		seller := h.newSeller(t)
		h.seedCredit(t, seller, 30_000)
		forSaleID := h.seedForSale(t, seller)
		h.activeContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale")
	}

	inj := h.buildInjector(t)
	geo := viewercontext.NewGeographyOverlay("", "", "", false, true)

	page1 := inj.Inject(context.Background(), viewer, geo, commercepromotion.PlacementForSale, 20)
	page2 := inj.Inject(context.Background(), viewer, geo, commercepromotion.PlacementForSale, 20)

	require.Len(t, page1, 1, "page 1 carries exactly one card")
	require.Len(t, page2, 1, "page 2 carries exactly one card on its own")

	// Each page wrote its own inclusion; neither page duplicated within itself.
	var inclusions int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM canonical_promotion_delivery_events WHERE event_type = 'included'`).Scan(&inclusions))
	require.Equal(t, 2, inclusions, "two pages produce two independent inclusions")
}

// A thin page (fewer organic items than the injection threshold) receives no
// card at all, so the ad can never become the page.
func TestCommerceDensity_ThinPageGetsNoCard(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	viewer := h.newUser(t)
	seller := h.newSeller(t)
	h.seedCredit(t, seller, 30_000)
	forSaleID := h.seedForSale(t, seller)
	h.activeContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale")

	inj := h.buildInjector(t)
	geo := viewercontext.NewGeographyOverlay("", "", "", false, true)

	out := inj.Inject(context.Background(), viewer, geo, commercepromotion.PlacementForSale, 2)
	require.Nil(t, out, "a page with fewer than 3 organic items gets no promoted card")
}
