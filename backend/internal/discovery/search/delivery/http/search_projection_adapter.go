package http

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	auctionentity "github.com/hishumi/backend/internal/commerce/auction/entity"
	forsaleentity "github.com/hishumi/backend/internal/commerce/forsale/entity"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
)

// searchProjectionAdapter centralizes the current search wire assembly.
// The legacy wrapper functions in search_handler.go delegate to this adapter
// so the handler surface stays stable while the projection code becomes easier
// to audit.
//
// The ONLY intentional wire change here is Content media read resolution:
// /search/posts rows carry persisted `post_media.media_url` references,
// and every media surface on the row is now projected through the shared
// mediaresolve authority (see resolveSearchPostMediaReadURLs). Commerce
// (for-sale / auction) rows keep their existing assembly untouched.
type searchProjectionAdapter struct{}

func newSearchProjectionAdapter() searchProjectionAdapter {
	return searchProjectionAdapter{}
}

func (searchProjectionAdapter) forSalePreviewsToResponse(
	forSales []*entity.ForSalePreview,
) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(forSales))
	for _, l := range forSales {
		projection, ok := buildSearchCommerceSellerProjection(
			l.SellerID,
			l.SellerUsername,
			l.SellerAvatarURL,
			l.SellerFarmName,
			l.SellerAccountStatus,
			l.SellerIsDeleted,
			l.SellerSubscriptionStatus,
			l.SellerIsKYCVerified,
		)
		if !ok {
			continue
		}

		mediaURLs := commerceshared.ResolveReadableMediaReferences(productentity.URLs(l.MediaURLs))
		media := buildMediaRefs(mediaURLs)

		var thumbnail *string
		if t := commerceshared.ResolveReadableCardThumbnailURL(l.MediaURLs); t != "" {
			thumbnail = &t
		}

		seller := projection.Seller
		result = append(result, map[string]interface{}{
			"id":                l.ID.String(),
			"title":             l.Title,
			"description":       l.Description,
			"variety":           l.Variety,
			"price":             l.Price,
			"media_urls":        mediaURLs,
			"seller_id":         l.SellerID.String(),
			"created_at":        l.CreatedAt.Format(time.RFC3339),
			"seller_username":   projection.Author.Username,
			"seller_farm_name":  projection.FarmName,
			"seller_avatar_url": projection.Author.AvatarURL,
			"seller_lifecycle":  seller.Lifecycle,
			"author":            projection.Author,
			"media":             media,
			// Canonical commerce card data — the SAME for_sales/products
			// truth Marketplace reads, so Search renders ForSaleCard faithfully
			// (no synthesized stock/inventory/status/updated_at).
			"quantity":            l.QuantityAvailable,
			"inventory_model":     l.InventoryModel,
			"negotiation_enabled": l.NegotiationEnabled,
			"status":              forsaleentity.ForSaleStatus(l.Status).PublicLifecycle(),
			"updated_at":          l.UpdatedAt.Format(time.RFC3339),
			"size_cm":             l.SizeCm,
			"age_months":          l.AgeMonths,
			"gender":              l.Gender,
			"breeder":             l.Breeder,
			"bloodline":           l.Bloodline,
			"certificates":        l.Certificates,
			"preparation_time":    l.PreparationTime,
			"canonical_media":     commerceshared.MediaWireItems(l.MediaURLs, l.CreatedAt),
			"for_sale": publiccard.NewForSaleCard(
				l.ID,
				l.Title,
				thumbnail,
				l.Price,
				nil,
				// Search only admits active for_sales (SQL eligibility), so
				// the canonical public lifecycle is always "active".
				forsaleentity.ForSaleStatusActive.PublicLifecycle(),
				&seller,
			),
		})
	}
	return result
}

func (searchProjectionAdapter) contentPreviewsToResponseWithProjections(
	posts []*entity.PostPreview,
	lifecycleOverrides map[uuid.UUID]string,
	authorLifecycleByID map[uuid.UUID]string,
	projections map[uuid.UUID]*commerceshared.ResourceProjection,
) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(posts))
	for _, c := range posts {
		// MEDIA READ RESOLUTION: SearchPost loads the persisted
		// post_media.media_url values. They are projected through the shared
		// mediaresolve authority — the same authority the converged Content /
		// feed read surfaces use — and that ONE resolved list feeds all three
		// media surfaces on the row (flat `media_urls`, canonical `media` refs,
		// `card.media`), so they can never disagree.
		//
		// Search-specific semantics preserved verbatim: the DISTINCT +
		// ORDER BY media_url ordering produced by SearchPost is untouched,
		// and an unresolvable/empty reference is emitted as-is rather than
		// dropped or erased (fail-open, matching the converged surfaces).
		mediaURLs := resolveSearchPostMediaReadURLs(c.MediaURLs)
		media := buildMediaRefs(mediaURLs)

		// Row thumbnail: the PERSISTED display derivative (medium for images,
		// poster for videos) with the original image as the always-valid
		// fallback. No read-path synthesis.
		var postThumbnail *string
		if t := resolveSearchPostThumbnail(mediaURLs, c.MediaTypes, c.MediaThumbnails, c.MediaStatuses); t != "" {
			postThumbnail = &t
		}

		var authorLifecycle string
		if authorLifecycleByID != nil {
			authorLifecycle = authorLifecycleByID[c.AuthorID]
		}
		authorCard := publiccard.NewWithLifecycle(
			c.AuthorID,
			c.AuthorUsername,
			c.AuthorAvatarURL,
			authorLifecycle,
		)
		authorCard.IsKYCVerified = c.AuthorIsKYCVerified

		var contentCaptionPtr *string
		if c.Caption != "" {
			cap := c.Caption
			contentCaptionPtr = &cap
		}

		lifecycle := ""
		if lifecycleOverrides != nil {
			if v, ok := lifecycleOverrides[c.ID]; ok {
				lifecycle = v
			}
		}

		contentCard := publiccard.NewPostCard(
			c.ID,
			c.Type,
			contentCaptionPtr,
			mediaURLs,
			lifecycle,
			c.CreatedAt,
			&authorCard,
		)

		item := map[string]interface{}{
			"id":            c.ID.String(),
			"author_id":     c.AuthorID.String(),
			"type":          c.Type,
			"caption":       c.Caption,
			"media_urls":    mediaURLs,
			"thumbnail_url": postThumbnail,
			"created_at":    c.CreatedAt.Format(time.RFC3339),
			"author":        authorCard,
			"media":         media,
			"card":          contentCard,
		}

		if projections != nil {
			if projection := projections[c.ID]; projection != nil {
				item["resource_projection"] = projection
			}
		}

		result = append(result, item)
	}
	return result
}

func (searchProjectionAdapter) userPreviewsToResponse(users []*entity.UserPreview) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(users))
	for _, u := range users {
		var avatarURL *string
		if resolved := mediaresolve.ResolveOptional(u.AvatarURL); resolved != nil {
			// Persisted references (storage key or fresh/expired read URL)
			// are emitted display-ready, never raw.
			avatarURL = resolved
		}
		result = append(result, map[string]interface{}{
			"id":                          u.ID.String(),
			"username":                    u.Username,
			"avatar_url":                  avatarURL,
			"is_followed_by_current_user": u.IsFollowedByCurrentUser,
			"is_kyc_verified":             u.IsKYCVerified,
		})
	}
	return result
}

func (searchProjectionAdapter) auctionPreviewsToResponse(
	auctions []*entity.AuctionPreview,
	sellerUserLifecycleByID map[uuid.UUID]string,
) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(auctions))
	thumbnailKind := "thumbnail"
	for _, a := range auctions {
		projection, ok := buildSearchCommerceSellerProjection(
			a.SellerID,
			a.SellerUsername,
			a.SellerAvatarURL,
			a.SellerFarmName,
			a.SellerAccountStatus,
			a.SellerIsDeleted,
			a.SellerSubscriptionStatus,
			a.SellerIsKYCVerified,
		)
		if !ok {
			continue
		}

		var resolvedThumbnail *string
		if t := commerceshared.ResolveReadableCardThumbnailURL(a.MediaURLs); t != "" {
			resolvedThumbnail = &t
		}
		media := make([]mediaref.MediaRef, 0, 1)
		if resolvedThumbnail != nil && *resolvedThumbnail != "" {
			localKind := thumbnailKind
			media = append(media, mediaref.MediaRef{
				URL:  *resolvedThumbnail,
				Kind: &localKind,
			})
		}

		auctionLifecycle := auctionentity.Status(a.Status).PublicLifecycle()
		seller := projection.Seller

		result = append(result, map[string]interface{}{
			"id":                a.ID.String(),
			"seller_id":         a.SellerID.String(),
			"product_id":        a.ProductID.String(),
			"title":             a.Title,
			"description":       a.Description,
			"start_price":       a.StartPrice,
			"current_bid":       a.CurrentBid,
			"buy_now_price":     a.BuyNowPrice,
			"start_at":          a.StartAt.Format(time.RFC3339),
			"end_at":            a.EndAt.Format(time.RFC3339),
			"status":            auctionentity.Status(a.Status).PublicPhase(),
			"thumbnail_url":     resolvedThumbnail,
			"bid_count":         a.BidCount,
			"created_at":        a.CreatedAt.Format(time.RFC3339),
			"seller_username":   projection.Author.Username,
			"seller_farm_name":  projection.FarmName,
			"seller_avatar_url": projection.Author.AvatarURL,
			"seller_lifecycle":  seller.Lifecycle,
			"author":            projection.Author,
			"media":             media,
			// Canonical commerce card data — the SAME auctions/products truth
			// Marketplace reads, so Search renders AuctionCard faithfully (no
			// synthesized bid_increment/koi/timestamps).
			"bid_increment":    a.BidIncrement,
			"updated_at":       a.UpdatedAt.Format(time.RFC3339),
			"variety":          a.Variety,
			"size_cm":          a.SizeCm,
			"age_months":       a.AgeMonths,
			"gender":           a.Gender,
			"breeder":          a.Breeder,
			"bloodline":        a.Bloodline,
			"certificates":     a.Certificates,
			"preparation_time": a.PreparationTime,
			"canonical_media":  commerceshared.MediaWireItems(a.MediaURLs, a.CreatedAt),
			"auction": publiccard.NewAuctionCard(
				a.ID,
				a.Title,
				resolvedThumbnail,
				a.CurrentBid,
				a.BuyNowPrice,
				a.EndAt.Format(time.RFC3339),
				auctionLifecycle,
				&seller,
			),
		})
	}
	return result
}

func buildMediaRefs(urls []string) []mediaref.MediaRef {
	media := make([]mediaref.MediaRef, 0, len(urls))
	for _, u := range urls {
		media = append(media, mediaref.MediaRef{URL: u})
	}
	return media
}

// resolveSearchPostThumbnail picks the row's SAFE image-renderable thumbnail
// from the already-resolved media URLs and their authoritative types
// (aligned 1:1 by the query's shared ordering):
//
//   - the Lambda `medium` image variant of the FIRST image, else
//   - the derived poster frame of the FIRST video, else
//   - "" (the row carries no thumbnail and the renderer uses its placeholder).
//
// A raw video reference is NEVER returned, so an mp4 can never reach the
// mobile image decoder. This reuses the same commerceshared variant/poster
// authorities the Post detail and Comment surfaces use — no new URL builder.
// resolveSearchPostThumbnail picks the row's display thumbnail with the SAME
// one rule every surface uses: the PERSISTED derivative when present, the
// original for images, and the verified poster for videos. It never predicts a
// variant key on read.
func resolveSearchPostThumbnail(urls, types, thumbnails, statuses []string) string {
	persisted := func(i int) *string {
		if i >= len(thumbnails) {
			return nil
		}
		trimmed := strings.TrimSpace(thumbnails[i])
		if trimmed == "" {
			return nil
		}
		return &trimmed
	}
	statusAt := func(i int) string {
		if i >= len(statuses) {
			return ""
		}
		return statuses[i]
	}

	for i, u := range urls {
		if strings.TrimSpace(u) == "" || searchMediaTypeAt(types, i) == "video" {
			continue
		}
		if thumb := commerceshared.DisplayThumbnailURL(u, "image", statusAt(i), persisted(i)); thumb != "" {
			return thumb
		}
	}
	for i, u := range urls {
		if strings.TrimSpace(u) == "" || searchMediaTypeAt(types, i) != "video" {
			continue
		}
		if poster := commerceshared.DisplayThumbnailURL(u, "video", statusAt(i), persisted(i)); poster != "" {
			return poster
		}
	}
	return ""
}

// searchMediaTypeAt returns the authoritative type at index i, or "" when the
// type list is shorter than the URL list (treated as a non-video slot).
func searchMediaTypeAt(types []string, i int) string {
	if i < len(types) {
		return strings.TrimSpace(types[i])
	}
	return ""
}

// resolveSearchPostMediaReadURLs projects persisted Content media
// references (post_media.media_url, as loaded by SearchPost) onto the
// canonical readable URL using the shared mediaresolve authority.
//
// This is the Search Content read surface's adoption of the already-locked
// Content media authority — no new resolver, URL builder, or media-type
// detector is introduced here.
//
// Fail-open (identical posture to the converged Content / feed surfaces): an
// empty reference stays empty and an unresolvable reference is emitted trimmed
// and unchanged, so a persisted reference is never erased and the emitted array
// keeps the exact length/order SearchPost produced.
func resolveSearchPostMediaReadURLs(urls []string) []string {
	if len(urls) == 0 {
		return urls
	}
	resolved := make([]string, 0, len(urls))
	for _, raw := range urls {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			resolved = append(resolved, "")
			continue
		}
		value := trimmed
		if readURL, err := mediaresolve.ResolveMediaReadURL(trimmed); err == nil {
			value = readURL
		} else if errors.Is(err, mediaresolve.ErrSensitiveMediaReference) {
			value = ""
		}
		resolved = append(resolved, value)
	}
	return resolved
}
