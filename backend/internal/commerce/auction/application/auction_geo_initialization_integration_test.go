//go:build integration

package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/hishumi/backend/internal/commerce/auction/entity"
	auctionRepo "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	shippingRepoImpl "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// seedGeoAuctionSeller provisions an active seller with a profile and,
// when withAddress is true, a canonical primary address (34/3404) through
// the REAL address repository.
func seedGeoAuctionSeller(t *testing.T, tdb *testdb.TestDB, withAddress bool) uuid.UUID {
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
		VALUES ($1, 'Toko Lelang Geo', NOW(), NOW())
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

func newGeoAuctionService() *AuctionService {
	optionRepo := shippingRepoImpl.NewShippingSetupRepository()
	return &AuctionService{
		accountStatus:        noopAccountStatusChecker{},
		auctionRepo:          auctionRepo.NewAuctionRepository(),
		outboxRepo:           &outboxRepo.OutboxRepository{},
		configService:        &platformconfigApp.ConfigService{},
		roleChecker:          noopRoleChecker{},
		commerceGovRepo:      commercegovrepo.NewRepository(),
		ownership:            auth.NewOwnershipValidator(),
		productRepo:          productRepoImpl.NewProductRepository(),
		productShippingRepo:  shippingRepoImpl.NewProductShippingSetupRepository(optionRepo),
		shippingCoverageRepo: shippingRepoImpl.NewShippingCoverageRepository(),
		shippingSetupRepo:    optionRepo,
		addressRepo:          addressRepoImpl.NewAddressRepository(),
		log:                  zap.NewNop(),
	}
}

func geoAuctionInput(sellerID uuid.UUID) CreateAuctionInput {
	custom := "Kohaku"
	gender := "male"
	size := 50
	return CreateAuctionInput{
		SellerID:         sellerID,
		Title:            "Kohaku Lelang Geo",
		Description:      "Geo initialization regression fixture with sufficient length",
		Media:            []productEntity.ProductMedia{{URL: "https://example.test/geo.jpg"}},
		VarietyCustom:    &custom,
		SizeCM:           &size,
		Gender:           &gender,
		StartPrice:       10000,
		BidIncrement:     1000,
		StartMode:        entity.StartModeNow,
		EndAt:            time.Now().Add(24 * time.Hour),
		PreparationTime:  forsaleEntity.PreparationTime1To3Days,
		ShippingSetupIDs: nil,
	}
}

// GEO-1: a successful create stamps the primary-address geo onto the row.
func TestIntegration_AuctionCreate_PersistsPrimaryGeo(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoAuctionSeller(t, tdb, true)
	svc := newGeoAuctionService()

	var createdID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		created, err := svc.Create(ctx, tx, geoAuctionInput(sellerID))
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
		`SELECT province_id, city_id FROM auctions WHERE id = $1`, createdID).Scan(&prov, &city))
	require.NotNil(t, prov)
	require.NotNil(t, city)
	assert.Equal(t, "34", *prov)
	assert.Equal(t, "3404", *city)
}

// GEO-1: without a primary address creation is rejected with the canonical
// contract and no partial row (auction or product) remains.
func TestIntegration_AuctionCreate_WithoutPrimaryAddress_RejectedNoPartialRow(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoAuctionSeller(t, tdb, false)
	svc := newGeoAuctionService()

	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := svc.Create(ctx, tx, geoAuctionInput(sellerID))
		return err
	})
	require.ErrorIs(t, err, ErrSellerOriginNotConfigured)

	var auctionCount, productCount int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auctions WHERE seller_id = $1`, sellerID).Scan(&auctionCount))
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM products WHERE seller_id = $1`, sellerID).Scan(&productCount))
	assert.Equal(t, 0, auctionCount, "failed create must leave no auction row")
	assert.Equal(t, 0, productCount, "failed create must leave no product row")
}

// GEO-1 scope: relist reuses the SAME row (UpdateTx carries no geo columns),
// so it cannot create a NULL-geo row. This pins that the republish preserves
// the stamped geo instead of clearing it.
func TestIntegration_AuctionRelist_PreservesStampedGeo(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedGeoAuctionSeller(t, tdb, true)
	svc := newGeoAuctionService()

	var createdID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		created, err := svc.Create(ctx, tx, geoAuctionInput(sellerID))
		if err != nil {
			return err
		}
		createdID = created.ID
		return nil
	}))

	// Simulate an ended-without-bids run: the only relistable terminal state
	// reachable without the settlement machinery.
	_, err := tdb.Pool().Exec(ctx,
		`UPDATE auctions SET status = 'ended', updated_at = NOW() WHERE id = $1`, createdID)
	require.NoError(t, err)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		relisted, err := svc.Relist(ctx, tx, RelistInput{
			AuctionID:    createdID,
			CallerID:     sellerID,
			StartMode:    entity.StartModeNow,
			EndAt:        time.Now().Add(24 * time.Hour),
			StartPrice:   10000,
			BidIncrement: 1000,
		})
		if err != nil {
			return err
		}
		assert.Equal(t, createdID, relisted.ID, "relist must reuse the same auction row")
		return nil
	}))

	var prov, city *string
	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT province_id, city_id FROM auctions WHERE id = $1`, createdID).Scan(&prov, &city))
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auctions WHERE seller_id = $1`, sellerID).Scan(&count))
	require.NotNil(t, prov)
	require.NotNil(t, city)
	assert.Equal(t, "34", *prov, "relist must preserve the stamped geo")
	assert.Equal(t, "3404", *city, "relist must preserve the stamped geo")
	assert.Equal(t, 1, count, "relist must not create a second row")
}
