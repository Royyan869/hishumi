//go:build integration

package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// GEO-2.2A: UpdateStock/UpdateStatus carry geo as preserve-on-nil
// (COALESCE). Checkout and withdrawal pass nil (entity geo is not populated
// on read) so stock/status moves never wipe the mirror; restore paths pass
// the resolved origin to stamp it.

func seedGeoRowSeller(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	sellerID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
			VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@test.local")
		return err
	}))
	return sellerID
}

func seedGeoRowProduct(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
			VALUES ($1, $2, 'Geo', 'geo row', 'male', '1_3_days', 'Kohaku', NOW(), NOW())`, productID, sellerID)
		return err
	}))
	return productID
}

func seedGeoRowListing(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID, productID uuid.UUID, status entity.ForSaleStatus) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, lifecycle_seq, province_id, city_id, created_at, updated_at)
			VALUES ($1, $2, $3, 10000, $4, 'public', 'inventory', 1, 0, '31', '3171', NOW(), NOW())`,
			id, productID, sellerID, string(status))
		return err
	}))
	return id
}

func readRowGeo(t *testing.T, ctx context.Context, tdb *testdb.TestDB, id uuid.UUID) (string, string) {
	t.Helper()
	var prov, city *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT province_id, city_id FROM for_sales WHERE id = $1`, id).Scan(&prov, &city))
	if prov == nil || city == nil {
		return "<nil>", "<nil>"
	}
	return *prov, *city
}

func TestIntegration_UpdateStock_NilGeoPreservesStampedMirror(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewForSaleRepository()

	sellerID := seedGeoRowSeller(t, ctx, tdb)
	id := seedGeoRowListing(t, ctx, tdb, sellerID, seedGeoRowProduct(t, ctx, tdb, sellerID), entity.ForSaleStatusSold)

	// Entity as loaded by GetForUpdate: geo fields are NOT populated on read.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sale, err := repo.GetForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		assert.Nil(t, sale.ProvinceID, "reads do not populate the geo mirror")
		assert.Nil(t, sale.CityID, "reads do not populate the geo mirror")
		if err := sale.RestoreQuantity(1); err != nil {
			return err
		}
		return repo.UpdateStock(ctx, tx, sale)
	}))

	prov, city := readRowGeo(t, ctx, tdb, id)
	assert.Equal(t, "31", prov, "stock move without resolved geo must preserve the mirror")
	assert.Equal(t, "3171", city, "stock move without resolved geo must preserve the mirror")
}

func TestIntegration_UpdateStock_StampedGeoPersists(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewForSaleRepository()

	sellerID := seedGeoRowSeller(t, ctx, tdb)
	id := seedGeoRowListing(t, ctx, tdb, sellerID, seedGeoRowProduct(t, ctx, tdb, sellerID), entity.ForSaleStatusSold)

	prov, city := "33", "3301"
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sale, err := repo.GetForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := sale.RestoreQuantity(1); err != nil {
			return err
		}
		sale.ProvinceID = &prov
		sale.CityID = &city
		return repo.UpdateStock(ctx, tx, sale)
	}))

	gotProv, gotCity := readRowGeo(t, ctx, tdb, id)
	assert.Equal(t, "33", gotProv, "resolved origin must be stamped on restore")
	assert.Equal(t, "3301", gotCity, "resolved origin must be stamped on restore")
	var status string
	var qty int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, quantity_available FROM for_sales WHERE id = $1`, id).Scan(&status, &qty))
	assert.Equal(t, "active", status)
	assert.Equal(t, 2, qty)
}

func TestIntegration_UpdateStatus_NilGeoPreservesStampedMirror(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewForSaleRepository()

	sellerID := seedGeoRowSeller(t, ctx, tdb)
	id := seedGeoRowListing(t, ctx, tdb, sellerID, seedGeoRowProduct(t, ctx, tdb, sellerID), entity.ForSaleStatusActive)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sale, err := repo.GetForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := sale.MarkWithdrawn(); err != nil {
			return err
		}
		return repo.UpdateStatus(ctx, tx, sale)
	}))

	prov, city := readRowGeo(t, ctx, tdb, id)
	assert.Equal(t, "31", prov, "withdrawal must preserve the mirror")
	assert.Equal(t, "3171", city, "withdrawal must preserve the mirror")
}

func TestIntegration_UpdateStatus_StampedGeoPersists(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := NewForSaleRepository()

	sellerID := seedGeoRowSeller(t, ctx, tdb)
	id := seedGeoRowListing(t, ctx, tdb, sellerID, seedGeoRowProduct(t, ctx, tdb, sellerID), entity.ForSaleStatusWithdrawn)

	prov, city := "33", "3301"
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		sale, err := repo.GetForUpdate(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := sale.MarkActiveFromModeration(); err != nil {
			return err
		}
		sale.ProvinceID = &prov
		sale.CityID = &city
		return repo.UpdateStatus(ctx, tx, sale)
	}))

	gotProv, gotCity := readRowGeo(t, ctx, tdb, id)
	assert.Equal(t, "33", gotProv, "resolved origin must be stamped on moderation restore")
	assert.Equal(t, "3301", gotCity, "resolved origin must be stamped on moderation restore")
}
