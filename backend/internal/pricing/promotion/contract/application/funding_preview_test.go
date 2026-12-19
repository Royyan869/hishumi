//go:build integration

package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	configapp "github.com/hishumi/backend/internal/platform/config/application"
	configrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/featureflag"
	"github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	"github.com/hishumi/backend/internal/pricing/promotion/contract/entity"
	deliveryRepoImpl "github.com/hishumi/backend/internal/pricing/promotion/delivery/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// previewHarness wires the minimal dependencies for PreviewFunding tests.
type previewHarness struct {
	tdb     *testdb.TestDB
	finance *financeapp.FinanceService
	svc     *application.PromotionContractService
	config  *configapp.ConfigService
}

func newPreviewHarness(t *testing.T) *previewHarness {
	t.Helper()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	ctx := context.Background()
	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	financeSvc := financeapp.NewFinanceService()
	cfgSvc := configapp.NewConfigService(configrepo.NewPlatformConfigRepository())
	svc := application.NewPromotionContractService(
		db.NewFromPool(tdb.Pool()),
		financeSvc,
		cfgSvc,
		featureflag.NewService(configrepo.NewPlatformConfigRepository()),
		allowAllGate{},
		deliveryRepoImpl.NewDeliveryRepository(db.NewFromPool(tdb.Pool())),
		geography.NewRepository(tdb.Pool()),
	)

	return &previewHarness{
		tdb:     tdb,
		finance: financeSvc,
		svc:     svc,
		config:  cfgSvc,
	}
}

func (h *previewHarness) seedConfig(t *testing.T, cpm, minDailyBudget int64) {
	t.Helper()
	ctx := context.Background()
	err := h.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, execErr := tx.Exec(ctx, `
			INSERT INTO platform_configs (key, value_numeric, updated_at)
			VALUES ('promotion_cpm', $1, EXTRACT(epoch FROM now())::bigint)
			ON CONFLICT (key) DO UPDATE SET value_numeric = EXCLUDED.value_numeric`, cpm)
		if execErr != nil {
			return execErr
		}
		_, execErr = tx.Exec(ctx, `
			INSERT INTO platform_configs (key, value_numeric, updated_at)
			VALUES ('promotion_min_daily_budget', $1, EXTRACT(epoch FROM now())::bigint)
			ON CONFLICT (key) DO UPDATE SET value_numeric = EXCLUDED.value_numeric`, minDailyBudget)
		return execErr
	})
	require.NoError(t, err)
}

func (h *previewHarness) fundSeller(t *testing.T, seller uuid.UUID, amount int64) {
	t.Helper()
	seedPromotionCredit(t, h.tdb, seller, amount)
}

func (h *previewHarness) balance(t *testing.T, seller uuid.UUID) int64 {
	t.Helper()
	var balance int64
	err := h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(balance, 0)
		FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2 AND holder_id IS NULL`,
		finance.AccountPromotionCredit, seller,
	).Scan(&balance)
	require.NoError(t, err)
	return balance
}

// ============================================================================
// TEST CASE 1: required < funding â†’ shortage 0, no payment required
// ============================================================================

func TestPreviewFunding_SufficientBalance(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New()
	h.fundSeller(t, seller, 50_000)

	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
	})
	require.NoError(t, err)
	require.NotNil(t, preview)

	// required_cost = 30_000, available = 50_000, shortage = 0
	require.Equal(t, int64(30_000), preview.RequiredCost)
	require.Equal(t, int64(50_000), preview.AvailableFunding)
	require.Equal(t, int64(30_000), preview.CreditApplied)
	require.Equal(t, int64(0), preview.Shortage)
	require.False(t, preview.PaymentRequired)

	// Verify balance unchanged (no mutation)
	require.Equal(t, int64(50_000), h.balance(t, seller))
}

// ============================================================================
// TEST CASE 2: required == funding â†’ shortage 0, no payment required
// ============================================================================

func TestPreviewFunding_ExactBalance(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New()
	h.fundSeller(t, seller, 30_000)

	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
	})
	require.NoError(t, err)
	require.NotNil(t, preview)

	// required_cost = 30_000, available = 30_000, shortage = 0
	require.Equal(t, int64(30_000), preview.RequiredCost)
	require.Equal(t, int64(30_000), preview.AvailableFunding)
	require.Equal(t, int64(30_000), preview.CreditApplied)
	require.Equal(t, int64(0), preview.Shortage)
	require.False(t, preview.PaymentRequired)

	// Verify balance unchanged
	require.Equal(t, int64(30_000), h.balance(t, seller))
}

// ============================================================================
// TEST CASE 3: required > funding â†’ exact shortage
// ============================================================================

func TestPreviewFunding_InsufficientBalance(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New()
	h.fundSeller(t, seller, 10_000)

	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 45_000,
		DurationDays: 3,
		Nationwide:   true,
	})
	require.NoError(t, err)
	require.NotNil(t, preview)

	// required_cost = 45_000, available = 10_000, shortage = 35_000
	require.Equal(t, int64(45_000), preview.RequiredCost)
	require.Equal(t, int64(10_000), preview.AvailableFunding)
	require.Equal(t, int64(10_000), preview.CreditApplied)
	require.Equal(t, int64(35_000), preview.Shortage)
	require.True(t, preview.PaymentRequired)

	// Verify balance unchanged (no mutation despite insufficient)
	require.Equal(t, int64(10_000), h.balance(t, seller))
}

// ============================================================================
// TEST CASE 4: insufficient funding does not mutate allocation
// ============================================================================

func TestPreviewFunding_NoAllocationMutation(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New()
	h.fundSeller(t, seller, 5_000)

	// Record allocation count before preview
	var allocBefore int
	err := h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2`,
		finance.AccountPromotionAllocation, seller,
	).Scan(&allocBefore)
	require.NoError(t, err)

	// Preview should NOT create any allocation account
	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 20_000,
		DurationDays: 2,
		Nationwide:   true,
	})
	require.NoError(t, err)
	require.True(t, preview.PaymentRequired)

	// Verify no allocation account was created
	var allocAfter int
	err = h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM financial_accounts
		WHERE account_type = $1 AND user_id = $2`,
		finance.AccountPromotionAllocation, seller,
	).Scan(&allocAfter)
	require.NoError(t, err)
	require.Equal(t, allocBefore, allocAfter, "preview must not create allocation accounts")

	// Verify no ledger transactions were created
	var txCount int
	err = h.tdb.Pool().QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ledger_transactions
		WHERE reference_type = 'promotion_allocation'`,
	).Scan(&txCount)
	require.NoError(t, err)
	require.Equal(t, 0, txCount, "preview must not create ledger transactions")

	// Verify balance unchanged
	require.Equal(t, int64(5_000), h.balance(t, seller))
}

// ============================================================================
// TEST CASE 5: zero balance â†’ full shortage
// ============================================================================

func TestPreviewFunding_ZeroBalance(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New() // No funding at all

	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 15_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.NoError(t, err)
	require.NotNil(t, preview)

	// required_cost = 15_000, available = 0, shortage = 15_000
	require.Equal(t, int64(15_000), preview.RequiredCost)
	require.Equal(t, int64(0), preview.AvailableFunding)
	require.Equal(t, int64(0), preview.CreditApplied)
	require.Equal(t, int64(15_000), preview.Shortage)
	require.True(t, preview.PaymentRequired)
}

// ============================================================================
// TEST CASE 6: budget below minimum â†’ error (same as Create)
// ============================================================================

func TestPreviewFunding_BudgetBelowMinimum(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New()
	h.fundSeller(t, seller, 50_000)

	// 5_000 < 10_000 x 1 = 10_000 minimum
	_, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 5_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.Error(t, err)

	var budgetErr *application.ErrPromotionBudgetBelowMinimum
	require.ErrorAs(t, err, &budgetErr)
}

// ============================================================================
// TEST CASE 7: invalid inputs â†’ same errors as Create
// ============================================================================

func TestPreviewFunding_InvalidInputs(t *testing.T) {
	h := newPreviewHarness(t)
	seller := uuid.New()

	// Zero seller
	_, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     uuid.Nil,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 10_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.Error(t, err)

	// Invalid kind
	_, err = h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.Kind("bogus"),
		BudgetRupiah: 10_000,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.ErrorIs(t, err, application.ErrPromotionKindInvalid)

	// Zero budget
	_, err = h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 0,
		DurationDays: 1,
		Nationwide:   true,
	})
	require.ErrorIs(t, err, application.ErrPromotionBudgetInvalid)

	// Zero duration
	_, err = h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 10_000,
		DurationDays: 0,
		Nationwide:   true,
	})
	require.ErrorIs(t, err, application.ErrPromotionDurationInvalid)
}

// ============================================================================
// NO BUSINESS DURATION MAXIMUM (owner decision)
//
// The former 30-day internal cap is removed. Both kinds are bounded only by
// the technical int64 representation guard. This is the pre-payment gate, so
// the long duration must be accepted BEFORE any financial mutation.
// ============================================================================

func TestPreviewFunding_NoBusinessDurationMaximum(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New()
	h.fundSeller(t, seller, 5_000_000)

	// Both kinds accept 30, 31 and much longer windows.
	for _, tc := range []struct {
		kind   entity.Kind
		target string
		days   int64
	}{
		{entity.KindInternal, "for_sale", 30},
		{entity.KindInternal, "for_sale", 31},
		{entity.KindInternal, "for_sale", 365},
	} {
		budget := int64(10_000) * tc.days
		input := application.CreatePromotionInput{
			SellerID:     seller,
			Kind:         tc.kind,
			BudgetRupiah: budget,
			DurationDays: tc.days,
			Nationwide:   true,
		}
		if tc.kind == entity.KindExternal {
			input.Creative = &entity.ExternalCreativeInput{
				ObjectName:     "Preview Object",
				Headline:       "Preview Headline",
				CTAType:        "LEARN_MORE",
				DestinationURL: "https://example.test/preview",
				Media:          []entity.ExternalCreativeMediaInput{{StorageKey: "images/commerce/preview.jpg"}},
			}
		} else {
			input.Targets = []application.PromotionTargetInput{{TargetType: tc.target, TargetID: uuid.New()}}
		}
		_, err := h.svc.PreviewFunding(context.Background(), input)
		require.NoError(t, err, "kind=%s days=%d must be accepted", tc.kind, tc.days)
	}

	// Zero and negative durations remain invalid for both kinds.
	for _, kind := range []entity.Kind{entity.KindInternal, entity.KindExternal} {
		input := application.CreatePromotionInput{
			SellerID:     seller,
			Kind:         kind,
			BudgetRupiah: 500_000,
			DurationDays: 0,
			Nationwide:   true,
		}
		if kind == entity.KindExternal {
			input.Creative = &entity.ExternalCreativeInput{
				ObjectName:     "Preview Object",
				Headline:       "Preview Headline",
				CTAType:        "LEARN_MORE",
				DestinationURL: "https://example.test/preview",
				Media:          []entity.ExternalCreativeMediaInput{{StorageKey: "images/commerce/preview.jpg"}},
			}
		} else {
			input.Targets = []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}}
		}
		_, err := h.svc.PreviewFunding(context.Background(), input)
		require.ErrorIs(t, err, application.ErrPromotionDurationInvalid, "duration must be validated for kind=%s", kind)
	}
}

// ============================================================================
// SCOPE 1: estimated impressions present pre-payment (canonical calculator)
// ============================================================================

func TestPreviewFunding_EstimatedImpressionsCanonical(t *testing.T) {
	h := newPreviewHarness(t)
	h.seedConfig(t, 7500, 10_000)

	seller := uuid.New()
	h.fundSeller(t, seller, 50_000)

	preview, err := h.svc.PreviewFunding(context.Background(), application.CreatePromotionInput{
		SellerID:     seller,
		Kind:         entity.KindInternal,
		Targets:      []application.PromotionTargetInput{{TargetType: "for_sale", TargetID: uuid.New()}},
		BudgetRupiah: 30_000,
		DurationDays: 3,
		Nationwide:   true,
	})
	require.NoError(t, err)

	// Must equal the single canonical calculator (no second formula).
	want, err := finance.PromotionEstimatedImpressions(30_000, 7500)
	require.NoError(t, err)
	require.Equal(t, want, preview.EstimatedImpressions)
}
