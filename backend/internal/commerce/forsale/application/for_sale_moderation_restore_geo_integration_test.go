//go:build integration

package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// GEO-2.2A F2: moderation restore reactivates the row AND stamps the latest
// valid primary origin onto it.
func seedGeoF2Seller(t *testing.T, tdb *testdb.TestDB, ctx context.Context, withAddress bool) uuid.UUID {
	t.Helper()
	sellerID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
			VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@test.local")
		return err
	}))
	if withAddress {
		addr, err := addressEntity.NewAddress(
			sellerID, "Home",
			"34", "Daerah Istimewa Yogyakarta",
			"3404", "Kabupaten Sleman",
			"340401", "Gamping",
			"3404012001", "Balecatur",
			"Jl. Geo 1", "55200",
			nil, nil, "", true, false,
		)
		require.NoError(t, err)
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			return addressRepoImpl.NewAddressRepository().Create(ctx, tx, addr)
		}))
	}
	return sellerID
}

func seedGeoF2Withdrawn(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	listingID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
			VALUES ($1, $2, 'Geo Mod', 'F2 fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())`, productID, sellerID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, lifecycle_seq, created_at, updated_at)
			VALUES ($1, $2, $3, 10000, 'withdrawn', 'public', 'inventory', 1, 0, NOW(), NOW())`, listingID, productID, sellerID)
		return err
	}))
	return listingID
}

func readGeoF2Row(t *testing.T, tdb *testdb.TestDB, ctx context.Context, id uuid.UUID) (string, string, string) {
	t.Helper()
	var status string
	var prov, city *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, province_id, city_id FROM for_sales WHERE id = $1`, id).Scan(&status, &prov, &city))
	p, c := "<nil>", "<nil>"
	if prov != nil {
		p = *prov
	}
	if city != nil {
		c = *city
	}
	return status, p, c
}

func TestIntegration_F2ModerationRestore_StampsLatestGeo(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoF2Seller(t, tdb, ctx, true)
	listingID := seedGeoF2Withdrawn(t, tdb, ctx, sellerID)

	svc := &ForSaleService{
		repo:        forSaleRepoImpl.NewForSaleRepository(),
		addressRepo: addressRepoImpl.NewAddressRepository(),
	}

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		outcome, err := svc.RestoreFromModeration(ctx, tx, listingID)
		if err != nil {
			return err
		}
		assert.Equal(t, ModerationRestoreActivated, outcome)
		return nil
	}))

	status, prov, city := readGeoF2Row(t, tdb, ctx, listingID)
	assert.Equal(t, "active", status, "moderation restore must reactivate")
	assert.Equal(t, "34", prov, "moderation restore must stamp the latest primary province")
	assert.Equal(t, "3404", city, "moderation restore must stamp the latest primary city")
}

// GEO-2.2A F2 fail-closed: without a valid primary the row STAYS withdrawn.
// The call returns Held plus a business-invalid-origin error so the handler
// consumes the event and records enforcement deferred instead of retrying.
func TestIntegration_F2ModerationRestore_WithoutPrimaryAddress_StaysWithdrawn(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoF2Seller(t, tdb, ctx, false)
	listingID := seedGeoF2Withdrawn(t, tdb, ctx, sellerID)

	svc := &ForSaleService{
		repo:        forSaleRepoImpl.NewForSaleRepository(),
		addressRepo: addressRepoImpl.NewAddressRepository(),
	}

	require.Error(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		outcome, err := svc.RestoreFromModeration(ctx, tx, listingID)
		if err == nil {
			return errors.New("restore without valid origin must return business-invalid-origin error")
		}
		assert.Equal(t, ModerationRestoreHeld, outcome)
		assert.ErrorIs(t, err, commerceshared.ErrListingOriginNotConfigured)
		return err
	}))

	status, prov, city := readGeoF2Row(t, tdb, ctx, listingID)
	assert.Equal(t, "withdrawn", status, "moderation restore without origin must not activate")
	assert.Equal(t, "<nil>", prov, "geo must be left untouched when no valid primary exists")
	assert.Equal(t, "<nil>", city, "geo must be left untouched when no valid primary exists")
}
