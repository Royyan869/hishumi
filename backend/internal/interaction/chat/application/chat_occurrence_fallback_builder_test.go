package application

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/s3presign"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// CONTENT FALLBACK SNAPSHOT CONTRACT
//
// The persisted `fallback_snapshot` for a Content occurrence carries DISPLAY
// identity only: caption excerpt + author identity. Content media is never
// transported here, because a persisted `post_media.media_url` is a storage
// reference that only the canonical Content read authority (mediaresolve, via
// the chat content projection resolver) may project into a readable URL. A raw
// persisted reference must never leak into an unrelated display snapshot.

// capturedQueryRowTx captures the SQL actually issued by the fallback builder and
// returns a canned row, so the snapshot contract can be proven without a database.
type capturedQueryRowTx struct {
	db.Tx // embedded nil interface: the Content fallback builder only calls QueryRow
	sql   string
	row   pgx.Row
}

func (t *capturedQueryRowTx) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	t.sql = sql
	return t.row
}

// contentFallbackRow fakes the single row the Content fallback builder reads:
// caption, author username, author avatar url — in SELECT order.
type contentFallbackRow struct {
	caption        *string
	authorUsername string
	authorAvatar   *string
}

func (r *contentFallbackRow) Scan(dest ...any) error {
	if len(dest) != 3 {
		return fmt.Errorf("content fallback row scan expects 3 destinations; got %d", len(dest))
	}
	captionDest, ok := dest[0].(**string)
	if !ok {
		return fmt.Errorf("content fallback scan[0] is %T; want **string", dest[0])
	}
	usernameDest, ok := dest[1].(*string)
	if !ok {
		return fmt.Errorf("content fallback scan[1] is %T; want *string", dest[1])
	}
	avatarDest, ok := dest[2].(**string)
	if !ok {
		return fmt.Errorf("content fallback scan[2] is %T; want **string", dest[2])
	}

	*captionDest = r.caption
	*usernameDest = r.authorUsername
	*avatarDest = r.authorAvatar
	return nil
}

func buildPostFallbackSnapshot(
	t *testing.T,
	caption *string,
	authorUsername string,
	authorAvatar *string,
) (map[string]json.RawMessage, string) {
	t.Helper()

	tx := &capturedQueryRowTx{
		row: &contentFallbackRow{
			caption:        caption,
			authorUsername: authorUsername,
			authorAvatar:   authorAvatar,
		},
	}

	raw, err := (&defaultPostFallbackBuilder{}).BuildPostFallback(
		context.Background(),
		tx,
		uuid.New(),
	)
	require.NoError(t, err)

	var snapshot map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &snapshot))
	return snapshot, tx.sql
}

func TestBuildPostFallbackSnapshot_CarriesDisplayIdentityOnly(t *testing.T) {
	caption := "konten media bersama"
	avatar := "https://cdn.example.test/author.png"

	snapshot, sql := buildPostFallbackSnapshot(t, &caption, "author_user", &avatar)

	require.Len(t, snapshot, 3, "the Content fallback snapshot contract is exactly: %v", snapshot)
	require.Contains(t, snapshot, "caption_excerpt")
	require.Contains(t, snapshot, "author_username")
	require.Contains(t, snapshot, "author_avatar_url")

	// NEGATIVE: no media field may be transported, under any name.
	for key := range snapshot {
		require.NotContains(t, key, "media",
			"the Content fallback snapshot must not transport media references")
	}

	// NEGATIVE: the builder must not read `post_media` at all — the only
	// authority allowed to project a persisted content media reference is the
	// canonical Content read path (mediaresolve).
	require.NotContains(t, sql, "post_media",
		"the Content fallback builder must not read the content media table")
}

func TestBuildPostFallbackSnapshot_TruncatesCaptionExcerpt(t *testing.T) {
	longCaption := strings.Repeat("a", 205)

	snapshot, _ := buildPostFallbackSnapshot(t, &longCaption, "author_user", nil)

	var excerpt string
	require.NoError(t, json.Unmarshal(snapshot["caption_excerpt"], &excerpt))
	require.Equal(t, strings.Repeat("a", 200)+"...", excerpt)
	require.JSONEq(t, `null`, string(snapshot["author_avatar_url"]),
		"an absent author avatar stays an explicit null, never a media reference")
}

// RESIDUE GUARD: the obsolete raw `first_media_url` producer and its content
// media subquery were purged from this builder. Neither may return — a raw
// persisted reference in the snapshot would be an unresolved media read.
func TestPostFallbackBuilder_NoObsoleteMediaResidue(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	require.True(t, ok)

	sourcePath := filepath.Join(filepath.Dir(thisFile), "chat_occurrence_fallback_builder.go")
	source, err := os.ReadFile(sourcePath)
	require.NoError(t, err)

	body := string(source)

	// Prose comments may name the removed authority (doctrine notes live next to
	// the code); the assertion targets the executable producer surfaces.
	obsoleteSurfaces := map[string]string{
		"first_media_url":      "the obsolete first_media_url snapshot field must not be reintroduced",
		"FirstMediaURL":        "the obsolete first_media_url snapshot field must not be reintroduced",
		"SELECT cm.media_url":  "the Content fallback builder must not select a persisted content media reference",
		"FROM post_media":      "the Content fallback builder must not read the content media table",
		"contentFallbackMedia": "no Content fallback media surface may be reintroduced",
	}
	for surface, reason := range obsoleteSurfaces {
		require.NotContains(t, body, surface, reason)
	}
}

// COMMERCE FALLBACK IMAGE CONTRACT
//
// products.media_urls is persisted as a JSON array of ProductMedia OBJECTS
// ({url, thumbnail_url, width, height, duration_ms, status}) in production.
// Selecting `media_urls->>0` returns the object's JSON text, never a URL, so a
// fallback snapshot built that way carries a non-loadable image. These tests pin
// the canonical decode (ProductMedia model, which also tolerates legacy bare
// strings) and the canonical commerce card image resolver.

func setFallbackMediaResolveConfig(t *testing.T) {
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

// productFallbackRow fakes the single row the FPS/Auction fallback builders
// read: title, persisted media jsonb, store name, store image — SELECT order.
type productFallbackRow struct {
	title      string
	mediaRaw   json.RawMessage
	storeName  string
	storeImage *string
}

func (r *productFallbackRow) Scan(dest ...any) error {
	if len(dest) != 4 {
		return fmt.Errorf("product fallback row scan expects 4 destinations; got %d", len(dest))
	}
	titleDest, ok := dest[0].(*string)
	if !ok {
		return fmt.Errorf("product fallback scan[0] is %T; want *string", dest[0])
	}
	mediaDest, ok := dest[1].(*json.RawMessage)
	if !ok {
		return fmt.Errorf("product fallback scan[1] is %T; want *json.RawMessage", dest[1])
	}
	storeDest, ok := dest[2].(*string)
	if !ok {
		return fmt.Errorf("product fallback scan[2] is %T; want *string", dest[2])
	}
	imageDest, ok := dest[3].(**string)
	if !ok {
		return fmt.Errorf("product fallback scan[3] is %T; want **string", dest[3])
	}

	*titleDest = r.title
	*mediaDest = r.mediaRaw
	*storeDest = r.storeName
	*imageDest = r.storeImage
	return nil
}

func buildFPSFallbackSnapshot(t *testing.T, mediaRaw json.RawMessage) (map[string]json.RawMessage, string) {
	t.Helper()

	tx := &capturedQueryRowTx{
		row: &productFallbackRow{
			title:     "Kohaku Premium 25cm",
			mediaRaw:  mediaRaw,
			storeName: "Farm Koi",
		},
	}
	raw, err := (&defaultFPSFallbackBuilder{}).BuildFPSFallback(
		context.Background(),
		tx,
		uuid.New(),
	)
	require.NoError(t, err)

	var snapshot map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &snapshot))
	return snapshot, tx.sql
}

func snapshotImageURL(t *testing.T, snapshot map[string]json.RawMessage) *string {
	t.Helper()
	raw, ok := snapshot["image_url"]
	require.True(t, ok, "the commerce fallback snapshot must carry image_url")
	if string(raw) == "null" {
		return nil
	}
	var value string
	require.NoError(t, json.Unmarshal(raw, &value))
	return &value
}

func TestBuildFPSFallback_CanonicalObjectMediaYieldsCardImage(t *testing.T) {
	setFallbackMediaResolveConfig(t)

	snapshot, sql := buildFPSFallbackSnapshot(t, json.RawMessage(
		`[{"url":"images/commerce/demo/p01a.jpg","thumbnail_url":"images/commerce/demo/p01a.jpg","status":"ready"}]`,
	))

	image := snapshotImageURL(t, snapshot)
	require.NotNil(t, image)
	// No verified derivative: the original image is the display, never a
	// synthesized medium key.
	require.Equal(t, "https://cdn.example.test/images/commerce/demo/p01a.jpg", *image)

	// The canonical persisted column is read whole; `->>0` would return the
	// object's JSON text instead of a URL.
	require.NotContains(t, sql, "->>")
	require.Contains(t, sql, "p.media_urls")
}

func TestBuildFPSFallback_LegacyBareStringMediaIsTolerated(t *testing.T) {
	setFallbackMediaResolveConfig(t)

	snapshot, _ := buildFPSFallbackSnapshot(t, json.RawMessage(`["images/legacy.jpg"]`))

	image := snapshotImageURL(t, snapshot)
	require.NotNil(t, image)
	require.Equal(t, "https://cdn.example.test/images/legacy.jpg", *image)
}

func TestBuildFPSFallback_VideoOnlyMediaUsesPosterNotMP4(t *testing.T) {
	setFallbackMediaResolveConfig(t)

	snapshot, _ := buildFPSFallbackSnapshot(t, json.RawMessage(
		`[{"url":"videos/commerce/demo/clip.mp4","status":"ready"}]`,
	))

	image := snapshotImageURL(t, snapshot)
	require.NotNil(t, image)
	require.Equal(t, "https://cdn.example.test/videos/commerce/demo/clip_poster.jpg", *image)
	require.NotContains(t, *image, ".mp4")
}

func TestBuildFPSFallback_NoMediaYieldsNullImage(t *testing.T) {
	setFallbackMediaResolveConfig(t)

	snapshot, _ := buildFPSFallbackSnapshot(t, json.RawMessage(`[]`))

	require.Nil(t, snapshotImageURL(t, snapshot))
}

func TestBuildAuctionFallback_CanonicalObjectMediaYieldsCardImage(t *testing.T) {
	setFallbackMediaResolveConfig(t)

	tx := &capturedQueryRowTx{
		row: &productFallbackRow{
			title:     "Kohaku Jumbo 45cm",
			mediaRaw:  json.RawMessage(`[{"url":"images/commerce/demo/a01a.jpg","status":"ready"}]`),
			storeName: "Farm Koi",
		},
	}
	raw, err := (&defaultAuctionFallbackBuilder{}).BuildAuctionFallback(
		context.Background(),
		tx,
		uuid.New(),
	)
	require.NoError(t, err)

	var snapshot map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &snapshot))

	image := snapshotImageURL(t, snapshot)
	require.NotNil(t, image)
	require.Equal(t, "https://cdn.example.test/images/commerce/demo/a01a.jpg", *image)
	require.NotContains(t, tx.sql, "->>")
}
