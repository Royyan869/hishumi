//go:build integration

package tests

// Stage 6B — Product public availability convergence.
//
// Real Postgres runtime proof that:
//   1. a sold-out (qty=1) FPS disappears from public catalog/search/seller-
//      page discovery but stays visible in owner inventory;
//   2. a multi-quantity FPS stays discoverable while quantity_available > 0
//      and disappears at 0;
//   3. the public seller-scoped browse (GetPublicBySellerID) returns only
//      active + in-stock surfaces — never sold/withdrawn;
//   4. default auction browse returns only public discovery states
//      (scheduled/active) and explicit-status filters stay owner-safe at the
//      handler boundary;
//   5. discovery search enforces quantity>0 for FPS and excludes non-public
//      auction states;
//   6. a Product cannot receive a second ForSale surface after its first
//      surface exists.

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionhttp "github.com/hishumi/backend/internal/commerce/auction/delivery/http"
	auctionEntity "github.com/hishumi/backend/internal/commerce/auction/entity"
	auctioninfra "github.com/hishumi/backend/internal/commerce/auction/infrastructure/repository"
	fpsApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	fpshttp "github.com/hishumi/backend/internal/commerce/forsale/delivery/http"
	fpsEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	fpsinfra "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
	"go.uber.org/zap"
)

func seedStage6BUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), 'active', NOW(), NOW())
		`, userID, "fb-"+userID.String(), userID.String()+"@stage6b.invalid")
		return err
	}))
	// Active market authority: since the Oct 2026 read-side hide, browse
	// queries exclude listings whose seller has no live subscription
	// interval — so every stage-6b fixture seller holds one (a test that
	// needs an expired seller flips it explicitly). payment_id is NOT NULL
	// in the canonical schema (no FK) — a synthetic reference matches the
	// sibling fixture pattern in role_checker_db_integration_test.go.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO seller_subscriptions (id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
			VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '365 days', 365, 0, 'IDR', $3, NOW(), NOW())
		`, uuid.New(), userID, uuid.New())
		return err
	}))
	return userID
}

func seedStage6BProduct(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	productID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, created_at, updated_at)
			VALUES ($1, $2, 'Stage6B Koi', 'desc', '[]'::jsonb, 'Kohaku', 'unknown', '1_3_days', NOW(), NOW())
		`, productID, sellerID)
		return err
	}))
	return productID
}

func seedStage6BFPS(t *testing.T, ctx context.Context, tdb *testdb.TestDB, productID, sellerID uuid.UUID, status string, qty int, published bool) uuid.UUID {
	t.Helper()
	saleID := uuid.New()
	var publishedAt interface{}
	if published {
		publishedAt = "NOW()"
	} else {
		publishedAt = nil
	}
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, negotiation_enabled, status, published_at, quantity_available, created_at, updated_at,
			inventory_model)
			VALUES ($1, $2, $3, 100000, false, $4, `+pubExpr(publishedAt)+`, $5, NOW(), NOW(),
			'inventory')
		`, saleID, productID, sellerID, status, qty)
		return err
	}))
	return saleID
}

func pubExpr(v interface{}) string {
	if v == nil {
		return "NULL"
	}
	return "NOW()"
}

func seedStage6BAuction(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID, status string) uuid.UUID {
	t.Helper()
	productID := seedStage6BProduct(t, ctx, tdb, sellerID)
	auctionID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO auctions (id, seller_id, product_id,
				start_price, bid_increment, buy_now_price, start_at, end_at, current_bid, status, created_at, updated_at)
			VALUES ($1, $2, $3, 10000, 1000, NULL, NOW(), NOW() + INTERVAL '24 hours', NULL, $4, NOW(), NOW())
		`, auctionID, sellerID, productID, status)
		return err
	}))
	return auctionID
}

func stage6bFPSSet(t *testing.T, ctx context.Context, tdb *testdb.TestDB, saleID uuid.UUID) (qty int, status string) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		return tx.QueryRow(ctx, `SELECT quantity_available, status FROM for_sales WHERE id = $1`, saleID).
			Scan(&qty, &status)
	}))
	return qty, status
}

func TestStage6B_FPS_SoldOut_HiddenFromPublicDiscovery_VisibleInSellerInventory(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedStage6BUser(t, ctx, tdb)
	product := seedStage6BProduct(t, ctx, tdb, seller)
	sale := seedStage6BFPS(t, ctx, tdb, product, seller, "active", 1, true)
	// Snapshot the Search candidates NOW: the fixture engine then behaves
	// like a stale index document, so every later visibility flip must
	// come from PostgreSQL re-validation inside SearchForSales.
	searchCandidates := forSaleCandidatesFromDB(t, ctx, tdb, sale)

	repo := fpsinfra.NewForSaleRepository()

	// Active qty=1 must be discoverable.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetPublic(ctx, tx, 20, 0)
		require.NoError(t, err)
		require.Contains(t, saleIDs(got), sale, "active qty=1 must be in public catalog")

		got, err = repo.GetPublicBySellerID(ctx, tx, seller, 20, 0)
		require.NoError(t, err)
		require.Contains(t, saleIDs(got), sale, "active qty=1 must be on public seller page")
		return nil
	}))
	require.Contains(t, previewSaleIDs(searchForSalesFixture(t, ctx, tdb, searchCandidates)), sale,
		"active qty=1 must be in search")

	// Sell out: ReduceQuantity to 0 flips sold.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		l, err := repo.GetForUpdate(ctx, tx, sale)
		if err != nil {
			return err
		}
		if err := l.ReduceQuantity(1); err != nil {
			return err
		}
		return repo.UpdateStock(ctx, tx, l)
	}))
	qty, status := stage6bFPSSet(t, ctx, tdb, sale)
	require.Equal(t, 0, qty)
	require.Equal(t, string(fpsEntity.ForSaleStatusSold), status)

	// Sold-out must disappear from public discovery.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetPublic(ctx, tx, 20, 0)
		require.NoError(t, err)
		require.NotContains(t, saleIDs(got), sale, "sold-out must vanish from public catalog")

		got, err = repo.GetPublicBySellerID(ctx, tx, seller, 20, 0)
		require.NoError(t, err)
		require.NotContains(t, saleIDs(got), sale, "sold-out must vanish from public seller page")
		return nil
	}))
	require.NotContains(t, previewSaleIDs(searchForSalesFixture(t, ctx, tdb, searchCandidates)), sale,
		"sold-out must vanish from search (stale candidate rejected by database validation)")

	// Sold-out must remain visible to the owning seller (inventory authority).
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetBySellerIDPaginated(ctx, tx, seller, 20, 0, false)
		require.NoError(t, err)
		require.Contains(t, saleIDs(got), sale, "sold-out must remain in owner inventory")
		return nil
	}))
}

func TestStage6B_FPS_MultiQty_DiscoverableWhileStockRemains(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedStage6BUser(t, ctx, tdb)
	product := seedStage6BProduct(t, ctx, tdb, seller)
	sale := seedStage6BFPS(t, ctx, tdb, product, seller, "active", 3, true)
	// Snapshot before stock mutations — the fixture engine then serves a
	// stale candidate and availability must flip via database validation.
	searchCandidates := forSaleCandidatesFromDB(t, ctx, tdb, sale)

	repo := fpsinfra.NewForSaleRepository()

	visible := func(want bool) {
		t.Helper()
		require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
			got, err := repo.GetPublic(ctx, tx, 20, 0)
			require.NoError(t, err)
			s := saleIDs(got)
			if want {
				require.Contains(t, s, sale, "qty>0 must be in catalog")
			} else {
				require.NotContains(t, s, sale, "qty=0 must vanish from catalog")
			}
			return nil
		}))
		inSearch := previewSaleIDs(searchForSalesFixture(t, ctx, tdb, searchCandidates))
		if want {
			require.Contains(t, inSearch, sale, "qty>0 must be in search")
		} else {
			require.NotContains(t, inSearch, sale, "qty=0 must vanish from search")
		}
	}

	visible(true)

	// Sell 2 of 3 — still discoverable.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		l, err := repo.GetForUpdate(ctx, tx, sale)
		if err != nil {
			return err
		}
		if err := l.ReduceQuantity(2); err != nil {
			return err
		}
		return repo.UpdateStock(ctx, tx, l)
	}))
	visible(true)

	// Sell last unit — quantity 0, gone from discovery.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		l, err := repo.GetForUpdate(ctx, tx, sale)
		if err != nil {
			return err
		}
		if err := l.ReduceQuantity(1); err != nil {
			return err
		}
		return repo.UpdateStock(ctx, tx, l)
	}))
	qty, status := stage6bFPSSet(t, ctx, tdb, sale)
	require.Equal(t, 0, qty)
	require.Equal(t, string(fpsEntity.ForSaleStatusSold), status)
	visible(false)
}

func TestStage6B_PublicDiscovery_ExcludesPrivateAndCountsMatch(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	seller := seedStage6BUser(t, ctx, tdb)
	product := seedStage6BProduct(t, ctx, tdb, seller)
	sale := seedStage6BFPS(t, ctx, tdb, product, seller, "active", 2, true)
	repo := fpsinfra.NewForSaleRepository()
	recipient := seedStage6BUser(t, ctx, tdb)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE for_sales SET visibility = 'private', recipient_buyer_id = $2 WHERE id = $1`, sale, recipient); err != nil {
			return err
		}
		got, err := repo.GetPublic(ctx, tx, 20, 0)
		if err != nil {
			return err
		}
		require.NotContains(t, saleIDs(got), sale, "private listing must not enter public catalogue")
		count, err := repo.CountPublic(ctx, tx)
		if err != nil {
			return err
		}
		require.Equal(t, 0, count, "catalogue count must use the same visibility predicate")
		got, err = repo.GetPublicBySellerID(ctx, tx, seller, 20, 0)
		if err != nil {
			return err
		}
		require.NotContains(t, saleIDs(got), sale, "private listing must not enter public seller showcase")
		count, err = repo.CountPublicBySellerID(ctx, tx, seller)
		if err != nil {
			return err
		}
		require.Equal(t, 0, count, "seller showcase count must use the same visibility predicate")
		return nil
	}))
}

func TestStage6B_ForSalePublicDiscoveryUsesCanonicalPredicate(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	validSeller := seedStage6BUser(t, ctx, tdb)
	privateSeller := seedStage6BUser(t, ctx, tdb)
	inactiveSeller := seedStage6BUser(t, ctx, tdb)
	deletedSeller := seedStage6BUser(t, ctx, tdb)
	lapsedSeller := seedStage6BUser(t, ctx, tdb)
	recipient := seedStage6BUser(t, ctx, tdb)

	valid := seedStage6BFPS(t, ctx, tdb, seedStage6BProduct(t, ctx, tdb, validSeller), validSeller, "active", 1, true)
	private := seedStage6BFPS(t, ctx, tdb, seedStage6BProduct(t, ctx, tdb, privateSeller), privateSeller, "active", 1, true)
	inactive := seedStage6BFPS(t, ctx, tdb, seedStage6BProduct(t, ctx, tdb, validSeller), validSeller, "sold", 1, true)
	zeroStock := seedStage6BFPS(t, ctx, tdb, seedStage6BProduct(t, ctx, tdb, validSeller), validSeller, "active", 0, true)
	inactiveAccount := seedStage6BFPS(t, ctx, tdb, seedStage6BProduct(t, ctx, tdb, inactiveSeller), inactiveSeller, "active", 1, true)
	deletedAccount := seedStage6BFPS(t, ctx, tdb, seedStage6BProduct(t, ctx, tdb, deletedSeller), deletedSeller, "active", 1, true)
	noMarketAuthority := seedStage6BFPS(t, ctx, tdb, seedStage6BProduct(t, ctx, tdb, lapsedSeller), lapsedSeller, "active", 1, true)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		// Search requires a public location; keep this independent location
		// gate satisfied for the otherwise-valid listing.
		if _, err := tx.Exec(ctx, `UPDATE for_sales SET province_id='31', city_id='3171' WHERE id=$1`, valid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, private, recipient); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET account_status='suspended' WHERE id=$1`, inactiveSeller); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET deleted_at=NOW() WHERE id=$1`, deletedSeller); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM seller_subscriptions WHERE user_id=$1`, lapsedSeller)
		return err
	}))

	repo := fpsinfra.NewForSaleRepository()
	allIDs := []uuid.UUID{valid, private, inactive, zeroStock, inactiveAccount, deletedAccount, noMarketAuthority}
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		browse, err := repo.GetPublic(ctx, tx, 100, 0)
		if err != nil {
			return err
		}
		require.Equal(t, []uuid.UUID{valid}, saleIDs(browse), "marketplace uses the complete canonical predicate")
		count, err := repo.CountPublic(ctx, tx)
		if err != nil {
			return err
		}
		require.Equal(t, 1, count)

		profile, err := repo.GetPublicBySellerID(ctx, tx, validSeller, 100, 0)
		if err != nil {
			return err
		}
		require.Equal(t, []uuid.UUID{valid}, saleIDs(profile), "public seller showcase shares the marketplace predicate")
		for _, seller := range []uuid.UUID{privateSeller, inactiveSeller, deletedSeller, lapsedSeller} {
			profile, err = repo.GetPublicBySellerID(ctx, tx, seller, 100, 0)
			if err != nil {
				return err
			}
			require.Empty(t, profile, "seller profile must hide listings when its only listing or seller fails a gate")
		}
		return nil
	}))

	candidates := forSaleCandidatesFromDB(t, ctx, tdb, allIDs...)
	previews := searchForSalesFixture(t, ctx, tdb, candidates)
	require.Equal(t, []uuid.UUID{valid}, previewSaleIDs(previews), "public search must revalidate every canonical gate in PostgreSQL")
}

func TestStage6B_GetPublicBySellerID_OnlyActiveInStock(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedStage6BUser(t, ctx, tdb)

	prodA := seedStage6BProduct(t, ctx, tdb, seller)
	prodB := seedStage6BProduct(t, ctx, tdb, seller)
	prodC := seedStage6BProduct(t, ctx, tdb, seller)
	prodD := seedStage6BProduct(t, ctx, tdb, seller)
	prodE := seedStage6BProduct(t, ctx, tdb, seller)

	saleDraft := seedStage6BFPS(t, ctx, tdb, prodA, seller, "sold", 1, true)
	saleActive := seedStage6BFPS(t, ctx, tdb, prodB, seller, "active", 2, true)
	saleActiveZero := seedStage6BFPS(t, ctx, tdb, prodC, seller, "active", 0, true) // drift case
	saleSold := seedStage6BFPS(t, ctx, tdb, prodD, seller, "sold", 0, true)
	saleWithdrawn := seedStage6BFPS(t, ctx, tdb, prodE, seller, "withdrawn", 1, false)

	repo := fpsinfra.NewForSaleRepository()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		got, err := repo.GetPublicBySellerID(ctx, tx, seller, 20, 0)
		require.NoError(t, err)
		ids := saleIDs(got)
		require.Len(t, ids, 1, "only the active in-stock surface may survive the public seller page")
		require.Contains(t, ids, saleActive)
		require.NotContains(t, ids, saleDraft)
		require.NotContains(t, ids, saleActiveZero)
		require.NotContains(t, ids, saleSold)
		require.NotContains(t, ids, saleWithdrawn)
		return nil
	}))
}

func TestStage6B_AuctionBrowse_DefaultOnlyPublicStates(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedStage6BUser(t, ctx, tdb)

	scheduled := seedStage6BAuction(t, ctx, tdb, seller, "scheduled")
	active := seedStage6BAuction(t, ctx, tdb, seller, "active")
	waiting := seedStage6BAuction(t, ctx, tdb, seller, "waiting_settlement")
	ended := seedStage6BAuction(t, ctx, tdb, seller, "ended")
	cancelled := seedStage6BAuction(t, ctx, tdb, seller, "cancelled")
	lapsed := seedStage6BAuction(t, ctx, tdb, seller, "lapsed")

	repo := auctioninfra.NewAuctionRepository()

	// Default browse: only scheduled + active.
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		auctions, err := repo.List(ctx, tx, auctioninfra.AuctionFilter{})
		require.NoError(t, err)
		ids := auctionIDs(auctions)
		require.Contains(t, ids, scheduled)
		require.Contains(t, ids, active)
		require.NotContains(t, ids, waiting)
		require.NotContains(t, ids, ended)
		require.NotContains(t, ids, cancelled)
		// A lapsed auction never went live and stays out of anonymous browse.
		require.NotContains(t, ids, lapsed)
		return nil
	}))

	// Explicit status filter still functions (service-level owner scoping is
	// enforced at the handler boundary for non-public states).
	st := auctionEntity.StatusActive
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		auctions, err := repo.List(ctx, tx, auctioninfra.AuctionFilter{Status: &st})
		require.NoError(t, err)
		require.Contains(t, auctionIDs(auctions), active)
		return nil
	}))
}

func TestStage6B_FPSBrowse_AnonymousSellerFilter_PublicOnly(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedStage6BUser(t, ctx, tdb)
	prodDraft := seedStage6BProduct(t, ctx, tdb, seller)
	prodActive := seedStage6BProduct(t, ctx, tdb, seller)
	prodSold := seedStage6BProduct(t, ctx, tdb, seller)
	saleDraft := seedStage6BFPS(t, ctx, tdb, prodDraft, seller, "sold", 1, true)
	saleActive := seedStage6BFPS(t, ctx, tdb, prodActive, seller, "active", 2, true)
	saleSold := seedStage6BFPS(t, ctx, tdb, prodSold, seller, "sold", 0, true)

	handler := fpshttp.NewForSaleHandler(
		fpsApp.NewForSaleService(fpsApp.ForSaleServiceDependencies{ForSaleRepo: forsaleRepo.NewForSaleRepository(), ProductRepo: productRepo.NewProductRepository(), ChatRepo: chatRepo.NewChatRepository()}),
		db.NewFromPool(tdb.Pool()),
		zap.NewNop(),
		nil,
		nil,
		nil,
	)

	// Anonymous seller-filter browse must only expose active + in-stock.
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/for-sale?seller_id="+seller.String(), nil)
	handler.ListForSales(c)
	require.Equal(t, 200, w.Code)
	forSaleIDs := parseFPSBrowseIDs(t, w.Body.String())
	require.Contains(t, forSaleIDs, saleActive, "anonymous seller page must show active in-stock")
	require.NotContains(t, forSaleIDs, saleDraft, "anonymous seller page must NOT expose non-active surfaces")
	require.NotContains(t, forSaleIDs, saleSold, "anonymous seller page must NOT expose sold-out")

	// Same caller as owner: full inventory (active + sold).
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/for-sale?seller_id="+seller.String(), nil)
	c.Set("user_id", seller)
	handler.ListForSales(c)
	require.Equal(t, 200, w.Code)
	forSaleIDs = parseFPSBrowseIDs(t, w.Body.String())
	require.Contains(t, forSaleIDs, saleActive, "owner inventory must show active")
	require.Contains(t, forSaleIDs, saleDraft, "owner inventory must show its own non-active surfaces")
	require.Contains(t, forSaleIDs, saleSold, "owner inventory must show sold-out")
}

func TestStage6B_AuctionBrowse_AnonymousRestricted_OwnerStatusScoped(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedStage6BUser(t, ctx, tdb)
	auctionDraft := seedStage6BAuction(t, ctx, tdb, seller, "cancelled")
	auctionActive := seedStage6BAuction(t, ctx, tdb, seller, "active")

	handler := auctionhttp.NewAuctionHandler(
		auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop()),
		nil,
		nil,
		db.NewFromPool(tdb.Pool()),
		zap.NewNop(),
		nil,
	)

	// Anonymous default browse: public states only.
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/auctions", nil)
	handler.ListAuctions(c)
	require.Equal(t, 200, w.Code)
	ids := parseAuctionBrowseIDs(t, w.Body.String())
	require.Contains(t, ids, auctionActive, "anonymous browse must show active auction")
	require.NotContains(t, ids, auctionDraft, "anonymous browse must NOT show non-public auction")

	// Anonymous status=cancelled must be rejected as empty (non-public state).
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/auctions?status=cancelled", nil)
	handler.ListAuctions(c)
	require.Equal(t, 200, w.Code)
	ids = parseAuctionBrowseIDs(t, w.Body.String())
	require.Empty(t, ids, "anonymous status=cancelled must return empty")

	// Owner with seller filter + status=cancelled: own history visible.
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/auctions?status=cancelled&seller_id="+seller.String(), nil)
	c.Set("user_id", seller)
	handler.ListAuctions(c)
	require.Equal(t, 200, w.Code)
	ids = parseAuctionBrowseIDs(t, w.Body.String())
	require.Contains(t, ids, auctionDraft, "owner status=cancelled must list own history")

	// NON-OWNER viewer with seller filter and NO status: public discovery
	// default only (scheduled/active). NEGATIVE PROOF that owner inventory
	// does not widen public browse.
	otherViewer := seedStage6BUser(t, ctx, tdb)
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/auctions?seller_id="+seller.String(), nil)
	c.Set("user_id", otherViewer)
	handler.ListAuctions(c)
	require.Equal(t, 200, w.Code)
	ids = parseAuctionBrowseIDs(t, w.Body.String())
	require.Contains(t, ids, auctionActive, "non-owner seller browse must show active auction")
	require.NotContains(t, ids, auctionDraft, "non-owner seller browse must NOT expose non-public auctions")

	// OWNER with seller filter and NO status: full owner inventory — the
	// seller's own history must be reachable, mirroring the for_sale owner
	// inventory asserted above. This is the seller management surface.
	w = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/auctions?seller_id="+seller.String(), nil)
	c.Set("user_id", seller)
	handler.ListAuctions(c)
	require.Equal(t, 200, w.Code)
	ids = parseAuctionBrowseIDs(t, w.Body.String())
	require.Contains(t, ids, auctionActive, "owner inventory must show active")
	require.Contains(t, ids, auctionDraft, "owner inventory must show own non-public auctions")
}

func TestStage6B_ReuseQuantity_RejectsSecondForSale(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()

	seller := seedStage6BUser(t, ctx, tdb)
	product := seedStage6BProduct(t, ctx, tdb, seller)
	repo := fpsinfra.NewForSaleRepository()

	// First surface: qty=10, then 3 units reserved → 7 remaining.
	saleA, err := fpsEntity.NewForSaleSurface(seller, money.New(100000), fpsEntity.InventoryModelInventory, 10, false)
	require.NoError(t, err)
	saleA.ProductID = product
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error { return repo.Create(ctx, tx, saleA) }))
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		l, err := repo.GetForUpdate(ctx, tx, saleA.ID)
		if err != nil {
			return err
		}
		if err := l.ReduceQuantity(3); err != nil {
			return err
		}
		return repo.UpdateStock(ctx, tx, l)
	}))

	// A second ForSale cannot replace the existing stock-owning surface.
	saleB, err := fpsEntity.NewForSaleSurface(seller, money.New(150000), fpsEntity.InventoryModelUnique, 1, false)
	require.NoError(t, err)
	saleB.ProductID = product
	require.Error(t, tdb.WithTx(ctx, func(tx db.Tx) error { return repo.Create(ctx, tx, saleB) }))

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		qtyA, _ := stage6bFPSSetRaw(ctx, tx, saleA.ID)
		require.Equal(t, 7, qtyA, "existing surface keeps its remaining units")
		return nil
	}))
}

func stage6bFPSSetRaw(ctx context.Context, tx db.Tx, saleID uuid.UUID) (int, string) {
	var qty int
	var status string
	if err := tx.QueryRow(ctx, `SELECT quantity_available, status FROM for_sales WHERE id = $1`, saleID).Scan(&qty, &status); err != nil {
		panic(err)
	}
	return qty, status
}

func saleIDs(sales []*fpsEntity.ForSale) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(sales))
	for _, s := range sales {
		if s != nil {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

func auctionIDs(auctions []*auctionEntity.Auction) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(auctions))
	for _, a := range auctions {
		ids = append(ids, a.ID)
	}
	return ids
}

func parseFPSBrowseIDs(t *testing.T, body string) []uuid.UUID {
	t.Helper()
	var env struct {
		Data struct {
			ForSales []struct {
				ID string `json:"id"`
			} `json:"for_sales"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &env))
	ids := make([]uuid.UUID, 0, len(env.Data.ForSales))
	for _, l := range env.Data.ForSales {
		ids = append(ids, uuid.MustParse(l.ID))
	}
	return ids
}

func parseAuctionBrowseIDs(t *testing.T, body string) []uuid.UUID {
	t.Helper()
	var env struct {
		Data struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &env))
	ids := make([]uuid.UUID, 0, len(env.Data.Data))
	for _, a := range env.Data.Data {
		ids = append(ids, uuid.MustParse(a.ID))
	}
	return ids
}
