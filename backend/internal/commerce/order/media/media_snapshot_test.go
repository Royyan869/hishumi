package media

import (
	"testing"

	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/stretchr/testify/require"
)

func TestSnapshotProductMedia_NormalizesAndFreezes(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	blurhash := "L00000"
	product := &productentity.Product{
		MediaURLs: []productentity.ProductMedia{
			{
				URL:      "https://cdn.example.test/images/commerce/koi.jpg",
				Blurhash: &blurhash,
				Width:    intPtr(1200),
				Height:   intPtr(1500),
			},
		},
	}

	snapshot := SnapshotProductMedia(product)
	require.Len(t, snapshot, 1)
	// The resolved read URL is never the persisted identity: it is reduced to
	// the stable storage key.
	require.Equal(t, "images/commerce/koi.jpg", snapshot[0].URL)
	require.NotNil(t, snapshot[0].Blurhash)
	require.Equal(t, blurhash, *snapshot[0].Blurhash)

	// The snapshot is a frozen copy: later product media changes must not
	// mutate it.
	product.MediaURLs[0].URL = "images/commerce/changed.jpg"
	product.MediaURLs = append(product.MediaURLs, productentity.ProductMedia{URL: "images/commerce/extra.jpg"})
	require.Len(t, snapshot, 1)
	require.Equal(t, "images/commerce/koi.jpg", snapshot[0].URL)
}

func TestThumbnail_ResolvesThroughCanonicalRule(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{CDNBaseURL: "https://cdn.example.test"})

	thumbnail := Thumbnail([]productentity.ProductMedia{{URL: "images/commerce/koi.jpg"}})
	require.NotNil(t, thumbnail)
	require.Equal(t, "https://cdn.example.test/images/commerce/koi.jpg", *thumbnail)
}

func TestEncodeDecode_RoundTripsStructuredSnapshot(t *testing.T) {
	original := []productentity.ProductMedia{{URL: "images/commerce/koi.jpg"}}
	decoded := Decode(Encode(original))
	require.Len(t, decoded, 1)
	require.Equal(t, "images/commerce/koi.jpg", decoded[0].URL)

	require.Empty(t, Decode(Encode(nil)))
	require.Empty(t, Decode([]byte("not-json")))
}

func intPtr(v int) *int { return &v }
