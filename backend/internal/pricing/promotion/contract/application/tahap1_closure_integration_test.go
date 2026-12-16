//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// FINAL VERIFICATION — Tahap 1–11 closure
//
// Three scenarios requested by the Owner after the fix round:
//   F1 — Admin Stop on a PREPARED (unpaid) contract.
//   F2 — Seller Stop on a PAUSED contract whose allocation is fully spent.
//   F3 — FinalizeDueContracts after a NORMAL pause flow (no SQL forcing).
// ============================================================================

// ---------------------------------------------------------------------------
// F1 — Admin Stop on a prepared contract
// ---------------------------------------------------------------------------

// A prepared contract has applied credit but never started delivering. An admin
// must be able to terminate it; the release must return the credit-origin
// allocation to Kredit Promosi and mark the outstanding billing failed.
func TestAdminStop_PreparedContractReleasesCreditAndClosesBilling(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	ctx := context.Background()
	seller := h.newSeller(t, 10_000) // partial credit → prepared + amount due
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, contract.Status)
	require.Equal(t, int64(10_000), contract.CreditAppliedRupiah)
	require.Equal(t, int64(20_000), contract.AmountDueRupiah)

	billingID, _, billingStatus := h.fundingBilling(t, contract.ID)
	require.Equal(t, "pending", billingStatus)

	require.Empty(t, h.creditBalance(t, seller), "create already moved the credit")

	require.NoError(t, h.svc.StopByAdmin(ctx, application.AdminStopInput{ContractID: contract.ID}),
		"an admin must be able to stop a prepared contract")

	after, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, after.Status)
	require.Equal(t, entity.TerminalAdminStopped, after.TerminalReason)

	// The credit-origin allocation returns to Kredit Promosi. Direct payment was
	// never captured, so nothing lands in REFUND_PENDING.
	require.Equal(t, int64(0), h.contractAllocation(t, contract.ID))
	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	require.Equal(t, int64(0), h.refundPendingBalance(t, seller))

	// Exactly one release; the pending funding obligation is closed.
	require.Equal(t, 1, allocationReleaseCount(t, h, contract.ID))
	closedBillingID, _, billingStatusAfter := h.fundingBilling(t, contract.ID)
	require.Equal(t, billingID, closedBillingID, "the same obligation must be closed")
	require.Equal(t, "failed", billingStatusAfter,
		"stopping a prepared contract must close its funding obligation")

	// The seller slot is freed.
	var nonFinalized int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM promotion_contracts
		WHERE seller_id = $1 AND status IN ('prepared','active','paused','finalizing')
	`, seller).Scan(&nonFinalized))
	require.Zero(t, nonFinalized)
}

// ---------------------------------------------------------------------------
// F2 — Stop a paused contract whose allocation is fully spent
// ---------------------------------------------------------------------------

// Drain the allocation to exactly zero, then stop. No release should be booked
// (there is no remainder), no negative release may appear, and the ledger must
// stay balanced.
func TestPausedStop_FullySpentAllocationReleasesNothing(t *testing.T) {
	h, seller, contractID, _ := pausedPaidContract(t)
	ctx := context.Background()

	require.Equal(t, int64(30_000), h.contractAllocation(t, contractID))

	// Spend the ENTIRE allocation through the canonical charge path. The charge
	// is an explicit argument, so one charge of the full remaining budget drains
	// it to exactly zero (a partial charge would leave a remainder).
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return h.finance.RecordQualifiedImpression(ctx, tx, uuid.New(), contractID, seller, 30_000)
	}))
	require.Equal(t, int64(0), h.contractAllocation(t, contractID),
		"fixture must leave exactly zero allocation")

	// Guard the invariant the stop path relies on: allocation can never go
	// negative. A further charge must be refused by the finance authority.
	err := h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return h.finance.RecordQualifiedImpression(ctx, tx, uuid.New(), contractID, seller, 1)
	})
	require.ErrorIs(t, err, financeapp.ErrPromotionAllocationInsufficient,
		"a charge beyond the allocation must be refused, never produce a negative balance")

	// Now stop. There is no remainder, so no release transaction may be booked.
	require.NoError(t, h.svc.Finalize(ctx, application.FinalizePromotionInput{
		SellerID: seller, ContractID: contractID,
	}), "a paused, fully-spent contract must still be stoppable")

	after, getErr := h.svc.Get(ctx, seller, contractID)
	require.NoError(t, getErr)
	require.Equal(t, entity.StatusFinalized, after.Status)
	require.Equal(t, entity.TerminalSellerStopped, after.TerminalReason)

	require.Equal(t, int64(0), h.contractAllocation(t, contractID))
	require.Equal(t, 0, allocationReleaseCount(t, h, contractID),
		"a zero remainder must not create a release transaction")

	// Nothing was returned to the seller: the whole allocation was consumed.
	require.Equal(t, int64(0), h.creditBalance(t, seller))
	require.Equal(t, int64(0), h.refundPendingBalance(t, seller))

	// The allocation never went negative.
	var balance int64
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT balance FROM financial_accounts
		WHERE account_type = $1 AND holder_id = $2
	`, finance.AccountPromotionAllocation, contractID).Scan(&balance))
	require.GreaterOrEqual(t, balance, int64(0), "allocation balance must never be negative")

	// A second stop is a no-op and still books no release.
	err = h.svc.Finalize(ctx, application.FinalizePromotionInput{
		SellerID: seller, ContractID: contractID,
	})
	require.ErrorIs(t, err, application.ErrPromotionAlreadyFinalized)
	require.Equal(t, 0, allocationReleaseCount(t, h, contractID))
}

// ---------------------------------------------------------------------------
// F3 — FinalizeDueContracts after a NORMAL pause (no SQL forcing)
// ---------------------------------------------------------------------------

// The pause is produced by the real seller flow. No status, no timestamp and no
// planned window is manipulated afterwards, so this proves the sweep's own
// predicate — not a test fixture — keeps paused campaigns alive.
func TestFinalizeDueContracts_NormalPauseFlowLeavesContractPaused(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7_500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	ctx := context.Background()
	seller := h.newSeller(t, 30_000) // full credit → active immediately
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 1)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, contract.Status)

	// Normal pause flow only.
	require.NoError(t, h.svc.Pause(ctx, application.PauseInput{
		SellerID: seller, ContractID: contract.ID,
	}))

	paused, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, paused.Status)
	require.NotNil(t, paused.PausedAt)
	require.False(t, paused.PlannedFinish.IsZero(), "a delivered pause keeps its window")

	// The repository's own due query must not select the paused contract.
	dueIDs := h.dueContractIDs(t)
	require.NotContains(t, dueIDs, contract.ID,
		"the due query must exclude a paused contract")

	// And the orchestration entry must finalize nothing.
	finalized, err := h.svc.FinalizeDueContracts(ctx, 50)
	require.NoError(t, err)
	require.Zero(t, finalized, "the sweep must finalize no paused contract")

	after, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPaused, after.Status,
		"the contract must remain paused after the sweep runs")
	require.Equal(t, int64(30_000), h.contractAllocation(t, contract.ID),
		"a still-paused contract keeps its full allocation")
	require.Equal(t, 0, allocationReleaseCount(t, h, contract.ID))
	require.Empty(t, after.TerminalReason, "a paused contract is not terminal")
}

// dueContractIDs reads the canonical due list through the real repository and
// the real DB clock — no fixtures are forced.
func (h *chainHarness) dueContractIDs(t *testing.T) []uuid.UUID {
	t.Helper()
	repo := repository.NewContractRepository()
	var ids []uuid.UUID
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		now, err := repo.GetDBTime(context.Background(), tx)
		if err != nil {
			return err
		}
		ids, err = repo.ListDueForFinalization(context.Background(), tx, now, 100)
		return err
	}))
	return ids
}
