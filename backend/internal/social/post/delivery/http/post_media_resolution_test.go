package http

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/internal/social/post/entity"
)

const testCDNBase = "https://cdn.example.test"

func configurePostMediaResolver(t *testing.T, cdnBase string) {
	t.Helper()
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

func postWithMedia(t *testing.T, mediaURLs ...string) (*entity.Post, []*entity.PostMedia) {
	t.Helper()
	post := &entity.Post{
		ID:         uuid.New(),
		AuthorID:   uuid.New(),
		Status:     entity.StatusActive,
		Visibility: entity.VisibilityPublic,
		CreatedAt:  time.Date(2026, time.September, 16, 10, 0, 0, 0, time.UTC),
		UpdatedAt:  time.Date(2026, time.September, 16, 10, 0, 0, 0, time.UTC),
	}
	media := make([]*entity.PostMedia, 0, len(mediaURLs))
	for i, url := range mediaURLs {
		media = append(media, &entity.PostMedia{
			ID:        uuid.New(),
			PostID:    post.ID,
			MediaURL:  url,
			MediaType: entity.MediaTypeImage,
			Position:  i,
			CreatedAt: time.Date(2026, time.September, 16, 10, 0, 0, 0, time.UTC),
		})
	}
	return post, media
}

func intPtrForMedia(v int) *int { return &v }

// Video items emit the poster frame ONLY once readiness is verified; images
// emit the original until a derivative is persisted. This is the same card
// rule comments and feed use — content detail was the only surface without it.
func TestToPostResponse_VideoEmitsPosterAndPersistedMetadata(t *testing.T) {
	configurePostMediaResolver(t, testCDNBase)
	post, media := postWithMedia(t, "videos/clip.mp4")
	media[0].MediaType = entity.MediaTypeVideo
	// Ready means the readiness worker verified the poster; only then is the
	// poster projected. Without it the thumbnail stays nil (processing).
	media[0].Status = "ready"
	media[0].DurationMs = intPtrForMedia(12500)
	media[0].Width = intPtrForMedia(1920)
	media[0].Height = intPtrForMedia(1080)
	media[0].Blurhash = strPtrForMedia("LKO2?U%2Tw=w]~RBVZRi};RPxuwH")

	resp := ToPostResponse(post, media)
	if len(resp.Media) != 1 {
		t.Fatalf("len(media) = %d, want 1", len(resp.Media))
	}
	item := resp.Media[0]
	if item.ThumbnailURL == nil || !strings.HasSuffix(*item.ThumbnailURL, "videos/clip_poster.jpg") {
		t.Fatalf("thumbnail_url = %#v, want derived poster frame", item.ThumbnailURL)
	}
	if item.DurationMs == nil || *item.DurationMs != 12500 {
		t.Fatalf("duration_ms = %#v, want 12500 persisted", item.DurationMs)
	}
	if item.Width == nil || *item.Width != 1920 || item.Height == nil || *item.Height != 1080 {
		t.Fatalf("dims = %#v/%#v, want 1920/1080 persisted", item.Width, item.Height)
	}
}

func strPtrForMedia(s string) *string { return &s }

// post_media.media_url may hold a storage reference or a URL. The mobile
// content card renders media[].url directly, so this surface must project the
// persisted reference through the canonical mediaresolve authority.
func TestToPostResponse_ResolvesStorageReferenceToReadURL(t *testing.T) {
	configurePostMediaResolver(t, testCDNBase)

	post, media := postWithMedia(t, "images/1749600000000_author.jpg")
	resp := ToPostResponse(post, media)

	if len(resp.Media) != 1 {
		t.Fatalf("media length = %d; want 1", len(resp.Media))
	}
	want := testCDNBase + "/images/1749600000000_author.jpg"
	if resp.Media[0].URL != want {
		t.Fatalf("media[0].url = %q; want resolved read URL %q", resp.Media[0].URL, want)
	}
}

func TestToPostResponse_ResolvesRawBucketURLToReadURL(t *testing.T) {
	configurePostMediaResolver(t, testCDNBase)

	post, media := postWithMedia(t,
		"https://hishumi-media.s3.ap-southeast-1.amazonaws.com/images/photo.jpg",
	)
	resp := ToPostResponse(post, media)

	want := testCDNBase + "/images/photo.jpg"
	if resp.Media[0].URL != want {
		t.Fatalf("media[0].url = %q; want resolved read URL %q", resp.Media[0].URL, want)
	}
}

func TestToPostResponse_PreservesExternalAbsoluteURL(t *testing.T) {
	configurePostMediaResolver(t, testCDNBase)

	external := "https://cdn.example.com/content/image-a.jpg"
	post, media := postWithMedia(t, external)
	resp := ToPostResponse(post, media)

	if resp.Media[0].URL != external {
		t.Fatalf("media[0].url = %q; want external URL passed through %q", resp.Media[0].URL, external)
	}
}

// Fail-open contract: resolution failure must never erase a persisted
// reference. The raw reference is emitted unchanged.
func TestToPostResponse_FailOpenKeepsPersistedReference(t *testing.T) {
	// Unconfigured resolver: no CDN base, invalid presign config.
	mediaresolve.SetDefaultConfig(mediaresolve.Config{})

	raw := "https://hishumi-media.s3.ap-southeast-1.amazonaws.com/images/photo.jpg"
	post, media := postWithMedia(t, raw)
	resp := ToPostResponse(post, media)

	if resp.Media[0].URL != raw {
		t.Fatalf("media[0].url = %q; want fail-open raw reference %q", resp.Media[0].URL, raw)
	}
}

func TestToPostResponse_EmptyMediaURLStaysEmpty(t *testing.T) {
	configurePostMediaResolver(t, testCDNBase)

	post, media := postWithMedia(t, "")
	resp := ToPostResponse(post, media)

	if resp.Media[0].URL != "" {
		t.Fatalf("media[0].url = %q; want empty", resp.Media[0].URL)
	}
}

// POSITIVE + NEGATIVE PROOF — the canonical card media refs and the flat
// `media[].url` array are ONE authority: both must carry the resolved read
// URL and can never disagree. The negative arm pins that the raw persisted
// `post_media.media_url` storage reference never reaches the card, which
// was the competing resolution authority this convergence removed.
func TestToPostResponseWithAuthorAndProjection_CardMediaMatchesResolvedFlatMedia(t *testing.T) {
	configurePostMediaResolver(t, testCDNBase)

	post, media := postWithMedia(t, "images/a.jpg", "videos/b.mp4")
	media[1].MediaType = entity.MediaTypeVideo
	author := publiccard.NewWithLifecycle(post.AuthorID, "author", nil, "active")

	resp := ToPostResponseWithAuthorAndProjection(post, media, &author, nil)

	if resp.Card == nil {
		t.Fatal("card is nil; want canonical PostCard")
	}
	want := []string{testCDNBase + "/images/a.jpg", testCDNBase + "/videos/b.mp4"}
	if len(resp.Card.Media) != len(resp.Media) {
		t.Fatalf("card media length = %d; want %d (must mirror flat media)", len(resp.Card.Media), len(resp.Media))
	}
	for i := range resp.Card.Media {
		if resp.Card.Media[i].URL != want[i] {
			t.Fatalf("card media[%d].url = %q; want resolved read URL %q", i, resp.Card.Media[i].URL, want[i])
		}
		if resp.Card.Media[i].URL != resp.Media[i].URL {
			t.Fatalf("card media[%d].url = %q disagrees with flat media[%d].url = %q", i, resp.Card.Media[i].URL, i, resp.Media[i].URL)
		}
	}

	// NEGATIVE: the raw persisted reference must never be emitted on the card.
	for i, ref := range resp.Card.Media {
		if ref.URL == "images/a.jpg" || ref.URL == "videos/b.mp4" {
			t.Fatalf("card media[%d] leaked raw persisted reference %q", i, ref.URL)
		}
	}
}

// The response must preserve the canonical media identity (type + position)
// alongside the resolved URL — resolution must not reshape the contract.
func TestToPostResponse_ResolutionPreservesTypeAndPosition(t *testing.T) {
	configurePostMediaResolver(t, testCDNBase)

	post, media := postWithMedia(t, "images/a.jpg", "videos/b.mp4")
	media[1].MediaType = entity.MediaTypeVideo

	resp := ToPostResponse(post, media)

	if resp.Media[0].Type != "image" || resp.Media[1].Type != "video" {
		t.Fatalf("types = %q,%q; want image,video", resp.Media[0].Type, resp.Media[1].Type)
	}
	if resp.Media[0].Position != 0 || resp.Media[1].Position != 1 {
		t.Fatalf("positions = %d,%d; want 0,1", resp.Media[0].Position, resp.Media[1].Position)
	}
	if resp.Media[1].URL != testCDNBase+"/videos/b.mp4" {
		t.Fatalf("media[1].url = %q; want resolved video read URL", resp.Media[1].URL)
	}
}
