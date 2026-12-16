//go:build integration

package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	shippingRepoImpl "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

// seedGeoSeller provisions an active, verified seller with a profile and,
// when withAddress is true, a canonical primary address (34/3404) through
// the REAL address repository.
func seedGeoSeller(t *testing.T, tdb *testdb.TestDB, withAddress bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	sellerID := uuid.New()

	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, email_verified_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), NOW())
	`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@test.invalid")
	require.NoError(t, err)

	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (user_id, store_name, created_at, updated_at)
		VALUES ($1, 'Toko Geo', NOW(), NOW())
	`, sellerID)
	require.NoError(t, err)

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

func newGeoForSaleService() *ForSaleService {
	optionRepo := shippingRepoImpl.NewShippingSetupRepository()
	return &ForSaleService{
		repo:                forSaleRepoImpl.NewForSaleRepository(),
		productRepo:         productRepoImpl.NewProductRepository(),
		outboxRepo:          nil, // events not under test; guarded by nil check
		roleChecker:         fakeRoleCheckerCanonical{hasCapability: true},
		shippingSetupRepo:   optionRepo,
		productShippingRepo: shippingRepoImpl.NewProductShippingSetupRepository(optionRepo),
		coverageRepo:        shippingRepoImpl.NewShippingCoverageRepository(),
		addressRepo:         addressRepoImpl.NewAddressRepository(),
		creationResolver:    NewCreationContextResolver(nil),
	}
}

func geoForSaleCommand(sellerID uuid.UUID) CreateForSaleCommand {
	gender := "male"
	visibility := entity.ForSaleVisibilityPublic
	custom := "Kohaku"
	return CreateForSaleCommand{
		SellerID:            sellerID,
		Title:               "Kohaku Geo Test",
		Description:         "Geo initialization regression fixture with sufficient length",
		VarietyCustom:       &custom,
		Gender:              &gender,
		PricePerUnit:        money.New(150000),
		InventoryModel:      entity.InventoryModelInventory,
		QuantityAvailable:   1,
		PreparationTime:     entity.PreparationTime1To3Days,
		RequestedVisibility: &visibility,
	}
}

// GEO-1: a successful create stamps the primary-address geo onto the row.
func TestIntegration_ForSaleCreate_PersistsPrimaryGeo(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoSeller(t, tdb, true)
	svc := newGeoForSaleService()

	var createdID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		created, err := svc.Create(ctx, tx, geoForSaleCommand(sellerID))
		if err != nil {
			return err
		}
		createdID = created.ID
		require.NotNil(t, created.ProvinceID)
		require.NotNil(t, created.CityID)
		assert.Equal(t, "34", *created.ProvinceID)
		assert.Equal(t, "3404", *created.CityID)
		return nil
	}))

	var prov, city *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT province_id, city_id FROM for_sales WHERE id = $1`, createdID).Scan(&prov, &city))
	require.NotNil(t, prov)
	require.NotNil(t, city)
	assert.Equal(t, "34", *prov)
	assert.Equal(t, "3404", *city)
}

// GEO-1: without a primary address the existing SELLER_ORIGIN_NOT_CONFIGURED
// contract is preserved and no partial row (listing or product) remains.
func TestIntegration_ForSaleCreate_WithoutPrimaryAddress_RejectedNoPartialRow(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoSeller(t, tdb, false)
	svc := newGeoForSaleService()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.Create(ctx, tx, geoForSaleCommand(sellerID))
		return err
	})
	require.ErrorIs(t, err, ErrSellerOriginNotConfigured)

	var listingCount, productCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM for_sales WHERE seller_id = $1`, sellerID).Scan(&listingCount))
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM products WHERE seller_id = $1`, sellerID).Scan(&productCount))
	assert.Equal(t, 0, listingCount, "failed create must leave no listing row")
	assert.Equal(t, 0, productCount, "failed create must leave no product row")
}

// GEO-1: creating a new listing never rewrites pre-existing rows (the
// trigger owns subsequent changes, not the create path).
func TestIntegration_ForSaleCreate_LeavesExistingRowsUntouched(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoSeller(t, tdb, true)

	legacyProductID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
		VALUES ($1, $2, 'Legacy', 'pre GEO-1 row with null geo', 'male', '1_3_days', 'Kohaku', NOW(), NOW())
	`, legacyProductID, sellerID)
	require.NoError(t, err)
	legacyID := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, lifecycle_seq, created_at, updated_at)
		VALUES ($1, $2, $3, 10000, 'active', 'public', 'inventory', 1, 0, NOW(), NOW())
	`, legacyID, legacyProductID, sellerID)
	require.NoError(t, err)

	svc := newGeoForSaleService()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.Create(ctx, tx, geoForSaleCommand(sellerID))
		return err
	}))

	var prov, city *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT province_id, city_id FROM for_sales WHERE id = $1`, legacyID).Scan(&prov, &city))
	assert.Nil(t, prov, "create path must not backfill or rewrite existing rows")
	assert.Nil(t, city, "create path must not backfill or rewrite existing rows")
}
