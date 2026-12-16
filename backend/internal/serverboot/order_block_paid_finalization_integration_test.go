//go:build integration

package serverboot

// TASK 4F-6: EXISTING PAID ORDER FINALIZATION UNDER BLOCK (real Postgres).
//
// Canonical business rule under proof: Block is bilateral, rejects NEW
// transactions, and never cancels obligations of transactions already formed
// and paid before Block became active. Payment finalization, settlement,
// escrow, and ledger of the old transaction must keep running normally.
//
// Scenario (single integration test, literal order):
//  1. Buyer + seller (payment settlement harness).
//  2. Canonical order + pending order payment via the existing payment-test
//     fixture (same fixture as the REC-3 webhook proofs; no alternative
//     payment implementation).
//  3. Gateway success simulated through PaymentWebhookService.HandleWebhook —
//     the exact entrypoint the production HTTP handler calls.
//  4. Paid baseline asserted BEFORE Block (order paid, payment settlement,
//     escrow holding, settlement + fee ledger rows).
//  5. Real bilateral Block activated via SocialService.Block (canonical
//     authority, exactly as production wires it).
//  6. Payment finalization re-run through the same canonical webhook path
//     while Block is active.
//  7. Finalization succeeds (canonical idempotent success, no denial).
//  8. Order / payment / escrow / ledger verified unchanged (no duplicates).
//  9. Block row proven active while the old order stays readable and paid —
//     the old order is not rejected and keeps its settlement obligation.
//
// SCOPE: test-only. No production code, migration, schema, or rule changes.
// Run: go test -tags integration -run TestOrderBlock_PaidOrderFinalizationUnderBlock ./internal/serverboot/

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	paymentrepo "github.com/hishumi/backend/internal/integration/payment/infrastructure/repository"
	outboxInfra "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	socialApp "github.com/hishumi/backend/internal/social/graph/application"
	socialRepo "github.com/hishumi/backend/internal/social/graph/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/midtrans"
)

func TestOrderBlock_PaidOrderFinalizationUnderBlock(t *testing.T) {
	ctx := context.Background()

	// 1. Buyer + seller via the canonical payment settlement harness.
	h := newPaymentSettlementHarness(t)

	// 2. Canonical order + pending payment via the existing fixture.
	fx := h.createSettlementFixture(t, 4000)
	orderSnap, err := loadOrderSnapshotByID(ctx, h.tdb, fx.OrderID)
	require.NoError(t, err)
	require.Greater(t, orderSnap.BuyerFundedBase, int64(0))

	// 3. Gateway success through the canonical backend path (production
	// webhook entrypoint, signature built by the test midtrans client).
	settlement := h.makeWebhookNotification(fx, string(midtrans.StatusSettlement))
	require.NoError(t, h.handleWebhook(ctx, settlement),
		"pre-block settlement webhook must finalize the order")

	// 4. Paid baseline BEFORE Block.
	requireOrderPaidBaseline(t, ctx, h, fx, orderSnap.BuyerFundedBase)

	// 5. Real bilateral Block between seller and buyer (canonical authority).
	socialSvc := socialApp.NewSocialService(
		h.db,
		socialRepo.NewSocialRepository(),
		outboxInfra.NewOutboxRepository(h.db),
	)
	require.NoError(t, socialSvc.Block(ctx, h.sellerID, h.buyerID),
		"canonical Block activation must succeed")

	var blockActive bool
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2)`,
		h.sellerID, h.buyerID).Scan(&blockActive))
	require.True(t, blockActive, "Block row must exist: the test runs under a genuinely active Block")

	// 6. Payment finalization through the canonical backend path UNDER Block.
	// Same settlement signal redelivered via HandleWebhook — the exact
	// production entrypoint. Must succeed; Block gates only NEW-transaction
	// initiation and must not appear here.
	require.NoError(t, h.handleWebhook(ctx, settlement),
		"canonical finalization under active Block must succeed (no Block denial)")

	// 7-8. Final state: order paid, payment settlement, escrow holding with
	// the canonical amount, exactly one settlement + one fee ledger row
	// (no duplicates), webhook event succeeded.
	requireOrderPaidBaseline(t, ctx, h, fx, orderSnap.BuyerFundedBase)

	eventStatus, found, err := loadWebhookEventStatusForKey(ctx, h.tdb, midtrans.NotificationIdentity(settlement))
	require.NoError(t, err)
	require.True(t, found, "settlement notification identity must remain recorded under Block")
	require.Equal(t, paymentrepo.PaymentWebhookEventStatusSucceeded, eventStatus)

	// 9. Old order is not rejected: still readable and still paid while the
	// Block row above stays active. Its settlement obligation stands.
	var repoOrderStatus string
	require.NoError(t, h.tdb.WithTx(ctx, func(tx db.Tx) error {
		o, err := h.orderRepo.GetByID(ctx, tx, fx.OrderID)
		if err != nil {
			return err
		}
		repoOrderStatus = string(o.Status)
		return nil
	}))
	require.Equal(t, string(orderentity.StatusPaid), repoOrderStatus,
		"old paid order must stay readable and paid under Block")
}

// requireOrderPaidBaseline asserts the full canonical money shape of a paid
// order: order status, payment status, holding escrow with the canonical
// buyer-funded amount, and exactly one settlement + one fee ledger row.
func requireOrderPaidBaseline(t *testing.T, ctx context.Context, h *paymentSettlementHarness, fx *paymentFixture, buyerFundedBase int64) {
	t.Helper()

	var orderStatus string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status FROM orders WHERE id = $1`, fx.OrderID).Scan(&orderStatus))
	require.Equal(t, string(orderentity.StatusPaid), orderStatus, "order must be paid")

	var paymentStatus string
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status FROM payments WHERE id = $1`, fx.Payment.ID).Scan(&paymentStatus))
	require.Equal(t, paymentrepo.PaymentStatusSettlement, paymentStatus, "payment must be settlement")

	var escrowStatus string
	var escrowAmount int64
	var escrowCount int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT status, amount FROM escrows WHERE order_id = $1`, fx.OrderID).Scan(&escrowStatus, &escrowAmount))
	require.Equal(t, "holding", escrowStatus, "settled escrow must be holding (release happens at completion, not payment)")
	require.Equal(t, buyerFundedBase, escrowAmount, "escrow must carry the canonical buyer-funded amount")
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM escrows WHERE order_id = $1`, fx.OrderID).Scan(&escrowCount))
	require.Equal(t, 1, escrowCount, "exactly one escrow row per order")

	var settlementCount int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"payment_settlement_"+fx.TransactionID).Scan(&settlementCount))
	require.Equal(t, 1, settlementCount, "exactly one canonical settlement funding ledger row")

	var feeCount int
	require.NoError(t, h.tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"payment_fee_revenue_"+fx.Payment.ID.String()).Scan(&feeCount))
	require.Equal(t, 1, feeCount, "exactly one canonical buyer-fee revenue ledger row")
}
