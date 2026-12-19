//go:build integration

package application_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// HIGH-1 — External Create must reject >1 target BEFORE any financial mutation
// ============================================================================

// An external contract with two targets must fail with the BUSINESS error, and
// must leave no trace: no contract row, no allocation account, no credit
// movement, no billing obligation, no targets.
func TestExternalCreate_TwoTargetsRejectedBeforeFinancialMutation(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	ctx := context.Background()
	seller := h.newSeller(t, 100_000)
	// Two distinct, structurally valid for_sale targets so the ONLY reason for
	// rejection is the external single-object rule.
	_ = h.newTarget(t, seller)
	_ = h.newTarget(t, seller)

	var creditBefore int64
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL
	`, finance.AccountPromotionCredit, seller).Scan(&creditBefore))
	require.Equal(t, int64(100_000), creditBefore)

	_, err := h.svc.Create(ctx, application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindExternal,
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
		Targets: []application.PromotionTargetInput{
			{TargetType: "for_sale", TargetID: uuid.New()},
			{TargetType: "for_sale", TargetID: uuid.New()},
		},
	})
	require.ErrorIs(t, err, application.ErrExternalSingleTarget,
		"the seller must receive the business error, not a raw 23505")

	// --- No financial mutation ---
	var creditAfter int64
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL
	`, finance.AccountPromotionCredit, seller).Scan(&creditAfter))
	require.Equal(t, creditBefore, creditAfter, "credit must not be debited")

	var contracts, allocations, billings, targets int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_contracts WHERE seller_id = $1`, seller).Scan(&contracts))
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM financial_accounts WHERE account_type = $1 AND user_id = $2`,
		finance.AccountPromotionAllocation, seller).Scan(&allocations))
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM billing_transactions WHERE payer_id = $1`, seller).Scan(&billings))
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_contract_targets t
		 JOIN promotion_contracts c ON c.id = t.contract_id WHERE c.seller_id = $1`, seller).Scan(&targets))

	require.Zero(t, contracts, "no contract row may be created")
	require.Zero(t, allocations, "no allocation account may be created")
	require.Zero(t, billings, "no billing obligation may be created")
	require.Zero(t, targets, "no target may be seeded")
}

// A single External creative with media is accepted; the DB partial index on
// external_ad remains the second line of defence.
func TestExternalCreate_SingleCreativeAccepted(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	h.setFakeMediaValidator()

	ctx := context.Background()
	seller := h.newSeller(t, 100_000)

	_, err := h.svc.Create(ctx, application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindExternal,
		BudgetRupiah:   30_000,
		DurationDays:   3,
		Nationwide:     true,
		IdempotencyKey: uuid.New().String(),
		Creative: &entity.ExternalCreativeInput{
			ObjectName:     "Ad Object",
			Headline:       "Ad Headline",
			Description:    stringPtr("Ad description"),
			CTAType:        "LEARN_MORE",
			DestinationURL: "https://example.test",
			Media: []entity.ExternalCreativeMediaInput{
				{StorageKey: "images/commerce/ad.jpg"},
			},
		},
	})
	require.NoError(t, err, "a single external creative config must be accepted")

	var targets, creatives int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM promotion_contract_targets t
		JOIN promotion_contracts c ON c.id = t.contract_id
		WHERE c.seller_id = $1
	`, seller).Scan(&targets))
	require.Zero(t, targets, "external config must not create a target row")
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM promotion_contract_creatives cc
		JOIN promotion_contracts c ON c.id = cc.contract_id
		WHERE c.seller_id = $1
	`, seller).Scan(&creatives))
	require.Equal(t, 1, creatives, "external config owns exactly one creative")
}

func stringPtr(s string) *string { return &s }

// ============================================================================
// PRIORITY 4.3 — Pause vs Qualification concurrency
// ============================================================================

// Records a QVI for a ticket that has ALREADY been paused out. The ticket is
// invalidated by the pause, so qualification must refuse and charge nothing.
//
// This exercises the real lock order: the pause committed first, so the
// qualify path observes an invalidated ticket under its own FOR UPDATE lock.
func TestPauseThenQualify_ChargeNeverHappens(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)

	ctx := context.Background()
	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	viewer := h.newViewer(t)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, contract.Status)

	ticket, err := h.deliver.IssueTicket(ctx, deliveryApp.IssueTicketInput{
		ContractID: contract.ID,
		TargetType: "for_sale",
		TargetID:   target,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.NoError(t, err)
	require.NotNil(t, ticket)

	allocationBefore := h.contractAllocation(t, contract.ID)

	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{
		SellerID: seller, ContractID: contract.ID,
	}))

	// Backdate so the only reason for refusal is the pause, not ticket age.
	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_delivery_tickets SET issued_at = now() - interval '5 seconds' WHERE id = $1
	`, ticket.ID)
	require.NoError(t, err)

	_, _, qviErr := h.deliver.RecordQualifiedView(ctx, deliveryApp.RecordQualifiedViewInput{
		TicketID:           ticket.ID,
		ViewerID:           viewer,
		EvidenceID:         uuid.New(),
		MinVisibleFraction: 0.9,
		ContinuousMS:       2000,
		SampleCount:        5,
	})
	require.Error(t, qviErr, "qualification after pause must fail")

	require.Equal(t, allocationBefore, h.contractAllocation(t, contract.ID),
		"no charge may occur after the pause committed")

	var qviCount int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`,
		contract.ID).Scan(&qviCount))
	require.Zero(t, qviCount, "no Qualified Impression may exist")
}

// Concurrency: pause and qualification raced in goroutines. Exactly ONE of the
// two legal outcomes must hold, and the ledger must agree with it:
//   - qualify won  → allocation decreased by exactly one charge, QVI exists;
//   - pause won    → allocation unchanged, no QVI.
//
// Either way the ledger is never double-charged and never charged for a ticket
// that was invalidated while the contract was paused.
func TestPauseQualifyRace_LedgerStaysConsistent(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)

	ctx := context.Background()
	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	viewer := h.newViewer(t)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)

	ticket, err := h.deliver.IssueTicket(ctx, deliveryApp.IssueTicketInput{
		ContractID: contract.ID,
		TargetType: "for_sale",
		TargetID:   target,
		ViewerID:   viewer,
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.NoError(t, err)

	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_delivery_tickets SET issued_at = now() - interval '5 seconds' WHERE id = $1
	`, ticket.ID)
	require.NoError(t, err)

	allocationBefore := h.contractAllocation(t, contract.ID)

	var wg sync.WaitGroup
	var pauseErr, qviErr error
	start := make(chan struct{})
	wg.Add(2)

	go func() {
		defer wg.Done()
		<-start
		pauseErr = h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contract.ID})
	}()
	go func() {
		defer wg.Done()
		<-start
		_, _, qviErr = h.deliver.RecordQualifiedView(ctx, deliveryApp.RecordQualifiedViewInput{
			TicketID:           ticket.ID,
			ViewerID:           viewer,
			EvidenceID:         uuid.New(),
			MinVisibleFraction: 0.9,
			ContinuousMS:       2000,
			SampleCount:        5,
		})
	}()

	close(start)
	wg.Wait()

	require.NoError(t, pauseErr, "pause must succeed regardless of the race outcome")

	allocationAfter := h.contractAllocation(t, contract.ID)
	var qviCount int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`,
		contract.ID).Scan(&qviCount))

	charged := allocationBefore - allocationAfter
	switch {
	case qviErr == nil:
		// Qualification won the race: exactly one charge was booked.
		require.Equal(t, 1, qviCount, "qualify-won outcome must persist exactly one QVI")
		require.Greater(t, charged, int64(0), "qualify-won outcome must charge")
	default:
		// Pause won the race: nothing was charged and no QVI exists.
		require.Zero(t, qviCount, "pause-won outcome must leave no QVI")
		require.Zero(t, charged, "pause-won outcome must not charge")
	}
}
