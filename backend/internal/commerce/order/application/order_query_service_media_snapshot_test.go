package application

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/order/entity"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/projection"
	"github.com/stretchr/testify/require"
)

// TestWriteModelListQueries_SelectMediaSnapshot proves the orders write-model
// list paths expose orders.media_snapshot — the frozen structured order media
// snapshot — so My Orders, Incoming Orders (seller) and admin list surfaces
// derive the product image from the same source.
//
// ROOT CAUSE GUARD: PROJECTION_WORKER defaults to false, so OrderQueryService
// reads the orders write table directly. A path that omits the snapshot makes
// every order render the placeholder.
func TestWriteModelListQueries_SelectMediaSnapshot(t *testing.T) {
	// projectionEnabled=false -> direct write-model fast path.
	svc := NewOrderQueryService(&stubProjectionLister{}, false)

	t.Run("buyer", func(t *testing.T) {
		tx := &captureTx{}
		if _, err := svc.ListMyOrders(context.Background(), tx, ListMyOrdersInput{
			CallerID:  uuid.New(),
			RoleParam: "buyer",
			Limit:     10,
		}); err != nil {
			t.Fatalf("ListMyOrders(buyer): %v", err)
		}
		if !tx.hasQueryMatching("media_snapshot") {
			t.Fatal("buyer write-model query must select media_snapshot")
		}
	})

	t.Run("seller", func(t *testing.T) {
		tx := &captureTx{}
		if _, err := svc.ListMyOrders(context.Background(), tx, ListMyOrdersInput{
			CallerID:  uuid.New(),
			RoleParam: "seller",
			Limit:     10,
		}); err != nil {
			t.Fatalf("ListMyOrders(seller): %v", err)
		}
		if !tx.hasQueryMatching("media_snapshot") {
			t.Fatal("seller write-model query must select media_snapshot")
		}
	})

	t.Run("admin", func(t *testing.T) {
		// countResult>0 so listAllFromWriteModel proceeds past the COUNT gate
		// and issues the data SELECT.
		tx := &captureTx{countResult: 1}
		if _, err := svc.ListAllOrdersForAdmin(context.Background(), tx, AdminOrderListFilters{
			Page:     1,
			PageSize: 20,
		}); err != nil {
			t.Fatalf("ListAllOrdersForAdmin: %v", err)
		}
		if !tx.hasQueryMatching("media_snapshot") {
			t.Fatal("admin write-model query must select media_snapshot")
		}
	})
}

func TestConvertToListItem_DerivesThumbnailFromSnapshot(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})
	svc := NewOrderQueryService(&stubProjectionLister{}, false)
	summary := &projection.OrderSummary{
		ID:            uuid.New(),
		BuyerID:       uuid.New(),
		SellerID:      uuid.New(),
		Status:        string(entity.StatusPending),
		MediaSnapshot: json.RawMessage(`[{"url":"images/commerce/koi.jpg"}]`),
		UpdatedAt:     time.Now(),
	}

	item := svc.convertToListItem(summary, summary.BuyerID, "buyer", nil, orderDecisionFacts{
		PaymentExpiresAt: time.Now().Add(time.Hour),
	})

	require.NotNil(t, item.MediaThumbnailURL)
	require.Contains(t, *item.MediaThumbnailURL, "images/commerce/koi.jpg")
}
