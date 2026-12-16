//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	escrowentity "github.com/hishumi/backend/internal/core/escrow/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// REAL POSTGRESQL PROOF: Resolution release vs ordinary Support tickets
// ============================================================================
//
// Owner decision:
//   - An ordinary active Support ticket does NOT block a final Resolution
//     release to the seller.
//   - Ordinary buyer completion and auto-release remain blocked.
//   - Every other completion guard (refund, order state, payment, escrow,
//     ledger, outbox) remains active.
// ============================================================================

func newResolutionSupportCompletionService(t *testing.T, tdb *testdb.TestDB) *OrderCompletionService {
	t.Helper()
	svc := newAutoReleaseCompletionServiceRealDB(t, tdb)
	// Allow the buyer-authorized ordinary completion regression test to reach
	// the Support guard without a full account-status fixture.
	svc.accountStatusChecker = &noopAccountChecker{}
	return svc
}

func seedCompletionSupportTicket(
	t *testing.T,
	tdb *testdb.TestDB,
	fx autoReleaseFixture,
	status string,
) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	roomID, ticketID := uuid.New(), uuid.New()

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO chat_rooms (
			id, room_type, participant_a, participant_b,
			linked_order_id, created_at, updated_at, last_message_at
		) VALUES (
			$1, 'support',
			LEAST($2::uuid, $3::uuid), GREATEST($2::uuid, $3::uuid),
			$4, NOW(), NOW(), NOW()
		)
	`, roomID, fx.buyerID, fx.sellerID, fx.orderID)
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO support_tickets (
			id, user_id, chat_room_id, category, priority, status, escalation,
			linked_order_id, created_at, updated_at
		) VALUES ($1, $2, $3, 'order_issue', 'medium', $4, 'none', $5, NOW(), NOW())
	`, ticketID, fx.buyerID, roomID, status, fx.orderID)
	require.NoError(t, err)
	return ticketID
}

func seedResolvedReleaseCase(t *testing.T, tdb *testdb.TestDB, fx autoReleaseFixture) uuid.UUID {
	t.Helper()
	caseID := uuid.New()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO resolution_cases (
			id, order_id, buyer_id, seller_id,
			status, settlement_status, reason_code, evidence_urls,
			requested_amount, opened_at, updated_at
		) VALUES (
			$1, $2, $3, $4,
			'resolved_release', 'none', 'other', ARRAY[]::text[],
			100000, NOW(), NOW()
		)
	`, caseID, fx.orderID, fx.buyerID, fx.sellerID)
	require.NoError(t, err)
	return caseID
}

func seedBlockingRefund(t *testing.T, tdb *testdb.TestDB, fx autoReleaseFixture) {
	t.Helper()
	_, err := tdb.Pool().Exec(context.Background(), `
		INSERT INTO refunds (
			id, order_id, buyer_id, seller_id, reason, status, requested_amount,
			refunded_product_amount, refunded_shipping_amount, final_refund_amount,
			gateway_status, gateway_attempts, opened_at, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, 'item_not_received', 'seller_approved', 100000,
			100000, 0, 100000,
			'pending', 0, NOW(), NOW(), NOW()
		)
	`, uuid.New(), fx.orderID, fx.buyerID, fx.sellerID)
	require.NoError(t, err)
}

func assertSupportTicketStatus(t *testing.T, tdb *testdb.TestDB, ticketID uuid.UUID, want string) {
	t.Helper()
	var got string
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT status FROM support_tickets WHERE id = $1`, ticketID).Scan(&got))
	assert.Equal(t, want, got, "Support ticket status must remain unchanged")
}

func assertReleaseSucceeded(
	t *testing.T,
	tdb *testdb.TestDB,
	fx autoReleaseFixture,
	ticketID uuid.UUID,
	wantTicketStatus string,
) {
	t.Helper()
	ctx := context.Background()

	var orderStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM orders WHERE id=$1`, fx.orderID).Scan(&orderStatus))
	assert.Equal(t, string(orderentity.StatusCompleted), orderStatus)

	var escrowStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM escrows WHERE id=$1`, fx.escrowID).Scan(&escrowStatus))
	assert.Equal(t, string(escrowentity.EscrowStatusReleased), escrowStatus)

	var ledgerCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"order_release_"+fx.orderID.String()).Scan(&ledgerCount))
	assert.Equal(t, 1, ledgerCount, "exactly one release ledger transaction")

	assert.Equal(t, 1, countCompletionOutboxEvents(t, tdb, fx.orderID, "order.completed"))
	assert.Equal(t, 1, countCompletionOutboxEvents(t, tdb, fx.orderID, "money.released"))
	assertSupportTicketStatus(t, tdb, ticketID, wantTicketStatus)
}

func assertNoReleaseSideEffectsForStatus(
	t *testing.T,
	tdb *testdb.TestDB,
	fx autoReleaseFixture,
	wantOrderStatus string,
	ticketID uuid.UUID,
	wantTicketStatus string,
) {
	t.Helper()
	ctx := context.Background()

	var orderStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM orders WHERE id=$1`, fx.orderID).Scan(&orderStatus))
	assert.Equal(t, wantOrderStatus, orderStatus)

	var escrowStatus string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT status FROM escrows WHERE id=$1`, fx.escrowID).Scan(&escrowStatus))
	assert.Equal(t, string(escrowentity.EscrowStatusHolding), escrowStatus)

	var ledgerCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_transactions WHERE idempotency_key = $1`,
		"order_release_"+fx.orderID.String()).Scan(&ledgerCount))
	assert.Zero(t, ledgerCount, "no release ledger transaction may be posted")

	assert.Zero(t, countCompletionOutboxEvents(t, tdb, fx.orderID, "order.completed"))
	assert.Zero(t, countCompletionOutboxEvents(t, tdb, fx.orderID, "money.released"))
	assertSupportTicketStatus(t, tdb, ticketID, wantTicketStatus)
}

func countCompletionOutboxEvents(t *testing.T, tdb *testdb.TestDB, orderID uuid.UUID, eventType string) int {
	t.Helper()
	var count int
	require.NoError(t, tdb.Pool().QueryRow(context.Background(),
		`SELECT COUNT(*) FROM outbox WHERE aggregate_id = $1 AND event_type = $2`,
		orderID, eventType).Scan(&count))
	return count
}

// A. Resolution release is not blocked by any ordinary active Support status.
func TestCompleteFromResolution_ActiveSupportTicket_Releases(t *testing.T) {
	for _, status := range []string{"open", "in_progress", "waiting_user"} {
		t.Run(status, func(t *testing.T) {
			tdb, cleanup := testdb.SetupDB(t)
			defer cleanup()
			ctx := context.Background()

			fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
			seedResolvedReleaseCase(t, tdb, fx)
			ticketID := seedCompletionSupportTicket(t, tdb, fx, status)
			svc := newResolutionSupportCompletionService(t, tdb)

			require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
				return svc.CompleteFromResolution(ctx, tx, fx.orderID, uuid.New())
			}))

			assertReleaseSucceeded(t, tdb, fx, ticketID, status)
		})
	}
}

// B. The Resolution release remains exactly-once under replay.
func TestCompleteFromResolution_ActiveSupportTicket_ExactlyOnce(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
	seedResolvedReleaseCase(t, tdb, fx)
	ticketID := seedCompletionSupportTicket(t, tdb, fx, "open")
	svc := newResolutionSupportCompletionService(t, tdb)

	for i := 0; i < 2; i++ {
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			return svc.CompleteFromResolution(ctx, tx, fx.orderID, uuid.New())
		}))
	}

	assertReleaseSucceeded(t, tdb, fx, ticketID, "open")
}

// C. The refund finality guard is NOT bypassed by the Resolution exception.
func TestCompleteFromResolution_RetainsRefundGuard(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
	seedResolvedReleaseCase(t, tdb, fx)
	ticketID := seedCompletionSupportTicket(t, tdb, fx, "open")
	seedBlockingRefund(t, tdb, fx)
	svc := newResolutionSupportCompletionService(t, tdb)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteFromResolution(ctx, tx, fx.orderID, uuid.New())
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refund still blocking release")

	assertNoReleaseSideEffectsForStatus(t, tdb, fx, string(orderentity.StatusShipped), ticketID, "open")
}

// C2. The payment settlement/capture guard is NOT bypassed.
func TestCompleteFromResolution_RetainsPaymentGuard(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
	seedResolvedReleaseCase(t, tdb, fx)
	ticketID := seedCompletionSupportTicket(t, tdb, fx, "open")

	_, err := tdb.Pool().Exec(ctx, `
		UPDATE payments SET status = 'pending'
		WHERE reference_type = 'order' AND reference_id = $1
	`, fx.orderID)
	require.NoError(t, err)

	svc := newResolutionSupportCompletionService(t, tdb)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteFromResolution(ctx, tx, fx.orderID, uuid.New())
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "payment not confirmed")

	assertNoReleaseSideEffectsForStatus(t, tdb, fx, string(orderentity.StatusShipped), ticketID, "open")
}

// D. The Order state validation is NOT bypassed by the Resolution exception.
func TestCompleteFromResolution_RetainsOrderStateValidation(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
	seedResolvedReleaseCase(t, tdb, fx)
	ticketID := seedCompletionSupportTicket(t, tdb, fx, "open")

	_, err := tdb.Pool().Exec(ctx, `UPDATE orders SET status = 'paid', updated_at = NOW() WHERE id = $1`, fx.orderID)
	require.NoError(t, err)

	svc := newResolutionSupportCompletionService(t, tdb)
	err = tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.CompleteFromResolution(ctx, tx, fx.orderID, uuid.New())
	})
	var invalid *orderentity.InvalidTransitionError
	require.ErrorAs(t, err, &invalid)

	assertNoReleaseSideEffectsForStatus(t, tdb, fx, string(orderentity.StatusPaid), ticketID, "open")
}

// E. Ordinary buyer completion and auto-release remain blocked.
func TestOrdinaryCompletion_ActiveSupportTicket_StillBlocked(t *testing.T) {
	t.Run("buyer_complete", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()
		ctx := context.Background()

		fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(time.Hour), false)
		ticketID := seedCompletionSupportTicket(t, tdb, fx, "in_progress")
		svc := newResolutionSupportCompletionService(t, tdb)

		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			return svc.Complete(ctx, tx, fx.buyerID, fx.orderID, "buyer-complete-support-block")
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "active support ticket exists")

		assertNoReleaseSideEffectsForStatus(t, tdb, fx, string(orderentity.StatusShipped), ticketID, "in_progress")
	})

	t.Run("auto_release", func(t *testing.T) {
		tdb, cleanup := testdb.SetupDB(t)
		defer cleanup()
		ctx := context.Background()

		fx := seedAutoReleaseFixture(t, tdb, time.Now().Add(-time.Minute), false)
		ticketID := seedCompletionSupportTicket(t, tdb, fx, "waiting_user")
		svc := newResolutionSupportCompletionService(t, tdb)

		err := tdb.WithTx(ctx, func(tx db.Tx) error {
			return svc.CompleteDueAutoRelease(ctx, tx, fx.orderID)
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "active support ticket exists")

		assertNoReleaseSideEffectsForStatus(t, tdb, fx, string(orderentity.StatusShipped), ticketID, "waiting_user")
	})
}
