//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

// The canonical KYC accumulation query treats completed_at as the completed
// marker. This DB-level test proves the schema now rejects the invalid state
// (status=completed with NULL completed_at) and accepts the valid one.
func TestCompletedAtInvariant_RealDB_CheckConstraint(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	buyerID := uuid.New()
	sellerID := uuid.New()
	orderID := uuid.New()

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email)
		VALUES ($1,$2,$3),($4,$5,$6)
	`,
		buyerID, "fb-"+buyerID.String(), buyerID.String()+"@completed-at.test",
		sellerID, "fb-"+sellerID.String(), sellerID.String()+"@completed-at.test",
	)
	require.NoError(t, err)

	// A pending order may legitimately have NULL completed_at.
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO orders (
			id, buyer_id, seller_id, source_type, source_id, quantity,
			unit_price, subtotal, shipping_total, commission_percent, commission_amount,
			status, payment_expires_at, seller_store_name_snapshot,
			sender_name, sender_phone, recipient_name, recipient_phone
		) VALUES (
			$1,$2,$3,'for_sale',$1,1,
			1000,1000,0,0,0,
			'pending_payment',NOW()+INTERVAL '1 hour','Completed At Invariant Store',
			'Invariant Sender','0800000000','Invariant Recipient','0811111111'
		)
	`, orderID, buyerID, sellerID)
	require.NoError(t, err)

	// The invalid completed state must be rejected by the CHECK constraint.
	_, err = tdb.Pool().Exec(ctx,
		`UPDATE orders SET status = 'completed' WHERE id = $1`, orderID,
	)
	require.Error(t, err)
	require.Contains(t, err.Error(), "orders_completed_requires_completed_at")

	// The valid completed state is accepted and persists the timestamp.
	_, err = tdb.Pool().Exec(ctx,
		`UPDATE orders SET status = 'completed', completed_at = NOW() WHERE id = $1`, orderID,
	)
	require.NoError(t, err)

	var completedAt *time.Time
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT completed_at FROM orders WHERE id = $1`, orderID,
	).Scan(&completedAt))
	require.NotNil(t, completedAt)
}
