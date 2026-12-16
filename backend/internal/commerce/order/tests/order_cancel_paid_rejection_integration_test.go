//go:build integration

package tests

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// ORDER-A1 INVARIANT (DB-backed): a paid order cannot reach
// `status = cancelled` through the normal Cancel path.
// ============================================================================
//
// The seeded order is promoted to the paid state (escrow held in the canonical
// escrows table) — the exact state the buyer cancel endpoint must never be
// able to cancel without moving money. Cancel() must be rejected and leave the
// row untouched.
func TestCancelPaidOrder_RejectedWithoutRefund(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	sellerID, buyerID := uuid.New(), uuid.New()
	insertOrderTestUsers(t, ctx, tdb, sellerID, buyerID)
	orderID := seedFPS002PendingOrder(t, ctx, tdb, sellerID, buyerID)

	// Promote the pending order to paid with escrow held.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE orders
			SET status = 'paid',
			    ready_to_ship_by = NOW() + INTERVAL '3 days'
			WHERE id = $1
		`, orderID)
		return err
	}))

	svc := newTestOrderCompletionService(t)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.Cancel(ctx, tx, orderID, "order-a1-cancel-paid", buyerID, "")
	})
	require.Error(t, err, "cancelling a paid order must be rejected")

	// INVARIANT: still paid (escrow state lives only in the canonical escrows
	// table — the guard is order.Status based).
	assertFPS002Status(t, ctx, tdb, orderID, orderentity.StatusPaid)
}
