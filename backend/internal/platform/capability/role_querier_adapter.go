// Package capability provides integration with the auth package for actor resolution.
package capability

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	commercequery "github.com/hishumi/backend/internal/commerce/query"
	"github.com/hishumi/backend/internal/commerce/seller"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/pkg/db"
)

// UserStateQuerierAdapter implements the UserStateQuerier interface by
// consuming the owner-domain Identity and Commerce/Seller query contracts. This
// keeps Platform/Capability free of direct cross-domain table reads while
// evaluating seller authority through the ONE Commerce/Seller verdict.
type UserStateQuerierAdapter struct {
	db *db.DB
}

// NewUserStateQuerierAdapter creates a new UserStateQuerier that loads
// user state through the Identity and Commerce/Seller owner query contracts.
func NewUserStateQuerierAdapter(database *db.DB) *UserStateQuerierAdapter {
	return &UserStateQuerierAdapter{
		db: database,
	}
}

// GetUserState returns the user's role, account status, profile state, and
// time-bounded seller subscription state.
//
// All Identity facts come from identityquery.Reader; all Commerce/Seller facts
// come from commercequery.Reader. The seller-status coarsening is delegated to
// seller.SellerAuthorityVerdict so Actor resolution, middleware enforcement,
// and For Sale / Auction / Order / Promotion gates share one rule.
//
// Returns:
//   - role: user's role (user, admin)
//   - accountStatus: user's account status (active, suspended, banned)
//   - emailVerified: true if email is verified
//   - isIdentityComplete: true if user has established Layer B identity via username presence
//   - sellerStatus: nil if user has no seller subscription, otherwise the
//     coarsened status (active, expired). "active" is the canonical market
//     verdict: account active AND seller_profiles row exists AND an in-window
//     active subscription interval. "expired" is lifecycle-only (a
//     subscription row exists but no in-window active interval).
//   - error: any error encountered during query
func (a *UserStateQuerierAdapter) GetUserState(ctx context.Context, userID uuid.UUID) (role, accountStatus string, emailVerified, isIdentityComplete bool, sellerStatus *string, err error) {
	if a == nil || a.db == nil {
		return "", "", false, false, nil, fmt.Errorf("failed to query user state: database is not configured")
	}
	identityReader := identityquery.NewPostgresReader(a.db)
	commerceReader := commercequery.NewPostgresReader(a.db, identityReader)

	var identityFacts *identityquery.UserFacts
	var sellerFacts commercequery.SellerGovernanceFacts
	err = a.db.WithTx(ctx, func(tx db.Tx) error {
		var readErr error
		identityFacts, readErr = identityReader.GetUserFacts(ctx, tx, userID)
		if readErr != nil {
			return readErr
		}
		if identityFacts == nil {
			return fmt.Errorf("user not found")
		}
		governance, readErr := commerceReader.GetSellerGovernanceFacts(ctx, tx, []uuid.UUID{userID})
		if readErr != nil {
			return readErr
		}
		sellerFacts = governance[userID]
		return nil
	})
	if err != nil {
		return "", "", false, false, nil, fmt.Errorf("failed to query user state: %w", err)
	}

	role = identityFacts.Role
	accountStatus = identityFacts.AccountStatus
	emailVerified = identityFacts.EmailVerified
	isIdentityComplete = identityFacts.Username != nil && strings.TrimSpace(*identityFacts.Username) != ""

	// ONE market-authority verdict (canonical Commerce/Seller predicate):
	// account active AND not deleted AND seller profile exists AND in-window
	// active subscription. A subscription without a saved profile, or an
	// inactive/deleted account, MUST NOT yield market authority — identical to
	// RequireSellerMiddleware enforcement.
	accountActive := accountStatus == "active" && !identityFacts.IsDeleted
	if seller.SellerAuthorityVerdict(
		seller.ActionMarketEntry,
		accountActive,
		sellerFacts.HasSellerProfile,
		sellerFacts.HasActiveSubscription,
	) {
		active := "active"
		sellerStatus = &active
	}

	if sellerStatus == nil && sellerFacts.HasSubscription {
		expired := "expired"
		sellerStatus = &expired
	}

	return role, accountStatus, emailVerified, isIdentityComplete, sellerStatus, nil
}
