package application

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	ordermedia "github.com/hishumi/backend/internal/commerce/order/media"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	chatEntity "github.com/hishumi/backend/internal/interaction/chat/entity"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/pkg/db"
)

// OccurrenceFallbackBuilders produces server-built immutable fallback snapshots
// for each resource type. Client never submits preview data.
type OccurrenceFallbackBuilders struct {
	profileBuilder ProfileFallbackBuilder
	contentBuilder PostFallbackBuilder
	fpsBuilder     FPSFallbackBuilder
	auctionBuilder AuctionFallbackBuilder
	orderBuilder   OrderFallbackBuilder
}

// ProfileFallbackBuilder builds Profile fallbacks.
type ProfileFallbackBuilder interface {
	BuildProfileFallback(ctx context.Context, tx db.Tx, userID uuid.UUID) (json.RawMessage, error)
}

// ContentFallbackBuilder builds Content fallbacks.
type PostFallbackBuilder interface {
	BuildPostFallback(ctx context.Context, tx db.Tx, postID uuid.UUID) (json.RawMessage, error)
}

// FPSFallbackBuilder builds ForSale fallbacks.
type FPSFallbackBuilder interface {
	BuildFPSFallback(ctx context.Context, tx db.Tx, fpsID uuid.UUID) (json.RawMessage, error)
}

// AuctionFallbackBuilder builds Auction fallbacks.
type AuctionFallbackBuilder interface {
	BuildAuctionFallback(ctx context.Context, tx db.Tx, auctionID uuid.UUID) (json.RawMessage, error)
}

// OrderFallbackBuilder builds Order context fallbacks.
type OrderFallbackBuilder interface {
	BuildOrderFallback(ctx context.Context, tx db.Tx, orderID uuid.UUID) (json.RawMessage, error)
}

// NewOccurrenceFallbackBuilders creates the builder set.
func NewOccurrenceFallbackBuilders(
	profileBuilder ProfileFallbackBuilder,
	contentBuilder PostFallbackBuilder,
	fpsBuilder FPSFallbackBuilder,
	auctionBuilder AuctionFallbackBuilder,
	orderBuilder OrderFallbackBuilder,
) *OccurrenceFallbackBuilders {
	return &OccurrenceFallbackBuilders{
		profileBuilder: profileBuilder,
		contentBuilder: contentBuilder,
		fpsBuilder:     fpsBuilder,
		auctionBuilder: auctionBuilder,
		orderBuilder:   orderBuilder,
	}
}

// NewDefaultOccurrenceFallbackBuilders returns the canonical builder set backed
// by the SQL-based builders. These builders produce COMMUNICATION-SURFACE
// display snapshots only (identity/title/image/store label) — never Commerce
// business truth (price, stock, availability, order/payment state).
func NewDefaultOccurrenceFallbackBuilders() *OccurrenceFallbackBuilders {
	return NewOccurrenceFallbackBuilders(
		&defaultProfileFallbackBuilder{},
		&defaultPostFallbackBuilder{},
		&defaultFPSFallbackBuilder{},
		&defaultAuctionFallbackBuilder{},
		&defaultOrderFallbackBuilder{},
	)
}

// BuildFallback dispatches to the correct builder based on resource type.
func (b *OccurrenceFallbackBuilders) BuildFallback(
	ctx context.Context,
	tx db.Tx,
	resourceType chatEntity.ResourceOccurrenceResourceType,
	resourceID uuid.UUID,
) (json.RawMessage, error) {
	switch resourceType {
	case chatEntity.ResourceOccurrenceResourceTypeProfile:
		if b.profileBuilder == nil {
			return nil, fmt.Errorf("profile fallback builder not configured")
		}
		return b.profileBuilder.BuildProfileFallback(ctx, tx, resourceID)
	case chatEntity.ResourceOccurrenceResourceTypePost:
		if b.contentBuilder == nil {
			return nil, fmt.Errorf("content fallback builder not configured")
		}
		return b.contentBuilder.BuildPostFallback(ctx, tx, resourceID)
	case chatEntity.ResourceOccurrenceResourceTypeForSale:
		if b.fpsBuilder == nil {
			return nil, fmt.Errorf("fps fallback builder not configured")
		}
		return b.fpsBuilder.BuildFPSFallback(ctx, tx, resourceID)
	case chatEntity.ResourceOccurrenceResourceTypeAuction:
		if b.auctionBuilder == nil {
			return nil, fmt.Errorf("auction fallback builder not configured")
		}
		return b.auctionBuilder.BuildAuctionFallback(ctx, tx, resourceID)
	case chatEntity.ResourceOccurrenceResourceTypeOrder:
		if b.orderBuilder == nil {
			return nil, fmt.Errorf("order fallback builder not configured")
		}
		return b.orderBuilder.BuildOrderFallback(ctx, tx, resourceID)
	default:
		return nil, fmt.Errorf("unknown resource type: %s", resourceType)
	}
}

// ============================================================================
// Default SQL-based fallback builders
// ============================================================================

// defaultProfileFallbackBuilder builds Profile fallbacks from users +
// user_profiles + seller_profiles. Seller IDENTITY (is_seller) is derived from
// seller_subscriptions (activated at least once) — the canonical authority —
// never from seller_profiles existence. Store DATA (store_name) is emitted only
// for an activated seller, so saving store data before payment cannot leak as a
// Seller identity.
type defaultProfileFallbackBuilder struct{}

func (b *defaultProfileFallbackBuilder) BuildProfileFallback(ctx context.Context, tx db.Tx, userID uuid.UUID) (json.RawMessage, error) {
	type profileFallback struct {
		Username  string  `json:"username"`
		AvatarURL *string `json:"avatar_url"`
		StoreName *string `json:"store_name"`
		IsSeller  bool    `json:"is_seller"`
	}
	var fb profileFallback
	var avatarURL *string
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(up.username, ''), up.avatar_url,
		       CASE WHEN ss.user_id IS NOT NULL THEN sp.store_name ELSE NULL END,
		       (ss.user_id IS NOT NULL) AS is_seller
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN seller_profiles sp ON sp.user_id = u.id
		LEFT JOIN (
			SELECT user_id FROM seller_subscriptions GROUP BY user_id
		) ss ON ss.user_id = u.id
		WHERE u.id = $1
	`, userID).Scan(&fb.Username, &avatarURL, &fb.StoreName, &fb.IsSeller)
	if err != nil {
		return nil, fmt.Errorf("build profile fallback: %w", err)
	}
	if avatarURL != nil && *avatarURL != "" {
		fb.AvatarURL = mediaresolve.ResolveOptional(avatarURL)
	}
	return json.Marshal(fb)
}

// defaultContentFallbackBuilder builds Content fallbacks.
//
// BOUNDARY: the Content fallback snapshot carries DISPLAY identity only
// (caption excerpt + author identity). Content media is NEVER transported here:
// a persisted `post_media.media_url` is a storage reference that must be
// projected through the canonical mediaresolve authority by the Content read
// surfaces (see chat_content_projection_resolver.go), so a raw reference must
// not leak into an unrelated display snapshot.
type defaultPostFallbackBuilder struct{}

func (b *defaultPostFallbackBuilder) BuildPostFallback(ctx context.Context, tx db.Tx, postID uuid.UUID) (json.RawMessage, error) {
	type contentFallback struct {
		CaptionExcerpt  *string `json:"caption_excerpt"`
		AuthorUsername  string  `json:"author_username"`
		AuthorAvatarURL *string `json:"author_avatar_url"`
	}
	var fb contentFallback
	var caption *string
	var authorUsername string
	var authorAvatar *string
	err := tx.QueryRow(ctx, `
		SELECT c.caption,
		       COALESCE(up.username, '') AS author_username,
		       up.avatar_url AS author_avatar_url
		FROM posts c
		LEFT JOIN user_profiles up ON up.user_id = c.author_id
		WHERE c.id = $1
	`, postID).Scan(&caption, &authorUsername, &authorAvatar)
	if err != nil {
		return nil, fmt.Errorf("build content fallback: %w", err)
	}
	if caption != nil && *caption != "" {
		excerpt := truncateCaption(*caption, 200)
		fb.CaptionExcerpt = &excerpt
	}
	fb.AuthorUsername = authorUsername
	if authorAvatar != nil && *authorAvatar != "" {
		fb.AuthorAvatarURL = mediaresolve.ResolveOptional(authorAvatar)
	}
	return json.Marshal(fb)
}

func truncateCaption(caption string, maxLen int) string {
	runes := []rune(caption)
	if len(runes) <= maxLen {
		return caption
	}
	return string(runes[:maxLen]) + "..."
}

// productFallbackImageURL projects a persisted products.media_urls blob onto the
// canonical commerce card image for a fallback snapshot: the Lambda `medium`
// variant of the first image, else the derived video poster frame, else nil.
// The canonical persisted shape is an array of ProductMedia objects; the
// ProductMedia unmarshaller on the model also tolerates legacy bare-string
// elements. A raw persisted reference never leaks into the snapshot (mirroring
// the Content fallback boundary) — this uses the SAME canonical resolver as
// every other commerce card.
func productFallbackImageURL(raw json.RawMessage) *string {
	var media []productentity.ProductMedia
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &media); err != nil {
			return nil
		}
	}
	if image := commerceshared.ResolveReadableCardThumbnailURL(media); image != "" {
		return &image
	}
	return nil
}

// defaultFPSFallbackBuilder builds ForSale fallbacks.
type defaultFPSFallbackBuilder struct{}

func (b *defaultFPSFallbackBuilder) BuildFPSFallback(ctx context.Context, tx db.Tx, fpsID uuid.UUID) (json.RawMessage, error) {
	type fpsFallback struct {
		Title            string  `json:"title"`
		ImageURL         *string `json:"image_url"`
		SellerStoreName  string  `json:"seller_store_name"`
		SellerStoreImage *string `json:"seller_store_image"`
	}
	var fb fpsFallback
	var mediaRaw json.RawMessage
	err := tx.QueryRow(ctx, `
		SELECT p.title,
		       p.media_urls,
		       COALESCE(sp.store_name, '') AS seller_store_name,
		       NULL AS seller_store_image
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		LEFT JOIN seller_profiles sp ON sp.user_id = fps.seller_id
		WHERE fps.id = $1
	`, fpsID).Scan(&fb.Title, &mediaRaw, &fb.SellerStoreName, &fb.SellerStoreImage)
	if err != nil {
		return nil, fmt.Errorf("build fps fallback: %w", err)
	}
	fb.ImageURL = productFallbackImageURL(mediaRaw)
	return json.Marshal(fb)
}

// defaultOrderFallbackBuilder builds Order context fallbacks.
//
// BOUNDARY: the fallback carries DISPLAY identity only (the human-readable
// order number and the order's frozen product thumbnail snapshot). Commerce
// business state (payment/refund/settlement) is never persisted here — the
// live projection reads it from the order authority.
type defaultOrderFallbackBuilder struct{}

func (b *defaultOrderFallbackBuilder) BuildOrderFallback(ctx context.Context, tx db.Tx, orderID uuid.UUID) (json.RawMessage, error) {
	type orderFallback struct {
		OrderNumber string  `json:"order_number"`
		ImageURL    *string `json:"image_url"`
	}
	var fb orderFallback
	var mediaRaw []byte
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(order_number, ''), media_snapshot
		FROM orders
		WHERE id = $1
	`, orderID).Scan(&fb.OrderNumber, &mediaRaw)
	if err != nil {
		return nil, fmt.Errorf("build order fallback: %w", err)
	}
	fb.ImageURL = ordermedia.Thumbnail(ordermedia.Decode(mediaRaw))
	return json.Marshal(fb)
}

// defaultAuctionFallbackBuilder builds Auction fallbacks.
type defaultAuctionFallbackBuilder struct{}

func (b *defaultAuctionFallbackBuilder) BuildAuctionFallback(ctx context.Context, tx db.Tx, auctionID uuid.UUID) (json.RawMessage, error) {
	type auctionFallback struct {
		Title            string  `json:"title"`
		ImageURL         *string `json:"image_url"`
		SellerStoreName  string  `json:"seller_store_name"`
		SellerStoreImage *string `json:"seller_store_image"`
	}
	var fb auctionFallback
	var mediaRaw json.RawMessage
	err := tx.QueryRow(ctx, `
		SELECT p.title,
		       p.media_urls,
		       COALESCE(sp.store_name, '') AS seller_store_name,
		       NULL AS seller_store_image
		FROM auctions a
		JOIN products p ON p.id = a.product_id
		LEFT JOIN seller_profiles sp ON sp.user_id = a.seller_id
		WHERE a.id = $1
	`, auctionID).Scan(&fb.Title, &mediaRaw, &fb.SellerStoreName, &fb.SellerStoreImage)
	if err != nil {
		return nil, fmt.Errorf("build auction fallback: %w", err)
	}
	fb.ImageURL = productFallbackImageURL(mediaRaw)
	return json.Marshal(fb)
}
