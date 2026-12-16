//go:build integration

package auth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRoleCheckerDB_HasActiveSellerCapability_CanonicalMatrix pins the Owner
// decision at the enforcement layer: market authority holds if and only if
// the account is active AND a seller_profiles row exists AND an in-window
// active subscription interval exists. Every other hasMarketAuthority producer
// must report this exact verdict.
func TestRoleCheckerDB_HasActiveSellerCapability_CanonicalMatrix(t *testing.T) {
	tests := []struct {
		name          string
		accountStatus string
		withProfile   bool
		subscription  string // "active", "expired", "none", "out_of_window"
		want          bool
	}{
		{
			name:          "active account with profile and in-window subscription grants authority",
			accountStatus: "active",
			withProfile:   true,
			subscription:  "active",
			want:          true,
		},
		{
			name:          "subscription without a saved profile grants nothing",
			accountStatus: "active",
			withProfile:   false,
			subscription:  "active",
			want:          false,
		},
		{
			name:          "expired subscription grants nothing",
			accountStatus: "active",
			withProfile:   true,
			subscription:  "expired",
			want:          false,
		},
		{
			name:          "never subscribed grants nothing",
			accountStatus: "active",
			withProfile:   true,
			subscription:  "none",
			want:          false,
		},
		{
			name:          "suspended account grants nothing despite profile and subscription",
			accountStatus: "suspended",
			withProfile:   true,
			subscription:  "active",
			want:          false,
		},
		{
			name:          "banned account grants nothing despite profile and subscription",
			accountStatus: "banned",
			withProfile:   true,
			subscription:  "active",
			want:          false,
		},
		{
			name:          "active-status row outside its valid interval grants nothing",
			accountStatus: "active",
			withProfile:   true,
			subscription:  "out_of_window",
			want:          false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tdb, cleanup := testdb.SetupDB(t)
			defer cleanup()

			ctx := context.Background()
			checker := newRoleCheckerWithPool(tdb.Pool())

			userID := insertUser(t, ctx, tdb, tc.accountStatus, false)
			if tc.withProfile {
				insertSellerProfile(t, ctx, tdb, userID)
			}
			switch tc.subscription {
			case "active", "expired":
				insertSellerSubscription(t, ctx, tdb, userID, tc.subscription)
			case "out_of_window":
				insertOutOfWindowSubscription(t, ctx, tdb, userID)
			case "none":
				// no subscription row
			}

			got, err := checker.HasActiveSellerCapability(ctx, userID)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// insertOutOfWindowSubscription inserts an active-status row whose interval
// does not contain now (starts tomorrow). It must never confer authority.
func insertOutOfWindowSubscription(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID) {
	t.Helper()

	now := time.Now().UTC()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO seller_subscriptions (
			id, user_id, status, started_at, expires_at,
			duration_days, amount_paid, currency, payment_id,
			created_at, updated_at
		)
		VALUES ($1, $2, 'active', $3, $4, 365, 1000000, 'IDR', $5, NOW(), NOW())
	`, uuid.New(), userID, now.Add(24*time.Hour), now.Add(48*time.Hour), uuid.New())
	require.NoError(t, err)
}
