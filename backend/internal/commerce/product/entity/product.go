package entity

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// SellingSurface represents the exclusive selling surface attached to a Product.
// A Product may belong to exactly one surface: for_sale OR auction, never both.
type SellingSurface string

const (
	SellingSurfaceNone    SellingSurface = ""         // Unattached: Product has no selling surface
	SellingSurfaceForSale SellingSurface = "for_sale" // Attached to a ForSale
	SellingSurfaceAuction SellingSurface = "auction"  // Attached to an Auction
)

// ProductMedia is one ordered product media slot. Stored as a JSON object
// {url, blurhash?, thumbnail_url?, width?, height?, duration_ms?} inside
// products.media_urls. Bare-string elements are legacy/test residue and
// read tolerantly (see UnmarshalJSON). Duration is milliseconds; dimension
// and duration are client-provisional until the video worker canonicalizes
// them — the wire emits whatever is persisted, never derived guesses,
// except the poster/thumbnail fallback in shared.MediaWireItem.
type ProductMedia struct {
	URL          string  `json:"url"`
	Blurhash     *string `json:"blurhash,omitempty"`
	ThumbnailURL *string `json:"thumbnail_url,omitempty"`
	Width        *int    `json:"width,omitempty"`
	Height       *int    `json:"height,omitempty"`
	DurationMs   *int    `json:"duration_ms,omitempty"`
	// Processing state: processing|ready|failed (see
	// internal/pkg/mediaref/media_status.go). Absent = ready
	// (mediaref.NormalizeStatus); omitempty keeps legacy rows clean.
	Status string `json:"status,omitempty"`
}

// UnmarshalJSON accepts the canonical object shape and legacy bare strings.
func (m *ProductMedia) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*m = ProductMedia{}
		return nil
	}
	if strings.HasPrefix(trimmed, "{") {
		type alias ProductMedia
		var a alias
		if err := json.Unmarshal(data, &a); err != nil {
			return err
		}
		*m = ProductMedia(a)
		return nil
	}
	var url string
	if err := json.Unmarshal(data, &url); err != nil {
		return fmt.Errorf("product media must be a URL string or object: %w", err)
	}
	*m = ProductMedia{URL: url}
	return nil
}

// URLs flattens ordered media URLs — the position authority stays the slice.
func URLs(media []ProductMedia) []string {
	out := make([]string, 0, len(media))
	for _, m := range media {
		if strings.TrimSpace(m.URL) == "" {
			continue
		}
		out = append(out, m.URL)
	}
	return out
}

// Product is the internal physical item authority.
// selling_surface tracks exclusive surface ownership (for_sale | auction | null).
//
// VARIETY (Owner canonical model — single concept, no Species):
//   - Variety identity is EXACTLY ONE of VarietyID (master varieties row)
//     or VarietyCustom (seller-entered name not yet in master). Never both.
//   - Display name is derived at read time from master display_name or
//     custom text — it is NEVER stored as a second authority column.
type Product struct {
	ID              uuid.UUID
	SellerID        uuid.UUID
	Title           string
	Description     string
	MediaURLs       []ProductMedia
	VarietyID       *uuid.UUID
	VarietyCustom   *string
	SizeCm          *int
	AgeMonths       *int
	Gender          *string
	Breeder         *string
	Bloodline       *string
	Certificates    []string
	PreparationTime string
	SellingSurface  SellingSurface // Exclusive surface ownership: NULL | 'for_sale' | 'auction'
	CreatedAt       time.Time
	UpdatedAt       time.Time

	// VarietyDisplayName is the READ projection of the canonical variety
	// display resolved from varieties.display_name via VarietyID, or from
	// VarietyCustom when the Product uses a custom variety. It is never a
	// persisted second authority: repository reads hydrate it with
	// COALESCE(v.display_name, p.variety_custom, '') so every response path
	// resolves identity with the same rule.
	VarietyDisplayName string
}

// VarietyDisplay returns the canonical variety display value.
//
// Authority order: master display (hydrated from varieties.display_name),
// then custom text when the Product has no master source. Empty stays empty —
// no label is synthesized when neither source is available.
func (p *Product) VarietyDisplay() string {
	if p == nil {
		return ""
	}
	if p.VarietyDisplayName != "" {
		return p.VarietyDisplayName
	}
	if p.VarietyID == nil && p.VarietyCustom != nil {
		return *p.VarietyCustom
	}
	return ""
}

// VarietyMaster is one active row from the varieties catalog (GET /varieties).
type VarietyMaster struct {
	ID          uuid.UUID `json:"id"`
	Slug        string    `json:"slug"`
	DisplayName string    `json:"display_name"`
}
