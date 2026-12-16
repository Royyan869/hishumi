//go:build integration

package serverboot

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	billingentity "github.com/hishumi/backend/internal/finance/billing/entity"
	billingrepo "github.com/hishumi/backend/internal/finance/billing/infrastructure/repository"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func loadBillingPaymentRows(ctx context.Context, tdb *testdb.TestDB, billingID uuid.UUID) ([]paymentRowState, error) {
	var rows []paymentRowState
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		result, err := tx.Query(ctx, `
			SELECT id, status::text, payment_url, midtrans_order_id
			FROM payments
			WHERE reference_type = 'billing'
			  AND reference_id = $1
			ORDER BY created_at ASC
		`, billingID)
		if err != nil {
			return err
		}
		defer result.Close()

		for result.Next() {
			var row paymentRowState
			var paymentURL *string
			if err := result.Scan(&row.ID, &row.Status, &paymentURL, &row.MidtransOrderID); err != nil {
				return err
			}
			row.PaymentURL = paymentURL
			rows = append(rows, row)
		}
		return result.Err()
	})
	return rows, err
}

// seedPendingBilling inserts a pending promotion_contract_funding billing row
// for the harness buyer and returns its ID. It uses the canonical billing
// authority so no test-only architecture is introduced.
func seedPendingBilling(t *testing.T, h *paymentIntentHarness, amount int64) uuid.UUID {
	t.Helper()
	contractID := uuid.New()
	allocationID := uuid.New()
	require.NoError(t, h.tdb.WithTx(context.Background(), func(tx db.Tx) error {
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO financial_accounts (
				id, user_id, account_type, balance, currency, name, is_active,
				holder_type, holder_id, created_at, updated_at
			) VALUES ($1, $2, 'PROMOTION_ALLOCATION', 0, 'IDR', 'Promotion Allocation', true,
			          'promotion', $3, NOW(), NOW())
		`, allocationID, h.buyerID, contractID); err != nil {
			return err
		}
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO promotion_contracts (
				id, seller_id, kind, status, budget_rupiah, cpm_rupiah,
				duration_days, credit_applied_rupiah, amount_due_rupiah, funding_expires_at,
				planned_start, planned_finish, allocation_account_id,
				submitted_at, approved_at, reviewed_at, approval_source,
				created_at, updated_at
			) VALUES ($1, $2, 'internal', 'prepared', $3, 7500,
			          1, 0, $3, NOW() + INTERVAL '24 hours',
			          NULL, NULL, $4,
			          NOW(), NOW(), NOW(), 'legacy_implicit',
			          NOW(), NOW())
		`, contractID, h.buyerID, amount, allocationID); err != nil {
			return err
		}
		bt, err := billingentity.NewBillingTransaction(
			h.buyerID,
			contractID,
			billingentity.TypePromotionContractFunding,
			money.New(amount),
			0,
		)
		if err != nil {
			return err
		}
		return billingrepo.NewBillingRepository().CreateBillingTransaction(context.Background(), tx, bt)
	}))
	var billingID uuid.UUID
	require.NoError(t, h.tdb.Pool().QueryRow(context.Background(), `
		SELECT id FROM billing_transactions WHERE target_id = $1
	`, contractID).Scan(&billingID))
	return billingID
}

// TestInitiateBillingPayment_SameMethodReusesPending is F1 proof #1: a pending
// billing payment created for the SAME method is still reused idempotently, and
// its persisted method identity equals the requested method.
func TestInitiateBillingPayment_SameMethodReusesPending(t *testing.T) {
	gateway := &recordingSnapGateway{}
	h := newPaymentIntentHarness(t, gateway)
	ctx := context.Background()

	billingID := seedPendingBilling(t, h, 20_000)

	first, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.NoError(t, err)
	require.NotNil(t, first)

	second, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.NoError(t, err)

	require.Equal(t, first.PaymentID, second.PaymentID, "same method must reuse the pending payment")
	require.Equal(t, int32(1), gateway.calls, "reuse must not call Midtrans again")
	t.Logf("reuse: first_payment_id=%s second_payment_id=%s gateway_calls=%d",
		first.PaymentID, second.PaymentID, atomic.LoadInt32(&gateway.calls))

	var persisted *paymentrepo.Payment
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		persisted, err = h.paymentRepo.GetByID(ctx, tx, first.PaymentID)
		return err
	}))
	require.NotNil(t, persisted.PaymentMethodCode)
	require.Equal(t, "bank_transfer", *persisted.PaymentMethodCode)
}

// TestInitiateBillingPayment_MethodSwitchSupersedesPending is F1 proof #2: a
// DIFFERENT method must never silently reuse the stale pending payment. The
// superseded attempt is terminalized and a fresh payment carries the requested
// method identity and its own Snap session.
func TestInitiateBillingPayment_MethodSwitchSupersedesPending(t *testing.T) {
	var snapChannelCalls [][]string
	gateway := &recordingSnapGateway{inspect: func(req *midtrans.SnapRequest) error {
		snapChannelCalls = append(snapChannelCalls, append([]string(nil), req.EnabledPayments...))
		return nil
	}}
	h := newPaymentIntentHarness(t, gateway)
	ctx := context.Background()

	billingID := seedPendingBilling(t, h, 20_000)

	first, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.NoError(t, err)

	second, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "qris")
	require.NoError(t, err)

	require.NotEqual(t, first.PaymentID, second.PaymentID, "different method must not reuse the stale payment")

	var superseded, fresh *paymentrepo.Payment
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		superseded, err = h.paymentRepo.GetByID(ctx, tx, first.PaymentID)
		if err != nil {
			return err
		}
		fresh, err = h.paymentRepo.GetByID(ctx, tx, second.PaymentID)
		return err
	}))
	require.Equal(t, paymentrepo.PaymentStatusCancel, superseded.Status, "stale pending payment must be terminalized")
	require.Equal(t, paymentrepo.PaymentStatusPending, fresh.Status)
	require.NotNil(t, fresh.PaymentMethodCode)
	require.Equal(t, "qris", *fresh.PaymentMethodCode, "persisted method must equal the requested method")

	// F — the fresh payment's Snap session uses the requested method's Midtrans
	// channels (qris → other_qris), not the superseded method's channels.
	require.Contains(t, snapChannelCalls, []string{"other_qris"})
}

// TestFindPendingBillingPayment_ExcludesTerminalRows is F2 proof #3/#4: a
// terminal billing payment is never a reuse candidate, while a coexisting
// active pending payment is selected deterministically.
func TestFindPendingBillingPayment_ExcludesTerminalRows(t *testing.T) {
	h := newPaymentIntentHarness(t, &recordingSnapGateway{})
	ctx := context.Background()

	billingID := seedPendingBilling(t, h, 20_000)

	first, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.NoError(t, err)

	// Terminalize the first payment (deny/cancel/expire family).
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return h.paymentRepo.MarkAsFailed(ctx, tx, first.PaymentID, paymentrepo.PaymentStatusCancel)
	}))

	// No active pending payment exists → the lookup must return a clean miss
	// rather than the terminal row.
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		got, lookupErr := h.paymentRepo.FindPendingBillingPayment(ctx, tx, billingID)
		require.NoError(t, lookupErr)
		require.Nil(t, got, "terminal billing payment must never be a reuse candidate")
		return nil
	}))

	// Retrying after the failure creates a fresh pending payment, not a 500.
	second, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "qris")
	require.NoError(t, err)
	require.NotEqual(t, first.PaymentID, second.PaymentID)

	// With a terminal history row and one active pending row coexisting, the
	// active row is selected deterministically.
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		got, lookupErr := h.paymentRepo.FindPendingBillingPayment(ctx, tx, billingID)
		require.NoError(t, lookupErr)
		require.NotNil(t, got)
		require.Equal(t, second.PaymentID, got.ID, "the active pending row must win over terminal history")
		return nil
	}))
}

// TestInitiateBillingPayment_RetryAfterTransientGatewayFailure_RecoversSameIntent
// proves a gateway failure leaves ONE pending billing intent without a URL, and
// the retry re-drives that SAME midtrans_order_id until the URL is persisted.
func TestInitiateBillingPayment_RetryAfterTransientGatewayFailure_RecoversSameIntent(t *testing.T) {
	const recoveredURL = "https://midtrans.example/billing-recovered"
	gateway := &failThenSucceedSnapGateway{
		firstErr: &midtrans.APIError{
			Operation:  "create_snap",
			StatusCode: 503,
			Body:       `{"error_messages":["upstream unavailable"]}`,
		},
		url: recoveredURL,
	}
	h := newPaymentIntentHarness(t, gateway)
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	first, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.Error(t, err)
	require.Nil(t, first)

	rows, err := loadBillingPaymentRows(ctx, h.tdb, billingID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.Nil(t, rows[0].PaymentURL)
	intentID := rows[0].ID
	midtransOrderID := rows[0].MidtransOrderID
	t.Logf("before retry: payments=%d payment_id=%s midtrans_order_id=%s status=%s url=%v",
		len(rows), rows[0].ID, midtransOrderID, rows[0].Status, rows[0].PaymentURL)

	second, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.NoError(t, err)
	require.NotNil(t, second)
	require.Equal(t, intentID, second.PaymentID, "retry must reuse the SAME billing intent")
	require.Equal(t, recoveredURL, second.PaymentURL)
	require.Equal(t, int32(2), atomic.LoadInt32(&gateway.calls))

	rows, err = loadBillingPaymentRows(ctx, h.tdb, billingID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, intentID, rows[0].ID)
	require.Equal(t, midtransOrderID, rows[0].MidtransOrderID, "retry must reuse the SAME midtrans_order_id")
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.NotNil(t, rows[0].PaymentURL)
	require.Equal(t, recoveredURL, *rows[0].PaymentURL)
	t.Logf("after retry: payments=%d payment_id=%s midtrans_order_id=%s status=%s url=%s gateway_calls=%d",
		len(rows), rows[0].ID, rows[0].MidtransOrderID, rows[0].Status, *rows[0].PaymentURL,
		atomic.LoadInt32(&gateway.calls))
}

// TestInitiateBillingPayment_RetryWhenGatewaySaysExistingTransaction_FailsWithoutDuplicate
// proves the ambiguous gateway answer (a Snap transaction MAY already exist) is
// never returned as success when no URL was durably persisted, and never creates
// a second billing intent.
func TestInitiateBillingPayment_RetryWhenGatewaySaysExistingTransaction_FailsWithoutDuplicate(t *testing.T) {
	gateway := &transientThenDuplicateSnapGateway{}
	h := newPaymentIntentHarness(t, gateway)
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	first, err := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.Error(t, err)
	require.Nil(t, first)

	second, retryErr := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.Error(t, retryErr)
	require.Nil(t, second)
	require.Contains(t, retryErr.Error(), "already in progress")

	rows, err := loadBillingPaymentRows(ctx, h.tdb, billingID)
	require.NoError(t, err)
	require.Len(t, rows, 1, "no duplicate billing intent may be inserted")
	require.Equal(t, paymentrepo.PaymentStatusPending, rows[0].Status)
	require.Nil(t, rows[0].PaymentURL)
	require.Equal(t, int32(2), atomic.LoadInt32(&gateway.calls))
	t.Logf("ambiguous gateway: payments=%d payment_id=%s midtrans_order_id=%s status=%s url=%v gateway_calls=%d err=%v",
		len(rows), rows[0].ID, rows[0].MidtransOrderID, rows[0].Status, rows[0].PaymentURL,
		atomic.LoadInt32(&gateway.calls), retryErr)
}

// TestInitiateBillingPayment_URLCannotBeAttachedAfterPaymentLeavesPending proves
// a gateway success is NOT reported as success when the payment left pending
// while Snap was running: the conditional URL update refuses, the handler
// returns the error, and no URL is attached.
func TestInitiateBillingPayment_URLCannotBeAttachedAfterPaymentLeavesPending(t *testing.T) {
	const gatewayURL = "https://midtrans.example/billing-late-url"
	gateway := &callbackSnapGateway{url: gatewayURL}
	h := newPaymentIntentHarness(t, gateway)
	ctx := context.Background()
	billingID := seedPendingBilling(t, h, 20_000)

	gateway.onSnap = func() {
		require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx, `
				UPDATE payments
				SET status = $1, updated_at = NOW()
				WHERE reference_type = 'billing'
				  AND reference_id = $2
				  AND status = 'pending'
			`, paymentrepo.PaymentStatusCancel, billingID)
			return err
		}))
	}

	result, persistErr := h.initiation.InitiateBillingPayment(ctx, h.buyerID, billingID, "bank_transfer")
	require.Error(t, persistErr)
	require.Nil(t, result)
	require.ErrorIs(t, persistErr, paymentrepo.ErrPaymentNotPending)

	rows, err := loadBillingPaymentRows(ctx, h.tdb, billingID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, paymentrepo.PaymentStatusCancel, rows[0].Status)
	require.Nil(t, rows[0].PaymentURL, "a URL must never be attached after the payment left pending")
	t.Logf("status changed during Snap: payments=%d payment_id=%s midtrans_order_id=%s status=%s url=%v err=%v",
		len(rows), rows[0].ID, rows[0].MidtransOrderID, rows[0].Status, rows[0].PaymentURL, persistErr)
}
