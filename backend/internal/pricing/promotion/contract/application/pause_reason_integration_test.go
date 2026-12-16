//go:build integration

package application_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/stretchr/testify/require"
)

// pauseReasonOperability is a deterministic target-operability verdict for the
// automatic-pause tests. The database is real; only the object's eligibility
// changes.
type pauseReasonOperability struct {
	operable map[uuid.UUID]bool
	reason   map[uuid.UUID]string
}

func newPauseReasonOperability() *pauseReasonOperability {
	return &pauseReasonOperability{
		operable: map[uuid.UUID]bool{},
		reason:   map[uuid.UUID]string{},
	}
}

func (m *pauseReasonOperability) setOperable(id uuid.UUID) {
	m.operable[id] = true
	delete(m.reason, id)
}

func (m *pauseReasonOperability) setIneligible(id uuid.UUID, reason string) {
	m.operable[id] = false
	m.reason[id] = reason
}

func (m *pauseReasonOperability) CheckOperability(_ context.Context, _ string, targetID *uuid.UUID) (bool, string, error) {
	if targetID == nil {
		return false, "not_found", nil
	}
	if m.operable[*targetID] {
		return true, "", nil
	}
	if r, ok := m.reason[*targetID]; ok {
		return false, r, nil
	}
	return false, "not_found", nil
}

func (m *pauseReasonOperability) ValidateOwnership(context.Context, uuid.UUID, string, *uuid.UUID) error {
	return nil
}

type pauseReasonRejectingOperability struct{}

func (pauseReasonRejectingOperability) CheckOperability(context.Context, string, *uuid.UUID) (bool, string, error) {
	return false, "for_sale_hidden", nil
}

func (pauseReasonRejectingOperability) ValidateOwnership(context.Context, uuid.UUID, string, *uuid.UUID) error {
	return nil
}

func pauseReasonAllocation(t *testing.T, h *contractHarness, contractID uuid.UUID) int64 {
	t.Helper()
	var balance int64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT fa.balance
		FROM promotion_contracts c
		JOIN financial_accounts fa ON fa.id = c.allocation_account_id
		WHERE c.id = $1
	`, contractID).Scan(&balance))
	return balance
}

// Automatic pause persists TARGET_INELIGIBLE, preserves the allocation, is not
// auto-resumed by reapproval, and only Resume clears the reason.
func TestPauseReason_AutomaticTargetIneligiblePausesAndDoesNotAutoResume(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)

	ctx := context.Background()
	seller := h.newSeller(t, 100_000)
	h.setFakeMediaValidator()

	contract, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindExternal,
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
		Creative: &entity.ExternalCreativeInput{
			ObjectName:     "Pause Ad",
			Headline:       "Pause Ad",
			CTAType:        "LEARN_MORE",
			DestinationURL: "https://example.test/pause",
			Media:          []entity.ExternalCreativeMediaInput{{StorageKey: "images/commerce/pause-1.jpg"}},
		},
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, contract.Status)
	require.Equal(t, int64(30_000), pauseReasonAllocation(t, h, contract.ID))

	creative, _, err := h.svc.GetCreative(ctx, contract.ID)
	require.NoError(t, err)
	require.NotNil(t, creative)

	op := newPauseReasonOperability()
	op.setIneligible(creative.ID, "external_creative_invalid")
	h.svc.SetTargetOperability(op)

	finalized, err := h.svc.FinalizeContractsWithoutOperableTargets(ctx, 100)
	require.NoError(t, err)
	require.Zero(t, finalized, "automatic pause must not finalize the campaign")

	paused, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, paused.Status)
	require.Equal(t, entity.PauseTargetIneligible, paused.PauseReason)
	require.NotNil(t, paused.PausedAt)
	require.Equal(t, int64(30_000), pauseReasonAllocation(t, h, contract.ID),
		"automatic pause must preserve the allocation")

	var persistedReason *string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT pause_reason FROM promotion_contracts WHERE id = $1`,
		contract.ID).Scan(&persistedReason))
	require.NotNil(t, persistedReason)
	require.Equal(t, string(entity.PauseTargetIneligible), *persistedReason)

	// Reapproval changes operability but must NOT auto-activate the campaign.
	op.setOperable(creative.ID)
	finalized, err = h.svc.FinalizeContractsWithoutOperableTargets(ctx, 100)
	require.NoError(t, err)
	require.Zero(t, finalized)

	stillPaused, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, stillPaused.Status,
		"reapproval must not resume the campaign automatically")
	require.Equal(t, entity.PauseTargetIneligible, stillPaused.PauseReason,
		"the pause reason remains until the seller resumes")
	require.Equal(t, int64(30_000), pauseReasonAllocation(t, h, contract.ID))

	require.NoError(t, h.svc.Resume(ctx, application.ResumeInput{
		SellerID: seller, ContractID: contract.ID,
	}))

	resumed, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, resumed.Status)
	require.Empty(t, resumed.PauseReason, "successful resume clears the active pause reason")
	require.Nil(t, resumed.PausedAt)
	require.Equal(t, int64(30_000), pauseReasonAllocation(t, h, contract.ID))
}

// A failed Resume must leave both the paused state and its reason untouched.
func TestPauseReason_ResumeFailureRetainsReason(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	ctx := context.Background()

	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{
		SellerID: seller, ContractID: contractID,
	}))
	h.svc.SetTargetOperability(pauseReasonRejectingOperability{})

	err := h.svc.Resume(ctx, application.ResumeInput{SellerID: seller, ContractID: contractID})
	require.ErrorIs(t, err, application.ErrPromotionResumeIneligible)

	after, err := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, after.Status)
	require.Equal(t, entity.PauseSellerRequested, after.PauseReason)
	require.NotNil(t, after.PausedAt)
	require.Equal(t, int64(30_000), pauseReasonAllocation(t, h, contractID))
}

// Manual pause and automatic pause race on the same row. The contract-row lock
// serializes them: exactly one transition wins and the persisted reason belongs
// to that winner. The loser observes NOT_PAUSABLE and never rewrites the reason.
func TestPauseReason_ManualVsAutomaticRaceKeepsWinningReason(t *testing.T) {
	h := newContractHarness(t)
	h.seedConfig(t, 7_500, 10_000)

	ctx := context.Background()
	seller := h.newSeller(t, 100_000)
	h.setFakeMediaValidator()
	contract, err := h.createApprovedContract(t, application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindExternal,
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
		Creative: &entity.ExternalCreativeInput{
			ObjectName:     "Race Ad",
			Headline:       "Race Ad",
			CTAType:        "SHOP_NOW",
			DestinationURL: "https://example.test/race",
			Media:          []entity.ExternalCreativeMediaInput{{StorageKey: "images/commerce/race-1.jpg"}},
		},
	})
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, contract.Status)

	creative, _, err := h.svc.GetCreative(ctx, contract.ID)
	require.NoError(t, err)
	require.NotNil(t, creative)

	op := newPauseReasonOperability()
	op.setIneligible(creative.ID, "external_creative_invalid")
	h.svc.SetTargetOperability(op)

	var wg sync.WaitGroup
	var manualErr, automaticErr error
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		manualErr = h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: contract.ID})
	}()
	go func() {
		defer wg.Done()
		<-start
		automaticErr = h.svc.PauseBySystem(ctx, contract.ID)
	}()
	close(start)
	wg.Wait()

	require.NotEqual(t, manualErr == nil, automaticErr == nil,
		"exactly one pause transition must succeed")
	if manualErr != nil {
		require.ErrorIs(t, manualErr, application.ErrPromotionNotPausable)
	}
	if automaticErr != nil {
		require.ErrorIs(t, automaticErr, application.ErrPromotionNotPausable)
	}

	after, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, after.Status)
	if manualErr == nil {
		require.Equal(t, entity.PauseSellerRequested, after.PauseReason)
	} else {
		require.Equal(t, entity.PauseTargetIneligible, after.PauseReason)
	}
	require.Equal(t, int64(30_000), pauseReasonAllocation(t, h, contract.ID))
}

// A paused row created before pause_reason existed carries NULL. The read path
// must not invent a cause from status or terminal_reason.
func TestPauseReason_HistoricalPausedRowStaysNull(t *testing.T) {
	h, seller, contractID := pauseFixture(t)
	ctx := context.Background()

	_, err := h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts
		SET status = 'paused', paused_at = NOW(), pause_reason = NULL
		WHERE id = $1
	`, contractID)
	require.NoError(t, err)

	contract, err := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, contract.Status)
	require.Empty(t, contract.PauseReason, "historical rows must not receive a fabricated reason")
	require.Empty(t, contract.TerminalReason, "a paused row is not terminal")

	list, err := h.svc.List(ctx, seller)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Empty(t, list[0].PauseReason, "list and detail expose the same absent reason")
}
