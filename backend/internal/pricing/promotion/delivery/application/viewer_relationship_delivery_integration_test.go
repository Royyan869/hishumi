//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	contractentity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/stretchr/testify/require"
)

// TestPromotionDelivery_ViewerRelationshipEligibility_RealDB proves against
// real PostgreSQL that the canonical relationship authority is enforced on
// both Promotion delivery boundaries:
//
//  1. viewer with no block/mute receives a ticket and a Qualified Impression;
//  2. viewer blocks seller -> rejected;
//  3. seller blocks viewer -> rejected (block is bidirectional);
//  4. viewer mutes seller -> rejected;
//  5. seller mutes viewer -> allowed (mute is directional);
//  6. block inserted after issuance -> qualification rejected;
//  7. rejected qualification creates no QI, no ledger charge, no balance move.
func TestPromotionDelivery_ViewerRelationshipEligibility_RealDB(t *testing.T) {
	h := newDeliveryHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seller := h.newSeller(t, 100_000)
	contract := h.createContract(t, seller, contractentity.KindInternal, 50_000, 3)
	h.agePacingWindow(t, contract.ID, cpmArithmeticPacingAge)
	target := h.newForSale(t, seller)
	ctx := context.Background()

	ticketCountForViewer := func(viewerID uuid.UUID) int {
		t.Helper()
		var count int
		require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
			SELECT COUNT(*) FROM promotion_delivery_tickets WHERE viewer_id = $1
		`, viewerID).Scan(&count))
		return count
	}
	issue := func(viewerID uuid.UUID) error {
		_, err := h.delivery.IssueTicket(ctx, deliveryapp.IssueTicketInput{
			ContractID: contract.ID,
			TargetType: promoentity.TargetTypeForSale,
			TargetID:   target,
			ViewerID:   viewerID,
			Surface:    deliveryapp.SurfaceFeed,
			Placement:  deliveryapp.PlacementFeedSlot1,
			TTL:        15 * time.Minute,
		})
		return err
	}

	// 2. Viewer blocks seller: rejected, no ticket row.
	blockedViewer := h.newViewer(t)
	_, err := h.tdb.Pool().Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, blockedViewer, seller)
	require.NoError(t, err)
	require.ErrorIs(t, issue(blockedViewer), deliveryapp.ErrViewerIneligible,
		"a viewer who blocked the seller must never receive a delivery ticket")
	require.Zero(t, ticketCountForViewer(blockedViewer), "rejected issuance must not persist a ticket")

	// 3. Seller blocks viewer: bidirectional block still rejects.
	blockingViewer := h.newViewer(t)
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, seller, blockingViewer)
	require.NoError(t, err)
	require.ErrorIs(t, issue(blockingViewer), deliveryapp.ErrViewerIneligible,
		"block is bidirectional: seller blocking viewer must also reject")
	require.Zero(t, ticketCountForViewer(blockingViewer), "rejected issuance must not persist a ticket")

	// 4. Viewer mutes seller: rejected, no ticket row.
	mutingViewer := h.newViewer(t)
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO user_mutes (muter_id, muted_id, created_at)
		VALUES ($1, $2, NOW())
	`, mutingViewer, seller)
	require.NoError(t, err)
	require.ErrorIs(t, issue(mutingViewer), deliveryapp.ErrViewerIneligible,
		"a viewer who muted the seller must never receive a delivery ticket")
	require.Zero(t, ticketCountForViewer(mutingViewer), "rejected issuance must not persist a ticket")

	// 5. Seller mutes viewer: directional mute has no effect -> delivery works.
	mutedBySellerViewer := h.newViewer(t)
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO user_mutes (muter_id, muted_id, created_at)
		VALUES ($1, $2, NOW())
	`, seller, mutedBySellerViewer)
	require.NoError(t, err)
	directionalTicket := h.issue(t, contract, promoentity.TargetTypeForSale, target, mutedBySellerViewer, 15*time.Minute)
	_, err = h.qualify(directionalTicket.ID)
	require.NoError(t, err, "seller muting viewer must not suppress viewer-side promotion delivery")
	require.Equal(t, 1, h.countQI(t, contract.ID))

	// 1. Unrelated viewer: full delivery + qualification still works.
	eligibleViewer := h.newViewer(t)
	ticket := h.issue(t, contract, promoentity.TargetTypeForSale, target, eligibleViewer, 15*time.Minute)
	_, err = h.qualify(ticket.ID)
	require.NoError(t, err)
	require.Equal(t, 2, h.countQI(t, contract.ID))

	qiBefore := h.countQI(t, contract.ID)
	ledgerBefore := h.qiLedgerTxCountForContract(t, contract.ID)
	allocationBefore := h.allocationBalance(t, seller, contract.ID)
	revenueBefore := h.platformRevenue(t)

	// 6. Block lands after issuance: qualification must refuse to bill.
	lateBlockViewer := h.newViewer(t)
	lateTicket := h.issue(t, contract, promoentity.TargetTypeForSale, target, lateBlockViewer, 15*time.Minute)
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO user_blocks (blocker_id, blocked_id, created_at)
		VALUES ($1, $2, NOW())
	`, lateBlockViewer, seller)
	require.NoError(t, err)
	_, err = h.qualify(lateTicket.ID)
	require.ErrorIs(t, err, deliveryapp.ErrViewerIneligible,
		"qualification must not produce a billable delivery for an ineligible viewer")

	// 7. Rejected qualification leaves QI, ledger, allocation and revenue untouched.
	require.Equal(t, qiBefore, h.countQI(t, contract.ID), "blocked qualification must not create a QI")
	require.Equal(t, ledgerBefore, h.qiLedgerTxCountForContract(t, contract.ID),
		"blocked qualification must not write a promotion_qi ledger transaction")
	require.Equal(t, allocationBefore, h.allocationBalance(t, seller, contract.ID),
		"blocked qualification must not move the allocation balance")
	require.Equal(t, revenueBefore, h.platformRevenue(t),
		"blocked qualification must not move platform revenue")
	require.Equal(t, "issued", h.ticketStatus(t, lateTicket.ID),
		"rejected qualification must leave the ticket unconsumed")
}
