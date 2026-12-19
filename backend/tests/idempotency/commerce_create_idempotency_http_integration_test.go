//go:build integration

package idempotency

// Commerce create idempotency — HTTP boundary proof with real Postgres.
//
// Covers POST /for-sale and POST /auctions:
//  1. first request creates exactly one entity;
//  2. identical retry with the SAME key returns the SAME entity id (replay);
//  3. same key + different payload → 409 IDEMPOTENCY_CONFLICT;
//  4. concurrent same-key requests cannot create duplicates;
//  5. replay body shape matches the fresh-create shape (mobile parser);
//  6. a NEW key creates a NEW entity.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	auctionApp "github.com/hishumi/backend/internal/commerce/auction/application"
	auctionHTTP "github.com/hishumi/backend/internal/commerce/auction/delivery/http"
	fpsApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	fpsHTTP "github.com/hishumi/backend/internal/commerce/forsale/delivery/http"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	commercegovrepo "github.com/hishumi/backend/internal/commerce/governance/commercegov/infrastructure/repository"
	productRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	shippingQuoteRepo "github.com/hishumi/backend/internal/commerce/shipping/quote/infrastructure/repository"
	addressRepo "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigRepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	idempotencyRepo "github.com/hishumi/backend/internal/platform/idempotency/repository"
	outboxRepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

// ─────────────────────────────────────────────────────────────────────────────
// Fixtures
// ─────────────────────────────────────────────────────────────────────────────

func seedCommerceIdemSeller(t *testing.T, ctx context.Context, tdb *testdb.TestDB) uuid.UUID {
	t.Helper()
	userID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO users (id, firebase_uid, email, email_verified_at, phone_verified, account_status, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), true, 'active', NOW(), NOW())
		`, userID, "fb-"+userID.String(), userID.String()+"@idem.invalid"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_profiles (id, user_id, store_name, created_at, updated_at)
			VALUES ($1, $2, 'Idem Farm', NOW(), NOW())
		`, uuid.New(), userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_subscriptions (id, user_id, status, started_at, expires_at, duration_days, amount_paid, currency, payment_id, created_at, updated_at)
			VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '365 days', 365, 0, 'IDR', $3, NOW(), NOW())
		`, uuid.New(), userID, uuid.New()); err != nil {
			return err
		}
		// Primary address (seller origin for publish). notes is NOT NULL-string
		// scanned by the repository — empty string, never NULL.
		if _, err := tx.Exec(ctx, `
			INSERT INTO addresses (id, user_id, nickname,
				province_id, province_name, city_id, city_name,
				district_id, district_name, village_id, village_name,
				street_address, postal_code, notes, is_primary, created_at, updated_at)
			VALUES ($1, $2, 'home',
				'31', 'DKI Jakarta', '3171', 'Jakarta Selatan',
				'317101', 'Gambir', '3171011001', 'Gambir',
				'Jl. Test 1', '12345', '', true, NOW(), NOW())
		`, uuid.New(), userID); err != nil {
			return err
		}
		return nil
	}))
	return userID
}

func seedCommerceIdemShipping(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID) uuid.UUID {
	t.Helper()
	optID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO shipping_options (id, seller_id, name, transport_type, is_active, internal_purpose, created_at, updated_at)
			VALUES ($1, $2, 'Kargo', 'custom', true, 'seller', NOW(), NOW())
		`, optID, sellerID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO shipping_coverages (id, shipping_option_id, province_code, province_name, province_rate, is_available, created_at)
			VALUES ($1, $2, '31', 'DKI Jakarta', 50000, true, NOW())
		`, uuid.New(), optID)
		return err
	}))
	return optID
}

// ─────────────────────────────────────────────────────────────────────────────
// Handler wiring (production-shaped)
// ─────────────────────────────────────────────────────────────────────────────

func newForSaleIdemRouter(t *testing.T, appDB *db.DB, failureInjectors ...func(string) error) *gin.Engine {
	t.Helper()
	roleChecker := auth.NewRoleCheckerDB(appDB, nil)
	shippingSetupRepo := shippingRepo.NewShippingSetupRepository()
	coverageRepo := shippingRepo.NewShippingCoverageRepository()
	cityOverrideRepo := shippingRepo.NewCityOverrideRepository()
	productShippingRepo := shippingRepo.NewProductShippingSetupRepository(shippingSetupRepo)
	addressRepository := addressRepo.NewAddressRepository()
	sqRepo := shippingQuoteRepo.NewShippingQuoteRepository()

	svc := fpsApp.NewForSaleService(fpsApp.ForSaleServiceDependencies{
		ForSaleRepo:         forsaleRepo.NewForSaleRepository(),
		ProductRepo:         productRepo.NewProductRepository(),
		RoleChecker:         roleChecker,
		ShippingSetupRepo:   shippingSetupRepo,
		ProductShippingRepo: productShippingRepo,
		CoverageRepo:        coverageRepo,
		ShippingQuoteRepo:   sqRepo,
		AddressRepo:         addressRepository,
		ChatRepo:            chatRepo.NewChatRepository(),
		OutboxRepo:          outboxRepo.NewOutboxRepository(appDB),
	})
	_ = cityOverrideRepo
	handler := fpsHTTP.NewForSaleHandler(
		svc,
		appDB,
		zaptest.NewLogger(t),
		nil, // orderRepo — not used by create
		nil, // negotiationLookup — not used by create
		nil, // productViews — not used by create
	)
	createUseCase := fpsApp.NewCreateForSaleUseCase(appDB, svc, idempotencyRepo.NewRepository())
	if len(failureInjectors) > 0 {
		svc.SetCreateFailureInjector(failureInjectors[0])
	}
	if len(failureInjectors) > 1 {
		createUseCase.SetFailureInjector(failureInjectors[1])
	}
	handler.SetCreateForSaleUseCase(createUseCase)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", c.GetHeader("X-Test-User"))
		uid, err := uuid.Parse(c.GetHeader("X-Test-User"))
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "bad user"})
			return
		}
		c.Set("user_id", uid)
	})
	r.POST("/for-sale", handler.CreateForSale)
	return r
}

func newAuctionIdemRouter(t *testing.T, appDB *db.DB) *gin.Engine {
	t.Helper()
	roleChecker := auth.NewRoleCheckerDB(appDB, nil)
	accountStatus := auth.NewAccountStatusCheckerDB(appDB)
	shippingSetupRepo := shippingRepo.NewShippingSetupRepository()
	coverageRepo := shippingRepo.NewShippingCoverageRepository()
	cityOverrideRepo := shippingRepo.NewCityOverrideRepository()
	productShippingRepo := shippingRepo.NewProductShippingSetupRepository(shippingSetupRepo)
	shippingService := shippingApp.NewShippingService(
		shippingSetupRepo, coverageRepo, cityOverrideRepo, productShippingRepo,
	)
	configRepo := platformconfigRepo.NewPlatformConfigRepository()
	configService := platformconfigApp.NewConfigService(configRepo)
	addressRepository := addressRepo.NewAddressRepository()

	svc := auctionApp.NewAuctionService(
		accountStatus,
		shippingService,
		shippingSetupRepo,
		coverageRepo,
		productShippingRepo,
		nil, // outbox optional
		configService,
		roleChecker,
		addressRepository,
		zap.NewNop(),
	)
	svc.SetProductRepo(productRepo.NewProductRepository())
	svc.SetCommerceGovRepository(commercegovrepo.NewRepository())

	handler := auctionHTTP.NewAuctionHandler(
		svc,
		productRepo.NewProductRepository(),
		nil, // pricing token service — not used by create
		appDB,
		zaptest.NewLogger(t),
		nil, // productViews — not used by create
	)
	_ = fmt.Sprintf // keep fmt for debug helpers
	handler.SetIdempotencyRepository(idempotencyRepo.NewRepository())

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		uid, err := uuid.Parse(c.GetHeader("X-Test-User"))
		if err != nil {
			c.AbortWithStatusJSON(401, gin.H{"error": "bad user"})
			return
		}
		c.Set("user_id", uid)
	})
	r.POST("/auctions", handler.CreateAuction)
	return r
}

// ─────────────────────────────────────────────────────────────────────────────
// HTTP helpers
// ─────────────────────────────────────────────────────────────────────────────

func forSaleIdemBody(title string) []byte {
	b, _ := json.Marshal(map[string]any{
		"title":           title,
		"description":     "Idempotency fixture koi",
		"price":           250000,
		"inventory_model": "unique",
		"media": []map[string]any{
			{"type": "image", "url": "https://cdn.example.com/media/images/commerce/fixture.jpg"},
		},
		"variety_custom":     "Kohaku",
		"size_cm":            50,
		"gender":             "female",
		"shipping_setup_ids": nil, // filled by caller
		"preparation_time":   "1_3_days",
	})
	return b
}

func auctionIdemBody(title string) []byte {
	b, _ := json.Marshal(map[string]any{
		"title":         title,
		"description":   "Idempotency fixture auction",
		"start_price":   100000,
		"bid_increment": 10000,
		"start_mode":    "now",
		"end_at":        time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
		"media": []map[string]any{
			{"type": "image", "url": "https://cdn.example.com/media/images/commerce/fixture-auction.jpg"},
		},
		"variety_custom":     "Sanke",
		"size_cm":            40,
		"gender":             "female",
		"shipping_setup_ids": nil, // filled by caller
	})
	return b
}

func doIdemPost(t *testing.T, r *gin.Engine, path string, seller uuid.UUID, key string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", seller.String())
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeCreatedID(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	require.Equal(t, http.StatusCreated, w.Code, "body: %s", w.Body.String())
	var envelope struct {
		Success bool `json:"success"`
		Data    struct {
			ID          string `json:"id"`
			ForSaleID   string `json:"for_sale_id"`
			AuctionID   string `json:"auction_id"`
			Title       string `json:"title"`
			Description string `json:"description"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	id := envelope.Data.ID
	if id == "" {
		id = envelope.Data.ForSaleID
	}
	if id == "" {
		id = envelope.Data.AuctionID
	}
	require.NotEmpty(t, id, "created entity id missing in body: %s", w.Body.String())
	return id
}

// ─────────────────────────────────────────────────────────────────────────────
// For Sale
// ─────────────────────────────────────────────────────────────────────────────

func seedCommerceIdemStaging(t *testing.T, ctx context.Context, tdb *testdb.TestDB, seller, intent uuid.UUID, keys ...string) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		for _, k := range keys {
			if _, err := tx.Exec(ctx, `
				INSERT INTO media_staging (storage_key, user_id, intent_id, created_at, expires_at)
				VALUES ($1, $2, $3, NOW(), NOW() + INTERVAL '7 days')
				ON CONFLICT (storage_key) DO UPDATE SET intent_id = EXCLUDED.intent_id, expires_at = EXCLUDED.expires_at
			`, k, seller, intent.String()); err != nil {
				return err
			}
		}
		return nil
	}))
}

func TestForSaleCreateIdempotency_HTTP(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedCommerceIdemSeller(t, ctx, tdb)
	// Prove the primary address is visible to the same pool the handler uses.
	var addrCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM addresses WHERE user_id=$1 AND is_primary=true AND is_available_for_checkout=true`,
		seller).Scan(&addrCount))
	require.Equal(t, 1, addrCount, "primary address must exist before create")
	shipID := seedCommerceIdemShipping(t, ctx, tdb, seller)

	router := newForSaleIdemRouter(t, appDB)

	body := forSaleIdemBody("Kohaku Idem")
	// inject shipping id
	var m map[string]any
	require.NoError(t, json.Unmarshal(body, &m))
	m["shipping_setup_ids"] = []string{shipID.String()}
	body, _ = json.Marshal(m)

	key := uuid.New()
	seedCommerceIdemStaging(t, ctx, tdb, seller, key, "images/commerce/fixture.jpg")
	var beforeProducts, beforeSales, beforeOutbox int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&beforeProducts))
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM for_sales WHERE seller_id=$1`, seller).Scan(&beforeSales))
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type=$1 AND aggregate_type='for_sale'`, "for_sale.created").Scan(&beforeOutbox))

	// 1+2: first create + identical retry → same id, one row.
	w1 := doIdemPost(t, router, "/for-sale", seller, key.String(), body)
	id1 := decodeCreatedID(t, w1)
	claimKey := fmt.Sprintf("for_sale.create.%s.%s", seller, key)
	expectedHashBytes := sha256.Sum256(body)
	expectedHash := hex.EncodeToString(expectedHashBytes[:])
	var operation, persistedHash string
	var linkedID uuid.UUID
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT operation, payload_hash, entity_id FROM idempotency_records WHERE idempotency_key=$1`, claimKey).Scan(&operation, &persistedHash, &linkedID))
	require.Equal(t, "for_sale.create", operation)
	require.Equal(t, expectedHash, persistedHash)
	require.Equal(t, id1, linkedID.String())

	w2 := doIdemPost(t, router, "/for-sale", seller, key.String(), body)
	id2 := decodeCreatedID(t, w2)
	require.Equal(t, id1, id2, "retry must return the SAME for_sale id")
	var replayHash string
	var replayLinkedID uuid.UUID
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT payload_hash, entity_id FROM idempotency_records WHERE idempotency_key=$1`, claimKey).Scan(&replayHash, &replayLinkedID))
	require.Equal(t, expectedHash, replayHash)
	require.Equal(t, id1, replayLinkedID.String())
	var idemCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM idempotency_records WHERE idempotency_key=$1`, claimKey).Scan(&idemCount))
	require.Equal(t, 1, idemCount)

	var count int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM for_sales WHERE seller_id = $1`, seller).Scan(&count))
	require.Equal(t, beforeSales+1, count, "exactly ONE new for_sale row for one intent")
	var productCount, outboxCount int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&productCount))
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type=$1 AND aggregate_type='for_sale'`, "for_sale.created").Scan(&outboxCount))
	require.Equal(t, beforeProducts+1, productCount)
	require.Equal(t, beforeOutbox+1, outboxCount)

	// 5: replay body shape ≡ fresh-create shape (same top-level keys).
	var fresh, replay map[string]any
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &fresh))
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &replay))
	require.Equal(t, fresh["success"], replay["success"])
	freshData := fresh["data"].(map[string]any)
	replayData := replay["data"].(map[string]any)
	require.Equal(t, freshData["id"], replayData["id"])
	for k := range freshData {
		_, ok := replayData[k]
		require.True(t, ok, "replay data missing key %q present on fresh create", k)
	}

	// 3: same key, different payload → 409.
	other := forSaleIdemBody("DIFFERENT title")
	var m2 map[string]any
	require.NoError(t, json.Unmarshal(other, &m2))
	m2["shipping_setup_ids"] = []string{shipID.String()}
	other, _ = json.Marshal(m2)
	w3 := doIdemPost(t, router, "/for-sale", seller, key.String(), other)
	require.Equal(t, http.StatusConflict, w3.Code, "body: %s", w3.Body.String())
	require.Contains(t, w3.Body.String(), "IDEMPOTENCY_CONFLICT")
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&productCount))
	require.Equal(t, beforeProducts+1, productCount)
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type=$1 AND aggregate_type='for_sale'`, "for_sale.created").Scan(&outboxCount))
	require.Equal(t, beforeOutbox+1, outboxCount)

	// New key → NEW entity (fresh intent needs its own live staging row).
	w4Key := uuid.New()
	seedCommerceIdemStaging(t, ctx, tdb, seller, w4Key, "images/commerce/fixture.jpg")
	w4 := doIdemPost(t, router, "/for-sale", seller, w4Key.String(), body)
	id4 := decodeCreatedID(t, w4)
	require.NotEqual(t, id1, id4)
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM for_sales WHERE seller_id = $1`, seller).Scan(&count))
	require.Equal(t, beforeSales+2, count)
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&productCount))
	require.Equal(t, beforeProducts+2, productCount)
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type=$1 AND aggregate_type='for_sale'`, "for_sale.created").Scan(&outboxCount))
	require.Equal(t, beforeOutbox+2, outboxCount)
}

func TestForSaleCreateConcurrentSameKey_HTTP(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedCommerceIdemSeller(t, ctx, tdb)
	shipID := seedCommerceIdemShipping(t, ctx, tdb, seller)
	router := newForSaleIdemRouter(t, appDB)

	body := forSaleIdemBody("Concurrent Koi")
	var m map[string]any
	require.NoError(t, json.Unmarshal(body, &m))
	m["shipping_setup_ids"] = []string{shipID.String()}
	body, _ = json.Marshal(m)

	key := uuid.New()
	seedCommerceIdemStaging(t, ctx, tdb, seller, key, "images/commerce/fixture.jpg")
	var beforeProducts, beforeOutbox int
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&beforeProducts))
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type='for_sale.created' AND aggregate_type='for_sale'`).Scan(&beforeOutbox))
	const n = 2
	var wg sync.WaitGroup
	codes := make([]int, n)
	bodies := make([]string, n)
	start := make(chan struct{})
	ready := make(chan struct{}, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ready <- struct{}{}
			<-start
			w := doIdemPost(t, router, "/for-sale", seller, key.String(), body)
			codes[i] = w.Code
			bodies[i] = w.Body.String()
		}(i)
	}
	for i := 0; i < n; i++ {
		<-ready
	}
	close(start)
	wg.Wait()

	claimKey := fmt.Sprintf("for_sale.create.%s.%s", seller, key)
	expectedHashBytes := sha256.Sum256(body)
	expectedHash := hex.EncodeToString(expectedHashBytes[:])
	var idemCount, productCount, outboxCount int
	var persistedHash string
	var linkedID uuid.UUID
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(payload_hash), ''), COALESCE((array_agg(entity_id))[1], $2) FROM idempotency_records WHERE idempotency_key=$1`, claimKey, uuid.Nil).Scan(&idemCount, &persistedHash, &linkedID))
	require.Equal(t, 1, idemCount)
	require.Equal(t, expectedHash, persistedHash)
	require.NotEqual(t, uuid.Nil, linkedID)

	var count int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM for_sales WHERE seller_id = $1`, seller).Scan(&count))
	require.Equal(t, 1, count, "concurrent same-key requests must not create duplicates; codes=%v", codes)
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&productCount))
	require.Equal(t, beforeProducts+1, productCount)
	require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type='for_sale.created' AND aggregate_type='for_sale'`).Scan(&outboxCount))
	require.Equal(t, beforeOutbox+1, outboxCount)

	// Every successful response must carry the SAME entity id.
	var entityID string
	created := 0
	for i := 0; i < n; i++ {
		if codes[i] != http.StatusCreated {
			continue
		}
		created++
		var envelope struct {
			Data struct {
				ID        string `json:"id"`
				ForSaleID string `json:"for_sale_id"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal([]byte(bodies[i]), &envelope))
		id := envelope.Data.ID
		if id == "" {
			id = envelope.Data.ForSaleID
		}
		if entityID == "" {
			entityID = id
		} else {
			require.Equal(t, entityID, id)
		}
	}
	require.GreaterOrEqual(t, created, 1, "at least one request must succeed")
	require.Equal(t, linkedID.String(), entityID, "responses must reference the linked For Sale")
}

func TestForSaleCreateRollback_PostgreSQL(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())
	seller := seedCommerceIdemSeller(t, ctx, tdb)
	shipID := seedCommerceIdemShipping(t, ctx, tdb, seller)

	body := forSaleIdemBody("Rollback proof")
	var payload map[string]any
	require.NoError(t, json.Unmarshal(body, &payload))
	payload["shipping_setup_ids"] = []string{shipID.String()}
	body, _ = json.Marshal(payload)

	stages := []string{"after_product", "after_for_sale", "after_outbox", "after_entity_link"}
	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			key := uuid.New()
			seedCommerceIdemStaging(t, ctx, tdb, seller, key, "images/commerce/fixture.jpg")
			var beforeProducts, beforeSales, beforeOutbox int
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&beforeProducts))
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM for_sales WHERE seller_id=$1`, seller).Scan(&beforeSales))
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type='for_sale.created' AND aggregate_type='for_sale'`).Scan(&beforeOutbox))

			router := newForSaleIdemRouter(t, appDB,
				func(got string) error {
					if got == stage {
						return fmt.Errorf("INJECTED: %s", stage)
					}
					return nil
				},
				func(got string) error {
					if got == stage {
						return fmt.Errorf("INJECTED: %s", stage)
					}
					return nil
				},
			)
			w := doIdemPost(t, router, "/for-sale", seller, key.String(), body)
			require.Equal(t, http.StatusBadRequest, w.Code, "body: %s", w.Body.String())
			claimKey := fmt.Sprintf("for_sale.create.%s.%s", seller, key)
			var n int
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM idempotency_records WHERE idempotency_key=$1`, claimKey).Scan(&n))
			require.Equal(t, 0, n)
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&n))
			require.Equal(t, beforeProducts, n)
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM for_sales WHERE seller_id=$1`, seller).Scan(&n))
			require.Equal(t, beforeSales, n)
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM outbox WHERE event_type='for_sale.created' AND aggregate_type='for_sale'`).Scan(&n))
			require.Equal(t, beforeOutbox, n)
			var staged int
			require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM media_staging WHERE intent_id=$1`, key.String()).Scan(&staged))
			require.Equal(t, 1, staged, "staging must be restored by rollback")

			if stage == "after_entity_link" {
				// Retry with the same key and payload, without injection: rollback must
				// leave the key available and permit the creation to commit.
				retry := newForSaleIdemRouter(t, appDB)
				id := decodeCreatedID(t, doIdemPost(t, retry, "/for-sale", seller, key.String(), body))
				require.NotEmpty(t, id)
				require.NoError(t, appDB.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM idempotency_records WHERE idempotency_key=$1 AND entity_id=$2`, claimKey, id).Scan(&n))
				require.Equal(t, 1, n)
			}
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Auction
// ─────────────────────────────────────────────────────────────────────────────

func TestAuctionCreateIdempotency_HTTP(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedCommerceIdemSeller(t, ctx, tdb)
	shipID := seedCommerceIdemShipping(t, ctx, tdb, seller)
	router := newAuctionIdemRouter(t, appDB)

	body := auctionIdemBody("Lelang Idem")
	var m map[string]any
	require.NoError(t, json.Unmarshal(body, &m))
	m["shipping_setup_ids"] = []string{shipID.String()}
	body, _ = json.Marshal(m)

	key := uuid.New()
	seedCommerceIdemStaging(t, ctx, tdb, seller, key, "images/commerce/fixture-auction.jpg")
	var staged int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM media_staging WHERE storage_key=$1 AND intent_id=$2 AND expires_at > now()`,
		"images/commerce/fixture-auction.jpg", key.String()).Scan(&staged))
	require.Equal(t, 1, staged, "staging row must be visible before POST")

	w1 := doIdemPost(t, router, "/auctions", seller, key.String(), body)
	id1 := decodeCreatedID(t, w1)

	w2 := doIdemPost(t, router, "/auctions", seller, key.String(), body)
	id2 := decodeCreatedID(t, w2)
	require.Equal(t, id1, id2)

	var count int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auctions WHERE seller_id = $1`, seller).Scan(&count))
	require.Equal(t, 1, count)

	// Shape parity.
	var fresh, replay map[string]any
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &fresh))
	require.NoError(t, json.Unmarshal(w2.Body.Bytes(), &replay))
	freshData := fresh["data"].(map[string]any)
	replayData := replay["data"].(map[string]any)
	require.Equal(t, freshData["id"], replayData["id"])
	for k := range freshData {
		_, ok := replayData[k]
		require.True(t, ok, "replay data missing key %q", k)
	}

	// Conflict.
	other := auctionIdemBody("DIFFERENT lelang")
	var m2 map[string]any
	require.NoError(t, json.Unmarshal(other, &m2))
	m2["shipping_setup_ids"] = []string{shipID.String()}
	other, _ = json.Marshal(m2)
	w3 := doIdemPost(t, router, "/auctions", seller, key.String(), other)
	require.Equal(t, http.StatusConflict, w3.Code, "body: %s", w3.Body.String())
	require.Contains(t, w3.Body.String(), "IDEMPOTENCY_CONFLICT")

	// New key → new entity (fresh intent needs its own live staging row).
	w4Key := uuid.New()
	seedCommerceIdemStaging(t, ctx, tdb, seller, w4Key, "images/commerce/fixture-auction.jpg")
	w4 := doIdemPost(t, router, "/auctions", seller, w4Key.String(), body)
	id4 := decodeCreatedID(t, w4)
	require.NotEqual(t, id1, id4)
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auctions WHERE seller_id = $1`, seller).Scan(&count))
	require.Equal(t, 2, count)
}

func TestAuctionCreateIdempotency_ConcurrentSameKey_HTTP(t *testing.T) {
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	ctx := context.Background()
	appDB := db.NewFromPool(tdb.Pool())

	seller := seedCommerceIdemSeller(t, ctx, tdb)
	shipID := seedCommerceIdemShipping(t, ctx, tdb, seller)
	router := newAuctionIdemRouter(t, appDB)

	body := auctionIdemBody("Concurrent Lelang")
	var m map[string]any
	require.NoError(t, json.Unmarshal(body, &m))
	m["shipping_setup_ids"] = []string{shipID.String()}
	body, _ = json.Marshal(m)

	key := uuid.New()
	seedCommerceIdemStaging(t, ctx, tdb, seller, key, "images/commerce/fixture-auction.jpg")
	const n = 3
	var wg sync.WaitGroup
	codes := make([]int, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			w := doIdemPost(t, router, "/auctions", seller, key.String(), body)
			codes[i] = w.Code
		}(i)
	}
	close(start)
	wg.Wait()

	var count int
	require.NoError(t, appDB.Pool().QueryRow(ctx,
		`SELECT COUNT(*) FROM auctions WHERE seller_id = $1`, seller).Scan(&count))
	require.Equal(t, 1, count, "concurrent same-key auction creates must not duplicate; codes=%v", codes)
}

// silence unused import guards for helpers referenced only in comments
var _ = fmt.Sprintf
var _ = strings.TrimSpace
