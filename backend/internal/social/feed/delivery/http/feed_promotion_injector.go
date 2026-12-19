package http

import (
	"context"
	"errors"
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

// maxPromotedPerPage is the maximum number of promoted items injected per feed page.
const maxPromotedPerPage = 2

// minOrganicForInjection is the minimum organic items required before injection triggers.
const minOrganicForInjection = 3

// firstSlotIndex is the 0-based position after which the first promoted item is inserted.
const firstSlotIndex = 2

// secondSlotIndex is the 0-based position for the second promoted item.
const secondSlotIndex = 5

// CanonicalPromotionHandoff is the canonical delivery source accepted at the
// feed bridge. It is the production consumer boundary of the canonical
// contract selection pipeline (promotion_contracts + queue authority).
type CanonicalPromotionHandoff interface {
	SelectForDelivery(ctx context.Context, limit int) ([]contractApp.DeliveryCandidate, error)
}

// CanonicalDeliveryMeasurement is the canonical delivery measurement source
// accepted at the feed bridge (canonical_promotion_delivery_events,
// contract_id authority).
type CanonicalDeliveryMeasurement interface {
	RecordIncluded(ctx context.Context, inclusions []deliveryApp.DeliveryInclusion) (map[uuid.UUID]uuid.UUID, error)
}

// FeedPromotionInjector handles fetching, hydrating, and interleaving promoted
// items into the organic feed response. All operations are fail-open.
// Canonical-only: promotion_contracts is the sole authority.
//
// CANONICAL PRODUCTION DELIVERY PATH (one path, one billing authority):
//
//	contract selection â†’ Delivery Ticket issuance (authorization only)
//	â†’ card actually placed in the served response (delivery fact)
//	â†’ client viewability evidence â†’ QVI endpoint â†’ Qualified Viewable Impression
//
// Measurement (included / client-echoed impression / click) stays a
// projection-only analytics authority and is never a financial fact.
// Inclusion NEVER qualifies or charges.
// FeedCommerceHydrationReader is the Commerce owner query contract surface
// consumed by the feed bridge.
type FeedCommerceHydrationReader interface {
	GetPublicForSaleCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]commercequery.ForSaleCard, error)
	GetAuctionCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]commercequery.AuctionCard, error)
	GetSellerStoreNames(ctx context.Context, sellerIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

// FeedIdentityHydrationReader is the Identity owner query contract surface
// consumed by the feed bridge.
type FeedIdentityHydrationReader interface {
	GetUsersFacts(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]identityquery.UserFacts, error)
}

// FeedPromotionCreativeReader is the Pricing/Promotion owner query contract
// surface consumed by the feed bridge.
type FeedPromotionCreativeReader interface {
	GetExternalAdCards(ctx context.Context, creativeIDs []uuid.UUID) (map[uuid.UUID]promotionquery.ExternalAdCard, error)
}

type FeedPromotionInjector struct {
	canonicalHandoff   CanonicalPromotionHandoff
	canonicalMeasure   CanonicalDeliveryMeasurement
	issuer             deliveryApp.TicketIssuer
	db                 promotionQueryPool
	commerceListings   FeedCommerceHydrationReader
	identityUsers      FeedIdentityHydrationReader
	promotionCreatives FeedPromotionCreativeReader
	log                *zap.Logger
}

// NewFeedPromotionInjector creates a canonical-only injector. issuer is the
// canonical Delivery Ticket authority (deliveryApp.TicketIssuer, implemented
// by the single DeliveryService); when nil, promoted cards are still injected
// but can never produce a billable Qualified Impression (no ticket, no
// billing â€” narrowly-scoped composition tests only).
func NewFeedPromotionInjector(
	canonicalHandoff CanonicalPromotionHandoff,
	canonicalMeasure CanonicalDeliveryMeasurement,
	issuer deliveryApp.TicketIssuer,
	database promotionQueryPool,
	commerceListings FeedCommerceHydrationReader,
	identityUsers FeedIdentityHydrationReader,
	promotionCreatives FeedPromotionCreativeReader,
	log *zap.Logger,
) *FeedPromotionInjector {
	if log == nil {
		log = zap.NewNop()
	}
	return &FeedPromotionInjector{
		canonicalHandoff:   canonicalHandoff,
		canonicalMeasure:   canonicalMeasure,
		issuer:             issuer,
		db:                 database,
		commerceListings:   commerceListings,
		identityUsers:      identityUsers,
		promotionCreatives: promotionCreatives,
		log:                log,
	}
}

// promotedTargetView is the neutral identity/target surface the hydration
// layer consumes.
type promotedTargetView struct {
	DeliveryItemID uuid.UUID
	SellerUserID   uuid.UUID
	// ContractKind is the stored contract kind ("internal"/"external"). It
	// travels with the view so hydration can apply the kind-aware billable
	// scope without a second contract read.
	ContractKind string
	TargetType   promoentity.TargetType
	TargetID     *uuid.UUID
}

// viewFromCandidate maps a canonical delivery candidate onto the neutral surface.
func viewFromCandidate(cand contractApp.DeliveryCandidate) promotedTargetView {
	targetID := cand.TargetID
	return promotedTargetView{
		DeliveryItemID: cand.ContractID,
		SellerUserID:   cand.SellerID,
		ContractKind:   cand.Kind,
		TargetType:     promoentity.TargetType(cand.TargetType),
		TargetID:       &targetID,
	}
}

// hydratedPromotion is an intermediate struct holding hydrated card data.
type hydratedPromotion struct {
	View      *promotedTargetView
	SellerID  uuid.UUID
	Response  map[string]interface{}
	Canonical bool
}

// excludeViewerIneligibleCandidates drops canonical candidates whose seller is
// blocked or muted by the viewer. The relationship verdict comes from the
// shared blockcheck authority; this bridge applies the verdict and owns no
// block/mute rule of its own.
func (inj *FeedPromotionInjector) excludeViewerIneligibleCandidates(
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

// InjectPromotions fetches promoted items, hydrates card data, and interleaves
// them into the organic feed items. Returns the merged items slice.
// viewerID is the authenticated feed viewer.
// FAIL-OPEN: Any error at any stage returns organicItems unchanged.
// MEASUREMENT (canonical only): after the response is built, every canonical
// card that was actually placed into the merged response is reported to the
// canonical measurement sink as an 'included' observation.
func (inj *FeedPromotionInjector) InjectPromotions(
	ctx context.Context,
	viewerID uuid.UUID,
	organicItems []map[string]interface{},
) []map[string]interface{} {
	return inj.InjectPromotionsWithGeography(ctx, viewerID, "", false, organicItems)
}

// InjectPromotionsWithGeography is the canonical geo-aware injection path.
// viewerCityID/viewerHasPrimary come from ViewerContext GeographyOverlay (primary address).
func (inj *FeedPromotionInjector) InjectPromotionsWithGeography(
	ctx context.Context,
	viewerID uuid.UUID,
	viewerCityID string,
	viewerHasPrimary bool,
	organicItems []map[string]interface{},
) []map[string]interface{} {
	if inj == nil || inj.canonicalHandoff == nil {
		return organicItems
	}
	if len(organicItems) < minOrganicForInjection {
		return organicItems
	}
	candidates, err := inj.canonicalHandoff.SelectForDelivery(ctx, maxPromotedPerPage*2)
	if err != nil {
		// Selection carries the canonical delivery gate. A Disabled switch is
		// an EXPECTED skip outcome, not a technical handoff failure: nothing
		// is distributed (no cards, tickets, or charges) and organic feed is
		// served unchanged. Genuine handoff/config failures stay observable.
		if errors.Is(err, contractApp.ErrDeliveryDisabled) {
			inj.log.Debug("feed promotion: delivery disabled, skipping promoted delivery")
			return organicItems
		}
		inj.log.Warn("feed promotion: canonical handoff failed, fail-open",
			zap.Error(err))
		return organicItems
	}
	if len(candidates) == 0 {
		return organicItems
	}
	// CANONICAL VIEWER RELATIONSHIP ELIGIBILITY ï¿½?" a promoted candidate whose
	// seller is blocked by the viewer (either direction) or muted by the
	// viewer is never delivered. The rule is owned by blockcheck; Promotion
	// only consumes that verdict. Fail-closed: if the authority cannot answer,
	// no promoted card is delivered.
	candidates, err = inj.excludeViewerIneligibleCandidates(ctx, viewerID, candidates)
	if err != nil {
		inj.log.Warn("feed promotion: viewer relationship eligibility failed, no promotion",
			zap.Error(err))
		return organicItems
	}
	if len(candidates) == 0 {
		return organicItems
	}
	hydrated, err := inj.hydrateCanonicalDeliveryItems(ctx, candidates)
	if err != nil {
		inj.log.Warn("feed promotion: canonical hydration failed, fail-open",
			zap.Error(err))
		return organicItems
	}
	if len(hydrated) == 0 {
		return organicItems
	}
	filtered := applySlotPolicy(hydrated)
	if len(filtered) == 0 {
		return organicItems
	}
	// CANONICAL DELIVERY TICKET ISSUANCE â€” one server-issued, viewer-bound
	// ticket per card actually about to be delivered. Issuance enforces the
	// full delivery gate (platform enablement, active contract, no seller
	// self-delivery, geographic eligibility, pacing envelope). A card whose
	// ticket cannot be issued is NOT delivered (fail-closed for delivery:
	// un-authorized delivery would create un-billable impressions).
	filtered = inj.issueDeliveryTickets(ctx, filtered, viewerID, viewerCityID, viewerHasPrimary)
	if len(filtered) == 0 {
		return organicItems
	}
	merged := interleavePromotions(organicItems, filtered)
	if inj.canonicalMeasure != nil {
		inclusions := make([]deliveryApp.DeliveryInclusion, 0, len(filtered))
		for _, item := range filtered {
			if !item.Canonical || item.View == nil || item.View.TargetID == nil {
				continue
			}
			inclusions = append(inclusions, deliveryApp.DeliveryInclusion{
				ContractID: item.View.DeliveryItemID,
				TargetType: string(item.View.TargetType),
				TargetID:   *item.View.TargetID,
				ViewerID:   viewerID,
			})
		}
		if len(inclusions) > 0 {
			exposures, err := inj.canonicalMeasure.RecordIncluded(ctx, inclusions)
			if err != nil {
				inj.log.Warn("feed promotion: canonical measurement failed, fail-open",
					zap.Error(err))
			} else {
				for _, item := range filtered {
					if !item.Canonical || item.View == nil {
						continue
					}
					if exposureID, ok := exposures[item.View.DeliveryItemID]; ok {
						item.Response["canonical_exposure_id"] = exposureID.String()
					}
				}
			}
		}
	}
	// CANONICAL QUALIFICATION IS NOT PART OF INCLUSION. The response contains
	// a ticket; only the authenticated viewer's later evidence submission to
	// POST /promotions/qualifications can create a QVI and charge.
	return merged
}

// issueDeliveryTickets issues the canonical viewer-bound Delivery Ticket for
// each candidate card. A card that cannot be authorized is dropped from the
// delivered set (platform disabled, inactive contract, seller self-delivery,
// geo ineligibility, pacing throttle). Returns the subset of items that carry
// a server-issued ticket â€” without a ticket a card can never bill.
func (inj *FeedPromotionInjector) issueDeliveryTickets(
	ctx context.Context,
	items []hydratedPromotion,
	viewerID uuid.UUID,
	viewerCityID string,
	viewerHasPrimary bool,
) []hydratedPromotion {
	if inj.issuer == nil {
		// No ticket authority wired: cards can still be presented but can
		// never produce a Qualified Impression (no ticket â†’ no billing). This
		// branch exists only for narrowly-scoped composition tests; production
		// wiring always supplies the canonical issuer.
		return items
	}
	issued := make([]hydratedPromotion, 0, len(items))
	for idx, item := range items {
		if !item.Canonical || item.View == nil || item.View.TargetID == nil {
			continue
		}
		placement := deliveryApp.PlacementFeedSlot1
		if idx == 1 {
			placement = deliveryApp.PlacementFeedSlot2
		}
		ticket, err := inj.issuer.IssueTicket(ctx, deliveryApp.IssueTicketInput{
			ContractID:       item.View.DeliveryItemID,
			TargetType:       item.View.TargetType,
			TargetID:         *item.View.TargetID,
			ViewerID:         viewerID,
			ViewerCityID:     viewerCityID,
			ViewerHasPrimary: viewerHasPrimary,
			Surface:          deliveryApp.SurfaceFeed,
			Placement:        placement,
		})
		if err != nil {
			// The platform switch may flip between selection and issuance.
			// That is the same expected Disabled outcome: stop issuing for the
			// rest of this request instead of warning per card.
			if errors.Is(err, deliveryApp.ErrDeliveryDisabled) {
				inj.log.Debug("feed promotion: delivery disabled at ticket issuance, skipping remaining cards")
				break
			}
			inj.log.Warn("feed promotion: delivery ticket not issued, card dropped",
				zap.String("contract_id", item.View.DeliveryItemID.String()),
				zap.Error(err),
			)
			continue
		}
		item.Response["canonical_ticket_id"] = ticket.ID.String()
		issued = append(issued, item)
	}
	return issued
}

// hydrateCanonicalDeliveryItems is the canonical feed bridge.
func (inj *FeedPromotionInjector) hydrateCanonicalDeliveryItems(
	ctx context.Context,
	candidates []contractApp.DeliveryCandidate,
) ([]hydratedPromotion, error) {
	views := make([]promotedTargetView, 0, len(candidates))
	for _, cand := range candidates {
		views = append(views, viewFromCandidate(cand))
	}
	return inj.hydrateViews(ctx, views, true)
}

// hydrateViews is the shared hydration core over the neutral delivery surface.
func (inj *FeedPromotionInjector) hydrateViews(
	ctx context.Context,
	views []promotedTargetView,
	canonicalSource bool,
) ([]hydratedPromotion, error) {
	var forSaleIDs, auctionIDs, externalAdIDs []uuid.UUID
	var sellerIDs []uuid.UUID
	for i := range views {
		view := &views[i]
		// Billability is KIND-AWARE: an external contract bills its
		// external_ad target, an internal contract bills for_sale/auction.
		// A candidate whose kind/target pair is not billable never reaches
		// ticketing, so it can never be presented as a billable promoted card.
		if !promoentity.IsBillableForContractKind(view.ContractKind, view.TargetType) {
			continue
		}
		if view.TargetType == promoentity.TargetTypeForSale && view.TargetID != nil {
			forSaleIDs = append(forSaleIDs, *view.TargetID)
			sellerIDs = append(sellerIDs, view.SellerUserID)
		} else if view.TargetType == promoentity.TargetTypeAuction && view.TargetID != nil {
			auctionIDs = append(auctionIDs, *view.TargetID)
			sellerIDs = append(sellerIDs, view.SellerUserID)
		} else if view.TargetType == promoentity.TargetTypeExternalAd && view.TargetID != nil {
			externalAdIDs = append(externalAdIDs, *view.TargetID)
			sellerIDs = append(sellerIDs, view.SellerUserID)
		}
	}
	if inj.commerceListings == nil || inj.identityUsers == nil || inj.promotionCreatives == nil {
		return nil, fmt.Errorf("feed promotion hydration query contracts are not wired")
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
	sellerInfos := make(map[uuid.UUID]*sellerInfo)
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
			username := ""
			if facts.Username != nil {
				username = *facts.Username
			}
			sellerInfos[id] = &sellerInfo{
				UserID:    id,
				Username:  username,
				FarmName:  storeNames[id],
				Lifecycle: viewercontext.CoarsenLifecycle(facts.AccountStatus, facts.IsDeleted),
			}
		}
	}
	var result []hydratedPromotion
	for i := range views {
		view := &views[i]
		seller := sellerInfos[view.SellerUserID]
		sellerUsername := ""
		sellerFarmName := ""
		sellerLifecycle := "active"
		if seller != nil {
			sellerUsername = seller.Username
			sellerFarmName = seller.FarmName
			sellerLifecycle = string(seller.Lifecycle)
		}
		switch view.TargetType {
		case promoentity.TargetTypeForSale:
			if view.TargetID == nil {
				continue
			}
			card, ok := forSaleCards[*view.TargetID]
			if !ok {
				continue
			}
			result = append(result, hydratedPromotion{
				View:      view,
				SellerID:  view.SellerUserID,
				Canonical: canonicalSource,
				Response: buildPromotedForSaleResponse(
					view, card, sellerUsername, sellerFarmName, sellerLifecycle,
				),
			})
		case promoentity.TargetTypeAuction:
			if view.TargetID == nil {
				continue
			}
			card, ok := auctionCards[*view.TargetID]
			if !ok {
				continue
			}
			result = append(result, hydratedPromotion{
				View:      view,
				SellerID:  view.SellerUserID,
				Canonical: canonicalSource,
				Response: buildPromotedAuctionResponse(
					view, card, sellerUsername, sellerFarmName, sellerLifecycle,
				),
			})
		case promoentity.TargetTypeExternalAd:
			if view.TargetID == nil {
				continue
			}
			card, ok := externalAdCards[*view.TargetID]
			if !ok {
				continue
			}
			result = append(result, hydratedPromotion{
				View:      view,
				SellerID:  view.SellerUserID,
				Canonical: canonicalSource,
				Response: buildPromotedExternalResponse(
					view, card, sellerUsername, sellerFarmName, sellerLifecycle,
				),
			})
		}
	}
	return result, nil
}

// ---------- Card data structs ----------

type sellerInfo struct {
	UserID    uuid.UUID
	Username  string
	FarmName  string
	Lifecycle viewercontext.PublicLifecycleState
}

// ---------- Response builders ----------

func buildPromotedForSaleResponse(
	view *promotedTargetView,
	card *commercequery.ForSaleCard,
	sellerUsername, sellerFarmName, sellerLifecycle string,
) map[string]interface{} {
	return map[string]interface{}{
		"type":             "promoted_for_sale",
		"contract_id":      view.DeliveryItemID.String(),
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

func buildPromotedAuctionResponse(
	view *promotedTargetView,
	card *commercequery.AuctionCard,
	sellerUsername, sellerFarmName, sellerLifecycle string,
) map[string]interface{} {
	resp := map[string]interface{}{
		"type":             "promoted_auction",
		"contract_id":      view.DeliveryItemID.String(),
		"target_type":      "auction",
		"auction_id":       card.ID.String(),
		"title":            card.Title,
		"start_price":      card.StartPrice,
		"image_url":        card.ImageURL,
		"start_at":         card.StartAt.Format(time.RFC3339),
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

func buildPromotedExternalResponse(
	view *promotedTargetView,
	card *promotionquery.ExternalAdCard,
	sellerUsername, sellerFarmName, sellerLifecycle string,
) map[string]interface{} {
	mediaURL := ""
	if card != nil && card.MediaURL != nil {
		mediaURL = *card.MediaURL
	}
	resp := map[string]interface{}{
		"type":        "promoted_external",
		"contract_id": view.DeliveryItemID.String(),
		"target_type": "external_ad",
		"target_id": func() string {
			if view.TargetID != nil {
				return view.TargetID.String()
			}
			return ""
		}(),
		"promoted": true,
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

func applySlotPolicy(items []hydratedPromotion) []hydratedPromotion {
	seenTargets := make(map[string]bool)
	seenSellers := make(map[uuid.UUID]bool)
	var result []hydratedPromotion
	for _, item := range items {
		targetKey := item.View.TargetType.String()
		if item.View.TargetID != nil {
			targetKey += ":" + item.View.TargetID.String()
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
		if len(result) >= maxPromotedPerPage {
			break
		}
	}
	return result
}

func interleavePromotions(
	organic []map[string]interface{},
	promoted []hydratedPromotion,
) []map[string]interface{} {
	if len(promoted) == 0 {
		return organic
	}
	insertBeforeOrganic := []int{firstSlotIndex}
	if len(promoted) > 1 {
		insertBeforeOrganic = append(insertBeforeOrganic, secondSlotIndex)
	}
	result := make([]map[string]interface{}, 0, len(organic)+len(promoted))
	promoIdx := 0
	for i, item := range organic {
		if promoIdx < len(promoted) && promoIdx < len(insertBeforeOrganic) && i == insertBeforeOrganic[promoIdx] {
			result = append(result, promoted[promoIdx].Response)
			promoIdx++
		}
		result = append(result, item)
	}
	for ; promoIdx < len(promoted); promoIdx++ {
		result = append(result, promoted[promoIdx].Response)
	}
	return result
}
