package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	forSaleRepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/stretchr/testify/require"
)

// healRecordingForSaleRepo records HealDeferredListings invocations.
type healRecordingForSaleRepo struct {
	forSaleRepo.ForSaleRepository

	calls  int
	seller uuid.UUID
	prov   string
	city   string
	err    error
}

func (r *healRecordingForSaleRepo) HealDeferredListings(_ context.Context, _ db.Tx, sellerID uuid.UUID, provinceID, cityID string) error {
	r.calls++
	r.seller = sellerID
	r.prov = provinceID
	r.city = cityID
	return r.err
}

func validHealPrimary() *addressEntity.Address {
	return &addressEntity.Address{
		ID: uuid.New(), ProvinceID: "31", CityID: "3171",
		IsPrimary: true, IsAvailableForCheckout: true,
	}
}

// GEO-2.2C: valid origin heals with the resolved province/city — never with
// caller-supplied values (the helper takes none).
func TestHealDeferredListings_ValidOrigin_Heals(t *testing.T) {
	sellerID := uuid.New()
	sales := &healRecordingForSaleRepo{}
	addrs := &mockAddressRepo{primary: validHealPrimary()}

	err := HealDeferredListings(context.Background(), nil, addrs, sales, sellerID)
	require.NoError(t, err)
	require.Equal(t, 1, sales.calls)
	require.Equal(t, sellerID, sales.seller)
	require.Equal(t, "31", sales.prov)
	require.Equal(t, "3171", sales.city)
}

// GEO-2.2C: business-invalid origin is a clean no-op — the address mutation
// this runs inside must still commit.
func TestHealDeferredListings_InvalidOrigin_NoOp(t *testing.T) {
	for _, tc := range []struct {
		name string
		repo *mockAddressRepo
	}{
		{"no primary", &mockAddressRepo{}},
		{"blank province", &mockAddressRepo{primary: &addressEntity.Address{ProvinceID: "", CityID: "3171", IsPrimary: true, IsAvailableForCheckout: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sales := &healRecordingForSaleRepo{}
			err := HealDeferredListings(context.Background(), nil, tc.repo, sales, uuid.New())
			require.NoError(t, err)
			require.Equal(t, 0, sales.calls, "invalid origin must not touch any listing")
		})
	}
}

// GEO-2.2C: infrastructure failure aborts the enclosing transaction.
func TestHealDeferredListings_InfraError_Aborts(t *testing.T) {
	sales := &healRecordingForSaleRepo{}
	addrs := &mockAddressRepo{err: errors.New("connection refused")}

	err := HealDeferredListings(context.Background(), nil, addrs, sales, uuid.New())
	require.Error(t, err)
	require.Equal(t, 0, sales.calls)
}

// GEO-2.2C: unwired repositories fail closed, never silently skip.
func TestHealDeferredListings_NilRepo_FailsClosed(t *testing.T) {
	sales := &healRecordingForSaleRepo{}
	addrs := &mockAddressRepo{primary: validHealPrimary()}

	require.Error(t, HealDeferredListings(context.Background(), nil, nil, sales, uuid.New()))
	require.Error(t, HealDeferredListings(context.Background(), nil, addrs, nil, uuid.New()))
	require.Equal(t, 0, sales.calls)
}
