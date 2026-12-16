//go:build integration

package shared

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	addressEntity "github.com/hishumi/backend/internal/identity/address/entity"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// GEO-2 trigger contract: the addresses trigger mirrors the primary address
// onto ACTIVE listings only. Terminal rows keep their stamped geo on both the
// copy branch (primary change) and the clear branch (primary lost).

func seedTriggerSeller(t *testing.T, tdb *testdb.TestDB, ctx context.Context) uuid.UUID {
	t.Helper()
	sellerID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO users (id, firebase_uid, email, account_status, email_verified_at, created_at, updated_at)
		VALUES ($1, $2, $3, 'active', NOW(), NOW(), NOW())
	`, sellerID, "fb-"+sellerID.String(), sellerID.String()+"@test.invalid")
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		INSERT INTO seller_profiles (user_id, store_name, created_at, updated_at)
		VALUES ($1, 'Toko Mirror', NOW(), NOW())
	`, sellerID)
	require.NoError(t, err)
	return sellerID
}

func seedTriggerAddress(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID uuid.UUID) {
	t.Helper()
	addr, err := addressEntity.NewAddress(
		sellerID, "Home",
		"34", "Daerah Istimewa Yogyakarta",
		"3404", "Kabupaten Sleman",
		"340401", "Gamping",
		"3404012001", "Balecatur",
		"Jl. Mirror 1", "55200",
		nil, nil, "", true, false,
	)
	require.NoError(t, err)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return addressRepoImpl.NewAddressRepository().Create(ctx, tx, addr)
	}))
}

func seedTriggerProduct(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
		VALUES ($1, $2, 'Mirror', 'trigger fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())
	`, productID, sellerID)
	require.NoError(t, err)
	return productID
}

func seedTriggerForSale(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID, productID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, lifecycle_seq, province_id, city_id, created_at, updated_at)
		VALUES ($1, $2, $3, 10000, $4, 'public', 'inventory', 1, 0, '31', '3171', NOW(), NOW())
	`, id, productID, sellerID, status)
	require.NoError(t, err)
	return id
}

func seedTriggerAuction(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID, productID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, province_id, city_id, created_at, updated_at, anti_snipe_extension_seconds)
		VALUES ($1, $2, $3, 10000, 1000, NOW() - INTERVAL '1 hour', NOW() + INTERVAL '23 hours', $4, '31', '3171', NOW(), NOW(), 0)
	`, id, sellerID, productID, status)
	require.NoError(t, err)
	return id
}

func readForSaleGeo(t *testing.T, tdb *testdb.TestDB, ctx context.Context, id uuid.UUID) (string, string) {
	t.Helper()
	var prov, city *string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT province_id, city_id FROM for_sales WHERE id = $1`, id).Scan(&prov, &city))
	if prov == nil || city == nil {
		return "<nil>", "<nil>"
	}
	return *prov, *city
}

func readAuctionGeo(t *testing.T, tdb *testdb.TestDB, ctx context.Context, id uuid.UUID) (string, string) {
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

	sellerID := seedTriggerSeller(t, tdb, ctx)
	seedTriggerAddress(t, tdb, ctx, sellerID)

	activeFS1 := seedTriggerForSale(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "active")
	activeFS2 := seedTriggerForSale(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "active")
	soldFS := seedTriggerForSale(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "sold")
	withdrawnFS := seedTriggerForSale(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "withdrawn")

	scheduledA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "scheduled")
	activeA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "active")
	lapsedA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "lapsed")
	waitingA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "waiting_settlement")
	endedA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "ended")
	cancelledA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "cancelled")

	// Fire the copy branch: primary address moves 34/3404 -> 33/3301.
	_, err := tdb.Pool().Exec(ctx, `
		UPDATE addresses SET province_id = '33', province_name = 'Jawa Tengah',
		city_id = '3301', city_name = 'Kabupaten Cilacap', updated_at = NOW()
		WHERE user_id = $1 AND is_primary = true
	`, sellerID)
	require.NoError(t, err)

	for _, id := range []uuid.UUID{activeFS1, activeFS2} {
		prov, city := readForSaleGeo(t, tdb, ctx, id)
		assert.Equal(t, "33", prov, "active for_sale must follow the primary change")
		assert.Equal(t, "3301", city, "active for_sale must follow the primary change")
	}
	for name, id := range map[string]uuid.UUID{"sold": soldFS, "withdrawn": withdrawnFS} {
		prov, city := readForSaleGeo(t, tdb, ctx, id)
		assert.Equal(t, "31", prov, "%s for_sale must preserve its stamped geo", name)
		assert.Equal(t, "3171", city, "%s for_sale must preserve its stamped geo", name)
	}

	for name, id := range map[string]uuid.UUID{"scheduled": scheduledA, "active": activeA, "lapsed": lapsedA} {
		prov, city := readAuctionGeo(t, tdb, ctx, id)
		assert.Equal(t, "33", prov, "%s auction must follow the primary change", name)
		assert.Equal(t, "3301", city, "%s auction must follow the primary change", name)
	}
	for name, id := range map[string]uuid.UUID{"waiting_settlement": waitingA, "ended": endedA, "cancelled": cancelledA} {
		prov, city := readAuctionGeo(t, tdb, ctx, id)
		assert.Equal(t, "31", prov, "%s auction must preserve its stamped geo", name)
		assert.Equal(t, "3171", city, "%s auction must preserve its stamped geo", name)
	}
}

func TestIntegration_PrimaryLoss_ClearsActiveListingsOnly(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedTriggerSeller(t, tdb, ctx)
	seedTriggerAddress(t, tdb, ctx, sellerID)

	activeFS := seedTriggerForSale(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "active")
	soldFS := seedTriggerForSale(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "sold")
	activeA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "active")
	endedA := seedTriggerAuction(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "ended")

	// Fire the clear branch: primary loses checkout eligibility.
	_, err := tdb.Pool().Exec(ctx, `
		UPDATE addresses SET is_available_for_checkout = false, updated_at = NOW()
		WHERE user_id = $1 AND is_primary = true
	`, sellerID)
	require.NoError(t, err)

	prov, city := readForSaleGeo(t, tdb, ctx, activeFS)
	assert.Equal(t, "<nil>", prov, "active for_sale must be fail-closed to NULL on primary loss")
	assert.Equal(t, "<nil>", city, "active for_sale must be fail-closed to NULL on primary loss")
	prov, city = readForSaleGeo(t, tdb, ctx, soldFS)
	assert.Equal(t, "31", prov, "sold for_sale must preserve its stamped geo on primary loss")
	assert.Equal(t, "3171", city, "sold for_sale must preserve its stamped geo on primary loss")

	prov, city = readAuctionGeo(t, tdb, ctx, activeA)
	assert.Equal(t, "<nil>", prov, "active auction must be fail-closed to NULL on primary loss")
	assert.Equal(t, "<nil>", city, "active auction must be fail-closed to NULL on primary loss")
	prov, city = readAuctionGeo(t, tdb, ctx, endedA)
	assert.Equal(t, "31", prov, "ended auction must preserve its stamped geo on primary loss")
	assert.Equal(t, "3171", city, "ended auction must preserve its stamped geo on primary loss")
}

func TestIntegration_NonPrimaryAddressWrite_DoesNotTouchListings(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedTriggerSeller(t, tdb, ctx)
	seedTriggerAddress(t, tdb, ctx, sellerID)
	activeFS := seedTriggerForSale(t, tdb, ctx, sellerID, seedTriggerProduct(t, tdb, ctx, sellerID), "active")

	// A non-primary address write must not fire the mirror.
	_, err := tdb.Pool().Exec(ctx, `
		INSERT INTO addresses (user_id, nickname, province_id, province_name, city_id, city_name,
			district_id, district_name, village_id, village_name, street_address, postal_code,
			is_primary, is_available_for_checkout, created_at, updated_at)
		VALUES ($1, 'Second', '33', 'Jawa Tengah', '3301', 'Kabupaten Cilacap',
			'330101', 'Kedungreja', '3301012001', 'Tambakreja', 'Jl. Second 1', '53211',
			false, true, NOW(), NOW())
	`, sellerID)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `
		UPDATE addresses SET nickname = 'Second Renamed', updated_at = NOW()
		WHERE user_id = $1 AND is_primary = false
	`, sellerID)
	require.NoError(t, err)

	prov, city := readForSaleGeo(t, tdb, ctx, activeFS)
	assert.Equal(t, "31", prov, "non-primary address writes must not touch the mirror")
	assert.Equal(t, "3171", city, "non-primary address writes must not touch the mirror")
}
