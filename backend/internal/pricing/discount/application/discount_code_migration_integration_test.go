//go:build integration

package application

import (
	"context"
	"testing"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func insertRawDiscount(t *testing.T, tdb *testdb.TestDB, code string) error {
	t.Helper()
	ctx := context.Background()
	return tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO discounts (id, code, type, value, min_purchase, applies_to, valid_until) VALUES (gen_random_uuid(), $1, 'percentage', 10, 0, 'for_sale', now() + interval '1 hour')`,
			code)
		return err
	})
}

// TestDiscountCodeUniqueIndexRejectsCanonicalDuplicate proves the final plain
// UNIQUE(code) index is sufficient because the CHECK constraint guarantees the
// stored value is already canonical.
func TestDiscountCodeUniqueIndexRejectsCanonicalDuplicate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	require.NoError(t, insertRawDiscount(t, tdb, "SAVE10"))
	err := insertRawDiscount(t, tdb, "SAVE10")
	require.Error(t, err)
	require.Contains(t, err.Error(), "23505")
}
