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
// NEGOTIATION CHECKOUT — TOKEN IDENTITY CONTRACT
//
// A negotiation is a PRICE AGREEMENT, not a purchase surface. The pricing token
// therefore binds to the ForSale sale surface (source_type="for_sale",
// source_id=for_sale_id) exactly like a direct purchase, and carries the
// negotiation_id as the price-agreement context. These proofs run the REAL
// producer (GenerateForNegotiation) and the REAL consumer
// (PricingTokenService.ValidateForOrderLocked — the exact method POST /orders
// calls before creating an order).
// ============================================================================

type negIdentitySessionRepo struct {
	negotiationrepo.Repository
	session *negotiationentity.NegotiationSession
}

func (r *negIdentitySessionRepo) GetSession(_ context.Context, _ db.Tx, _ uuid.UUID) (*negotiationentity.NegotiationSession, error) {
	return r.session, nil
}

type negIdentityForSaleRepo struct {
	forSalerepo.ForSaleRepository
	sale *forSaleentity.ForSale
}

func (r *negIdentityForSaleRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*forSaleentity.ForSale, error) {
	return r.sale, nil
}

type negIdentityShippingRepo struct {
	shippingrepo.ShippingSetupRepository
	setup *shippingentity.ShippingSetup
}

func (r *negIdentityShippingRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*shippingentity.ShippingSetup, error) {
	return r.setup, nil
}

type negIdentityCoverageRepo struct {
	shippingrepo.ShippingCoverageRepository
	coverage *shippingentity.ShippingCoverage
}

func (r *negIdentityCoverageRepo) GetByOptionAndProvince(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*shippingentity.ShippingCoverage, error) {
	return r.coverage, nil
}

type negIdentityAddressRepo struct {
	addressrepo.AddressRepository
	address *addressentity.Address
}

func (r *negIdentityAddressRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*addressentity.Address, error) {
	return r.address, nil
}

type negIdentityTokenRepo struct {
	pricingtokenrepo.PricingTokenRepository
	created *pricingtokenentity.PricingToken
}

func (r *negIdentityTokenRepo) CreateTx(_ context.Context, _ db.Tx, token *pricingtokenentity.PricingToken) error {
	r.created = token
	return nil
}

func (r *negIdentityTokenRepo) GetByTokenForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*pricingtokenentity.PricingToken, error) {
	return r.created, nil
}

type negIdentityConfigRepo struct {
	platformconfigrepo.Repository
}

func (r *negIdentityConfigRepo) Get(_ context.Context, _ db.Tx, key string) (*platformconfigentity.Config, error) {
	return platformconfigentity.NewNumericConfig(key, decimal.NewFromInt(5), uuid.New()), nil
}

func TestNegotiationCheckout_TokenIdentityIsSaleSurface(t *testing.T) {
	buyerID := uuid.New()
	sellerID := uuid.New()
	sessionID := uuid.New()
	forSaleID := uuid.New()
	productID := uuid.New()
	addressID := uuid.New()
	setupID := uuid.New()
	acceptedPrice := int64(50_000)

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
		QuantityAvailable: 5,
		PricePerUnit:      money.New(1_250_000),
	}

	tokenRepo := &negIdentityTokenRepo{}
	svc := &PricingTokenService{
		tokenRepo:       tokenRepo,
		negotiationRepo: &negIdentitySessionRepo{session: session},
		forSaleRepo:     &negIdentityForSaleRepo{sale: sale},
		shippingRepo: &negIdentityShippingRepo{setup: &shippingentity.ShippingSetup{
			ID:            setupID,
			Name:          "Bus Kencana",
			TransportType: shippingentity.TransportTrain,
		}},
		coverageRepo: &negIdentityCoverageRepo{coverage: &shippingentity.ShippingCoverage{
			ID:           uuid.New(),
			ProvinceCode: "31",
			ProvinceRate: money.New(15_000),
			IsAvailable:  true,
		}},
		addressRepo: &negIdentityAddressRepo{address: &addressentity.Address{
			ProvinceID: "31",
		}},
		configService: platformconfigapp.NewConfigService(&negIdentityConfigRepo{}),
	}

	ctx := context.Background()

	// --- PRODUCER: real negotiation pricing-token authority -----------------
	resp, err := svc.GenerateForNegotiation(ctx, nil, &GenerateForNegotiationRequest{
		UserID:          buyerID,
		NegotiationID:   sessionID,
		Quantity:        2,
		AddressID:       addressID,
		ShippingSetupID: &setupID,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotNil(t, tokenRepo.created)

	token := tokenRepo.created
	// CANONICAL IDENTITY: source is the ForSale sale surface.
	require.Equal(t, "for_sale", token.SourceType,
		"negotiation token source_type must be the sale surface, not negotiation")
	require.Equal(t, forSaleID, token.SourceID,
		"negotiation token source_id must be the for_sale_id")
	// Negotiation is carried as the price-agreement context.
	require.NotNil(t, token.NegotiationID)
	require.Equal(t, sessionID, *token.NegotiationID)

	// --- CONSUMER: the exact method POST /orders uses -----------------------
	validated, err := svc.ValidateForOrderLocked(
		ctx, nil, token.Token, buyerID, productID, "for_sale", forSaleID, 2, addressID, setupID,
	)
	require.NoError(t, err,
		"the negotiation token must validate against its sale-surface identity")
	require.NotNil(t, validated.NegotiationID)
	require.Equal(t, sessionID, *validated.NegotiationID)

	// --- NEGATIVE: negotiation-as-source identity stays rejected ------------
	_, err = svc.ValidateForOrderLocked(
		ctx, nil, token.Token, buyerID, productID, "negotiation", sessionID, 2, addressID, setupID,
	)
	require.Error(t, err, "the rejected negotiation source identity must not validate")
	var validationErr *pricingtokenentity.ValidationError
	require.ErrorAs(t, err, &validationErr)
	require.Equal(t, pricingtokenentity.CodeShippingMismatch, validationErr.Code)
}
