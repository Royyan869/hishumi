//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	ledgerRepoImpl "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerepo "github.com/hishumi/backend/internal/finance/repository"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	configrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

type allowAllGate struct{}

func (allowAllGate) EnsureCanPromote(context.Context, db.Tx, uuid.UUID) error { return nil }

type contractHarness struct {
	tdb     *testdb.TestDB
	finance *financeapp.FinanceService
	svc     *application.PromotionContractService
	config  *configapp.ConfigService
	flags   featureflag.Evaluator
}

func newContractHarness(t *testing.T) *contractHarness {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgSvc := configapp.NewConfigService(configrepo.NewPlatformConfigRepository())
	flags := featureflag.NewService(configrepo.NewPlatformConfigRepository())
	svc := application.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		flags,
		allowAllGate{},
		deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool())),
		geography.NewRepository(tdb.Pool()),
	)
	return &contractHarness{tdb: tdb, finance: financeSvc, svc: svc, config: cfgSvc, flags: flags}
}

func (h *contractHarness) seedConfig(t *testing.T, cpm, minDaily int64) {
	t.Helper()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
		VALUES
			('promotion_cpm', $1, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_min_daily_budget', $2, NULL, NULL, EXTRACT(epoch FROM now())::bigint),
			('promotion_delivery_enabled', NULL, 'enabled', NULL, EXTRACT(epoch FROM now())::bigint)
		ON CONFLICT (key) DO UPDATE
			SET value_numeric = EXCLUDED.value_numeric,
			    value_text = EXCLUDED.value_text,
			    updated_at = EXTRACT(epoch FROM now())::bigint
	`, cpm, minDaily)
	require.NoError(t, err)
}

func (h *contractHarness) newSeller(t *testing.T, fundRupiah int64) uuid.UUID {
	t.Helper()
	seller := uuid.New()
	_, err := h.tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')
		ON CONFLICT (id) DO NOTHING
	`, seller, "fb-contract-"+seller.String()[:8], seller.String()+"@test.local")
	require.NoError(t, err)
	seedPromotionCredit(t, h.tdb, seller, fundRupiah)
	return seller
}

func (h *contractHarness) createWithTargets(
	t *testing.T,
	seller uuid.UUID,
	kind entity.Kind,
	budget, duration int64,
	targets []application.PromotionTargetInput,
) (*entity.Contract, error) {
	t.Helper()
	result, err := h.svc.Submit(context.Background(), application.CreatePromotionInput{
		SellerID:       seller,
		Kind:           kind,
		BudgetRupiah:   budget,
		DurationDays:   duration,
		Nationwide:     true,
		Targets:        targets,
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

// setFakeMediaValidator wires a deterministic media identity for External
// submission tests without S3.
func (h *contractHarness) setFakeMediaValidator() {
	h.svc.SetCreativeMediaValidator(func(
		_ context.Context, _ uuid.UUID, storageKey, mediaType string,
	) (*application.ValidatedCreativeMedia, error) {
		return &application.ValidatedCreativeMedia{
			MediaType:  mediaType,
			StorageKey: storageKey,
			URL:        "https://cdn.test/" + storageKey,
		}, nil
	})
}

// setFakeMediaValidator wires a deterministic server-owned media identity so
// integration tests can submit External campaigns without S3.
func (h *chainHarness) setFakeMediaValidator() {
	h.svc.SetCreativeMediaValidator(func(
		_ context.Context, _ uuid.UUID, storageKey, mediaType string,
	) (*application.ValidatedCreativeMedia, error) {
		return &application.ValidatedCreativeMedia{
			MediaType:  mediaType,
			StorageKey: storageKey,
			URL:        "https://cdn.test/" + storageKey,
		}, nil
	})
}

// submitApproved submits a campaign and runs the explicit Admin approval step.
// Integration tests that assert the post-approval lifecycle use this helper;
// it never bypasses the approval authority.
func (h *contractHarness) submitApproved(t *testing.T, input application.CreatePromotionInput) (*entity.Contract, error) {
	return h.createApprovedContract(t, input)
}

// createApprovedContract is the shared explicit approval helper for the
// contract harness variants.
func (h *contractHarness) createApprovedContract(t *testing.T, input application.CreatePromotionInput) (*entity.Contract, error) {
	t.Helper()
	if input.IdempotencyKey == "" {
		input.IdempotencyKey = uuid.New().String()
	}
	res, err := h.svc.Submit(context.Background(), input)
	if err != nil {
		return nil, err
	}
	if res.Contract.Status == entity.StatusPendingReview {
		admin := ensureTestAdmin(t, h.tdb)
		return h.svc.Approve(context.Background(), admin, res.Contract.ID)
	}
	return res.Contract, nil
}

// ensureTestAdmin inserts (or reuses) a synthetic Admin identity for approval
// integration tests. It carries no production authority; it only satisfies the
// FK/actor model.
func ensureTestAdmin(t *testing.T, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	admin := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'admin')
		ON CONFLICT (id) DO NOTHING
	`, admin, "fb-admin-"+admin.String()[:8], admin.String()+"@test.local")
	require.NoError(t, err)
	return admin
}

func (h *contractHarness) countContracts(t *testing.T, seller uuid.UUID, kind entity.Kind) int {
	t.Helper()
	var count int
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM promotion_contracts WHERE seller_id = $1 AND kind = $2
	`, seller, string(kind)).Scan(&count))
	return count
}

func (h *contractHarness) promotionCreditBalance(t *testing.T, seller uuid.UUID) int64 {
	t.Helper()
	var balance int64
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(balance, 0) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL
	`, finance.AccountPromotionCredit, seller).Scan(&balance))
	return balance
}

// seedPromotionCredit gives a seller a balanced PROMOTION_CREDIT opening
// balance for tests. It is test-only; production credit is produced ONLY by
// RecordPromotionAllocationRelease.
func seedPromotionCredit(t *testing.T, tdb *testdb.TestDB, seller uuid.UUID, amount int64) {
	t.Helper()
	if amount <= 0 {
		return
	}
	ledger := ledgerRepoImpl.NewLedgerRepository()
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		bankID, err := ledger.GetSystemAccountID(context.Background(), tx, finance.AccountBankSettlement)
		if err != nil {
			return err
		}
		creditID, err := ledger.GetOrCreateUserAccount(context.Background(), tx, finance.AccountPromotionCredit, seller)
		if err != nil {
			return err
		}
		entries := []ledgerepo.Entry{
			{AccountID: bankID, Amount: money.New(amount)},
			{AccountID: creditID, Amount: money.New(-amount)},
		}
		_, _, err = ledger.CreateTransaction(
			context.Background(), tx,
			"test_promotion_credit_"+uuid.New().String(),
			"test_promotion_credit", uuid.New(), nil, nil, entries,
		)
		return err
	}))
}
