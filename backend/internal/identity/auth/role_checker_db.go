package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/audit"
	"github.com/hishumi/backend/internal/commerce/seller"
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

// sellerAuthorityTx gathers Commerce/Seller authority facts from the caller's
// transaction and delegates the decision to the ONE canonical predicate owned
// by Commerce/Seller (commerce/seller.SellerAuthorityVerdict).
//
// No SystemCallerID bypass exists: system identity is attribution, not seller
// authority. A caller must satisfy the same account/profile/subscription facts
// as any other seller.
//
// Account-state denials are business facts (verdict false); infrastructure
// failures propagate so callers fail closed rather than silently misclassify.
func (rc *RoleCheckerDB) sellerAuthorityTx(
	ctx context.Context,
	tx db.Tx,
	sellerID uuid.UUID,
	action seller.AuthorityAction,
) (bool, error) {
	accountActive := true
	if err := rc.accountStatusChecker.EnsureActiveTx(ctx, tx, sellerID); err != nil {
		if isAccountInactiveError(err) {
			accountActive = false
		} else {
			return false, fmt.Errorf("failed to check account status: %w", err)
		}
	}

	var hasSellerProfile bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM seller_profiles WHERE user_id = $1 LIMIT 1
		)
	`, sellerID).Scan(&hasSellerProfile); err != nil {
		return false, fmt.Errorf("failed to check seller profile: %w", err)
	}

	hasActiveSubscription := false
	if action == seller.ActionMarketEntry && hasSellerProfile {
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1
				FROM seller_subscriptions
				WHERE user_id = $1
				  AND status = 'active'
				  AND started_at <= NOW()
				  AND NOW() < expires_at
			)
		`, sellerID).Scan(&hasActiveSubscription); err != nil {
			return false, fmt.Errorf("failed to check subscription: %w", err)
		}
	}

	return seller.SellerAuthorityVerdict(
		action,
		accountActive,
		hasSellerProfile,
		hasActiveSubscription,
	), nil
}

func isAccountInactiveError(err error) bool {
	return errors.Is(err, ErrAccountSuspended) ||
		errors.Is(err, ErrAccountBanned) ||
		errors.Is(err, ErrAccountInactive) ||
		errors.Is(err, ErrAccountRemoved) ||
		errors.Is(err, ErrInvalidCaller)
}

// HasActiveSellerCapabilityTx is the in-transaction market-entry variant of
// HasActiveSellerCapability: the same canonical seller-authority verdict
// evaluated with the caller's tx so the verdict shares the mutation's snapshot.
func (rc *RoleCheckerDB) HasActiveSellerCapabilityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error) {
	return rc.sellerAuthorityTx(ctx, tx, sellerID, seller.ActionMarketEntry)
}

// HasSellerActiveAuctionAuthorityTx is the canonical continuation gate for an
// already-ACTIVE auction: account security + seller profile are required,
// while subscription expiry and Commerce Restriction are not inputs to this
// authority action. Used only by PlaceBid on an existing active auction.
func (rc *RoleCheckerDB) HasSellerActiveAuctionAuthorityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error) {
	return rc.sellerAuthorityTx(ctx, tx, sellerID, seller.ActionActiveAuctionContinuation)
}

// HasActiveSellerCapability checks if the user may enter the seller market.
// It evaluates the canonical Commerce/Seller verdict (account active + seller
// profile + in-window active subscription) inside a transaction using the
// same implementation as HasActiveSellerCapabilityTx.
func (rc *RoleCheckerDB) HasActiveSellerCapability(ctx context.Context, userID uuid.UUID) (bool, error) {
	var verdict bool
	err := rc.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		verdict, err = rc.sellerAuthorityTx(ctx, tx, userID, seller.ActionMarketEntry)
		return err
	})
	if err != nil {
		return false, err
	}
	return verdict, nil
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
