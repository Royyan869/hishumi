//go:build integration

package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

type failingAuditPort struct{}

func (failingAuditPort) Record(context.Context, audit.Entry) error {
	return errors.New("audit backend unavailable")
}
func (failingAuditPort) RecordTx(context.Context, db.Tx, audit.Entry) error {
	return errors.New("audit backend unavailable")
}

func ap04PromotionCount(t *testing.T, h *chainHarness, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func ap04PromotionInstallTrigger(t *testing.T, h *chainHarness, name, table, fnSQL, triggerSQL string) func() {
	t.Helper()
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		if _, err := tx.Exec(context.Background(), fnSQL); err != nil {
			return err
		}
		if _, err := tx.Exec(context.Background(), triggerSQL); err != nil {
			return err
		}
		return nil
	}))
	drop := func() {
		_ = h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
			_, _ = tx.Exec(context.Background(), `DROP TRIGGER IF EXISTS `+name+` ON `+table)
			return nil
		})
	}
	t.Cleanup(drop)
	return drop
}

// Audit failure must roll back the Promotion approval action atomically.
// Retrying the same approval after audit recovery completes the durable intent
// without double funding.
func TestAP04Promotion_ApprovalAuditFailureRollsBackAndRecoveryCompletes(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	res, err := h.submitCampaign(t, seller, target, 30_000, 3, uuid.NewString())
	require.NoError(t, err)
	admin := ensureTestAdmin(t, h.tdb)

	h.svc.SetAuditPort(failingAuditPort{})
	_, err = h.svc.Approve(ctx, admin, res.Contract.ID)
	require.Error(t, err)

	// Promotion-owned business action rolled back with its audit/outbox.
	current, err := h.svc.Get(ctx, seller, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPendingReview, current.Status)
	require.Nil(t, current.ApprovedAt)
	require.Equal(t, 0, h.countOutbox(t, "promotion.campaign.approved", res.Contract.ID))
	require.Equal(t, 0, h.countReviewHistory(t, res.Contract.ID, "approve"))
	require.Equal(t, 0, h.countBilling(t, res.Contract.ID))
	require.Equal(t, int64(0), h.contractAllocation(t, res.Contract.ID))
	require.Equal(t, int64(10_000), h.creditBalance(t, seller))
	require.Equal(t, 1, ap04PromotionCount(t, h, `
		SELECT COUNT(*) FROM promotion_lifecycle_processes
		WHERE contract_id = $1 AND kind = 'approval' AND status = 'pending'
	`, res.Contract.ID), "failed approval must remain a recoverable pending process")

	// Restore canonical audit port and retry the same approve command.
	h.svc.SetAuditPort(audit.NewSQLPortFromDB(db.NewFromPool(h.tdb.Pool())))
	approved, err := h.svc.Approve(ctx, admin, res.Contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, approved.Status)
	require.Equal(t, int64(10_000), approved.CreditAppliedRupiah)
	require.Equal(t, int64(20_000), approved.AmountDueRupiah)
	require.Equal(t, int64(10_000), h.contractAllocation(t, res.Contract.ID))
	require.Equal(t, int64(0), h.creditBalance(t, seller))
	require.Equal(t, 1, h.countBilling(t, res.Contract.ID))
	require.Equal(t, 1, h.countOutbox(t, "promotion.campaign.approved", res.Contract.ID))
	require.Equal(t, 1, h.countReviewHistory(t, res.Contract.ID, "approve"))
	require.Equal(t, 1, ap04PromotionCount(t, h, `
		SELECT COUNT(*) FROM audit_records
		WHERE target_id = $1 AND action = 'promotion_contract_approved'
	`, res.Contract.ID))

	// A duplicate approval is still rejected and creates no second billing or
	// ledger allocation.
	_, err = h.svc.Approve(ctx, admin, res.Contract.ID)
	require.ErrorIs(t, err, application.ErrPromotionNotPendingReview)
	require.Equal(t, 1, h.countBilling(t, res.Contract.ID))

	var fundingTx int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM ledger_transactions
		WHERE reference_type = 'promotion_credit_allocation' AND reference_id = $1
	`, res.Contract.ID).Scan(&fundingTx))
	require.Equal(t, 2, fundingTx, "reversal + retry allocation are the only credit entries")
	var allocationCredit int64
	require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN e.entry_type = 'debit' THEN e.amount ELSE -e.amount END), 0)
		FROM ledger_entries e
		JOIN ledger_transactions t ON t.id = e.transaction_id
		WHERE t.reference_id = $1
		  AND EXISTS (
		    SELECT 1 FROM financial_accounts a
		    WHERE a.id = e.account_id AND a.account_type = 'PROMOTION_ALLOCATION'
		  )
	`, res.Contract.ID).Scan(&allocationCredit))
	require.Equal(t, int64(-10_000), allocationCredit, "allocation credit balance is the canonical liability sign")
}

// Finance release failure after the Promotion finalization committed must be
// recoverable through the durable process row; retry releases exactly once.
func TestAP04Promotion_FinalizationFinanceFailureRecoversOnce(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 30_000)
	target := h.newTarget(t, seller)
	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, contract.Status)
	require.Equal(t, int64(30_000), h.contractAllocation(t, contract.ID))

	drop := ap04PromotionInstallTrigger(t, h,
		"ap04_fail_promotion_release", "ledger_transactions",
		`CREATE OR REPLACE FUNCTION ap04_fail_promotion_release() RETURNS trigger AS $$
		 BEGIN
		   IF NEW.reference_type = 'promotion_allocation_release' THEN
		     RAISE EXCEPTION 'injected promotion release failure';
		   END IF;
		   RETURN NEW;
		 END; $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER ap04_fail_promotion_release BEFORE INSERT ON ledger_transactions
		 FOR EACH ROW EXECUTE FUNCTION ap04_fail_promotion_release()`)

	err = h.finalizeContract(t, seller, contract.ID)
	require.Error(t, err)
	// Promotion finalization committed; Finance release is pending recovery.
	finalized, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusFinalized, finalized.Status)
	require.Equal(t, int64(30_000), h.contractAllocation(t, contract.ID))
	require.Equal(t, 1, ap04PromotionCount(t, h, `
		SELECT COUNT(*) FROM promotion_lifecycle_processes
		WHERE contract_id = $1 AND kind = 'finalization' AND status = 'pending'
	`, contract.ID))

	drop()
	processed, failed, err := h.svc.ProcessDuePromotionProcesses(ctx, 10)
	require.NoError(t, err)
	require.GreaterOrEqual(t, processed, 1)
	require.Zero(t, failed)
	require.Equal(t, int64(0), h.contractAllocation(t, contract.ID))
	require.Equal(t, int64(30_000), h.creditBalance(t, seller))
	require.Equal(t, 1, ap04PromotionCount(t, h, `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, "promotion_allocation_release_"+contract.ID.String()))
	require.Equal(t, 0, ap04PromotionCount(t, h, `
		SELECT COUNT(*) FROM promotion_lifecycle_processes
		WHERE contract_id = $1 AND kind = 'finalization' AND status = 'pending'
	`, contract.ID))
}

// Billing settlement failure after activation (Billing paid update fails) is
// recovered by the durable settlement process without double funding.
func TestAP04Promotion_SettlementBillingFailureRecoversWithoutDoubleFunding(t *testing.T) {
	h := newChainHarness(t)
	h.seedConfig(t, 7500, 10_000)
	h.enableDelivery(t)
	h.wireBilling()
	ctx := context.Background()

	seller := h.newSeller(t, 10_000)
	target := h.newTarget(t, seller)
	contract, err := h.createContract(t, seller, target, 30_000, 3)
	require.NoError(t, err)
	require.Equal(t, entity.StatusPrepared, contract.Status)
	billingID, amount, status := h.fundingBilling(t, contract.ID)
	require.Equal(t, int64(20_000), amount)
	require.Equal(t, "pending", status)

	drop := ap04PromotionInstallTrigger(t, h,
		"ap04_fail_billing_paid", "billing_transactions",
		`CREATE OR REPLACE FUNCTION ap04_fail_billing_paid() RETURNS trigger AS $$
		 BEGIN
		   IF NEW.status = 'paid' AND OLD.status = 'pending' THEN
		     RAISE EXCEPTION 'injected billing paid failure';
		   END IF;
		   RETURN NEW;
		 END; $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER ap04_fail_billing_paid BEFORE UPDATE ON billing_transactions
		 FOR EACH ROW EXECUTE FUNCTION ap04_fail_billing_paid()`)

	paid, err := h.settleBilling(t, billingID)
	require.Error(t, err)
	require.False(t, paid)
	active, err := h.svc.Get(ctx, seller, contract.ID)
	require.NoError(t, err)
	require.Equal(t, entity.StatusActive, active.Status)
	require.Equal(t, int64(30_000), h.contractAllocation(t, contract.ID))
	require.Equal(t, "pending", func() string {
		_, _, st := h.fundingBilling(t, contract.ID)
		return st
	}())
	require.Equal(t, 1, ap04PromotionCount(t, h, `
		SELECT COUNT(*) FROM promotion_lifecycle_processes
		WHERE contract_id = $1 AND kind = 'funding_settlement' AND status = 'pending'
	`, contract.ID))

	drop()
	processed, failed, err := h.svc.ProcessDuePromotionProcesses(ctx, 10)
	require.NoError(t, err)
	require.GreaterOrEqual(t, processed, 1)
	require.Zero(t, failed)
	_, _, statusAfter := h.fundingBilling(t, contract.ID)
	require.Equal(t, string(billingentity.StatusPaid), statusAfter)
	require.Equal(t, int64(30_000), h.contractAllocation(t, contract.ID))
	require.Equal(t, 1, ap04PromotionCount(t, h, `
		SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1
	`, "promotion_contract_funding_"+contract.ID.String()))
}
