//go:build integration

package idempotency

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	forsaleApp "github.com/hishumi/backend/internal/commerce/forsale/application"
	forsaleEntity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	forsaleRepo "github.com/hishumi/backend/internal/commerce/forsale/infrastructure/repository"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	productRepo "github.com/hishumi/backend/internal/commerce/product/infrastructure/repository"
	shippingRepo "github.com/hishumi/backend/internal/commerce/shipping/infrastructure/repository"
	shippingQuoteRepo "github.com/hishumi/backend/internal/commerce/shipping/quote/infrastructure/repository"
	addressRepo "github.com/hishumi/backend/internal/identity/address/infrastructure/repository"
	"github.com/hishumi/backend/internal/identity/auth"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	chatRepo "github.com/hishumi/backend/internal/interaction/chat/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/hishumi/backend/pkg/money"
	"github.com/hishumi/backend/pkg/testdb"
)

func creationContextService(t *testing.T, ctx context.Context, tdb *testdb.TestDB, seller uuid.UUID) (*forsaleApp.ForSaleService, *forsaleRepo.ForSaleRepositoryImpl, uuid.UUID) {
	t.Helper()
	appDB := db.NewFromPool(tdb.Pool())
	other := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id,firebase_uid,email,email_verified_at,phone_verified,account_status,created_at,updated_at) VALUES ($1,$2,$3,NOW(),true,'active',NOW(),NOW())`, other, "fb-"+other.String(), other.String()+"@test.invalid")
		return err
	}))
	sr := shippingRepo.NewShippingSetupRepository()
	svc := forsaleApp.NewForSaleService(forsaleApp.ForSaleServiceDependencies{
		ForSaleRepo:         forsaleRepo.NewForSaleRepository(),
		ProductRepo:         productRepo.NewProductRepository(),
		RoleChecker:         auth.NewRoleCheckerDB(appDB, nil),
		ShippingSetupRepo:   sr,
		ProductShippingRepo: shippingRepo.NewProductShippingSetupRepository(sr),
		CoverageRepo:        shippingRepo.NewShippingCoverageRepository(),
		ShippingQuoteRepo:   shippingQuoteRepo.NewShippingQuoteRepository(),
		AddressRepo:         addressRepo.NewAddressRepository(),
		ChatRepo:            chatRepo.NewChatRepository(),
	})
	return svc, forsaleRepo.NewForSaleRepository(), other
}

func creationContextInput(seller uuid.UUID, room *uuid.UUID, visibility forsaleEntity.ForSaleVisibility) forsaleApp.CreateForSaleCommand {
	var requested *forsaleEntity.ForSaleVisibility
	if visibility != "" {
		requested = &visibility
	}
	return forsaleApp.CreateForSaleCommand{
		SellerID: seller, ChatRoomID: room, RequestedVisibility: requested,
		Title: "Kohaku", Description: "creation context test",
		Media:         []productEntity.ProductMedia{{URL: "https://test.invalid/koi.jpg"}},
		VarietyCustom: stringPtr("kohaku"), SizeCM: intPtr(20), Gender: stringPtr("male"),
		PricePerUnit: money.New(10000), InventoryModel: forsaleEntity.InventoryModelUnique,
		QuantityAvailable: 1, PreparationTime: forsaleEntity.PreparationTime1To3Days,
	}
}

func stringPtr(v string) *string { return &v }
func intPtr(v int) *int          { return &v }

func TestForSaleServiceCreate_ContextIntegration(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seller := seedCommerceIdemSeller(t, ctx, tdb)
	svc, repo, other := creationContextService(t, ctx, tdb, seller)
	chat := chatRepo.NewChatRepository()

	cases := []struct {
		name       string
		room       bool
		visibility forsaleEntity.ForSaleVisibility
		want       forsaleEntity.ForSaleVisibility
		private    bool
	}{
		{"outside omitted", false, "", forsaleEntity.ForSaleVisibilityPublic, false},
		{"outside public", false, forsaleEntity.ForSaleVisibilityPublic, forsaleEntity.ForSaleVisibilityPublic, false},
		{"direct omitted", true, "", forsaleEntity.ForSaleVisibilityPrivate, true},
		{"direct private", true, forsaleEntity.ForSaleVisibilityPrivate, forsaleEntity.ForSaleVisibilityPrivate, true},
		{"direct public", true, forsaleEntity.ForSaleVisibilityPublic, forsaleEntity.ForSaleVisibilityPublic, false},
	}
	directRoomID := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		room := chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, seller, other)
		room.ID = directRoomID
		return chat.CreateRoom(ctx, tx, room)
	}))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var roomID *uuid.UUID
			if tc.room {
				roomID = &directRoomID
			}
			input := creationContextInput(seller, roomID, tc.visibility)
			var created *forsaleEntity.ForSale
			require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
				var err error
				created, err = svc.Create(ctx, tx, input)
				return err
			}))
			require.Equal(t, tc.want, created.Visibility)
			if tc.private {
				require.NotNil(t, created.RecipientBuyerID)
				require.Equal(t, other, *created.RecipientBuyerID)
			} else {
				require.Nil(t, created.RecipientBuyerID)
			}
			require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
				got, err := repo.GetByID(ctx, tx, created.ID)
				require.NoError(t, err)
				require.Equal(t, tc.want, got.Visibility)
				if tc.private {
					require.Equal(t, other, *got.RecipientBuyerID)
				} else {
					require.Nil(t, got.RecipientBuyerID)
				}
				return nil
			}))
		})
	}
	unauthorizedSeller := seedCommerceIdemSeller(t, ctx, tdb)
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM seller_subscriptions WHERE user_id = $1`, unauthorizedSeller)
		return err
	}))
	_, err := tdbCreateContext(ctx, tdb, svc, creationContextInput(unauthorizedSeller, nil, ""))
	require.Error(t, err)
	var products, sales int
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, unauthorizedSeller).Scan(&products))
	require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM for_sales WHERE seller_id=$1`, unauthorizedSeller).Scan(&sales))
	require.Zero(t, products)
	require.Zero(t, sales)
}

func TestForSaleServiceCreate_ContextRejectionsLeaveNoRows(t *testing.T) {
	ctx := context.Background()
	tdb, cleanup := testdb.SetupDB(t)
	defer cleanup()
	seller := seedCommerceIdemSeller(t, ctx, tdb)
	svc, _, other := creationContextService(t, ctx, tdb, seller)
	chat := chatRepo.NewChatRepository()
	missing := uuid.New()
	group := uuid.New()
	nonparticipant := uuid.New()
	require.NoError(t, tdb.WithTx(ctx, func(tx db.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (id,firebase_uid,email,email_verified_at,phone_verified,account_status,created_at,updated_at) VALUES ($1,$2,$3,NOW(),true,'active',NOW(),NOW())`, nonparticipant, "fb-"+nonparticipant.String(), nonparticipant.String()+"@test.invalid")
		if err != nil {
			return err
		}
		room := chatEntity.NewChatRoom(chatEntity.RoomTypeNegotiation, seller, other)
		room.ID = group
		if err := chat.CreateRoom(ctx, tx, room); err != nil {
			return err
		}
		room = chatEntity.NewChatRoom(chatEntity.RoomTypeDirect, nonparticipant, other)
		room.ID = nonparticipant
		return chat.CreateRoom(ctx, tx, room)
	}))
	cases := []struct {
		name       string
		room       *uuid.UUID
		visibility forsaleEntity.ForSaleVisibility
	}{
		{"outside private", nil, forsaleEntity.ForSaleVisibilityPrivate},
		{"invalid visibility", nil, forsaleEntity.ForSaleVisibility("bad")},
		{"missing room", &missing, ""},
		{"group room", &group, ""},
		{"seller absent", &nonparticipant, ""},
		{"direct invalid visibility", &nonparticipant, forsaleEntity.ForSaleVisibility("bad")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var products, sales int
			require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&products))
			require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM for_sales WHERE seller_id=$1`, seller).Scan(&sales))
			_, err := tdbCreateContext(ctx, tdb, svc, creationContextInput(seller, tc.room, tc.visibility))
			require.Error(t, err)
			var afterProducts, afterSales int
			require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE seller_id=$1`, seller).Scan(&afterProducts))
			require.NoError(t, tdb.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM for_sales WHERE seller_id=$1`, seller).Scan(&afterSales))
			require.Equal(t, products, afterProducts)
			require.Equal(t, sales, afterSales)
		})
	}
}

func tdbCreateContext(ctx context.Context, tdb *testdb.TestDB, svc *forsaleApp.ForSaleService, input forsaleApp.CreateForSaleCommand) (*forsaleEntity.ForSale, error) {
	var result *forsaleEntity.ForSale
	err := tdb.WithTx(ctx, func(tx db.Tx) error { var err error; result, err = svc.Create(ctx, tx, input); return err })
	return result, err
}

var _ = productRepo.NewProductRepository
