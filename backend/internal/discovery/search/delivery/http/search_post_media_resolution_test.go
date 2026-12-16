package http

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/s3presign"
)

const testSearchCDNBase = "https://cdn.example.test"

// configureSearchMediaResolver installs the canonical mediaresolve config for
// /search/posts read-resolution proofs. Every other test in this package
// exercises absolute URLs, whose resolution is a pass-through under any config.
func configureSearchMediaResolver(cdnBase string) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{
		PresignCfg: s3presign.Config{
			Region:    "ap-southeast-1",
			AccessKey: "test-access-key",
			SecretKey: "test-secret-key",
			Bucket:    "hishumi-media",
		},
		CDNBaseURL: cdnBase,
		ReadTTL:    time.Minute,
	})
}

func searchPostPreviewWithMedia(mediaURLs ...string) *entity.PostPreview {
	return &entity.PostPreview{
		ID:             uuid.New(),
		AuthorID:       uuid.New(),
		Type:           "post",
		Caption:        "searchable content",
		MediaURLs:      mediaURLs,
		CreatedAt:      time.Date(2026, time.September, 16, 10, 0, 0, 0, time.UTC),
		AuthorUsername: "alice",
	}
}

func searchPostRow(t *testing.T, preview *entity.PostPreview) map[string]interface{} {
	t.Helper()
	items := contentPreviewsToResponseWithProjections([]*entity.PostPreview{preview}, nil, nil, nil)
	if len(items) != 1 {
		t.Fatalf("expected 1 search content row; got %d", len(items))
	}
	return items[0]
}

func searchRowMediaRefs(t *testing.T, item map[string]interface{}) []mediaref.MediaRef {
	t.Helper()
	refs, ok := item["media"].([]mediaref.MediaRef)
	if !ok {
		t.Fatalf("media = %#v; want []mediaref.MediaRef", item["media"])
	}
	return refs
}

func searchRowFlatMediaURLs(t *testing.T, item map[string]interface{}) []string {
	t.Helper()
	urls, ok := item["media_urls"].([]string)
	if !ok {
		t.Fatalf("media_urls = %#v; want []string", item["media_urls"])
	}
	return urls
}

func searchRowThumbnail(t *testing.T, item map[string]interface{}) *string {
	t.Helper()
	v, ok := item["thumbnail_url"]
	if !ok {
		t.Fatalf("thumbnail_url key missing from the post row")
	}
	if v == nil {
		return nil
	}
	s, ok := v.(*string)
	if !ok {
		t.Fatalf("thumbnail_url = %#v; want *string or nil", v)
	}
	return s
}

func searchRowCard(t *testing.T, item map[string]interface{}) publiccard.PostCard {
	t.Helper()
	card, ok := item["card"].(publiccard.PostCard)
	if !ok {
		t.Fatalf("card = %#v; want publiccard.PostCard", item["card"])
	}
	return card
}

// SearchPost loads persisted `post_media.media_url` references. The
// /search/posts read surface must project them through the canonical
// mediaresolve authority on EVERY media surface of the row — and the three
// surfaces must agree, since they are one resolved list.
func TestPostPreviewsToResponse_ResolvesPostMediaStorageReference(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	preview := searchPostPreviewWithMedia("images/1749600000000_search.jpg")
	item := searchPostRow(t, preview)

	want := testSearchCDNBase + "/images/1749600000000_search.jpg"

	flat := searchRowFlatMediaURLs(t, item)
	if len(flat) != 1 || flat[0] != want {
		t.Fatalf("media_urls = %#v; want [%q]", flat, want)
	}

	refs := searchRowMediaRefs(t, item)
	if len(refs) != 1 || refs[0].URL != want {
		t.Fatalf("media[0].url = %#v; want %q", refs, want)
	}

	card := searchRowCard(t, item)
	if len(card.Media) != 1 || card.Media[0].URL != want {
		t.Fatalf("card.media[0].url = %#v; want %q", card.Media, want)
	}

	// NEGATIVE: the raw persisted reference must never be emitted anywhere on
	// the row.
	for _, surface := range []string{flat[0], refs[0].URL, card.Media[0].URL} {
		if surface == "images/1749600000000_search.jpg" {
			t.Fatalf("row leaked raw persisted reference %q", surface)
		}
	}
}

func TestPostPreviewsToResponse_ResolvesRawBucketURL(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	preview := searchPostPreviewWithMedia(
		"https://hishumi-media.s3.ap-southeast-1.amazonaws.com/images/search-photo.jpg",
	)
	item := searchPostRow(t, preview)

	want := testSearchCDNBase + "/images/search-photo.jpg"
	if got := searchRowFlatMediaURLs(t, item)[0]; got != want {
		t.Fatalf("media_urls[0] = %q; want resolved read URL %q", got, want)
	}
	if got := searchRowMediaRefs(t, item)[0].URL; got != want {
		t.Fatalf("media[0].url = %q; want resolved read URL %q", got, want)
	}
}

func TestPostPreviewsToResponse_PreservesExternalAbsoluteURL(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	external := "https://cdn.example.com/content/search-image.jpg"
	item := searchPostRow(t, searchPostPreviewWithMedia(external))

	if got := searchRowFlatMediaURLs(t, item)[0]; got != external {
		t.Fatalf("media_urls[0] = %q; want external URL passed through %q", got, external)
	}
	if got := searchRowCard(t, item).Media[0].URL; got != external {
		t.Fatalf("card.media[0].url = %q; want external URL passed through %q", got, external)
	}
}

// Fail-open contract: resolution failure must never erase a persisted
// reference. With an unconfigured resolver the raw reference is emitted
// trimmed and unchanged.
func TestPostPreviewsToResponse_FailOpenKeepsPersistedReference(t *testing.T) {
	mediaresolve.SetDefaultConfig(mediaresolve.Config{})

	raw := "https://hishumi-media.s3.ap-southeast-1.amazonaws.com/images/photo.jpg"
	item := searchPostRow(t, searchPostPreviewWithMedia(raw))

	if got := searchRowFlatMediaURLs(t, item)[0]; got != raw {
		t.Fatalf("media_urls[0] = %q; want fail-open raw reference %q", got, raw)
	}
	if got := searchRowCard(t, item).Media[0].URL; got != raw {
		t.Fatalf("card.media[0].url = %q; want fail-open raw reference %q", got, raw)
	}
}

// Search-specific business semantics: the DISTINCT + ORDER BY media_url array
// produced by SearchPost is preserved element-for-element (length, order,
// and empty entries) — resolution must not reshape, dedupe, or reorder it.
func TestPostPreviewsToResponse_PreservesSearchMediaOrderAndShape(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	item := searchPostRow(t, searchPostPreviewWithMedia("", "images/b.jpg", "images/a.jpg"))

	flat := searchRowFlatMediaURLs(t, item)
	if len(flat) != 3 {
		t.Fatalf("media_urls length = %d; want 3 (shape preserved)", len(flat))
	}
	if flat[0] != "" {
		t.Fatalf("media_urls[0] = %q; want empty preserved", flat[0])
	}
	if flat[1] != testSearchCDNBase+"/images/b.jpg" || flat[2] != testSearchCDNBase+"/images/a.jpg" {
		t.Fatalf("media_urls = %#v; want [\"\" resolved(b) resolved(a)] in input order", flat)
	}
}

// IMAGE media: the display is the original until a persisted medium derivative
// exists. The read path never synthesizes a variant key.
func TestPostPreviewsToResponse_ImageThumbnailIsOriginalWithoutDerivative(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	preview := searchPostPreviewWithMedia("images/photo.jpg")
	preview.MediaTypes = []string{"image"}
	item := searchPostRow(t, preview)

	thumb := searchRowThumbnail(t, item)
	want := testSearchCDNBase + "/images/photo.jpg"
	if thumb == nil || *thumb != want {
		t.Fatalf("thumbnail_url = %v; want original image %q", thumb, want)
	}
}

// VIDEO media: the row thumbnail is the derived POSTER frame — the raw mp4
// reference must NEVER be handed to the image decoder.
func TestPostPreviewsToResponse_VideoThumbnailIsPosterNeverTheMp4(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	preview := searchPostPreviewWithMedia("videos/clip.mp4")
	preview.MediaTypes = []string{"video"}
	preview.MediaStatuses = []string{"ready"}
	item := searchPostRow(t, preview)

	thumb := searchRowThumbnail(t, item)
	wantPoster := testSearchCDNBase + "/videos/clip_poster.jpg"
	if thumb == nil || *thumb != wantPoster {
		t.Fatalf("thumbnail_url = %v; want poster %q", thumb, wantPoster)
	}

	// NEGATIVE: the video file itself can never be the thumbnail.
	rawVideo := testSearchCDNBase + "/videos/clip.mp4"
	if thumb != nil && *thumb == rawVideo {
		t.Fatalf("thumbnail_url leaked the raw video reference %q", rawVideo)
	}
}

// Mixed media: the FIRST image wins over a video for the thumbnail (image
// variant), matching the canonical card rule.
func TestPostPreviewsToResponse_FirstImageWinsOverVideo(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	preview := searchPostPreviewWithMedia("videos/clip.mp4", "images/photo.jpg")
	preview.MediaTypes = []string{"video", "image"}
	item := searchPostRow(t, preview)

	thumb := searchRowThumbnail(t, item)
	want := testSearchCDNBase + "/images/photo.jpg"
	if thumb == nil || *thumb != want {
		t.Fatalf("thumbnail_url = %v; want first image original %q", thumb, want)
	}
}

// No usable thumbnail: the row emits an explicit nil instead of a video URL,
// so the renderer falls back to its placeholder.
func TestPostPreviewsToResponse_NoMediaHasNoThumbnail(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	item := searchPostRow(t, searchPostPreviewWithMedia())
	if thumb := searchRowThumbnail(t, item); thumb != nil {
		t.Fatalf("thumbnail_url = %v; want nil", thumb)
	}
}

// No content media at all: the row must keep the shape SearchPost produced
// (absent media_urls stays absent-shaped, media refs stay an empty non-nil
// slice) and must not invent a URL.
func TestPostPreviewsToResponse_NoMediaEmitsEmptyShape(t *testing.T) {
	configureSearchMediaResolver(testSearchCDNBase)

	item := searchPostRow(t, searchPostPreviewWithMedia())

	flat := searchRowFlatMediaURLs(t, item)
	if len(flat) != 0 {
		t.Fatalf("media_urls = %#v; want empty", flat)
	}
	if refs := searchRowMediaRefs(t, item); len(refs) != 0 {
		t.Fatalf("media = %#v; want empty refs", refs)
	}
	if card := searchRowCard(t, item); len(card.Media) != 0 {
		t.Fatalf("card.media = %#v; want empty", card.Media)
	}
}
