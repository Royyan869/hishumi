//go:build integration

package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionHttp "github.com/hishumi/backend/internal/commerce/auction/delivery/http"
	forsaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forsaleHttp "github.com/hishumi/backend/internal/commerce/forsale/delivery/http"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	orderEntity "github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/commerce/order/repository"
	productRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingHttp "github.com/hishumi/backend/internal/commerce/shipping/delivery/http"
	shippingInfraRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"go.uber.org/zap"
)

type liveFakeActorResolver struct{ allow bool }

func (f liveFakeActorResolver) ResolveActor(_ context.Context, userID uuid.UUID) (*capabilityEntity.Actor, error) {
	active := "active"
	var ss *string
	if f.allow {
		ss = &active
	}
	return &capabilityEntity.Actor{ID: userID, Role: "user", AccountStatus: "active", EmailVerified: true, SellerStatus: ss}, nil
}

type liveFakeRoleChecker struct{}

func (liveFakeRoleChecker) IsAdmin(_ context.Context, _ uuid.UUID) (bool, error) { return false, nil }
func (liveFakeRoleChecker) IsSeller(_ context.Context, _ uuid.UUID) (bool, error) {
	return true, nil
}
func (liveFakeRoleChecker) HasActiveSellerCapability(_ context.Context, _ uuid.UUID) (bool, error) {
	return true, nil
}
func (liveFakeRoleChecker) HasActiveSellerCapabilityTx(_ context.Context, _ db.Tx, _ uuid.UUID) (bool, error) {
	return true, nil
}

type liveFakeOrderRepo struct{ activeOrders int64 }

func (liveFakeOrderRepo) CreateOrderTx(_ context.Context, _ db.Tx, _ *orderEntity.Order) error {
	return nil
}
func (liveFakeOrderRepo) CreateOrderItemTx(_ context.Context, _ db.Tx, _ *orderEntity.OrderItem) error {
	return nil
}
func (liveFakeOrderRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*orderEntity.Order, error) {
	return nil, nil
}
func (liveFakeOrderRepo) GetForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*orderEntity.Order, error) {
	return nil, nil
}
func (liveFakeOrderRepo) UpdateStatusTx(_ context.Context, _ db.Tx, _ *orderEntity.Order) error {
	return nil
}
func (liveFakeOrderRepo) GetByPricingTokenID(_ context.Context, _ db.Tx, _ uuid.UUID) (*orderEntity.Order, error) {
	return nil, nil
}
func (liveFakeOrderRepo) GetByIdempotencyKey(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*orderEntity.Order, error) {
	return nil, nil
}
func (liveFakeOrderRepo) GetByShippingQuoteID(_ context.Context, _ db.Tx, _ uuid.UUID) (*orderEntity.Order, error) {
	return nil, nil
}
func (liveFakeOrderRepo) GetBlockingOrderByShippingQuoteID(_ context.Context, _ db.Tx, _ uuid.UUID) (*orderEntity.Order, error) {
	return nil, nil
}
func (liveFakeOrderRepo) CountValidOrdersByShippingQuoteID(_ context.Context, _ db.Tx, _ uuid.UUID) (int64, error) {
	return 0, nil
}
func (liveFakeOrderRepo) GetOrderItems(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*orderEntity.OrderItem, error) {
	return nil, nil
}
func (liveFakeOrderRepo) FindOrdersForAutoComplete(_ context.Context, _ db.Tx, _ int) ([]uuid.UUID, error) {
	return nil, nil
}
func (liveFakeOrderRepo) FindOverdueOrdersForCancel(_ context.Context, _ db.Tx, _ int) ([]uuid.UUID, error) {
	return nil, nil
}
func (liveFakeOrderRepo) CreateShippingProofTx(_ context.Context, _ db.Tx, _ *orderEntity.ShippingProof) error {
	return nil
}
func (liveFakeOrderRepo) GetShippingProofsByOrderID(_ context.Context, _ db.Tx, _ uuid.UUID) ([]*orderEntity.ShippingProof, error) {
	return nil, nil
}
func (liveFakeOrderRepo) GetOrderStats(_ context.Context, _ db.Tx, _ uuid.UUID, _ bool) (*repository.OrderStats, error) {
	return &repository.OrderStats{}, nil
}
func (r liveFakeOrderRepo) CountActiveOrdersByProduct(_ context.Context, _ db.Tx, _ uuid.UUID) (int64, error) {
	return r.activeOrders, nil
}
func (liveFakeOrderRepo) CountAnyOrdersByProduct(_ context.Context, _ db.Tx, _ uuid.UUID) (int64, error) {
	return 0, nil
}
func (liveFakeOrderRepo) SumCompletedBuyerFundedBaseTx(_ context.Context, _ db.Tx, _, _ uuid.UUID) (int64, error) {
	return 0, nil
}

// seedLiveKohakuVariety returns the canonical Kohaku master variety id.
// testdb truncates every table except schema_migrations and
// canonical_geographies between tests, so the migration seed cannot be
// assumed present; re-seeding is idempotent by slug.
func seedLiveKohakuVariety(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		INSERT INTO varieties (slug, display_name, sort_order)
		VALUES ('kohaku', 'Kohaku', 1)
		ON CONFLICT (slug) DO UPDATE SET display_name = EXCLUDED.display_name
		RETURNING id
	`).Scan(&id))
	return id
}

func seedLiveUser(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	uid := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id, firebase_uid, email, email_verified_at, account_status, created_at, updated_at) VALUES ($1,$2,$3,NOW(),'active',NOW(),NOW())`, uid, "fb-"+uid.String(), uid.String()+"@test.invalid")
		return err
	}))
	return uid
}

func intPtrLive(v int) *int       { return &v }
func strPtrLive(v string) *string { return &v }

func TestForSale_ActiveImmutable_ZeroOrders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedLiveUser(t, ctx, tdb)
	svc := forsaleApp.NewForSaleService(forsaleApp.ForSaleServiceDependencies{
		ForSaleRepo: forsaleRepo.NewForSaleRepository(),
		ProductRepo: productRepo.NewProductRepository(),
		RoleChecker: liveFakeRoleChecker{},
		ChatRepo:    chatRepo.NewChatRepository(),
	})
	handler := forsaleHttp.NewForSaleHandler(svc, appDB, zap.NewNop(), liveFakeOrderRepo{}, nil, nil)
	productID := uuid.New()
	forSaleID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, size_cm, preparation_time, selling_surface, created_at, updated_at) VALUES ($1, $2, 'live original', 'live desc', '["https://cdn.test/live.jpg"]', 'Kohaku', 'unknown', 30, '1_3_days', 'for_sale', NOW(), NOW())`, productID, seller)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, negotiation_enabled, status, quantity_available, created_at, updated_at,
			inventory_model) VALUES ($1,$2,$3,100000,false,'active',2,NOW(),NOW(),
			'inventory')`, forSaleID, productID, seller)
	require.NoError(t, err)
	created := &forsaleEntity.ForSale{ID: forSaleID, ProductID: productID}
	// Force to active via direct SQL (simulate publish without shipping guard for test)
	_, err = tdb.Pool().Exec(ctx, `UPDATE for_sales SET status='active', published_at=NOW(), updated_at=NOW() WHERE id=$1`, created.ID)
	require.NoError(t, err)
	// Attempt seller edit — should be rejected with LIVE_IMMUTABLE
	body, _ := json.Marshal(map[string]interface{}{"title": "hacked", "price": int64(999999), "media_urls": []string{"https://cdn.test/hacked.jpg"}})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/for-sale/"+created.ID.String(), bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: created.ID.String()}}
	c.Set("user_id", seller)
	handler.UpdateForSale(c)
	require.Equal(t, http.StatusConflict, w.Code)
	require.Contains(t, w.Body.String(), "LIVE_IMMUTABLE")
	// DB unchanged
	var prodTitle string
	var prodMediaRaw []byte
	var fsPrice int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT title, media_urls FROM products WHERE id=$1`, created.ProductID).Scan(&prodTitle, &prodMediaRaw))
	require.Equal(t, "live original", prodTitle)
	require.NotContains(t, string(prodMediaRaw), "hacked")
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT price_per_unit FROM for_sales WHERE id=$1`, created.ID).Scan(&fsPrice))
	require.Equal(t, int64(100000), fsPrice)
}

func TestForSale_ShippingEditableWhenActive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedLiveUser(t, ctx, tdb)

	productID := uuid.New()
	forSaleID := uuid.New()
	varietyID := seedLiveKohakuVariety(t, ctx, tdb)
	// Canonical variety identity: products.variety_id → varieties (000151/000153).
	_, err := tdb.Pool().Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_id, gender, preparation_time, selling_surface, created_at, updated_at) VALUES ($1, $2, 'ship test', 'desc', '["https://cdn.test/a.jpg"]', $3, 'unknown', '1_3_days', 'for_sale', NOW(), NOW())`, productID, seller, varietyID)
	require.NoError(t, err)

	opt1 := uuid.New()
	opt2 := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO shipping_options (id, seller_id, name, transport_type, is_active, created_at, updated_at) VALUES ($1,$2,'opt1','custom',true,NOW(),NOW()), ($3,$4,'opt2','custom',true,NOW(),NOW())`, opt1, seller, opt2, seller)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO shipping_coverages (id, shipping_option_id, province_code, province_name, province_rate, is_available, created_at) VALUES ($1,$2,'31','DKI Jakarta',10000,true,NOW()), ($3,$4,'31','DKI Jakarta',12000,true,NOW())`, uuid.New(), opt1, uuid.New(), opt2)
	require.NoError(t, err)

	shippingSetupRepo := shippingInfraRepo.NewShippingSetupRepository()
	coverageRepo := shippingInfraRepo.NewShippingCoverageRepository()
	productShippingRepo := shippingInfraRepo.NewProductShippingSetupRepository(shippingSetupRepo)

	// PRODUCTION WIRING: ProductRepository must resolve products.id. This
	// replaces the product-aware test adapter that previously masked the bug.
	shippingSvc := shippingApp.NewProductShippingService(
		productRepo.NewProductRepository(),
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		liveFakeOrderRepo{},
	)
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return shippingSvc.SetProductShippingSetups(ctx, tx, shippingApp.SetProductShippingSetupsInput{
			ProductID:        productID,
			SellerID:         seller,
			ShippingSetupIDs: []uuid.UUID{opt1},
		})
	}))

	_, err = tdb.Pool().Exec(ctx, `INSERT INTO for_sales (id, product_id, seller_id, price_per_unit, negotiation_enabled, status, quantity_available, published_at, created_at, updated_at,
			inventory_model) VALUES ($1,$2,$3,100000,false,'active',1,NOW(),NOW(),NOW(),
			'unique')`, forSaleID, productID, seller)
	require.NoError(t, err)

	// Active For Sale with zero orders -> shipping is editable.
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return shippingSvc.SetProductShippingSetups(ctx, tx, shippingApp.SetProductShippingSetupsInput{
			ProductID:        productID,
			SellerID:         seller,
			ShippingSetupIDs: []uuid.UUID{opt2},
		})
	}))
	var linkedOpt uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT shipping_option_id FROM product_shipping_options WHERE product_id=$1`, productID).Scan(&linkedOpt))
	require.Equal(t, opt2, linkedOpt)

	// Seller-scoped read is the prefill authority and checks products.id.
	var readIDs []uuid.UUID
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		setups, err := shippingSvc.GetProductShippingSetups(ctx, tx, productID, seller)
		if err != nil {
			return err
		}
		for _, setup := range setups {
			readIDs = append(readIDs, setup.ID)
		}
		return nil
	}))
	require.Equal(t, []uuid.UUID{opt2}, readIDs)

	// The HTTP read route uses the same seller-scoped authority.
	handler := shippingHttp.NewProductShippingHandler(shippingSvc, appDB, zap.NewNop())
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/products/"+productID.String()+"/shipping", nil)
	c.Params = gin.Params{{Key: "id", Value: productID.String()}}
	c.Set("user_id", seller)
	handler.GetProductShippingSetups(c)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), opt2.String())

	// Another seller cannot read the selection.
	otherSeller := seedLiveUser(t, ctx, tdb)
	require.Error(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		_, err := shippingSvc.GetProductShippingSetups(ctx, tx, productID, otherSeller)
		return err
	}))

	// Empty array is an explicit clear, not a missing field and not an append.
	clearBody, _ := json.Marshal(map[string]any{
		"shipping_setup_ids": []string{},
	})
	clearW := httptest.NewRecorder()
	clearCtx, _ := gin.CreateTestContext(clearW)
	clearCtx.Request = httptest.NewRequest(http.MethodPut, "/api/v1/products/"+productID.String()+"/shipping", bytes.NewReader(clearBody))
	clearCtx.Request.Header.Set("Content-Type", "application/json")
	clearCtx.Params = gin.Params{{Key: "id", Value: productID.String()}}
	clearCtx.Set("userID", seller)
	handler.SetProductShippingSetups(clearCtx)
	require.Equal(t, http.StatusOK, clearW.Code)
	var cnt int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM product_shipping_options WHERE product_id=$1`, productID).Scan(&cnt))
	require.Zero(t, cnt)

	// A missing field is invalid; only an explicit [] clears.
	missingW := httptest.NewRecorder()
	missingCtx, _ := gin.CreateTestContext(missingW)
	missingCtx.Request = httptest.NewRequest(http.MethodPut, "/api/v1/products/"+productID.String()+"/shipping", bytes.NewReader([]byte(`{}`)))
	missingCtx.Request.Header.Set("Content-Type", "application/json")
	missingCtx.Params = gin.Params{{Key: "id", Value: productID.String()}}
	missingCtx.Set("userID", seller)
	handler.SetProductShippingSetups(missingCtx)
	require.Equal(t, http.StatusBadRequest, missingW.Code)

	// A transaction already in flight locks the configuration.
	lockedSvc := shippingApp.NewProductShippingService(
		productRepo.NewProductRepository(),
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		liveFakeOrderRepo{activeOrders: 1},
	)
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		return lockedSvc.SetProductShippingSetups(ctx, tx, shippingApp.SetProductShippingSetupsInput{
			ProductID:        productID,
			SellerID:         seller,
			ShippingSetupIDs: []uuid.UUID{opt1},
		})
	})
	require.ErrorIs(t, err, shippingApp.ErrShippingLockedByTransaction)

	// HTTP mapping: an active transaction is a 409 conflict, not a 500.
	lockedHandler := shippingHttp.NewProductShippingHandler(lockedSvc, appDB, zap.NewNop())
	lockedBody, _ := json.Marshal(map[string]any{
		"shipping_setup_ids": []string{opt1.String()},
	})
	lockedW := httptest.NewRecorder()
	lockedCtx, _ := gin.CreateTestContext(lockedW)
	lockedCtx.Request = httptest.NewRequest(http.MethodPut, "/api/v1/products/"+productID.String()+"/shipping", bytes.NewReader(lockedBody))
	lockedCtx.Request.Header.Set("Content-Type", "application/json")
	lockedCtx.Params = gin.Params{{Key: "id", Value: productID.String()}}
	lockedCtx.Set("userID", seller)
	lockedHandler.SetProductShippingSetups(lockedCtx)
	require.Equal(t, http.StatusConflict, lockedW.Code)
	require.Contains(t, lockedW.Body.String(), "SHIPPING_LOCKED")
}

func TestAuction_ShippingLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedLiveUser(t, ctx, tdb)
	winner := seedLiveUser(t, ctx, tdb)

	productID := uuid.New()
	varietyID := seedLiveKohakuVariety(t, ctx, tdb)
	// Canonical variety identity: products.variety_id → varieties (000151/000153).
	_, err := tdb.Pool().Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_id, gender, preparation_time, selling_surface, created_at, updated_at) VALUES ($1, $2, 'auction prod', 'desc', '[]', $3, 'unknown', '1_3_days', 'auction', NOW(), NOW())`, productID, seller, varietyID)
	require.NoError(t, err)
	opt1 := uuid.New()
	opt2 := uuid.New()
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO shipping_options (id, seller_id, name, transport_type, is_active, created_at, updated_at) VALUES ($1,$2,'aOpt1','custom',true,NOW(),NOW()), ($3,$4,'aOpt2','custom',true,NOW(),NOW())`, opt1, seller, opt2, seller)
	require.NoError(t, err)
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO shipping_coverages (id, shipping_option_id, province_code, province_name, province_rate, is_available, created_at) VALUES ($1,$2,'31','DKI',10000,true,NOW()), ($3,$4,'31','DKI',10000,true,NOW())`, uuid.New(), opt1, uuid.New(), opt2)
	require.NoError(t, err)

	shippingSetupRepo := shippingInfraRepo.NewShippingSetupRepository()
	coverageRepo := shippingInfraRepo.NewShippingCoverageRepository()
	productShippingRepo := shippingInfraRepo.NewProductShippingSetupRepository(shippingSetupRepo)
	shippingSvc := shippingApp.NewProductShippingService(
		productRepo.NewProductRepository(),
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		liveFakeOrderRepo{},
	)

	// Unattached product -> allowed.
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return shippingSvc.SetProductShippingSetups(ctx, tx, shippingApp.SetProductShippingSetupsInput{ProductID: productID, SellerID: seller, ShippingSetupIDs: []uuid.UUID{opt1}})
	}))

	auctionID := uuid.New()
	startAt := time.Now().Add(2 * time.Hour)
	endAt := startAt.Add(48 * time.Hour)
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at) VALUES ($1,$2,$3,100000,10000,$4,$5,'scheduled',NOW(),NOW())`, auctionID, seller, productID, startAt, endAt)
	require.NoError(t, err)

	// Scheduled, active, and waiting_settlement (winner, no order) -> allowed.
	for _, status := range []string{"scheduled", "active"} {
		_, err = tdb.Pool().Exec(ctx, `UPDATE auctions SET status=$2, updated_at=NOW() WHERE id=$1`, auctionID, status)
		require.NoError(t, err)
		require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
			return shippingSvc.SetProductShippingSetups(ctx, tx, shippingApp.SetProductShippingSetupsInput{ProductID: productID, SellerID: seller, ShippingSetupIDs: []uuid.UUID{opt2}})
		}))
	}

	_, err = tdb.Pool().Exec(ctx, `UPDATE auctions SET status='waiting_settlement', current_winner_id=$2, updated_at=NOW() WHERE id=$1`, auctionID, winner)
	require.NoError(t, err)
	require.NoError(t, appDB.WithTx(ctx, func(tx db.Tx) error {
		return shippingSvc.SetProductShippingSetups(ctx, tx, shippingApp.SetProductShippingSetupsInput{ProductID: productID, SellerID: seller, ShippingSetupIDs: []uuid.UUID{}})
	}))

	// Terminal status -> locked.
	_, err = tdb.Pool().Exec(ctx, `UPDATE auctions SET status='ended', updated_at=NOW() WHERE id=$1`, auctionID)
	require.NoError(t, err)
	err = appDB.WithTx(ctx, func(tx db.Tx) error {
		return shippingSvc.SetProductShippingSetups(ctx, tx, shippingApp.SetProductShippingSetupsInput{ProductID: productID, SellerID: seller, ShippingSetupIDs: []uuid.UUID{opt1}})
	})
	require.ErrorIs(t, err, shippingApp.ErrShippingNotEditable)
}

func TestAuction_DirectEdit_ActiveRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedLiveUser(t, ctx, tdb)
	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, selling_surface, created_at, updated_at) VALUES ($1, $2, 'orig', 'desc', '[]', 'Kohaku', 'unknown', '1_3_days', 'auction', NOW(), NOW())`, productID, seller)
	require.NoError(t, err)
	auctionID := uuid.New()
	startAt := time.Now().Add(-1 * time.Hour)
	endAt := time.Now().Add(48 * time.Hour)
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at) VALUES ($1,$2,$3,100000,10000,$4,$5,'active',NOW(),NOW())`, auctionID, seller, productID, startAt, endAt)
	require.NoError(t, err)
	auctionProdRepo := productRepo.NewProductRepository()
	auctionSvc := auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop())
	auctionSvc.SetProductRepo(auctionProdRepo)
	handler := auctionHttp.NewAuctionHandler(auctionSvc, auctionProdRepo, nil, appDB, zap.NewNop(), nil)
	body, _ := json.Marshal(map[string]interface{}{"title": "hacked", "start_price": int64(999999)})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/auctions/"+auctionID.String(), bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: auctionID.String()}}
	c.Set("user_id", seller)
	handler.UpdateAuction(c)
	require.Equal(t, http.StatusConflict, w.Code)
	var title string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT title FROM products WHERE id=$1`, productID).Scan(&title))
	require.Equal(t, "orig", title)
	var startPrice int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT start_price FROM auctions WHERE id=$1`, auctionID).Scan(&startPrice))
	require.Equal(t, int64(100000), startPrice)
}

func TestAuction_ScheduledRejectsPricingAndMedia(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedLiveUser(t, ctx, tdb)
	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, selling_surface, created_at, updated_at) VALUES ($1, $2, 'orig', 'desc', '[]', 'Kohaku', 'unknown', '1_3_days', 'auction', NOW(), NOW())`, productID, seller)
	require.NoError(t, err)
	auctionID := uuid.New()
	startAt := time.Now().Add(48 * time.Hour)
	endAt := startAt.Add(24 * time.Hour)
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at) VALUES ($1,$2,$3,100000,10000,$4,$5,'scheduled',NOW(),NOW())`, auctionID, seller, productID, startAt, endAt)
	require.NoError(t, err)
	auctionProdRepo := productRepo.NewProductRepository()
	auctionSvc := auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop())
	auctionSvc.SetProductRepo(auctionProdRepo)
	handler := auctionHttp.NewAuctionHandler(auctionSvc, auctionProdRepo, nil, appDB, zap.NewNop(), nil)
	// Try to change pricing + media on scheduled — must be rejected
	body, _ := json.Marshal(map[string]interface{}{"media_urls": []string{"https://hack.jpg"}, "start_price": int64(999999)})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/auctions/"+auctionID.String(), bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: auctionID.String()}}
	c.Set("user_id", seller)
	handler.UpdateAuction(c)
	require.True(t, w.Code == http.StatusConflict || w.Code == http.StatusBadRequest, "expected 409 or 400, got %d body %s", w.Code, w.Body.String())
	var mediaRaw []byte
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT media_urls FROM products WHERE id=$1`, productID).Scan(&mediaRaw))
	require.NotContains(t, string(mediaRaw), "hack")
	var sp int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT start_price FROM auctions WHERE id=$1`, auctionID).Scan(&sp))
	require.Equal(t, int64(100000), sp)
}

func TestAuction_ActiveFullProductRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedLiveUser(t, ctx, tdb)
	productID := uuid.New()
	_, err := tdb.Pool().Exec(ctx, `INSERT INTO products (id, seller_id, title, description, media_urls, variety_custom, gender, preparation_time, selling_surface, created_at, updated_at) VALUES ($1, $2, 'orig', 'desc', '[]', 'Kohaku', 'unknown', '1_3_days', 'auction', NOW(), NOW())`, productID, seller)
	require.NoError(t, err)
	auctionID := uuid.New()
	startAt := time.Now().Add(-1 * time.Hour)
	endAt := time.Now().Add(48 * time.Hour)
	_, err = tdb.Pool().Exec(ctx, `INSERT INTO auctions (id, seller_id, product_id, start_price, bid_increment, start_at, end_at, status, created_at, updated_at) VALUES ($1,$2,$3,100000,10000,$4,$5,'active',NOW(),NOW())`, auctionID, seller, productID, startAt, endAt)
	require.NoError(t, err)
	auctionProdRepo := productRepo.NewProductRepository()
	auctionSvc := auctionApp.NewAuctionService(nil, nil, nil, nil, nil, nil, nil, nil, nil, zap.NewNop())
	auctionSvc.SetProductRepo(auctionProdRepo)
	handler := auctionHttp.NewAuctionHandler(auctionSvc, auctionProdRepo, nil, appDB, zap.NewNop(), nil)
	body, _ := json.Marshal(map[string]interface{}{"title": "hacked", "media_urls": []string{"https://hack.jpg"}, "certificates": []string{"breeder"}, "preparation_time": "1_3_days", "start_price": int64(999999)})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/auctions/"+auctionID.String(), bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: auctionID.String()}}
	c.Set("user_id", seller)
	handler.UpdateAuction(c)
	require.Equal(t, http.StatusConflict, w.Code)
	var title string
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT title FROM products WHERE id=$1`, productID).Scan(&title))
	require.Equal(t, "orig", title)
	var sp int64
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT start_price FROM auctions WHERE id=$1`, auctionID).Scan(&sp))
	require.Equal(t, int64(100000), sp)
}
