//go:build integration

package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	configrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/outbox"
	contractapp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractentity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

type ap04QviFailingAuditPort struct{}

func (ap04QviFailingAuditPort) Record(context.Context, audit.Entry) error {
	return errors.New("audit backend unavailable")
}
func (ap04QviFailingAuditPort) RecordTx(context.Context, db.Tx, audit.Entry) error {
	return errors.New("audit backend unavailable")
}

type ap04QviFailingOutbox struct{}

func (ap04QviFailingOutbox) Append(context.Context, db.Tx, outbox.Envelope) error {
	return errors.New("outbox backend unavailable")
}

func ap04QviInstallTrigger(
	t *testing.T,
	h *deliveryHarness,
	triggerName, fnName, table, fnSQL, triggerSQL string,
) func() {
	t.Helper()
	ctx := context.Background()
	if _, err := h.tdb.Pool().Exec(ctx, fnSQL); err != nil {
		t.Fatalf("create trigger function %s: %v", fnName, err)
	}
	if _, err := h.tdb.Pool().Exec(ctx, triggerSQL); err != nil {
		t.Fatalf("create trigger %s: %v", triggerName, err)
	}
	drop := func() {
		_, _ = h.tdb.Pool().Exec(ctx, `DROP TRIGGER IF EXISTS `+triggerName+` ON `+table)
		_, _ = h.tdb.Pool().Exec(ctx, `DROP FUNCTION IF EXISTS `+fnName+`()`)
	}
	t.Cleanup(drop)
	return drop
}

func ap04QviCount(t *testing.T, h *deliveryHarness, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func (h *deliveryHarness) countQualificationProcess(t *testing.T, status string) int {
	t.Helper()
	return ap04QviCount(t, h, `
		SELECT COUNT(*) FROM promotion_qualification_processes WHERE status = $1
	`, status)
}

func (h *deliveryHarness) countQviOutbox(t *testing.T) int {
	t.Helper()
	return ap04QviCount(t, h, `
		SELECT COUNT(*) FROM outbox WHERE event_type = 'promotion.qualified_impression.recorded'
	`)
}

func (h *deliveryHarness) countQualificationAudit(t *testing.T) int {
	t.Helper()
	return ap04QviCount(t, h, `
		SELECT COUNT(*) FROM audit_records WHERE action = 'promotion_qualified_impression_recorded'
	`)
}

func restartDeliveryService(h *deliveryHarness) *deliveryapp.DeliveryService {
	return deliveryapp.NewDeliveryService(
		db.NewFromPool(h.tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(h.tdb.Pool())),
		h.finance,
		configapp.NewConfigService(configrepo.NewPlatformConfigRepository()),
		&stubEligibility{preflightOperable: true, txBoundaryOperable: true},
	)
}

func TestAP04QVI_QualificationAndChargeCommitPerDomainTransaction(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)
	revenueBefore := h.platformRevenue(t)

	evidenceID := uuid.New()
	qi, duplicate, err := h.recordQVI(ticket.ID, viewer, evidenceID, 0.8, 1200, 5)
	require.NoError(t, err)
	require.False(t, duplicate)
	require.NotNil(t, qi)
	require.Equal(t, int64(1), qi.SequenceN)
	require.Equal(t, int64(7), qi.ChargeRupiah)

	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore-qi.ChargeRupiah, h.allocationBalance(t, seller, c.ID))
	require.Equal(t, revenueBefore+qi.ChargeRupiah, h.platformRevenue(t))
	require.Equal(t, "consumed", h.ticketStatus(t, ticket.ID))
	require.Equal(t, 1, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 0, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 1, h.countQviOutbox(t))
	require.Equal(t, 1, h.countQualificationAudit(t))

	// Retry with the same ticket identity is idempotent: same QVI, no second
	// outbox/audit/process row, and no second ledger charge.
	retry, duplicate, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.9, 1500, 6)
	require.NoError(t, err)
	require.True(t, duplicate)
	require.Equal(t, qi.ID, retry.ID)
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, 1, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 1, h.countQviOutbox(t))
	require.Equal(t, 1, h.countQualificationAudit(t))
	require.Equal(t, allocBefore-qi.ChargeRupiah, h.allocationBalance(t, seller, c.ID))
}

func TestAP04QVI_QualificationFailureLeavesNoFinancialCharge(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)

	// Make the allocation insufficient: qualification must fail before any
	// Promotion QVI/process/outbox/audit or Finance ledger mutation.
	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE financial_accounts
		SET balance = 0
		WHERE account_type = 'PROMOTION_ALLOCATION'
		  AND user_id = $1
		  AND holder_id = $2
	`, seller, c.ID)
	require.NoError(t, err)

	_, _, err = h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.Error(t, err)

	require.Equal(t, 0, h.countQI(t, c.ID))
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, "issued", h.ticketStatus(t, ticket.ID))
	require.Equal(t, 0, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 0, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 0, h.countQviOutbox(t))
	require.Equal(t, 0, h.countQualificationAudit(t))
	require.Equal(t, int64(0), h.allocationBalance(t, seller, c.ID))

	_, err = h.tdb.Pool().Exec(context.Background(), `
		UPDATE financial_accounts
		SET balance = $3
		WHERE account_type = 'PROMOTION_ALLOCATION'
		  AND user_id = $1
		  AND holder_id = $2
	`, seller, c.ID, allocBefore)
	require.NoError(t, err)
}

func TestAP04QVI_FinanceFailureAfterQualificationRecoversSafely(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)

	drop := ap04QviInstallTrigger(t, h,
		"ap04_fail_qvi_charge", "ap04_fail_qvi_charge_fn", "ledger_transactions",
		`CREATE OR REPLACE FUNCTION ap04_fail_qvi_charge_fn() RETURNS trigger AS $$
		 BEGIN
		   IF NEW.reference_type = 'promotion_qi' THEN
		     RAISE EXCEPTION 'injected promotion qi charge failure';
		   END IF;
		   RETURN NEW;
		 END; $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER ap04_fail_qvi_charge BEFORE INSERT ON ledger_transactions
		 FOR EACH ROW EXECUTE FUNCTION ap04_fail_qvi_charge_fn()`)

	_, _, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.Error(t, err)

	// Promotion qualification committed locally with its outbox/audit and a
	// durable pending charge process; Finance wrote no ledger movement.
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, "consumed", h.ticketStatus(t, ticket.ID))
	require.Equal(t, 1, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 0, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore, h.allocationBalance(t, seller, c.ID))
	require.Equal(t, 1, h.countQviOutbox(t))
	require.Equal(t, 1, h.countQualificationAudit(t))
	require.Equal(t, 1, ap04QviCount(t, h, `
		SELECT COUNT(*) FROM promotion_qualification_processes
		WHERE status = 'pending' AND attempts >= 1 AND COALESCE(last_error, '') <> ''
	`))

	// Simulate restart: a brand-new service instance must recover from durable
	// Promotion state and book the charge once.
	drop()
	restarted := restartDeliveryService(h)
	processed, failed, err := restarted.ProcessDueQualificationProcesses(context.Background(), 10)
	require.NoError(t, err)
	require.GreaterOrEqual(t, processed, 1)
	require.Zero(t, failed)

	require.Equal(t, 1, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 0, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore-7, h.allocationBalance(t, seller, c.ID))

	// Terminal process is not re-processed and a duplicate request does not
	// create a second charge.
	processed, failed, err = restarted.ProcessDueQualificationProcesses(context.Background(), 10)
	require.NoError(t, err)
	require.Zero(t, processed)
	require.Zero(t, failed)
	retry, duplicate, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.NoError(t, err)
	require.True(t, duplicate)
	require.Equal(t, int64(1), retry.SequenceN)
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore-7, h.allocationBalance(t, seller, c.ID))
}

func TestAP04QVI_ProcessCompletionFailureRecoversWithoutDoubleCharge(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)
	revenueBefore := h.platformRevenue(t)

	drop := ap04QviInstallTrigger(t, h,
		"ap04_fail_qvi_process_complete", "ap04_fail_qvi_process_complete_fn", "promotion_qualification_processes",
		`CREATE OR REPLACE FUNCTION ap04_fail_qvi_process_complete_fn() RETURNS trigger AS $$
		 BEGIN
		   IF OLD.status = 'pending' AND NEW.status = 'completed' THEN
		     RAISE EXCEPTION 'injected qualification process completion failure';
		   END IF;
		   RETURN NEW;
		 END; $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER ap04_fail_qvi_process_complete BEFORE UPDATE ON promotion_qualification_processes
		 FOR EACH ROW EXECUTE FUNCTION ap04_fail_qvi_process_complete_fn()`)

	_, _, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.Error(t, err)

	// Finance charge already committed once; completion is still pending.
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore-7, h.allocationBalance(t, seller, c.ID))
	require.Equal(t, revenueBefore+7, h.platformRevenue(t))
	require.Equal(t, 1, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 0, h.countQualificationProcess(t, "completed"))

	drop()
	restarted := restartDeliveryService(h)
	processed, failed, err := restarted.ProcessDueQualificationProcesses(context.Background(), 10)
	require.NoError(t, err)
	require.GreaterOrEqual(t, processed, 1)
	require.Zero(t, failed)

	require.Equal(t, 1, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 0, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID), "recovery must not double charge")
	require.Equal(t, allocBefore-7, h.allocationBalance(t, seller, c.ID))
	require.Equal(t, revenueBefore+7, h.platformRevenue(t))
}

func TestAP04QVI_AuditFailureRollsBackLocalMutationAndOutbox(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)

	h.delivery.SetAuditPort(ap04QviFailingAuditPort{})
	_, _, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.Error(t, err)

	require.Equal(t, 0, h.countQI(t, c.ID))
	require.Equal(t, "issued", h.ticketStatus(t, ticket.ID))
	require.Equal(t, 0, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 0, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 0, h.countQviOutbox(t))
	require.Equal(t, 0, h.countQualificationAudit(t))
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore, h.allocationBalance(t, seller, c.ID))

	// With the canonical AuditPort restored, the same durable inputs complete.
	h.delivery.SetAuditPort(audit.NewSQLPortFromDB(db.NewFromPool(h.tdb.Pool())))
	qi, duplicate, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.NoError(t, err)
	require.False(t, duplicate)
	require.NotNil(t, qi)
	require.Equal(t, 1, h.countQI(t, c.ID))
	require.Equal(t, 1, h.countQviOutbox(t))
	require.Equal(t, 1, h.countQualificationAudit(t))
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
}

func TestAP04QVI_OutboxFailureRollsBackLocalMutation(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	allocBefore := h.allocationBalance(t, seller, c.ID)

	h.delivery.SetOutbox(ap04QviFailingOutbox{})
	_, _, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.Error(t, err)

	require.Equal(t, 0, h.countQI(t, c.ID))
	require.Equal(t, "issued", h.ticketStatus(t, ticket.ID))
	require.Equal(t, 0, h.countQualificationProcess(t, "pending"))
	require.Equal(t, 0, h.countQualificationProcess(t, "completed"))
	require.Equal(t, 0, h.countQviOutbox(t))
	require.Equal(t, 0, h.countQualificationAudit(t))
	require.Equal(t, 0, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, allocBefore, h.allocationBalance(t, seller, c.ID))
}

func TestAP04QVI_FinalizationWaitsForPendingChargeAndReleasesOnce(t *testing.T) {
	h := newDeliveryHarness(t)
	c, seller, viewer, ticket := h.qviFixture(t, 50_000)
	ctx := context.Background()

	drop := ap04QviInstallTrigger(t, h,
		"ap04_fail_qvi_finalize_charge", "ap04_fail_qvi_finalize_charge_fn", "ledger_transactions",
		`CREATE OR REPLACE FUNCTION ap04_fail_qvi_finalize_charge_fn() RETURNS trigger AS $$
		 BEGIN
		   IF NEW.reference_type = 'promotion_qi' THEN
		     RAISE EXCEPTION 'injected promotion qi charge failure';
		   END IF;
		   RETURN NEW;
		 END; $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER ap04_fail_qvi_finalize_charge BEFORE INSERT ON ledger_transactions
		 FOR EACH ROW EXECUTE FUNCTION ap04_fail_qvi_finalize_charge_fn()`)

	_, _, err := h.recordQVI(ticket.ID, viewer, uuid.New(), 0.8, 1200, 5)
	require.Error(t, err)
	require.Equal(t, 1, h.countQualificationProcess(t, "pending"))

	// Finalization must not release the allocation while the committed QVI
	// charge is still pending.
	err = h.contracts.Finalize(ctx, contractapp.FinalizePromotionInput{
		SellerID: seller, ContractID: c.ID,
	})
	require.Error(t, err)
	current, err := h.contracts.Get(ctx, seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, contractentity.StatusActive, current.Status)

	drop()
	processed, failed, err := restartDeliveryService(h).ProcessDueQualificationProcesses(ctx, 10)
	require.NoError(t, err)
	require.GreaterOrEqual(t, processed, 1)
	require.Zero(t, failed)
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))

	require.NoError(t, h.contracts.Finalize(ctx, contractapp.FinalizePromotionInput{
		SellerID: seller, ContractID: c.ID,
	}))
	finalized, err := h.contracts.Get(ctx, seller, c.ID)
	require.NoError(t, err)
	require.Equal(t, contractentity.StatusFinalized, finalized.Status)
	require.Equal(t, int64(0), h.allocationBalance(t, seller, c.ID))
	require.Equal(t, 1, h.releaseTxCountForContract(t, c.ID))

	// Replaying recovery after finalization does not duplicate the charge or
	// the release.
	processed, failed, err = restartDeliveryService(h).ProcessDueQualificationProcesses(ctx, 10)
	require.NoError(t, err)
	require.Zero(t, processed)
	require.Zero(t, failed)
	require.Equal(t, 1, h.qiLedgerTxCountForContract(t, c.ID))
	require.Equal(t, 1, h.releaseTxCountForContract(t, c.ID))
	require.Equal(t, int64(99_993), h.promotionCreditBalance(t, seller))
}
