//go:build integration

package application_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	contractentity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/stretchr/testify/require"
)

func (h *deliveryHarness) backdateTicket(t *testing.T, ticketID uuid.UUID) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_delivery_tickets
		SET issued_at = NOW() - INTERVAL '2 seconds'
		WHERE id = $1
	`, ticketID)
	require.NoError(t, err)
}

func (h *deliveryHarness) recordQVI(
	ticketID, viewerID, evidenceID uuid.UUID,
	minVisibleFraction float64,
	continuousMS int64,
	sampleCount int,
) (*deliveryentity.QualifiedImpression, bool, error) {
	return h.delivery.RecordQualifiedView(context.Background(), deliveryapp.RecordQualifiedViewInput{
		TicketID:           ticketID,
		ViewerID:           viewerID,
		EvidenceID:         evidenceID,
		MinVisibleFraction: minVisibleFraction,
		ContinuousMS:       continuousMS,
		SampleCount:        sampleCount,
	})
}

func (h *deliveryHarness) qviFixture(t *testing.T, budget int64) (*contractentity.Contract, uuid.UUID, uuid.UUID, *deliveryentity.DeliveryTicket) {
	t.Helper()
	h.seedConfig(t, 7500, 10_000)
	seller := h.newSeller(t, 100_000)
	target := h.newForSale(t, seller)
	c := h.createContract(t, seller, contractentity.KindInternal, budget, 3)
	h.agePacingWindow(t, c.ID, 2*time.Hour)
	viewer := h.newViewer(t)
	ticket := h.issue(t, c, promoentity.TargetTypeForSale, target, viewer, 15*time.Minute)
	h.backdateTicket(t, ticket.ID)
	return c, seller, viewer, ticket
}

func TestQVI_ValidEvidenceChargesExactlyOnce(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)
	revenueBefore := h.platformRevenue(t)

	evidenceID := uuid.New()
	qi, duplicate, err := h.recordQVI(ticket.ID, viewer, evidenceID, 0.8, 1200, 5)
	require.NoError(t, err)
	require.False(t, duplicate)
	require.NotNil(t, qi)
	require.Equal(t, c.ID, qi.ContractID)
	require.Equal(t, ticket.ID, qi.TicketID)
	require.Equal(t, "feed", qi.Surface)
	require.Equal(t, "feed_slot_1", qi.Placement)
	require.Equal(t, evidenceID, qi.EvidenceID)
	require.Equal(t, 0.8, qi.MinVisibleFraction)
	require.Equal(t, int64(1200), qi.ContinuousMS)
	require.Equal(t, 5, qi.SampleCount)
	require.Equal(t, int64(1), qi.SequenceN)
	require.Equal(t, int64(7), qi.ChargeRupiah)

	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore-qi.ChargeRupiah, h.allocationBalance(t, seller, c.ID))
	require.Equal(t, revenueBefore+qi.ChargeRupiah, h.platformRevenue(t))
	require.Equal(t, "consumed", h.ticketStatus(t, ticket.ID))

	// Response-timeout retry: same ticket, new HTTP attempt → idempotent
	// success, exactly the same QI and ledger row.
	retry, duplicate, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.9, 1500, 6)
	require.NoError(t, err)
	require.True(t, duplicate)
	require.Equal(t, qi.ID, retry.ID)
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore-qi.ChargeRupiah, h.allocationBalance(t, seller, c.ID))
}

func TestQVI_EvidenceBelowBaselineRejected(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, _, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)

	cases := []struct {
		name       string
		fraction   float64
		continuous int64
		samples    int
	}{
		{name: "below_50_percent", fraction: 0.49, continuous: 1200, samples: 5},
		{name: "below_1000ms", fraction: 0.8, continuous: 999, samples: 5},
		{name: "too_few_samples", fraction: 0.8, continuous: 1200, samples: 1},
		{name: "above_100_percent", fraction: 1.01, continuous: 1200, samples: 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := h.recordQVI(ticket.ID, ticket.ViewerID, uuid.New(), tc.fraction, tc.continuous, tc.samples)
			require.ErrorIs(t, err, deliveryapp.ErrEvidenceInsufficient)
			require.Equal(t, 0, h.countQI(t, c.ID))
			require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
			require.Equal(t, allocBefore, h.allocationBalance(t, seller, c.ID))
			require.Equal(t, "issued", h.ticketStatus(t, ticket.ID))
		})
	}

	// Nil evidence identity is rejected before any write.
	_, _, err := h.recordQVI(ticket.ID, ticket.ViewerID, uuid.Nil, 0.8, 1200, 5)
	require.Error(t, err)
	require.Equal(t, 0, h.countQI(t, c.ID))

	// The ticket remains usable after invalid evidence.
	_, _, err = h.recordQVI(ticket.ID, ticket.ViewerID, uuid.New(), 0.5, 1000, 2)
	require.NoError(t, err)
	require.Equal(t, 1, h.countQI(t, c.ID))
}

func TestQVI_WrongViewerAndEvidenceReplay(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	otherViewer := h.newViewer(t)

	_, _, err := h.recordQVI(ticket.ID, otherViewer, uuid.New(), 0.8, 1200, 5)
	require.ErrorIs(t, err, deliveryapp.ErrTicketViewerMismatch)
	require.Equal(t, 0, h.countQI(t, c.ID))

	evidenceID := uuid.New()
	first, _, err := h.recordQVI(ticket.ID, viewer, evidenceID, 0.8, 1200, 5)
	require.NoError(t, err)

	secondTicket := h.issue(t, c, promoentity.TargetTypeForSale, first.TargetID, viewer, 15*time.Minute)
	h.backdateTicket(t, secondTicket.ID)

	_, _, err = h.recordQVI(secondTicket.ID, viewer, evidenceID, 0.8, 1200, 5)
	require.ErrorIs(t, err, deliveryapp.ErrEvidenceReplay)
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, "issued", h.ticketStatus(t, secondTicket.ID))

	_, _, err = h.recordQVI(secondTicket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.NoError(t, err)
	require.Equal(t, 2, h.countQI(t, c.ID))
	require.Equal(t, 2, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, int64(50_000-15), h.allocationBalance(t, seller, c.ID))
}

func TestQVI_ConcurrentSameTicketSingleCharge(t *testing.T) {
	h := newDeliveryHarness(t)
	c, _, viewer, ticket := h.qviFixture(t, 50_000)

	const workers = 8
	var wg sync.WaitGroup
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err, "all callers must observe the idempotent QVI")
	}
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, "consumed", h.ticketStatus(t, ticket.ID))
}

func TestQVI_ConcurrentDifferentTicketsUniqueSequence(t *testing.T) {
	h := newDeliveryHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seller := h.newSeller(t, 100_000)
	target := h.newForSale(t, seller)
	c := h.createContract(t, seller, contractentity.KindInternal, 50_000, 3)
	h.agePacingWindow(t, c.ID, 2*time.Hour)

	const tickets = 4
	ids := make([]uuid.UUID, 0, tickets)
	viewers := make([]uuid.UUID, 0, tickets)
	for i := 0; i < tickets; i++ {
		viewer := h.newViewer(t)
		ticket := h.issue(t, c, promoentity.TargetTypeForSale, target, viewer, 15*time.Minute)
		h.backdateTicket(t, ticket.ID)
		ids = append(ids, ticket.ID)
		viewers = append(viewers, viewer)
	}

	var wg sync.WaitGroup
	errs := make(chan error, tickets)
	for i := range ids {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, _, err := h.recordQVI(ids[idx], viewers[idx], uuid.New(), 0.8, 1200, 5)
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	require.Equal(t, tickets, h.countQI(t, c.ID))
	require.Equal(t, tickets, h.qiLedgerTxCountForContract(t, c.ID))
	got := h.qiBySequence(t, c.ID)
	require.Equal(t, map[int64]int64{1: 7, 2: 8, 3: 7, 4: 8}, got)
}

func TestQVI_ExpiredTicketRejected(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)

	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_delivery_tickets
		SET issued_at = NOW() - INTERVAL '5 minutes',
		    expires_at = NOW() - INTERVAL '1 minute'
		WHERE id = $1
	`, ticket.ID)
	require.NoError(t, err)

	_, _, err = h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.ErrorIs(t, err, deliveryapp.ErrTicketExpired)
	require.Equal(t, 0, h.countQI(t, c.ID))
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore, h.allocationBalance(t, seller, c.ID))
}

func TestQVI_FinanceFailureRollsBackWholeTransaction(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)

	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE financial_accounts
		SET balance = 0
		WHERE account_type = 'PROMOTION_ALLOCATION'
		  AND user_id = $1
		  AND holder_id = $2
	`, seller, c.ID)
	require.NoError(t, err)

	_, _, err = h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.ErrorIs(t, err, financeapp.ErrPromotionAllocationInsufficient)
	require.Equal(t, 0, h.countQI(t, c.ID), "QI insert must roll back with the failed charge")
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, "issued", h.ticketStatus(t, ticket.ID))

	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE financial_accounts
		SET balance = $3
		WHERE account_type = 'PROMOTION_ALLOCATION'
		  AND user_id = $1
		  AND holder_id = $2
	`, seller, c.ID, allocBefore)
	require.NoError(t, err)

	_, _, err = h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.NoError(t, err)
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
}

func TestQVI_TargetIneligibleAtTransactionBoundaryRejected(t *testing.T) {
	tdb, financeSvc, contractSvc, deliveryRepo := setupDeliveryHarnessBase(t)
	h := newDeliveryHarnessWithEligibility(t, tdb, financeSvc, contractSvc, deliveryRepo,
		&stubEligibility{preflightOperable: true, txBoundaryOperable: false})

	h.seedConfig(t, 7500, 10_000)
	seller := h.newSeller(t, 100_000)
	target := h.newForSale(t, seller)
	c := h.createContract(t, seller, contractentity.KindInternal, 50_000, 3)
	h.agePacingWindow(t, c.ID, 2*time.Hour)
	viewer := h.newViewer(t)
	ticket := h.issue(t, c, promoentity.TargetTypeForSale, target, viewer, 15*time.Minute)
	h.backdateTicket(t, ticket.ID)

	_, _, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	var ineligible *deliveryapp.ErrTargetIneligible
	require.ErrorAs(t, err, &ineligible)
	require.Equal(t, 0, h.countQI(t, c.ID))
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
}

func TestQVI_SelfDeliveryRejected(t *testing.T) {
	h := newDeliveryHarness(t)
	h.seedConfig(t, 7500, 10_000)
	seller := h.newSeller(t, 100_000)
	target := h.newForSale(t, seller)
	c := h.createContract(t, seller, contractentity.KindInternal, 50_000, 3)
	h.agePacingWindow(t, c.ID, 2*time.Hour)

	ticketID := uuid.New()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO promotion_delivery_tickets (
			id, contract_id, target_type, target_id, viewer_id,
			surface, placement, status, issued_at, expires_at, created_at
		) VALUES ($1, $2, 'for_sale', $3, $4, 'feed', 'feed_slot_1', 'issued',
		          NOW() - INTERVAL '2 seconds', NOW() + INTERVAL '15 minutes', NOW())
	`, ticketID, c.ID, target, seller)
	require.NoError(t, err)

	_, _, err = h.recordQVI(ticketID, seller, uuid.New(), 0.8, 1200, 5)
	require.ErrorIs(t, err, deliveryapp.ErrTicketSelfDelivery)
	require.Equal(t, 0, h.countQI(t, c.ID))
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
}
