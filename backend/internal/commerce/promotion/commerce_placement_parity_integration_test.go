//go:build integration

package commercepromotion_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	contractEntity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// PARITY PROOF â€” Marketplace For Sale tab
// ============================================================================

// A for_sale promotion bills on the For Sale placement: ticket carries the
// marketplace surface + tab placement, qualification succeeds, and exactly one
// charge moves from the allocation to platform revenue.
func TestMarketplaceForSale_ForSalePlacement_BillsCanonically(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	seller := h.newSeller(t)
	viewer := h.newUser(t)
	h.seedCredit(t, seller, 30_000)

	forSaleID := h.seedForSale(t, seller)
	contract := h.activeContract(t, seller, forSaleID, contractEntity.KindInternal, "for_sale")

	before := h.allocationBalance(t, contract.ID)
	require.Equal(t, int64(30_000), before)

	ticketID, err := h.qualify(t, contract.ID, forSaleID, viewer,
		string(deliveryApp.PlacementMarketplaceForSale), promoentity.TargetTypeForSale)
	require.NoError(t, err, "qualification must succeed on the For Sale placement")

	surface, placement := h.ticketPlacement(t, ticketID)
	require.Equal(t, "marketplace", surface)
	require.Equal(t, "marketplace_for_sale", placement)

	require.Equal(t, 1, h.qviCount(t, contract.ID), "exactly one Qualified Impression")

	after := h.allocationBalance(t, contract.ID)
	require.Equal(t, before-7, after,
		"CPM 7500 â†’ first impression charges floor(1*7500/1000) = 7 rupiah")
}

// ============================================================================
// PARITY PROOF â€” Marketplace Auction tab
// ============================================================================

// An auction promotion bills on the Auction placement with the SAME rule.
func TestMarketplaceAuction_AuctionPlacement_BillsCanonically(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	seller := h.newSeller(t)
	viewer := h.newUser(t)
	h.seedCredit(t, seller, 30_000)

	auctionID := h.seedAuction(t, seller)
	contract := h.activeContract(t, seller, auctionID, contractEntity.KindInternal, "auction")

	before := h.allocationBalance(t, contract.ID)
	require.Equal(t, int64(30_000), before)

	ticketID, err := h.qualify(t, contract.ID, auctionID, viewer,
		string(deliveryApp.PlacementMarketplaceAuction), promoentity.TargetTypeAuction)
	require.NoError(t, err, "qualification must succeed on the Auction placement")

	surface, placement := h.ticketPlacement(t, ticketID)
	require.Equal(t, "marketplace", surface)
	require.Equal(t, "marketplace_auction", placement)

	require.Equal(t, 1, h.qviCount(t, contract.ID))
	require.Equal(t, before-7, h.allocationBalance(t, contract.ID))
}

// ============================================================================
// TAB SEPARATION â€” enforced by the delivery authority, not just the bridge
// ============================================================================

// A for_sale target must be REFUSED on the Auction placement, and an auction
// target must be REFUSED on the For Sale placement. This is the second layer
// (the bridge filter is the first); both must hold independently.
func TestCommercePlacements_CrossTabTicketsRefused(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	viewer := h.newUser(t)

	// A seller may hold only ONE non-finalized internal contract, so the two
	// cross-tab attempts use two different sellers.
	forSaleSeller := h.newSeller(t)
	h.seedCredit(t, forSaleSeller, 30_000)
	forSaleID := h.seedForSale(t, forSaleSeller)
	forSaleContract := h.activeContract(t, forSaleSeller, forSaleID, contractEntity.KindInternal, "for_sale")

	auctionSeller := h.newSeller(t)
	h.seedCredit(t, auctionSeller, 30_000)
	auctionID := h.seedAuction(t, auctionSeller)
	auctionContract := h.activeContract(t, auctionSeller, auctionID, contractEntity.KindInternal, "auction")

	// For Sale listing on the AUCTION placement.
	_, err := h.issueTicket(t, forSaleContract.ID, forSaleID, viewer,
		string(deliveryApp.PlacementMarketplaceAuction), promoentity.TargetTypeForSale)
	require.ErrorIs(t, err, deliveryApp.ErrPlacementNotBillable,
		"a for_sale must never be issued a ticket on the Auction placement")

	// Auction listing on the FOR SALE placement.
	_, err = h.issueTicket(t, auctionContract.ID, auctionID, viewer,
		string(deliveryApp.PlacementMarketplaceForSale), promoentity.TargetTypeAuction)
	require.ErrorIs(t, err, deliveryApp.ErrPlacementNotBillable,
		"an auction must never be issued a ticket on the For Sale placement")

	// Neither refused attempt produced a QVI or a charge.
	require.Zero(t, h.qviCount(t, forSaleContract.ID))
	require.Zero(t, h.qviCount(t, auctionContract.ID))
	require.Equal(t, int64(30_000), h.allocationBalance(t, forSaleContract.ID))
	require.Equal(t, int64(30_000), h.allocationBalance(t, auctionContract.ID))
}

// ============================================================================
// EXTERNAL CREATIVE on both Commerce tabs
// ============================================================================

// The SAME external creative contract may bill on either Commerce placement
// (an external ad is not a commerce listing), proving billability is kind-aware
// rather than hardcoded to a single surface.
func TestCommercePlacements_ExternalCreativeBillsOnBothTabs(t *testing.T) {
	h := newHarness(t)
	h.seedEnabledConfig(t)

	seller := h.newSeller(t)
	viewer := h.newUser(t)
	h.seedCredit(t, seller, 30_000)

	productID := uuid.New()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO external_products (
			id, owner_user_id, title, description, external_url,
			normalized_external_url, review_status, unsafe_url_flag, created_at, updated_at)
		VALUES ($1, $2, 'Ad', 'Ad description', 'https://example.test',
			'https://example.test', 'approved', false, now(), now())
	`, productID, seller)
	require.NoError(t, err)

	// An external creative needs a media row to be operable â€” the canonical
	// checker refuses an external product without media.
	_, err = h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO external_product_media (
			id, external_product_id, media_type, storage_key, url, sort_order, created_at)
		VALUES ($1, $2, 'image', 'images/commerce/ad.jpg', 'https://cdn.test/ad.jpg', 0, now())
	`, uuid.New(), productID)
	require.NoError(t, err)

	contract := h.activeContract(t, seller, productID, contractEntity.KindExternal, "external_creative")

	// The canonical pacing envelope throttles a second delivery that happens
	// immediately after the first charge (expected spend at elapsedâ‰ˆ0 is 0, and
	// any spend exceeds the allowance). This is the SAME rule the Feed uses.
	// Move the window back so a second delivery is legitimately in envelope â€”
	// this does not weaken pacing, it gives the contract legitimate elapsed time.
	h.backdateWindow(t, contract.ID, 24*60*60)

	// For Sale tab.
	ticketID, err := h.qualify(t, contract.ID, productID, viewer,
		string(deliveryApp.PlacementMarketplaceForSale), promoentity.TargetTypeExternalCreative)
	require.NoError(t, err, "an external creative must bill on the For Sale placement")
	_, placement := h.ticketPlacement(t, ticketID)
	require.Equal(t, "marketplace_for_sale", placement)

	// Auction tab (second QVI on the same contract, sequence N=2).
	_, err = h.qualify(t, contract.ID, productID, viewer,
		string(deliveryApp.PlacementMarketplaceAuction), promoentity.TargetTypeExternalCreative)
	require.NoError(t, err, "the same external creative must bill on the Auction placement")

	require.Equal(t, 2, h.qviCount(t, contract.ID))
	// S(2) = floor(2*7500/1000) = 15 â†’ remaining 30_000 - 15.
	require.Equal(t, int64(29_985), h.allocationBalance(t, contract.ID))
}

// ============================================================================
// PLACEMENT REGISTRY â€” both tabs are billable, nothing else is
// ============================================================================

func TestCommercePlacements_RegisteredInCanonicalPlacementSet(t *testing.T) {
	require.Contains(t, deliveryApp.V1Placements, string(deliveryApp.PlacementMarketplaceForSale))
	require.Contains(t, deliveryApp.V1Placements, string(deliveryApp.PlacementMarketplaceAuction))
	require.Contains(t, deliveryApp.V1Placements, deliveryApp.PlacementFeedSlot1,
		"Feed placements must remain billable â€” their rules are unchanged")
	require.Contains(t, deliveryApp.V1Placements, deliveryApp.PlacementFeedSlot2)
}
