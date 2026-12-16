package application

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	forsaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsalerepo "github.com/hishumi/backend/internal/commerce/forsale/repository"
	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	orderrepository "github.com/hishumi/backend/internal/commerce/order/repository"
	addressentity "github.com/hishumi/backend/internal/identity/address/entity"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/require"
)

type existingRetryOrderRepo struct {
	orderrepository.OrderRepository
	order *orderentity.Order
}

func (r existingRetryOrderRepo) GetByIdempotencyKey(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*orderentity.Order, error) {
	return r.order, nil
}

type retryForSaleRepo struct {
	forsalerepo.ForSaleRepository
	sale *forsaleentity.ForSale
}

func (r retryForSaleRepo) GetForUpdate(_ context.Context, _ db.Tx, _ uuid.UUID) (*forsaleentity.ForSale, error) {
	return r.sale, nil
}

func TestIdempotentOrderRecovery_PreservesExistingOrder(t *testing.T) {
	pricingTokenID := uuid.New()
	existing := &orderentity.Order{
		PricingTokenID: &pricingTokenID,
	}

	recovered, err := idempotentOrderRecovery(existing, &pricingTokenID)
	require.NoError(t, err)
	require.Same(t, existing, recovered)
}

func TestIdempotentOrderRecovery_AllowsAuctionStyleRetryWithoutPricingToken(t *testing.T) {
	existing := &orderentity.Order{}

	recovered, err := idempotentOrderRecovery(existing, nil)
	require.NoError(t, err)
	require.Same(t, existing, recovered)
}

func TestIdempotentOrderRecovery_RejectsDifferentPricingToken(t *testing.T) {
	existingTokenID := uuid.New()
	requestedTokenID := uuid.New()
	existing := &orderentity.Order{
		PricingTokenID: &existingTokenID,
	}

	recovered, err := idempotentOrderRecovery(existing, &requestedTokenID)
	require.ErrorIs(t, err, orderrepository.ErrDuplicateIdempotencyKey)
	require.Nil(t, recovered)
}

func TestCreateFromSaleSurface_IdempotentPrivateRetryRechecksRecipient(t *testing.T) {
	buyerID, sellerID, saleID, tokenID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	otherBuyerID := uuid.New()
	key := "private-order-retry"
	existing := &orderentity.Order{
		BuyerID:        buyerID,
		SourceType:     orderentity.OrderSourceForSale,
		SourceID:       saleID,
		PricingTokenID: &tokenID,
	}

	for _, tc := range []struct {
		name    string
		buyerID uuid.UUID
		wantErr bool
	}{
		{name: "exact recipient can recover", buyerID: buyerID},
		{name: "former recipient cannot replay after recipient changes", buyerID: buyerID, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recipientID := buyerID
			if tc.wantErr {
				recipientID = otherBuyerID
			}
			sale := &forsaleentity.ForSale{
				ID: saleID, SellerID: sellerID, Status: forsaleentity.ForSaleStatusActive,
				Visibility: forsaleentity.ForSaleVisibilityPrivate, RecipientBuyerID: &recipientID,
			}
			svc := &OrderCreationService{
				repo:        existingRetryOrderRepo{order: existing},
				forSaleRepo: retryForSaleRepo{sale: sale},
			}
			result, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, CreateFromSaleSurfaceInput{
				BuyerID: tc.buyerID, IdempotencyKey: &key, PricingTokenID: &tokenID,
			})
			if tc.wantErr {
				require.Error(t, err)
				require.Nil(t, result)
				return
			}
			require.NoError(t, err)
			require.Same(t, existing, result)
		})
	}
}

// ============================================================================
// SAME-KEY / NEW-TOKEN IDEMPOTENCY RECOVERY (token refresh after a lost
// response). The pricing token is authorization, not purchase identity: a
// retry may carry a fresh token for the SAME purchase intent.
// ============================================================================

func testIntentAddressSnapshot() *addressentity.AddressSnapshot {
	return &addressentity.AddressSnapshot{
		ProvinceID: "31", ProvinceName: "DKI Jakarta",
		CityID: "3171", CityName: "Kota Administrasi Jakarta Pusat",
		DistrictID: "317101", DistrictName: "Gambir",
		VillageID: "3171011001", VillageName: "Gambir",
		StreetAddress: "Jl. Merdeka 1", PostalCode: "10110",
		Notes: "titip di satpam",
	}
}

type intentRecoveryFixture struct {
	buyerID      uuid.UUID
	saleID       uuid.UUID
	setupID      uuid.UUID
	tokenA       uuid.UUID
	tokenB       uuid.UUID
	addressID    uuid.UUID
	addressSnap  *addressentity.AddressSnapshot
	existing     *orderentity.Order
	publicSale   *forsaleentity.ForSale
	repo         *countingRecoveryOrderRepo
	idempotencyK string
}

type countingRecoveryOrderRepo struct {
	orderrepository.OrderRepository
	existing    *orderentity.Order
	createCalls int
}

func (r *countingRecoveryOrderRepo) GetByIdempotencyKey(_ context.Context, _ db.Tx, _ uuid.UUID, _ string) (*orderentity.Order, error) {
	return r.existing, nil
}

func (r *countingRecoveryOrderRepo) CreateOrderTx(_ context.Context, _ db.Tx, _ *orderentity.Order) error {
	r.createCalls++
	return errors.New("recovery must not persist a second order")
}

func newIntentRecoveryFixture() *intentRecoveryFixture {
	buyerID, saleID, setupID := uuid.New(), uuid.New(), uuid.New()
	tokenA, tokenB := uuid.New(), uuid.New()
	snap := testIntentAddressSnapshot()
	name, phone := "Budi Penerima", "081234567890"
	existing := &orderentity.Order{
		ID:                    uuid.New(),
		BuyerID:               buyerID,
		SourceType:            orderentity.OrderSourceForSale,
		SourceID:              saleID,
		Quantity:              1,
		ShippingSetupID:       &setupID,
		AddressSnapshot:       snap,
		RecipientName:         name,
		RecipientPhone:        phone,
		PricingTokenID:        &tokenA,
		Subtotal:              money.New(100_000),
		ShippingTotal:         money.New(20_000),
		BuyerFundedBaseAmount: money.New(120_000),
	}
	sale := &forsaleentity.ForSale{
		ID: saleID, SellerID: uuid.New(),
		Status:     forsaleentity.ForSaleStatusActive,
		Visibility: forsaleentity.ForSaleVisibilityPublic,
	}
	return &intentRecoveryFixture{
		buyerID: buyerID, saleID: saleID, setupID: setupID,
		tokenA: tokenA, tokenB: tokenB,
		addressID: uuid.New(), addressSnap: snap,
		existing: existing, publicSale: sale,
		repo:         &countingRecoveryOrderRepo{existing: existing},
		idempotencyK: "intent-recovery-key",
	}
}

func (f *intentRecoveryFixture) sameIntentInput() CreateFromSaleSurfaceInput {
	name, phone := "Budi Penerima", "081234567890"
	setup := f.setupID
	snap := testIntentAddressSnapshot()
	return CreateFromSaleSurfaceInput{
		SourceType:      orderentity.OrderSourceForSale,
		SourceID:        f.saleID,
		BuyerID:         f.buyerID,
		Quantity:        1,
		AddressID:       f.addressID,
		ShippingSetupID: setup,
		PricingSnapshot: &PricingSnapshot{AddressSnapshot: snap},
		IdempotencyKey:  &f.idempotencyK,
		PricingTokenID:  &f.tokenB,
		RecipientName:   &name,
		RecipientPhone:  &phone,
	}
}

func (f *intentRecoveryFixture) service() *OrderCreationService {
	return &OrderCreationService{
		repo:        f.repo,
		forSaleRepo: retryForSaleRepo{sale: f.publicSale},
	}
}

func TestSamePurchaseIntent_MatchAndMismatches(t *testing.T) {
	f := newIntentRecoveryFixture()
	base := f.sameIntentInput()
	require.True(t, samePurchaseIntent(f.existing, base), "identical intent must match")

	mutate := func(m func(*CreateFromSaleSurfaceInput)) CreateFromSaleSurfaceInput {
		in := f.sameIntentInput()
		m(&in)
		return in
	}
	otherUUID := uuid.New()
	otherSnap := testIntentAddressSnapshot()
	otherSnap.StreetAddress = "Jl. Lain 2"
	otherName, otherPhone := "Orang Lain", "089999999999"

	cases := []struct {
		name  string
		input CreateFromSaleSurfaceInput
	}{
		{"different source", mutate(func(in *CreateFromSaleSurfaceInput) { in.SourceID = otherUUID })},
		{"different quantity", mutate(func(in *CreateFromSaleSurfaceInput) { in.Quantity = 2 })},
		{"different shipping setup", mutate(func(in *CreateFromSaleSurfaceInput) { in.ShippingSetupID = otherUUID })},
		{"different negotiation", mutate(func(in *CreateFromSaleSurfaceInput) { in.NegotiationID = &otherUUID })},
		{"different recipient name", mutate(func(in *CreateFromSaleSurfaceInput) { in.RecipientName = &otherName })},
		{"different recipient phone", mutate(func(in *CreateFromSaleSurfaceInput) { in.RecipientPhone = &otherPhone })},
		{"different address snapshot", mutate(func(in *CreateFromSaleSurfaceInput) { in.PricingSnapshot.AddressSnapshot = otherSnap })},
		{"nil snapshot", mutate(func(in *CreateFromSaleSurfaceInput) { in.PricingSnapshot = nil })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.False(t, samePurchaseIntent(f.existing, tc.input))
		})
	}
	require.False(t, samePurchaseIntent(nil, base), "nil existing order never matches")

	// Delivery-notes-only edits are not a different purchase: the token
	// projection never binds notes, so the stored order keeps its own.
	notesOnly := f.sameIntentInput()
	notesOnly.PricingSnapshot.AddressSnapshot.Notes = "tulis ulang di satpam"
	require.True(t, samePurchaseIntent(f.existing, notesOnly),
		"notes-only difference must still recover the existing order")
}

func TestCreateFromSaleSurface_SameKeyNewTokenReturnsExisting(t *testing.T) {
	f := newIntentRecoveryFixture()
	svc := f.service()

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, f.sameIntentInput())
	require.NoError(t, err)
	require.Same(t, f.existing, order, "same intent with a fresh token must recover the existing order")
	require.Equal(t, 0, f.repo.createCalls, "recovery must not persist a second order")
	// Stored snapshot is untouched: the new token never rewrites history.
	require.Equal(t, f.tokenA, *order.PricingTokenID)
	require.Equal(t, int64(100_000), order.Subtotal.Int64())
	require.Equal(t, int64(120_000), order.BuyerFundedBaseAmount.Int64())
	require.Equal(t, "Budi Penerima", order.RecipientName)
}

func TestCreateFromSaleSurface_SameKeySameTokenStillRecovers(t *testing.T) {
	f := newIntentRecoveryFixture()
	svc := f.service()
	in := f.sameIntentInput()
	in.PricingTokenID = &f.tokenA

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, in)
	require.NoError(t, err)
	require.Same(t, f.existing, order)
	require.Equal(t, 0, f.repo.createCalls)
}

func TestCreateFromSaleSurface_SameKeyDifferentIntentRejected(t *testing.T) {
	f := newIntentRecoveryFixture()
	svc := f.service()
	in := f.sameIntentInput()
	otherName := "Orang Lain"
	in.RecipientName = &otherName

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, in)
	require.ErrorIs(t, err, orderrepository.ErrDuplicateIdempotencyKey)
	require.Nil(t, order)
	require.Equal(t, 0, f.repo.createCalls, "rejected replay must not persist anything")
}

func TestCreateFromSaleSurface_ConcurrentSameIntentRetryNoDuplicate(t *testing.T) {
	f := newIntentRecoveryFixture()
	svc := f.service()

	const riders = 16
	var wg sync.WaitGroup
	results := make([]*orderentity.Order, riders)
	errs := make([]error, riders)
	for i := 0; i < riders; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, f.sameIntentInput())
		}(i)
	}
	wg.Wait()
	for i := 0; i < riders; i++ {
		require.NoError(t, errs[i])
		require.Same(t, f.existing, results[i])
	}
	require.Equal(t, 0, f.repo.createCalls, "concurrent retries must not create duplicate orders")
}
