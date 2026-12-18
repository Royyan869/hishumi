package application

// ============================================================================
// PHASE 2.5: FOUNDATIONAL SERVICE-LEVEL TEST COVERAGE
// ============================================================================
//
// Before this file, no test in this package constructed a full
// OrderCreationService and drove CreateFromSaleSurface / CreateFromAuction
// end-to-end — every existing test exercised a small private helper
// (validateSaleSurfaceForCheckout, idempotentOrderRecovery,
// shipping-quote consumption) with a minimal fake. That is a real gap:
// the finalization pipeline (snapshot integrity check, order + item
// persistence, outbox events, audit log) extracted into
// finalizeOrderCreationTx during the PHASE 2 refactor had never been
// exercised by any test.
//
// WHY THIS TOOK A PRODUCTION CODE CHANGE, NOT JUST A TEST FILE:
// OrderCreationService.addressService was typed as the concrete
// *addressApp.AddressService. That type's constructor (NewAddressService())
// takes no arguments and hardcodes a real, DB-backed repository — there is
// no way to substitute a fake into it from another package (its repo field
// is unexported). Every other heavy dependency here (ShippingService,
// OrderPaymentService, OutboxRepository) already accepts its
// sub-repositories via constructor injection, so a REAL instance can be
// built on top of FAKE repos below — only AddressService could not. The
// fix: CheckoutAddressResolver, a minimal single-method local interface
// (order_creation_service.go), mirrors the AuctionStatusChecker pattern
// already in this file. It changes nothing about runtime wiring
// (*addressApp.AddressService still satisfies it structurally) and unblocks
// exactly this test.
//
// SCOPE: One happy-path test for CreateFromSaleSurface, focused on zero snapshot
// so the order creation path stays at zero and CreateOrderTx still runs.
// This keeps the test focused on the zero-snapshot regression.
// finalizeOrderCreationTx — not just reachable in theory.
//
// All fakes below are deliberately minimal ("stub dasar"): each embeds the
// real repository interface as a nil value and only overrides the handful
// of methods this one flow actually calls. Calling an unoverridden method
// panics loudly (nil interface dispatch) instead of silently returning a
// zero value — that is the intended failure mode if a future change touches
// a code path this test doesn't anticipate.

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	addressrepo "github.com/hishumi/backend/internal/identity/address/repository"

	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forsaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	pricingtokenentity "github.com/hishumi/backend/internal/pricing/token/entity"

	shippingApp "github.com/hishumi/backend/internal/commerce/shipping/application"
	shippingentity "github.com/hishumi/backend/internal/commerce/shipping/entity"
	shippingrepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"

	capabilityEntity "github.com/hishumi/backend/internal/platform/capability/entity"
	outboxrepo "github.com/hishumi/backend/internal/platform/outbox/infrastructure/repository"

	contentrepo "github.com/hishumi/backend/internal/social/post/repository"

	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
)

// ============================================================================
// FAKE db.Tx — Exec always succeeds; nothing in this happy path needs
// Query/QueryRow/Commit/Rollback to do anything but return zero values.
// ============================================================================

type happyPathTx struct{}

func (happyPathTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK"), nil
}
func (happyPathTx) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) { return nil, nil }
func (happyPathTx) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row        { return nil }
func (happyPathTx) Commit(_ context.Context) error                                { return nil }
func (happyPathTx) Rollback(_ context.Context) error                              { return nil }

var _ db.Tx = happyPathTx{}

// ============================================================================
// FAKE REPOSITORIES — each embeds the real interface (nil) and overrides
// only what CreateFromSaleSurface's happy path calls.
// ============================================================================

// happyPathOrderRepo backs OrderCreationService.repo.
type happyPathOrderRepo struct {
	orderrepository.OrderRepository

	createOrderCalls     int
	createOrderItemCalls int
	lastOrder            *orderentity.Order
	lastOrderItem        *orderentity.OrderItem
}

func (r *happyPathOrderRepo) GetByIdempotencyKey(context.Context, db.Tx, uuid.UUID, string) (*orderentity.Order, error) {
	return nil, nil // no prior order — fresh checkout
}

// No completed lifetime history in the happy-path fixture. The creation KYC
// gate still runs the canonical rule; with a zero prior it never reaches the
// threshold for the fixture's small order.
func (r *happyPathOrderRepo) SumCompletedBuyerFundedBaseTx(
	context.Context, db.Tx, uuid.UUID, uuid.UUID,
) (int64, error) {
	return 0, nil
}

func (r *happyPathOrderRepo) CreateOrderTx(_ context.Context, _ db.Tx, order *orderentity.Order) error {
	r.createOrderCalls++
	r.lastOrder = order
	return nil
}

func (r *happyPathOrderRepo) CreateOrderItemTx(_ context.Context, _ db.Tx, item *orderentity.OrderItem) error {
	r.createOrderItemCalls++
	r.lastOrderItem = item
	return nil
}

// happyPathForSaleRepo backs OrderCreationService.forSaleRepo.
type happyPathForSaleRepo struct {
	forsalerepo.ForSaleRepository
	forSale          *forsaleentity.ForSale
	updateStockCalls int
}

func (r *happyPathForSaleRepo) GetForUpdate(context.Context, db.Tx, uuid.UUID) (*forsaleentity.ForSale, error) {
	return r.forSale, nil
}

func (r *happyPathForSaleRepo) UpdateStock(_ context.Context, _ db.Tx, _ *forsaleentity.ForSale) error {
	r.updateStockCalls++
	return nil
}

// happyPathProductShippingRepo backs both OrderCreationService.productShippingRepo
// and the real ShippingService's internal productShippingRepo — same data either way.
type happyPathProductShippingRepo struct {
	shippingrepo.ProductShippingSetupRepository
	options []*shippingentity.ShippingSetup
}

func (r *happyPathProductShippingRepo) GetByProduct(context.Context, db.Tx, uuid.UUID) ([]*shippingentity.ShippingSetup, error) {
	return r.options, nil
}

// happyPathCoverageRepo backs the real ShippingService's coverageRepo.
type happyPathCoverageRepo struct {
	shippingrepo.ShippingCoverageRepository
	coverage *shippingentity.ShippingCoverage
}

func (r *happyPathCoverageRepo) GetByOptionAndProvince(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*shippingentity.ShippingCoverage, error) {
	return r.coverage, nil
}

// happyPathAddressRepo backs OrderCreationService.addressRepo (used by
// getSellerOriginSnapshot to resolve the seller's primary-address origin).
type happyPathAddressRepo struct {
	addressrepo.AddressRepository
	sellerOrigin *addressentity.Address
}

func (r *happyPathAddressRepo) GetPrimaryByUserID(context.Context, db.Tx, uuid.UUID) (*addressentity.Address, error) {
	return r.sellerOrigin, nil
}

// happyPathAddressResolver backs OrderCreationService.addressService via the
// CheckoutAddressResolver seam (see file header for why this seam exists).
type happyPathAddressResolver struct {
	address *addressentity.Address
}

func (r happyPathAddressResolver) GetAddressForCheckout(_ context.Context, _ db.Tx, _ uuid.UUID, _ uuid.UUID) (*addressentity.Address, error) {
	return r.address, nil
}

// happyPathSellerStoreResolver backs OrderCreationService.sellerStore via the
// SellerStoreResolver seam: it returns the canonical store name the seller
// profile held at order creation time.
type happyPathSellerStoreResolver struct {
	storeName string
}

func (r happyPathSellerStoreResolver) GetStoreNameByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (string, error) {
	return r.storeName, nil
}

// happyPathProfileContactResolver backs OrderCreationService.profileContact
// via the ProfileContactResolver seam: it returns the canonical profile
// contact (username from user_profiles, phone from users.phone_number).
type happyPathProfileContactResolver struct {
	sellerUsername string
	sellerPhone    string
	buyerUsername  string
	buyerPhone     string
}

func (r happyPathProfileContactResolver) GetContactByUserID(_ context.Context, _ db.Tx, userID uuid.UUID) (string, string, error) {
	if userID == uuid.Nil {
		return "", "", nil
	}
	// Both seller and buyer share the same shape; the fixture returns the
	// same contact for whoever is asked — tests that need to distinguish
	// can override.
	if r.sellerUsername != "" {
		return r.sellerUsername, r.sellerPhone, nil
	}
	return r.buyerUsername, r.buyerPhone, nil
}

// happyPathCommentRepo backs OrderCreationService.commentRepo, called
// unconditionally by getOriginRequestTargetID (result discarded on error).
type happyPathCommentRepo struct {
	contentrepo.CommentRepository
}

func (happyPathCommentRepo) FindTargetIDByCommerceReference(context.Context, db.Tx, uuid.UUID) (uuid.UUID, error) {
	return uuid.Nil, nil
}

// happyPathAccountStatusChecker backs OrderCreationService.accountStatusChecker.
type happyPathAccountStatusChecker struct{}

func (happyPathAccountStatusChecker) EnsureActive(context.Context, uuid.UUID) error { return nil }
func (happyPathAccountStatusChecker) GetStatus(context.Context, uuid.UUID) (string, error) {
	return "active", nil
}
func (happyPathAccountStatusChecker) IsBanned(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}

// happyPathActorResolver backs OrderCreationService.actorResolver — returns
// an Actor whose CanCheckout() is true (active, verified, identity complete).
type happyPathActorResolver struct{}

func (happyPathActorResolver) ResolveActor(_ interface{}, userID uuid.UUID) (*capabilityEntity.Actor, error) {
	return &capabilityEntity.Actor{
		ID:                 userID,
		Role:               "user",
		AccountStatus:      "active",
		EmailVerified:      true,
		IsIdentityComplete: true,
	}, nil
}

// ============================================================================
// FIXTURE BUILDERS
// ============================================================================

func newHappyPathFixtures(_ *testing.T) (*OrderCreationService, CreateFromSaleSurfaceInput, *happyPathOrderRepo) {
	buyerID := uuid.New()
	sellerID := uuid.New()
	productID := uuid.New()
	listingID := uuid.New()
	shippingSetupID := uuid.New()
	buyerAddressID := uuid.New()
	sellerOriginID := uuid.New()

	sizeCM := 40
	forSale := &forsaleentity.ForSale{
		ID:                listingID,
		ProductID:         productID,
		SellerID:          sellerID,
		PricePerUnit:      money.New(100_000),
		InventoryModel:    forsaleentity.InventoryModelInventory,
		QuantityAvailable: 5,
		Status:            forsaleentity.ForSaleStatusActive,
		Visibility:        forsaleentity.ForSaleVisibilityPublic,
		// Content authority is Product — alias fields purged.
		Product: &productentity.Product{
			ID:              productID,
			Title:           "Kohaku Premium 40cm",
			VarietyCustom:   stringPtr("Kohaku"),
			SizeCm:          &sizeCM,
			PreparationTime: string(forsaleentity.PreparationTime1To3Days),
		},
	}

	buyerAddress := &addressentity.Address{
		ID:         buyerAddressID,
		UserID:     buyerID,
		ProvinceID: "31",
		CityID:     "", // empty on purpose: skips the city-override lookup path
		Notes:      "Tolong hubungi sebelum kirim",
	}

	sellerOrigin := &addressentity.Address{
		ID:        sellerOriginID,
		UserID:    sellerID,
		IsPrimary: true,
		Notes:     "Gudang belakang, pagar hijau",
	}

	shippingSetup := &shippingentity.ShippingSetup{
		ID:            shippingSetupID,
		SellerID:      sellerID,
		Name:          "JNE Reguler",
		TransportType: shippingentity.TransportTrain,
		IsActive:      true,
	}

	coverage := &shippingentity.ShippingCoverage{
		ID:              uuid.New(),
		ShippingSetupID: shippingSetupID,
		ProvinceCode:    "31",
		ProvinceRate:    money.New(15_000),
		IsAvailable:     true,
	}

	productShippingRepo := &happyPathProductShippingRepo{options: []*shippingentity.ShippingSetup{shippingSetup}}
	orderRepo := &happyPathOrderRepo{}
	buyNowPrice := int64(100_000)
	auction := &auctionentity.Auction{
		ID:           uuid.New(),
		SellerID:     sellerID,
		ProductID:    productID,
		Status:       auctionentity.StatusActive,
		StartPrice:   50_000,
		BidIncrement: 5_000,
		BuyNowPrice:  &buyNowPrice,
		StartAt:      time.Now().Add(-time.Hour),
		EndAt:        time.Now().Add(24 * time.Hour),
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	auctionRepo := &happyPathAuctionObligationRepo{auction: auction}
	auctionProduct := &productentity.Product{
		ID:              productID,
		SellerID:        sellerID,
		Title:           "Kohaku Premium 40cm",
		VarietyCustom:   stringPtr("Kohaku"),
		SizeCm:          &sizeCM,
		PreparationTime: string(forsaleentity.PreparationTime1To3Days),
	}

	realShippingService := shippingApp.NewShippingService(
		nil, // shippingSetupRepo: unused by CheckDeliveryAvailability's actual code path
		&happyPathCoverageRepo{coverage: coverage},
		nil, // cityOverrideRepo: unused since buyerAddress.CityID == ""
		productShippingRepo,
	)
	realOutboxRepo := outboxrepo.NewOutboxRepository(nil)

	svc := &OrderCreationService{
		repo:                  orderRepo,
		forSaleRepo:           &happyPathForSaleRepo{forSale: forSale},
		productRepo:           &happyPathProductRepo{product: auctionProduct},
		productShippingRepo:   productShippingRepo,
		shippingService:       realShippingService,
		addressService:        happyPathAddressResolver{address: buyerAddress},
		addressRepo:           &happyPathAddressRepo{sellerOrigin: sellerOrigin},
		sellerStore:           happyPathSellerStoreResolver{storeName: "Toko Koi Blitar"},
		profileContact:        happyPathProfileContactResolver{sellerUsername: "selleruser", sellerPhone: "081234567890"},
		accountStatusChecker:  happyPathAccountStatusChecker{},
		roleChecker:           checkoutFakeRoleChecker{hasCapability: true},
		commerceGovRepo:       &commerceRestrictionFakeRepo{restricted: false},
		actorResolver:         happyPathActorResolver{},
		auctionObligationRepo: auctionRepo,
		winningBidLookup:      &happyPathWinningBidLookup{},
		outboxRepo:            realOutboxRepo,
		commentRepo:           happyPathCommentRepo{},
		blockGuard:            allowBlockAuthorityStub{},
		// auditService, auctionRepo, negotiationRepo, shippingQuoteAuthority,
		// discountService, configService,
		// ownership: left nil. CreateFromSaleSurface's happy path either
		// guards these with a nil check or never reaches them (no
		// negotiation, no shipping quote, no auction).
	}

	snapshot := &PricingSnapshot{
		UnitPrice:               money.New(100_000),
		Subtotal:                money.New(100_000),
		ShippingTotal:           money.New(15_000),
		CommissionPercent:       5,
		CommissionAmount:        money.New(5_000),
		EscrowAmount:            money.New(115_000), // canonical buyer base (P−D)+S = 100000 + 15000 (commission excluded)
		ServiceFeeAmount:        money.New(3_000),
		TotalPayableAmount:      money.New(118_000), // escrow + service fee
		DiscountAmount:          money.New(0),
		DiscountedProductAmount: 115_000, // subtotal + shipping - discount
		ShippingSetupName:       "JNE Reguler",
		TokenID:                 uuid.New(),
		PaymentMethod:           PaymentMethodVA,
	}
	svc.pricingTokenLookup = &happyPathPricingTokenRepo{token: &pricingtokenentity.PricingToken{
		ID:                      uuid.New(),
		Token:                   snapshot.TokenID,
		UserID:                  buyerID,
		ProductID:               productID,
		SourceType:              "auction",
		SourceID:                auction.ID,
		AuctionID:               &auction.ID,
		Quantity:                1,
		UnitPrice:               snapshot.UnitPrice,
		Subtotal:                snapshot.Subtotal,
		ShippingTotal:           snapshot.ShippingTotal,
		CommissionPercent:       snapshot.CommissionPercent,
		CommissionAmount:        snapshot.CommissionAmount,
		EscrowAmount:            snapshot.EscrowAmount,
		ServiceFeeAmount:        snapshot.ServiceFeeAmount,
		TotalPayableAmount:      snapshot.TotalPayableAmount,
		DiscountAmount:          snapshot.DiscountAmount,
		DiscountedProductAmount: snapshot.DiscountedProductAmount,
		ShippingSetupID:         shippingSetupID,
		ShippingSetupName:       snapshot.ShippingSetupName,
		ShippingTransportType:   snapshot.ShippingTransportType,
		AddressID:               buyerAddressID,
		AddressSnapshot:         []byte("{}"),
		ShippingQuoteID:         snapshot.ShippingQuoteID,
		ChatID:                  snapshot.ChatID,
		ExpiresAt:               time.Now().Add(time.Hour),
	}}

	methodCode := "bank_transfer"
	recipientName := "Budi Penerima"
	recipientPhone := "081234567890"
	input := CreateFromSaleSurfaceInput{
		ProductID:         productID,
		SourceType:        orderentity.OrderSourceForSale,
		SourceID:          listingID,
		BuyerID:           buyerID,
		Quantity:          1,
		AddressID:         buyerAddressID,
		ShippingSetupID:   shippingSetupID,
		PricingSnapshot:   snapshot,
		PaymentMethodCode: &methodCode,
		RecipientName:     &recipientName,
		RecipientPhone:    &recipientPhone,
	}

	return svc, input, orderRepo
}

// ============================================================================
// THE TEST
// ============================================================================

// TestCreateFromSaleSurface_HappyPath drives a full, successful checkout
// through CreateFromSaleSurface — idempotency checks, buyer eligibility,
// address resolution, forSale lock + validation, shipping-option validation,
// stock reduction, pricing-snapshot integrity check, order + order-item
// persistence, and outbox events — using only fakes/real-with-fake-repos
// dependencies (no live DB).
func TestCreateFromSaleSurface_HappyPath(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

	require.NoError(t, err)
	require.NotNil(t, order)

	// --- Order itself ---
	require.Equal(t, input.BuyerID, order.BuyerID)
	require.Equal(t, orderentity.StatusPending, order.Status)

	// --- Payment method identity is bound to the order (Phase 2 follow-up) ---
	require.NotNil(t, order.PaymentMethodCode, "order must carry the selected method")
	require.Equal(t, "bank_transfer", *order.PaymentMethodCode)
	require.NotNil(t, orderRepo.lastOrder.PaymentMethodCode)
	require.Equal(t, "bank_transfer", *orderRepo.lastOrder.PaymentMethodCode,
		"the persisted order must carry the exact selected method")

	// --- finalizeOrderCreationTx actually ran ---
	require.Equal(t, 1, orderRepo.createOrderCalls, "CreateOrderTx must run exactly once")
	require.Equal(t, 1, orderRepo.createOrderItemCalls, "CreateOrderItemTx must run exactly once")
	require.Equal(t, order.ID, orderRepo.lastOrder.ID)
	require.NotNil(t, orderRepo.lastOrderItem)
	require.Equal(t, order.UnitPrice, orderRepo.lastOrderItem.UnitPriceSnapshot)
	require.Equal(t, "Kohaku", orderRepo.lastOrderItem.Variety,
		"order item must freeze Product variety")
	require.NotNil(t, orderRepo.lastOrderItem.SizeCM)
	require.Equal(t, 40, *orderRepo.lastOrderItem.SizeCM,
		"order item must freeze Product size")
	require.NotNil(t, orderRepo.lastOrderItem.InventoryModel)
	require.Equal(t, "inventory", *orderRepo.lastOrderItem.InventoryModel,
		"order item must freeze the ForSale inventory model, never infer it from quantity")
}

// TestCreateFromSaleSurface_BoundMethodClassDrivesPaymentExpiry proves the
// order's payment window is derived from the class of the method bound to the
// order, not from the unbound "default" placeholder. The handler derives that
// class from the canonical method_code (see applySelectedPaymentMethod); this
// test locks the creation-service half of the chain.
func TestCreateFromSaleSurface_BoundMethodClassDrivesPaymentExpiry(t *testing.T) {
	tests := []struct {
		methodCode string
		want       time.Duration
	}{
		{methodCode: "bank_transfer", want: time.Hour},
		{methodCode: "qris", want: 15 * time.Minute},
		{methodCode: "convenience_store", want: 6 * time.Hour},
	}

	for _, tt := range tests {
		t.Run(tt.methodCode, func(t *testing.T) {
			svc, input, _ := newHappyPathFixtures(t)
			input.PricingSnapshot.PaymentMethod = PaymentMethodClassForCode(tt.methodCode)

			before := time.Now()
			order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)
			require.NoError(t, err)
			require.WithinDuration(t,
				before.Add(tt.want),
				order.PaymentExpiresAt,
				2*time.Second,
				"payment window must follow the bound method class",
			)
		})
	}
}

// TestCreateFromSaleSurface_FreezesStoreNameAndNotes proves Phase 1 snapshot
// completeness at the creation boundary: a new order freezes the seller's
// canonical store name (seller_profiles.store_name via SellerStoreResolver)
// and copies the delivery notes of the exact addresses used (buyer
// destination + seller origin) into the snapshots.
func TestCreateFromSaleSurface_FreezesStoreNameAndNotes(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)
	svc.sellerStore = happyPathSellerStoreResolver{storeName: "Toko Koi Blitar"}

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

	require.NoError(t, err)
	require.NotNil(t, order)

	// --- Store name frozen from the seller authority ---
	require.Equal(t, "Toko Koi Blitar", order.SellerStoreNameSnapshot,
		"order must freeze the canonical store name")
	require.Equal(t, "Toko Koi Blitar", orderRepo.lastOrder.SellerStoreNameSnapshot,
		"the persisted order must carry the frozen store name")

	// --- Address notes frozen from the exact rows used ---
	require.NotNil(t, order.AddressSnapshot, "destination snapshot must exist")
	require.Equal(t, "Tolong hubungi sebelum kirim", order.AddressSnapshot.Notes,
		"destination snapshot must copy the buyer address notes")
	require.NotNil(t, order.ShippingOrigin, "origin snapshot must exist")
	require.Equal(t, "Gudang belakang, pagar hijau", order.ShippingOrigin.Notes,
		"origin snapshot must copy the seller primary address notes")

	// --- Sender contact frozen from the seller profile; recipient contact is
	// the EXPLICIT checkout value (no username/profile fallback). ---
	require.Equal(t, "selleruser", order.SenderName,
		"sender must come from the seller profile, not the address")
	require.Equal(t, "081234567890", order.SenderPhone)
	require.Equal(t, "Budi Penerima", order.RecipientName,
		"recipient name must be the explicit checkout value")
	require.Equal(t, "081234567890", order.RecipientPhone,
		"recipient phone must be the explicit checkout value")
	// Persisted copies must carry the same contacts.
	require.Equal(t, "selleruser", orderRepo.lastOrder.SenderName)
	require.Equal(t, "081234567890", orderRepo.lastOrder.SenderPhone)
	require.Equal(t, "Budi Penerima", orderRepo.lastOrder.RecipientName)
	require.Equal(t, "081234567890", orderRepo.lastOrder.RecipientPhone)
}
