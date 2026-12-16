// Package media owns the Order domain's immutable product-media snapshot.
//
// BUSINESS TRUTH: an order represents the product media as it existed when the
// transaction was created. Product.MediaURLs remains the live content
// authority; the order stores a frozen copy of that value object and never
// reads the product again. References are normalized to stable storage
// references (keys / external absolute URLs) at snapshot time, so a resolved
// or presigned read URL is never persisted as media identity. Every read path
// resolves the snapshot through internal/platform/mediaresolve.
package media

import (
	"encoding/json"
	"strings"
	"time"

	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// SnapshotProductMedia freezes the product media authority into an immutable
// order snapshot. Each reference is normalized to its stable storage form;
// unresolvable references are kept trimmed and unchanged (fail-open, mirroring
// the canonical media resolver).
func SnapshotProductMedia(product *productentity.Product) []productentity.ProductMedia {
	if product == nil {
		return []productentity.ProductMedia{}
	}

	snapshot := make([]productentity.ProductMedia, 0, len(product.MediaURLs))
	for _, item := range product.MediaURLs {
		reference := normalizeReference(item.URL)
		if reference == "" {
			continue
		}
		item.URL = reference

		if item.ThumbnailURL != nil {
			thumbnail := normalizeReference(*item.ThumbnailURL)
			if thumbnail == "" {
				item.ThumbnailURL = nil
			} else {
				item.ThumbnailURL = &thumbnail
			}
		}

		snapshot = append(snapshot, item)
	}
	return snapshot
}

func normalizeReference(reference string) string {
	trimmed := strings.TrimSpace(reference)
	if trimmed == "" {
		return ""
	}
	normalized, err := mediaresolve.NormalizeStorageReference(trimmed)
	if err != nil {
		return trimmed
	}
	return normalized
}

// Decode parses the persisted jsonb snapshot. An absent, empty, null, or
// malformed payload yields an empty (never nil) snapshot so callers always
// render the canonical placeholder instead of failing the order read.
func Decode(raw []byte) []productentity.ProductMedia {
	if len(raw) == 0 {
		return []productentity.ProductMedia{}
	}

	var snapshot []productentity.ProductMedia
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return []productentity.ProductMedia{}
	}
	if snapshot == nil {
		return []productentity.ProductMedia{}
	}
	return snapshot
}

// Encode serializes a snapshot for the jsonb column. Empty snapshots encode as
// an empty JSON array so the wire/DB shape stays stable.
func Encode(snapshot []productentity.ProductMedia) []byte {
	if len(snapshot) == 0 {
		return []byte("[]")
	}
	raw, err := json.Marshal(snapshot)
	if err != nil || len(raw) == 0 {
		return []byte("[]")
	}
	return raw
}

// Thumbnail resolves the frozen snapshot's display thumbnail through the one
// canonical commerce card rule: the original read URL of the first image
// (never a synthesized derivative), else the poster frame of the first READY
// video, else nil. See commerceshared.DisplayThumbnailURL.
func Thumbnail(snapshot []productentity.ProductMedia) *string {
	thumbnail := commerceshared.ResolveReadableCardThumbnailURL(snapshot)
	if thumbnail == "" {
		return nil
	}
	return &thumbnail
}

// WireItems renders the canonical typed media block from the snapshot. This is
// the exact shape every commerce detail surface emits (MediaWireItems), with
// every URL resolved at response time.
func WireItems(snapshot []productentity.ProductMedia, createdAt time.Time) []map[string]interface{} {
	return commerceshared.MediaWireItems(snapshot, createdAt)
}
