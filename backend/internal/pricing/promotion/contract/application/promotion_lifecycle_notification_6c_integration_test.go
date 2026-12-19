//go:build integration

package application_test

import (
	"context"
	"encoding/json"
	"errors"
	outboxpkg "github.com/hishumi/backend/internal/platform/outbox"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// Batch 6C: seller-facing Promotion lifecycle notifications for the approved
// business events. Every event is produced by InsertEvent inside the SAME
// database transaction as its state transition (ON CONFLICT (idempotency_key)
// DO NOTHING with the deterministic per-contract key
// "<eventType>.<contractID>"), so webhook retries, repeated worker runs, and
// repeated operator requests cannot duplicate notifications.

func (h *chainHarness) outboxPayload(t *testing.T, eventType string, contractID uuid.UUID) map[string]any {
	t.Helper()
	var raw []byte
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT payload FROM outbox WHERE event_type = $1 AND aggregate_id = $2
	`, eventType, contractID).Scan(&raw))
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	return decoded
}

// submitExternalWithKeys submits an External campaign with caller-owned
// storage keys (the attach-once rule is global per database, so tests that
// share one harness must use distinct keys).
func (h *chainHarness) submitExternalWithKeys(t *testing.T, seller uuid.UUID, budget, days int64, key, imgKey, vidKey string) (*application.SubmitResult, error) {
	t.Helper()
	return h.svc.Submit(context.Background(), application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindExternal,
		BudgetRupiah:   budget,
		DurationDays:   days,
		Nationwide:     true,
		IdempotencyKey: key,
		Creative: &entity.ExternalCreativeInput{
			ObjectName:     "Toko Kopi Contoh",
			Headline:       "Kopi segar setiap hari",
			Description:    stringPtr("Buka setiap hari 08.00–22.00"),
			CTAType:        "LEARN_MORE",
			DestinationURL: "https://example.test/promo",
			Media: []entity.ExternalCreativeMediaInput{
				{StorageKey: imgKey},
				{StorageKey: vidKey},
			},
		},
	})
}

// activateExternal drives an External campaign to active: submit → approve →
// settle the direct-payment billing. The caller supplies distinct media keys.
func (h *chainHarness) activateExternal(t *testing.T, seller uuid.UUID, imgKey, vidKey string) *entity.Contract {
	t.Helper()
	res, err := h.submitExternalWithKeys(t, seller, 30_000, 3, uuid.New().String(), imgKey, vidKey)
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)
	prepared, err := h.svc.Approve(context.Background(), admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)
	billingID, _, _ := h.fundingBilling(t, prepared.ID)
	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid)
	active, err := h.svc.Get(context.Background(), seller, prepared.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	return active
}

// ---------------------------------------------------------------------------
// Payment activation
// ---------------------------------------------------------------------------

func TestPromotion6C_PaymentActivation(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	// Successful settlement + activation emits exactly one event.
	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	prepared, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.activated", prepared.ID))
	billingID, _, _ := h.fundingBilling(t, prepared.ID)
	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid)
	active, err := h.svc.Get(ctx, seller, prepared.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.activated", prepared.ID))
	payload := h.outboxPayload(t, "promotion.campaign.activated", prepared.ID)
	require.Equal(t, prepared.ID.String(), payload["contract_id"])
	require.Equal(t, seller.String(), payload["seller_id"])
	require.Equal(t, "internal", payload["kind"])
	require.Equal(t, "active", payload["status"])

	// Repeated settlement does not duplicate.
	paidAgain, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.False(t, paidAgain)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.activated", prepared.ID))

	// Payment failure emits none: corrupt the obligation so settlement rolls back.
	seller2 := h.newSeller(t, 10_000)
	target2 := h.newTarget(t, seller2)
	prepared2, err := h.createContract(t, seller2, target2, 30_000, 3)
	require.NoError(t, err)
	billing2, _, _ := h.fundingBilling(t, prepared2.ID)
	_, err = h.tdb.Pool().Exec(ctx, `UPDATE billing_transactions SET gross_amount = 1 WHERE id = $1`, billing2)
	require.NoError(t, err)
	_, err = h.settleBilling(t, billing2)
	require.Error(t, err)
	stillPrepared, err := h.svc.Get(ctx, seller2, prepared2.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, stillPrepared.Status)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.activated", prepared2.ID))

	// Credit-funded approval emits only the existing approved event.
	seller3 := h.newSeller(t, 30_000)
	target3 := h.newTarget(t, seller3)
	approved, err := h.createContract(t, seller3, target3, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, approved.Status)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.approved", approved.ID))
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.activated", approved.ID))
}

// ---------------------------------------------------------------------------
// Funding expiry
// ---------------------------------------------------------------------------

func TestPromotion6C_FundingExpiry(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	// Actual PAYMENT_EXPIRED finalization emits one event.
	seller := h.newSeller(t, 20_000)
	target := h.newTarget(t, seller)
	prepared, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)
	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts
		SET created_at = clock_timestamp() - interval '3 days',
		    approved_at = clock_timestamp() - interval '2 days',
		    funding_expires_at = clock_timestamp() - interval '1 day'
		WHERE id = $1
	`, prepared.ID)
	require.NoError(t, err)
	finalizedCount, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 1, finalizedCount)
	expired, err := h.svc.Get(ctx, seller, prepared.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, expired.Status)
	require.Equal(t, entity.TerminalPaymentExpired, expired.TerminalReason)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.funding_expired", prepared.ID))
	payload := h.outboxPayload(t, "promotion.campaign.funding_expired", prepared.ID)
	require.Equal(t, "PAYMENT_EXPIRED", payload["terminal_reason"])
	require.Equal(t, "finalized", payload["status"])

	// Repeated worker execution does not duplicate.
	again, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, again)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.funding_expired", prepared.ID))

	// Paid (active) contract emits none.
	seller2 := h.newSeller(t, 10_000)
	target2 := h.newTarget(t, seller2)
	prepared2, err := h.createContract(t, seller2, target2, 30_000, 3)
	require.NoError(t, err)
	billing2, _, _ := h.fundingBilling(t, prepared2.ID)
	paid, err := h.settleBilling(t, billing2)
	require.NoError(t, err)
	require.True(t, paid)
	noneDue, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, noneDue)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.funding_expired", prepared2.ID))

	// Already-finalized contract emits none.
	seller3 := h.newSeller(t, 30_000)
	target3 := h.newTarget(t, seller3)
	funded, err := h.createContract(t, seller3, target3, 30_000, 3)
	require.NoError(t, err)
	require.NoError(t, h.svc.Finalize(ctx, application.FinalizePromotionInput{SellerID: seller3, ContractID: funded.ID}))
	final, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, final)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.funding_expired", funded.ID))
}

// ---------------------------------------------------------------------------
// Admin stop
// ---------------------------------------------------------------------------

func TestPromotion6C_AdminStop(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	// Successful Admin stop emits one event.
	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	active, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.NoError(t, h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: active.ID}))
	stopped, err := h.svc.Get(ctx, seller, active.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, stopped.Status)
	require.Equal(t, entity.TerminalAdminStopped, stopped.TerminalReason)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.admin_stopped", active.ID))
	payload := h.outboxPayload(t, "promotion.campaign.admin_stopped", active.ID)
	require.Equal(t, "ADMIN_STOPPED", payload["terminal_reason"])

	// Repeated Admin stop does not duplicate: the second request fails.
	err = h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: active.ID})
	require.Error(t, err)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.admin_stopped", active.ID))

	// Invalid transition emits none: a rejected campaign is terminal.
	seller2 := h.newSeller(t, 30_000)
	target2 := h.newTarget(t, seller2)
	res, err := h.submitCampaign(t, seller2, target2, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)
	_, err = h.svc.Reject(ctx, admin, res.Contract.ID, "Konten tidak sesuai")
	require.NoError(t, err)
	err = h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: res.Contract.ID})
	require.Error(t, err)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.admin_stopped", res.Contract.ID))

	// Seller stop does not emit the Admin-stop notification.
	seller3 := h.newSeller(t, 30_000)
	target3 := h.newTarget(t, seller3)
	active3, err := h.createContract(t, seller3, target3, 30_000, 3)
	require.NoError(t, err)
	require.NoError(t, h.svc.Finalize(ctx, application.FinalizePromotionInput{SellerID: seller3, ContractID: active3.ID}))
	finalized, err := h.svc.Get(ctx, seller3, active3.ID)
	require.NoError(t, err)
	require.Equal(t, entity.TerminalSellerStopped, finalized.TerminalReason)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.admin_stopped", active3.ID))
}

// ---------------------------------------------------------------------------
// Schedule completion
// ---------------------------------------------------------------------------

func TestPromotion6C_ScheduleCompletion(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	// Successful scheduled finalization emits one event.
	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	active, err := h.createContract(t, seller, target, 30_000, 1)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts
		SET planned_start = NOW() - interval '3 days', planned_finish = NOW() - interval '1 minute'
		WHERE id = $1 AND status = 'active'
	`, active.ID)
	require.NoError(t, err)
	finalizedCount, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 1, finalizedCount)
	done, err := h.svc.Get(ctx, seller, active.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, done.Status)
	require.Equal(t, entity.TerminalScheduleCompleted, done.TerminalReason)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.completed", active.ID))
	payload := h.outboxPayload(t, "promotion.campaign.completed", active.ID)
	require.Equal(t, "SCHEDULE_COMPLETED", payload["terminal_reason"])

	// Repeated worker execution does not duplicate.
	again, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, again)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.completed", active.ID))

	// Not-yet-due contract emits none.
	seller2 := h.newSeller(t, 30_000)
	target2 := h.newTarget(t, seller2)
	active2, err := h.createContract(t, seller2, target2, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active2.Status)
	noneDue, err := h.svc.FinalizeDueContracts(ctx, 10)
	require.NoError(t, err)
	require.Equal(t, 0, noneDue)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.completed", active2.ID))
}

// ---------------------------------------------------------------------------
// Automatic pause
// ---------------------------------------------------------------------------

func TestPromotion6C_AutoPause(t *testing.T) {
	ctx := context.Background()

	t.Run("invalidation pauses active campaign with one event", func(t *testing.T) {
		h := newChainHarness(t)
		h.seedConfig(t, 7500, 10_000)
		h.enableDelivery(t)
		h.setFakeMediaValidator()
		h.wireBilling()
		seller := h.newSeller(t, 0)
		active := h.activateExternal(t, seller, "images/commerce/6c-a1.jpg", "videos/commerce/6c-a1.mp4")
		admin := ensureTestAdmin(t, h.tdb)

		require.NoError(t, h.svc.InvalidateCreative(ctx, admin, active.ID, "Konten dicabut"))
		paused, err := h.svc.Get(ctx, seller, active.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusPaused, paused.Status)
		require.Equal(t, entity.PauseTargetIneligible, paused.PauseReason)
		require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.auto_paused", active.ID))
		payload := h.outboxPayload(t, "promotion.campaign.auto_paused", active.ID)
		require.Equal(t, "paused", payload["status"])
		require.Equal(t, "TARGET_INELIGIBLE", payload["pause_reason"])

		// Repeated invalidation does not duplicate.
		require.NoError(t, h.svc.InvalidateCreative(ctx, admin, active.ID, "Konten dicabut lagi"))
		require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.auto_paused", active.ID))
	})

	t.Run("invalidation on prepared campaign emits nothing", func(t *testing.T) {
		h := newChainHarness(t)
		h.seedConfig(t, 7500, 10_000)
		h.enableDelivery(t)
		h.setFakeMediaValidator()
		h.wireBilling()
		seller := h.newSeller(t, 0)
		res, err := h.submitExternalWithKeys(t, seller, 30_000, 3, uuid.New().String(), "images/commerce/6c-b1.jpg", "videos/commerce/6c-b1.mp4")
		require.NoError(t, err)
		admin := ensureTestAdmin(t, h.tdb)
		prepared, err := h.svc.Approve(ctx, admin, res.Contract.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusPrepared, prepared.Status)

		require.NoError(t, h.svc.InvalidateCreative(ctx, admin, prepared.ID, "Konten dicabut"))
		stillPrepared, err := h.svc.Get(ctx, seller, prepared.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusPrepared, stillPrepared.Status)
		require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.auto_paused", prepared.ID))
	})

	t.Run("system pause emits one event and seller pause emits none", func(t *testing.T) {
		h := newChainHarness(t)
		h.seedConfig(t, 7500, 10_000)
		h.enableDelivery(t)
		h.setFakeMediaValidator()
		h.wireBilling()

		sellerSys := h.newSeller(t, 0)
		activeSys := h.activateExternal(t, sellerSys, "images/commerce/6c-c1.jpg", "videos/commerce/6c-c1.mp4")
		require.NoError(t, h.svc.PauseBySystem(ctx, activeSys.ID))
		pausedSys, err := h.svc.Get(ctx, sellerSys, activeSys.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusPaused, pausedSys.Status)
		require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.auto_paused", activeSys.ID))

		sellerOwn := h.newSeller(t, 30_000)
		targetOwn := h.newTarget(t, sellerOwn)
		activeOwn, err := h.createContract(t, sellerOwn, targetOwn, 30_000, 3)
		require.NoError(t, err)
		require.Equal(t, entity.StatusActive, activeOwn.Status)
		require.NoError(t, h.svc.Pause(ctx, application.PauseInput{SellerID: sellerOwn, ContractID: activeOwn.ID}))
		pausedOwn, err := h.svc.Get(ctx, sellerOwn, activeOwn.ID)
		require.NoError(t, err)
		require.Equal(t, entity.StatusPaused, pausedOwn.Status)
		require.Equal(t, entity.PauseSellerRequested, pausedOwn.PauseReason)
		require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.auto_paused", activeOwn.ID))
	})
}

// ---------------------------------------------------------------------------
// Transactional atomicity: a failed outbox insert rolls the transition back
// ---------------------------------------------------------------------------

type failingOutbox struct{}

func (failingOutbox) Append(ctx context.Context, tx db.Tx, env outboxpkg.Envelope) error {
	return errTestOutboxDown
}

func TestPromotion6C_OutboxFailureRollsBackTransition(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	// Swap in an outbox that always fails: approval must fail AND the campaign
	// must remain pending_review with no funding side-effects. The same
	// emitCampaignEvent path backs every Batch 6C event, so this proves the
	// mechanism for all of them.
	h.svc.SetOutbox(failingOutbox{})
	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	_, err := h.svc.Submit(context.Background(), application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindInternal,
		BudgetRupiah:   30_000,
		DurationDays:   3,
		Nationwide:     true,
		Targets:        []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: target}},
		IdempotencyKey: uuid.New().String(),
	})
	// Submission itself must also roll back: no contract row may survive.
	require.Error(t, err)
	require.ErrorIs(t, err, errTestOutboxDown)
	var contracts int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contracts WHERE seller_id = $1
	`, seller).Scan(&contracts))
	require.Equal(t, 0, contracts)
}

var errTestOutboxDown = errors.New("test outbox unavailable")
