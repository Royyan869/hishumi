//go:build integration

package shared_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	addressApp "github.com/hishumi/backend/internal/identity/address/application"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	geography "github.com/hishumi/backend/internal/platform/geography"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/internal/worker"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// DC-07 / OQ-P1A-11: primary address changes propagate to active Commerce
// listing origin projections through the Identity outbox event and the
// Commerce-local consumer, never through cross-domain DB triggers. Terminal
// rows keep their historical projection.

func seedListingOriginSeller(t *testing.T, tdb *testdb.TestDB, ctx context.Context) uuid.UUID {
	t.Helper()
	sellerID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, email_verified_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), NOW())
	`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@test.invalid")
	require.NoError(t, err)
	return sellerID
}

func seedListingOriginAddress(
	t *testing.T,
	dbConn *db.DB,
	sellerID uuid.UUID,
	provinceID, cityID, districtID, villageID string,
) uuid.UUID {
	t.Helper()
	outbox := outboxRepo.NewOutboxRepository(dbConn)
	svc := addressApp.NewAddressService()
	svc.SetLogger(zap.NewNop())
	svc.SetGeographyValidator(geography.NewValidator())
	svc.SetOutbox(outbox)

	var addressID uuid.UUID
	require.NoError(t, dbConn.WithTx(context.Background(), func(tx db.Tx) error {
		created, err := svc.CreateAddress(context.Background(), tx, addressApp.CreateAddressInput{
			UserID:        sellerID,
			Nickname:      "Home",
			ProvinceID:    provinceID,
			CityID:        cityID,
			DistrictID:    districtID,
			VillageID:     villageID,
			StreetAddress: "Jl. Mirror 1",
		})
		if err != nil {
			return err
		}
		addressID = created.ID
		return nil
	}))
	return addressID
}

func seedListingOriginProduct(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
		VALUES ($1, $2, 'Mirror', 'listing origin fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)
	return productID
}

func seedListingOriginForSale(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID, productID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, lifecycle_seq, province_id, city_id, created_at, updated_at)
		VALUES ($1, $2, $3, 10000, $4, 'public', 'inventory', 1, 0, '31', '3171', NOW(), NOW())
	`, id, productID, sellerID, status)
	require.NoError(t, err)
	return id
}

func seedListingOriginAuction(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID, productID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, province_id, city_id, created_at, updated_at, anti_snipe_extension_seconds)
		VALUES ($1, $2, $3, 10000, 1000, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '23 hours', $4, '31', '3171', NOW(), NOW(), 0)
	`, id, sellerID, productID, status)
	require.NoError(t, err)
	return id
}

func listingOriginHandler(dbConn *db.DB) *worker.IdentityAddressChangedHandler {
	forSaleSvc := forSaleApp.NewForSaleService(forSaleApp.ForSaleServiceDependencies{
		ForSaleRepo: forSaleRepoImpl.NewForSaleRepository(),
		ProductRepo: productRepoImpl.NewProductRepository(),
		ChatRepo:    chatRepo.NewChatRepository(),
	})
	auctionSvc := auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop())
	return worker.NewIdentityAddressChangedHandler(
		dbConn, forSaleSvc, auctionSvc,
		identityquery.NewPostgresReader(dbConn), zap.NewNop(),
	)
}

func dispatchListingOriginEvents(
	t *testing.T,
	pool *pgxpool.Pool,
	handler *worker.IdentityAddressChangedHandler,
	sellerID uuid.UUID,
) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT id, event_type, payload
		FROM outbox
		WHERE aggregate_id = $1 AND event_type = $2
		ORDER BY created_at ASC, id ASC
	`, sellerID, events.EventIdentityAddressChanged)
	require.NoError(t, err)
	defer rows.Close()
	var events []platformevent.OutboxEvent
	for rows.Next() {
		var event platformevent.OutboxEvent
		require.NoError(t, rows.Scan(&event.ID, &event.EventType, &event.Payload))
		events = append(events, event)
	}
	require.NoError(t, rows.Err())
	for _, event := range events {
		require.NoError(t, handler.Handle(context.Background(), event))
	}
}

func readListingOriginForSale(t *testing.T, tdb *testdb.TestDB, ctx context.Context, id uuid.UUID) (string, string, int64) {
	t.Helper()
	var prov, city *string
	var searchRev int64
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT province_id, city_id, search_rev FROM for_sales WHERE id = $1`, id).Scan(&prov, &city, &searchRev))
	if prov == nil || city == nil {
		return "<nil>", "<nil>", searchRev
	}
	return *prov, *city, searchRev
}

func readListingOriginAuction(t *testing.T, tdb *testdb.TestDB, ctx context.Context, id uuid.UUID) (string, string) {
	t.Helper()
	var prov, city *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT province_id, city_id FROM auctions WHERE id = $1`, id).Scan(&prov, &city))
	if prov == nil || city == nil {
		return "<nil>", "<nil>"
	}
	return *prov, *city
}

func TestIntegration_AddressChange_FollowsActiveListingsOnly(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbConn := db.NewFromPool(tdb.Pool())

	sellerID := seedListingOriginSeller(t, tdb, ctx)
	addressID := seedListingOriginAddress(t, dbConn, sellerID, "34", "3404", "340401", "3404012001")

	activeFS1 := seedListingOriginForSale(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "active")
	activeFS2 := seedListingOriginForSale(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "active")
	soldFS := seedListingOriginForSale(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "sold")
	withdrawnFS := seedListingOriginForSale(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "withdrawn")

	scheduledA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "scheduled")
	activeA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "active")
	lapsedA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "lapsed")
	waitingA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "waiting_settlement")
	endedA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "ended")
	cancelledA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "cancelled")

	// Primary address moves 34/3404 -> 33/3301 through the Identity lifecycle.
	addressSvc := addressApp.NewAddressService()
	addressSvc.SetLogger(zap.NewNop())
	addressSvc.SetGeographyValidator(geography.NewValidator())
	addressSvc.SetOutbox(outboxRepo.NewOutboxRepository(dbConn))
	require.NoError(t, dbConn.WithTx(ctx, func(tx db.Tx) error {
		_, err := addressSvc.UpdateAddress(ctx, tx, addressApp.UpdateAddressInput{
			AddressID:     addressID,
			UserID:        sellerID,
			Nickname:      "Home",
			ProvinceID:    "33",
			CityID:        "3301",
			DistrictID:    "330101",
			VillageID:     "3301012001",
			StreetAddress: "Jl. Mirror 1",
		})
		return err
	}))
	dispatchListingOriginEvents(t, tdb.Pool(), listingOriginHandler(dbConn), sellerID)

	for _, id := range []uuid.UUID{activeFS1, activeFS2} {
		prov, city, _ := readListingOriginForSale(t, tdb, ctx, id)
		assert.Equal(t, "33", prov, "active for_sale must follow the primary change")
		assert.Equal(t, "3301", city, "active for_sale must follow the primary change")
	}
	for name, id := range map[string]uuid.UUID{"sold": soldFS, "withdrawn": withdrawnFS} {
		prov, city, _ := readListingOriginForSale(t, tdb, ctx, id)
		assert.Equal(t, "31", prov, "%s for_sale must preserve its stamped geo", name)
		assert.Equal(t, "3171", city, "%s for_sale must preserve its stamped geo", name)
	}

	for name, id := range map[string]uuid.UUID{"scheduled": scheduledA, "active": activeA, "lapsed": lapsedA} {
		prov, city := readListingOriginAuction(t, tdb, ctx, id)
		assert.Equal(t, "33", prov, "%s auction must follow the primary change", name)
		assert.Equal(t, "3301", city, "%s auction must follow the primary change", name)
	}
	for name, id := range map[string]uuid.UUID{"waiting_settlement": waitingA, "ended": endedA, "cancelled": cancelledA} {
		prov, city := readListingOriginAuction(t, tdb, ctx, id)
		assert.Equal(t, "31", prov, "%s auction must preserve its stamped geo", name)
		assert.Equal(t, "3171", city, "%s auction must preserve its stamped geo", name)
	}
}

func TestIntegration_PrimaryLoss_ClearsActiveListingsOnly(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbConn := db.NewFromPool(tdb.Pool())

	sellerID := seedListingOriginSeller(t, tdb, ctx)
	seedListingOriginAddress(t, dbConn, sellerID, "34", "3404", "340401", "3404012001")

	activeFS := seedListingOriginForSale(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "active")
	soldFS := seedListingOriginForSale(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "sold")
	activeA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "active")
	endedA := seedListingOriginAuction(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "ended")

	// Simulate a legacy/out-of-band primary loss; the consumer always resolves
	// current Identity state and must fail-closed clear active origins.
	_, err := tdb.Pool().Exec(ctx, `
		UPDATE addresses SET is_available_for_checkout = false, updated_at = NOW()
		WHERE user_id = $1 AND is_primary = true
	`, sellerID)
	require.NoError(t, err)
	dispatchListingOriginEvents(t, tdb.Pool(), listingOriginHandler(dbConn), sellerID)

	prov, city, _ := readListingOriginForSale(t, tdb, ctx, activeFS)
	assert.Equal(t, "<nil>", prov, "active for_sale must be fail-closed to NULL on primary loss")
	assert.Equal(t, "<nil>", city, "active for_sale must be fail-closed to NULL on primary loss")
	prov, city, _ = readListingOriginForSale(t, tdb, ctx, soldFS)
	assert.Equal(t, "31", prov, "sold for_sale must preserve its stamped geo on primary loss")
	assert.Equal(t, "3171", city, "sold for_sale must preserve its stamped geo on primary loss")

	prov, city = readListingOriginAuction(t, tdb, ctx, activeA)
	assert.Equal(t, "<nil>", prov, "active auction must be fail-closed to NULL on primary loss")
	assert.Equal(t, "<nil>", city, "active auction must be fail-closed to NULL on primary loss")
	prov, city = readListingOriginAuction(t, tdb, ctx, endedA)
	assert.Equal(t, "31", prov, "ended auction must preserve its stamped geo on primary loss")
	assert.Equal(t, "3171", city, "ended auction must preserve its stamped geo on primary loss")
}

func TestIntegration_NonPrimaryAddressWrite_DoesNotTouchListings(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	dbConn := db.NewFromPool(tdb.Pool())

	sellerID := seedListingOriginSeller(t, tdb, ctx)
	seedListingOriginAddress(t, dbConn, sellerID, "34", "3404", "340401", "3404012001")
	activeFS := seedListingOriginForSale(t, tdb, ctx, sellerID, seedListingOriginProduct(t, tdb, ctx, sellerID), "active")

	handler := listingOriginHandler(dbConn)
	dispatchListingOriginEvents(t, tdb.Pool(), handler, sellerID)
	prov, city, baseSearchRev := readListingOriginForSale(t, tdb, ctx, activeFS)
	require.Equal(t, "34", prov)
	require.Equal(t, "3404", city)

	// A non-primary address write emits an event but must not touch the mirror.
	addressSvc := addressApp.NewAddressService()
	addressSvc.SetLogger(zap.NewNop())
	addressSvc.SetGeographyValidator(geography.NewValidator())
	addressSvc.SetOutbox(outboxRepo.NewOutboxRepository(dbConn))
	require.NoError(t, dbConn.WithTx(ctx, func(tx db.Tx) error {
		_, err := addressSvc.CreateAddress(ctx, tx, addressApp.CreateAddressInput{
			UserID:        sellerID,
			Nickname:      "Second",
			ProvinceID:    "33",
			CityID:        "3301",
			DistrictID:    "330101",
			VillageID:     "3301012001",
			StreetAddress: "Jl. Second 1",
		})
		return err
	}))
	dispatchListingOriginEvents(t, tdb.Pool(), handler, sellerID)

	prov, city, searchRev := readListingOriginForSale(t, tdb, ctx, activeFS)
	assert.Equal(t, "34", prov, "non-primary address writes must not touch the mirror")
	assert.Equal(t, "3404", city, "non-primary address writes must not touch the mirror")
	assert.Equal(t, baseSearchRev, searchRev, "unchanged origin must not bump search revision")
}
