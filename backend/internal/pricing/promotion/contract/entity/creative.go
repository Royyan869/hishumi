package entity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
)

// CTAType is the Owner-approved External creative call-to-action enum.
//
// The four selectable values are the only values accepted from a client.
// LEGACY_UNSPECIFIED is written only by the legacy backfill migration and is
// never a public CTA.
type CTAType string

const (
	CTALearnMore         CTAType = "LEARN_MORE"
	CTAVisitWebsite      CTAType = "VISIT_WEBSITE"
	CTAShopNow           CTAType = "SHOP_NOW"
	CTARegister          CTAType = "REGISTER"
	CTALegacyUnspecified CTAType = "LEGACY_UNSPECIFIED"
)

// IsSelectable reports whether a client may submit this CTA.
func (c CTAType) IsSelectable() bool {
	switch c {
	case CTALearnMore, CTAVisitWebsite, CTAShopNow, CTARegister:
		return true
	default:
		return false
	}
}

// IsValid reports whether c is a canonical stored value (selectable OR the
// migration-only legacy marker).
func (c CTAType) IsValid() bool {
	return c.IsSelectable() || c == CTALegacyUnspecified
}

// CreativeStatus is the post-approval governance state of a creative.
type CreativeStatus string

const (
	CreativeStatusActive  CreativeStatus = "active"
	CreativeStatusInvalid CreativeStatus = "invalid"
)

// IsValid reports whether s is a canonical creative status.
func (s CreativeStatus) IsValid() bool {
	return s == CreativeStatusActive || s == CreativeStatusInvalid
}

// Creative is the campaign-owned External creative. Exactly one exists per
// External contract.
type Creative struct {
	ID                       uuid.UUID
	ContractID               uuid.UUID
	ObjectName               string
	Headline                 string
	Description              *string
	CTAType                  CTAType
	DestinationURL           string
	NormalizedDestinationURL string
	ContentHash              string
	Status                   CreativeStatus
	InvalidReason            *string
	InvalidatedAt            *time.Time
	InvalidatedBy            *uuid.UUID
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

// CreativeMediaAsset is one immutable object identity keyed by storage_key.
// Assets may be associated with multiple creatives only through legacy
// backfill; a new campaign may not attach an existing asset.
type CreativeMediaAsset struct {
	ID           uuid.UUID
	OwnerUserID  uuid.UUID
	MediaType    promoentity.ExternalProductMediaType
	StorageKey   string
	URL          string
	ThumbnailURL *string
	Metadata     json.RawMessage
	Origin       string
	CreatedAt    time.Time
}

// CreativeMedia is one ordered association between a creative and an asset.
type CreativeMedia struct {
	ID         uuid.UUID
	CreativeID uuid.UUID
	AssetID    uuid.UUID
	SortOrder  int
	CreatedAt  time.Time
}

// ExternalCreativeInput is the validated creative configuration submitted with
// an External campaign. Media contains ordered server-validated assets only.
type ExternalCreativeInput struct {
	ObjectName     string
	Headline       string
	Description    *string
	CTAType        string
	DestinationURL string
	Media          []ExternalCreativeMediaInput
}

// ExternalCreativeMediaInput is one ordered, server-validated media object.
type ExternalCreativeMediaInput struct {
	MediaType  promoentity.ExternalProductMediaType
	StorageKey string
	URL        string
	Metadata   json.RawMessage
}

// NewExternalCreative validates creative content and media cardinality.
// Media is expected to be already server-validated; client URLs are never
// trusted.
func NewExternalCreative(contractID uuid.UUID, input ExternalCreativeInput, now time.Time) (*Creative, error) {
	if contractID == uuid.Nil {
		return nil, fmt.Errorf("contract_id is required")
	}
	objectName, err := promoentity.ValidateTitle(input.ObjectName)
	if err != nil {
		return nil, err
	}
	headline, err := promoentity.ValidateTitle(input.Headline)
	if err != nil {
		return nil, err
	}
	description, err := promoentity.ValidateDescription(input.Description)
	if err != nil {
		return nil, err
	}
	cta := CTAType(strings.TrimSpace(strings.ToUpper(input.CTAType)))
	if !cta.IsSelectable() {
		return nil, fmt.Errorf("cta_type must be one of LEARN_MORE, VISIT_WEBSITE, SHOP_NOW, REGISTER")
	}
	normalizedURL, err := promoentity.NormalizeExternalURL(input.DestinationURL)
	if err != nil {
		return nil, err
	}
	if len(input.Media) == 0 {
		return nil, fmt.Errorf("at least one creative media is required")
	}
	for i := range input.Media {
		if input.Media[i].MediaType == "" {
			return nil, fmt.Errorf("creative media_type is required")
		}
		if err := promoentity.ValidateMediaType(input.Media[i].MediaType); err != nil {
			return nil, err
		}
		if strings.TrimSpace(input.Media[i].StorageKey) == "" {
			return nil, fmt.Errorf("creative storage_key is required")
		}
		if strings.TrimSpace(input.Media[i].URL) == "" {
			return nil, fmt.Errorf("creative media URL is required")
		}
	}
	return &Creative{
		ID:                       uuid.New(),
		ContractID:               contractID,
		ObjectName:               objectName,
		Headline:                 headline,
		Description:              description,
		CTAType:                  cta,
		DestinationURL:           strings.TrimSpace(input.DestinationURL),
		NormalizedDestinationURL: normalizedURL,
		Status:                   CreativeStatusActive,
		CreatedAt:                now,
		UpdatedAt:                now,
	}, nil
}

// ComputeCreativeContentHash binds the immutable content + ordered media
// storage keys. It is the restore proof for post-approval governance.
func ComputeCreativeContentHash(c *Creative, storageKeysInOrder []string) string {
	if c == nil {
		return ""
	}
	description := ""
	if c.Description != nil {
		description = *c.Description
	}
	raw := strings.Join([]string{
		c.ObjectName,
		c.Headline,
		description,
		string(c.CTAType),
		c.NormalizedDestinationURL,
		strings.Join(storageKeysInOrder, "\x1f"),
	}, "\x1e")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// NewCreativeMediaAsset builds one immutable asset row.
func NewCreativeMediaAsset(
	ownerID uuid.UUID,
	mediaType promoentity.ExternalProductMediaType,
	storageKey, url string,
	thumbnailURL *string,
	metadata json.RawMessage,
	origin string,
	now time.Time,
) (*CreativeMediaAsset, error) {
	if ownerID == uuid.Nil {
		return nil, fmt.Errorf("owner_user_id is required")
	}
	if err := promoentity.ValidateMediaType(mediaType); err != nil {
		return nil, err
	}
	if strings.TrimSpace(storageKey) == "" || strings.TrimSpace(url) == "" {
		return nil, fmt.Errorf("storage_key and url are required")
	}
	if origin != "upload" && origin != "legacy_backfill" {
		return nil, fmt.Errorf("invalid asset origin %q", origin)
	}
	return &CreativeMediaAsset{
		ID:           uuid.New(),
		OwnerUserID:  ownerID,
		MediaType:    mediaType,
		StorageKey:   storageKey,
		URL:          url,
		ThumbnailURL: thumbnailURL,
		Metadata:     metadata,
		Origin:       origin,
		CreatedAt:    now,
	}, nil
}
