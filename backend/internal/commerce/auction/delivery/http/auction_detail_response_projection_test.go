package http

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/commerce/auction/entity"
	productEntity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
)

// TestAuctionToDetailResponseWithSeller_CanonicalSellerProjection locks the
// nested PublicCard seller identity used by Web. Flattened fields remain
// projections for existing Mobile detail consumers.
func TestAuctionToDetailResponseWithSeller_CanonicalSellerProjection(t *testing.T) {
	auction := &entity.Auction{
		ID:           uuid.New(),
		SellerID:     uuid.New(),
		ProductID:    uuid.New(),
		StartPrice:   50000,
		BidIncrement: 5000,
		StartAt:      time.Now().UTC(),
		EndAt:        time.Now().UTC().Add(24 * time.Hour),
		Status:       entity.StatusActive,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	sellerCard := publiccard.SellerCard{
		User: publiccard.UserCard{
			ID:       auction.SellerID,
			Username: "user_deadbeef",
		},
	}
	sellerInfo := sellerdisplay.Info{
		Username:           "  user_deadbeef  ",
		FarmName:           "  Acme Farm  ",
		AvatarURL:          "  https://example.com/avatar.jpg  ",
		StoreImageURL:      "  https://example.com/store.jpg  ",
		AccountStatus:      "active",
		SubscriptionStatus: "active",
		Tier:               "pro",
	}

	viewerID := auction.SellerID
	resp := auctionToDetailResponseWithSeller(auction, sellerCard, sellerInfo, nil, "", nil, &viewerID)
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	// Flattened values remain for the Mobile detail DTO but are sourced from
	// the same sellerdisplay projection as the nested PublicCard.
	if decoded["seller_username"] != "  user_deadbeef  " {
		t.Fatalf("seller_username = %v, want raw user_deadbeef", decoded["seller_username"])
	}
	if decoded["seller_farm_name"] != "  Acme Farm  " {
		t.Fatalf("seller_farm_name = %v, want raw Acme Farm", decoded["seller_farm_name"])
	}
	if decoded["seller_avatar_url"] != "https://example.com/avatar.jpg" {
		t.Fatalf("seller_avatar_url = %v, want display-ready URL https://example.com/avatar.jpg", decoded["seller_avatar_url"])
	}
	auctionCard := decoded["auction"].(map[string]interface{})
	seller := auctionCard["seller"].(map[string]interface{})
	user := seller["user"].(map[string]interface{})
	if user["username"] != "  user_deadbeef  " || seller["farm_name"] != "  Acme Farm  " {
		t.Fatalf("nested seller identity mismatch: seller=%#v user=%#v", seller, user)
	}
	if user["avatar_url"] != "https://example.com/avatar.jpg" || seller["store_image_url"] != "https://example.com/store.jpg" {
		t.Fatalf("nested seller images mismatch: seller=%#v user=%#v", seller, user)
	}

	requireAuctionViewerCapabilitiesMap(t, decoded, commerceshared.EvaluateAuctionViewerCapabilities(commerceshared.AuctionViewerCapabilitiesInput{
		ViewerID:          viewerID,
		SellerID:          auction.SellerID,
		Status:            string(auction.Status),
		SellerTrustActive: false,
		BuyNowPrice:       auction.BuyNowPrice,
	}))
}

func TestAuctionToResponse_VarietyAndSizeIdentityProjection(t *testing.T) {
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
				Title:              "Master Auction Koi",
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
				Title:         "Custom Auction Koi",
				VarietyCustom: ptrString("Louhan Red"),
				SizeCm:        ptrInt(22),
			},
			wantVariety: "Louhan Red",
			wantSize:    float64(22),
		},
		{
			name: "absent variety stays empty and absent size stays null",
			product: &productEntity.Product{
				Title: "Unknown Identity Auction Koi",
			},
			wantVariety: "",
			wantSize:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			auction := &entity.Auction{
				ID:           uuid.New(),
				SellerID:     uuid.New(),
				ProductID:    uuid.New(),
				StartPrice:   50000,
				BidIncrement: 5000,
				StartAt:      time.Now().UTC(),
				EndAt:        time.Now().UTC().Add(24 * time.Hour),
				Status:       entity.StatusActive,
				CreatedAt:    time.Now().UTC(),
				UpdatedAt:    time.Now().UTC(),
			}

			raw, err := json.Marshal(auctionToResponse(auction, tc.product, auction.SellerID))
			if err != nil {
				t.Fatalf("marshal failed: %v", err)
			}
			var decoded map[string]interface{}
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("unmarshal failed: %v", err)
			}

			if decoded["variety"] != tc.wantVariety {
				t.Fatalf("variety = %v, want %q", decoded["variety"], tc.wantVariety)
			}
			if decoded["size_cm"] != tc.wantSize {
				t.Fatalf("size_cm = %v, want %v", decoded["size_cm"], tc.wantSize)
			}
		})
	}
}

func TestAuctionToDetailResponseWithSeller_EmitsCanonicalProductFields(t *testing.T) {
	auction := &entity.Auction{
		ID:           uuid.New(),
		SellerID:     uuid.New(),
		ProductID:    uuid.New(),
		StartPrice:   50000,
		BidIncrement: 5000,
		StartAt:      time.Now().UTC(),
		EndAt:        time.Now().UTC().Add(24 * time.Hour),
		Status:       entity.StatusActive,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	sellerCard := publiccard.SellerCard{
		User: publiccard.UserCard{
			ID:       auction.SellerID,
			Username: "user_deadbeef",
		},
	}
	sellerInfo := sellerdisplay.Info{
		Username:           "seller_user",
		FarmName:           "Acme Farm",
		AccountStatus:      "active",
		IsDeleted:          false,
		SubscriptionStatus: "active",
		Tier:               "pro",
	}
	product := &productEntity.Product{
		ID:          uuid.New(),
		SellerID:    auction.SellerID,
		Title:       "Showa Koi 30cm",
		Description: "Premium showa",
		MediaURLs: []productEntity.ProductMedia{
			{URL: "https://cdn.example.com/koi-1.jpg"},
			{URL: "https://cdn.example.com/koi-2.jpg"},
		},
		VarietyCustom:   ptrString("Showa"),
		SizeCm:          ptrInt(30),
		AgeMonths:       ptrInt(8),
		Gender:          ptrString("female"),
		Breeder:         ptrString("Acme Farm"),
		Bloodline:       ptrString("Ogata"),
		Certificates:    []string{"cert-a"},
		PreparationTime: "1_3_days",
	}

	resp := auctionToDetailResponseWithSeller(auction, sellerCard, sellerInfo, product, "", nil, nil)
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if _, ok := decoded["origin"]; ok {
		t.Fatalf("origin unexpectedly present: %#v", decoded["origin"])
	}
	if _, ok := decoded["shipping_options"]; ok {
		t.Fatalf("shipping_options unexpectedly present: %#v", decoded["shipping_options"])
	}
	if decoded["title"] != "Showa Koi 30cm" {
		t.Fatalf("title = %v, want Showa Koi 30cm", decoded["title"])
	}
	if decoded["description"] != "Premium showa" {
		t.Fatalf("description = %v, want Premium showa", decoded["description"])
	}
	if decoded["variety"] != "Showa" {
		t.Fatalf("variety = %v, want Showa", decoded["variety"])
	}
	if decoded["size_cm"] != float64(30) {
		t.Fatalf("size_cm = %v, want 30", decoded["size_cm"])
	}
	if decoded["age_months"] != float64(8) {
		t.Fatalf("age_months = %v, want 8", decoded["age_months"])
	}
	if decoded["preparation_time"] != "1_3_days" {
		t.Fatalf("preparation_time = %v, want short", decoded["preparation_time"])
	}
	mediaURLs, ok := decoded["media_urls"].([]interface{})
	if !ok || len(mediaURLs) != 2 {
		t.Fatalf("media_urls = %#v, want 2 items", decoded["media_urls"])
	}
	if mediaURLs[0] != "https://cdn.example.com/koi-1.jpg" || mediaURLs[1] != "https://cdn.example.com/koi-2.jpg" {
		t.Fatalf("media_urls = %#v, want both CDN urls", mediaURLs)
	}
	if decoded["gender"] != "female" {
		t.Fatalf("gender = %v, want female", decoded["gender"])
	}
	if decoded["breeder"] != "Acme Farm" {
		t.Fatalf("breeder = %v, want Acme Farm", decoded["breeder"])
	}
	if decoded["bloodline"] != "Ogata" {
		t.Fatalf("bloodline = %v, want Ogata", decoded["bloodline"])
	}
	certificates, ok := decoded["certificates"].([]interface{})
	if !ok || len(certificates) != 1 || certificates[0] != "cert-a" {
		t.Fatalf("certificates = %#v, want [cert-a]", decoded["certificates"])
	}
}

func TestAuctionToDetailResponseWithSeller_MapsSharedViewerCapabilities(t *testing.T) {
	auction := &entity.Auction{
		ID:           uuid.New(),
		SellerID:     uuid.New(),
		ProductID:    uuid.New(),
		StartPrice:   50000,
		BidIncrement: 5000,
		StartAt:      time.Now().UTC(),
		EndAt:        time.Now().UTC().Add(24 * time.Hour),
		Status:       entity.StatusActive,
		BuyNowPrice:  ptrInt64(75000),
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	sellerCard := publiccard.SellerCard{
		Lifecycle: ptrString("active"),
		User: publiccard.UserCard{
			ID:       auction.SellerID,
			Username: "user_deadbeef",
		},
	}
	sellerInfo := sellerdisplay.Info{
		Username:           "seller_user",
		FarmName:           "Acme Farm",
		AccountStatus:      "active",
		IsDeleted:          false,
		SubscriptionStatus: "active",
		Tier:               "pro",
	}
	viewerID := uuid.New()
	resp := auctionToDetailResponseWithSeller(auction, sellerCard, sellerInfo, nil, "", nil, &viewerID)
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}

	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	requireAuctionViewerCapabilitiesMap(t, decoded, commerceshared.EvaluateAuctionViewerCapabilities(commerceshared.AuctionViewerCapabilitiesInput{
		ViewerID:          viewerID,
		SellerID:          auction.SellerID,
		Status:            string(auction.Status),
		SellerTrustActive: true,
		BuyNowPrice:       auction.BuyNowPrice,
	}))
}

func requireAuctionViewerCapabilitiesMap(t *testing.T, decoded map[string]interface{}, want commerceshared.ViewerCapabilities) {
	t.Helper()

	capabilities, ok := decoded["viewer_capabilities"].(map[string]interface{})
	if !ok {
		t.Fatalf("viewer_capabilities = %#v, want object", decoded["viewer_capabilities"])
	}
	if capabilities["role"] != want.Role {
		t.Fatalf("role = %v, want %s", capabilities["role"], want.Role)
	}
	if capabilities["can_manage"] != want.CanManage {
		t.Fatalf("can_manage = %v, want %v", capabilities["can_manage"], want.CanManage)
	}
	if capabilities["can_edit"] != want.CanEdit {
		t.Fatalf("can_edit = %v, want %v", capabilities["can_edit"], want.CanEdit)
	}
	if capabilities["can_promote"] != want.CanPromote {
		t.Fatalf("can_promote = %v, want %v", capabilities["can_promote"], want.CanPromote)
	}
	if capabilities["can_chat"] != want.CanChat {
		t.Fatalf("can_chat = %v, want %v", capabilities["can_chat"], want.CanChat)
	}
	if capabilities["can_negotiate"] != want.CanNegotiate {
		t.Fatalf("can_negotiate = %v, want %v", capabilities["can_negotiate"], want.CanNegotiate)
	}
	if capabilities["can_buy"] != want.CanBuy {
		t.Fatalf("can_buy = %v, want %v", capabilities["can_buy"], want.CanBuy)
	}
	if capabilities["can_bid"] != want.CanBid {
		t.Fatalf("can_bid = %v, want %v", capabilities["can_bid"], want.CanBid)
	}
	if capabilities["can_buy_now"] != want.CanBuyNow {
		t.Fatalf("can_buy_now = %v, want %v", capabilities["can_buy_now"], want.CanBuyNow)
	}
}

func ptrInt64(v int64) *int64 {
	return &v
}

func ptrInt(v int) *int {
	return &v
}

func ptrString(v string) *string {
	return &v
}
