//go:build integration

package query_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/require"
)

func TestPostgresReader_GetUsersLifecycleFacts_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()

	active := uuid.New()
	deleted := uuid.New()
	suspended := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, deleted_at, created_at, updated_at, role)
		VALUES
			($1, $4, $5, 'active', NULL, NOW(), NOW(), 'user'),
			($2, $6, $7, 'active', NOW(), NOW(), NOW(), 'user'),
			($3, $8, $9, 'suspended', NULL, NOW(), NOW(), 'user')
	`, active, deleted, suspended,
		"fb-"+active.String()[:8], active.String()+"@query.test",
		"fb-"+deleted.String()[:8], deleted.String()+"@query.test",
		"fb-"+suspended.String()[:8], suspended.String()+"@query.test",
	)
	require.NoError(t, err)

	reader := identityquery.NewPostgresReader(db.NewFromPool(tdb.Pool()))
	missing := uuid.New()

	facts, err := reader.GetUsersLifecycleFacts(ctx, nil, []uuid.UUID{active, deleted, suspended, missing})
	require.NoError(t, err)
	require.Len(t, facts, 3)
	require.Equal(t, identityquery.UserLifecycleFacts{AccountStatus: "active", IsDeleted: false}, facts[active])
	require.Equal(t, identityquery.UserLifecycleFacts{AccountStatus: "active", IsDeleted: true}, facts[deleted])
	require.Equal(t, identityquery.UserLifecycleFacts{AccountStatus: "suspended", IsDeleted: false}, facts[suspended])
	_, exists := facts[missing]
	require.False(t, exists, "missing user must be omitted from lifecycle facts map")

	// Caller transaction path returns the same projection.
	tx, err := tdb.Pool().Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx) //nolint:errcheck
	factsTx, err := reader.GetUsersLifecycleFacts(ctx, tx, []uuid.UUID{active, deleted})
	require.NoError(t, err)
	require.Equal(t, facts[active], factsTx[active])
	require.Equal(t, facts[deleted], factsTx[deleted])
}
