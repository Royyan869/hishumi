package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/platform/capability"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/internal/platform/capability/invariant"
	"github.com/hishumi/backend/pkg/db"
)

// RoleCheckerDB implements RoleChecker interface using PostgreSQL database.
// This allows immediate role revocation without waiting for Firebase token refresh.
type RoleCheckerDB struct {
	db                   *db.DB
	adminAuditLogger     audit.AdminAuditLogger
	accountStatusChecker *AccountStatusCheckerDB
}

// NewRoleCheckerDB creates a new database-backed role checker.
func NewRoleCheckerDB(database *db.DB, adminAuditLogger audit.AdminAuditLogger) *RoleCheckerDB {
	return &RoleCheckerDB{
		db:                   database,
		adminAuditLogger:     adminAuditLogger,
		accountStatusChecker: NewAccountStatusCheckerDB(database),
	}
}

// IsAdmin checks if the user has admin role in the database.
//
// ADMIN MEMBERSHIP AUTHORITY — users.role is the ONLY source. There is no
// system/UUID bypass: internal job identity is an attribution concern, not an
// authorization identity, and must never make role="user" pass this check.
//
// This predicate must stay identical to Actor.IsAdmin() (capability/entity),
// which is used by /admin/me and the capability middleware.
func (rc *RoleCheckerDB) IsAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	var role string
	err := rc.db.Pool().QueryRow(ctx, "SELECT role FROM users WHERE id = $1", userID).Scan(&role)
	if err != nil {
		return false, fmt.Errorf("failed to query user role: %w", err)
	}

	return role == capabilityEntity.AdminRole, nil
}

// HasActiveSellerCapabilityTx is the in-transaction variant of
// HasActiveSellerCapability: identical three-gate predicate evaluated with
// the caller's tx so the verdict shares the mutation's snapshot. Use it for
// checks that must be atomic with a write (create/publish gates).
func (rc *RoleCheckerDB) HasActiveSellerCapabilityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error) {
	if IsSystemCaller(sellerID) {
		return true, nil
	}

	// GATE 1: ACCOUNT STATUS CHECK (tx-scoped truth)
	accountActive := true
	if err := rc.accountStatusChecker.EnsureActiveTx(ctx, tx, sellerID); err != nil {
		// Sellers who are suspended or banned CANNOT operate, regardless of subscription.
		accountActive = false
	}

	// GATE 2: SELLER PROFILE CHECK
	var hasSellerProfile bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM seller_profiles WHERE user_id = $1 LIMIT 1
		)
	`, sellerID).Scan(&hasSellerProfile)
	if err != nil {
		return false, fmt.Errorf("failed to check seller profile: %w", err)
	}

	if !hasSellerProfile {
		return capability.CanonicalMarketAuthorityVerdict(accountActive, false, false), nil
	}

	// GATE 3: SUBSCRIPTION TIME BOUNDS CHECK
	var subscriptionStatus string
	var startedAt, expiresAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT status, started_at, expires_at
		FROM seller_subscriptions
		WHERE user_id = $1
		  AND status = 'active'
		  AND started_at <= NOW()
		  AND NOW() < expires_at
		ORDER BY started_at DESC
		LIMIT 1
	`, sellerID).Scan(&subscriptionStatus, &startedAt, &expiresAt)
	hasActiveSubscription := err == nil
	if err != nil {
		if err.Error() == "no rows in result set" {
			return capability.CanonicalMarketAuthorityVerdict(accountActive, hasSellerProfile, false), nil
		}
		return false, fmt.Errorf("failed to check subscription: %w", err)
	}

	// ONE verdict: account active AND profile exists AND in-window subscription.
	return capability.CanonicalMarketAuthorityVerdict(accountActive, hasSellerProfile, hasActiveSubscription), nil
}

// HasSellerAccountAuthorityTx is the subscription-exempt seller-authority
// variant: account-active AND seller-profile-exists, evaluated with the
// caller's tx so check and mutation run in the same transaction and session.
// (Under the callers' PostgreSQL READ COMMITTED isolation each statement
// observes its own snapshot; these reads lock no authority rows.)
//
// Owner final decisions 1-3 (Option A): an ACTIVE auction keeps accepting bids
// after the seller's subscription expires AND after the seller becomes
// commerce-restricted — the winner still settles and restriction keeps biting
// at market-entry (Create, Relist, activation). The subscription window is
// therefore NOT part of this verdict. Account status (suspended/banned/
// removed) and profile existence still deny — expiry or restriction alone must
// never be confused with an account action.
//
// Transport failures return an error (fail closed); denials return false, nil.
func (rc *RoleCheckerDB) HasSellerAccountAuthorityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error) {
	if IsSystemCaller(sellerID) {
		return true, nil
	}

	// GATE 1: ACCOUNT STATUS CHECK (same-transaction observation). Suspended,
	// banned, removed, or otherwise inactive accounts cannot transact even
	// when a subscription row is still in-window — the bid-path exception
	// covers subscription expiry and commerce restriction only.
	accountActive := true
	if err := rc.accountStatusChecker.EnsureActiveTx(ctx, tx, sellerID); err != nil {
		if errors.Is(err, ErrAccountSuspended) || errors.Is(err, ErrAccountBanned) ||
			errors.Is(err, ErrAccountInactive) || errors.Is(err, ErrAccountRemoved) ||
			errors.Is(err, ErrInvalidCaller) {
			accountActive = false
		} else {
			return false, fmt.Errorf("failed to check account status: %w", err)
		}
	}

	// GATE 2: SELLER PROFILE CHECK (same-transaction observation).
	var hasSellerProfile bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM seller_profiles WHERE user_id = $1 LIMIT 1
		)
	`, sellerID).Scan(&hasSellerProfile)
	if err != nil {
		return false, fmt.Errorf("failed to check seller profile: %w", err)
	}

	// NOTE: no subscription gate — see doc comment above.
	return accountActive && hasSellerProfile, nil
}

// HasActiveSellerCapability checks if the user has active seller capability.
//
// Seller capability requires all of the canonical market-authority predicate
// (see capability.CanonicalMarketAuthorityVerdict):
// 1. Account must be operational
// 2. Seller profile must exist
// 3. Subscription interval must satisfy started_at <= now < expires_at
//
// This is the canonical check for market-facing seller operations. The gates
// below evaluate the SAME predicate every other hasMarketAuthority producer
// uses; only the data source differs (direct row reads here).
func (rc *RoleCheckerDB) HasActiveSellerCapability(ctx context.Context, userID uuid.UUID) (bool, error) {
	if IsSystemCaller(userID) {
		return true, nil
	}

	// ============================================================
	// GATE 1: ACCOUNT STATUS CHECK (DB-backed truth)
	// ============================================================
	// Sellers who are suspended or banned CANNOT operate, regardless of subscription.
	// This uses the backend-authoritative DB account status, not Firebase claims.
	accountActive := true
	if err := rc.accountStatusChecker.EnsureActive(ctx, userID); err != nil {
		// Account is suspended, banned, or inactive
		// Return false to indicate no capability - the error contains the reason
		accountActive = false
	}

	// ============================================================
	// GATE 2: SELLER PROFILE CHECK
	// ============================================================
	// Check if user has seller profile
	var hasSellerProfile bool
	err := rc.db.Pool().QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM seller_profiles WHERE user_id = $1 LIMIT 1
		)
	`, userID).Scan(&hasSellerProfile)
	if err != nil {
		return false, fmt.Errorf("failed to check seller profile: %w", err)
	}

	if !hasSellerProfile {
		// Short-circuit: without a profile the canonical verdict is false
		// regardless of subscription state. The final return below evaluates
		// the same predicate for clarity.
		return capability.CanonicalMarketAuthorityVerdict(accountActive, false, false), nil
	}

	// ============================================================
	// GATE 3: SUBSCRIPTION TIME BOUNDS CHECK
	// ============================================================
	var subscriptionStatus string
	var startedAt, expiresAt time.Time
	err = rc.db.Pool().QueryRow(ctx, `
		SELECT status, started_at, expires_at
		FROM seller_subscriptions
		WHERE user_id = $1
		  AND status = 'active'
		  AND started_at <= NOW()
		  AND NOW() < expires_at
		ORDER BY started_at DESC
		LIMIT 1
	`, userID).Scan(&subscriptionStatus, &startedAt, &expiresAt)
	hasActiveSubscription := err == nil
	if err != nil {
		if err.Error() == "no rows in result set" {
			return capability.CanonicalMarketAuthorityVerdict(accountActive, hasSellerProfile, false), nil
		}
		return false, fmt.Errorf("failed to check subscription: %w", err)
	}

	// ONE verdict: account active AND profile exists AND in-window subscription.
	return capability.CanonicalMarketAuthorityVerdict(accountActive, hasSellerProfile, hasActiveSubscription), nil
}

// hasTimeBoundedSellerCapability is the runtime fail-safe for seller authority.
// A subscription grants capability only while it is active and the current
// time is within the subscription interval.
func hasTimeBoundedSellerCapability(status string, startedAt, expiresAt, now time.Time) bool {
	if status != "active" {
		return false
	}
	if now.Before(startedAt) {
		return false
	}
	return now.Before(expiresAt)
}

// IsSeller checks if the user is a Seller.
//
// This is the canonical seller IDENTITY query: the user has successfully
// activated at least once, i.e. a seller_subscriptions row exists (active or
// expired). It deliberately does NOT read seller_profiles — owning a profile is
// store DATA, never identity, so saving store data before payment cannot make a
// user a Seller.
func (rc *RoleCheckerDB) IsSeller(ctx context.Context, userID uuid.UUID) (bool, error) {
	var isSeller bool
	err := rc.db.Pool().QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM seller_subscriptions
			WHERE user_id = $1
		)
	`, userID).Scan(&isSeller)
	if err != nil {
		return false, fmt.Errorf("failed to check seller identity: %w", err)
	}

	return isSeller, nil
}

// GetSellerSubscriptionStatus returns the user's most recent seller_subscriptions
// row status ('active' | 'expired' | 'none'). 'none' means no row exists —
// the seller has never successfully paid.
//
// This is a READ of existing canonical state used only for denial-message copy
// (market-authority 403). It is NOT an authorization check and must never
// grant or revoke market authority. Authorization remains HasActiveSellerCapability.
func (rc *RoleCheckerDB) GetSellerSubscriptionStatus(ctx context.Context, userID uuid.UUID) (string, error) {
	var status string
	err := rc.db.Pool().QueryRow(ctx, `
		SELECT status
		FROM seller_subscriptions
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`, userID).Scan(&status)
	if err != nil {
		if err.Error() == "no rows in result set" {
			return "none", nil
		}
		return "", fmt.Errorf("failed to check seller subscription status: %w", err)
	}
	return status, nil
}

// SetRole validation error sentinels.
//
// They identify the canonical role-mutation refusals without changing their
// existing human-readable error strings. Delivery layers use errors.Is to map
// these refusals to the stable HTTP error contract instead of re-validating
// role policy themselves.
var (
	// ErrInvalidRole is returned when SetRole receives a role outside the
	// canonical vocabulary {user, admin}.
	ErrInvalidRole = errors.New("invalid role")
	// ErrSelfEscalation is returned when a caller attempts to assign the
	// canonical admin role to themselves.
	ErrSelfEscalation = errors.New("self-escalation blocked")
)

// SetRole updates the user's role in the database.
// This is used by admin operations to promote/demote users.
// The callerID is logged for audit purposes.
// The role change and audit log are performed atomically in a single transaction.
//
// SLICE 5: Added no self-escalation guard - users cannot assign admin role to themselves.
func (rc *RoleCheckerDB) SetRole(ctx context.Context, callerID uuid.UUID, userID uuid.UUID, role string) error {
	validRoles := map[string]bool{
		"user":  true,
		"admin": true,
	}

	if !validRoles[role] {
		return fmt.Errorf("%w: %s", ErrInvalidRole, role)
	}

	// SLICE 5: No self-escalation guard in service layer
	// Users cannot assign the admin role to themselves
	// This is a safety boundary in case handler check is bypassed
	if callerID == userID {
		if role == capabilityEntity.AdminRole {
			return fmt.Errorf("%w: cannot assign elevated role to self", ErrSelfEscalation)
		}
	}

	return rc.db.WithTx(ctx, func(tx db.Tx) error {
		// Serialize role changes against the full-access admin invariant.
		// A demotion (admin -> user) removes that admin's full access, so the
		// invariant check must not race a concurrent demotion.
		if err := invariant.Lock(ctx, tx); err != nil {
			return err
		}

		// Get old role for audit log
		var oldRole string
		err := tx.QueryRow(ctx, "SELECT role FROM users WHERE id = $1", userID).Scan(&oldRole)
		if err != nil {
			return fmt.Errorf("failed to query current role: %w", err)
		}

		result, err := tx.Exec(ctx, "UPDATE users SET role = $1, updated_at = NOW() WHERE id = $2", role, userID)
		if err != nil {
			return fmt.Errorf("failed to update user role: %w", err)
		}

		rowsAffected := result.RowsAffected()
		if rowsAffected == 0 {
			return fmt.Errorf("user not found: %s", userID)
		}

		// Log admin action (ATOMIC - within transaction)
		// If audit logging fails, the entire transaction rolls back
		if err := rc.adminAuditLogger.LogTx(ctx, tx, callerID,
			audit.ActionRoleChanged,
			audit.TargetTypeUser,
			userID,
			map[string]interface{}{
				"old_role": oldRole,
				"new_role": role,
			},
		); err != nil {
			return fmt.Errorf("audit log failed: %w", err)
		}

		// INVARIANT: the system must always retain at least one full-access
		// admin. Evaluated against this transaction's own visible state, so a
		// failure rolls back the role change and the audit row together.
		if err := invariant.Verify(ctx, tx); err != nil {
			return err
		}

		return nil
	})
}

// GetRole retrieves the user's current role from the database.
func (rc *RoleCheckerDB) GetRole(ctx context.Context, userID uuid.UUID) (string, error) {
	var role string
	err := rc.db.Pool().QueryRow(ctx, "SELECT role FROM users WHERE id = $1", userID).Scan(&role)
	if err != nil {
		return "", fmt.Errorf("failed to query user role: %w", err)
	}

	return role, nil
}
