package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeForSaleRepository is a minimal stub for UpdateSeller authority tests.
type fakeForSaleRepository struct {
	current            *entity.ForSale
	updateCalled       bool
	updateStatusCalled bool
	publishCalled      bool
	publishCalls       int
	publishErr         error
	getForUpdateErr    error
}

func (r *fakeForSaleRepository) Create(_ context.Context, _ db.Tx, _ *entity.ForSale) error {
	return nil
}
func (r *fakeForSaleRepository) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.ForSale, error) {
	if r.getForUpdateErr != nil {
		return nil, r.getForUpdateErr
	}
	return r.current, nil
}
func (r *fakeForSaleRepository) GetByProductID(_ context.Context, _ db.Tx, _ uuid.UUID) (*entity.ForSale, error) {
	return nil, nil
}
func (r *fakeForSaleRepository) GetForUpdate(_ context.Context, _ db.Tx, id uuid.UUID) (*entity.ForSale, error) {
	if r.getForUpdateErr != nil {
		return nil, r.getForUpdateErr
	}
	return r.current, nil
}
func (r *fakeForSaleRepository) Update(_ context.Context, _ db.Tx, _ *entity.ForSale) error {
	r.updateCalled = true
	return nil
}
func (r *fakeForSaleRepository) Publish(_ context.Context, _ db.Tx, _ *entity.ForSale) error {
	r.publishCalled = true
	r.publishCalls++
	return r.publishErr
}
func (r *fakeForSaleRepository) UpdateStock(_ context.Context, _ db.Tx, _ *entity.ForSale) error {
	return nil
}
func (r *fakeForSaleRepository) UpdateStatus(_ context.Context, _ db.Tx, _ *entity.ForSale) error {
	r.updateStatusCalled = true
	return nil
}
func (r *fakeForSaleRepository) HealDeferredListings(_ context.Context, _ db.Tx, _ uuid.UUID, _, _ string) error {
	return nil
}

func (r *fakeForSaleRepository) SyncSellerOrigin(_ context.Context, _ db.Tx, _ uuid.UUID, _, _ string) error {
	return nil
}
func (r *fakeForSaleRepository) GetBySellerIDPaginated(_ context.Context, _ db.Tx, _ uuid.UUID, _, _ int, _ bool) ([]*entity.ForSale, error) {
	return nil, nil
}
func (r *fakeForSaleRepository) GetPublicBySellerID(_ context.Context, _ db.Tx, _ uuid.UUID, _, _ int) ([]*entity.ForSale, error) {
	return nil, nil
}
func (r *fakeForSaleRepository) GetPublic(_ context.Context, _ db.Tx, _, _ int) ([]*entity.ForSale, error) {
	return nil, nil
}
func (r *fakeForSaleRepository) CountPublic(_ context.Context, _ db.Tx) (int, error) {
	return 0, nil
}
func (r *fakeForSaleRepository) CountPublicBySellerID(_ context.Context, _ db.Tx, _ uuid.UUID) (int, error) {
	return 0, nil
}
func (r *fakeForSaleRepository) CountBySellerIDPaginated(_ context.Context, _ db.Tx, _ uuid.UUID, _ bool) (int, error) {
	return 0, nil
}

type fakeProductRepoForUpdateSeller struct {
	updateCalled bool
}

func (f *fakeProductRepoForUpdateSeller) Create(_ context.Context, _ db.Tx, _ *productEntity.Product) error {
	return nil
}
func (f *fakeProductRepoForUpdateSeller) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*productEntity.Product, error) {
	return nil, nil
}
func (f *fakeProductRepoForUpdateSeller) Update(_ context.Context, _ db.Tx, _ *productEntity.Product) error {
	f.updateCalled = true
	return nil
}
func (f *fakeProductRepoForUpdateSeller) ClaimSellingSurface(_ context.Context, _ db.Tx, _ uuid.UUID, _ productEntity.SellingSurface) error {
	return nil
}
func (f *fakeProductRepoForUpdateSeller) GetVarietyDisplayName(_ context.Context, _ db.Tx, id uuid.UUID) (string, error) {
	return "Kohaku", nil
}
func (f *fakeProductRepoForUpdateSeller) ListActiveVarieties(_ context.Context, _ db.Tx) ([]productEntity.VarietyMaster, error) {
	return nil, nil
}

func newForSaleForUpdateSeller(sellerID, forSaleID, productID uuid.UUID, status entity.ForSaleStatus) *entity.ForSale {
	return &entity.ForSale{
		ID:        forSaleID,
		ProductID: productID,
		SellerID:  sellerID,
		Status:    status,
		Product: &productEntity.Product{
			ID:       productID,
			SellerID: sellerID,
			Title:    "orig",
		},
	}
}

func TestUpdateSeller_RejectsActive(t *testing.T) {
	sellerID := uuid.New()
	forSaleID := uuid.New()
	productID := uuid.New()
	repo := &fakeForSaleRepository{current: newForSaleForUpdateSeller(sellerID, forSaleID, productID, entity.ForSaleStatusActive)}
	prodRepo := &fakeProductRepoForUpdateSeller{}
	svc := &ForSaleService{repo: repo, productRepo: prodRepo, commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false}}
	title := "hacked"
	_, err := svc.UpdateSeller(context.Background(), nil, UpdateSellerInput{
		ForSaleID: forSaleID,
		SellerID:  sellerID,
		Title:     &title,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "LIVE_IMMUTABLE")
	assert.False(t, repo.updateCalled)
	assert.False(t, prodRepo.updateCalled)
}

func TestUpdateSeller_RejectsSold(t *testing.T) {
	sellerID := uuid.New()
	forSaleID := uuid.New()
	productID := uuid.New()
	repo := &fakeForSaleRepository{current: newForSaleForUpdateSeller(sellerID, forSaleID, productID, entity.ForSaleStatusSold)}
	prodRepo := &fakeProductRepoForUpdateSeller{}
	svc := &ForSaleService{repo: repo, productRepo: prodRepo, commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false}}
	title := "hacked"
	_, err := svc.UpdateSeller(context.Background(), nil, UpdateSellerInput{
		ForSaleID: forSaleID,
		SellerID:  sellerID,
		Title:     &title,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "LIVE_IMMUTABLE")
	assert.False(t, repo.updateCalled)
}

func TestUpdateSeller_RejectsWithdrawn(t *testing.T) {
	sellerID := uuid.New()
	forSaleID := uuid.New()
	productID := uuid.New()
	repo := &fakeForSaleRepository{current: newForSaleForUpdateSeller(sellerID, forSaleID, productID, entity.ForSaleStatusWithdrawn)}
	prodRepo := &fakeProductRepoForUpdateSeller{}
	svc := &ForSaleService{repo: repo, productRepo: prodRepo, commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: false}}
	title := "hacked"
	_, err := svc.UpdateSeller(context.Background(), nil, UpdateSellerInput{
		ForSaleID: forSaleID,
		SellerID:  sellerID,
		Title:     &title,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "LIVE_IMMUTABLE")
	assert.False(t, repo.updateCalled)
}

func TestUpdateSeller_CommerceRestriction_Blocked(t *testing.T) {
	sellerID := uuid.New()
	forSaleID := uuid.New()
	productID := uuid.New()
	repo := &fakeForSaleRepository{current: newForSaleForUpdateSeller(sellerID, forSaleID, productID, entity.ForSaleStatusActive)}
	prodRepo := &fakeProductRepoForUpdateSeller{}
	svc := &ForSaleService{
		repo:            repo,
		productRepo:     prodRepo,
		commerceGovRepo: &forSaleCommerceRestrictionRepo{restricted: true},
	}
	title := "new"
	_, err := svc.UpdateSeller(context.Background(), nil, UpdateSellerInput{
		ForSaleID: forSaleID,
		SellerID:  sellerID,
		Title:     &title,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, auth.ErrCommerceRestricted)
	assert.False(t, repo.updateCalled)
}
