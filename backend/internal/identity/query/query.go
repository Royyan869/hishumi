// Package query is Identity & Access's read-only query contract consumed by
// other domains for identity/account facts. Owning all SQL over Identity tables
// (users, user_profiles, addresses) here keeps consumers free of direct
// cross-domain table access.
package query

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserFacts is the safe identity projection consumed across domain boundaries.
type UserFacts struct {
	UserID        uuid.UUID
	Email         string
	Username      *string
	Role          string
	AccountStatus string
	EmailVerified bool
	IsDeleted     bool
}

// UserLifecycleFacts is the minimal Identity-owned viewer lifecycle projection
// consumed by viewer-context hydration. It exposes only the coarsening inputs
// (account_status + deleted_at presence), never email/profile fields.
type UserLifecycleFacts struct {
	AccountStatus string
	IsDeleted     bool
}

// PrimaryAddressGeography is the canonical geography snapshot of a user's
// usable primary address (the Identity-owned address record).
type PrimaryAddressGeography struct {
	ProvinceID string
	CityID     string
	CityName   string
}

// Reader is the owner-domain Identity query contract. Methods accepting tx run
// on the caller's existing read transaction when provided (so a read snapshot
// is consistent) and otherwise use the owner pool.
type Reader interface {
	GetUserFacts(ctx context.Context, tx db.Tx, userID uuid.UUID) (*UserFacts, error)
	GetUsersFacts(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]UserFacts, error)
	GetUsersLifecycleFacts(ctx context.Context, tx db.Tx, userIDs []uuid.UUID) (map[uuid.UUID]UserLifecycleFacts, error)
	GetPrimaryCheckoutCity(ctx context.Context, tx db.Tx, userID uuid.UUID) (string, bool, error)
	GetPrimaryAddressGeography(ctx context.Context, tx db.Tx, userID uuid.UUID) (*PrimaryAddressGeography, error)
}

// PostgresReader is the Postgres-backed Identity query contract implementation.
type PostgresReader struct {
	pool *pgxpool.Pool
}

// NewPostgresReader constructs the Identity query reader from the db facade.
func NewPostgresReader(dbConn *db.DB) *PostgresReader {
	var pool *pgxpool.Pool
	if dbConn != nil {
		pool = dbConn.Pool()
	}
	return &PostgresReader{pool: pool}
}

var _ Reader = (*PostgresReader)(nil)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *PostgresReader) querier(tx db.Tx) querier {
	if tx != nil {
		return tx
	}
	if r == nil {
		return nil
	}
	return r.pool
}

// GetUserFacts returns the identity facts for one user, or nil when the user
// does not exist.
func (r *PostgresReader) GetUserFacts(ctx context.Context, tx db.Tx, userID uuid.UUID) (*UserFacts, error) {
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("identity query: database is not configured")
	}
	var facts UserFacts
	err := q.QueryRow(ctx, `
		SELECT u.id, u.email, up.username, u.role, COALESCE(u.account_status::text, ''), (u.email_verified_at IS NOT NULL), (u.deleted_at IS NOT NULL)
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE u.id = $1
	`, userID).Scan(
		&facts.UserID, &facts.Email, &facts.Username, &facts.Role, &facts.AccountStatus, &facts.EmailVerified, &facts.IsDeleted,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("identity query user facts: %w", err)
	}
	return &facts, nil
}

// GetUsersFacts batch-loads identity facts for the given user IDs.
func (r *PostgresReader) GetUsersFacts(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]UserFacts, error) {
	out := make(map[uuid.UUID]UserFacts, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	q := r.querier(nil)
	if q == nil {
		return nil, fmt.Errorf("identity query: database is not configured")
	}
	rows, err := q.Query(ctx, `
		SELECT u.id, u.email, up.username, u.role, COALESCE(u.account_status::text, ''), (u.email_verified_at IS NOT NULL), (u.deleted_at IS NOT NULL)
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE u.id = ANY($1)
	`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("identity query batch user facts: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var facts UserFacts
		if err := rows.Scan(
			&facts.UserID, &facts.Email, &facts.Username, &facts.Role, &facts.AccountStatus, &facts.EmailVerified, &facts.IsDeleted,
		); err != nil {
			return nil, fmt.Errorf("identity query scan user facts: %w", err)
		}
		out[facts.UserID] = facts
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("identity query iterate user facts: %w", err)
	}
	return out, nil
}

// GetUsersLifecycleFacts batch-loads the minimal viewer-lifecycle inputs
// (account_status and deleted_at presence) for the given user IDs. It runs on
// the caller transaction when provided and otherwise on the owner pool.
// Missing users are absent from the returned map.
func (r *PostgresReader) GetUsersLifecycleFacts(
	ctx context.Context,
	tx db.Tx,
	userIDs []uuid.UUID,
) (map[uuid.UUID]UserLifecycleFacts, error) {
	out := make(map[uuid.UUID]UserLifecycleFacts, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	if r == nil || (tx == nil && r.pool == nil) {
		return nil, fmt.Errorf("identity query: database is not configured")
	}
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("identity query: database is not configured")
	}
	rows, err := q.Query(ctx, `
		SELECT id, COALESCE(account_status::text, ''), (deleted_at IS NOT NULL)
		FROM users
		WHERE id = ANY($1)
	`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("identity query lifecycle facts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id    uuid.UUID
			facts UserLifecycleFacts
		)
		if err := rows.Scan(&id, &facts.AccountStatus, &facts.IsDeleted); err != nil {
			return nil, fmt.Errorf("identity query lifecycle facts scan: %w", err)
		}
		out[id] = facts
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("identity query lifecycle facts iterate: %w", err)
	}
	return out, nil
}

// GetPrimaryAddressGeography returns the primary usable address's canonical
// geography metadata. A missing primary address resolves to (nil, nil).
func (r *PostgresReader) GetPrimaryAddressGeography(ctx context.Context, tx db.Tx, userID uuid.UUID) (*PrimaryAddressGeography, error) {
	q := r.querier(tx)
	if q == nil {
		return nil, fmt.Errorf("identity query: database is not configured")
	}
	var geo PrimaryAddressGeography
	err := q.QueryRow(ctx, `
		SELECT province_id, city_id, city_name
		FROM addresses
		WHERE user_id = $1 AND is_primary = true AND is_available_for_checkout = true
		LIMIT 1
	`, userID).Scan(&geo.ProvinceID, &geo.CityID, &geo.CityName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("identity query primary address geography: %w", err)
	}
	if geo.CityID == "" {
		return nil, nil
	}
	return &geo, nil
}

// GetPrimaryCheckoutCity returns the user's usable primary address city ID for
// checkout-geography consumers (promotion delivery). A missing primary address
// resolves to (empty, false, nil).
func (r *PostgresReader) GetPrimaryCheckoutCity(ctx context.Context, tx db.Tx, userID uuid.UUID) (string, bool, error) {
	geo, err := r.GetPrimaryAddressGeography(ctx, tx, userID)
	if err != nil {
		return "", false, err
	}
	if geo == nil || geo.CityID == "" {
		return "", false, nil
	}
	return geo.CityID, true, nil
}
