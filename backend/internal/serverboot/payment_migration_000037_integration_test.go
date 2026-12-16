//go:build integration

package serverboot

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func TestPaymentMigration000037_DropsNetAmount(t *testing.T) {
	ctx := context.Background()
	testDB, cleanup := testdb.SetupDB(t)
	defer cleanup()

	var version int64
	err := testDB.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version)
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), version, "schema_migrations should record the canonical baseline")

	var hasNetAmount bool
	err = testDB.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM information_schema.columns
				WHERE table_schema = 'public'
				  AND table_name = 'payments'
				  AND column_name = 'net_amount'
			)
		`).Scan(&hasNetAmount)
	})
	require.NoError(t, err)
	require.False(t, hasNetAmount, "payments.net_amount must not remain on the live schema")
}
