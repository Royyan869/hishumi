//go:build integration

package application_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	ledgerRepoImpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	"github.com/hishumi/backend/internal/finance/verifier"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/require"
)

type rejectingOperability struct{}

func (rejectingOperability) CheckOperability(context.Context, string, *uuid.UUID) (bool, string, error) {
	return false, "ineligible", nil
}
func (rejectingOperability) ValidateOwnership(context.Context, uuid.UUID, string, *uuid.UUID) error {
	return nil
}

func (h *chainHarness) refundPendingBalance(t *testing.T, seller uuid.UUID) int64 {
	t.Helper()
	var balance int64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE((
			SELECT balance FROM financial_accounts
			WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL
		), 0)
	`, finance.AccountPromotionRefundPending, seller).Scan(&balance))
	return balance
}

// systemBalance reads a system-owned account balance (user_id NULL).
func (h *chainHarness) systemBalance(t *testing.T, accountType string) int64 {
	t.Helper()
	var balance int64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE((
			SELECT balance FROM financial_accounts
			WHERE account_type = $1 AND user_id IS NULL AND holder_id IS NULL
		), 0)
	`, accountType).Scan(&balance))
	return balance
}

func (h *chainHarness) settleBilling(t *testing.T, billingID uuid.UUID) (bool, error) {
	t.Helper()
	paymentID := uuid.New()
	var newlyPaid bool
	err := h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		newlyPaid, err = h.billing.MarkPaidWithPayment(
			context.Background(), tx, billingID, &paymentID, nil, 0,
		)
		return err
	})
	return newlyPaid, err
}

func (h *chainHarness) lateCapture(t *testing.T, billingID, paymentID uuid.UUID) error {
	t.Helper()
	return h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return h.billing.HandlePromotionLateCapture(context.Background(), tx, billingID, paymentID, 0)
	})
}

func (h *chainHarness) finalizeContract(t *testing.T, seller, contractID uuid.UUID) error {
	t.Helper()
	return h.svc.Finalize(context.Background(), application.FinalizePromotionInput{
		SellerID: seller, ContractID: contractID,
	})
}

func (h *chainHarness) chargeQI(t *testing.T, seller, contractID uuid.UUID, amount int64) {
	t.Helper()
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return h.finance.RecordQualifiedImpression(context.Background(), tx, uuid.New(), contractID, seller, amount)
	}))
}

func TestPromotionPayment_ValidSettlementFundsAndActivates(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, c.Status)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid)

	active, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.Equal(t, int64(30_000), h.contractAllocation(t, c.ID))
	require.False(t, active.PlannedStart.IsZero())
	require.Equal(t, 3*24*time.Hour, active.PlannedFinish.Sub(active.PlannedStart).Round(time.Second))

	_, amount, status := h.fundingBilling(t, c.ID)
	require.Equal(t, int64(20_000), amount)
	require.Equal(t, "paid", status)
}

func TestPromotionPayment_DuplicateSettlementDoesNotDoubleFund(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	paid1, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid1)
	paid2, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.False(t, paid2)

	require.Equal(t, int64(30_000), h.contractAllocation(t, c.ID))
	var fundingTx int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, "promotion_contract_funding_"+c.ID.String()).Scan(&fundingTx))
	require.Equal(t, 1, fundingTx)
}

func TestPromotionPayment_CallbackContractACannotFundContractB(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	sellerA := h.newSeller(t, 10_000)
	targetA := h.newTarget(t, sellerA)
	cA, err := h.createContract(t, sellerA, targetA, 30_000, 3)
	require.NoError(t, err)
	billingA, _, _ := h.fundingBilling(t, cA.ID)

	sellerB := h.newSeller(t, 10_000)
	targetB := h.newTarget(t, sellerB)
	cB, err := h.createContract(t, sellerB, targetB, 30_000, 3)
	require.NoError(t, err)

	_, err = h.settleBilling(t, billingA)
	require.NoError(t, err)

	require.Equal(t, int64(30_000), h.contractAllocation(t, cA.ID))
	cBAfter, err := h.svc.Get(context.Background(), sellerB, cB.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, cBAfter.Status)
	require.Equal(t, int64(10_000), h.contractAllocation(t, cB.ID))
}

func TestPromotionPayment_PlatformDisabledAllowsExistingObligation(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	h.disableDelivery(t)
	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid)

	active, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.Equal(t, int64(30_000), h.contractAllocation(t, c.ID))
}

func TestPromotionPayment_PaymentAfterDeadlineRefundsAndFinalizes(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	// Force the funding deadline into the past.
	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_contracts
		SET created_at = NOW() - INTERVAL '2 hours',
		    approved_at = NOW() - INTERVAL '2 hours',
		    funding_expires_at = NOW() - INTERVAL '1 minute'
		WHERE id = $1
	`, c.ID)
	require.NoError(t, err)

	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.False(t, paid)

	finalized, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, int64(0), h.contractAllocation(t, c.ID))
	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	require.Equal(t, int64(20_000), h.refundPendingBalance(t, seller))

	_, _, status := h.fundingBilling(t, c.ID)
	require.Equal(t, "failed", status)
}

func TestPromotionPayment_DeadlineCleanupVsSettlementHasOneOutcome(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)
	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_contracts
		SET created_at = NOW() - INTERVAL '2 hours',
		    approved_at = NOW() - INTERVAL '2 hours',
		    funding_expires_at = NOW() - INTERVAL '1 minute'
		WHERE id = $1
	`, c.ID)
	require.NoError(t, err)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = h.svc.FinalizeDueContracts(context.Background(), 10)
	}()
	go func() {
		defer wg.Done()
		_, _ = h.settleBilling(t, billingID)
	}()
	wg.Wait()

	finalized, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, int64(0), h.contractAllocation(t, c.ID))
	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	require.Equal(t, int64(20_000), h.refundPendingBalance(t, seller))

	var releaseTx int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, "promotion_allocation_release_"+c.ID.String()).Scan(&releaseTx))
	require.Equal(t, 1, releaseTx)
}

func TestPromotionPayment_TargetInvalidationBeforeActivationRefunds(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	// Target becomes ineligible after contract creation, before callback.
	h.svc.SetTargetOperability(rejectingOperability{})

	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.False(t, paid)

	finalized, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	require.Equal(t, int64(20_000), h.refundPendingBalance(t, seller))
}

func TestPromotionPayment_StopPreparedWinsAgainstCallback(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	require.NoError(t, h.finalizeContract(t, seller, c.ID))
	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.False(t, paid)

	finalized, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, int64(0), h.contractAllocation(t, c.ID))
	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	require.Equal(t, int64(20_000), h.refundPendingBalance(t, seller), "settlement after Stop must become refund liability")
}

func TestPromotionPayment_FailedSettlementTransactionCanBeRecovered(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	// Corrupt the obligation amount to force the finalizer to reject; the
	// whole settlement transaction must roll back.
	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE billing_transactions SET gross_amount = 1 WHERE id = $1
	`, billingID)
	require.NoError(t, err)
	_, err = h.settleBilling(t, billingID)
	require.Error(t, err)

	prepared, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, prepared.Status)
	require.Equal(t, int64(10_000), h.contractAllocation(t, c.ID))

	var status string
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT status::text FROM billing_transactions WHERE id = $1
	`, billingID).Scan(&status))
	require.Equal(t, "pending", status)

	// Repair and retry the same obligation: settlement recovers.
	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE billing_transactions SET gross_amount = 20_000 WHERE id = $1
	`, billingID)
	require.NoError(t, err)
	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid)

	active, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.Equal(t, int64(30_000), h.contractAllocation(t, c.ID))
}

func TestPromotionPayment_ConcurrentWebhookAndDiscoverySettleOnce(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, _, _ := h.fundingBilling(t, c.ID)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.settleBilling(t, billingID)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	require.Equal(t, int64(30_000), h.contractAllocation(t, c.ID))
	active, err := h.svc.Get(context.Background(), seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
}

func TestPromotionFinancial_CreditFirstSplit(t *testing.T) {
	cases := []struct {
		name             string
		credit           int64
		budget           int64
		charge           int64
		wantCredit       int64
		wantRefund       int64
		hasDirectBilling bool
	}{
		{name: "credit_only", credit: 30_000, budget: 30_000, charge: 10_000, wantCredit: 20_000, wantRefund: 0, hasDirectBilling: false},
		{name: "mixed", credit: 10_000, budget: 30_000, charge: 15_000, wantCredit: 0, wantRefund: 15_000, hasDirectBilling: true},
		{name: "direct_only", credit: 0, budget: 30_000, charge: 10_000, wantCredit: 0, wantRefund: 20_000, hasDirectBilling: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newChainHarness(t)
			h.seedConfig(t, 7500, 10_000)
			h.enableDelivery(t)
			h.wireBilling()

			seller := h.newSeller(t, tc.credit)
			target := h.newTarget(t, seller)
			c, err := h.createContract(t, seller, target, tc.budget, 3)
			require.NoError(t, err)
			if tc.hasDirectBilling {
				billingID, _, _ := h.fundingBilling(t, c.ID)
				_, err := h.settleBilling(t, billingID)
				require.NoError(t, err)
			}
			h.chargeQI(t, seller, c.ID, tc.charge)
			require.NoError(t, h.finalizeContract(t, seller, c.ID))

			require.Equal(t, tc.wantCredit, h.creditBalance(t, seller))
			require.Equal(t, tc.wantRefund, h.refundPendingBalance(t, seller))
			require.Equal(t, int64(0), h.contractAllocation(t, c.ID))

			var signed int64
			require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
				SELECT COALESCE(SUM(CASE WHEN e.entry_type = 'debit' THEN e.amount ELSE -e.amount END), 0)
				FROM ledger_entries e
				JOIN ledger_transactions t ON t.id = e.transaction_id
				WHERE t.idempotency_key = $1
			`, "promotion_allocation_release_"+c.ID.String()).Scan(&signed))
			require.Equal(t, int64(0), signed)
		})
	}
}

func TestPromotionFinancial_LateCaptureLiabilityAndRefundSettlement(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, amount, _ := h.fundingBilling(t, c.ID)
	paymentID := uuid.New()

	bankBeforeCapture := h.systemBalance(t, finance.AccountPlatformBank)
	require.NoError(t, h.lateCapture(t, billingID, paymentID))
	require.NoError(t, h.lateCapture(t, billingID, paymentID)) // duplicate
	require.Equal(t, amount, h.refundPendingBalance(t, seller))
	require.Equal(t, bankBeforeCapture, h.systemBalance(t, finance.AccountPlatformBank),
		"booking a refund liability must not move platform bank cash")
	require.Equal(t, int64(10_000), h.contractAllocation(t, c.ID), "late capture must not alter the credit-funded allocation")

	// Late capture is refund-only: it must not fail the billing, finalize the
	// contract, or disturb a replacement pending payment intent.
	var billingStatus, contractStatus string
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT status::text FROM billing_transactions WHERE id = $1
	`, billingID).Scan(&billingStatus))
	require.Equal(t, "pending", billingStatus, "late capture must not change billing status")
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT status::text FROM promotion_contracts WHERE id = $1
	`, c.ID).Scan(&contractStatus))
	require.Equal(t, "prepared", contractStatus, "late capture must not finalize the contract")

	replacementMethod := "qris"
	replacementRef := billingID
	var replacement *paymentrepo.Payment
	_, err = h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO payment_methods (method_code, display_name, enabled, fee_type)
		VALUES ('qris', 'QRIS', true, 'flat')
		ON CONFLICT (method_code) DO NOTHING
	`)
	require.NoError(t, err)
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		replacement, err = paymentrepo.NewPaymentRepository().CreatePayment(context.Background(), tx, paymentrepo.CreatePaymentInput{
			UserID:            seller,
			PaymentNumber:     "PAY-" + uuid.NewString(),
			MidtransOrderID:   "MID-" + uuid.NewString(),
			GrossAmount:       money.New(amount),
			ServiceFeeAmount:  money.Zero(),
			ReferenceType:     paymentrepo.ReferenceTypeBilling,
			ReferenceID:       &replacementRef,
			ExpiredAt:         time.Now().Add(time.Hour),
			PaymentMethodCode: &replacementMethod,
		})
		return err
	}))
	require.NoError(t, h.lateCapture(t, billingID, paymentID))
	var replacementStatus string
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT status::text FROM payments WHERE id = $1
	`, replacement.ID).Scan(&replacementStatus))
	require.Equal(t, "pending", replacementStatus, "a superseded late capture must not disturb the replacement intent")

	// Refund pending is not Promotion credit and not withdrawable as Kredit.
	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID: seller, Kind: entity.KindInternal, BudgetRupiah: 30_000, DurationDays: 3, Nationwide: true,
		Targets: []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: target}},
	})
	require.NoError(t, err)
	require.Equal(t, int64(0), preview.AvailableFunding, "refund pending is not Kredit Promosi")

	// Refund pending is not part of the seller's withdrawable ceiling.
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := ledgerRepoImpl.NewLedgerRepository().GetOrCreateUserAccount(
			context.Background(), tx, finance.AccountSellerPayable, seller,
		)
		return err
	}))
	var withdrawable int64
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		summary, err := h.finance.GetSellerWithdrawable(context.Background(), tx, seller)
		if err != nil {
			return err
		}
		withdrawable = summary.Withdrawable
		return nil
	}))
	require.Equal(t, int64(0), withdrawable, "refund pending must not be withdrawable")

	// Seller settlement reduces the liability exactly once and pays it out of
	// the real platform bank asset (not the synthetic BANK_SETTLEMENT reserve).
	refundRef := uuid.New()
	bankBeforeSettlement := h.systemBalance(t, finance.AccountPlatformBank)
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return h.finance.RecordPromotionRefundSettlement(context.Background(), tx, refundRef, c.ID, &paymentID, seller, amount)
	}))
	require.Equal(t, int64(0), h.refundPendingBalance(t, seller))
	require.Equal(t, bankBeforeSettlement-amount, h.systemBalance(t, finance.AccountPlatformBank),
		"refund settlement must draw down PLATFORM_BANK by exactly the settled amount")

	// The settlement ledger row is traceable to the refund reference,
	// contract, and original payment, and is written exactly once.
	var traceCount int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions
		WHERE idempotency_key = $1
		  AND reference_type = 'promotion_refund_settlement'
		  AND reference_id = $2
		  AND payment_id = $3
	`, "promotion_refund_settlement_"+refundRef.String(), c.ID, paymentID).Scan(&traceCount))
	require.Equal(t, 1, traceCount)

	// Duplicate settlement with the same refund reference is a no-op.
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		return h.finance.RecordPromotionRefundSettlement(context.Background(), tx, refundRef, c.ID, &paymentID, seller, amount)
	}))
	require.Equal(t, int64(0), h.refundPendingBalance(t, seller))
	require.Equal(t, bankBeforeSettlement-amount, h.systemBalance(t, finance.AccountPlatformBank),
		"duplicate settlement must not pay out twice")

	// Whole-ledger strict verification after the refund liability is settled.
	snapshot, err := verifier.LoadSnapshot(context.Background(), h.tdb.Pool())
	require.NoError(t, err)
	report := verifier.Verify(snapshot, verifier.ModeStrict)
	require.False(t, report.HasFailures(), report.Format("promotion-refund-settlement-real-db"))
}

func TestPromotionFinancial_FinalizationIsIdempotent(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.NoError(t, h.finalizeContract(t, seller, c.ID))
	err = h.finalizeContract(t, seller, c.ID)
	require.Error(t, err)

	var releaseTx int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, "promotion_allocation_release_"+c.ID.String()).Scan(&releaseTx))
	require.Equal(t, 1, releaseTx)
	require.Equal(t, int64(30_000), h.creditBalance(t, seller))
}

// TestPromotionFinancial_SecondSettlementIsRefundOnly proves that once a
// billing is funded, a distinct second settlement is refund-only: it does not
// create a second funding entry and does not change the funded allocation.
func TestPromotionFinancial_SecondSettlementIsRefundOnly(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	c, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	billingID, amount, _ := h.fundingBilling(t, c.ID)

	paid, err := h.settleBilling(t, billingID)
	require.NoError(t, err)
	require.True(t, paid)

	secondPaymentID := uuid.New()
	var newlyPaid bool
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		var err error
		newlyPaid, err = h.billing.SettleBillingPayment(
			context.Background(), tx, billingID, &secondPaymentID, nil, 0, true, false,
		)
		return err
	}))
	require.False(t, newlyPaid, "second settlement must not fund the billing again")
	require.Equal(t, amount, h.refundPendingBalance(t, seller), "second settlement must become refund liability")
	require.Equal(t, int64(30_000), h.contractAllocation(t, c.ID), "second settlement must not change allocation")

	var fundingTx int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, "promotion_contract_funding_"+c.ID.String()).Scan(&fundingTx))
	require.Equal(t, 1, fundingTx)
}
