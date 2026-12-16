package http

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

type promotionQueryPool interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const searchMaxPromotedPerPage = 1
const searchMinOrganicForInjection = 3
const searchInjectAtIndex = 2

// CanonicalSearchHandoff is the canonical contract delivery source for search.
// Mirrors feed injector's CanonicalPromotionHandoff â€” single authority: promotion_contracts.
type CanonicalSearchHandoff interface {
	SelectForDelivery(ctx context.Context, limit int) ([]contractApp.DeliveryCandidate, error)
}

// SearchPromotionInjector builds a promoted items sidecar for search responses.
// Canonical authority: promotion_contracts â†’ queue â†’ Delivery Ticket â†’
// Qualified Impression â†’ CPM charge (the single canonical delivery/billing
// path â€” same TicketIssuer authority as the feed bridge).
//
// VIEWER BINDING: a Delivery Ticket requires a bound viewer identity
// (structural self-delivery detection + qualification), so anonymous search
// viewers receive NO promoted delivery.
type SearchPromotionInjector struct {
	canonicalHandoff CanonicalSearchHandoff
	issuer           deliveryApp.TicketIssuer
	db               promotionQueryPool
	log              *zap.Logger
}

func NewSearchPromotionInjector(
	canonicalHandoff CanonicalSearchHandoff,
	issuer deliveryApp.TicketIssuer,
	database promotionQueryPool,
	log *zap.Logger,
) *SearchPromotionInjector {
	if log == nil {
		log = zap.NewNop()
	}
	return &SearchPromotionInjector{
		canonicalHandoff: canonicalHandoff,
		issuer:           issuer,
		db:               database,
		log:              log,
	}
}

type searchHydratedPromotion struct {
	Candidate *contractApp.DeliveryCandidate
	SellerID  uuid.UUID
	Response  map[string]interface{}
}

// excludeViewerIneligibleCandidates drops canonical candidates whose seller is
// blocked or muted by the viewer. The relationship verdict comes from the
// shared blockcheck authority; this bridge applies the verdict and owns no
// block/mute rule of its own.
func (inj *SearchPromotionInjector) excludeViewerIneligibleCandidates(
	ctx context.Context,
	viewerID uuid.UUID,
	candidates []contractApp.DeliveryCandidate,
) ([]contractApp.DeliveryCandidate, error) {
	if viewerID == uuid.Nil || len(candidates) == 0 {
		return candidates, nil
	}
	if inj.db == nil {
		return nil, fmt.Errorf("promotion relationship authority is not wired")
	}
	sellerIDs := make([]uuid.UUID, 0, len(candidates))
	for _, cand := range candidates {
		sellerIDs = append(sellerIDs, cand.SellerID)
	}
	ineligible, err := blockcheck.IneligibleSet(ctx, inj.db, viewerID, sellerIDs)
	if err != nil {
		return nil, err
	}
	if len(ineligible) == 0 {
		return candidates, nil
	}
	filtered := make([]contractApp.DeliveryCandidate, 0, len(candidates))
	for _, cand := range candidates {
		if ineligible[cand.SellerID] {
			continue
		}
		filtered = append(filtered, cand)
	}
	return filtered, nil
}

func (inj *SearchPromotionInjector) GetPromotedSidecar(
	ctx context.Context,
	organicIDs []uuid.UUID,
	organicSellerIDs []uuid.UUID,
) []map[string]interface{} {
	return inj.GetPromotedSidecarWithGeography(ctx, organicIDs, organicSellerIDs, uuid.Nil, "", false)
}

func (inj *SearchPromotionInjector) GetPromotedSidecarWithGeography(
	ctx context.Context,
	organicIDs []uuid.UUID,
	organicSellerIDs []uuid.UUID,
	viewerID uuid.UUID,
	viewerCityID string,
	viewerHasPrimary bool,
) []map[string]interface{} {
	// V1 SCOPE: Search promotion delivery and monetization are deferred.
	// Search MUST NOT issue a Delivery Ticket or produce a QVI until it has
	// the same reliable viewability measurement and billing rules as Feed.
	// No promoted sidecar is served, so no inclusion can be mistaken for a
	// billable impression.
	return nil
}

// ---------- Hydration over canonical candidates ----------

func (inj *SearchPromotionInjector) hydrateSearchPromotedCandidates(
	ctx context.Context,
	candidates []contractApp.DeliveryCandidate,
) ([]searchHydratedPromotion, error) {
	var forSaleIDs, auctionIDs, externalProductIDs []uuid.UUID
	var sellerIDs []uuid.UUID
	for i := range candidates {
		c := &candidates[i]
		tt := promoentity.TargetType(c.TargetType)
		if !tt.IsPublicPromotable() {
			continue
		}
		switch tt {
		case promoentity.TargetTypeForSale:
			forSaleIDs = append(forSaleIDs, c.TargetID)
			sellerIDs = append(sellerIDs, c.SellerID)
		case promoentity.TargetTypeAuction:
			auctionIDs = append(auctionIDs, c.TargetID)
			sellerIDs = append(sellerIDs, c.SellerID)
		case promoentity.TargetTypeExternalCreative:
			externalProductIDs = append(externalProductIDs, c.TargetID)
			sellerIDs = append(sellerIDs, c.SellerID)
		}
	}
	forSaleCards := make(map[uuid.UUID]*searchForSaleCard)
	if len(forSaleIDs) > 0 {
		cards, err := inj.fetchSearchForSaleCards(ctx, forSaleIDs)
		if err != nil {
			return nil, err
		}
		forSaleCards = cards
	}
	auctionCards := make(map[uuid.UUID]*searchAuctionCard)
	if len(auctionIDs) > 0 {
		cards, err := inj.fetchSearchAuctionCards(ctx, auctionIDs)
		if err != nil {
			return nil, err
		}
		auctionCards = cards
	}
	externalProductCards := make(map[uuid.UUID]*searchExternalProductCard)
	if len(externalProductIDs) > 0 {
		cards, err := inj.fetchSearchExternalProductCards(ctx, externalProductIDs)
		if err != nil {
			return nil, err
		}
		externalProductCards = cards
	}
	sellerInfos := make(map[uuid.UUID]*searchSellerInfo)
	if len(sellerIDs) > 0 {
		infos, err := inj.fetchSearchSellerInfos(ctx, sellerIDs)
		if err != nil {
			return nil, err
		}
		sellerInfos = infos
	}
	var result []searchHydratedPromotion
	for i := range candidates {
		c := &candidates[i]
		tt := promoentity.TargetType(c.TargetType)
		seller := sellerInfos[c.SellerID]
		// SELLER ELIGIBILITY (fail-closed): a promoted card whose seller
		// has no live, active account row is NEVER delivered. The batch
		// fetch only returns active, non-deleted sellers, so a missing
		// entry means suspended/banned/deleted/missing â€” the Owner rule is
		// that none of those may surface in public search, organic or
		// promoted.
		if seller == nil {
			continue
		}
		sellerUsername, sellerFarmName, sellerLifecycle := seller.Username, seller.FarmName, string(seller.Lifecycle)
		switch tt {
		case promoentity.TargetTypeForSale:
			card, ok := forSaleCards[c.TargetID]
			if !ok {
				continue
			}
			result = append(result, searchHydratedPromotion{
				Candidate: c,
				SellerID:  c.SellerID,
				Response: searchBuildForSaleResponseCanonical(
					c, card, sellerUsername, sellerFarmName, sellerLifecycle,
				),
			})
		case promoentity.TargetTypeAuction:
			card, ok := auctionCards[c.TargetID]
			if !ok {
				continue
			}
			result = append(result, searchHydratedPromotion{
				Candidate: c,
				SellerID:  c.SellerID,
				Response: searchBuildAuctionResponseCanonical(
					c, card, sellerUsername, sellerFarmName, sellerLifecycle,
				),
			})
		case promoentity.TargetTypeExternalCreative:
			card, ok := externalProductCards[c.TargetID]
			if !ok {
				continue
			}
			result = append(result, searchHydratedPromotion{
				Candidate: c,
				SellerID:  c.SellerID,
				Response: searchBuildExternalResponseCanonical(
					c, card, sellerUsername, sellerFarmName, sellerLifecycle,
				),
			})
		}
	}
	return result, nil
}

// ---------- Card data structs ----------

type searchForSaleCard struct {
	ID           uuid.UUID
	Title        string
	PricePerUnit int64
	ImageURL     string
}

type searchAuctionCard struct {
	ID          uuid.UUID
	Title       string
	StartPrice  int64
	CurrentBid  *int64
	BuyNowPrice *int64
	EndAt       time.Time
	BidCount    int
	Status      string
	ImageURL    string
}

type searchExternalProductCard struct {
	ID           uuid.UUID
	OwnerUserID  uuid.UUID
	Title        string
	Description  *string
	ExternalURL  string
	CTAType      string
	MediaURL     *string
	MediaType    *string
	ThumbnailURL *string
}

type searchSellerInfo struct {
	UserID    uuid.UUID
	Username  string
	FarmName  string
	Lifecycle viewercontext.PublicLifecycleState
}

// ---------- Batch fetch helpers ----------

func (inj *SearchPromotionInjector) fetchSearchForSaleCards(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]*searchForSaleCard, error) {
	query := `
		SELECT fps.id, p.title, fps.price_per_unit, p.media_urls
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.id = ANY($1)
		  AND ` + commerceshared.ForSalePublicDiscoveryPredicateSQL("fps", "u") + `
	`
	rows, err := inj.db.Query(ctx, query, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uuid.UUID]*searchForSaleCard)
	for rows.Next() {
		var card searchForSaleCard
		var mediaURLsRaw json.RawMessage
		if err := rows.Scan(&card.ID, &card.Title, &card.PricePerUnit, &mediaURLsRaw); err != nil {
			continue
		}
		card.ImageURL = searchExtractFirstMediaURL(mediaURLsRaw)
		result[card.ID] = &card
	}
	return result, nil
}

func (inj *SearchPromotionInjector) fetchSearchAuctionCards(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]*searchAuctionCard, error) {
	query := `
		SELECT a.id, p.title, a.start_price, a.current_bid, a.buy_now_price,
		       a.end_at, a.status,
		       p.media_urls,
		       (SELECT COUNT(*) FROM auction_bids ab WHERE ab.auction_id = a.id)
		FROM auctions a
		LEFT JOIN products p ON p.id = a.product_id
		WHERE a.id = ANY($1)
		  AND a.status IN ('scheduled', 'active')
	`
	rows, err := inj.db.Query(ctx, query, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uuid.UUID]*searchAuctionCard)
	for rows.Next() {
		var card searchAuctionCard
		var mediaURLsRaw json.RawMessage
		if err := rows.Scan(
			&card.ID, &card.Title, &card.StartPrice, &card.CurrentBid,
			&card.BuyNowPrice, &card.EndAt, &card.Status,
			&mediaURLsRaw, &card.BidCount,
		); err != nil {
			continue
		}
		card.ImageURL = searchExtractFirstMediaURL(mediaURLsRaw)
		result[card.ID] = &card
	}
	return result, nil
}

func (inj *SearchPromotionInjector) fetchSearchExternalProductCards(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID]*searchExternalProductCard, error) {
	if inj == nil || inj.db == nil {
		return map[uuid.UUID]*searchExternalProductCard{}, nil
	}
	query := `
		SELECT cc.id, c.seller_id, cc.object_name, cc.description,
		       cc.normalized_destination_url, cc.cta_type,
		       a.url, a.media_type, a.thumbnail_url
		FROM promotion_contract_creatives cc
		JOIN promotion_contracts c ON c.id = cc.contract_id
		LEFT JOIN LATERAL (
			SELECT a2.url, a2.media_type, a2.thumbnail_url
			FROM promotion_contract_creative_media m
			JOIN promotion_creative_media_assets a2 ON a2.id = m.asset_id
			WHERE m.creative_id = cc.id
			  AND a2.media_type IN ('image', 'video')
			ORDER BY m.sort_order ASC, m.created_at ASC
			LIMIT 1
		) a ON true
		WHERE cc.id = ANY($1)
		  AND cc.status = 'active'
	`
	rows, err := inj.db.Query(ctx, query, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uuid.UUID]*searchExternalProductCard)
	for rows.Next() {
		var card searchExternalProductCard
		var mediaURL, mediaType, thumbnailURL *string
		if err := rows.Scan(
			&card.ID, &card.OwnerUserID, &card.Title, &card.Description,
			&card.ExternalURL, &card.CTAType, &mediaURL, &mediaType, &thumbnailURL,
		); err != nil {
			continue
		}
		card.MediaURL = mediaURL
		card.MediaType = mediaType
		card.ThumbnailURL = thumbnailURL
		if card.MediaURL == nil || *card.MediaURL == "" {
			continue
		}
		result[card.ID] = &card
	}
	return result, nil
}

func (inj *SearchPromotionInjector) fetchSearchSellerInfos(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]*searchSellerInfo, error) {
	// SELLER ELIGIBILITY (owner decision, Nov 2026): only live, active
	// sellers are hydratable for promoted delivery. Suspended, banned and
	// deleted sellers produce NO info row, and the hydration loop drops
	// their candidates fail-closed.
	query := `
		SELECT u.id,
		       COALESCE(up.username, '') AS seller_username,
		       COALESCE(sp.store_name, '') AS seller_farm_name,
		       u.account_status,
		       (u.deleted_at IS NOT NULL)
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN seller_profiles sp ON sp.user_id = u.id
		WHERE u.id = ANY($1)
		  AND u.account_status = 'active'
		  AND u.deleted_at IS NULL
	`
	rows, err := inj.db.Query(ctx, query, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uuid.UUID]*searchSellerInfo)
	for rows.Next() {
		var info searchSellerInfo
		var accountStatus string
		var isDeleted bool
		if err := rows.Scan(
			&info.UserID,
			&info.Username,
			&info.FarmName,
			&accountStatus,
			&isDeleted,
		); err != nil {
			continue
		}
		info.Lifecycle = viewercontext.CoarsenLifecycle(accountStatus, isDeleted)
		result[info.UserID] = &info
	}
	return result, nil
}

func searchExtractFirstMediaURL(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var urls []string
	if err := json.Unmarshal(raw, &urls); err != nil {
		var items []struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(raw, &items); err != nil {
			return ""
		}
		if len(items) > 0 {
			return items[0].URL
		}
		return ""
	}
	if len(urls) > 0 {
		return urls[0]
	}
	return ""
}

// ---------- Response builders (canonical) ----------

func searchBuildForSaleResponseCanonical(
	c *contractApp.DeliveryCandidate,
	card *searchForSaleCard,
	sellerUsername, sellerFarmName, sellerLifecycle string,
) map[string]interface{} {
	cid := c.ContractID
	return map[string]interface{}{
		"type":             "promoted_for_sale",
		"contract_id":      cid.String(),
		"target_type":      "for_sale",
		"for_sale_id":      card.ID.String(),
		"title":            card.Title,
		"price_per_unit":   card.PricePerUnit,
		"image_url":        card.ImageURL,
		"seller_username":  sellerUsername,
		"seller_farm_name": sellerFarmName,
		"seller_lifecycle": sellerLifecycle,
	}
}

func searchBuildAuctionResponseCanonical(
	c *contractApp.DeliveryCandidate,
	card *searchAuctionCard,
	sellerUsername, sellerFarmName, sellerLifecycle string,
) map[string]interface{} {
	cid := c.ContractID
	resp := map[string]interface{}{
		"type":             "promoted_auction",
		"contract_id":      cid.String(),
		"target_type":      "auction",
		"auction_id":       card.ID.String(),
		"title":            card.Title,
		"start_price":      card.StartPrice,
		"image_url":        card.ImageURL,
		"end_at":           card.EndAt.Format(time.RFC3339),
		"bid_count":        card.BidCount,
		"status":           card.Status,
		"seller_username":  sellerUsername,
		"seller_farm_name": sellerFarmName,
		"seller_lifecycle": sellerLifecycle,
	}
	if card.CurrentBid != nil {
		resp["current_bid"] = *card.CurrentBid
	}
	if card.BuyNowPrice != nil {
		resp["buy_now_price"] = *card.BuyNowPrice
	}
	return resp
}

func searchBuildExternalResponseCanonical(
	c *contractApp.DeliveryCandidate,
	card *searchExternalProductCard,
	sellerUsername, sellerFarmName, sellerLifecycle string,
) map[string]interface{} {
	cid := c.ContractID
	mediaURL := ""
	if card != nil && card.MediaURL != nil {
		mediaURL = *card.MediaURL
	}
	resp := map[string]interface{}{
		"type":        "promoted_external",
		"contract_id": cid.String(),
		"target_type": "external_creative",
		"target_id":   c.TargetID.String(),
		"promoted":    true,
	}
	if card != nil {
		resp["title"] = card.Title
		resp["description"] = card.Description
		resp["external_url"] = card.ExternalURL
		resp["image_url"] = mediaURL
		resp["external_media_url"] = mediaURL
		if card.CTAType != "" && card.CTAType != "LEGACY_UNSPECIFIED" {
			resp["cta_type"] = card.CTAType
		}
		if card.MediaType != nil {
			resp["media_type"] = *card.MediaType
		}
		if card.ThumbnailURL != nil {
			resp["thumbnail_url"] = *card.ThumbnailURL
		}
	}
	resp["seller_username"] = sellerUsername
	resp["seller_farm_name"] = sellerFarmName
	resp["seller_lifecycle"] = sellerLifecycle
	return resp
}

// ---------- Slot policy ----------

func searchApplySlotPolicy(
	items []searchHydratedPromotion,
	organicIDs map[uuid.UUID]bool,
	organicSellerIDs map[uuid.UUID]bool,
) []searchHydratedPromotion {
	seenTargets := make(map[string]bool)
	seenSellers := make(map[uuid.UUID]bool)
	var result []searchHydratedPromotion
	for _, item := range items {
		if item.Candidate != nil && organicIDs[item.Candidate.TargetID] {
			continue
		}
		if organicSellerIDs[item.SellerID] {
			continue
		}
		targetKey := ""
		if item.Candidate != nil {
			targetKey = item.Candidate.TargetType + ":" + item.Candidate.TargetID.String()
		}
		if seenTargets[targetKey] {
			continue
		}
		if seenSellers[item.SellerID] {
			continue
		}
		seenTargets[targetKey] = true
		seenSellers[item.SellerID] = true
		result = append(result, item)
		if len(result) >= searchMaxPromotedPerPage {
			break
		}
	}
	return result
}
