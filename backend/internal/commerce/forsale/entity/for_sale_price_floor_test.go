package entity

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/pkg/money"
)

// Canonical For Sale price floor (owner decision): Rp 10.000 minor units.
// The constructor is the last application-layer gate before persistence.
func TestNewForSaleSurface_PriceFloor(t *testing.T) {
	seller := uuid.New()

	_, err := NewForSaleSurface(seller, money.New(9999), InventoryModelUnique, 1, false)
	require.Error(t, err, "below-floor price must be rejected by the constructor")
	assert.Contains(t, err.Error(), "price below minimum")

	_, err = NewForSaleSurface(seller, money.New(0), InventoryModelUnique, 1, false)
	require.Error(t, err, "zero price must be rejected by the constructor")

	fs, err := NewForSaleSurface(seller, money.New(MinPricePerUnit), InventoryModelUnique, 1, false)
	require.NoError(t, err, "price exactly at the floor must be accepted")
	assert.Equal(t, int64(MinPricePerUnit), fs.PricePerUnit.Int64())
}
