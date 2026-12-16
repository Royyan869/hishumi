//go:build integration

package capability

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

func insertMarketUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB, accountStatus string) uuid.UUID {
	t.Helper()

	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (
			id, firebase_uid, email, account_status, email_verified_at, deleted_at, created_at, updated_at, role
		)
		VALUES ($1, $2, $3, $4, NOW(), NULL, NOW(), NOW(), 'user')
	`, id, "fb-"+id.String(), id.String()+"@test.invalid", accountStatus)
	require.NoError(t, err)
	return id
}

func insertMarketProfile(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID) {
	t.Helper()

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (
			id, user_id, store_name, tier, created_at, updated_at
		)
		VALUES ($1, $2, $3, 'basic', NOW(), NOW())
	`, uuid.New(), userID, "Seller Store")
	require.NoError(t, err)
}

func insertMarketSubscription(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID, status string, startedAt, expiresAt time.Time) {
	t.Helper()

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions (
			id, user_id, status, started_at, expires_at,
			duration_days, amount_paid, currency, payment_id,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, 365, 1000000, 'IDR', $6, NOW(), NOW())
	`, uuid.New(), userID, status, startedAt, expiresAt, uuid.New())
	require.NoError(t, err)
}

// TestUserStateQuerierAdapter_SellerStatusConvergesWithEnforcement pins the
// Owner decision at the Actor-resolution layer: SellerStatus "active" must be
// reported if and only if the canonical predicate holds (account active AND
// profile exists AND in-window active subscription) — the same verdict
// RequireSellerMiddleware enforces. Lifecycle coarsening is unchanged:
// a subscription row without an in-window active interval reports "expired".
func TestUserStateQuerierAdapter_SellerStatusConvergesWithEnforcement(t *testing.T) {
	now := time.Now().UTC()

	tests := []struct {
		name          string
		accountStatus string
		withProfile   bool
		subStatus     string // "" means no row
		startedAt     time.Time
		expiresAt     time.Time
		wantStatus    string // "active", "expired", or "" (nil)
	}{
		{
			name:          "active account with profile and in-window subscription reports active",
			accountStatus: "active",
			withProfile:   true,
			subStatus:     "active",
			startedAt:     now.Add(-24 * time.Hour),
			expiresAt:     now.Add(24 * time.Hour),
			wantStatus:    "active",
		},
		{
			name:          "subscription without a saved profile does not report active",
			accountStatus: "active",
			withProfile:   false,
			subStatus:     "active",
			startedAt:     now.Add(-24 * time.Hour),
			expiresAt:     now.Add(24 * time.Hour),
			wantStatus:    "expired",
		},
		{
			name:          "expired subscription reports expired",
			accountStatus: "active",
			withProfile:   true,
			subStatus:     "expired",
			startedAt:     now.Add(-48 * time.Hour),
			expiresAt:     now.Add(-24 * time.Hour),
			wantStatus:    "expired",
		},
		{
			name:          "never subscribed reports nil",
			accountStatus: "active",
			withProfile:   true,
			subStatus:     "",
			wantStatus:    "",
		},
		{
			name:          "suspended account does not report active",
			accountStatus: "suspended",
			withProfile:   true,
			subStatus:     "active",
			startedAt:     now.Add(-24 * time.Hour),
			expiresAt:     now.Add(24 * time.Hour),
			wantStatus:    "expired",
		},
		{
			name:          "active-status row outside its valid interval does not report active",
			accountStatus: "active",
			withProfile:   true,
			subStatus:     "active",
			startedAt:     now.Add(24 * time.Hour),
			expiresAt:     now.Add(48 * time.Hour),
			wantStatus:    "expired",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tdb, cleanup := testdb.SetupDB(t)
			defer cleanup()

			ctx := context.Background()
			querier := NewUserStateQuerierAdapter(db.NewFromPool(tdb.Pool()))

			userID := insertMarketUser(t, ctx, tdb, tc.accountStatus)
			if tc.withProfile {
				insertMarketProfile(t, ctx, tdb, userID)
			}
			if tc.subStatus != "" {
				insertMarketSubscription(t, ctx, tdb, userID, tc.subStatus, tc.startedAt, tc.expiresAt)
			}

			_, _, _, _, sellerStatus, err := querier.GetUserState(ctx, userID)
			require.NoError(t, err)
			if tc.wantStatus == "" {
				assert.Nil(t, sellerStatus)
			} else {
				require.NotNil(t, sellerStatus)
				assert.Equal(t, tc.wantStatus, *sellerStatus)
			}
		})
	}
}
