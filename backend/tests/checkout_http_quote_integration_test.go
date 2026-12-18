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

	shippingQuoteEntity "github.com/hishumi/backend/internal/commerce/shipping/quote/entity"
	"github.com/hishumi/backend/internal/config"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigRepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	"github.com/hishumi/backend/internal/platform/logger"
	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	"github.com/hishumi/backend/internal/serverboot"
	"github.com/hishumi/backend/pkg/database"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

func checkoutHTTPProfile(t *testing.T, ctx context.Context, tdb *testdb.TestDB, userID uuid.UUID) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE users
			SET phone_number = $2, phone_verified = true, phone_verified_at = NOW()
			WHERE id = $1
		`, userID, "0812"+userID.String()[:8])
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO user_profiles (id, user_id, username, created_at, updated_at)
			VALUES ($1, $2, $3, NOW(), NOW())
		`, uuid.New(), userID, "user-"+userID.String()[:8])
		return err
	}))
}

func checkoutHTTPActiveSubscription(t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO seller_subscriptions (
				id, user_id, status, started_at, expires_at, duration_days,
				amount_paid, currency, payment_id, created_at, updated_at
			)
			VALUES ($1, $2, 'active', NOW() - INTERVAL '1 day', NOW() + INTERVAL '365 days',
			        365, 250000, 'IDR', $3, NOW(), NOW())
		`, uuid.New(), sellerID, uuid.New())
		return err
	}))
}

func checkoutHTTPAddress(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	id, userID uuid.UUID,
) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO addresses (
				id, user_id, nickname,
				province_id, province_name,
				city_id, city_name,
				district_id, district_name,
				village_id, village_name,
				street_address, postal_code,
				latitude, longitude, notes,
				is_primary, is_available_for_checkout,
				created_at, updated_at
			)
			VALUES (
				$1, $2, 'Addr',
				'31', 'DKI Jakarta',
				'3171', 'Kota Administrasi Jakarta Pusat',
				'317101', 'Gambir',
				'3171011001', 'Gambir',
				'St.', '12345',
				NULL, NULL, 'checkout-http', true, true, NOW(), NOW()
			)
		`, id, userID)
		return err
	}))
}

type checkoutHTTPFixture struct {
	ctx            context.Context
	tdb            *testdb.TestDB
	deps           *serverboot.Dependencies
	router         *gin.Engine
	pricingSvc     *pricingtokenApp.PricingTokenService
	sellerID       uuid.UUID
	buyerID        uuid.UUID
	otherBuyerID   uuid.UUID
	addressID      uuid.UUID
	otherAddressID uuid.UUID
	productID      uuid.UUID
	saleID         uuid.UUID
	optionID       uuid.UUID
}

func newCheckoutHTTPFixture(t *testing.T) *checkoutHTTPFixture {
	t.Helper()
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	t.Cleanup(cleanup)

	cfg, err := config.Load()
	require.NoError(t, err)
	log, err := logger.NewDevelopment()
	require.NoError(t, err)

	appDB := database.NewFromPgx(db.NewFromPool(tdb.Pool()))
	deps := serverboot.InitServices(ctx, appDB, nil, nil, nil, log, cfg, false)
	require.NotNil(t, deps)
	require.NotNil(t, deps.OrderHandler)
	require.NotNil(t, deps.PaymentHandler)

	sellerID := uuid.New()
	buyerID := uuid.New()
	otherBuyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	stage5User(t, ctx, tdb, otherBuyerID)
	checkoutHTTPProfile(t, ctx, tdb, sellerID)
	checkoutHTTPProfile(t, ctx, tdb, buyerID)
	checkoutHTTPProfile(t, ctx, tdb, otherBuyerID)
	checkoutHTTPActiveSubscription(t, ctx, tdb, sellerID)
	seedShippingRateSellerProfile(t, ctx, tdb, sellerID)
	seedShippingRatePlatformConfig(t, ctx, tdb)
	checkoutHTTPAddress(t, ctx, tdb, uuid.New(), sellerID)

	addressID := uuid.New()
	checkoutHTTPAddress(t, ctx, tdb, addressID, buyerID)
	otherAddressID := uuid.New()
	checkoutHTTPAddress(t, ctx, tdb, otherAddressID, otherBuyerID)

	productID, saleID := sqActiveForSale(t, ctx, tdb, sellerID, "Quote HTTP Koi", 2)
	optionID := stage5Shipping(t, ctx, tdb, sellerID, productID)
	configSvc := platformconfigApp.NewConfigService(platformconfigRepo.NewPlatformConfigRepository())
	pricingSvc := pricingtokenApp.NewPricingTokenService(configSvc)

	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO payment_methods
				(method_code, display_name, enabled, fee_type, flat_amount_rupiah, percent_bps,
				 min_fee_rupiah, max_fee_rupiah, midtrans_channels, sort_order,
				 rate_source, rate_source_note)
			VALUES
				('bank_transfer', 'Transfer Bank', true, 'flat', 4000, 0,
				 NULL, NULL, ARRAY['bca_va'], 10, 'public_baseline', 'test seed')
			ON CONFLICT (method_code) DO UPDATE
			SET fee_type = 'flat', flat_amount_rupiah = 4000, percent_bps = 0,
			    min_fee_rupiah = NULL, max_fee_rupiah = NULL,
			    enabled = true, rate_source = 'public_baseline', updated_at = NOW()
		`)
		return err
	}))

	router := gin.New()
	router.Use(func(c *gin.Context) {
		if raw := c.GetHeader("X-Test-User"); raw != "" {
			id, parseErr := uuid.Parse(raw)
			if parseErr == nil {
				c.Set("user_id", id)
			}
		}
		c.Next()
	})
	api := router.Group("/api/v1")
	api.GET("/payments/pre-order-methods", deps.PaymentHandler.ListPreOrderPaymentMethods)
	api.POST("/orders", deps.OrderHandler.CreateOrder)

	return &checkoutHTTPFixture{
		ctx:            ctx,
		tdb:            tdb,
		deps:           deps,
		router:         router,
		pricingSvc:     pricingSvc,
		sellerID:       sellerID,
		buyerID:        buyerID,
		otherBuyerID:   otherBuyerID,
		addressID:      addressID,
		otherAddressID: otherAddressID,
		productID:      productID,
		saleID:         saleID,
		optionID:       optionID,
	}
}

func (f *checkoutHTTPFixture) newPricingToken(t *testing.T, buyerID, addressID uuid.UUID) uuid.UUID {
	t.Helper()
	var token uuid.UUID
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		res, err := f.pricingSvc.GenerateForForSale(f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
			UserID:          buyerID,
			ProductID:       f.productID,
			SourceType:      "for_sale",
			SourceID:        f.saleID,
			Quantity:        1,
			ShippingSetupID: &f.optionID,
			AddressID:       addressID,
		})
		if err != nil {
			return err
		}
		token = res.Token
		return nil
	}))
	return token
}

type preOrderHTTPResponse struct {
	Success bool `json:"success"`
	Data    struct {
		PricingToken string `json:"pricing_token"`
		EscrowAmount int64  `json:"escrow_amount"`
		Methods      []struct {
			MethodCode         string `json:"method_code"`
			BuyerPaymentFee    int64  `json:"buyer_payment_fee_amount"`
			FinalPayableAmount int64  `json:"final_payable_amount"`
			QuoteVersion       string `json:"quote_version"`
			FeeDisclosure      struct {
				Label string `json:"label"`
			} `json:"fee_disclosure"`
		} `json:"methods"`
	} `json:"data"`
}

func (f *checkoutHTTPFixture) listPreOrderMethods(t *testing.T, token uuid.UUID) preOrderHTTPResponse {
	return f.listPreOrderMethodsFor(t, f.buyerID, token)
}

func (f *checkoutHTTPFixture) listPreOrderMethodsFor(t *testing.T, userID, token uuid.UUID) preOrderHTTPResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/payments/pre-order-methods?pricing_token="+token.String(), nil)
	req.Header.Set("X-Test-User", userID.String())
	f.router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var body preOrderHTTPResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.True(t, body.Success)
	return body
}

func TestPrivateForSaleCheckout_RevalidatesRecipientInsideOrderTransaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	// Issue while the surface is Public, then change its persisted authority.
	// This is the replay case issuance-only checks cannot protect.
	wrongBuyerToken := f.newPricingToken(t, f.otherBuyerID, f.otherAddressID)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, f.saleID, f.buyerID)
		return err
	}))

	// Issuance itself is denied for an unrelated buyer once Private is persisted.
	issuanceErr := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.GenerateForForSale(f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
			UserID: f.otherBuyerID, ProductID: f.productID, SourceType: "for_sale", SourceID: f.saleID,
			Quantity: 1, ShippingSetupID: &f.optionID, AddressID: f.otherAddressID,
		})
		return err
	})
	require.Error(t, issuanceErr)

	wrongMethods := f.listPreOrderMethodsFor(t, f.otherBuyerID, wrongBuyerToken)
	wrongResponse := f.postOrder(t, f.otherBuyerID, wrongBuyerToken, wrongMethods.Data.Methods[0].QuoteVersion, "private-wrong-buyer")
	require.NotEqual(t, http.StatusCreated, wrongResponse.Code, wrongResponse.Body.String())
	require.Equal(t, 0, f.orderCount(t, wrongBuyerToken), "unauthorized checkout must not persist a partial order")
	var stockAfterDenied int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&stockAfterDenied))
	require.Equal(t, 2, stockAfterDenied, "denied checkout must not mutate stock")

	// The exact recipient still completes the ordinary order flow.
	exactToken := f.newPricingToken(t, f.buyerID, f.addressID)
	exactMethods := f.listPreOrderMethods(t, exactToken)
	wrongActorResponse := f.postOrderWithAddress(t, f.otherBuyerID, f.otherAddressID, exactToken,
		exactMethods.Data.Methods[0].QuoteVersion, "private-valid-token-wrong-actor")
	require.NotEqual(t, http.StatusCreated, wrongActorResponse.Code, wrongActorResponse.Body.String())
	require.Equal(t, 0, f.orderCount(t, exactToken), "another buyer must not use the recipient's valid token")
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&stockAfterDenied))
	require.Equal(t, 2, stockAfterDenied, "wrong-token-buyer rejection must not mutate stock")

	exactResponse := f.postOrder(t, f.buyerID, exactToken, exactMethods.Data.Methods[0].QuoteVersion, "private-exact-buyer")
	require.Equal(t, http.StatusCreated, exactResponse.Code, exactResponse.Body.String())
	require.Equal(t, 1, f.orderCount(t, exactToken))
	var initialOrder struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(exactResponse.Body.Bytes(), &initialOrder))

	// Existing anti-replay recovery returns the existing order to its buyer,
	// but does not create a second one.
	replayResponse := f.postOrder(t, f.buyerID, exactToken, exactMethods.Data.Methods[0].QuoteVersion, "private-exact-replay")
	require.Equal(t, http.StatusCreated, replayResponse.Code, replayResponse.Body.String())
	require.Equal(t, 1, f.orderCount(t, exactToken))
	var replayedOrder struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(replayResponse.Body.Bytes(), &replayedOrder))
	require.Equal(t, initialOrder.Data.ID, replayedOrder.Data.ID, "same authorized replay must return the existing order")

	wrongActorReplay := f.postOrderWithAddress(t, f.otherBuyerID, f.otherAddressID, exactToken,
		exactMethods.Data.Methods[0].QuoteVersion, "private-used-token-wrong-actor")
	require.NotEqual(t, http.StatusCreated, wrongActorReplay.Code, wrongActorReplay.Body.String())
	require.Equal(t, 1, f.orderCount(t, exactToken))

	// A token's existing-order recovery is also subject to the persisted current
	// recipient. Changing the recipient makes the former buyer's replay fail.
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET recipient_buyer_id=$2 WHERE id=$1`, f.saleID, f.otherBuyerID)
		return err
	}))
	formerRecipientReplay := f.postOrder(t, f.buyerID, exactToken, exactMethods.Data.Methods[0].QuoteVersion, "private-recipient-changed-replay")
	require.NotEqual(t, http.StatusCreated, formerRecipientReplay.Code, formerRecipientReplay.Body.String())
	require.Equal(t, 1, f.orderCount(t, exactToken))
}

func TestPrivateForSaleCheckout_QuoteCannotBeReplayedByAnotherBuyer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `UPDATE for_sales SET visibility='private', recipient_buyer_id=$2 WHERE id=$1`, f.saleID, f.buyerID)
		return err
	}))
	selfPurchaseErr := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.GenerateForForSale(f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
			UserID: f.sellerID, ProductID: f.productID, SourceType: "for_sale", SourceID: f.saleID,
			Quantity: 1, ShippingSetupID: &f.optionID,
		})
		return err
	})
	require.Error(t, selfPurchaseErr, "seller self-purchase must remain rejected")
	chatID := sqSeedRoom(t, f.ctx, f.tdb, f.sellerID, f.buyerID)
	city, province, note := "3171", "31", "Checkout quote"
	quote := shippingQuoteEntity.NewShippingQuote(
		chatID, f.productID, "for_sale", f.saleID, f.sellerID, f.buyerID,
		money.New(20_000), &note, &city, &province, time.Now().Add(time.Hour),
	)
	quote.TransportType = "train"
	quote.CourierName = "Bus Kencana"
	sqCreateQuote(t, f.ctx, f.tdb, quote)

	var token uuid.UUID
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		preview, err := f.pricingSvc.GenerateForForSale(f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
			UserID: f.buyerID, ProductID: f.productID, SourceType: "for_sale", SourceID: f.saleID,
			Quantity: 1, ShippingQuoteID: &quote.ID, ChatID: &chatID, AddressID: f.addressID,
		})
		if err != nil {
			return err
		}
		token = preview.Token
		return nil
	}))
	methods := f.listPreOrderMethods(t, token)
	wrongBuyer := f.postQuoteOrder(t, f.otherBuyerID, f.otherAddressID, token, quote.ID,
		methods.Data.Methods[0].QuoteVersion, "private-quote-wrong-buyer")
	require.NotEqual(t, http.StatusCreated, wrongBuyer.Code, wrongBuyer.Body.String())
	require.Equal(t, 0, f.orderCount(t, token), "wrong buyer must not create an order with the recipient's quote token")
	var stock int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx, `SELECT quantity_available FROM for_sales WHERE id=$1`, f.saleID).Scan(&stock))
	require.Equal(t, 2, stock)
	status, usedAt := sqQuoteStatus(t, f.ctx, f.tdb, quote.ID)
	require.Equal(t, string(shippingQuoteEntity.QuoteStatusActive), status)
	require.Nil(t, usedAt)

	exactBuyer := f.postQuoteOrder(t, f.buyerID, f.addressID, token, quote.ID,
		methods.Data.Methods[0].QuoteVersion, "private-quote-exact-buyer")
	require.Equal(t, http.StatusCreated, exactBuyer.Code, exactBuyer.Body.String())
	require.Equal(t, 1, f.orderCount(t, token))
	status, usedAt = sqQuoteStatus(t, f.ctx, f.tdb, quote.ID)
	require.Equal(t, string(shippingQuoteEntity.QuoteStatusUsed), status)
	require.NotNil(t, usedAt)
}

func (f *checkoutHTTPFixture) postOrder(
	t *testing.T,
	userID uuid.UUID,
	token uuid.UUID,
	quoteVersion string,
	idempotencyKey string,
) *httptest.ResponseRecorder {
	return f.postOrderWithAddress(t, userID, f.addressID, token, quoteVersion, idempotencyKey)
}

func (f *checkoutHTTPFixture) postOrderWithAddress(
	t *testing.T,
	userID, addressID, token uuid.UUID,
	quoteVersion string,
	idempotencyKey string,
) *httptest.ResponseRecorder {
	return f.postOrderPayload(t, userID, addressID, token, quoteVersion, idempotencyKey, nil)
}

func (f *checkoutHTTPFixture) postQuoteOrder(
	t *testing.T,
	userID, addressID, token, quoteID uuid.UUID,
	quoteVersion string,
	idempotencyKey string,
) *httptest.ResponseRecorder {
	t.Helper()
	quoteIDString := quoteID.String()
	return f.postOrderPayload(t, userID, addressID, token, quoteVersion, idempotencyKey, &quoteIDString)
}

func (f *checkoutHTTPFixture) postOrderPayload(
	t *testing.T,
	userID, addressID, token uuid.UUID,
	quoteVersion string,
	idempotencyKey string,
	shippingQuoteID *string,
) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]any{
		"product_id":          f.productID.String(),
		"source_type":         "for_sale",
		"source_id":           f.saleID.String(),
		"quantity":            1,
		"address_id":          addressID.String(),
		"pricing_token":       token.String(),
		"payment_method_code": "bank_transfer",
		"recipient_name":      "Budi Penerima",
		"recipient_phone":     "081234567890",
	}
	if shippingQuoteID != nil {
		payload["shipping_quote_id"] = *shippingQuoteID
	} else {
		payload["shipping_option_id"] = f.optionID.String()
	}
	if quoteVersion != "" {
		payload["payment_method_quote_version"] = quoteVersion
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", userID.String())
	req.Header.Set("Idempotency-Key", idempotencyKey)
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *checkoutHTTPFixture) orderCount(t *testing.T, token uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT COUNT(*) FROM orders WHERE pricing_token_id = $1`, token).Scan(&count))
	return count
}

func (f *checkoutHTTPFixture) newAuctionToken(
	t *testing.T,
	winnerID, addressID, auctionID, optionID uuid.UUID,
) (uuid.UUID, int64) {
	t.Helper()
	var token uuid.UUID
	var escrow int64
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		res, err := f.pricingSvc.GenerateForAuction(f.ctx, tx, &pricingtokenApp.GenerateForAuctionRequest{
			UserID:          winnerID,
			AuctionID:       auctionID,
			AddressID:       addressID,
			ShippingSetupID: optionID,
		})
		if err != nil {
			return err
		}
		token = res.Token
		escrow = res.PricingSnapshot.EscrowAmount.Int64()
		return nil
	}))
	return token, escrow
}

func (f *checkoutHTTPFixture) postBidWinOrder(
	t *testing.T,
	userID, productID, auctionID, addressID, optionID, token uuid.UUID,
	idempotencyKey string,
) *httptest.ResponseRecorder {
	t.Helper()
	payload := map[string]any{
		"product_id":         productID.String(),
		"source_type":        "auction",
		"source_id":          auctionID.String(),
		"quantity":           1,
		"address_id":         addressID.String(),
		"shipping_option_id": optionID.String(),
		"pricing_token":      token.String(),
		"recipient_name":     "Budi Penerima",
		"recipient_phone":    "081234567890",
	}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", userID.String())
	req.Header.Set("Idempotency-Key", idempotencyKey)
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *checkoutHTTPFixture) orderPaymentMethod(t *testing.T, token uuid.UUID) *string {
	t.Helper()
	var code *string
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT payment_method_code FROM orders WHERE pricing_token_id = $1`, token).Scan(&code))
	return code
}

func (f *checkoutHTTPFixture) orderAmounts(t *testing.T, token uuid.UUID) (fee, total int64) {
	t.Helper()
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT service_fee_amount, total_payable_amount FROM orders WHERE pricing_token_id = $1`,
		token).Scan(&fee, &total))
	return fee, total
}

// FULL HTTP: GET /payments/pre-order-methods → POST /orders. No direct binder
// call. The test proves stale/missing quotes are rejected before any order row,
// and a re-disclosed quote creates the order with the disclosed snapshot.
func TestCheckoutHTTP_QuoteVersionSnapshotAndRejection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)
	token := f.newPricingToken(t, f.buyerID, f.addressID)

	initial := f.listPreOrderMethods(t, token)
	var initialMethod = initial.Data.Methods[0]
	require.Equal(t, "bank_transfer", initialMethod.MethodCode)
	require.Equal(t, int64(4_000), initialMethod.BuyerPaymentFee)
	require.Equal(t, initial.Data.EscrowAmount+4_000, initialMethod.FinalPayableAmount)
	require.NotEmpty(t, initialMethod.QuoteVersion)
	require.Equal(t, "", initialMethod.FeeDisclosure.Label,
		"flat fee must not claim a percentage")

	// Ownership: another user cannot use this buyer's pricing token.
	otherResp := f.postOrder(t, f.otherBuyerID, token, initialMethod.QuoteVersion, "quote-other-user")
	require.NotEqual(t, http.StatusCreated, otherResp.Code, otherResp.Body.String())
	require.Equal(t, 0, f.orderCount(t, token))

	// Admin changes the fee after disclosure.
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := tx.Exec(f.ctx, `
			UPDATE payment_methods
			SET flat_amount_rupiah = 9999, updated_at = NOW()
			WHERE method_code = 'bank_transfer'
		`)
		return err
	}))

	staleResp := f.postOrder(t, f.buyerID, token, initialMethod.QuoteVersion, "quote-stale")
	require.Equal(t, http.StatusConflict, staleResp.Code, staleResp.Body.String())
	require.Contains(t, staleResp.Body.String(), "PAYMENT_METHOD_QUOTE_CHANGED")
	require.Equal(t, 0, f.orderCount(t, token))

	missingResp := f.postOrder(t, f.buyerID, token, "", "quote-missing")
	require.Equal(t, http.StatusBadRequest, missingResp.Code, missingResp.Body.String())
	require.Contains(t, missingResp.Body.String(), "PAYMENT_METHOD_QUOTE_REQUIRED")
	require.Equal(t, 0, f.orderCount(t, token))

	// Buyer re-discloses after admin change: new nominal + new version.
	refreshed := f.listPreOrderMethods(t, token)
	var refreshedMethod = refreshed.Data.Methods[0]
	require.Equal(t, "bank_transfer", refreshedMethod.MethodCode)
	require.Equal(t, int64(9_999), refreshedMethod.BuyerPaymentFee)
	require.NotEqual(t, initialMethod.QuoteVersion, refreshedMethod.QuoteVersion)
	require.Equal(t, refreshed.Data.EscrowAmount+9_999, refreshedMethod.FinalPayableAmount)

	created := f.postOrder(t, f.buyerID, token, refreshedMethod.QuoteVersion, "quote-new")
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	require.Equal(t, 1, f.orderCount(t, token))
	fee, total := f.orderAmounts(t, token)
	require.Equal(t, int64(9_999), fee)
	require.Equal(t, refreshedMethod.FinalPayableAmount, total)

	// Same pricing token + same idempotency key returns the SAME order, not a
	// second row (idempotency/consumption regression).
	replayed := f.postOrder(t, f.buyerID, token, refreshedMethod.QuoteVersion, "quote-new")
	require.Equal(t, http.StatusCreated, replayed.Code, replayed.Body.String())
	require.Equal(t, 1, f.orderCount(t, token))
}

// FULL HTTP: an auction bid-win order binds no method at creation. It must not
// require the pre-order payment-method quote; the first POST /payments later
// binds the method and fee.
func TestCheckoutHTTP_BidWinNeedsNoPreOrderQuote(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newCheckoutHTTPFixture(t)

	auctionProduct := sqSeedAuctionProduct(t, f.ctx, f.tdb, f.sellerID, "Quote HTTP Auction Koi")
	const winningBid int64 = 100_000
	auctionID := sqSeedWaitingSettlementAuction(
		t, f.ctx, f.tdb, f.sellerID, auctionProduct, f.buyerID, winningBid,
	)
	sqSeedWinningBid(t, f.ctx, f.tdb, auctionID, f.buyerID, winningBid)
	optionID := stage5Shipping(t, f.ctx, f.tdb, f.sellerID, auctionProduct)
	token, escrow := f.newAuctionToken(t, f.buyerID, f.addressID, auctionID, optionID)

	rec := f.postBidWinOrder(
		t, f.buyerID, auctionProduct, auctionID, f.addressID, optionID,
		token, "bid-win-no-quote",
	)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Equal(t, 1, f.orderCount(t, token))
	require.Nil(t, f.orderPaymentMethod(t, token),
		"bid-win order must remain unbound until the first POST /payments")

	fee, total := f.orderAmounts(t, token)
	require.Equal(t, int64(0), fee)
	require.Equal(t, escrow, total,
		"bid-win order carries the pre-fee escrow total; no pre-order quote fee is applied")
}
