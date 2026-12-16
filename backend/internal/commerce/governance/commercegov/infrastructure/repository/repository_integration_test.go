//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The canonical repository test database harness (hishumi_test). It is the
// isolated test scope; the development database is never touched.
func insertRestrictionUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	_, err := tdb.Pool().Exec(ctx,
		`INSERT INTO users (id, firebase_uid, email) VALUES ($1, $2, $3)`,
		userID, uuid.NewString(), userID.String()+"@test.local",
	)
	require.NoError(t, err)
	return userID
}

func seedRestriction(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	repo commercegov.Repository,
	userID uuid.UUID,
) *commercegov.Restriction {
	t.Helper()

	var restriction *commercegov.Restriction
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, r, err := commercegov.RecordViolationAndRestrict(ctx, tx, repo, commercegov.RecordInput{
			UserID:        userID,
			ViolationType: commercegov.ViolationBuyerShippingTimeout,
			SourceType:    commercegov.SourceTypeAuction,
			SourceID:      uuid.New(),
			Reason:        "integration fixture for GetRestriction",
		})
		if err != nil {
			return err
		}
		restriction = r
		return nil
	}))
	require.NotNil(t, restriction)
	return restriction
}

func readRestriction(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	repo commercegov.Repository,
	userID uuid.UUID,
) *commercegov.Restriction {
	t.Helper()

	var got *commercegov.Restriction
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		var err error
		got, err = repo.GetRestriction(ctx, tx, userID)
		return err
	}))
	return got
}

func TestGetRestriction_Integration(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()

	ctx := context.Background()
	repo := NewRepository()

	t.Run("no row returns nil without error", func(t *testing.T) {
		got := readRestriction(t, ctx, tdb, repo, uuid.New())
		assert.Nil(t, got)
	})

	t.Run("active row maps every column", func(t *testing.T) {
		userID := insertRestrictionUser(t, ctx, tdb)
		created := seedRestriction(t, ctx, tdb, repo, userID)

		got := readRestriction(t, ctx, tdb, repo, userID)
		require.NotNil(t, got)
		assert.Equal(t, created.ID, got.ID)
		assert.Equal(t, userID, got.UserID)
		assert.Equal(t, created.ViolationCount, got.ViolationCount)
		assert.Equal(t, created.LastViolationID, got.LastViolationID)
		assert.WithinDuration(t, created.RestrictedUntil, got.RestrictedUntil, time.Second)
		assert.False(t, got.CreatedAt.IsZero())
		assert.False(t, got.UpdatedAt.IsZero())
		assert.True(t, got.IsActiveAt(time.Now()))
	})

	t.Run("expired historical row is returned as inactive", func(t *testing.T) {
		userID := insertRestrictionUser(t, ctx, tdb)
		seedRestriction(t, ctx, tdb, repo, userID)

		historical := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			_, err := tx.Exec(ctx,
				`UPDATE commerce_restrictions SET restricted_until = $2, updated_at = NOW() WHERE user_id = $1`,
				userID, historical,
			)
			return err
		}))

		got := readRestriction(t, ctx, tdb, repo, userID)
		require.NotNil(t, got)
		assert.False(t, got.IsActiveAt(time.Now()))
		assert.WithinDuration(t, historical, got.RestrictedUntil, time.Second)
	})

	t.Run("database error is propagated", func(t *testing.T) {
		userID := insertRestrictionUser(t, ctx, tdb)
		seedRestriction(t, ctx, tdb, repo, userID)

		tx, err := tdb.Pool().Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()

		canceled, cancel := context.WithCancel(ctx)
		cancel()

		got, err := repo.GetRestriction(canceled, tx, userID)
		require.Error(t, err)
		assert.Nil(t, got)
	})

	t.Run("read takes no row lock (FOR UPDATE NOWAIT succeeds)", func(t *testing.T) {
		userID := insertRestrictionUser(t, ctx, tdb)
		seedRestriction(t, ctx, tdb, repo, userID)

		tx, err := tdb.Pool().Begin(ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(ctx) }()

		got, err := repo.GetRestriction(ctx, tx, userID)
		require.NoError(t, err)
		require.NotNil(t, got)

		// A plain SELECT holds no row lock, so another connection can lock the
		// same row immediately. If GetRestriction used FOR UPDATE, NOWAIT
		// would fail with SQLSTATE 55P03.
		var one int
		require.NoError(t, tdb.Pool().QueryRow(ctx,
			`SELECT 1 FROM commerce_restrictions WHERE user_id = $1 FOR UPDATE NOWAIT`,
			userID,
		).Scan(&one))
		assert.Equal(t, 1, one)
	})
}
