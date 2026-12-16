//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Admin seller IDENTITY authority contract.
//
// Business truth (ONE authority: seller_subscriptions): a user is a Seller iff
// a seller_subscriptions row exists — i.e. they successfully paid activation at
// least once. Saving store data (a seller_profiles row) before payment does NOT
// make a user a Seller. The admin detail surface must therefore never report a
// never-paid user as a Seller, and must read a deterministic status when a user
// owns more than one subscription row.

func seedSellerIdentityUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status)
		VALUES ($1, $2, $3, 'active')
		RETURNING id
	`, id, "fb-"+id.String(), id.String()+"@admin-identity.test").Scan(new(uuid.UUID)))
	return id
}

func seedSellerIdentityStoreData(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID, storeName string) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (id, user_id, store_name, tier, created_at, updated_at)
		VALUES ($1, $2, $3, 'basic', NOW(), NOW())
	`, uuid.New(), userID, storeName)
	require.NoError(t, err)
}

func seedSellerIdentitySubscription(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	userID uuid.UUID,
	status string,
	startedAt, expiresAt, createdAt time.Time,
) {
	t.Helper()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions (
			id, user_id, status, started_at, expires_at,
			duration_days, amount_paid, currency, payment_id, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, 365, 70000, 'IDR', $6, $7, $7)
	`, uuid.New(), userID, status, startedAt, expiresAt, uuid.New(), createdAt)
	require.NoError(t, err)
}

func TestAdminRepository_GetUserDetails_SellerIdentityFromSubscription(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	repo := &AdminRepositoryImpl{}
	now := time.Now().UTC()

	// Never-paid: store data saved, but no seller_subscriptions row.
	neverPaidID := seedSellerIdentityUser(t, ctx, tdb)
	seedSellerIdentityStoreData(t, ctx, tdb, neverPaidID, "Never Paid Store")

	// Active seller: store data + active, in-window subscription.
	activeID := seedSellerIdentityUser(t, ctx, tdb)
	seedSellerIdentityStoreData(t, ctx, tdb, activeID, "Active Store")
	seedSellerIdentitySubscription(t, ctx, tdb, activeID, "active", now.Add(-time.Hour), now.Add(365*24*time.Hour), now)

	// Expired seller: activated in the past, interval ended. Still a Seller
	// identity for display, but not market-authoritative.
	expiredID := seedSellerIdentityUser(t, ctx, tdb)
	seedSellerIdentityStoreData(t, ctx, tdb, expiredID, "Expired Store")
	seedSellerIdentitySubscription(t, ctx, tdb, expiredID, "expired", now.Add(-400*24*time.Hour), now.Add(-35*24*time.Hour), now)

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		neverPaid, err := repo.GetUserDetails(ctx, tx, neverPaidID)
		if err != nil {
			return err
		}
		active, err := repo.GetUserDetails(ctx, tx, activeID)
		if err != nil {
			return err
		}
		expired, err := repo.GetUserDetails(ctx, tx, expiredID)
		if err != nil {
			return err
		}

		// NEGATIVE: never-paid is not a Seller, even with a seller_profiles row.
		assert.False(t, neverPaid.IsSeller,
			"a user who saved store data but never paid activation must NOT be a Seller")

		// POSITIVE: activated users are Sellers regardless of interval status.
		assert.True(t, active.IsSeller, "an active seller must be reported as a Seller")
		assert.True(t, expired.IsSeller, "an expired seller keeps Seller identity")

		// Status is read from seller_subscriptions, not seller_profiles.
		require.NotNil(t, active.SubscriptionStatus)
		assert.Equal(t, "active", *active.SubscriptionStatus)
		require.NotNil(t, expired.SubscriptionStatus)
		assert.Equal(t, "expired", *expired.SubscriptionStatus)
		assert.Nil(t, neverPaid.SubscriptionStatus)

		return nil
	})
	require.NoError(t, err)
}

// A user MAY own several seller_subscriptions rows (renewals): the schema only
// forbids overlapping ACTIVE intervals, not multiple rows. GetUserDetails must
// therefore return exactly one deterministic result per user — the status of the
// MOST RECENT row (ORDER BY created_at DESC), mirroring
// SellerSubscriptionRepository.GetMostRecentByUserID — never an arbitrary row.
func TestAdminRepository_GetUserDetails_MultipleSubscriptionsDeterministic(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	repo := &AdminRepositoryImpl{}
	now := time.Now().UTC()

	userID := seedSellerIdentityUser(t, ctx, tdb)
	seedSellerIdentityStoreData(t, ctx, tdb, userID, "Multi Subscription Store")

	// Insert the OLD row first, then the NEW row. Without an explicit order a
	// naive JOIN would surface the first heap row (the old expired one); the
	// deterministic read must surface the most recent (active) one.
	seedSellerIdentitySubscription(t, ctx, tdb, userID, "expired",
		now.Add(-800*24*time.Hour), now.Add(-400*24*time.Hour), now.Add(-800*24*time.Hour))
	seedSellerIdentitySubscription(t, ctx, tdb, userID, "active",
		now.Add(-time.Hour), now.Add(365*24*time.Hour), now.Add(-time.Hour))

	var rowCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM seller_subscriptions WHERE user_id = $1`, userID,
	).Scan(&rowCount))
	require.Equal(t, 2, rowCount, "fixture must exercise a user with multiple subscription rows")

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		first, err := repo.GetUserDetails(ctx, tx, userID)
		if err != nil {
			return err
		}
		second, err := repo.GetUserDetails(ctx, tx, userID)
		if err != nil {
			return err
		}

		// Exactly one result row per user (a scalar read, not a multiplying JOIN).
		require.NotNil(t, first)
		assert.True(t, first.IsSeller, "a user with any subscription row is a Seller")

		// Deterministic: the MOST RECENT subscription row's status.
		require.NotNil(t, first.SubscriptionStatus)
		assert.Equal(t, "active", *first.SubscriptionStatus,
			"status must come from the most recent subscription row, not an arbitrary one")
		require.NotNil(t, second.SubscriptionStatus)
		assert.Equal(t, *first.SubscriptionStatus, *second.SubscriptionStatus,
			"repeated reads must be deterministic")

		return nil
	})
	require.NoError(t, err)
}
