package dto

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/require"
)

func TestOrderDetailResponse_RendersFrozenStoreAndMediaSnapshot(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})
	order := &entity.Order{
		ID:                      uuid.New(),
		MediaSnapshot:           []productentity.ProductMedia{{URL: "images/commerce/koi.jpg"}},
		BuyerID:                 uuid.New(),
		SellerID:                uuid.New(),
		Status:                  entity.StatusPending,
		SellerStoreNameSnapshot: "Nama Saat Order",
		CreatedAt:               time.Now().Add(-time.Hour),
		UpdatedAt:               time.Now(),
	}

	resp := OrderToDetailResponseWithIdentity(
		order,
		order.BuyerID,
		"", "", "",
		"", "selleruser", "",
		nil, nil, false, nil, nil, nil, nil, nil,
	)

	require.Equal(t, "Nama Saat Order", resp.SellerFarmName)
	require.NotNil(t, resp.MediaThumbnailURL)
	require.True(t, strings.HasSuffix(*resp.MediaThumbnailURL, "images/commerce/koi.jpg"))
	require.Len(t, resp.Media, 1)
	require.Equal(t, "selleruser", resp.SellerUsername)
}

func TestOrderDetailResponse_EmitsFrozenItemIdentityAndModel(t *testing.T) {
	order := &entity.Order{
		ID:        uuid.New(),
		BuyerID:   uuid.New(),
		SellerID:  uuid.New(),
		Status:    entity.StatusPending,
		CreatedAt: time.Now().Add(-time.Hour),
		UpdatedAt: time.Now(),
	}
	sizeCM := 42
	inventoryModel := "inventory"
	item := &entity.OrderItem{
		ID:                uuid.New(),
		OrderID:           order.ID,
		ProductID:         uuid.New(),
		Name:              "Kohaku Premium",
		UnitPriceSnapshot: money.New(100_000),
		Quantity:          1,
		Variety:           "Kohaku",
		SizeCM:            &sizeCM,
		InventoryModel:    &inventoryModel,
		CreatedAt:         time.Now(),
	}

	resp := OrderToDetailResponseWithIdentity(
		order, order.BuyerID, "", "", "", "", "", "",
		[]*entity.OrderItem{item}, nil, false, nil, nil, nil, nil, nil,
	)

	require.Len(t, resp.Items, 1)
	require.Equal(t, "Kohaku", resp.Items[0].Variety)
	require.NotNil(t, resp.Items[0].SizeCM)
	require.Equal(t, 42, *resp.Items[0].SizeCM)
	require.NotNil(t, resp.Items[0].InventoryModel)
	require.Equal(t, "inventory", *resp.Items[0].InventoryModel)
}

func TestOrderDetailResponse_EmptyMediaSnapshotRemainsNil(t *testing.T) {
	order := &entity.Order{ID: uuid.New(), BuyerID: uuid.New(), SellerID: uuid.New()}
	resp := OrderToDetailResponseWithIdentity(
		order, order.BuyerID, "", "", "", "", "", "", nil,
		nil, false, nil, nil, nil, nil, nil,
	)
	require.Nil(t, resp.MediaThumbnailURL)
	require.Empty(t, resp.Media)
}
