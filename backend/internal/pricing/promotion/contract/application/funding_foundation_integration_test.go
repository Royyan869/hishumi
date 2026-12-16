//go:build integration

package application_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

type activeAccountStub struct{}

func (activeAccountStub) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (activeAccountStub) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (activeAccountStub) IsBanned(context.Context, uuid.UUID) (bool, error) { return false, nil }

type noOpRoleChecker struct{}

func (noOpRoleChecker) IsAdmin(context.Context, uuid.UUID) (bool, error) { return false, nil }
func (noOpRoleChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}
func (noOpRoleChecker) IsSeller(context.Context, uuid.UUID) (bool, error) { return true, nil }

func (h *chainHarness) wireBilling() {
	billingSvc := billingapp.NewBillingService(noOpRoleChecker{}, activeAccountStub{})
	billingSvc.SetPromotionContractFundingFinalizer(h.svc)
	h.svc.SetBillingService(billingSvc)
	h.billing = billingSvc
}

func (h *chainHarness) creditBalance(t *testing.T, seller uuid.UUID) int64 {
	t.Helper()
	var balance int64
	err := h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL
	`, finance.AccountPromotionCredit, seller).Scan(&balance)
	require.NoError(t, err)
	return balance
}

func (h *chainHarness) contractAllocation(t *testing.T, contractID uuid.UUID) int64 {
	t.Helper()
	var balance int64
	err := h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND holder_id = $2
	`, finance.AccountPromotionAllocation, contractID).Scan(&balance)
	require.NoError(t, err)
	return balance
}

func (h *chainHarness) fundingBilling(t *testing.T, contractID uuid.UUID) (uuid.UUID, int64, string) {
	t.Helper()
	var id uuid.UUID
	var amount int64
	var status string
	err := h.tdb.Pool().QueryRow(context.Background(), `
		SELECT id, gross_amount, status::text FROM billing_transactions
		WHERE target_id = $1 AND type = $2
	`, contractID, string(billingentity.TypePromotionContractFunding)).Scan(&id, &amount, &status)
	require.NoError(t, err)
	return id, amount, status
}

func (h *chainHarness) createContract(t *testing.T, seller, target uuid.UUID, budget, duration int64) (*entity.Contract, error) {
	t.Helper()
	result, err := h.svc.Submit(context.Background(), application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           entity.KindInternal,
		BudgetRupiah:   budget,
		DurationDays:   duration,
		Nationwide:     true,
		Targets:        []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: target}},
		IdempotencyKey: uuid.New().String(),
	})
	if err != nil {
		return nil, err
	}
	if result.Contract.Status == entity.StatusPendingReview {
		admin := ensureTestAdmin(t, h.tdb)
		return h.svc.Approve(context.Background(), admin, result.Contract.ID)
	}
	return result.Contract, nil
}

func TestFundingFoundation_NoCreditCreatesPreparedWithFullAmountDue(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 0)
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, contract.Status)
	require.Equal(t, int64(0), contract.CreditAppliedRupiah)
	require.Equal(t, int64(30_000), contract.AmountDueRupiah)
	require.True(t, contract.PlannedStart.IsZero(), "prepared must not start the planned window")
	require.True(t, contract.PlannedFinish.IsZero())

	require.Equal(t, int64(0), h.contractAllocation(t, contract.ID))

	billingID, amount, status := h.fundingBilling(t, contract.ID)
	require.NotEqual(t, uuid.Nil, billingID)
	require.Equal(t, int64(30_000), amount)
	require.Equal(t, "pending", status)

	var seconds float64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT EXTRACT(EPOCH FROM (funding_expires_at - created_at))
		FROM promotion_contracts WHERE id = $1
	`, contract.ID).Scan(&seconds))
	require.InDelta(t, 24*60*60, seconds, 1)
}

func TestFundingFoundation_PartialCreditCreatesPreparedAndMovesCredit(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, contract.Status)
	require.Equal(t, int64(10_000), contract.CreditAppliedRupiah)
	require.Equal(t, int64(20_000), contract.AmountDueRupiah)
	require.Equal(t, int64(0), h.creditBalance(t, seller))
	require.Equal(t, int64(10_000), h.contractAllocation(t, contract.ID))

	_, amount, _ := h.fundingBilling(t, contract.ID)
	require.Equal(t, int64(20_000), amount)
	require.True(t, contract.PlannedStart.IsZero())
}

func TestFundingFoundation_FullCreditActivatesAndStartsPlannedWindow(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, contract.Status)
	require.Equal(t, int64(30_000), contract.CreditAppliedRupiah)
	require.Equal(t, int64(0), contract.AmountDueRupiah)
	require.Equal(t, int64(30_000), h.contractAllocation(t, contract.ID))
	require.Equal(t, int64(0), h.creditBalance(t, seller))
	require.False(t, contract.PlannedStart.IsZero())
	require.Equal(t, 3*24*time.Hour, contract.PlannedFinish.Sub(contract.PlannedStart).Round(time.Second))

	var billingCount int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM billing_transactions WHERE target_id = $1
	`, contract.ID).Scan(&billingCount))
	require.Equal(t, 0, billingCount, "fully credit-funded contract has no billing")
}

func TestFundingFoundation_PlatformDisabledRejectsBeforeFinancialMovement(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000) // disabled
	h.wireBilling()

	seller := h.newSeller(t, 50_000)
	target := h.newTarget(t, seller)

	_, err := h.createContract(t, seller, target, 30_000, 3)
	require.ErrorIs(t, err, application.ErrPromotionDisabled)

	require.Equal(t, int64(50_000), h.creditBalance(t, seller))
	var contracts int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contracts WHERE seller_id = $1
	`, seller).Scan(&contracts))
	require.Equal(t, 0, contracts)
	var allocations int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2
	`, finance.AccountPromotionAllocation, seller).Scan(&allocations))
	require.Equal(t, 0, allocations)
}

func TestFundingFoundation_ConcurrentCreateOnlyOneContract(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 100_000)
	target := h.newTarget(t, seller)

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.createContract(t, seller, target, 30_000, 3)
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	var ok, slot int
	for err := range results {
		if err == nil {
			ok++
			continue
		}
		var slotErr *application.ErrPromotionSellerSlotOccupied
		if errors.As(err, &slotErr) {
			slot++
		}
	}
	require.Equal(t, 1, ok)
	require.Equal(t, 1, slot)

	var contracts int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contracts WHERE seller_id = $1
	`, seller).Scan(&contracts))
	require.Equal(t, 1, contracts)
}

func TestFundingFoundation_CreditApplicationLedgerIsBalancedAndIdempotent(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)

	key := "promotion_credit_allocation_" + contract.ID.String()
	var debit, credit int64
	var refType string
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT total_debit, total_credit, reference_type
		FROM ledger_transactions WHERE idempotency_key = $1
	`, key).Scan(&debit, &credit, &refType))
	require.Equal(t, debit, credit)
	require.Equal(t, "promotion_credit_allocation", refType)

	var signed int64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(SUM(CASE WHEN e.entry_type = 'debit' THEN e.amount ELSE -e.amount END), 0)
		FROM ledger_entries e
		JOIN ledger_transactions t ON t.id = e.transaction_id
		WHERE t.idempotency_key = $1
	`, key).Scan(&signed))
	require.Equal(t, int64(0), signed)

	// Replaying the same application must be a no-op, not a second move.
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := h.finance.RecordPromotionCreditAllocation(context.Background(), tx, contract.ID, seller, 10_000)
		return err
	}))
	var txCount int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, key).Scan(&txCount))
	require.Equal(t, 1, txCount)
	require.Equal(t, int64(10_000), h.contractAllocation(t, contract.ID))
}

func TestFundingFoundation_FailureAfterCreditMovementRollsBackEverything(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)

	// Duplicate queue entry fails AFTER the contract row and credit ledger move
	// were written inside the transaction; the whole transaction must roll back.
	_, err := h.svc.Create(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
		Targets: []application.PromotionTargetInput{
			{TargetType: "for_sale", TargetID: target},
			{TargetType: "for_sale", TargetID: target},
		},
	})
	require.Error(t, err)

	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	var contracts int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contracts WHERE seller_id = $1
	`, seller).Scan(&contracts))
	require.Equal(t, 0, contracts)
	var allocations int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2
	`, finance.AccountPromotionAllocation, seller).Scan(&allocations))
	require.Equal(t, 0, allocations)
	var ledger int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE reference_type = 'promotion_credit_allocation'
	`).Scan(&ledger))
	require.Equal(t, 0, ledger)
}

func TestFundingFoundation_StopPreparedReleasesCreditAndFreesSlot(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)

	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, contract.Status)
	require.Equal(t, int64(0), h.creditBalance(t, seller))

	require.NoError(t, h.svc.Finalize(context.Background(), application.FinalizePromotionInput{
		SellerID: seller, ContractID: contract.ID,
	}))

	finalized, err := h.svc.Get(context.Background(), seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	require.Equal(t, int64(0), h.contractAllocation(t, contract.ID))

	// Slot is free after finalization: a new contract can be created.
	second, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.NotEqual(t, contract.ID, second.ID)
}

func TestFundingFoundation_NoActiveContractHasPartialAllocation(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	_, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)

	rows, err := h.tdb.Pool().Query(context.Background(), `
		SELECT c.id, c.budget_rupiah, COALESCE(a.balance, 0)
		FROM promotion_contracts c
		LEFT JOIN financial_accounts a
		  ON a.holder_id = c.id AND a.account_type = $1
		WHERE c.status = 'active'
	`, finance.AccountPromotionAllocation)
	require.NoError(t, err)
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var budget, allocation int64
		require.NoError(t, rows.Scan(&id, &budget, &allocation))
		require.Equal(t, budget, allocation, "active contract %s has partial allocation", id)
	}
	require.NoError(t, rows.Err())

	// No legacy PROMOTE_BALANCE account may exist.
	var legacy int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM financial_accounts WHERE account_type = 'PROMOTE_BALANCE'
	`).Scan(&legacy))
	require.Equal(t, 0, legacy)
}
