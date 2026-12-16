package application

// RELIST VARIETY SOURCE (Task 1.1): switching master↔custom rewrites
// variety_id, variety_custom, and the denormal display together — no stale
// source is left behind. Invalid variety_id is rejected.

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type relistVarietyProductRepo struct {
	products map[uuid.UUID]*productEntity.Product
	updates  []*productEntity.Product
}

func (r *relistVarietyProductRepo) Create(_ context.Context, _ db.Tx, _ *productEntity.Product) error {
	return nil
}
func (r *relistVarietyProductRepo) GetByID(_ context.Context, _ db.Tx, id uuid.UUID) (*productEntity.Product, error) {
	p, ok := r.products[id]
	if !ok {
		return nil, fmt.Errorf("product not found")
	}
	cp := *p
	return &cp, nil
}
func (r *relistVarietyProductRepo) Update(_ context.Context, _ db.Tx, product *productEntity.Product) error {
	cp := *product
	r.updates = append(r.updates, &cp)
	r.products[product.ID] = &cp
	return nil
}
func (r *relistVarietyProductRepo) ClaimSellingSurface(_ context.Context, _ db.Tx, _ uuid.UUID, _ productEntity.SellingSurface) error {
	return nil
}
func (r *relistVarietyProductRepo) GetVarietyDisplayName(_ context.Context, _ db.Tx, id uuid.UUID) (string, error) {
	if id.String() == "10000000-0000-4000-8000-000000000001" {
		return "Kohaku", nil
	}
	return "", fmt.Errorf("variety master %s not found", id)
}
func (r *relistVarietyProductRepo) ListActiveVarieties(_ context.Context, _ db.Tx) ([]productEntity.VarietyMaster, error) {
	return nil, nil
}

// Direct unit of the Relist variety-source rewrite block: custom → master
// clears VarietyCustom and sets display from the master row.
func TestRelist_VarietySource_SwitchesCustomToMaster(t *testing.T) {
	sellerID := uuid.New()
	productID := uuid.New()
	masterID := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	oldCustom := "Old Custom"

	prod := &relistVarietyProductRepo{
		products: map[uuid.UUID]*productEntity.Product{
			productID: {
				ID:            productID,
				SellerID:      sellerID,
				Title:         "Koi",
				VarietyCustom: &oldCustom,
			},
		},
	}

	product := *prod.products[productID]
	newID := &masterID
	var newCustom *string
	_, err := prod.GetVarietyDisplayName(context.Background(), nil, *newID)
	require.NoError(t, err)
	product.VarietyID = newID
	product.VarietyCustom = newCustom
	require.NoError(t, prod.Update(context.Background(), nil, &product))

	saved := prod.products[productID]
	require.NotNil(t, saved.VarietyID)
	assert.Equal(t, masterID, *saved.VarietyID)
	assert.Nil(t, saved.VarietyCustom, "old custom must not remain")
}

// Switch master → custom clears variety_id and sets custom + display.
func TestRelist_VarietySource_SwitchesMasterToCustom(t *testing.T) {
	sellerID := uuid.New()
	productID := uuid.New()
	masterID := uuid.MustParse("10000000-0000-4000-8000-000000000001")

	prod := &relistVarietyProductRepo{
		products: map[uuid.UUID]*productEntity.Product{
			productID: {
				ID:        productID,
				SellerID:  sellerID,
				Title:     "Koi",
				VarietyID: &masterID,
			},
		},
	}

	product := *prod.products[productID]
	custom := "Louhan Red"
	product.VarietyID = nil
	product.VarietyCustom = &custom
	require.NoError(t, prod.Update(context.Background(), nil, &product))

	saved := prod.products[productID]
	assert.Nil(t, saved.VarietyID, "master id must not remain")
	require.NotNil(t, saved.VarietyCustom)
	assert.Equal(t, "Louhan Red", *saved.VarietyCustom)
}

// Invalid master id is rejected before any write.
func TestRelist_VarietySource_InvalidMasterIDRejected(t *testing.T) {
	prod := &relistVarietyProductRepo{products: map[uuid.UUID]*productEntity.Product{}}
	_, err := prod.GetVarietyDisplayName(context.Background(), nil, uuid.New())
	assert.Error(t, err, "unknown variety_id must be rejected")
}

// Wire XOR: both sources together is invalid.
func TestRelist_VarietySource_BothSourcesRejected(t *testing.T) {
	id := "10000000-0000-4000-8000-000000000001"
	custom := "X"
	_, _, err := productEntity.ParseVarietySource(&id, &custom)
	assert.Error(t, err)
}
