//go:build integration

package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	billingapp "github.com/hishumi/backend/internal/finance/billing/application"
	ledgerRepoImpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	financequery "github.com/hishumi/backend/internal/finance/query"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	configrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/internal/platform/geography"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	contractapp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	contractentity "github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	contractRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/contract/infrastructure/repository"
	deliveryapp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	deliveryentity "github.com/hishumi/backend/internal/pricing/promotion/delivery/entity"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	monitoringRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/monitoring/infrastructure/repository"
	monitoringRepo "github.com/hishumi/backend/internal/pricing/promotion/monitoring/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// Stubs
// ============================================================================

type allowAllGate struct{}

func (allowAllGate) EnsureCanPromote(context.Context, db.Tx, uuid.UUID) error { return nil }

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

type stubAllOperable struct{}

func (stubAllOperable) CheckOperability(context.Context, promoentity.TargetType, *uuid.UUID) (bool, string, error) {
	return true, "", nil
}
func (stubAllOperable) CheckOperabilityTx(context.Context, db.Tx, time.Time, promoentity.TargetType, *uuid.UUID) (bool, string, error) {
	return true, "", nil
}

// ============================================================================
// Harness
// ============================================================================

type monitoringHarness struct {
	tdb         *testdb.TestDB
	finance     *financeapp.FinanceService
	contracts   *contractapp.PromotionContractService
	deliver     *deliveryapp.DeliveryService
	measurement *deliveryapp.DeliveryMeasurementService
	billing     *billingapp.BillingService
	repo        *monitoringRepoImpl.AdminMonitoringRepositoryImpl
}

func newMonitoringHarness(t *testing.T) *monitoringHarness {
	t.Helper()

	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgRepo := configrepo.NewPlatformConfigRepository()
	cfgSvc := configapp.NewConfigService(cfgRepo)
	deliveryRepo := deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool()))

	contractSvc := contractapp.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		featureflag.NewService(cfgRepo),
		allowAllGate{},
		deliveryRepo,
		geography.NewRepository(tdb.Pool()),
	)
	billingSvc := billingapp.NewBillingService(noOpRoleChecker{}, activeAccountStub{})
	billingSvc.SetPromotionContractFundingFinalizer(contractSvc)
	contractSvc.SetBillingService(billingSvc)

	deliver := deliveryapp.NewDeliveryService(
		db.NewFromPool(tdb.Pool()),
		contractRepoImpl.NewContractRepository(),
		deliveryRepo,
		financeSvc,
		featureflag.NewService(cfgRepo),
		stubAllOperable{},
	)
	measurement := deliveryapp.NewDeliveryMeasurementService(
		db.NewFromPool(tdb.Pool()),
		deliveryRepoImpl.NewMeasurementRepository(),
		outboxRepo.NewOutboxRepository(db.NewFromPool(tdb.Pool())),
	)

	return &monitoringHarness{
		tdb:         tdb,
		finance:     financeSvc,
		contracts:   contractSvc,
		deliver:     deliver,
		measurement: measurement,
		billing:     billingSvc,
		repo:        monitoringRepoImpl.NewAdminMonitoringRepository(tdb.Pool(), identityquery.NewPostgresReader(db.NewFromPool(tdb.Pool())), financequery.NewPostgresReader(db.NewFromPool(tdb.Pool()))),
	}
}

// seedConfig seeds promotion CPM=500 so that QVI #1 charges 0 Rupiah and
// QVI #2 charges 1 Rupiah (cumulative CPM arithmetic). Zero-charge QVIs are
// still legitimate QVIs and must be counted.
func (h *monitoringHarness) seedConfig(t *testing.T) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES
			('promotion_cpm', 500, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_min_daily_budget', 1000, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_delivery_enabled', NULL, 'enabled', NULL, EXTRACT(epoch FROM now())::bigint)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text,
			    updated_at = EXTRACT(epoch FROM now())::bigint
	`)
	require.NoError(t, err)
}

func (h *monitoringHarness) newUser(t *testing.T, username string) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
	`, userID, "fb-"+userID.String()[:8], userID.String()+"@test.local")
	require.NoError(t, err)

	_, err = h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), NOW())
	`, uuid.New(), userID, username+"-"+userID.String()[:8])
	require.NoError(t, err)
	return userID
}

func (h *monitoringHarness) seedPromotionCredit(t *testing.T, seller uuid.UUID, amount int64) {
	t.Helper()
	if amount <= 0 {
		return
	}
	ledger := ledgerRepoImpl.NewLedgerRepository()
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		bankID, err := ledger.GetSystemAccountID(context.Background(), tx, finance.AccountBankSettlement)
		if err != nil {
			return err
		}
		creditID, err := ledger.GetOrCreateUserAccount(context.Background(), tx, finance.AccountPromotionCredit, seller)
		if err != nil {
			return err
		}
		_, _, err = ledger.CreateTransaction(
			context.Background(), tx,
			"test_monitoring_credit_"+uuid.New().String(),
			"test_promotion_credit", uuid.New(), nil, nil,
			[]ledgerepo.Entry{
				{AccountID: bankID, Amount: money.New(amount)},
				{AccountID: creditID, Amount: money.New(-amount)},
			},
		)
		return err
	}))
}

func (h *monitoringHarness) createContract(
	t *testing.T,
	seller uuid.UUID,
	budget, durationDays int64,
) (*contractentity.Contract, uuid.UUID) {
	t.Helper()
	targetID := uuid.New()
	contract, err := h.contracts.Create(context.Background(), contractapp.CreatePromotionInput{
		SellerID:     seller,
		Kind:         contractentity.KindInternal,
		BudgetRupiah: budget,
		DurationDays: durationDays,
		Nationwide:   true,
		Targets: []contractapp.PromotionTargetInput{
			{TargetType: "for_sale", TargetID: targetID},
		},
		IdempotencyKey: uuid.New().String(),
	})
	require.NoError(t, err)
	if contract.Status == contractentity.StatusPendingReview {
		adminID := uuid.New()
		_, err = h.tdb.Pool().Exec(context.Background(), `
			INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
			VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'admin')
		`, adminID, "fb-admin-"+adminID.String()[:8], adminID.String()+"@test.local")
		require.NoError(t, err)
		contract, err = h.contracts.Approve(context.Background(), adminID, contract.ID)
		require.NoError(t, err)
	}
	return contract, targetID
}

// markFundingPaid runs the canonical billing payment finalizer, which records
// the direct-payment allocation movement and activates the contract.
func (h *monitoringHarness) markFundingPaid(t *testing.T, contractID uuid.UUID) {
	t.Helper()
	var billingID uuid.UUID
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT id FROM billing_transactions
		WHERE target_id = $1 AND type = 'promotion_contract_funding'
	`, contractID).Scan(&billingID))

	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := h.billing.MarkPaid(context.Background(), tx, billingID)
		return err
	}))
}

func (h *monitoringHarness) issueTicket(
	t *testing.T,
	contractID, targetID, viewerID uuid.UUID,
) *deliveryentity.DeliveryTicket {
	t.Helper()
	ticket, err := h.deliver.IssueTicket(context.Background(), deliveryapp.IssueTicketInput{
		ContractID: contractID,
		TargetType: promoentity.TargetTypeForSale,
		TargetID:   targetID,
		ViewerID:   viewerID,
		Surface:    deliveryapp.SurfaceFeed,
		Placement:  deliveryapp.PlacementFeedSlot1,
	})
	require.NoError(t, err)
	return ticket
}

func (h *monitoringHarness) qualify(t *testing.T, ticketID, viewerID uuid.UUID) *deliveryentity.QualifiedImpression {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		UPDATE promotion_delivery_tickets
		SET issued_at = NOW() - INTERVAL '2 seconds'
		WHERE id = $1
	`, ticketID)
	require.NoError(t, err)

	qi, _, err := h.deliver.RecordQualifiedView(context.Background(), deliveryapp.RecordQualifiedViewInput{
		TicketID:           ticketID,
		ViewerID:           viewerID,
		EvidenceID:         uuid.New(),
		MinVisibleFraction: 0.8,
		ContinuousMS:       1200,
		SampleCount:        5,
	})
	require.NoError(t, err)
	return qi
}

func (h *monitoringHarness) allocationBalance(t *testing.T, allocationAccountID uuid.UUID) int64 {
	t.Helper()
	var balance int64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT balance FROM financial_accounts WHERE id = $1
	`, allocationAccountID).Scan(&balance))
	return balance
}

// ============================================================================
// Fixture: one contract with 1:N rows in every monitored relation
// ============================================================================

type finalizedFixture struct {
	seller       uuid.UUID
	viewer       uuid.UUID
	contract     *contractentity.Contract
	targetID     uuid.UUID
	zeroChargeQI uuid.UUID
	chargedQI    uuid.UUID
}

func buildFinalizedFixture(t *testing.T, h *monitoringHarness) finalizedFixture {
	t.Helper()
	h.seedConfig(t)

	ctx := context.Background()
	seller := h.newUser(t, "seller-monitoring")
	viewer := h.newUser(t, "viewer-monitoring")
	h.seedPromotionCredit(t, seller, 10_000)

	contract, targetID := h.createContract(t, seller, 30_000, 3)
	require.Equal(t, contractentity.StatusPrepared, contract.Status)
	require.Equal(t, int64(10_000), contract.CreditAppliedRupiah)
	require.Equal(t, int64(20_000), contract.AmountDueRupiah)

	// Direct payment → funding ledger movement + activation (canonical path).
	h.markFundingPaid(t, contract.ID)

	var status string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status::text FROM promotion_contracts WHERE id = $1`, contract.ID).Scan(&status))
	require.Equal(t, "active", status)
	require.Equal(t, int64(30_000), h.allocationBalance(t, contract.AllocationAccountID))

	// Issue ticket #1 and ticket #2 before qualifying #1, so the pacing
	// envelope (spentApprox vs elapsed) never throttles the second issuance.
	ticket1 := h.issueTicket(t, contract.ID, targetID, viewer)
	qi1 := h.qualify(t, ticket1.ID, viewer)

	ticket2 := h.issueTicket(t, contract.ID, targetID, viewer)
	// A third ticket stays issued and will be invalidated by finalization.
	ticket3 := h.issueTicket(t, contract.ID, targetID, viewer)
	qi2 := h.qualify(t, ticket2.ID, viewer)

	require.Equal(t, int64(1), qi1.SequenceN)
	require.Equal(t, int64(0), qi1.ChargeRupiah)
	require.Equal(t, int64(2), qi2.SequenceN)
	require.Equal(t, int64(1), qi2.ChargeRupiah)
	require.Equal(t, int64(30_000-1), h.allocationBalance(t, contract.AllocationAccountID))

	// Canonical delivery events are NOT Qualified Impressions.
	issued, err := h.measurement.RecordIncluded(ctx, []deliveryapp.DeliveryInclusion{{
		ContractID: contract.ID,
		TargetType: "for_sale",
		TargetID:   targetID,
		ViewerID:   viewer,
	}})
	require.NoError(t, err)
	exposureID, ok := issued[contract.ID]
	require.True(t, ok)
	acknowledged, err := h.measurement.AcknowledgeImpression(ctx, viewer, exposureID, contract.ID)
	require.NoError(t, err)
	require.True(t, acknowledged)

	// 1:N targets and geography rows.
	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO promotion_contract_targets (id, contract_id, target_type, target_id, position, added_at)
		VALUES
			($1, $5, 'for_sale', $2, 1, NOW()),
			($3, $5, 'for_sale', $4, 3, NOW())
	`, uuid.New(), uuid.New(), uuid.New(), uuid.New(), contract.ID)
	require.NoError(t, err)

	_, err = h.tdb.Pool().Exec(ctx, `
		INSERT INTO promotion_contract_geographies (contract_id, city_id, city_name, province_id, created_at)
		VALUES
			($1, '3171', 'Jakarta Pusat', '31', NOW()),
			($1, '3273', 'Bandung', '32', NOW())
	`, contract.ID)
	require.NoError(t, err)

	// Finalize through the canonical boundary: invalidates ticket3 and splits
	// the remaining allocation between PROMOTION_CREDIT and REFUND_PENDING.
	require.NoError(t, h.contracts.Finalize(ctx, contractapp.FinalizePromotionInput{
		SellerID:   seller,
		ContractID: contract.ID,
	}))

	require.Equal(t, int64(0), h.allocationBalance(t, contract.AllocationAccountID))

	// A terminal late-capture refund adds REFUND_PENDING without allocation and
	// must not be mixed into the finalization release split.
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return h.finance.RecordPromotionLateCaptureRefund(
			ctx, tx, uuid.New(), contract.ID, seller, 5_000,
		)
	}))

	// Control QVI day buckets deterministically (read-model period test only).
	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_qualified_impressions SET server_occurred_at = $2 WHERE id = $1
	`, qi1.ID, time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	_, err = h.tdb.Pool().Exec(ctx, `
		UPDATE promotion_qualified_impressions SET server_occurred_at = $2 WHERE id = $1
	`, qi2.ID, time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	require.NotEqual(t, uuid.Nil, ticket3.ID)

	return finalizedFixture{
		seller:       seller,
		viewer:       viewer,
		contract:     contract,
		targetID:     targetID,
		zeroChargeQI: qi1.ID,
		chargedQI:    qi2.ID,
	}
}

// ============================================================================
// Tests
// ============================================================================

func TestMonitoringRepository_ListDoesNotDoubleCount(t *testing.T) {
	h := newMonitoringHarness(t)
	fx := buildFinalizedFixture(t, h)

	result, err := h.repo.ListContracts(context.Background(), monitoringRepo.ListFilter{
		Page:     1,
		PageSize: 20,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), result.TotalCount, "one contract must remain one list row")
	require.Len(t, result.Contracts, 1)

	row := result.Contracts[0]
	require.Equal(t, fx.contract.ID, row.ContractID)
	require.Equal(t, fx.seller, row.SellerID)
	require.NotNil(t, row.SellerUsername)
	require.Contains(t, *row.SellerUsername, "seller-monitoring")

	require.Equal(t, "finalized", row.Status)
	require.Equal(t, int64(30_000), row.BudgetRupiah)
	require.Equal(t, int64(500), row.CPMRupiah)
	require.Equal(t, int64(3), row.DurationDays)
	require.Equal(t, int64(10_000), row.CreditAppliedRupiah)
	require.Equal(t, int64(20_000), row.AmountDueRupiah)
	require.NotNil(t, row.FundingStatus)
	require.Equal(t, "paid", *row.FundingStatus)

	// Funding sources are separated by ledger reference type.
	require.Equal(t, int64(20_000), row.DirectFundedRupiah)
	require.Equal(t, int64(10_000), row.CreditFundedRupiah)

	// Allocation is the holder account balance (0 after finalization), not
	// budget-derived.
	require.Equal(t, int64(0), row.AllocationBalanceRupiah)

	// QVI count includes the zero-charge QVI; charge is the sum of charges.
	require.Equal(t, int64(2), row.QVICount)
	require.Equal(t, int64(1), row.QVIChargeRupiah)

	// Release split: credit remainder vs direct-payment refund pending.
	require.Equal(t, int64(9_999), row.ReleasedToCreditRupiah)
	require.Equal(t, int64(20_000), row.ReleasedToRefundPendingRupiah)

	// Finalized contracts remain historically visible. This fixture was never
	// paused, so pause_reason is NULL and is not invented from terminal state.
	require.NotNil(t, row.FinalizedAt)
	require.Nil(t, row.PauseReason)
}

func TestMonitoringRepository_DetailProjectionsAndReconciliation(t *testing.T) {
	h := newMonitoringHarness(t)
	fx := buildFinalizedFixture(t, h)

	detail, err := h.repo.GetContract(context.Background(), fx.contract.ID)
	require.NoError(t, err)

	require.Equal(t, fx.contract.ID, detail.Contract.ContractID)
	require.Equal(t, int64(2), detail.Contract.QVICount)
	require.Equal(t, int64(1), detail.Contract.QVIChargeRupiah)

	// QVI charge agrees with the PROMOTION_ALLOCATION debit movement. The
	// zero-charge QVI has no ledger transaction, so the ledger sum is 1.
	require.Equal(t, int64(1), detail.QVIChargeLedgerRupiah)

	// QVI period uses server_occurred_at.
	require.Len(t, detail.QVIPeriod, 2)
	require.Equal(t, "2026-11-02", detail.QVIPeriod[0].Date)
	require.Equal(t, int64(1), detail.QVIPeriod[0].Count)
	require.Equal(t, int64(0), detail.QVIPeriod[0].ChargeRupiah)
	require.Equal(t, "2026-11-03", detail.QVIPeriod[1].Date)
	require.Equal(t, int64(1), detail.QVIPeriod[1].Count)
	require.Equal(t, int64(1), detail.QVIPeriod[1].ChargeRupiah)

	require.Len(t, detail.QVISurfaces, 1)
	require.Equal(t, "feed", detail.QVISurfaces[0].Surface)
	require.Equal(t, "feed_slot_1", detail.QVISurfaces[0].Placement)
	require.Equal(t, int64(2), detail.QVISurfaces[0].Count)
	require.Equal(t, int64(1), detail.QVISurfaces[0].ChargeRupiah)

	// Included/impression/click are separate from QVI.
	require.Equal(t, int64(1), detail.DeliveryEvents.Included)
	require.Equal(t, int64(1), detail.DeliveryEvents.Impression)
	require.Equal(t, int64(0), detail.DeliveryEvents.Click)

	// Tickets: two consumed + one invalidated by finalization.
	ticketCounts := map[string]int64{}
	for _, tc := range detail.Tickets {
		ticketCounts[tc.Status] = tc.Count
	}
	require.Equal(t, int64(2), ticketCounts["consumed"])
	require.Equal(t, int64(1), ticketCounts["invalidated"])
	require.Equal(t, int64(0), ticketCounts["issued"])

	// 1:N targets and geographies are complete and do not multiply anything.
	require.Len(t, detail.Targets, 3)
	require.Len(t, detail.Geographies, 2)

	require.NotNil(t, detail.Billing)
	require.Equal(t, "paid", detail.Billing.Status)
	require.Equal(t, int64(20_000), detail.Billing.GrossAmount)

	// Release split and the late-capture refund are separate sources of
	// REFUND_PENDING. The release split stays 20,000; the late capture is 5,000.
	require.Equal(t, int64(20_000), detail.Contract.ReleasedToRefundPendingRupiah)
	require.Equal(t, int64(5_000), detail.LateCaptureRefundRupiah)
}

func TestMonitoringRepository_FiltersPaginationAndStatusCounts(t *testing.T) {
	h := newMonitoringHarness(t)
	fx := buildFinalizedFixture(t, h)

	// Second contract: fully credit-funded and immediately active.
	sellerB := h.newUser(t, "seller-monitoring-b")
	h.seedPromotionCredit(t, sellerB, 30_000)
	contractB, _ := h.createContract(t, sellerB, 30_000, 3)
	require.Equal(t, contractentity.StatusActive, contractB.Status)

	// Deterministic created_at ordering: A (Jan 10) newer than B (Jan 5).
	_, err := h.tdb.Pool().Exec(context.Background(),
		`UPDATE promotion_contracts SET created_at = $2 WHERE id = $1`,
		fx.contract.ID, time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	_, err = h.tdb.Pool().Exec(context.Background(),
		`UPDATE promotion_contracts SET created_at = $2 WHERE id = $1`,
		contractB.ID, time.Date(2026, 1, 5, 8, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	// Status filter: only the active contract is returned, but the status
	// summary excludes the status filter and still reports both statuses.
	activeOnly, err := h.repo.ListContracts(context.Background(), monitoringRepo.ListFilter{
		Page:     1,
		PageSize: 20,
		Status:   "active",
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), activeOnly.TotalCount)
	require.Len(t, activeOnly.Contracts, 1)
	require.Equal(t, contractB.ID, activeOnly.Contracts[0].ContractID)

	statusCounts := map[string]int64{}
	for _, sc := range activeOnly.StatusCounts {
		statusCounts[sc.Status] = sc.Count
	}
	require.Equal(t, int64(1), statusCounts["active"])
	require.Equal(t, int64(1), statusCounts["finalized"])

	// Seller filter.
	bySeller, err := h.repo.ListContracts(context.Background(), monitoringRepo.ListFilter{
		Page:     1,
		PageSize: 20,
		SellerID: &fx.seller,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), bySeller.TotalCount)
	require.Equal(t, fx.contract.ID, bySeller.Contracts[0].ContractID)

	// Created range (inclusive date-only semantics are exercised in handler
	// tests; here the repository receives the exact bounds).
	from := time.Date(2026, 1, 4, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 6, 23, 59, 59, 999999999, time.UTC)
	byDate, err := h.repo.ListContracts(context.Background(), monitoringRepo.ListFilter{
		Page:        1,
		PageSize:    20,
		CreatedFrom: &from,
		CreatedTo:   &to,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), byDate.TotalCount)
	require.Equal(t, contractB.ID, byDate.Contracts[0].ContractID)

	// Pagination is stable by created_at DESC, id DESC.
	page1, err := h.repo.ListContracts(context.Background(), monitoringRepo.ListFilter{Page: 1, PageSize: 1})
	require.NoError(t, err)
	require.Equal(t, int64(2), page1.TotalCount)
	require.Len(t, page1.Contracts, 1)
	require.Equal(t, fx.contract.ID, page1.Contracts[0].ContractID)

	page2, err := h.repo.ListContracts(context.Background(), monitoringRepo.ListFilter{Page: 2, PageSize: 1})
	require.NoError(t, err)
	require.Len(t, page2.Contracts, 1)
	require.Equal(t, contractB.ID, page2.Contracts[0].ContractID)
}

// Admin monitoring exposes the same pause_reason on list and detail, and
// resume clears it without touching the allocation.
func TestMonitoringRepository_PauseReasonListDetailAndResume(t *testing.T) {
	h := newMonitoringHarness(t)
	h.seedConfig(t)

	ctx := context.Background()
	seller := h.newUser(t, "seller-pause-reason")
	h.seedPromotionCredit(t, seller, 30_000)
	contract, _ := h.createContract(t, seller, 30_000, 3)
	require.Equal(t, contractentity.StatusActive, contract.Status)
	require.Equal(t, int64(30_000), h.allocationBalance(t, contract.AllocationAccountID))

	require.NoError(t, h.contracts.Pause(ctx, contractapp.PauseInput{
		SellerID: seller, ContractID: contract.ID,
	}))

	list, err := h.repo.ListContracts(ctx, monitoringRepo.ListFilter{
		Page: 1, PageSize: 20, Status: "paused",
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), list.TotalCount)
	require.Len(t, list.Contracts, 1)
	row := list.Contracts[0]
	require.Equal(t, "paused", row.Status)
	require.NotNil(t, row.PauseReason)
	require.Equal(t, string(contractentity.PauseSellerRequested), *row.PauseReason)
	require.Nil(t, row.TerminalReason, "pause is not terminal")

	detail, err := h.repo.GetContract(ctx, contract.ID)
	require.NoError(t, err)
	require.NotNil(t, detail.Contract.PauseReason)
	require.Equal(t, string(contractentity.PauseSellerRequested), *detail.Contract.PauseReason)
	require.Equal(t, int64(30_000), h.allocationBalance(t, contract.AllocationAccountID),
		"pause must not move allocation")

	require.NoError(t, h.contracts.Resume(ctx, contractapp.ResumeInput{
		SellerID: seller, ContractID: contract.ID,
	}))

	listAfter, err := h.repo.ListContracts(ctx, monitoringRepo.ListFilter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, listAfter.Contracts, 1)
	require.Equal(t, "active", listAfter.Contracts[0].Status)
	require.Nil(t, listAfter.Contracts[0].PauseReason,
		"resume clears the active pause reason on the admin read model")
	detailAfter, err := h.repo.GetContract(ctx, contract.ID)
	require.NoError(t, err)
	require.Nil(t, detailAfter.Contract.PauseReason,
		"resume clears the active pause reason on the admin detail read model")
	require.Equal(t, int64(30_000), h.allocationBalance(t, contract.AllocationAccountID))
}

func TestMonitoringRepository_ReadOnlyNoSideEffects(t *testing.T) {
	h := newMonitoringHarness(t)
	fx := buildFinalizedFixture(t, h)

	ctx := context.Background()

	type snapshot struct {
		Status      string
		UpdatedAt   time.Time
		Allocation  int64
		QVICount    int64
		LedgerCount int64
	}
	take := func() snapshot {
		var s snapshot
		require.NoError(t, h.tdb.Pool().QueryRow(ctx, `
			SELECT status::text, updated_at FROM promotion_contracts WHERE id = $1
		`, fx.contract.ID).Scan(&s.Status, &s.UpdatedAt))
		require.NoError(t, h.tdb.Pool().QueryRow(ctx,
			`SELECT balance FROM financial_accounts WHERE id = $1`,
			fx.contract.AllocationAccountID).Scan(&s.Allocation))
		require.NoError(t, h.tdb.Pool().QueryRow(ctx,
			`SELECT COUNT(*) FROM promotion_qualified_impressions WHERE contract_id = $1`,
			fx.contract.ID).Scan(&s.QVICount))
		require.NoError(t, h.tdb.Pool().QueryRow(ctx,
			`SELECT COUNT(*) FROM ledger_transactions`).Scan(&s.LedgerCount))
		return s
	}

	before := take()

	_, err := h.repo.ListContracts(ctx, monitoringRepo.ListFilter{Page: 1, PageSize: 20})
	require.NoError(t, err)
	_, err = h.repo.GetContract(ctx, fx.contract.ID)
	require.NoError(t, err)

	after := take()
	require.Equal(t, before, after, "monitoring reads must not mutate contract, allocation, QVI, or ledger state")
}
