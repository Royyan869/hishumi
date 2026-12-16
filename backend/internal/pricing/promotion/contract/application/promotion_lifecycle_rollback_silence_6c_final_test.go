//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/stretchr/testify/require"
)

// Batch 6C final verification: per-path transactional rollback and silent
// events.
//
// Each rollback test swaps in failingOutbox (InsertEvent always errors) at
// the real producer boundary, drives the real transaction against PostgreSQL,
// and asserts the state transition rolls back with no outbox residue. The
// silent-event tests use the REAL outbox and assert the absence of events.
//
// failingOutbox and errTestOutboxDown are shared with
// promotion_lifecycle_notification_6c_integration_test.go (same package).

// countNewLifecycleEvents returns the total outbox rows for the five Batch 6C
// seller-facing events on one contract.
func (h *chainHarness) countNewLifecycleEvents(t *testing.T, contractID uuid.UUID) int {
	t.Helper()
	return h.countOutbox(t, "promotion.campaign.activated", contractID) +
		h.countOutbox(t, "promotion.campaign.funding_expired", contractID) +
		h.countOutbox(t, "promotion.campaign.admin_stopped", contractID) +
		h.countOutbox(t, "promotion.campaign.completed", contractID) +
		h.countOutbox(t, "promotion.campaign.auto_paused", contractID)
}

// ---------------------------------------------------------------------------
// Rollback: payment activation
// ---------------------------------------------------------------------------

func TestPromotion6CFinal_PaymentActivationRollsBack(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	prepared, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)
	billingID, _, _ := h.fundingBilling(t, prepared.ID)

	h.svc.SetOutbox(failingOutbox{})
	_, err = h.settleBilling(t, billingID)
	require.ErrorIs(t, err, errTestOutboxDown)

	// Lifecycle status and terminal reason unchanged.
	after, err := h.svc.Get(ctx, seller, prepared.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, after.Status)
	require.Equal(t, entity.TerminalReason(""), after.TerminalReason)

	// No partial financial mutation: credit allocation intact, billing pending.
	require.Equal(t, int64(10_000), h.contractAllocation(t, prepared.ID))
	require.Equal(t, int64(0), h.creditBalance(t, seller))
	_, _, billingStatus := h.fundingBilling(t, prepared.ID)
	require.Equal(t, "pending", billingStatus)

	// No outbox residue; the earlier approved event is untouched.
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.activated", prepared.ID))
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.approved", prepared.ID))
}

// ---------------------------------------------------------------------------
// Rollback: funding expiry
// ---------------------------------------------------------------------------

func TestPromotion6CFinal_FundingExpiryRollsBack(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 20_000)
	target := h.newTarget(t, seller)
	prepared, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts
		SET created_at = clock_timestamp() - interval '3 days',
		    approved_at = clock_timestamp() - interval '2 days',
		    funding_expires_at = clock_timestamp() - interval '1 day'
		WHERE id = $1
	`, prepared.ID)
	require.NoError(t, err)

	h.svc.SetOutbox(failingOutbox{})
	err = h.svc.FinalizeBySystem(ctx, prepared.ID, entity.TerminalPaymentExpired)
	require.ErrorIs(t, err, errTestOutboxDown)

	after, err := h.svc.Get(ctx, seller, prepared.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, after.Status)
	require.Equal(t, entity.TerminalReason(""), after.TerminalReason)

	require.Equal(t, int64(20_000), h.contractAllocation(t, prepared.ID))
	_, _, billingStatus := h.fundingBilling(t, prepared.ID)
	require.Equal(t, "pending", billingStatus)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.funding_expired", prepared.ID))
}

// ---------------------------------------------------------------------------
// Rollback: admin stop
// ---------------------------------------------------------------------------

func TestPromotion6CFinal_AdminStopRollsBack(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	active, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)

	h.svc.SetOutbox(failingOutbox{})
	err = h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: active.ID})
	require.ErrorIs(t, err, errTestOutboxDown)

	after, err := h.svc.Get(ctx, seller, active.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, after.Status)
	require.Equal(t, entity.TerminalReason(""), after.TerminalReason)

	require.Equal(t, int64(30_000), h.contractAllocation(t, active.ID))
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.admin_stopped", active.ID))
}

// ---------------------------------------------------------------------------
// Rollback: schedule completion
// ---------------------------------------------------------------------------

func TestPromotion6CFinal_ScheduleCompletionRollsBack(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	active, err := h.createContract(t, seller, target, 30_000, 1)
	require.NoError(t, err)
	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts
		SET planned_start = NOW() - interval '3 days', planned_finish = NOW() - interval '1 minute'
		WHERE id = $1 AND status = 'active'
	`, active.ID)
	require.NoError(t, err)

	h.svc.SetOutbox(failingOutbox{})
	err = h.svc.FinalizeBySystem(ctx, active.ID, entity.TerminalScheduleCompleted)
	require.ErrorIs(t, err, errTestOutboxDown)

	after, err := h.svc.Get(ctx, seller, active.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, after.Status)
	require.Equal(t, entity.TerminalReason(""), after.TerminalReason)

	require.Equal(t, int64(30_000), h.contractAllocation(t, active.ID))
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.completed", active.ID))
}

// ---------------------------------------------------------------------------
// Rollback: automatic pause (both producers)
// ---------------------------------------------------------------------------

func TestPromotion6CFinal_AutoPauseRollsBack(t *testing.T) {
	ctx := context.Background()

	t.Run("creative invalidation rolls back pause and creative", func(t *testing.T) {
		h := newChainHarness(t)
		h.seedConfig(t, 7500, 10_000)
		h.enableDelivery(t)
		h.setFakeMediaValidator()
		h.wireBilling()
		seller := h.newSeller(t, 0)
		active := h.activateExternal(t, seller, "images/commerce/6c-f1.jpg", "videos/commerce/6c-f1.mp4")
		admin := ensureTestAdmin(t, h.tdb)

		h.svc.SetOutbox(failingOutbox{})
		err := h.svc.InvalidateCreative(ctx, admin, active.ID, "Konten dicabut")
		require.ErrorIs(t, err, errTestOutboxDown)

		after, err := h.svc.Get(ctx, seller, active.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusActive, after.Status)
		require.Equal(t, entity.PauseReason(""), after.PauseReason)

		// The creative invalidation is in the same transaction: also rolled back.
		creative, _, err := h.svc.GetCreative(ctx, active.ID)
		require.NoError(t, err)
		require.Equal(t, entity.CreativeStatusActive, creative.Status)

		require.Equal(t, int64(30_000), h.contractAllocation(t, active.ID))
		require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.auto_paused", active.ID))
	})

	t.Run("system pause rolls back", func(t *testing.T) {
		h := newChainHarness(t)
		h.seedConfig(t, 7500, 10_000)
		h.enableDelivery(t)
		h.setFakeMediaValidator()
		h.wireBilling()
		// PauseBySystem records TARGET_INELIGIBLE, which the
		// promotion_contracts_pause_reason_kind check only permits on
		// external campaigns (system auto-pause is external-only by
		// design: the operability sweep only routes external contracts
		// to PauseBySystem).
		seller := h.newSeller(t, 0)
		active := h.activateExternal(t, seller, "images/commerce/6c-f2.jpg", "videos/commerce/6c-f2.mp4")

		h.svc.SetOutbox(failingOutbox{})
		err := h.svc.PauseBySystem(ctx, active.ID)
		require.ErrorIs(t, err, errTestOutboxDown)

		after, err := h.svc.Get(ctx, seller, active.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusActive, after.Status)
		require.Equal(t, entity.PauseReason(""), after.PauseReason)
		require.Equal(t, int64(30_000), h.contractAllocation(t, active.ID))
		require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.auto_paused", active.ID))
	})
}

// ---------------------------------------------------------------------------
// Silent: FUNDING_FAILED finalization emits nothing
// ---------------------------------------------------------------------------

func TestPromotion6CFinal_FundingFailedEmitsNothing(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	// Target becomes ineligible after approval: settlement finalizes with
	// FUNDING_FAILED and records a refund liability.
	h.svc.SetTargetOperability(rejectingOperability{})
	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.False(t, paid)

	finalized, err := h.svc.Get(ctx, seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, entity.TerminalFundingFailed, finalized.TerminalReason)

	require.Equal(t, 0, h.countNewLifecycleEvents(t, c.ID),
		"FUNDING_FAILED finalization must emit no lifecycle notification")
}

// ---------------------------------------------------------------------------
// Silent: TARGET_INELIGIBLE terminal finalization emits no auto_paused
// ---------------------------------------------------------------------------

type permanentInoperableStub struct{}

func (permanentInoperableStub) CheckOperability(context.Context, string, *uuid.UUID) (bool, string, error) {
	return false, "for_sale_sold", nil
}
func (permanentInoperableStub) ValidateOwnership(context.Context, uuid.UUID, string, *uuid.UUID) error {
	return nil
}

func TestPromotion6CFinal_TargetIneligibleEmitsNothing(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	active, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)

	// Every target is permanently inoperable: the sweep finalizes (internal
	// kind never pauses for object ineligibility).
	h.svc.SetTargetOperability(permanentInoperableStub{})
	finalizedCount, err := h.svc.FinalizeContractsWithoutOperableTargets(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 1, finalizedCount)

	finalized, err := h.svc.Get(ctx, seller, active.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, entity.TerminalTargetIneligible, finalized.TerminalReason)
	require.Equal(t, int64(0), h.contractAllocation(t, active.ID))

	require.Equal(t, 0, h.countNewLifecycleEvents(t, active.ID),
		"TARGET_INELIGIBLE finalization must not emit auto_paused or any lifecycle notification")
}

// ---------------------------------------------------------------------------
// Silent: seller-initiated actions remain unchanged
// ---------------------------------------------------------------------------

func TestPromotion6CFinal_SellerActionsRemainSilent(t *testing.T) {
	ctx := context.Background()

	t.Run("pause and resume emit nothing", func(t *testing.T) {
		h := newChainHarness(t)
		h.seedConfig(t, 7500, 10_000)
		h.enableDelivery(t)
		h.wireBilling()
		seller := h.newSeller(t, 30_000)
		target := h.newTarget(t, seller)
		active, err := h.createContract(t, seller, target, 30_000, 3)
		require.NoError(t, err)

		require.NoError(t, h.svc.Pause(ctx, application.PauseInput{SellerID: seller, ContractID: active.ID}))
		paused, err := h.svc.Get(ctx, seller, active.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusPaused, paused.Status)
		require.Equal(t, entity.PauseSellerRequested, paused.PauseReason)

		require.NoError(t, h.svc.Resume(ctx, application.ResumeInput{SellerID: seller, ContractID: active.ID}))
		resumed, err := h.svc.Get(ctx, seller, active.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusActive, resumed.Status)

		require.Equal(t, 0, h.countNewLifecycleEvents(t, active.ID),
			"seller pause/resume must emit no lifecycle notification")
	})

	t.Run("pending cancel emits nothing", func(t *testing.T) {
		h := newChainHarness(t)
		h.seedConfig(t, 7500, 10_000)
		h.enableDelivery(t)
		h.wireBilling()
		seller := h.newSeller(t, 30_000)
		target := h.newTarget(t, seller)
		res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
		require.NoError(t, err)
		require.Equal(t, entity.StatusPendingReview, res.Contract.Status)

		require.NoError(t, h.svc.Finalize(ctx, application.FinalizePromotionInput{
			SellerID: seller, ContractID: res.Contract.ID,
		}))
		cancelled, err := h.svc.Get(ctx, seller, res.Contract.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusFinalized, cancelled.Status)
		require.Equal(t, entity.TerminalSellerStopped, cancelled.TerminalReason)

		require.Equal(t, 0, h.countNewLifecycleEvents(t, res.Contract.ID),
			"seller pending cancel must emit no lifecycle notification")
	})
}
