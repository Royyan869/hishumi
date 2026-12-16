package http

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/forsale/entity"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	"github.com/hishumi/backend/pkg/money"
	"github.com/stretchr/testify/require"
)

func TestBuildForSaleSellerProjection(t *testing.T) {
	t.Setenv("ENABLE_PUBLIC_SELLER_TIER_PROFILE", "1")

	sellerID := uuid.New()
	pro, ok := buildForSaleSellerProjection(
		sellerID,
		"  user_deadbeef  ",
		"  https://example.com/avatar.jpg  ",
		"  Acme Farm  ",
		"active",
		false,
		"active",
		"pro",
	)
	require.True(t, ok)
	require.Equal(t, sellerID, pro.Author.ID)
	require.Equal(t, "user_deadbeef", pro.Author.Username)
	require.NotNil(t, pro.Author.AvatarURL)
	require.Equal(t, "https://example.com/avatar.jpg", *pro.Author.AvatarURL)
	require.NotNil(t, pro.Author.Lifecycle)
	require.Equal(t, "active", *pro.Author.Lifecycle)
	require.Equal(t, "Acme Farm", pro.FarmName)
	require.NotNil(t, pro.Seller.FarmName)
	require.Equal(t, "Acme Farm", *pro.Seller.FarmName)
	require.NotNil(t, pro.Seller.AvatarURL)
	require.Equal(t, "https://example.com/avatar.jpg", *pro.Seller.AvatarURL)
	require.NotNil(t, pro.Seller.Lifecycle)
	require.Equal(t, "active", *pro.Seller.Lifecycle)
	require.NotNil(t, pro.Seller.Tier)
	require.Equal(t, "pro", *pro.Seller.Tier)

	cases := []struct {
		name                string
		sellerID            uuid.UUID
		username            string
		avatarURL           string
		farmName            string
		accountStatus       string
		isDeleted           bool
		subscriptionStatus  string
		wantOK              bool
		wantUsername        string
		wantUserLifecycle   string
		wantSellerLifecycle string
		wantFarmName        string
		wantAvatar          string
		wantTier            bool
	}{
		{
			name:                "blank username redacts without synthetic fallback",
			sellerID:            uuid.New(),
			username:            "",
			avatarURL:           "https://example.com/avatar.jpg",
			farmName:            "Acme Farm",
			accountStatus:       "active",
			isDeleted:           false,
			subscriptionStatus:  "active",
			wantOK:              true,
			wantUsername:        "",
			wantUserLifecycle:   "unavailable",
			wantSellerLifecycle: "active",
			wantFarmName:        "Acme Farm",
			wantAvatar:          "",
			wantTier:            false,
		},
		{
			name:                "whitespace username redacts without synthetic fallback",
			sellerID:            uuid.New(),
			username:            "   ",
			avatarURL:           "https://example.com/avatar.jpg",
			farmName:            "Acme Farm",
			accountStatus:       "active",
			isDeleted:           false,
			subscriptionStatus:  "active",
			wantOK:              true,
			wantUsername:        "",
			wantUserLifecycle:   "unavailable",
			wantSellerLifecycle: "active",
			wantFarmName:        "Acme Farm",
			wantAvatar:          "",
			wantTier:            false,
		},
		{
			name:                "suspended user redacts identity",
			sellerID:            uuid.New(),
			username:            "seller_user",
			avatarURL:           "https://example.com/avatar.jpg",
			farmName:            "Acme Farm",
			accountStatus:       "suspended",
			isDeleted:           false,
			subscriptionStatus:  "active",
			wantOK:              true,
			wantUsername:        "",
			wantUserLifecycle:   "unavailable",
			wantSellerLifecycle: "active",
			wantFarmName:        "Acme Farm",
			wantAvatar:          "",
			wantTier:            false,
		},
		{
			name:                "banned user redacts identity",
			sellerID:            uuid.New(),
			username:            "seller_user",
			avatarURL:           "https://example.com/avatar.jpg",
			farmName:            "Acme Farm",
			accountStatus:       "banned",
			isDeleted:           false,
			subscriptionStatus:  "active",
			wantOK:              true,
			wantUsername:        "",
			wantUserLifecycle:   "unavailable",
			wantSellerLifecycle: "active",
			wantFarmName:        "Acme Farm",
			wantAvatar:          "",
			wantTier:            false,
		},
		{
			name:                "removed user redacts identity",
			sellerID:            uuid.New(),
			username:            "seller_user",
			avatarURL:           "https://example.com/avatar.jpg",
			farmName:            "Acme Farm",
			accountStatus:       "active",
			isDeleted:           true,
			subscriptionStatus:  "active",
			wantOK:              true,
			wantUsername:        "",
			wantUserLifecycle:   "unavailable",
			wantSellerLifecycle: "active",
			wantFarmName:        "Acme Farm",
			wantAvatar:          "",
			wantTier:            false,
		},
		{
			name:                "missing profile row stays blank and fails closed",
			sellerID:            uuid.New(),
			username:            "",
			avatarURL:           "",
			farmName:            "",
			accountStatus:       "active",
			isDeleted:           false,
			subscriptionStatus:  "active",
			wantOK:              true,
			wantUsername:        "",
			wantUserLifecycle:   "unavailable",
			wantSellerLifecycle: "unavailable",
			wantFarmName:        "",
			wantAvatar:          "",
			wantTier:            false,
		},
		{
			name:       "nil seller id fails closed",
			sellerID:   uuid.Nil,
			username:   "seller_user",
			avatarURL:  "https://example.com/avatar.jpg",
			farmName:   "Acme Farm",
			wantOK:     false,
			wantTier:   false,
			wantAvatar: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proj, ok := buildForSaleSellerProjection(
				tc.sellerID,
				tc.username,
				tc.avatarURL,
				tc.farmName,
				tc.accountStatus,
				tc.isDeleted,
				tc.subscriptionStatus,
				"pro",
			)
			require.Equal(t, tc.wantOK, ok)
			if !ok {
				return
			}

			require.Equal(t, tc.wantUsername, proj.Author.Username)
			if tc.wantAvatar == "" {
				require.Nil(t, proj.Author.AvatarURL)
				require.Nil(t, proj.Seller.AvatarURL)
			} else {
				require.NotNil(t, proj.Author.AvatarURL)
				require.Equal(t, tc.wantAvatar, *proj.Author.AvatarURL)
				require.NotNil(t, proj.Seller.AvatarURL)
				require.Equal(t, tc.wantAvatar, *proj.Seller.AvatarURL)
			}

			require.NotNil(t, proj.Author.Lifecycle)
			require.Equal(t, tc.wantUserLifecycle, *proj.Author.Lifecycle)
			if tc.wantFarmName == "" {
				require.Nil(t, proj.Seller.FarmName)
			} else {
				require.NotNil(t, proj.Seller.FarmName)
				require.Equal(t, tc.wantFarmName, *proj.Seller.FarmName)
			}
			require.NotNil(t, proj.Seller.Lifecycle)
			require.Equal(t, tc.wantSellerLifecycle, *proj.Seller.Lifecycle)
			if tc.wantUserLifecycle != "active" {
				require.Nil(t, proj.Seller.Tier)
				return
			}
			require.NotNil(t, proj.Seller.Tier)
		})
	}
}

func TestForSaleToResponseWithSellerProjection_SerializesCanonicalSellerIdentity(t *testing.T) {
	t.Setenv("ENABLE_PUBLIC_SELLER_TIER_PROFILE", "1")

	sellerID := uuid.New()
	for_sale := testForSale(sellerID)
	sellerInfo := sellerdisplay.Info{
		Username:           "  user_deadbeef  ",
		FarmName:           "  Acme Farm  ",
		AvatarURL:          "  https://example.com/avatar.jpg  ",
		StoreImageURL:      "  https://example.com/store.jpg  ",
		AccountStatus:      "active",
		IsDeleted:          false,
		SubscriptionStatus: "active",
		Tier:               "pro",
	}

	resp := for_saleToResponseWithSeller(for_sale, sellerInfo, nil)
	raw, err := json.Marshal(resp)
	require.NoError(t, err)

	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &decoded))

	require.Equal(t, "  user_deadbeef  ", decoded["seller_username"])
	require.Equal(t, "  Acme Farm  ", decoded["seller_farm_name"])
	// Persisted avatar references are emitted display-ready (trimmed/resolved),
	// never raw with stray whitespace.
	require.Equal(t, "https://example.com/avatar.jpg", decoded["seller_avatar_url"])

	// Mobile's flattened values remain projections of the canonical nested
	// seller identity. The Web consumer reads only this nested card.

	forSale, ok := decoded["for_sale"].(map[string]interface{})
	require.True(t, ok)
	seller, ok := forSale["seller"].(map[string]interface{})
	require.True(t, ok)
	user, ok := seller["user"].(map[string]interface{})
	require.True(t, ok)

	require.Equal(t, "  user_deadbeef  ", user["username"])
	require.Equal(t, "active", user["lifecycle"])
	require.Equal(t, "  Acme Farm  ", seller["farm_name"])
	require.Equal(t, "https://example.com/avatar.jpg", seller["avatar_url"])
	require.Equal(t, "https://example.com/store.jpg", seller["store_image_url"])
	require.Equal(t, "active", seller["lifecycle"])
	require.Equal(t, "pro", seller["tier"])
}

func TestForSaleToDetailResponseWithSellerProjection_EmitsCanonicalSellerIdentity(t *testing.T) {
	for_sale := testForSale(uuid.New())
	sellerInfo := sellerdisplay.Info{
		Username:           "  user_deadbeef  ",
		FarmName:           "  Acme Farm  ",
		AvatarURL:          "  https://example.com/avatar.jpg  ",
		AccountStatus:      "active",
		SubscriptionStatus: "active",
	}

	resp := for_saleToResponseWithSeller(for_sale, sellerInfo, nil)
	raw, err := json.Marshal(resp)
	require.NoError(t, err)

	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &decoded))

	forSale := decoded["for_sale"].(map[string]interface{})
	seller := forSale["seller"].(map[string]interface{})
	user := seller["user"].(map[string]interface{})
	require.Equal(t, "  user_deadbeef  ", user["username"])
	require.Equal(t, "  Acme Farm  ", seller["farm_name"])
	require.Equal(t, "https://example.com/avatar.jpg", user["avatar_url"])
}

func TestForSaleToDetailResponseWithSellerProjection_EmitsCanonicalProductFields(t *testing.T) {
	for_sale := testForSale(uuid.New())
	for_sale.Product = &productEntity.Product{
		ID:              uuid.New(),
		SellerID:        for_sale.SellerID,
		Title:           "Showa Koi 30cm",
		Description:     "Premium showa",
		MediaURLs:       []productEntity.ProductMedia{{URL: "https://example.com/thumb.jpg"}},
		VarietyCustom:   ptrString("Showa"),
		SizeCm:          ptrInt(30),
		AgeMonths:       ptrInt(8),
		Gender:          ptrString("female"),
		Breeder:         ptrString("Acme Farm"),
		Bloodline:       ptrString("Ogata"),
		Certificates:    []string{"cert-a"},
		PreparationTime: "1_3_days",
	}
	sellerInfo := sellerdisplay.Info{
		Username:           "seller_user",
		FarmName:           "Acme Farm",
		AccountStatus:      "active",
		IsDeleted:          false,
		SubscriptionStatus: "active",
		Tier:               "pro",
	}

	resp := for_saleToResponseWithSeller(for_sale, sellerInfo, nil)
	raw, err := json.Marshal(resp)
	require.NoError(t, err)

	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &decoded))

	require.NotContains(t, decoded, "origin")
	require.NotContains(t, decoded, "shipping_options")
	require.Equal(t, "Showa Koi 30cm", decoded["title"])
	require.Equal(t, "Premium showa", decoded["description"])
	require.Equal(t, "Showa", decoded["variety"])
	require.Equal(t, "1_3_days", decoded["preparation_time"])
}

func TestForSaleToResponse_VarietyAndSizeIdentityProjection(t *testing.T) {
	masterID := uuid.New()
	cases := []struct {
		name        string
		product     *productEntity.Product
		wantVariety string
		wantSize    any
	}{
		{
			name: "master variety comes from varieties.display_name",
			product: &productEntity.Product{
				Title:              "Master Koi",
				VarietyID:          &masterID,
				VarietyDisplayName: "Kohaku",
				SizeCm:             ptrInt(41),
			},
			wantVariety: "Kohaku",
			wantSize:    float64(41),
		},
		{
			name: "custom variety comes from variety_custom",
			product: &productEntity.Product{
				Title:         "Custom Koi",
				VarietyCustom: ptrString("Louhan Red"),
				SizeCm:        ptrInt(22),
			},
			wantVariety: "Louhan Red",
			wantSize:    float64(22),
		},
		{
			name: "absent variety stays empty and absent size stays null",
			product: &productEntity.Product{
				Title: "Unknown Identity Koi",
			},
			wantVariety: "",
			wantSize:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for_sale := testForSale(uuid.New())
			for_sale.Product = tc.product

			raw, err := json.Marshal(for_saleToResponse(for_sale, for_sale.SellerID))
			require.NoError(t, err)
			var decoded map[string]interface{}
			require.NoError(t, json.Unmarshal(raw, &decoded))

			require.Equal(t, tc.wantVariety, decoded["variety"])
			require.Equal(t, tc.wantSize, decoded["size_cm"])
			require.NotContains(t, decoded, "origin")
		})
	}
}

func TestBuildForSaleViewerCapabilities_CanonicalCases(t *testing.T) {
	sellerInfoActive := sellerdisplay.Info{
		Username:           "seller_user",
		FarmName:           "Acme Farm",
		AccountStatus:      "active",
		IsDeleted:          false,
		SubscriptionStatus: "active",
		Tier:               "pro",
	}
	sellerInfoInactive := sellerdisplay.Info{
		Username:           "seller_user",
		FarmName:           "Acme Farm",
		AccountStatus:      "active",
		IsDeleted:          false,
		SubscriptionStatus: "expired",
		Tier:               "pro",
	}

	cases := []struct {
		name     string
		for_sale func() (*entity.ForSale, *uuid.UUID)
		seller   sellerdisplay.Info
		want     commerceshared.ViewerCapabilities
	}{
		{
			name: "guest active available",
			for_sale: func() (*entity.ForSale, *uuid.UUID) {
				l := testForSale(uuid.New())
				return l, nil
			},
			seller: sellerInfoActive,
			want: commerceshared.ViewerCapabilities{
				Role:         "guest",
				CanManage:    false,
				CanEdit:      false,
				CanPromote:   false,
				CanChat:      false,
				CanNegotiate: false,
				CanBuy:       false,
				CanBid:       false,
				CanBuyNow:    false,
			},
		},
		{
			name: "buyer active available negotiation disabled",
			for_sale: func() (*entity.ForSale, *uuid.UUID) {
				l := testForSale(uuid.New())
				l.NegotiationEnabled = false
				viewerID := uuid.New()
				return l, &viewerID
			},
			seller: sellerInfoActive,
			want: commerceshared.ViewerCapabilities{
				Role:         "buyer",
				CanManage:    false,
				CanEdit:      false,
				CanPromote:   false,
				CanChat:      true,
				CanNegotiate: false,
				CanBuy:       true,
				CanBid:       false,
				CanBuyNow:    false,
			},
		},
		{
			name: "buyer active available negotiation enabled",
			for_sale: func() (*entity.ForSale, *uuid.UUID) {
				l := testForSale(uuid.New())
				l.NegotiationEnabled = true
				viewerID := uuid.New()
				return l, &viewerID
			},
			seller: sellerInfoActive,
			want: commerceshared.ViewerCapabilities{
				Role:         "buyer",
				CanManage:    false,
				CanEdit:      false,
				CanPromote:   false,
				CanChat:      true,
				CanNegotiate: true,
				CanBuy:       true,
				CanBid:       false,
				CanBuyNow:    false,
			},
		},
		{
			name: "buyer sold unavailable",
			for_sale: func() (*entity.ForSale, *uuid.UUID) {
				l := testForSale(uuid.New())
				l.Status = entity.ForSaleStatusSold
				l.QuantityAvailable = 0
				l.NegotiationEnabled = true
				viewerID := uuid.New()
				return l, &viewerID
			},
			seller: sellerInfoActive,
			want: commerceshared.ViewerCapabilities{
				Role:         "buyer",
				CanManage:    false,
				CanEdit:      false,
				CanPromote:   false,
				CanChat:      true,
				CanNegotiate: false,
				CanBuy:       false,
				CanBid:       false,
				CanBuyNow:    false,
			},
		},
		{
			name: "owner active promotion",
			for_sale: func() (*entity.ForSale, *uuid.UUID) {
				ownerID := uuid.New()
				l := testForSale(ownerID)
				return l, &ownerID
			},
			seller: sellerInfoActive,
			want: commerceshared.ViewerCapabilities{
				Role:         "owner",
				CanManage:    true,
				CanEdit:      true,
				CanPromote:   true,
				CanChat:      false,
				CanNegotiate: false,
				CanBuy:       false,
				CanBid:       false,
				CanBuyNow:    false,
			},
		},
		{
			name: "seller trust inactive",
			for_sale: func() (*entity.ForSale, *uuid.UUID) {
				l := testForSale(uuid.New())
				viewerID := uuid.New()
				return l, &viewerID
			},
			seller: sellerInfoInactive,
			want: commerceshared.ViewerCapabilities{
				Role:         "buyer",
				CanManage:    false,
				CanEdit:      false,
				CanPromote:   false,
				CanChat:      false,
				CanNegotiate: false,
				CanBuy:       false,
				CanBid:       false,
				CanBuyNow:    false,
			},
		},
		{
			name: "zero quantity unavailable",
			for_sale: func() (*entity.ForSale, *uuid.UUID) {
				l := testForSale(uuid.New())
				l.QuantityAvailable = 0
				viewerID := uuid.New()
				return l, &viewerID
			},
			seller: sellerInfoActive,
			want: commerceshared.ViewerCapabilities{
				Role:         "buyer",
				CanManage:    false,
				CanEdit:      false,
				CanPromote:   false,
				CanChat:      true,
				CanNegotiate: false,
				CanBuy:       false,
				CanBid:       false,
				CanBuyNow:    false,
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			for_sale, viewerID := tc.for_sale()
			got := buildForSaleViewerCapabilities(for_sale, tc.seller, viewerID)
			require.Equal(t, tc.want, got)
		})
	}
}

func testForSale(sellerID uuid.UUID) *entity.ForSale {
	now := time.Date(2026, time.July, 24, 10, 0, 0, 0, time.UTC)
	return &entity.ForSale{
		ID:                 uuid.New(),
		ProductID:          uuid.New(),
		SellerID:           sellerID,
		PricePerUnit:       money.New(1500000),
		InventoryModel:     entity.InventoryModelUnique,
		QuantityAvailable:  1,
		NegotiationEnabled: false,
		Visibility:         entity.ForSaleVisibilityPublic,
		Status:             entity.ForSaleStatusActive,
		CreatedAt:          now,
		UpdatedAt:          now,
		Product: &productEntity.Product{
			ID:            uuid.New(),
			SellerID:      sellerID,
			Title:         "Showa Koi 30cm",
			Description:   "Premium showa",
			MediaURLs:     []productEntity.ProductMedia{{URL: "https://example.com/thumb.jpg"}},
			VarietyCustom: ptrString("Showa"),
			Certificates:  []string{"cert-1"},
			CreatedAt:     now,
			UpdatedAt:     now,
		},
	}
}

func TestForSaleResponse_ExposesPersistentInventoryModel(t *testing.T) {
	sellerID := uuid.New()
	for_sale := testForSale(sellerID)

	base := for_saleToResponseWithSeller(for_sale, sellerdisplay.Info{}, nil)
	require.Equal(t, "unique", base["inventory_model"])

	for_sale.InventoryModel = entity.InventoryModelInventory
	for_sale.QuantityAvailable = 1 // stock 1 does NOT change the model
	detail := forSaleToDetailResponseWithViewerCapabilities(for_sale, sellerdisplay.Info{}, "", nil, nil)
	require.Equal(t, "inventory", detail["inventory_model"])
	require.Equal(t, 1, detail["quantity"])
}

func ptrInt(v int) *int {
	return &v
}

// TestForSaleToDetailResponseWithViewerCapabilities locks the canonical
// detail contract: GET /for-sale/:id carries viewer_capabilities (the
// per-viewer action authority) alongside the flat seller scalars and the
// nested for_sale card. The base serializer used by list/search/write must
// stay capability-free so generic cache/list contracts are viewer-agnostic.
func TestForSaleToDetailResponseWithViewerCapabilities(t *testing.T) {
	for_sale := testForSale(uuid.New())
	for_sale.NegotiationEnabled = true
	for_sale.Product = &productEntity.Product{
		ID:          uuid.New(),
		SellerID:    for_sale.SellerID,
		Title:       "Showa Koi 30cm",
		Description: "Premium showa",
		MediaURLs:   []productEntity.ProductMedia{{URL: "https://example.com/thumb.jpg"}},
	}
	sellerInfo := sellerdisplay.Info{
		Username:           "seller_user",
		FarmName:           "Acme Farm",
		AvatarURL:          "https://example.com/avatar.jpg",
		AccountStatus:      "active",
		IsDeleted:          false,
		SubscriptionStatus: "active",
		Tier:               "pro",
	}
	viewerID := uuid.New()

	detailResp := forSaleToDetailResponseWithViewerCapabilities(for_sale, sellerInfo, "", nil, &viewerID)
	detailRaw, err := json.Marshal(detailResp)
	require.NoError(t, err)
	var detailDecoded map[string]interface{}
	require.NoError(t, json.Unmarshal(detailRaw, &detailDecoded))

	caps, ok := detailDecoded["viewer_capabilities"].(map[string]interface{})
	require.True(t, ok, "viewer_capabilities missing from detail response")
	require.Equal(t, "buyer", caps["role"])
	require.Equal(t, true, caps["can_chat"])
	require.Equal(t, true, caps["can_negotiate"])
	require.Equal(t, true, caps["can_buy"])
	require.Equal(t, false, caps["can_bid"])
	require.Equal(t, false, caps["can_buy_now"])

	// Flat scalars + nested card preserved alongside the capability block.
	forSaleCard := detailDecoded["for_sale"].(map[string]interface{})
	sellerCard := forSaleCard["seller"].(map[string]interface{})
	userCard := sellerCard["user"].(map[string]interface{})
	require.Equal(t, "seller_user", userCard["username"])
	_, hasForSale := detailDecoded["for_sale"].(map[string]interface{})
	require.True(t, hasForSale)

	// List/search/write base serializer must NOT carry viewer capabilities.
	baseResp := for_saleToResponseWithSeller(for_sale, sellerInfo, nil)
	baseRaw, err := json.Marshal(baseResp)
	require.NoError(t, err)
	var baseDecoded map[string]interface{}
	require.NoError(t, json.Unmarshal(baseRaw, &baseDecoded))
	require.NotContains(t, baseDecoded, "viewer_capabilities")
}

func ptrString(v string) *string {
	return &v
}
