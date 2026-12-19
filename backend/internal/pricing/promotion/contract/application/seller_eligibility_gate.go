package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
)

// ============================================================================
// PRODUCTION SELLER ELIGIBILITY GATE (PHASE 4A COMPOSITION)
// ============================================================================
//
// SellerEligibilityGate is the governance authority PromotionContractService
// defers to at contract creation/resume/funding revalidation. This file provides
// the ONLY production implementation. It is a pure delegation adapter: it
// carries NO promotion business rules and duplicates NO seller logic.
//
// It composes TWO separate owner-domain axes without merging them:
//  1. Seller authority (DC-24) via auth.RoleChecker.HasActiveSellerCapability(Tx)
//     -> Commerce/Seller verdict: account active + seller profile + in-window
//     subscription interval.
//  2. Commerce restriction via commercegov.RequireNotRestricted in the caller's
//     transaction -> a restricted seller cannot start/resume new market
//     exposure, while existing obligations remain unaffected.
//
// The gate is invoked inside the contract transaction. The tx-aware authority
// method is used when available so the verdict shares the mutation transaction.
// ============================================================================

// RoleCheckerSellerEligibilityGate implements SellerEligibilityGate by
// delegating to the canonical auth.RoleChecker seller-capability authority and
// the canonical commerce restriction guard.
type RoleCheckerSellerEligibilityGate struct {
	roleChecker     auth.RoleChecker
	commerceGovRepo commercegov.Repository
}

type sellerAuthorityTxQuerier interface {
	HasActiveSellerCapabilityTx(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error)
}

// NewRoleCheckerSellerEligibilityGate wires the delegating gate.
// roleChecker must be the production RoleCheckerDB instance; restrictionRepo
// is the canonical commerce.gov restriction repository. A missing restriction
// repository fails closed at EnsureCanPromote.
func NewRoleCheckerSellerEligibilityGate(
	roleChecker auth.RoleChecker,
	restrictionRepo ...commercegov.Repository,
) *RoleCheckerSellerEligibilityGate {
	gate := &RoleCheckerSellerEligibilityGate{roleChecker: roleChecker}
	if len(restrictionRepo) > 0 {
		gate.commerceGovRepo = restrictionRepo[0]
	}
	return gate
}

// SetCommerceGovRepository wires the canonical commerce restriction authority.
func (g *RoleCheckerSellerEligibilityGate) SetCommerceGovRepository(repo commercegov.Repository) {
	g.commerceGovRepo = repo
}

var _ SellerEligibilityGate = (*RoleCheckerSellerEligibilityGate)(nil)

// EnsureCanPromote reports whether the seller may create/resume a promotion
// contract. Seller authority and Commerce restriction are evaluated separately
// through their owner-domain contracts; neither rule is re-implemented here.
func (g *RoleCheckerSellerEligibilityGate) EnsureCanPromote(ctx context.Context, tx db.Tx, sellerID uuid.UUID) error {
	if g == nil || g.roleChecker == nil {
		return fmt.Errorf("promotion seller eligibility gate is not wired")
	}
	ok, err := g.sellerAuthority(ctx, tx, sellerID)
	if err != nil {
		return fmt.Errorf("promotion seller eligibility check failed: %w", err)
	}
	if !ok {
		return auth.ErrMarketAuthorityRequired
	}
	if err := commercegov.RequireNotRestricted(ctx, tx, g.commerceGovRepo, sellerID); err != nil {
		return err
	}
	return nil
}

func (g *RoleCheckerSellerEligibilityGate) sellerAuthority(ctx context.Context, tx db.Tx, sellerID uuid.UUID) (bool, error) {
	if tx != nil {
		if txChecker, ok := g.roleChecker.(sellerAuthorityTxQuerier); ok {
			return txChecker.HasActiveSellerCapabilityTx(ctx, tx, sellerID)
		}
	}
	return g.roleChecker.HasActiveSellerCapability(ctx, sellerID)
}
