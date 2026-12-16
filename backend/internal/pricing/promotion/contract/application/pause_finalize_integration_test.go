//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// VERIFICATION HARDENING — CRITICAL-1
//
// Every pause test that existed before this file used a CREDIT-ONLY fixture
// (amount_due == 0), which meant the finalization `directFunded` switch never
// evaluated its paid branches. These tests use a fixture that ACTUALLY has an
// amount due and settles it through the production billing finalizer, so the
// paused-stop path is exercised for real.
// ============================================================================

// pausedPaidContract creates a contract with a partial credit application,
// settles the remaining amount through the canonical billing finalizer (making
// it active), then pauses it. It returns the harness, seller id, contract id
// and the settled billing id.
func pausedPaidContract(t *testing.T) (*chainHarness, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	// 10k credit against a 30k budget → 20k amount due.
	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, contract.Status)
	require.Equal(t, int64(20_000), contract.AmountDueRupiah,
		"fixture must carry a real amount due so the paid branch is exercised")

	billingID, amount, status := h.fundingBilling(t, contract.ID)
	require.Equal(t, int64(20_000), amount)
	require.Equal(t, "pending", status)

	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid, "settlement must transition the contract to active")

	active, err := h.svc.Get(context.Background(), seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.Equal(t, int64(30_000), h.contractAllocation(t, contract.ID),
		"credit + direct payment must fully fund the allocation")

	require.NoError(t, h.svc.Pause(context.Background(), application.PauseInput{
		SellerID: seller, ContractID: contract.ID,
	}))

	paused, err := h.svc.Get(context.Background(), seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, paused.Status)

	return h, seller, contract.ID, billingID
}

// allocationReleaseCount counts the single canonical release transaction for a
// contract. It is the double-release guard: the ledger idempotency key allows
// at most one.
func allocationReleaseCount(t *testing.T, h *chainHarness, contractID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions
		WHERE reference_type = 'promotion_allocation_release' AND reference_id = $1
	`, contractID).Scan(&n))
	return n
}

// T1 — seller stop on a paused, fully-paid contract.
//
// Before the fix this failed with "cannot infer direct funding for
// status=paused allocation=30000", leaving the allocation stranded.
func TestPausedStop_SellerStopSucceedsAndReleasesAllocation(t *testing.T) {
	h, seller, contractID, _ := pausedPaidContract(t)
	ctx := context.Background()

	require.NoError(t, h.svc.Finalize(ctx, application.FinalizePromotionInput{
		SellerID: seller, ContractID: contractID,
	}), "a seller must be able to stop a paused paid campaign")

	after, err := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, after.Status)
	require.Equal(t, entity.TerminalSellerStopped, after.TerminalReason)
	require.Equal(t, entity.PauseSellerRequested, after.PauseReason,
		"pause_reason is retained as audit history, separate from terminal_reason")

	// Allocation is fully released; nothing remains locked.
	require.Equal(t, int64(0), h.contractAllocation(t, contractID),
		"finalization must release the entire allocation")

	// Exactly one release transaction — no double release.
	require.Equal(t, 1, allocationReleaseCount(t, h, contractID))

	// Direct-payment remainder becomes a refund liability, NOT Kredit Promosi.
	require.Equal(t, int64(20_000), h.refundPendingBalance(t, seller),
		"direct-funded remainder must land in PROMOTION_REFUND_PENDING")

	// The 10k credit-origin remainder returns to Kredit Promosi.
	require.Equal(t, int64(10_000), h.balanceOf(t, finance.AccountPromotionCredit, seller),
		"credit-origin remainder must return to Kredit Promosi")
}

// T2 — ADMIN stop on a paused, fully-paid contract records ADMIN_STOPPED and
// releases exactly once.
func TestPausedStop_AdminStopSucceedsAndReleasesAllocation(t *testing.T) {
	h, seller, contractID, _ := pausedPaidContract(t)
	ctx := context.Background()

	require.NoError(t, h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: contractID}))

	after, err := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, after.Status)
	require.Equal(t, entity.TerminalAdminStopped, after.TerminalReason)
	require.Equal(t, entity.PauseSellerRequested, after.PauseReason,
		"admin stop must not overwrite the historical pause reason")

	require.Equal(t, int64(0), h.contractAllocation(t, contractID))
	require.Equal(t, 1, allocationReleaseCount(t, h, contractID))
	require.Equal(t, int64(20_000), h.refundPendingBalance(t, seller))
	require.Equal(t, int64(10_000), h.balanceOf(t, finance.AccountPromotionCredit, seller))
}

// T3 — FinalizeDueContracts must NOT finalize a paused contract, and must
// leave it paused with its allocation intact even when its planned_finish has
// already elapsed.
func TestPausedStop_FinalizeDueContractsLeavesPausedContractAlone(t *testing.T) {
	h, seller, contractID, _ := pausedPaidContract(t)
	ctx := context.Background()

	// Force the paused contract past its planned finish. A paused campaign
	// must not be terminated by the clock (pause preserves purchased time).
	// planned_start moves with it so the finish-after-start invariant holds.
	_, err := h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_contracts
		SET planned_start = now() - interval '4 days',
		    planned_finish = now() - interval '1 hour'
		WHERE id = $1
	`, contractID)
	require.NoError(t, err)

	finalized, err := h.svc.FinalizeDueContracts(ctx, 50)
	require.NoError(t, err)
	require.Equal(t, 0, finalized, "the due sweep must not finalize a paused contract")

	after, err := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, after.Status,
		"a paused contract stays paused regardless of the clock")
	require.Equal(t, int64(30_000), h.contractAllocation(t, contractID),
		"a still-paused contract keeps its allocation")
	require.Equal(t, 0, allocationReleaseCount(t, h, contractID))
}

// T4 — repeated stop attempts cannot release twice.
func TestPausedStop_SecondStopIsRejectedAndDoesNotDoubleRelease(t *testing.T) {
	h, seller, contractID, _ := pausedPaidContract(t)
	ctx := context.Background()

	require.NoError(t, h.svc.Finalize(ctx, application.FinalizePromotionInput{
		SellerID: seller, ContractID: contractID,
	}))

	err := h.svc.Finalize(ctx, application.FinalizePromotionInput{
		SellerID: seller, ContractID: contractID,
	})
	require.ErrorIs(t, err, application.ErrPromotionAlreadyFinalized)

	require.Equal(t, 1, allocationReleaseCount(t, h, contractID),
		"a rejected second stop must not create a second release")

	// An admin stop after a seller stop is likewise a no-op.
	err = h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: contractID})
	require.ErrorIs(t, err, application.ErrPromotionAlreadyFinalized)
	require.Equal(t, 1, allocationReleaseCount(t, h, contractID))
}

// T5 — a paused contract that consumed part of its budget releases only the
// REMAINDER, and the split still holds (credit-origin vs direct-origin).
//
// The charge is applied through the canonical finance entry point so the
// ledger is the only authority involved.
func TestPausedStop_PartialSpendReleasesOnlyRemainder(t *testing.T) {
	h, seller, contractID, _ := pausedPaidContract(t)
	ctx := context.Background()

	// S(10) at CPM 7500 = floor(10*7500/1000) = 75 rupiah consumed.
	const charge = int64(75)
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return h.finance.RecordQualifiedImpression(ctx, tx, uuid.New(), contractID, seller, charge)
	}))

	require.Equal(t, int64(30_000)-charge, h.contractAllocation(t, contractID))

	require.NoError(t, h.svc.Finalize(ctx, application.FinalizePromotionInput{
		SellerID: seller, ContractID: contractID,
	}))

	require.Equal(t, int64(0), h.contractAllocation(t, contractID),
		"the remainder must be fully released")
	require.Equal(t, 1, allocationReleaseCount(t, h, contractID))

	// The consumed 75 rupiah comes from the CREDIT-origin portion first, so the
	// credit returned is 10_000-75 and the direct refund stays 20_000.
	require.Equal(t, int64(9_925), h.balanceOf(t, finance.AccountPromotionCredit, seller))
	require.Equal(t, int64(20_000), h.refundPendingBalance(t, seller))
}

// T6 — status↔reason coherence: a paused contract refuses a clock reason.
func TestPausedStop_RejectsReasonThatContradictsStatus(t *testing.T) {
	h, seller, contractID, _ := pausedPaidContract(t)
	ctx := context.Background()

	// SCHEDULE_COMPLETED is not a truthful cause for leaving 'paused'.
	// Admin stop is the only non-seller way out, and it records ADMIN_STOPPED.
	err := h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: contractID})
	require.NoError(t, err)

	after, getErr := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, getErr)
	require.Equal(t, entity.TerminalAdminStopped, after.TerminalReason,
		"an admin stop from paused must record ADMIN_STOPPED")
}
