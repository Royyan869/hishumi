package application

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// buildPublicUserCard builds a public-safe user card from raw truth.
func buildPublicUserCard(id uuid.UUID, username string, avatarURL *string, accountStatus string, deleted bool, isKYCVerified bool) publiccard.UserCard {
	lifecycle := string(viewercontext.CoarsenLifecycle(accountStatus, deleted))
	card := publiccard.UserCard{ID: id, Username: username, AvatarURL: avatarURL}
	if lifecycle != "" {
		card.Lifecycle = &lifecycle
	}
	card.IsKYCVerified = isKYCVerified
	return card
}

func resolveMediaRefs(urls []string) []mediaref.MediaRef {
	refs := make([]mediaref.MediaRef, 0, len(urls))
	for _, raw := range urls {
		if trimmed := resolveMediaReference(raw); trimmed != "" {
			refs = append(refs, mediaref.MediaRef{URL: trimmed})
		}
	}
	return refs
}

// decodeProductMedia decodes the persisted products.media_urls jsonb into
// ordered ProductMedia slots. The canonical persisted shape is an array of
// objects ({url, thumbnail_url, width, height, duration_ms, status, blurhash});
// ProductMedia.UnmarshalJSON also tolerates legacy bare-string elements. The
// per-item thumbnail/kind metadata is REQUIRED to pick a card image, so it must
// never be flattened to a bare URL list — a malformed blob yields nil.
func decodeProductMedia(raw json.RawMessage) []productentity.ProductMedia {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var out []productentity.ProductMedia
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// resolveCardThumbnail projects a product media list onto the canonical card
// thumbnail: the Lambda `medium` variant of the first image, else the derived
// poster frame of the first video, else nil. This is the SAME rule the detail
// surfaces use (commerceshared.ResolveReadableCardThumbnailURL) — a card never
// receives a raw video URL, and an image list never renders the full original.
func resolveCardThumbnail(media []productentity.ProductMedia) *string {
	if thumbnail := commerceshared.ResolveReadableCardThumbnailURL(media); thumbnail != "" {
		return &thumbnail
	}
	return nil
}

func resolveMediaReference(value string) string {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		if resolved, err := mediaresolve.ResolveMediaReadURL(trimmed); err == nil {
			return resolved
		} else if errors.Is(err, mediaresolve.ErrSensitiveMediaReference) {
			return ""
		}
		return trimmed
	}
	return ""
}
