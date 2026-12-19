package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/governance/commercegov"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

type gateRoleCheckerStub struct {
	authority bool
	err       error
	poolCalls int
	txCalls   int
	gotTx     db.Tx
}

func (s *gateRoleCheckerStub) IsAdmin(context.Context, uuid.UUID) (bool, error) { return false, nil }
func (s *gateRoleCheckerStub) IsSeller(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}
func (s *gateRoleCheckerStub) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	s.poolCalls++
	return s.authority, s.err
}
func (s *gateRoleCheckerStub) HasActiveSellerCapabilityTx(_ context.Context, tx db.Tx, _ uuid.UUID) (bool, error) {
	s.txCalls++
	s.gotTx = tx
	return s.authority, s.err
}

type gateRestrictionRepoStub struct {
	restricted bool
	calls      int
	gotTx      db.Tx
}

func (s *gateRestrictionRepoStub) InsertViolation(context.Context, db.Tx, *commercegov.Violation) error {
	return nil
}
func (s *gateRestrictionRepoStub) GetRestriction(context.Context, db.Tx, uuid.UUID) (*commercegov.Restriction, error) {
	return nil, nil
}
func (s *gateRestrictionRepoStub) GetRestrictionForUpdate(_ context.Context, tx db.Tx, userID uuid.UUID) (*commercegov.Restriction, error) {
	s.calls++
	s.gotTx = tx
	if s.restricted {
		return &commercegov.Restriction{
			ID:              uuid.New(),
			UserID:          userID,
			ViolationCount:  1,
			RestrictedUntil: time.Now().Add(24 * time.Hour),
			LastViolationID: uuid.New(),
		}, nil
	}
	return nil, nil
}
func (s *gateRestrictionRepoStub) UpsertRestriction(context.Context, db.Tx, *commercegov.Restriction) error {
	return nil
}

func TestSellerEligibilityGate_AllowsAuthoritativeUnrestrictedSellerInTx(t *testing.T) {
	checker := &gateRoleCheckerStub{authority: true}
	restrictions := &gateRestrictionRepoStub{}
	gate := NewRoleCheckerSellerEligibilityGate(checker, restrictions)
	tx := &guardTxStub{}

	require.NoError(t, gate.EnsureCanPromote(context.Background(), tx, uuid.New()))
	require.Equal(t, 1, checker.txCalls, "authority verdict must use the caller transaction")
	require.Equal(t, 0, checker.poolCalls)
	require.Same(t, tx, checker.gotTx)
	require.Equal(t, 1, restrictions.calls, "restriction axis must be evaluated")
	require.Same(t, tx, restrictions.gotTx)
}

func TestSellerEligibilityGate_DeniesExpiredAuthority(t *testing.T) {
	restrictions := &gateRestrictionRepoStub{}
	gate := NewRoleCheckerSellerEligibilityGate(&gateRoleCheckerStub{authority: false}, restrictions)

	err := gate.EnsureCanPromote(context.Background(), &guardTxStub{}, uuid.New())
	require.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	require.Equal(t, 0, restrictions.calls, "authority denial short-circuits before restriction")
}

func TestSellerEligibilityGate_DeniesRestrictedSellerWithValidAuthority(t *testing.T) {
	restrictions := &gateRestrictionRepoStub{restricted: true}
	gate := NewRoleCheckerSellerEligibilityGate(&gateRoleCheckerStub{authority: true}, restrictions)

	err := gate.EnsureCanPromote(context.Background(), &guardTxStub{}, uuid.New())
	require.ErrorIs(t, err, auth.ErrCommerceRestricted)
}

func TestSellerEligibilityGate_UnwiredRestrictionFailsClosed(t *testing.T) {
	gate := NewRoleCheckerSellerEligibilityGate(&gateRoleCheckerStub{authority: true})

	err := gate.EnsureCanPromote(context.Background(), &guardTxStub{}, uuid.New())
	require.Error(t, err)
	require.NotErrorIs(t, err, auth.ErrCommerceRestricted)
	require.NotErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	require.Contains(t, err.Error(), "commerce restriction authority not configured")
	require.True(t, errors.Is(err, commercegov.ErrRepositoryNotConfigured))
}

func TestSellerEligibilityGate_InfrastructureErrorFailsClosed(t *testing.T) {
	restrictions := &gateRestrictionRepoStub{}
	gate := NewRoleCheckerSellerEligibilityGate(&gateRoleCheckerStub{authority: true, err: errors.New("db unavailable")}, restrictions)

	err := gate.EnsureCanPromote(context.Background(), &guardTxStub{}, uuid.New())
	require.Error(t, err)
	require.NotErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	require.Contains(t, err.Error(), "promotion seller eligibility check failed")
}
