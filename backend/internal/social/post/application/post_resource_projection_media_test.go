package application

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/stretchr/testify/require"
)

// ROOT CAUSE REGRESSION (Feed/Chat product cards rendered placeholders):
// products.media_urls is persisted as a JSON array of OBJECTS
// ({url, thumbnail_url, width, height, duration_ms, status}) — see
// ProductRepositoryImpl.Create/Update (mustMarshalJSON([]ProductMedia)) and the
// seed-demo writer. The projection resolver previously decoded that blob into
// []string, which ALWAYS fails on the object shape and silently returned nil,
// dropping both `media` and `thumbnail_url` from the LIVE envelope. The card
// then fell back to its type placeholder.
//
// These tests pin the canonical object shape through the accelerator path so
// the failure can never be reintroduced silently.

func setMediaResolveConfig(t *testing.T) {
	t.Helper()
	mediaresolve.SetDefaultConfig(mediaresolve.Config{
		PresignCfg: s3presign.Config{
			Region:    "us-east-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-uploads",
		},
		CDNBaseURL: "https://cdn.example.test",
		ReadTTL:    time.Minute,
	})
}

func TestDecodeProductMedia_CanonicalObjectShapeIsNotFlattened(t *testing.T) {
	raw := json.RawMessage(`[{"url":"images/commerce/demo/a01a.jpg","thumbnail_url":"images/commerce/demo/a01a.jpg","status":"ready"}]`)

	// The exact shape that used to be dropped: a flat []string decode fails.
	var flat []string
	require.Error(t, json.Unmarshal(raw, &flat), "canonical object media can never be flattened into []string")

	media := decodeProductMedia(raw)
	require.Len(t, media, 1)
	require.Equal(t, "images/commerce/demo/a01a.jpg", media[0].URL)
	require.NotNil(t, media[0].ThumbnailURL)
}

func TestDecodeProductMedia_LegacyBareStringsAreTolerated(t *testing.T) {
	media := decodeProductMedia(json.RawMessage(`["images/legacy.jpg"]`))
	require.Len(t, media, 1)
	require.Equal(t, "images/legacy.jpg", media[0].URL)
}

func TestDecodeProductMedia_MalformedYieldsNil(t *testing.T) {
	require.Nil(t, decodeProductMedia(nil))
	require.Nil(t, decodeProductMedia(json.RawMessage(`null`)))
	require.Nil(t, decodeProductMedia(json.RawMessage(`{`)))
}

func TestBuildForSaleProjection_CardThumbnailFromCanonicalObjectMedia(t *testing.T) {
	setMediaResolveConfig(t)
	raw := json.RawMessage(`[{"url":"images/commerce/demo/p01a.jpg","status":"ready"},{"url":"images/commerce/demo/p01b.jpg","status":"ready"}]`)

	row := fpsTargetRow{
		found:              true,
		sellerID:           uuid.New(),
		title:              "Kohaku Premium 25cm",
		price:              1250000,
		status:             "active",
		quantityAvailable:  1,
		negotiationEnabled: true,
		visibility:         "public",
		username:           "yayan",
		accountStatus:      "active",
		subscriptionStatus: "active",
		media:              decodeProductMedia(raw),
	}

	proj, err := buildForSaleProjection(uuid.Nil, uuid.New(), row, true, nil)
	require.NoError(t, err)
	require.NotNil(t, proj.ForSale)

	// No verified derivative yet: the display is the original image. A
	// synthesized `medium` key is exactly the 404 this refactor removes.
	require.NotNil(t, proj.ForSale.ThumbnailURL)
	require.Equal(t, "https://cdn.example.test/images/commerce/demo/p01a.jpg", *proj.ForSale.ThumbnailURL)
	require.Len(t, proj.ForSale.Media, 2)
}

func TestBuildForSaleProjection_VideoOnlyMediaUsesPosterNotMP4(t *testing.T) {
	setMediaResolveConfig(t)
	raw := json.RawMessage(`[{"url":"videos/commerce/demo/clip.mp4","status":"ready"}]`)

	row := fpsTargetRow{
		found:              true,
		sellerID:           uuid.New(),
		title:              "Kohaku Video",
		price:              1000000,
		status:             "active",
		quantityAvailable:  1,
		visibility:         "public",
		username:           "yayan",
		accountStatus:      "active",
		subscriptionStatus: "active",
		media:              decodeProductMedia(raw),
	}

	proj, err := buildForSaleProjection(uuid.Nil, uuid.New(), row, true, nil)
	require.NoError(t, err)
	require.NotNil(t, proj.ForSale)
	require.NotNil(t, proj.ForSale.ThumbnailURL)
	require.Equal(t, "https://cdn.example.test/videos/commerce/demo/clip_poster.jpg", *proj.ForSale.ThumbnailURL)
	require.NotContains(t, *proj.ForSale.ThumbnailURL, ".mp4")
}

func TestBuildForSaleProjection_NoMediaKeepsThumbnailNil(t *testing.T) {
	setMediaResolveConfig(t)
	row := fpsTargetRow{
		found:              true,
		sellerID:           uuid.New(),
		title:              "Kohaku Tanpa Media",
		price:              1000000,
		status:             "active",
		quantityAvailable:  1,
		visibility:         "public",
		username:           "yayan",
		accountStatus:      "active",
		subscriptionStatus: "active",
		media:              decodeProductMedia(json.RawMessage(`[]`)),
	}

	proj, err := buildForSaleProjection(uuid.Nil, uuid.New(), row, true, nil)
	require.NoError(t, err)
	require.NotNil(t, proj.ForSale)
	require.Nil(t, proj.ForSale.ThumbnailURL)
	require.Empty(t, proj.ForSale.Media)
}

func TestBuildAuctionProjection_CardThumbnailFromCanonicalObjectMedia(t *testing.T) {
	setMediaResolveConfig(t)
	raw := json.RawMessage(`[{"url":"images/commerce/demo/a01a.jpg","status":"ready"}]`)
	currentBid := int64(1500000)

	row := auctionTargetRow{
		found:              true,
		sellerID:           uuid.New(),
		title:              "Kohaku Jumbo 45cm — Lelang Spesial",
		currentBid:         &currentBid,
		endAt:              time.Now().UTC().Add(24 * time.Hour),
		status:             "active",
		username:           "yayan",
		accountStatus:      "active",
		subscriptionStatus: "active",
		media:              decodeProductMedia(raw),
	}

	proj, err := buildAuctionProjection(uuid.Nil, uuid.New(), row, true, nil)
	require.NoError(t, err)
	require.NotNil(t, proj.Auction)
	require.NotNil(t, proj.Auction.ThumbnailURL)
	require.Equal(t, "https://cdn.example.test/images/commerce/demo/a01a.jpg", *proj.Auction.ThumbnailURL)
	require.Len(t, proj.Auction.Media, 1)
}

func TestBuildAuctionProjection_VideoOnlyMediaUsesPosterNotMP4(t *testing.T) {
	setMediaResolveConfig(t)
	raw := json.RawMessage(`[{"url":"videos/commerce/demo/auc.mp4","status":"ready"}]`)

	row := auctionTargetRow{
		found:              true,
		sellerID:           uuid.New(),
		title:              "Lelang Video",
		endAt:              time.Now().UTC().Add(24 * time.Hour),
		status:             "active",
		username:           "yayan",
		accountStatus:      "active",
		subscriptionStatus: "active",
		media:              decodeProductMedia(raw),
	}

	proj, err := buildAuctionProjection(uuid.Nil, uuid.New(), row, true, nil)
	require.NoError(t, err)
	require.NotNil(t, proj.Auction)
	require.NotNil(t, proj.Auction.ThumbnailURL)
	require.Equal(t, "https://cdn.example.test/videos/commerce/demo/auc_poster.jpg", *proj.Auction.ThumbnailURL)
	require.NotContains(t, *proj.Auction.ThumbnailURL, ".mp4")
}
