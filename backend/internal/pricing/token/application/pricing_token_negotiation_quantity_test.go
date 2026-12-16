package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	forSaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forSalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	negotiationentity "github.com/hishumi/backend/internal/commerce/negotiation/entity"
	negotiationrepo "github.com/hishumi/backend/internal/commerce/negotiation/repository"
	shippingentity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingrepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	addressrepo "github.com/hishumi/backend/internal/identity/address/repository"
	platformconfigapp "github.com/hishumi/backend/internal/platform/config/application"
	platformconfigentity "github.com/hishumi/backend/internal/platform/config/entity"
	platformconfigrepo "github.com/hishumi/backend/internal/platform/config/infrastructure/repository"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"
	pricingtokenrepo "github.com/hishumi/backend/internal/pricing/token/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// ============================================================================
// NEGOTIATION QUANTITY — OWNER TRUTH
//
// The agreed negotiation price is PER UNIT: subtotal = accepted_price × qty.
// The client may only choose the quantity; the unit price always comes from
// the session's accepted_price (never the listing price). These tests prove the
// preview/token produce the same subtotal the order will read (order quantity
// and subtotal come from the token).
// ============================================================================

type negoSessionRepoStub struct {
	negotiationrepo.Repository
	session *negotiationentity.NegotiationSession
}

func (r *negoSessionRepoStub) GetSession(_ context.Context, _ db.Tx, _ uuid.UUID) (*negotiationentity.NegotiationSession, error) {
	return r.session, nil
}

type negoForSaleRepoStub struct {
	forSalerepo.ForSaleRepository
	sale *forSaleentity.ForSale
}

func (r *negoForSaleRepoStub) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*forSaleentity.ForSale, error) {
	return r.sale, nil
}

type negoShippingSetupRepoStub struct {
	shippingrepo.ShippingSetupRepository
	setup *shippingentity.ShippingSetup
}

func (r *negoShippingSetupRepoStub) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*shippingentity.ShippingSetup, error) {
	return r.setup, nil
}

type negoCoverageRepoStub struct {
	shippingrepo.ShippingCoverageRepository
	coverage *shippingentity.ShippingCoverage
}

func (r *negoCoverageRepoStub) GetByOptionAndProvince(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*shippingentity.ShippingCoverage, error) {
	return r.coverage, nil
}

type negoAddressRepoStub struct {
	addressrepo.AddressRepository
	address *addressentity.Address
}

func (r *negoAddressRepoStub) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressentity.Address, error) {
	return r.address, nil
}

type negoTokenRepoStub struct {
	pricingtokenrepo.PricingTokenRepository
	created *pricingtokenentity.PricingToken
}

func (r *negoTokenRepoStub) CreateTx(_ context.Context, _ db.Tx, token *pricingtokenentity.PricingToken) error {
	r.created = token
	return nil
}

type negoConfigRepoStub struct {
	platformconfigrepo.Repository
}

func (r *negoConfigRepoStub) Get(_ context.Context, _ db.Tx, key string) (*platformconfigentity.Config, error) {
	return platformconfigentity.NewNumericConfig(key, decimal.NewFromInt(5), uuid.New()), nil
}

type negotiationFixture struct {
	svc       *PricingTokenService
	buyerID   uuid.UUID
	sessionID uuid.UUID
	tokenRepo *negoTokenRepoStub
}

// newNegotiationFixture builds a service where the session is settleable and
// the listing price intentionally DIFFERS from the accepted deal price.
func newNegotiationFixture(accepted int64, available int, forSalePrice int64) *negotiationFixture {
	buyerID := uuid.New()
	sellerID := uuid.New()
	sessionID := uuid.New()
	forSaleID := uuid.New()
	productID := uuid.New()
	acceptedPrice := accepted

	session := &negotiationentity.NegotiationSession{
		ID:            sessionID,
		ForSaleID:     forSaleID,
		BuyerID:       buyerID,
		SellerID:      sellerID,
		Status:        negotiationentity.NegotiationStatusAccepted,
		AcceptedPrice: &acceptedPrice,
	}

	sale := &forSaleentity.ForSale{
		ID:                forSaleID,
		ProductID:         productID,
		SellerID:          sellerID,
		Status:            forSaleentity.ForSaleStatusActive,
		QuantityAvailable: available,
		PricePerUnit:      money.New(forSalePrice),
	}

	tokenRepo := &negoTokenRepoStub{}
	svc := &PricingTokenService{
		tokenRepo:       tokenRepo,
		negotiationRepo: &negoSessionRepoStub{session: session},
		forSaleRepo:     &negoForSaleRepoStub{sale: sale},
		shippingRepo: &negoShippingSetupRepoStub{setup: &shippingentity.ShippingSetup{
			ID:            uuid.New(),
			Name:          "Bus Kencana",
			TransportType: shippingentity.TransportTrain,
		}},
		coverageRepo: &negoCoverageRepoStub{coverage: &shippingentity.ShippingCoverage{
			ID:           uuid.New(),
			ProvinceCode: "31",
			ProvinceRate: money.New(15_000),
			IsAvailable:  true,
		}},
		addressRepo: &negoAddressRepoStub{address: &addressentity.Address{
			ProvinceID: "31",
			CityID:     "",
		}},
		configService: platformconfigapp.NewConfigService(&negoConfigRepoStub{}),
	}

	return &negotiationFixture{svc: svc, buyerID: buyerID, sessionID: sessionID, tokenRepo: tokenRepo}
}

func (f *negotiationFixture) request(qty int) *GenerateForNegotiationRequest {
	setupID := uuid.New()
	return &GenerateForNegotiationRequest{
		UserID:          f.buyerID,
		NegotiationID:   f.sessionID,
		Quantity:        qty,
		AddressID:       uuid.New(),
		ShippingSetupID: &setupID,
	}
}

func TestGenerateForNegotiation_SubtotalIsAcceptedPerUnitTimesQuantity(t *testing.T) {
	const accepted int64 = 50_000 // Rp 50.000 / unit
	const listing int64 = 1_250_000

	for _, qty := range []int{1, 3, 5} {
		fixture := newNegotiationFixture(accepted, 10, listing)

		resp, err := fixture.svc.GenerateForNegotiation(context.Background(), nil, fixture.request(qty))
		require.NoError(t, err, "qty=%d", qty)

		// The preview snapshot the buyer sees.
		require.Equal(t, qty, resp.PricingSnapshot.Quantity, "qty=%d quantity", qty)
		require.Equal(t, accepted, resp.PricingSnapshot.UnitPrice.Int64(),
			"qty=%d unit price must stay the per-unit accepted price", qty)
		require.Equal(t, accepted*int64(qty), resp.PricingSnapshot.Subtotal.Int64(),
			"qty=%d subtotal must be accepted × quantity", qty)

		// The persisted token — the order reads BOTH its quantity and subtotal
		// from exactly these values.
		require.NotNil(t, fixture.tokenRepo.created, "qty=%d token must be persisted", qty)
		require.Equal(t, qty, fixture.tokenRepo.created.Quantity, "qty=%d token quantity", qty)
		require.Equal(t, accepted*int64(qty), fixture.tokenRepo.created.Subtotal.Int64(),
			"qty=%d token subtotal", qty)
		require.Equal(t, accepted, fixture.tokenRepo.created.UnitPrice.Int64(),
			"qty=%d token unit price must be the accepted price, not the listing", qty)
	}
}

func TestGenerateForNegotiation_NeverUsesForSalePriceAsDealPrice(t *testing.T) {
	const accepted int64 = 50_000
	const listing int64 = 999_999 // deliberately unrelated to the deal

	fixture := newNegotiationFixture(accepted, 10, listing)
	resp, err := fixture.svc.GenerateForNegotiation(context.Background(), nil, fixture.request(3))
	require.NoError(t, err)

	require.Equal(t, accepted, resp.PricingSnapshot.UnitPrice.Int64())
	require.Equal(t, accepted*3, resp.PricingSnapshot.Subtotal.Int64())
	require.NotEqual(t, listing, resp.PricingSnapshot.UnitPrice.Int64())
}

func TestGenerateForNegotiation_InsufficientStockRejected(t *testing.T) {
	fixture := newNegotiationFixture(50_000, 2, 1_250_000) // only 2 available

	_, err := fixture.svc.GenerateForNegotiation(context.Background(), nil, fixture.request(3))
	require.Error(t, err)
	require.Contains(t, err.Error(), "insufficient stock")
	require.Nil(t, fixture.tokenRepo.created, "no token may be minted when stock is insufficient")
}

func TestGenerateForNegotiation_InvalidQuantityRejected(t *testing.T) {
	for _, qty := range []int{0, -1} {
		fixture := newNegotiationFixture(50_000, 10, 1_250_000)

		_, err := fixture.svc.GenerateForNegotiation(context.Background(), nil, fixture.request(qty))
		require.Error(t, err, "qty=%d must be rejected", qty)
		require.Contains(t, err.Error(), "invalid quantity")
		require.Nil(t, fixture.tokenRepo.created, "qty=%d must not mint a token", qty)
	}
}

func TestGenerateForNegotiation_NonSettleableSessionRejected(t *testing.T) {
	fixture := newNegotiationFixture(50_000, 10, 1_250_000)
	// Downgrade the session to a non-settleable lifecycle state.
	fixture.svc.negotiationRepo.(*negoSessionRepoStub).session.Status = negotiationentity.NegotiationStatusActive

	_, err := fixture.svc.GenerateForNegotiation(context.Background(), nil, fixture.request(1))
	require.Error(t, err)
	require.Contains(t, err.Error(), "not accepted")
	require.Nil(t, fixture.tokenRepo.created)
}
