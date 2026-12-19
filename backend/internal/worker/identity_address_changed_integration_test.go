//go:build integration

package worker

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	auctionapp "github.com/hishumi/backend/internal/commerce/auction/application"
	for_saleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productRepoImpl "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	addressApp "github.com/hishumi/backend/internal/identity/address/application"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	platformevent "github.com/hishumi/backend/internal/platform/event"
	"github.com/hishumi/backend/internal/platform/events"
	geography "github.com/hishumi/backend/internal/platform/geography"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

func seedAddressLifecycleUser(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO users (id, firebase_uid, email, account_status, email_verified_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), NOW())
	`, userID, "fb-"+userID.String(), userID.String()+"@test.invalid")
	require.NoError(t, err)
}

func seedAddressLifecycleProduct(t *testing.T, pool *pgxpool.Pool, sellerID uuid.UUID, title string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
		VALUES ($1, $2, $3, 'address lifecycle fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())
	`, id, sellerID, title)
	require.NoError(t, err)
	return id
}

func seedAddressLifecycleForSale(
	t *testing.T,
	pool *pgxpool.Pool,
	sellerID, productID uuid.UUID,
	status string,
) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO for_sales (
			id, product_id, seller_id, price_per_unit, status, visibility,
			inventory_model, quantity_available, lifecycle_seq,
			province_id, city_id, created_at, updated_at
		)
		VALUES ($1, $2, $3, 10000, $4, 'public', 'inventory', 1, 0, '99', '9999', NOW(), NOW())
	`, id, productID, sellerID, status)
	require.NoError(t, err)
	return id
}

func seedAddressLifecycleAuction(
	t *testing.T,
	pool *pgxpool.Pool,
	sellerID, productID uuid.UUID,
	status string,
) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO auctions (
			id, seller_id, product_id, start_price, bid_increment,
			start_at, end_at, status, province_id, city_id,
			created_at, updated_at, anti_snipe_extension_seconds
		)
		VALUES ($1, $2, $3, 10000, 1000, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '23 hours',
		        $4, '99', '9999', NOW(), NOW(), 0)
	`, id, sellerID, productID, status)
	require.NoError(t, err)
	return id
}

func readAddressLifecycleOrigin(
	t *testing.T,
	pool *pgxpool.Pool,
	table string,
	id uuid.UUID,
) (provinceID, cityID string, searchRev int64, status string) {
	t.Helper()
	var prov, city *string
	var err error
	switch table {
	case "for_sales":
		err = pool.QueryRow(context.Background(), `
			SELECT province_id, city_id, search_rev, status::text
			FROM for_sales WHERE id = $1
		`, id).Scan(&prov, &city, &searchRev, &status)
	case "auctions":
		err = pool.QueryRow(context.Background(), `
			SELECT province_id, city_id, search_rev, status::text
			FROM auctions WHERE id = $1
		`, id).Scan(&prov, &city, &searchRev, &status)
	default:
		t.Fatalf("unsupported table %q", table)
	}
	require.NoError(t, err)
	if prov != nil {
		provinceID = *prov
	}
	if city != nil {
		cityID = *city
	}
	return provinceID, cityID, searchRev, status
}

func loadIdentityAddressEvents(
	t *testing.T,
	pool *pgxpool.Pool,
	userID uuid.UUID,
) []platformevent.OutboxEvent {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT id, event_type, payload
		FROM outbox
		WHERE aggregate_id = $1 AND event_type = $2
		ORDER BY created_at ASC, id ASC
	`, userID, events.EventIdentityAddressChanged)
	require.NoError(t, err)
	defer rows.Close()

	var out []platformevent.OutboxEvent
	for rows.Next() {
		var event platformevent.OutboxEvent
		require.NoError(t, rows.Scan(&event.ID, &event.EventType, &event.Payload))
		out = append(out, event)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestIdentityAddressChanged_LifecycleProjectionRetryAndIdempotence(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)
	ctx := context.Background()
	pool := tdb.Pool()
	dbConn := db.NewFromPool(pool)

	sellerID := uuid.New()
	seedAddressLifecycleUser(t, pool, sellerID)

	activeFS := seedAddressLifecycleForSale(t, pool, sellerID,
		seedAddressLifecycleProduct(t, pool, sellerID, "Active FS"), "active")
	deferredFS := seedAddressLifecycleForSale(t, pool, sellerID,
		seedAddressLifecycleProduct(t, pool, sellerID, "Deferred FS"), "deferred")
	soldFS := seedAddressLifecycleForSale(t, pool, sellerID,
		seedAddressLifecycleProduct(t, pool, sellerID, "Sold FS"), "sold")
	activeAuction := seedAddressLifecycleAuction(t, pool, sellerID,
		seedAddressLifecycleProduct(t, pool, sellerID, "Active Auction"), "active")
	endedAuction := seedAddressLifecycleAuction(t, pool, sellerID,
		seedAddressLifecycleProduct(t, pool, sellerID, "Ended Auction"), "ended")

	outboxRepository := outboxRepo.NewOutboxRepository(dbConn)
	addressSvc := addressApp.NewAddressService()
	addressSvc.SetLogger(zap.NewNop())
	addressSvc.SetGeographyValidator(geography.NewValidator())
	addressSvc.SetOutbox(outboxRepository)

	forSaleSvc := for_saleApp.NewForSaleService(for_saleApp.ForSaleServiceDependencies{
		ForSaleRepo: forSaleRepoImpl.NewForSaleRepository(),
		ProductRepo: productRepoImpl.NewProductRepository(),
		ChatRepo:    chatRepo.NewChatRepository(),
	})
	auctionSvc := auctionapp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop())
	handler := NewIdentityAddressChangedHandler(
		dbConn, forSaleSvc, auctionSvc,
		identityquery.NewPostgresReader(dbConn), zap.NewNop(),
	)

	dispatchEvents := func() {
		t.Helper()
		for _, event := range loadIdentityAddressEvents(t, pool, sellerID) {
			require.NoError(t, handler.Handle(ctx, event))
		}
	}

	// 1. Create the first (auto-primary) address: 33/3301.
	var firstAddressID uuid.UUID
	require.NoError(t, dbConn.WithTx(ctx, func(tx db.Tx) error {
		created, err := addressSvc.CreateAddress(ctx, tx, addressApp.CreateAddressInput{
			UserID:        sellerID,
			Nickname:      "Home",
			ProvinceID:    "33",
			CityID:        "3301",
			DistrictID:    "330101",
			VillageID:     "3301012001",
			StreetAddress: "Jl. Private 1",
		})
		if err != nil {
			return err
		}
		firstAddressID = created.ID
		return nil
	}))
	event1 := loadIdentityAddressEvents(t, pool, sellerID)
	require.Len(t, event1, 1, "create must publish identity.address.changed in the same transaction")
	dispatchEvents()

	for _, id := range []uuid.UUID{activeFS, deferredFS} {
		prov, city, _, status := readAddressLifecycleOrigin(t, pool, "for_sales", id)
		require.Equal(t, "33", prov)
		require.Equal(t, "3301", city)
		require.Equal(t, "active", status, "valid primary origin heals deferred For Sale")
	}
	prov, city, _, status := readAddressLifecycleOrigin(t, pool, "auctions", activeAuction)
	require.Equal(t, "33", prov)
	require.Equal(t, "3301", city)
	require.Equal(t, "active", status)
	// Terminal/history rows must not be rewritten by the projection.
	prov, city, _, _ = readAddressLifecycleOrigin(t, pool, "for_sales", soldFS)
	require.Equal(t, "99", prov)
	require.Equal(t, "9999", city)
	prov, city, _, _ = readAddressLifecycleOrigin(t, pool, "auctions", endedAuction)
	require.Equal(t, "99", prov)
	require.Equal(t, "9999", city)

	// 2. Update primary geography: 34/3404. A second event must be persisted
	// (not dropped by the outbox idempotency conflict) and projected.
	require.NoError(t, dbConn.WithTx(ctx, func(tx db.Tx) error {
		_, err := addressSvc.UpdateAddress(ctx, tx, addressApp.UpdateAddressInput{
			AddressID:     firstAddressID,
			UserID:        sellerID,
			Nickname:      "Home",
			ProvinceID:    "34",
			CityID:        "3404",
			DistrictID:    "340401",
			VillageID:     "3404012001",
			StreetAddress: "Jl. Private 1",
		})
		return err
	}))
	event2 := loadIdentityAddressEvents(t, pool, sellerID)
	require.Len(t, event2, 2, "each address mutation must persist its own outbox event")
	require.NotEqual(t, event2[0].ID, event2[1].ID)
	dispatchEvents()
	prov, city, baseSearchRev, _ := readAddressLifecycleOrigin(t, pool, "for_sales", activeFS)
	require.Equal(t, "34", prov)
	require.Equal(t, "3404", city)
	prov, city, _, _ = readAddressLifecycleOrigin(t, pool, "auctions", activeAuction)
	require.Equal(t, "34", prov)
	require.Equal(t, "3404", city)

	// 3. A non-primary address mutation emits an event but must not churn the
	// Commerce projection; replaying it is a no-op.
	var secondAddressID uuid.UUID
	require.NoError(t, dbConn.WithTx(ctx, func(tx db.Tx) error {
		created, err := addressSvc.CreateAddress(ctx, tx, addressApp.CreateAddressInput{
			UserID:        sellerID,
			Nickname:      "Office",
			ProvinceID:    "31",
			CityID:        "3171",
			DistrictID:    "317101",
			VillageID:     "3171011001",
			StreetAddress: "Jl. Office 2",
		})
		if err != nil {
			return err
		}
		secondAddressID = created.ID
		return nil
	}))
	event3 := loadIdentityAddressEvents(t, pool, sellerID)
	require.Len(t, event3, 3)
	dispatchEvents()
	prov, city, searchRev, _ := readAddressLifecycleOrigin(t, pool, "for_sales", activeFS)
	require.Equal(t, "34", prov)
	require.Equal(t, "3404", city)
	require.Equal(t, baseSearchRev, searchRev, "unchanged origin must not bump search revision")

	// 4. Switch primary to the second address: 31/3171.
	require.NoError(t, dbConn.WithTx(ctx, func(tx db.Tx) error {
		return addressSvc.SetPrimary(ctx, tx, secondAddressID, sellerID)
	}))
	event4 := loadIdentityAddressEvents(t, pool, sellerID)
	require.Len(t, event4, 4)
	dispatchEvents()
	prov, city, searchRev, _ = readAddressLifecycleOrigin(t, pool, "for_sales", activeFS)
	require.Equal(t, "31", prov)
	require.Equal(t, "3171", city)
	prov, city, _, _ = readAddressLifecycleOrigin(t, pool, "auctions", activeAuction)
	require.Equal(t, "31", prov)
	require.Equal(t, "3171", city)

	// 5. Retry + stale/out-of-order redelivery: replay the oldest event after
	// the state moved on. The handler re-reads current Identity state, so it
	// converges on 31/3171 rather than regressing to event1's 33/3301.
	require.NoError(t, handler.Handle(ctx, event1[0]))
	require.NoError(t, handler.Handle(ctx, event4[3]))
	prov, city, retrySearchRev, _ := readAddressLifecycleOrigin(t, pool, "for_sales", activeFS)
	require.Equal(t, "31", prov)
	require.Equal(t, "3171", city)
	require.Equal(t, searchRev, retrySearchRev, "duplicate/stale retries must be no-op projections")
	prov, city, _, _ = readAddressLifecycleOrigin(t, pool, "auctions", activeAuction)
	require.Equal(t, "31", prov)
	require.Equal(t, "3171", city)

	// 6. Historical/non-active rows remain untouched across the whole sequence.
	prov, city, _, _ = readAddressLifecycleOrigin(t, pool, "for_sales", soldFS)
	require.Equal(t, "99", prov)
	require.Equal(t, "9999", city)
	prov, city, _, _ = readAddressLifecycleOrigin(t, pool, "auctions", endedAuction)
	require.Equal(t, "99", prov)
	require.Equal(t, "9999", city)
}
