//go:build integration

package tests

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderApp "github.com/hishumi/backend/internal/commerce/order/application"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingrepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	platformconfigApp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigRepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	pricingtokenApp "github.com/hishumi/backend/internal/pricing/token/application"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	pricingtokenRepo "github.com/hishumi/backend/internal/pricing/token/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/testdb"
)

// ============================================================================
// SHIPPING RATE CONSISTENCY — RUNTIME PROOF
//
// Business truth:
//   - a city override REPLACES the province rate (never adds);
//   - a city without an override inherits the province rate;
//   - an excluded city never produces a delivery option, preview, or order;
//   - the rate shown at checkout is the rate stored on orders.shipping_total.
//
// These tests run the REAL pricing-token authority and the REAL order-creation
// path against Postgres. Only account/role/contact gates are stubbed.
// ============================================================================

type rateProfileContactResolver struct{}

func (rateProfileContactResolver) GetContactByUserID(
	_ context.Context, _ db.Tx, userID uuid.UUID,
) (string, string, error) {
	short := userID.String()[:8]
	return "user-" + short, "081234567890", nil
}

type shippingRateFixture struct {
	ctx            context.Context
	tdb            *testdb.TestDB
	cleanup        func()
	sellerID       uuid.UUID
	buyerID        uuid.UUID
	buyerAddressID uuid.UUID
	productID      uuid.UUID
	saleID         uuid.UUID
	optionID       uuid.UUID
	pricingSvc     *pricingtokenApp.PricingTokenService
	orderSvc       *orderApp.OrderCreationService
}

func newShippingRateFixture(t *testing.T, cityCode string) *shippingRateFixture {
	t.Helper()
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)

	sellerID := uuid.New()
	buyerID := uuid.New()
	stage5User(t, ctx, tdb, sellerID)
	stage5User(t, ctx, tdb, buyerID)
	seedShippingRateSellerProfile(t, ctx, tdb, sellerID)
	seedShippingRatePlatformConfig(t, ctx, tdb)

	// Seller origin (required for the order snapshot).
	checkoutHTTPAddress(t, ctx, tdb, uuid.New(), sellerID)

	buyerAddressID := uuid.New()
	sqAddress(t, ctx, tdb, buyerAddressID, buyerID, "31", cityCode)

	productID, saleID := sqActiveForSale(
		t, ctx, tdb, sellerID, "Rate Koi "+uuid.NewString()[:8], 2,
	)
	optionID := stage5Shipping(t, ctx, tdb, sellerID, productID)

	configSvc := platformconfigApp.NewConfigService(
		platformconfigRepo.NewPlatformConfigRepository(),
	)
	orderSvc := newStage5OrderService()
	orderSvc.SetProfileContactResolver(rateProfileContactResolver{})

	return &shippingRateFixture{
		ctx:            ctx,
		tdb:            tdb,
		cleanup:        cleanup,
		sellerID:       sellerID,
		buyerID:        buyerID,
		buyerAddressID: buyerAddressID,
		productID:      productID,
		saleID:         saleID,
		optionID:       optionID,
		pricingSvc:     pricingtokenApp.NewPricingTokenService(configSvc),
		orderSvc:       orderSvc,
	}
}

func seedShippingRateSellerProfile(
	t *testing.T, ctx context.Context, tdb *testdb.TestDB, sellerID uuid.UUID,
) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO seller_profiles (id, user_id, store_name, created_at, updated_at)
			VALUES ($1, $2, 'Toko Rate', NOW(), NOW())
		`, uuid.New(), sellerID)
		return err
	}))
}

// seedShippingRatePlatformConfig restores the commission config that
// testdb.TruncateAll removes between tests. Preview generation fail-fasts when
// this key is missing.
func seedShippingRatePlatformConfig(t *testing.T, ctx context.Context, tdb *testdb.TestDB) {
	t.Helper()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO platform_configs (key, value_numeric, value_text, updated_by, updated_at)
			VALUES ('for_sale_commission_percent', 4, NULL, NULL, 0),
			       ('auction_commission_percent', 4, NULL, NULL, 0)
			ON CONFLICT (key) DO UPDATE SET value_numeric = EXCLUDED.value_numeric
		`)
		return err
	}))
}

func shippingRateCoverageID(
	t *testing.T, ctx context.Context, tdb *testdb.TestDB, optionID uuid.UUID,
) uuid.UUID {
	t.Helper()
	var coverageID uuid.UUID
	require.NoError(t, tdb.Pool().QueryRow(ctx, `
		SELECT id FROM shipping_coverages
		WHERE shipping_option_id = $1 AND province_code = '31'
	`, optionID).Scan(&coverageID))
	return coverageID
}

func seedShippingRateCityOverride(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	optionID uuid.UUID,
	cityCode string,
	rate *int64,
	available bool,
) {
	t.Helper()
	coverageID := shippingRateCoverageID(t, ctx, tdb, optionID)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO shipping_city_overrides (
				id, shipping_coverage_id, city_code, city_name,
				rate, is_available, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		`, uuid.New(), coverageID, cityCode, "Kota "+cityCode, rate, available)
		return err
	}))
}

func updateShippingRateCityAvailability(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	optionID uuid.UUID,
	cityCode string,
	available bool,
) {
	t.Helper()
	coverageID := shippingRateCoverageID(t, ctx, tdb, optionID)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE shipping_city_overrides
			SET is_available = $3, updated_at = NOW()
			WHERE shipping_coverage_id = $1 AND city_code = $2
		`, coverageID, cityCode, available)
		return err
	}))
}

func updateShippingRateCityRate(
	t *testing.T,
	ctx context.Context,
	tdb *testdb.TestDB,
	optionID uuid.UUID,
	cityCode string,
	rate int64,
) {
	t.Helper()
	coverageID := shippingRateCoverageID(t, ctx, tdb, optionID)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE shipping_city_overrides
			SET rate = $3, updated_at = NOW()
			WHERE shipping_coverage_id = $1 AND city_code = $2
		`, coverageID, cityCode, rate)
		return err
	}))
}

func generateShippingRateToken(
	t *testing.T,
	f *shippingRateFixture,
) (*pricingtokenentity.PricingToken, *pricingtokenApp.GenerateForForSaleResponse) {
	t.Helper()
	var preview *pricingtokenApp.GenerateForForSaleResponse
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		preview, err = f.pricingSvc.GenerateForForSale(
			f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
				UserID:          f.buyerID,
				ProductID:       f.productID,
				SourceType:      "for_sale",
				SourceID:        f.saleID,
				Quantity:        1,
				ShippingSetupID: &f.optionID,
				AddressID:       f.buyerAddressID,
			},
		)
		return err
	}))

	var token *pricingtokenentity.PricingToken
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var err error
		token, err = pricingtokenRepo.NewPricingTokenRepository().GetByToken(
			f.ctx, tx, preview.Token,
		)
		return err
	}))
	return token, preview
}

func orderSnapshotFromShippingToken(
	t *testing.T,
	token *pricingtokenentity.PricingToken,
) *orderApp.PricingSnapshot {
	t.Helper()

	source := "for_sale"
	var addressSnapshot *addressentity.AddressSnapshot
	if len(token.AddressSnapshot) > 0 {
		var snapshot addressentity.AddressSnapshot
		if err := json.Unmarshal(token.AddressSnapshot, &snapshot); err == nil {
			addressSnapshot = &snapshot
		}
	}

	return &orderApp.PricingSnapshot{
		UnitPrice:               token.UnitPrice,
		Subtotal:                token.Subtotal,
		ShippingTotal:           token.ShippingTotal,
		CommissionPercent:       token.CommissionPercent,
		CommissionAmount:        token.CommissionAmount,
		EscrowAmount:            token.EscrowAmount,
		ServiceFeeAmount:        token.ServiceFeeAmount,
		TotalPayableAmount:      token.TotalPayableAmount,
		DiscountAmount:          token.DiscountAmount,
		DiscountedProductAmount: token.DiscountedProductAmount,
		ShippingSetupName:       token.ShippingSetupName,
		ShippingTransportType:   token.ShippingTransportType,
		AddressSnapshot:         addressSnapshot,
		ShippingSource:          &source,
		ShippingQuoteID:         token.ShippingQuoteID,
		ChatID:                  token.ChatID,
		AuctionID:               token.AuctionID,
		NegotiationID:           token.NegotiationID,
		TokenID:                 token.Token,
		PaymentMethod:           orderApp.PaymentMethodInstant,
	}
}

func createShippingRateOrder(
	t *testing.T,
	f *shippingRateFixture,
	snapshot *orderApp.PricingSnapshot,
) (*orderentity.Order, error) {
	t.Helper()
	var order *orderentity.Order
	err := f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		var innerErr error
		order, innerErr = f.orderSvc.CreateFromSaleSurface(
			f.ctx, tx, orderApp.CreateFromSaleSurfaceInput{
				ProductID:       f.productID,
				SourceType:      orderentity.OrderSourceForSale,
				SourceID:        f.saleID,
				BuyerID:         f.buyerID,
				Quantity:        1,
				AddressID:       f.buyerAddressID,
				ShippingSetupID: f.optionID,
				PricingSnapshot: snapshot,
				RecipientName:   orderRecipientName(),
				RecipientPhone:  orderRecipientPhone(),
			},
		)
		return innerErr
	})
	return order, err
}

func shippingRateInt64Ptr(v int64) *int64 { return &v }

// TestShippingRate_CityOverride_PreviewAndOrderConsistent proves that a city
// override is used by the preview AND persisted untouched on the order.
func TestShippingRate_CityOverride_PreviewAndOrderConsistent(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()

	seedShippingRateCityOverride(
		t, f.ctx, f.tdb, f.optionID, "3171",
		shippingRateInt64Ptr(17_500), true,
	)

	token, preview := generateShippingRateToken(t, f)
	require.Equal(t, int64(17_500), preview.PricingSnapshot.ShippingTotal.Int64(),
		"preview must use the city override rate")
	require.NotEqual(t, int64(32_500), preview.PricingSnapshot.ShippingTotal.Int64(),
		"preview must never add the override to the province rate")
	require.Equal(t, int64(17_500), token.ShippingTotal.Int64(),
		"the persisted token must carry the same effective rate")

	// Mirror POST /orders: validate the token before creating the order.
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.ValidateForOrderLocked(
			f.ctx, tx, token.Token, f.buyerID, f.productID,
			"for_sale", f.saleID, 1, f.buyerAddressID, f.optionID,
		)
		return err
	}))

	order, err := createShippingRateOrder(t, f, orderSnapshotFromShippingToken(t, token))
	require.NoError(t, err)
	require.Equal(t, int64(17_500), order.ShippingTotal.Int64(),
		"the order must persist the same rate the buyer saw at checkout")

	var storedShippingTotal int64
	require.NoError(t, f.tdb.Pool().QueryRow(f.ctx,
		`SELECT shipping_total FROM orders WHERE id = $1`, order.ID).
		Scan(&storedShippingTotal))
	require.Equal(t, int64(17_500), storedShippingTotal,
		"orders.shipping_total must equal the preview rate")
}

// TestShippingRate_CityWithoutOverride_InheritsProvinceRate proves the default
// inheritance path end-to-end.
func TestShippingRate_CityWithoutOverride_InheritsProvinceRate(t *testing.T) {
	f := newShippingRateFixture(t, "3172")
	defer f.cleanup()

	token, preview := generateShippingRateToken(t, f)
	require.Equal(t, int64(15_000), preview.PricingSnapshot.ShippingTotal.Int64(),
		"a city without an override must inherit the 15.000 province rate")

	order, err := createShippingRateOrder(t, f, orderSnapshotFromShippingToken(t, token))
	require.NoError(t, err)
	require.Equal(t, int64(15_000), order.ShippingTotal.Int64())
}

// TestShippingRate_ExcludedCity_RejectedByPreviewAndOrder proves an excluded
// city can never produce a preview or a successful order.
func TestShippingRate_ExcludedCity_RejectedByPreviewAndOrder(t *testing.T) {
	f := newShippingRateFixture(t, "3173")
	defer f.cleanup()

	seedShippingRateCityOverride(
		t, f.ctx, f.tdb, f.optionID, "3173", nil, false,
	)

	// Preview must fail before minting a token.
	require.Error(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		_, err := f.pricingSvc.GenerateForForSale(
			f.ctx, tx, &pricingtokenApp.GenerateForForSaleRequest{
				UserID:          f.buyerID,
				ProductID:       f.productID,
				SourceType:      "for_sale",
				SourceID:        f.saleID,
				Quantity:        1,
				ShippingSetupID: &f.optionID,
				AddressID:       f.buyerAddressID,
			},
		)
		return err
	}), "an excluded city must not produce a shipping preview")

	// Order creation must independently reject the same destination, even with
	// a token snapshot that claims the option is usable.
	snapshot := stage5Snapshot(uuid.New(), 100_000)
	stage5PricingToken(t, f.ctx, f.tdb, snapshot, f.buyerID, f.buyerAddressID, f.optionID)

	_, err := createShippingRateOrder(t, f, snapshot)
	require.Error(t, err)
	require.ErrorIs(t, err, shippingApp.ErrShippingSetupUnavailable,
		"order creation must reject an excluded city")
}

// TestShippingRate_StaleAvailability_CannotBypassOrderValidation proves that a
// token minted while the city was available cannot create an order after the
// seller marks it unavailable.
func TestShippingRate_StaleAvailability_CannotBypassOrderValidation(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()

	seedShippingRateCityOverride(
		t, f.ctx, f.tdb, f.optionID, "3171",
		shippingRateInt64Ptr(17_500), true,
	)
	token, _ := generateShippingRateToken(t, f)

	// Seller excludes the city after the buyer previewed.
	updateShippingRateCityAvailability(t, f.ctx, f.tdb, f.optionID, "3171", false)

	_, err := createShippingRateOrder(t, f, orderSnapshotFromShippingToken(t, token))
	require.Error(t, err)
	require.ErrorIs(t, err, shippingApp.ErrShippingSetupUnavailable,
		"an old token must not bypass the current availability check")
}

// TestShippingRate_RateChange_FreshPreviewUsesNewRate documents the pricing
// token contract: a NEW preview picks up the changed rate, while an OLD token
// keeps the rate the buyer agreed to (the snapshot is immutable).
func TestShippingRate_RateChange_FreshPreviewUsesNewRate(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()

	seedShippingRateCityOverride(
		t, f.ctx, f.tdb, f.optionID, "3171",
		shippingRateInt64Ptr(17_500), true,
	)
	oldToken, oldPreview := generateShippingRateToken(t, f)
	require.Equal(t, int64(17_500), oldPreview.PricingSnapshot.ShippingTotal.Int64())

	updateShippingRateCityRate(t, f.ctx, f.tdb, f.optionID, "3171", 20_000)

	newToken, newPreview := generateShippingRateToken(t, f)
	require.Equal(t, int64(20_000), newPreview.PricingSnapshot.ShippingTotal.Int64(),
		"a fresh preview must use the current override rate")
	require.Equal(t, int64(20_000), newToken.ShippingTotal.Int64())

	// The old token is a price agreement: it must not silently blend the new
	// rate into an order the buyer did not preview.
	order, err := createShippingRateOrder(t, f, orderSnapshotFromShippingToken(t, oldToken))
	require.NoError(t, err)
	require.Equal(t, int64(17_500), order.ShippingTotal.Int64(),
		"an old token keeps its immutable snapshot rate")
}

// TestShippingRate_DeliveryCheckAndPreviewAgree proves the SELECTION path
// (/shipping/check) and the PREVIEW path resolve the same city override.
func TestShippingRate_DeliveryCheckAndPreviewAgree(t *testing.T) {
	f := newShippingRateFixture(t, "3171")
	defer f.cleanup()

	seedShippingRateCityOverride(
		t, f.ctx, f.tdb, f.optionID, "3171",
		shippingRateInt64Ptr(17_500), true,
	)

	optionRepo := shippingrepo.NewShippingSetupRepository()
	shippingSvc := shippingApp.NewShippingService(
		optionRepo,
		shippingrepo.NewShippingCoverageRepository(),
		shippingrepo.NewCityOverrideRepository(),
		shippingrepo.NewProductShippingSetupRepository(optionRepo),
	)

	var selectedRate int64
	require.NoError(t, f.tdb.WithTx(f.ctx, func(tx db.Tx) error {
		options, err := shippingSvc.CheckDeliveryAvailability(
			f.ctx, tx, shippingApp.CheckDeliveryAvailabilityInput{
				ProductID:    f.productID,
				ProvinceCode: "31",
				CityCode:     "3171",
			},
		)
		if err != nil {
			return err
		}
		require.Len(t, options, 1)
		selectedRate = options[0].Rate
		return nil
	}))

	_, preview := generateShippingRateToken(t, f)
	require.Equal(t, selectedRate, preview.PricingSnapshot.ShippingTotal.Int64(),
		"/shipping/check and pricing preview must agree for the same destination")
}
