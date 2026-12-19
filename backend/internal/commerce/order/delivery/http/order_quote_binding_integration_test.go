//go:build integration

package http

import (
	"context"
	"testing"

	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	checkoutApp "github.com/hishumi/backend/internal/commerce/order/checkout"
	paymentmethodentity "github.com/hishumi/backend/internal/commerce/paymentmethod/entity"
	paymentmethodrepo "github.com/hishumi/backend/internal/commerce/paymentmethod/infrastructure/repository"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func seedQuoteBindingMethod(t *testing.T, tdb *testdb.TestDB) {
	t.Helper()
	require.NoError(t, tdb.WithTx(context.Background(), func(tx db.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO payment_methods
				(method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps,
				 min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order,
				 rate_source, rate_source_note)
			VALUES
				('bank_transfer', 'Transfer Bank', true, 'flat', 4000, 0,
				 NULL, NULL, ARRAY['bca_va'], 10, 'public_baseline', 'test seed')
			ON CONFLICT (method_code) DO NOTHING
		`)
		return err
	}))
}

func loadQuoteBindingMethod(t *testing.T, ctx context.Context, tdb *testdb.TestDB, repo *paymentmethodrepo.PaymentMethodRepository) *paymentmethodentity.Method {
	t.Helper()
	var method *paymentmethodentity.Method
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		method, err = repo.GetByCode(ctx, tx, "bank_transfer")
		return err
	}))
	return method
}

// A pre-order quote is valid only for the exact fee configuration disclosed.
// If admin edits the method before POST /orders, the binder must reject the
// stale version instead of creating an order at a different price.
func TestApplySelectedPaymentMethod_RejectsFeeChangeAfterDisclosure(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seedQuoteBindingMethod(t, tdb)

	repo := paymentmethodrepo.NewPaymentMethodRepository()
	disclosed := loadQuoteBindingMethod(t, ctx, tdb, repo)
	quotedVersion := disclosed.ConfigVersion()

	// Admin edit AFTER disclosure.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE payment_methods
			SET flat_amount_rupiah = 9999, updated_at = NOW()
			WHERE method_code = 'bank_transfer'
		`)
		return err
	}))

	token := &pricingtokenentity.PricingToken{EscrowAmount: money.New(110_000)}
	snapshot := &orderApp.PricingSnapshot{}
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return checkoutApp.ResolvePaymentMethodForToken(ctx, tx, repo, "bank_transfer", quotedVersion, token, snapshot)
	})
	require.ErrorIs(t, err, checkoutApp.ErrPaymentMethodQuoteChanged)

	// The same order can proceed only after re-disclosing the new version.
	current := loadQuoteBindingMethod(t, ctx, tdb, repo)
	snapshot = &orderApp.PricingSnapshot{}
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return checkoutApp.ResolvePaymentMethodForToken(ctx, tx, repo, "bank_transfer", current.ConfigVersion(), token, snapshot)
	})
	require.NoError(t, err)
	require.Equal(t, int64(9_999), snapshot.ServiceFeeAmount.Int64())
	require.Equal(t, int64(119_999), snapshot.TotalPayableAmount.Int64())
}

func TestApplySelectedPaymentMethod_RequiresQuoteVersion(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seedQuoteBindingMethod(t, tdb)

	repo := paymentmethodrepo.NewPaymentMethodRepository()
	token := &pricingtokenentity.PricingToken{EscrowAmount: money.New(110_000)}
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return checkoutApp.ResolvePaymentMethodForToken(ctx, tx, repo, "bank_transfer", "", token, &orderApp.PricingSnapshot{})
	})
	require.ErrorIs(t, err, checkoutApp.ErrPaymentMethodQuoteVersionRequired)
}
