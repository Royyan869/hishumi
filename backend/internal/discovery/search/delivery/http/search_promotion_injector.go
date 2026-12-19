package http

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	commercequery "github.com/hishumi/backend/internal/commerce/query"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	contractApp "github.com/hishumi/backend/internal/pricing/promotion/contract/application"
	deliveryApp "github.com/hishumi/backend/internal/pricing/promotion/delivery/application"
	promoentity "github.com/hishumi/backend/internal/pricing/promotion/entity"
	promotionquery "github.com/hishumi/backend/internal/pricing/promotion/query"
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
// SearchCommerceHydrationReader is the Commerce owner query contract surface
// consumed by the search bridge.
type SearchCommerceHydrationReader interface {
	GetPublicForSaleCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]commercequery.ForSaleCard, error)
	GetAuctionCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]commercequery.AuctionCard, error)
	GetSellerStoreNames(ctx context.Context, sellerIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

// SearchIdentityHydrationReader is the Identity owner query contract surface
// consumed by the search bridge.
type SearchIdentityHydrationReader interface {
	GetUsersFacts(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]identityquery.UserFacts, error)
}

// SearchPromotionCreativeReader is the Pricing/Promotion owner query contract
// surface consumed by the search bridge.
type SearchPromotionCreativeReader interface {
	GetExternalAdCards(ctx context.Context, creativeIDs []uuid.UUID) (map[uuid.UUID]promotionquery.ExternalAdCard, error)
}

type SearchPromotionInjector struct {
	canonicalHandoff   CanonicalSearchHandoff
	issuer             deliveryApp.TicketIssuer
	db                 promotionQueryPool
	commerceListings   SearchCommerceHydrationReader
	identityUsers      SearchIdentityHydrationReader
	promotionCreatives SearchPromotionCreativeReader
	log                *zap.Logger
}

func NewSearchPromotionInjector(
	canonicalHandoff CanonicalSearchHandoff,
	issuer deliveryApp.TicketIssuer,
	database promotionQueryPool,
	commerceListings SearchCommerceHydrationReader,
	identityUsers SearchIdentityHydrationReader,
	promotionCreatives SearchPromotionCreativeReader,
	log *zap.Logger,
) *SearchPromotionInjector {
	if log == nil {
		log = zap.NewNop()
	}
	return &SearchPromotionInjector{
		canonicalHandoff:   canonicalHandoff,
		issuer:             issuer,
		db:                 database,
		commerceListings:   commerceListings,
		identityUsers:      identityUsers,
		promotionCreatives: promotionCreatives,
		log:                log,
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
	if inj.commerceListings == nil || inj.identityUsers == nil || inj.promotionCreatives == nil {
		return nil, fmt.Errorf("search promotion hydration query contracts are not wired")
	}
	var forSaleIDs, auctionIDs, externalAdIDs []uuid.UUID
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
		case promoentity.TargetTypeExternalAd:
			externalAdIDs = append(externalAdIDs, c.TargetID)
			sellerIDs = append(sellerIDs, c.SellerID)
		}
	}
	forSaleCards := make(map[uuid.UUID]*commercequery.ForSaleCard)
	if len(forSaleIDs) > 0 {
		cards, err := inj.commerceListings.GetPublicForSaleCards(ctx, forSaleIDs)
		if err != nil {
			return nil, err
		}
		for id, card := range cards {
			c := card
			forSaleCards[id] = &c
		}
	}
	auctionCards := make(map[uuid.UUID]*commercequery.AuctionCard)
	if len(auctionIDs) > 0 {
		cards, err := inj.commerceListings.GetAuctionCards(ctx, auctionIDs)
		if err != nil {
			return nil, err
		}
		for id, card := range cards {
			c := card
			auctionCards[id] = &c
		}
	}
	externalAdCards := make(map[uuid.UUID]*promotionquery.ExternalAdCard)
	if len(externalAdIDs) > 0 {
		cards, err := inj.promotionCreatives.GetExternalAdCards(ctx, externalAdIDs)
		if err != nil {
			return nil, err
		}
		for id, card := range cards {
			if card.MediaURL == nil || *card.MediaURL == "" {
				continue
			}
			c := card
			externalAdCards[id] = &c
		}
	}
	sellerInfos := make(map[uuid.UUID]*searchSellerInfo)
	if len(sellerIDs) > 0 {
		idFacts, err := inj.identityUsers.GetUsersFacts(ctx, sellerIDs)
		if err != nil {
			return nil, err
		}
		storeNames, err := inj.commerceListings.GetSellerStoreNames(ctx, sellerIDs)
		if err != nil {
			return nil, err
		}
		for id, facts := range idFacts {
			// FAIL-CLOSED: only live, active sellers are hydratable for
			// promoted search delivery.
			if facts.AccountStatus != "active" || facts.IsDeleted {
				continue
			}
			username := ""
			if facts.Username != nil {
				username = *facts.Username
			}
			sellerInfos[id] = &searchSellerInfo{
				UserID:    id,
				Username:  username,
				FarmName:  storeNames[id],
				Lifecycle: viewercontext.CoarsenLifecycle(facts.AccountStatus, facts.IsDeleted),
			}
		}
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
		case promoentity.TargetTypeExternalAd:
			card, ok := externalAdCards[c.TargetID]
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

type searchSellerInfo struct {
	UserID    uuid.UUID
	Username  string
	FarmName  string
	Lifecycle viewercontext.PublicLifecycleState
}

// ---------- Response builders (canonical) ----------

func searchBuildForSaleResponseCanonical(
	c *contractApp.DeliveryCandidate,
	card *commercequery.ForSaleCard,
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
	card *commercequery.AuctionCard,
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
	card *promotionquery.ExternalAdCard,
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
		"target_type": "external_ad",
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
