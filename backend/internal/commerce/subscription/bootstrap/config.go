// DOMAIN: SELLER SUBSCRIPTION CONFIG
//
// Canonical bootstrap for the singleton `seller_subscription_configs` row.
//
// WHY THIS EXISTS
//
// The row that carries the seller registration/renewal price was seeded ONLY by
// migration 000001. A migration ledger records a version as applied and never
// replays it, so once that row was gone the database could never regain it:
// `GET /seller/subscription/config` returned 404, `GET /seller/subscription/
// payment-methods` and `POST /seller/subscription/initiate` returned
// 503 NO_ACTIVE_CONFIG, and the whole seller payment path was dead — with no
// recovery short of editing the database by hand. That is the same
// unrecoverable-on-reset class as the payment method catalog.
//
// This file restores the canonical baseline. It is NOT a price authority: the
// authoritative value is whatever `seller_subscription_configs` holds, read
// through SellerSubscriptionRepository.GetActiveConfig, and administered through
// PUT /admin/seller-subscription-config. The constants here are only the
// Owner-approved initial configuration.
//
// ENSURE SEMANTICS (deliberately non-destructive)
//
//   INSERT ... WHERE NOT EXISTS (SELECT 1 FROM seller_subscription_configs)
//
// It acts only when the table is COMPLETELY empty, i.e. when there is no
// configuration at all. It never inserts a second row, never re-enables a row an
// operator disabled, and never overwrites a fee an operator changed. A table
// that holds any row — enabled or not — is left alone, because "disabled" is an
// operator decision and not missing data.
package bootstrap

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Owner-approved canonical configuration (2026-11-25).
//
// Rp 70.000 for 365 days, renewal reminder 7 days before expiry. This is the
// single approved business truth for seller registration and renewal; it is not
// duplicated in mobile, admin, or payment-initiation logic — all of those read
// the row through the backend.
const (
	CanonicalYearlyFeeRupiah     int64 = 70000
	CanonicalDurationDays        int   = 365
	CanonicalRenewalReminderDays int   = 7
)

// executor is the minimal database surface EnsureActiveConfig needs. Both
// *pgxpool.Pool (cmd/migrate) and *db.DB (cmd/core_server, tests) satisfy it.
type executor interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

// EnsureActiveConfig restores the canonical subscription configuration when —
// and only when — the table is completely empty.
//
// Returns true when a row was created. Idempotent: a second call on a populated
// table creates nothing.
func EnsureActiveConfig(ctx context.Context, ex executor) (bool, error) {
	var exists bool
	if err := ex.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM seller_subscription_configs)`,
	).Scan(&exists); err != nil {
		return false, fmt.Errorf("probe seller subscription config: %w", err)
	}
	if exists {
		// Any row — including a deliberately disabled one — is configuration an
		// operator owns. Never resurrect or duplicate it.
		return false, nil
	}

	tag, err := ex.Exec(ctx, `
		INSERT INTO seller_subscription_configs
		    (yearly_fee_rupiah, duration_days, renewal_reminder_days, enabled)
		SELECT $1, $2, $3, true
		WHERE NOT EXISTS (SELECT 1 FROM seller_subscription_configs)
	`, CanonicalYearlyFeeRupiah, CanonicalDurationDays, CanonicalRenewalReminderDays)
	if err != nil {
		return false, fmt.Errorf("ensure seller subscription config: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}
