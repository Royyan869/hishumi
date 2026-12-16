//go:build integration

package http

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/finance"
	financeapp "github.com/hishumi/backend/internal/finance/application"
	finrepo "github.com/hishumi/backend/internal/finance/infrastructure/repository"
	ledgerentryrepo "github.com/hishumi/backend/internal/finance/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestGetSummary_RevenueBreakdown_SignAndReconciliation is the real-DB proof
// for the revenue-breakdown sign fix.
//
// It writes canonical ledger entries into PLATFORM_REVENUE across three real
// reference_types (including a reversal that nets inside the commission
// bucket) through the production LedgerRepository, then runs the ACTUAL
// aggregation query the admin dashboard uses and asserts:
//
//  1. Every bucket is scored credit-normal (revenue increase is positive).
//  2. The three buckets reconcile exactly to the PLATFORM_REVENUE balance.
//
// With the pre-fix query (debit scored as +amount) assertions 1 and 2 both
// fail — the buckets came back negated and summed to -(total).
func TestGetSummary_RevenueBreakdown_SignAndReconciliation(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	// Canonical system accounts (PLATFORM_REVENUE, BANK_SETTLEMENT, ...).
	bootstrap := financeapp.NewSystemAccountBootstrapFromPgx(db.NewFromPool(tdb.Pool()))
	_, err := bootstrap.EnsureSystemAccounts(ctx)
	require.NoError(t, err)

	repo := finrepo.NewLedgerRepository()

	var prID, bsID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var e error
		if prID, e = repo.GetSystemAccountID(ctx, tx, finance.AccountPlatformRevenue); e != nil {
			return e
		}
		bsID, e = repo.GetSystemAccountID(ctx, tx, finance.AccountBankSettlement)
		return e
	}))

	// Post one PLATFORM_REVENUE transaction per reference_type. The aggregation
	// query only reads PLATFORM_REVENUE entries, so BANK_SETTLEMENT (which
	// carries the 9Q bootstrap float) is used as the balancing counterpart —
	// this keeps the test focused on the revenue sign without provisioning
	// per-user accounts.
	//
	// prAmount follows the raw ledger convention: negative = credit (revenue
	// increase), positive = debit (revenue decrease/reversal).
	post := func(refType string, prAmount int64) {
		t.Helper()
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, _, err := repo.CreateTransaction(ctx, tx,
				refType+"_"+uuid.NewString(), refType, uuid.New(), nil, nil,
				[]ledgerentryrepo.Entry{
					{AccountID: prID, Amount: money.New(prAmount)},
					{AccountID: bsID, Amount: money.New(-prAmount)},
				})
			return err
		}))
	}

	post("payment_fee_revenue", -8_000) // buyer payment fee: +8000 revenue
	post("order_release", -194_400)     // commission:        +194400 revenue
	post("refund_reversal", 4_400)      // commission reversal nets: -4400

	h := &AdminFinanceHandler{pool: tdb.Pool(), log: zap.NewNop()}

	byType, err := h.queryPlatformRevenueByReferenceType(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(8_000), byType["payment_fee_revenue"], "buyer fee must be a positive revenue bucket")
	require.Equal(t, int64(194_400), byType["order_release"], "order_release must be a positive revenue bucket")
	require.Equal(t, int64(-4_400), byType["refund_reversal"], "a reversal must be a negative contribution")

	balances, err := h.querySystemAccountBalances(ctx)
	require.NoError(t, err)

	resp := buildFinanceSummaryResponse(time.Now(), balances, nil, byType, reconciliationRow{}, alertCounts{})

	require.Equal(t, int64(8_000), resp.RevenueBreakdown.BuyerPaymentFeeRevenue)
	require.Equal(t, int64(190_000), resp.RevenueBreakdown.CommissionRevenue, "194400 - 4400 reversal")
	require.Equal(t, int64(0), resp.RevenueBreakdown.OtherRevenue)
	require.Equal(t, int64(198_000), resp.RevenueBreakdown.TotalPlatformRevenue)
	require.Equal(t, balances[finance.AccountPlatformRevenue], resp.RevenueBreakdown.TotalPlatformRevenue,
		"TOTAL must equal the stored PLATFORM_REVENUE balance")

	sum := resp.RevenueBreakdown.BuyerPaymentFeeRevenue +
		resp.RevenueBreakdown.CommissionRevenue +
		resp.RevenueBreakdown.OtherRevenue
	require.Equal(t, resp.RevenueBreakdown.TotalPlatformRevenue, sum,
		"the three buckets MUST reconcile to the TOTAL")
}
