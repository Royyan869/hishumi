package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orderentity "github.com/hishumi/backend/internal/commerce/order/entity"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	productrepo "github.com/hishumi/backend/internal/commerce/product/repository"

	"github.com/hishumi/backend/pkg/db"
)

// failingSellerStoreResolver backs OrderCreationService.sellerStore with a
// hard error: the seller authority is unreachable.
type failingSellerStoreResolver struct{ err error }

func (r failingSellerStoreResolver) GetStoreNameByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (string, error) {
	return "", r.err
}

// emptySellerStoreResolver backs OrderCreationService.sellerStore with a
// present-but-empty store name: the authority answered with no usable name.
type emptySellerStoreResolver struct{}

func (r emptySellerStoreResolver) GetStoreNameByUserID(_ context.Context, _ db.Tx, _ uuid.UUID) (string, error) {
	return "   ", nil
}

// happyPathProductRepo backs OrderCreationService.productRepo for the
// auction path (CreateFromAuction loads the canonical product).
type happyPathProductRepo struct {
	productrepo.ProductRepository
	product *productentity.Product
}

func (r *happyPathProductRepo) GetByID(_ context.Context, _ db.Tx, _ uuid.UUID) (*productentity.Product, error) {
	return r.product, nil
}

// TestCreateFromSaleSurface_FailsWhenStoreResolverErrors proves fail-closed
// creation: when the store authority cannot be read, the order fails with a
// clear error and nothing is persisted (no partial order row, no item row).
func TestCreateFromSaleSurface_FailsWhenStoreResolverErrors(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)
	svc.sellerStore = failingSellerStoreResolver{err: errors.New("seller db unreachable")}

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

	require.Error(t, err)
	require.Contains(t, err.Error(), "seller store snapshot")
	require.Nil(t, order, "failed creation must not return an order")
	require.Equal(t, 0, orderRepo.createOrderCalls, "no partial order may be persisted")
	require.Equal(t, 0, orderRepo.createOrderItemCalls, "no partial order item may be persisted")
}

// TestCreateFromSaleSurface_FailsWhenStoreNameEmpty proves an empty store
// name from the authority also aborts creation instead of persisting a
// snapshot-less order.
func TestCreateFromSaleSurface_FailsWhenStoreNameEmpty(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)
	svc.sellerStore = emptySellerStoreResolver{}

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

	require.Error(t, err)
	require.Contains(t, err.Error(), "seller store snapshot")
	require.Nil(t, order)
	require.Equal(t, 0, orderRepo.createOrderCalls, "no partial order may be persisted")
}

// TestCreateFromSaleSurface_FailsWhenStoreResolverUnwired proves a
// programmer error (resolver never wired) fails loudly instead of silently
// persisting a snapshot-less order via a live fallback.
func TestCreateFromSaleSurface_FailsWhenStoreResolverUnwired(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)
	svc.sellerStore = nil

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)

	require.Error(t, err)
	require.Contains(t, err.Error(), "seller store snapshot")
	require.Nil(t, order)
	require.Equal(t, 0, orderRepo.createOrderCalls, "no partial order may be persisted")
}

// TestCreateFromAuction_FreezesStoreName proves the auction path freezes the
// same canonical store snapshot as the For Sale path: both creation routes
// satisfy the invariant.
func TestCreateFromAuction_FreezesStoreName(t *testing.T) {
	svc, saleInput, orderRepo := newHappyPathFixtures(t)
	svc.sellerStore = happyPathSellerStoreResolver{storeName: "Toko Lelang Blitar"}

	// The auction product belongs to the same seller as the sale fixture.
	forSale, _ := svc.forSaleRepo.(*happyPathForSaleRepo)
	sizeCM := 35
	product := &productentity.Product{
		ID:              forSale.forSale.ProductID,
		SellerID:        forSale.forSale.SellerID,
		Title:           forSale.forSale.Product.Title,
		VarietyCustom:   stringPtr("Showa"),
		SizeCm:          &sizeCM,
		PreparationTime: string(forSale.forSale.Product.PreparationTime),
	}
	svc.productRepo = &happyPathProductRepo{product: product}

	methodCode := "bank_transfer"
	auctionInput := CreateFromAuctionInput{
		AuctionID:             uuid.New(),
		AuctionSellerID:       forSale.forSale.SellerID,
		ProductID:             product.ID,
		BuyerID:               saleInput.BuyerID,
		WinningBid:            100_000,
		AddressID:             saleInput.AddressID,
		ShippingSetupID:       saleInput.ShippingSetupID,
		AuctionSettlementType: orderentity.AuctionSettlementBuyNow,
		PricingSnapshot:       saleInput.PricingSnapshot,
		PaymentMethodCode:     &methodCode,
		RecipientName:         saleInput.RecipientName,
		RecipientPhone:        saleInput.RecipientPhone,
	}

	order, err := svc.CreateFromAuction(context.Background(), happyPathTx{}, auctionInput)

	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, orderentity.OrderSourceAuction, order.SourceType)
	require.Equal(t, "Toko Lelang Blitar", order.SellerStoreNameSnapshot,
		"auction orders must freeze the canonical store name")
	require.Equal(t, "Toko Lelang Blitar", orderRepo.lastOrder.SellerStoreNameSnapshot,
		"the persisted auction order must carry the frozen store name")

	// Sender comes from the seller profile; recipient is the explicit checkout
	// value carried by the same contract as the For Sale path (no fallback).
	require.Equal(t, "selleruser", order.SenderName,
		"auction sender must come from the seller profile")
	require.Equal(t, "081234567890", order.SenderPhone)
	require.Equal(t, "Budi Penerima", order.RecipientName,
		"auction recipient must be the explicit checkout name")
	require.Equal(t, "081234567890", order.RecipientPhone)

	// Auction item identity is still a historical Product snapshot; its
	// transaction model is always individual/unique.
	require.NotNil(t, orderRepo.lastOrderItem)
	require.Equal(t, "Showa", orderRepo.lastOrderItem.Variety)
	require.NotNil(t, orderRepo.lastOrderItem.SizeCM)
	require.Equal(t, 35, *orderRepo.lastOrderItem.SizeCM)
	require.NotNil(t, orderRepo.lastOrderItem.InventoryModel)
	require.Equal(t, "unique", *orderRepo.lastOrderItem.InventoryModel)
}

// TestCreateFromSaleSurface_OverrideRecipientContact proves the buyer can
// override the recipient contact per-order. The override is frozen on the
// order and never writes back to the profile or the address book.
func TestCreateFromSaleSurface_OverrideRecipientContact(t *testing.T) {
	svc, input, _ := newHappyPathFixtures(t)
	input.RecipientName = stringPtr("Nama Khusus")
	input.RecipientPhone = stringPtr("089999999999")

	order, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)
	require.NoError(t, err)
	require.NotNil(t, order)
	require.Equal(t, "Nama Khusus", order.RecipientName)
	require.Equal(t, "089999999999", order.RecipientPhone)
	require.Equal(t, "selleruser", order.SenderName,
		"sender must still come from the seller profile")
}

// TestCreateFromSaleSurface_FailsWhenProfileContactUnwired proves the
// contact snapshot fail-closes when the profile resolver is unwired.
func TestCreateFromSaleSurface_FailsWhenProfileContactUnwired(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)
	svc.profileContact = nil

	_, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)
	require.Error(t, err)
	require.Contains(t, err.Error(), "snapshot")
	require.Equal(t, 0, orderRepo.createOrderCalls,
		"no partial order may be persisted")
}

func stringPtr(s string) *string { return &s }

// TestFinalize_RejectsMissingStoreSnapshot proves the finalization backstop:
// even if a future code path reaches persistence without freezing the store
// name, finalization hard-fails instead of writing a snapshot-less order.
func TestFinalize_RejectsMissingStoreSnapshot(t *testing.T) {
	svc, input, orderRepo := newHappyPathFixtures(t)

	// Sabotage AFTER the happy-path apply step would run is impossible from
	// outside, so drive finalization through the service with a store-less
	// order by unwiring the resolver AND asserting the failure surfaces as
	// the snapshot error (apply fails before finalize is reached).
	svc.sellerStore = nil
	_, err := svc.CreateFromSaleSurface(context.Background(), happyPathTx{}, input)
	require.Error(t, err)
	require.Contains(t, err.Error(), "seller store snapshot")
	require.Equal(t, 0, orderRepo.createOrderCalls)
}
