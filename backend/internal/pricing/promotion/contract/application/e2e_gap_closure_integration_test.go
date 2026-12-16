//go:build integration

// E2E gap closure: terminal-state negative paths the lifecycle requires but
// no existing test pins down. Uses only the canonical service boundary and
// deterministic (non-gateway) settlement; no Midtrans, no new framework.
package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
)

// A rejected campaign is a closed door: no approval, no funding, no payment
// intent, no delivery — for Internal and External alike.
func TestE2E_RejectedCannotBePaidFundedOrDelivered(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	h.setFakeMediaValidator()
	ctx := context.Background()

	// Internal rejection.
	seller := h.newSeller(t, 50_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)
	rejected, err := h.svc.Reject(ctx, admin, res.Contract.ID, "Tidak sesuai")
	require.NoError(t, err)
	require.Equal(t, entity.StatusRejected, rejected.Status)

	_, err = h.svc.Approve(ctx, admin, rejected.ID)
	require.ErrorIs(t, err, application.ErrPromotionNotPendingReview)

	_, err = h.deliver.IssueTicket(ctx, deliveryApp.IssueTicketInput{
		ContractID: rejected.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   target,
		ViewerID:   h.newViewer(t),
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryApp.ErrContractNotActive)

	finalized, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, finalized, "rejected campaigns are never selected by the sweep")

	got, err := h.svc.Get(ctx, seller, rejected.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusRejected, got.Status)
	require.Equal(t, 0, h.countBilling(t, got.ID))
	require.Equal(t, int64(50_000), h.balanceOf(t, "PROMOTION_CREDIT", seller))
	var payments int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM payments`).Scan(&payments))
	require.Equal(t, 0, payments)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.approved", got.ID))

	// External rejection: creative exists but is never funded.
	extSeller := h.newSeller(t, 50_000)
	extRes, err := h.submitExternalCreative(t, extSeller, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	extRejected, err := h.svc.Reject(ctx, admin, extRes.Contract.ID, "Tidak sesuai")
	require.NoError(t, err)
	require.Equal(t, entity.StatusRejected, extRejected.Status)
	_, err = h.svc.Approve(ctx, admin, extRejected.ID)
	require.ErrorIs(t, err, application.ErrPromotionNotPendingReview)
	require.Equal(t, 0, h.countBilling(t, extRejected.ID))
	require.Equal(t, int64(50_000), h.balanceOf(t, "PROMOTION_CREDIT", extSeller))
}

// A pending campaign never expires on its own: the sweep ignores it, it
// holds no money, and it remains approvable afterwards.
func TestE2E_PendingReviewNeverExpires(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	ctx := context.Background()

	seller := h.newSeller(t, 50_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)

	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts SET created_at = clock_timestamp() - interval '30 days'
		WHERE id = $1`, res.Contract.ID)
	require.NoError(t, err)

	finalized, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, finalized)

	still, err := h.svc.Get(ctx, seller, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPendingReview, still.Status)
	require.Equal(t, 0, h.countBilling(t, still.ID))
	require.Equal(t, int64(0), h.contractAllocation(t, still.ID))

	admin := ensureTestAdmin(t, h.tdb)
	approved, err := h.svc.Approve(ctx, admin, still.ID)
	require.NoError(t, err, "an unexpired pending campaign must still be approvable")
	require.Equal(t, entity.StatusActive, approved.Status, "full-credit approval activates")
	require.Equal(t, int64(30_000), h.contractAllocation(t, approved.ID))
}

// External full-credit approval activates atomically with no billing — the
// same unified funding path as Internal, with a campaign-owned creative.
func TestE2E_ExternalFullCreditActivatesWithoutBilling(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	h.setFakeMediaValidator()
	ctx := context.Background()

	seller := h.newSeller(t, 30_000)
	res, err := h.submitExternalCreative(t, seller, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)

	active, err := h.svc.Approve(ctx, admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.Equal(t, int64(30_000), active.CreditAppliedRupiah)
	require.Equal(t, int64(0), active.AmountDueRupiah)
	require.Equal(t, 0, h.countBilling(t, active.ID))
	require.Equal(t, int64(30_000), h.contractAllocation(t, active.ID))
	require.False(t, active.PlannedStart.IsZero())
}

// A prepared campaign (approved but not fully funded) cannot deliver:
// no tickets, no qualification, no charges — for Internal and External.
func TestE2E_PreparedCannotDeliver(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	h.setFakeMediaValidator()
	ctx := context.Background()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)
	prepared, err := h.svc.Approve(ctx, admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)

	_, err = h.deliver.IssueTicket(ctx, deliveryApp.IssueTicketInput{
		ContractID: prepared.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   target,
		ViewerID:   h.newViewer(t),
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryApp.ErrContractNotActive)

	extSeller := h.newSeller(t, 0)
	extRes, err := h.submitExternalCreative(t, extSeller, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	extPrepared, err := h.svc.Approve(ctx, admin, extRes.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, extPrepared.Status)
	creative, _, err := h.svc.GetCreative(ctx, extPrepared.ID)
	require.NoError(t, err)
	_, err = h.deliver.IssueTicket(ctx, deliveryApp.IssueTicketInput{
		ContractID: extPrepared.ID,
		TargetType: promoentity.TargetTypeExternalCreative,
		TargetID:   creative.ID,
		ViewerID:   h.newViewer(t),
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryApp.ErrContractNotActive)

	var tickets, qvis int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_delivery_tickets`).Scan(&tickets))
	require.Equal(t, 0, tickets)
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_qualified_impressions`).Scan(&qvis))
	require.Equal(t, 0, qvis)
}

// A finalized campaign cannot deliver: no new tickets, and outstanding
// issued tickets are dead for qualification.
func TestE2E_FinalizedCannotDeliver(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 100_000)
	viewer := h.newViewer(t)
	target := h.newTarget(t, seller)
	active, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal, BudgetRupiah: 100_000,
		DurationDays: 3, Nationwide: true,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: target}},
		IdempotencyKey: uuid.New().String(),
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)

	ticket, err := h.deliver.IssueTicket(ctx, deliveryApp.IssueTicketInput{
		ContractID: active.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   target,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.NoError(t, err)

	require.NoError(t, h.finalizeContract(t, seller, active.ID))

	_, err = h.deliver.IssueTicket(ctx, deliveryApp.IssueTicketInput{
		ContractID: active.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   target,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryApp.ErrContractNotActive)

	_, _, err = h.deliver.RecordQualifiedView(ctx, deliveryApp.RecordQualifiedViewInput{
		TicketID: ticket.ID, ViewerID: viewer, EvidenceID: uuid.New(),
		MinVisibleFraction: 0.8, ContinuousMS: 1200, SampleCount: 5,
	})
	require.Error(t, err, "an invalidated ticket must not qualify")
	require.True(t,
		err == deliveryApp.ErrTicketNotIssued || err == deliveryApp.ErrContractNotActive,
		"unexpected qualification error: %v", err)

	var qvis, releases int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`, active.ID).Scan(&qvis))
	require.Equal(t, 0, qvis)
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"promotion_allocation_release_"+active.ID.String()).Scan(&releases))
	require.Equal(t, 1, releases, "allocation released exactly once")
}
