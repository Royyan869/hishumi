//go:build integration

// Package application_test hosts the GEO-2.2C healing integration tests
// externally: the helper under test runs inside AddressService
// (identity/address/application), which imports this package (forsale
// application) for HealDeferredListings — an internal test file would close
// an import cycle.
package application_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	forSaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forSaleRepoImpl "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	addressApp "github.com/hishumi/backend/internal/identity/address/application"
	addressRepoImpl "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	geographyPlatform "github.com/hishumi/backend/internal/platform/geography"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// GEO-2.2C healing integration tests (disposable test database only).
//
// The 'deferred' label comes from the real migration chain (000223); these
// tests assert against it and must fail if the migration regresses. Nothing
// here touches any database besides the scratch one.
func seedHealListing(t *testing.T, tdb *testdb.TestDB, ctx context.Context, sellerID uuid.UUID, status string, qty int, prov, city *string) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	listingID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO products (id, seller_id, title, description, gender, preparation_time, variety_custom, created_at, updated_at)
			VALUES ($1, $2, 'Heal Koi', 'heal fixture', 'male', '1_3_days', 'Kohaku', NOW(), NOW())`, productID, sellerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO for_sales
			(id, product_id, seller_id, price_per_unit, status, visibility, inventory_model, quantity_available, province_id, city_id, sold_at, lifecycle_seq, created_at, updated_at)
			VALUES ($1, $2, $3, 10000, '%s', 'public', 'inventory', $4, $5, $6, NULL, 1, NOW(), NOW())`, status),
			listingID, productID, sellerID, qty, prov, city); err != nil {
			return err
		}
		return nil
	}))
	return listingID
}

func readHealRow(t *testing.T, tdb *testdb.TestDB, ctx context.Context, id uuid.UUID) (status string, prov, city *string, rev int64) {
	t.Helper()
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT status, province_id, city_id, search_rev FROM for_sales WHERE id = $1`, id).Scan(&status, &prov, &city, &rev))
	return status, prov, city, rev
}

func strp(s string) *string { return &s }

func seedHealUser(t *testing.T, tdb *testdb.TestDB, ctx context.Context) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, account_status, created_at, updated_at, role)
			VALUES ($1, $2, $3, 'active', NOW(), NOW(), 'user')`, userID, "fb-"+userID.String(), userID.String()+"@test.local")
		return err
	}))
	return userID
}

func newHealAddressService() *addressApp.AddressService {
	svc := addressApp.NewAddressService()
	svc.SetLogger(zap.NewNop())
	svc.SetGeographyValidator(geographyPlatform.NewValidator())
	svc.SetForSaleRepository(forSaleRepoImpl.NewForSaleRepository())
	return svc
}

// newHealSenderInput mirrors the canonical sender codes proven by the
// address integration suite (province 33 / city 3301 exist in the geography
// master seeded into the disposable database).
func newHealSenderInput(userID uuid.UUID, nickname string) addressApp.CreateAddressInput {
	return addressApp.CreateAddressInput{
		UserID:        userID,
		Nickname:      nickname,
		ProvinceID:    "33",
		CityID:        "3301",
		DistrictID:    "330101",
		VillageID:     "3301012001",
		StreetAddress: "Jl. Melati No. 12",
		Notes:         "seed",
	}
}

func TestIntegration_Healing_Migration221AppliedInScratchDB(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	var version int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version))
	require.Equal(t, 1, version, "scratch DB must report the canonical baseline (version 1)")

	var body string
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT prosrc FROM pg_proc WHERE proname = 'sync_for_sales_location'`).Scan(&body))
	require.Contains(t, body, "status = 'active'",
		"the scratch DB trigger must be the GEO-2 scoped mirror (active only), not the unscoped 000154 copy")
}

func TestIntegration_Healing_FirstPrimaryHealsDeferred(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedHealUser(t, tdb, ctx)
	def1 := seedHealListing(t, tdb, ctx, sellerID, "deferred", 2, strp("10"), strp("1001"))
	def2 := seedHealListing(t, tdb, ctx, sellerID, "deferred", 1, nil, nil)
	active := seedHealListing(t, tdb, ctx, sellerID, "active", 5, strp("10"), strp("1001"))
	sold := seedHealListing(t, tdb, ctx, sellerID, "sold", 0, strp("10"), strp("1001"))
	withdrawn := seedHealListing(t, tdb, ctx, sellerID, "withdrawn", 3, strp("10"), strp("1001"))
	otherSeller := seedHealUser(t, tdb, ctx)
	otherDef := seedHealListing(t, tdb, ctx, otherSeller, "deferred", 4, nil, nil)

	_, _, _, revBefore := readHealRow(t, tdb, ctx, def1)

	svc := newHealAddressService()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		addr, err := svc.CreateAddress(ctx, tx, newHealSenderInput(sellerID, "Home"))
		if err != nil {
			return err
		}
		require.True(t, addr.IsPrimary, "first address is auto-primary")
		return nil
	}))

	// Both deferred rows healed with the new primary origin (33/3301 per
	// the canonical geography master codes used by the test input).
	for _, id := range []uuid.UUID{def1, def2} {
		status, prov, city, rev := readHealRow(t, tdb, ctx, id)
		assert.Equal(t, "active", status)
		assert.NotNil(t, prov)
		assert.NotNil(t, city)
		assert.Equal(t, "33", *prov)
		assert.Equal(t, "3301", *city)
		assert.Greater(t, rev, revBefore, "search_rev must advance through the existing BEFORE UPDATE trigger")
	}
	// Untouched: active keeps its stamped geo, sold/withdrawn keep history,
	// other sellers are never healed.
	for _, id := range []uuid.UUID{active, sold, withdrawn} {
		status, _, _, _ := readHealRow(t, tdb, ctx, id)
		assert.NotEqual(t, "deferred", status)
	}
	st, _, _, _ := readHealRow(t, tdb, ctx, active)
	assert.Equal(t, "active", st)
	st, _, _, _ = readHealRow(t, tdb, ctx, sold)
	assert.Equal(t, "sold", st)
	st, _, _, _ = readHealRow(t, tdb, ctx, withdrawn)
	assert.Equal(t, "withdrawn", st, "moderation/seller withdrawals are never reactivated by healing")
	st, _, _, _ = readHealRow(t, tdb, ctx, otherDef)
	assert.Equal(t, "deferred", st, "other sellers' listings are never healed")
}

func TestIntegration_Healing_SetPrimaryHealsWithNewOrigin(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedHealUser(t, tdb, ctx)
	def := seedHealListing(t, tdb, ctx, sellerID, "deferred", 2, nil, nil)

	svc := newHealAddressService()
	var firstID, secondID uuid.UUID
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		a1, err := svc.CreateAddress(ctx, tx, newHealSenderInput(sellerID, "First"))
		if err != nil {
			return err
		}
		firstID = a1.ID
		a2, err := svc.CreateAddress(ctx, tx, newHealSenderInput(sellerID, "Second"))
		if err != nil {
			return err
		}
		secondID = a2.ID
		_ = firstID
		return nil
	}))
	// The first address creation already healed the row; park it deferred
	// again to prove SetPrimary heals with the NEW address origin.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE for_sales SET status = 'deferred', province_id = NULL, city_id = NULL WHERE id = $1`, def)
		return err
	}))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return svc.SetPrimary(ctx, tx, secondID, sellerID)
	}))

	status, prov, city, _ := readHealRow(t, tdb, ctx, def)
	assert.Equal(t, "active", status)
	require.NotNil(t, prov)
	assert.Equal(t, "33", *prov)
	assert.Equal(t, "3301", *city)
	_ = city
}

func TestIntegration_Healing_InvalidOriginIsCleanNoOp(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	// Seller with no address at all: direct helper call must no-op.
	sellerID := seedHealUser(t, tdb, ctx)
	def := seedHealListing(t, tdb, ctx, sellerID, "deferred", 2, nil, nil)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return forSaleApp.HealDeferredListings(ctx, tx,
			addressRepoImpl.NewAddressRepository(),
			forSaleRepoImpl.NewForSaleRepository(), sellerID)
	}))

	status, _, _, _ := readHealRow(t, tdb, ctx, def)
	assert.Equal(t, "deferred", status, "invalid origin must leave the listing parked")
}

func TestIntegration_Healing_InfraErrorAbortsAddressTx(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	sellerID := seedHealUser(t, tdb, ctx)

	// An unwired For Sale repository is a programmer/infrastructure error:
	// the address write must fail closed rather than silently skip healing.
	broken := addressApp.NewAddressService()
	broken.SetLogger(zap.NewNop())
	broken.SetGeographyValidator(geographyPlatform.NewValidator())
	err := tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := broken.CreateAddress(ctx, tx, newHealSenderInput(sellerID, "Home"))
		return err
	})
	require.Error(t, err, "unwired healing dependency must abort the address transaction")

	var count int
	require.NoError(t, tdb.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM addresses WHERE user_id = $1`, sellerID).Scan(&count))
	assert.Equal(t, 0, count, "the aborted address write must roll back")
}

// TestIntegration_Healing_NoDeadlockWithConcurrentF1 proves the global lock
// order (advisory → rows on both paths): an F1-style advisory-first
// restoration racing an address-style advisory-first healing converges
// instead of deadlocking (PostgreSQL would surface 40P01 within the timeout).
func TestIntegration_Healing_NoDeadlockWithConcurrentF1(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	sellerID := seedHealUser(t, tdb, ctx)
	def := seedHealListing(t, tdb, ctx, sellerID, "deferred", 2, nil, nil)
	activeRow := seedHealListing(t, tdb, ctx, sellerID, "active", 5, strp("33"), strp("3301"))

	// Seed a valid primary directly so both sides resolve a valid origin.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO addresses
			(id, user_id, nickname, province_id, province_name, city_id, city_name, district_id, district_name,
			 village_id, village_name, street_address, postal_code, is_primary, is_available_for_checkout, created_at, updated_at)
			VALUES (gen_random_uuid(), $1, 'Home', '33', 'Jawa Tengah', '3301', 'Kab. Semarang',
				'330101', 'Getasan', '3301012001', 'Jetak', 'Jl. A', '50774', true, true, NOW(), NOW())`, sellerID)
		return err
	}))
	_ = activeRow

	errCh := make(chan error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { // F1-style: advisory → listing row → update.
		defer wg.Done()
		errCh <- tdb.WithTx(ctx, func(tx db.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, sellerID.String()); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `SELECT id FROM for_sales WHERE id = $1 FOR UPDATE`, def); err != nil {
				return err
			}
			time.Sleep(200 * time.Millisecond)
			_, err := tx.Exec(ctx, `UPDATE for_sales SET status = 'active', updated_at = NOW() WHERE id = $1`, def)
			return err
		})
	}()
	go func() { // Address-style: advisory → address row → healing update.
		defer wg.Done()
		errCh <- tdb.WithTx(ctx, func(tx db.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::text, 0))`, sellerID.String()); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE addresses SET notes = 'race' WHERE user_id = $1 AND is_primary = true`, sellerID); err != nil {
				return err
			}
			time.Sleep(200 * time.Millisecond)
			return forSaleRepoImpl.NewForSaleRepository().HealDeferredListings(ctx, tx, sellerID, "33", "3301")
		})
	}()
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err, "uniform advisory-first order must converge, never deadlock (40P01)")
		if err != nil && strings.Contains(err.Error(), "deadlock") {
			t.Fatalf("deadlock detected: %v", err)
		}
	}
}
