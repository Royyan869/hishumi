//go:build integration

package testdb

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestTruncateAll_ResetsAppendOnlyLedgers proves the harness contract for
// immutable history tables:
//   - the append-only guard still rejects application DELETE (invariant
//     intact, never bypassed by the test harness), and
//   - TruncateAll resets those ledgers with a DDL-level TRUNCATE, not by
//     disabling triggers or issuing DELETE against immutable rows.
func TestTruncateAll_ResetsAppendOnlyLedgers(t *testing.T) {
	tdb, cleanup := SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	pool := tdb.Pool()

	userID := uuid.New()
	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
		VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
	`, userID, "fb-"+userID.String(), userID.String()+"@test.invalid")
	require.NoError(t, err)

	violationID := uuid.New()
	_, err = pool.Exec(ctx, `
		INSERT INTO commerce_violations (id, user_id, violation_type, source_type, source_id, reason)
		VALUES ($1, $2, 'buyer_bnr', 'auction', $3, 'cleanup contract proof')
	`, violationID, userID, uuid.New())
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO audit_events (event_type, entity_type, entity_id, actor_type, actor_id)
		VALUES ('cleanup.contract.proof', 'user', $1, 'system', $1)
	`, userID)
	require.NoError(t, err)

	// Negative proof: the append-only invariant is still enforced.
	_, err = pool.Exec(ctx, `DELETE FROM commerce_violations WHERE id = $1`, violationID)
	require.Error(t, err, "append-only guard must still reject application DELETE")
	require.Contains(t, err.Error(), "append-only history")

	require.NoError(t, tdb.TruncateAll(ctx))

	for _, table := range []string{"commerce_violations", "audit_events", "users"} {
		var count int
		require.NoError(t, pool.QueryRow(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count))
		require.Zero(t, count, "%s must be empty after TruncateAll", table)
	}
}
