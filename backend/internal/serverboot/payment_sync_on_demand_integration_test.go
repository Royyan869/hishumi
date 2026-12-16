//go:build integration

package serverboot

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
)

// ---------------------------------------------------------------------------
// PAYMENT_SYNC_ON_DEMAND — POST /payments/:id/sync pipeline proofs.
//
// The on-demand sync MUST run the same canonical discovery → inquiry →
// settle → domain-finalization pipeline as the scan loop, but WITHOUT the
// 10-minute inquiry-eligibility age: the payer explicitly asked for a status
// check. These tests pin:
//
//	SYNC-1  fresh pending subscription payment + gateway settlement →
//	        payment settled, canonical subscription processor invoked,
//	        (settled, mutated=true) — with created_at = NOW (no age backdate).
//	SYNC-2  gateway still pending → row stays pending, (pending, mutated=false).
//	SYNC-3  already-settled row → short-circuits WITHOUT a gateway call,
//	        (settled, mutated=false) — no duplicate financial effect.
//	SYNC-4  unknown payment id → worker.ErrPaymentNotFound (HTTP 404 mapping).
//	SYNC-5  settled subscription payment WITHOUT a subscription row (orphan
//	        from the pre-fix two-transaction split) → reconcile-on-read
//	        invokes the idempotent canonical processor, (settled, mutated=true).
//	SYNC-6  activation failure inside the atomic finalize → settlement rolls
//	        back (row stays pending, no orphan); a retry settles + activates
//	        cleanly; a replay never duplicates.
// ---------------------------------------------------------------------------

func TestPaymentSync_OnDemand_Sync1_SettlesFreshPendingSubscription(t *testing.T) {
	h := newDiscoveryTestHarness(t)
	fx := h.createSubscriptionDiscoveryFixture(t)

	gw := newIntegrationGateway()
	gw.setSuccess(fx.MidtransID, h.settlementPayload(fx))

	subProcessor := &recordingSubscriptionProcessor{tdb: h.tdb}
	w := h.newDiscoveryWorker(gw, h.finalizer, subProcessor)

	// NOTE: no makeDiscoveryEligible — created_at is NOW, which would fail the
	// scan-loop eligibility predicate. The on-demand path must not care.
	state, mutated, err := w.SyncPaymentByID(context.Background(), fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, midtrans.ProviderStateSettled, state)
	assert.True(t, mutated)

	payment, err := h.loadPaymentByID(context.Background(), fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, paymentrepo.PaymentStatusSettlement, payment.Status)
	assert.Equal(t, int32(1), subProcessor.callCount.Load(),
		"canonical subscription processor invoked exactly once by the on-demand sync")

	statusAtCall, _ := subProcessor.statusAtCall.Load().(string)
	assert.Equal(t, paymentrepo.PaymentStatusSettlement, statusAtCall,
		"payment MUST already be settled when the subscription processor is invoked")
}

func TestPaymentSync_OnDemand_Sync2_GatewayPendingStaysPending(t *testing.T) {
	h := newDiscoveryTestHarness(t)
	fx := h.createSubscriptionDiscoveryFixture(t)

	gw := newIntegrationGateway()
	gw.setSuccess(fx.MidtransID, &midtrans.NotificationPayload{
		OrderID:           fx.MidtransID,
		TransactionStatus: string(midtrans.StatusPending),
		TransactionID:     fx.TransactionID,
		GrossAmount:       "50000.00",
		PaymentType:       "bank_transfer",
	})

	subProcessor := &recordingSubscriptionProcessor{tdb: h.tdb}
	w := h.newDiscoveryWorker(gw, h.finalizer, subProcessor)

	state, mutated, err := w.SyncPaymentByID(context.Background(), fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, midtrans.ProviderStatePending, state)
	assert.False(t, mutated)
	assert.Equal(t, int32(0), subProcessor.callCount.Load(),
		"subscription processor must NOT run while the gateway has not confirmed the money")

	payment, err := h.loadPaymentByID(context.Background(), fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, paymentrepo.PaymentStatusPending, payment.Status)
}

func TestPaymentSync_OnDemand_Sync3_AlreadySettledShortCircuits(t *testing.T) {
	h := newDiscoveryTestHarness(t)
	ctx := context.Background()
	fx := h.createDiscoveryFixture(t)

	// Settle through the canonical scan path first.
	gw := newIntegrationGateway()
	gw.setSuccess(fx.MidtransID, h.settlementPayload(fx))
	h.makeDiscoveryEligible(t, fx.Payment.ID)
	w := h.newDiscoveryWorker(gw, h.finalizer, nil)
	w.ScanOnce()

	payment, err := h.loadPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err)
	require.Equal(t, paymentrepo.PaymentStatusSettlement, payment.Status)

	gwCalledBefore := gw.called

	// On-demand sync on the terminal row: no gateway call, no mutation.
	state, mutated, err := w.SyncPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, midtrans.ProviderStateSettled, state)
	assert.False(t, mutated)
	assert.Equal(t, gwCalledBefore, gw.called,
		"terminal payments must short-circuit without a gateway inquiry")
}

func TestPaymentSync_OnDemand_Sync4_UnknownPaymentReturnsNotFound(t *testing.T) {
	h := newDiscoveryTestHarness(t)

	gw := newIntegrationGateway()
	w := h.newDiscoveryWorker(gw, h.finalizer, nil)

	state, mutated, err := w.SyncPaymentByID(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, worker.ErrPaymentNotFound),
		"unknown payment must surface the canonical not-found sentinel for the 404 mapping")
	assert.Equal(t, midtrans.ProviderState(""), state)
	assert.False(t, mutated)
}

// SYNC-5 — RECONCILE-ON-READ: a settled subscription payment with no
// seller_subscriptions row is an orphan (the pre-fix two-transaction split
// committed settlement then failed activation). The on-demand sync must
// invoke the idempotent canonical processor instead of blind-short-circuiting,
// so the orphan self-heals the moment the payer checks status.
func TestPaymentSync_OnDemand_Sync5_SettledSubscriptionOrphanIsRepaired(t *testing.T) {
	h := newDiscoveryTestHarness(t)
	ctx := context.Background()
	fx := h.createSubscriptionDiscoveryFixture(t)

	// Simulate the pre-fix orphan: settle the payment directly WITHOUT any
	// subscription activation (as the old tx-A-commit / tx-B-fail path did).
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE payments
			SET status = 'settlement', paid_at = NOW(), transaction_id = $2
			WHERE id = $1`, fx.Payment.ID, fx.TransactionID)
		return err
	}))

	var subsBefore int64
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM seller_subscriptions WHERE payment_id = $1`,
			fx.Payment.ID).Scan(&subsBefore)
	}))
	require.Equal(t, int64(0), subsBefore, "fixture must start as an orphan")

	gw := newIntegrationGateway()
	subProcessor := &recordingSubscriptionProcessor{tdb: h.tdb}
	w := h.newDiscoveryWorker(gw, h.finalizer, subProcessor)

	state, mutated, err := w.SyncPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, midtrans.ProviderStateSettled, state)
	assert.True(t, mutated,
		"orphan repair must report mutated=true so the caller knows activation was attempted")
	assert.Equal(t, int32(1), subProcessor.callCount.Load(),
		"idempotent canonical processor invoked exactly once for the orphan repair")
	assert.Equal(t, int64(0), gw.getCallCount(),
		"orphan repair must NOT query the gateway — the payment row is already terminal")

	// A second sync on the same row must be a clean short-circuit: the
	// processor's idempotency guard (seller_subscriptions.payment_id) means
	// the reconcile-on-read either finds the row or safely no-ops.
	state, mutated, err = w.SyncPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, midtrans.ProviderStateSettled, state)
	assert.False(t, mutated,
		"second sync must not report a fresh mutation once repair ran")
}

// flakySubscriptionProcessor fails its FIRST ProcessSuccessfulPaymentTx call
// then delegates to the real recording processor. Used to prove that a failed
// activation rolls the settlement back (no orphan is created by the atomic
// path) and that a retry finalizes cleanly.
type flakySubscriptionProcessor struct {
	inner   *recordingSubscriptionProcessor
	failOne atomic.Bool
}

func (f *flakySubscriptionProcessor) ProcessSuccessfulPayment(
	ctx context.Context, paymentID uuid.UUID, userID uuid.UUID, providerEventID string,
) error {
	return f.inner.ProcessSuccessfulPayment(ctx, paymentID, userID, providerEventID)
}

func (f *flakySubscriptionProcessor) ProcessSuccessfulPaymentTx(
	ctx context.Context, tx db.Tx, paymentID uuid.UUID, userID uuid.UUID, providerEventID string,
) error {
	if f.failOne.CompareAndSwap(true, false) {
		return errors.New("injected activation failure (rollback proof)")
	}
	return f.inner.ProcessSuccessfulPaymentTx(ctx, tx, paymentID, userID, providerEventID)
}

// SYNC-6 — ATOMIC ROLLBACK + RETRY: a failed subscription activation must
// roll the settlement back inside the SAME transaction (the payment row stays
// pending — the atomic path can never create an orphan), and a subsequent
// sync must finalize the whole settle+activate cycle cleanly.
func TestPaymentSync_OnDemand_Sync6_ActivationFailureRollsBackSettlement(t *testing.T) {
	h := newDiscoveryTestHarness(t)
	ctx := context.Background()
	fx := h.createSubscriptionDiscoveryFixture(t)

	gw := newIntegrationGateway()
	gw.setSuccess(fx.MidtransID, h.settlementPayload(fx))

	processor := &flakySubscriptionProcessor{
		inner: &recordingSubscriptionProcessor{tdb: h.tdb},
	}
	processor.failOne.Store(true)
	w := h.newDiscoveryWorker(gw, h.finalizer, processor)

	// First sync: activation fails → the WHOLE finalization (settlement +
	// activation) must roll back. The payment row stays pending.
	_, _, err := w.SyncPaymentByID(ctx, fx.Payment.ID)
	require.Error(t, err, "activation failure must surface as a sync error")

	payment, err := h.loadPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, paymentrepo.PaymentStatusPending, payment.Status,
		"failed activation must roll the settlement back — the atomic path never leaves a settled orphan")

	var subsAfterFail int64
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM seller_subscriptions WHERE payment_id = $1`,
			fx.Payment.ID).Scan(&subsAfterFail)
	}))
	assert.Equal(t, int64(0), subsAfterFail,
		"no subscription row may exist after the rolled-back activation")

	// Retry: the same sync pipeline re-runs settle+activate atomically and
	// succeeds — the payment is not stuck.
	state, mutated, err := w.SyncPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err, "retry after rollback must succeed")
	assert.Equal(t, midtrans.ProviderStateSettled, state)
	assert.True(t, mutated)

	payment, err = h.loadPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, paymentrepo.PaymentStatusSettlement, payment.Status)

	var subsAfterRetry int64
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM seller_subscriptions WHERE payment_id = $1`,
			fx.Payment.ID).Scan(&subsAfterRetry)
	}))
	assert.Equal(t, int64(1), subsAfterRetry,
		"exactly one subscription row after the successful retry")

	// Replay: a third sync is a clean short-circuit — no double settlement,
	// no duplicate subscription, no fresh mutation.
	state, mutated, err = w.SyncPaymentByID(ctx, fx.Payment.ID)
	require.NoError(t, err)
	assert.Equal(t, midtrans.ProviderStateSettled, state)
	assert.False(t, mutated, "replay must not report a fresh mutation")

	var subsAfterReplay int64
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx,
			`SELECT COUNT(*) FROM seller_subscriptions WHERE payment_id = $1`,
			fx.Payment.ID).Scan(&subsAfterReplay)
	}))
	assert.Equal(t, int64(1), subsAfterReplay,
		"replay must never duplicate the subscription row")
}
