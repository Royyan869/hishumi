package application

// Market-authority TOCTOU closure tests (WS-02 R1).
//
// The market-authority verdict must be evaluated inside the same transaction
// as the mutation it gates — never on a separate connection whose snapshot
// predates the write. These tests prove, with a recording fake:
//  1. The checker receives the caller's transaction (no stale/external read).
//  2. Denial inside the transaction blocks the mutation.
//  3. A single evaluation is performed (Option A invariant preserved).
//  4. The pool-based check is never consulted on the gated paths.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	for_saleRepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// txRecordingChecker records which transaction each evaluation path receives.
// poolCalls must stay zero on gated paths: the verdict must come from tx.
type txRecordingChecker struct {
	allow     bool
	err       error
	poolCalls int
	txCalls   int
	gotTx     []db.Tx
}

func (c *txRecordingChecker) HasActiveSellerCapability(context.Context, uuid.UUID) (bool, error) {
	c.poolCalls++
	return c.allow, c.err
}

func (c *txRecordingChecker) HasActiveSellerCapabilityTx(_ context.Context, tx db.Tx, _ uuid.UUID) (bool, error) {
	c.txCalls++
	c.gotTx = append(c.gotTx, tx)
	return c.allow, c.err
}

// stubRepo records Publish calls; GetForUpdate returns a private listing.
// It embeds the repository interface so unexercised methods need no stubs.
type stubRepo struct {
	for_saleRepo.ForSaleRepository
	sellerID  uuid.UUID
	published []*entity.ForSale
}

func (r *stubRepo) GetForUpdate(_ context.Context, _ db.Tx, id uuid.UUID) (*entity.ForSale, error) {
	buyer := uuid.New()
	return &entity.ForSale{ID: id, SellerID: r.sellerID, Status: entity.ForSaleStatusActive, Visibility: entity.ForSaleVisibilityPrivate, RecipientBuyerID: &buyer}, nil
}

func (r *stubRepo) Publish(_ context.Context, _ db.Tx, f *entity.ForSale) error {
	r.published = append(r.published, f)
	return nil
}

func newPublishService(seller uuid.UUID, checker *txRecordingChecker, repo *stubRepo) *ForSaleService {
	repo.sellerID = seller
	return &ForSaleService{
		repo:             repo,
		roleChecker:      checker,
		creationResolver: NewCreationContextResolver(nil),
		commerceGovRepo:  &forSaleCommerceRestrictionRepo{restricted: false},
	}
}

// Denied in-tx: publish blocked, tx identity proven, single evaluation.
func TestMarketAuthorityTx_PublishDeniedInsideTx(t *testing.T) {
	sellerID := uuid.New()
	checker := &txRecordingChecker{}
	svc := newPublishService(sellerID, checker, &stubRepo{})
	tx := &mockTx{accountStatus: "active"}

	_, err := svc.Publish(context.Background(), tx, PublishForSaleInput{ForSaleID: uuid.New(), SellerID: sellerID})

	require.Error(t, err)
	assert.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, 1, checker.txCalls, "exactly one in-transaction evaluation")
	assert.Equal(t, 0, checker.poolCalls, "pool-based evaluation must not run on gated paths")
	require.Len(t, checker.gotTx, 1)
	assert.Equal(t, db.Tx(tx), checker.gotTx[0], "checker must receive the caller's transaction")
}

// Allowed in-tx: mutation proceeds exactly once.
func TestMarketAuthorityTx_PublishAllowedInsideTx(t *testing.T) {
	sellerID := uuid.New()
	checker := &txRecordingChecker{allow: true}
	repo := &stubRepo{}
	svc := newPublishService(sellerID, checker, repo)
	tx := &mockTx{accountStatus: "active"}

	got, err := svc.Publish(context.Background(), tx, PublishForSaleInput{ForSaleID: uuid.New(), SellerID: sellerID})
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, 1, len(repo.published), "mutation must proceed on in-tx allow")
	assert.Equal(t, 1, checker.txCalls)
	assert.Equal(t, 0, checker.poolCalls)
	require.Len(t, checker.gotTx, 1)
	assert.Equal(t, db.Tx(tx), checker.gotTx[0])
}

// Create deny path: expired seller cannot reach product mutation.
func TestMarketAuthorityTx_CreateDeniedInsideTx(t *testing.T) {
	now := time.Now()
	seller := uuid.New()
	checker := &txRecordingChecker{}
	svc := &ForSaleService{
		roleChecker:      checker,
		creationResolver: NewCreationContextResolver(nil),
		commerceGovRepo:  &forSaleCommerceRestrictionRepo{restricted: false},
	}
	tx := &mockTx{accountStatus: "active", deletedAt: nil, emailAt: &now, hasProfile: true}

	_, err := svc.Create(context.Background(), tx, CreateForSaleCommand{
		SellerID:           seller,
		PricePerUnit:       money.New(100000),
		InventoryModel:     entity.InventoryModelUnique,
		QuantityAvailable:  1,
		NegotiationEnabled: false,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, auth.ErrMarketAuthorityRequired)
	assert.Equal(t, 1, checker.txCalls, "single in-transaction evaluation")
	assert.Equal(t, 0, checker.poolCalls, "no separate-connection evaluation")
	require.Len(t, checker.gotTx, 1)
	assert.Equal(t, db.Tx(tx), checker.gotTx[0], "checker must share the mutation transaction")
}

// Checker transport error inside tx propagates fail-closed (not a denial).
func TestMarketAuthorityTx_CheckerErrorPropagates(t *testing.T) {
	sellerID := uuid.New()
	checker := &txRecordingChecker{err: assert.AnError}
	svc := newPublishService(sellerID, checker, &stubRepo{})
	tx := &mockTx{accountStatus: "active"}

	_, err := svc.Publish(context.Background(), tx, PublishForSaleInput{ForSaleID: uuid.New(), SellerID: sellerID})
	require.Error(t, err)
	assert.NotErrorIs(t, err, auth.ErrMarketAuthorityRequired, "transport errors must not masquerade as market-authority denial")
}
