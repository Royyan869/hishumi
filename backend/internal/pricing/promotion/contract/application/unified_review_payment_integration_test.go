//go:build integration

package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/require"
)

func (h *chainHarness) submitCampaign(t *testing.T, seller, target uuid.UUID, budget, duration int64, key string) (*application.SubmitResult, error) {
	t.Helper()
	return h.svc.Submit(context.Background(), application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindInternal,
		BudgetRupiah:   budget,
		DurationDays:   duration,
		Nationwide:     true,
		Targets:        []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: target}},
		IdempotencyKey: key,
	})
}

func (h *chainHarness) countBilling(t *testing.T, contractID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM billing_transactions WHERE target_id = $1
	`, contractID).Scan(&n))
	return n
}

func (h *chainHarness) countLedgerForKeyPrefix(t *testing.T, prefix string) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key LIKE $1
	`, prefix+"%").Scan(&n))
	return n
}

func (h *chainHarness) countOutbox(t *testing.T, eventType string, contractID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM outbox WHERE event_type = $1 AND aggregate_id = $2
	`, eventType, contractID).Scan(&n))
	return n
}

func (h *chainHarness) countReviewHistory(t *testing.T, contractID uuid.UUID, action string) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contract_review_history WHERE contract_id = $1 AND action = $2
	`, contractID, action).Scan(&n))
	return n
}

// Acceptance 1/2/18: submission is pending_review only; no billing, no
// credit movement, no funded allocation, no delivery, and exactly one outbox
// event. Replay returns the same campaign without a second event.
func TestUnifiedReview_SubmissionIsPendingReviewWithoutMoney(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	key := uuid.New().String()

	res, err := h.submitCampaign(t, seller, target, 30_000, 3, key)
	require.NoError(t, err)
	require.True(t, res.Created)
	c := res.Contract
	require.Equal(t, entity.StatusPendingReview, c.Status)
	require.Equal(t, int64(0), c.CreditAppliedRupiah)
	require.Equal(t, int64(0), c.AmountDueRupiah)
	require.True(t, c.FundingExpiresAt.IsZero(), "pending review must have no funding deadline")
	require.Nil(t, c.ApprovedAt)
	require.Empty(t, c.ApprovalSource)
	require.Equal(t, int64(0), h.contractAllocation(t, c.ID))
	require.Equal(t, 0, h.countBilling(t, c.ID))
	require.Equal(t, 0, h.countLedgerForKeyPrefix(t, "promotion_credit_allocation_"))
	require.Equal(t, 0, h.countLedgerForKeyPrefix(t, "promotion_contract_funding_"))
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.submitted", c.ID))
	require.Equal(t, 1, h.countReviewHistory(t, c.ID, "submit"))

	// No delivery before approval/funding.
	_, err = h.deliver.IssueTicket(context.Background(), deliveryApp.IssueTicketInput{
		ContractID: c.ID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   target,
		ViewerID:   h.newViewer(t),
		Surface:    deliveryApp.SurfaceFeed,
		Placement:  deliveryApp.PlacementFeedSlot1,
	})
	require.ErrorIs(t, err, deliveryApp.ErrContractNotActive)

	// Replay with the same seller-scoped key: same campaign, no new rows.
	replay, err := h.submitCampaign(t, seller, target, 30_000, 3, key)
	require.NoError(t, err)
	require.False(t, replay.Created)
	require.Equal(t, c.ID, replay.Contract.ID)
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.submitted", c.ID))
	require.Equal(t, 1, h.countReviewHistory(t, c.ID, "submit"))
}

// Acceptance 3/4/9: approval records the approval authority and funding
// snapshot atomically; partial credit yields prepared + exactly one billing.
func TestUnifiedReview_ApprovalPartialCreditCreatesFundingSnapshotAndBilling(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)

	approved, err := h.svc.Approve(context.Background(), admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, approved.Status)
	require.Equal(t, int64(10_000), approved.CreditAppliedRupiah)
	require.Equal(t, int64(20_000), approved.AmountDueRupiah)
	require.NotNil(t, approved.ApprovedAt)
	require.NotNil(t, approved.ApprovedBy)
	require.Equal(t, admin, *approved.ApprovedBy)
	require.Equal(t, entity.ApprovalSourceAdmin, approved.ApprovalSource)
	require.False(t, approved.FundingExpiresAt.IsZero())
	require.Equal(t, int64(10_000), h.contractAllocation(t, approved.ID))

	_, amount, status := h.fundingBilling(t, approved.ID)
	require.Equal(t, int64(20_000), amount)
	require.Equal(t, "pending", status)
	require.Equal(t, 1, h.countBilling(t, approved.ID))
	require.Equal(t, 1, h.countLedgerForKeyPrefix(t, "promotion_credit_allocation_"))
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.approved", approved.ID))
	require.Equal(t, 1, h.countReviewHistory(t, approved.ID, "approve"))

	// The 24h window is derived from approved_at, not created_at.
	require.WithinDuration(t, approved.ApprovedAt.Add(24*time.Hour), approved.FundingExpiresAt, time.Second)

	// Approval cannot be replayed into a second snapshot/billing.
	_, err = h.svc.Approve(context.Background(), admin, approved.ID)
	require.ErrorIs(t, err, application.ErrPromotionNotPendingReview)
	require.Equal(t, 1, h.countBilling(t, approved.ID))
	require.Equal(t, int64(10_000), h.contractAllocation(t, approved.ID))
}

// Acceptance 8: full credit approval activates atomically with no billing.
func TestUnifiedReview_FullCreditApprovalActivatesWithoutBilling(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)

	approved, err := h.svc.Approve(context.Background(), admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, approved.Status)
	require.Equal(t, int64(30_000), approved.CreditAppliedRupiah)
	require.Equal(t, int64(0), approved.AmountDueRupiah)
	require.Equal(t, int64(30_000), h.contractAllocation(t, approved.ID))
	require.Equal(t, 0, h.countBilling(t, approved.ID))
	require.False(t, approved.PlannedStart.IsZero())
	require.Equal(t, 3*24*time.Hour, approved.PlannedFinish.Sub(approved.PlannedStart).Round(time.Second))
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.approved", approved.ID))
}

// Acceptance 5/6: an approval-time precondition failure leaves the campaign
// pending_review and commits no funding/billing.
func TestUnifiedReview_ApprovalIneligibilityLeavesPendingWithoutMoney(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)

	// The target becomes ineligible after submission.
	h.svc.SetTargetOperability(rejectingOperability{})
	admin := ensureTestAdmin(t, h.tdb)
	_, err = h.svc.Approve(context.Background(), admin, res.Contract.ID)
	var precondition *application.ErrPromotionApprovalPreconditionFailed
	require.ErrorAs(t, err, &precondition)

	current, err := h.svc.Get(context.Background(), seller, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPendingReview, current.Status)
	require.Nil(t, current.ApprovedAt)
	require.Equal(t, 0, h.countBilling(t, current.ID))
	require.Equal(t, int64(0), h.contractAllocation(t, current.ID))
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.approved", current.ID))
	require.Equal(t, 0, h.countReviewHistory(t, current.ID, "approve"))
	require.Equal(t, 1, h.countReviewHistory(t, current.ID, "submit"))
}

// Acceptance 7: rejection is terminal, moves no money, and frees the slot.
func TestUnifiedReview_RejectionIsTerminalWithoutMoney(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)

	rejected, err := h.svc.Reject(context.Background(), admin, res.Contract.ID, "Konten tidak sesuai")
	require.NoError(t, err)
	require.Equal(t, entity.StatusRejected, rejected.Status)
	require.NotNil(t, rejected.RejectedAt)
	require.NotNil(t, rejected.RejectedBy)
	require.NotNil(t, rejected.ReviewReason)
	require.Equal(t, "Konten tidak sesuai", *rejected.ReviewReason)
	require.Equal(t, 0, h.countBilling(t, rejected.ID))
	require.Equal(t, int64(0), h.contractAllocation(t, rejected.ID))
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.rejected", rejected.ID))
	require.Equal(t, 1, h.countReviewHistory(t, rejected.ID, "reject"))

	// Rejection is terminal: a second decision is rejected.
	_, err = h.svc.Reject(context.Background(), admin, rejected.ID, "again")
	require.ErrorIs(t, err, application.ErrPromotionNotPendingReview)

	// Slot is freed: the same seller can submit a new campaign.
	next, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	require.NotEqual(t, rejected.ID, next.Contract.ID)
	require.Equal(t, entity.StatusPendingReview, next.Contract.Status)
}

// Acceptance 15/16: pending cancellation finalizes with no refund; prepared
// expiry releases credit origin exactly once and never activates.
func TestUnifiedReview_PendingCancelAndPreparedExpiry(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 20_000)
	target := h.newTarget(t, seller)

	// Pending cancel: no billing/refund.
	pending, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	require.NoError(t, h.svc.Finalize(context.Background(), application.FinalizePromotionInput{
		SellerID: seller, ContractID: pending.Contract.ID,
	}))
	cancelled, err := h.svc.Get(context.Background(), seller, pending.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, cancelled.Status)
	require.Equal(t, entity.TerminalSellerStopped, cancelled.TerminalReason)
	require.Equal(t, int64(20_000), h.balanceOf(t, "PROMOTION_CREDIT", seller))
	require.Equal(t, 0, h.countBilling(t, cancelled.ID))
	require.Equal(t, 1, h.countReviewHistory(t, cancelled.ID, "withdraw"))

	// Prepared campaign with partial credit: expiry returns credit, fails the
	// billing, and never activates.
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)
	prepared, err := h.svc.Approve(context.Background(), admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)
	require.Equal(t, int64(20_000), h.contractAllocation(t, prepared.ID))
	require.Equal(t, int64(0), h.balanceOf(t, "PROMOTION_CREDIT", seller))

	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_contracts
		SET created_at = clock_timestamp() - interval '3 days',
		    approved_at = clock_timestamp() - interval '2 days',
		    funding_expires_at = clock_timestamp() - interval '1 day'
		WHERE id = $1
	`, prepared.ID)
	require.NoError(t, err)

	finalizedCount, err := h.svc.FinalizeDueContracts(context.Background(), 10)
	require.NoError(t, err)
	require.GreaterOrEqual(t, finalizedCount, 1)

	expired, err := h.svc.Get(context.Background(), seller, prepared.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, expired.Status)
	require.Equal(t, entity.TerminalPaymentExpired, expired.TerminalReason)
	require.Equal(t, int64(0), h.contractAllocation(t, prepared.ID))
	require.Equal(t, int64(20_000), h.balanceOf(t, "PROMOTION_CREDIT", seller))
	_, _, billingStatus := h.fundingBilling(t, prepared.ID)
	require.Equal(t, "failed", billingStatus)

	// Exactly one release transaction.
	var releases int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, "promotion_allocation_release_"+prepared.ID.String()).Scan(&releases))
	require.Equal(t, 1, releases)
}

// Acceptance 10: a pending campaign cannot be funded even if a billing row is
// forced into existence; the canonical finalizer refuses it.
func TestUnifiedReview_PendingCampaignCannotBeFunded(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 0)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.New().String())
	require.NoError(t, err)

	// Force the impossible shape: a billing for a pending campaign.
	billingID, err := h.createBillingForContract(t, seller, res.Contract.ID, 30_000)
	require.NoError(t, err)

	_, err = h.settleBilling(t, billingID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "cannot be funded")

	current, err := h.svc.Get(context.Background(), seller, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPendingReview, current.Status)
	require.Nil(t, current.ApprovedAt)
	require.Equal(t, int64(0), h.contractAllocation(t, current.ID))
}

func (h *chainHarness) createBillingForContract(t *testing.T, seller, contractID uuid.UUID, amount int64) (uuid.UUID, error) {
	t.Helper()
	var id uuid.UUID
	err := h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		b, err := h.billing.CreateBillingTransaction(
			context.Background(), tx, auth.SystemCallerID, seller, contractID,
			billingentity.TypePromotionContractFunding, money.New(amount), 0,
		)
		if err != nil {
			return err
		}
		id = b.ID
		return nil
	})
	return id, err
}
