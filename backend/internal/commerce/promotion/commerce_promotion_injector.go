// Package commercepromotion implements the canonical promotion bridge for the
// Commerce (Marketplace) placements.
//
// PLACEMENT SCOPE (owner decision D6, final):
//   - marketplace_for_sale — the Marketplace "For Sale" tab
//   - marketplace_for_auction — the Marketplace "Auction" tab
//
// AUTHORITY BOUNDARY:
//   - Selection, ticket issuance, qualification, charging, and measurement are
//     the SAME canonical promotion pipeline the Feed bridge uses
//     (DeliveryHandoffService → TicketIssuer → DeliveryMeasurementService).
//     This package adds NO delivery authority, NO billing path, and NO second
//     ledger.
//   - It only translates a delivery candidate into the Commerce wire shape and
//     decides WHERE the card is inserted.
//
// TARGET SEPARATION (owner rule: no For Sale ad in Auction, or vice versa):
//
//	DeliveryService already enforces it at ticket issuance through
//	PlacementTargetTypes. This bridge additionally filters by surface so a
//	cross-tab card can never even be assembled.
//
// ANONYMOUS VIEWERS RECEIVE NOTHING: a Delivery Ticket binds a viewer identity
// (structural self-delivery detection + qualification), so a promoted card can
// only exist for an authenticated viewer. The handler gate and this bridge both
// refuse anonymous traffic.
//
// AD DENSITY: ONE promoted card per page per tab (owner decision). This matches
// the single-slot precedent of the disabled Search injector and keeps the
// two-column Marketplace grid honest.
package commercepromotion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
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

const (
	// maxPromotedPerPage is the owner-locked Commerce ad density: one card per
	// page per tab.
	maxPromotedPerPage = 1
	// minOrganicForInjection keeps a thin page organic; injecting into a
	// page with almost no content would make the ad the page.
	minOrganicForInjection = 3
	// injectAtIndex is the 0-based organic index the card is inserted BEFORE.
	// Index 2 places it after the first full row of a two-column grid.
	injectAtIndex = 2
)

// Placement identifies which Commerce tab is being served. It is deliberately
// a closed set owned by this package, mapped 1:1 onto the delivery vocabulary.
type Placement string

const (
	// PlacementForSale is the Marketplace For Sale tab.
	PlacementForSale Placement = "marketplace_for_sale"
	// PlacementAuction is the Marketplace Auction tab.
	PlacementAuction Placement = "marketplace_auction"
)

// surface returns the canonical delivery surface for this placement.
func (p Placement) surface() string { return deliveryApp.SurfaceMarketplace }

// acceptedTargets returns the target types this tab may host. An external
// product creative is eligible in BOTH tabs (it is a business/brand/service ad,
// not a commerce listing); commerce listings stay in their own tab.
func (p Placement) acceptedTargets() map[string]struct{} {
	switch p {
	case PlacementForSale:
		return map[string]struct{}{
			string(promoentity.TargetTypeForSale):          {},
			string(promoentity.TargetTypeExternalCreative): {},
		}
	case PlacementAuction:
		return map[string]struct{}{
			string(promoentity.TargetTypeAuction):          {},
			string(promoentity.TargetTypeExternalCreative): {},
		}
	default:
		return map[string]struct{}{}
	}
}

// accepts reports whether a candidate target may appear on this placement.
func (p Placement) accepts(targetType string) bool {
	_, ok := p.acceptedTargets()[targetType]
	return ok
}

// acceptedTargetList returns the accepted target types as a slice, for the
// selection authority's narrowing parameter. Sorted for determinism.
func (p Placement) acceptedTargetList() []string {
	set := p.acceptedTargets()
	out := make([]string, 0, len(set))
	for tt := range set {
		out = append(out, tt)
	}
	sort.Strings(out)
	return out
}

// promoTargetView is the neutral identity surface consumed by hydration.
type promoTargetView struct {
	ContractID   uuid.UUID
	SellerID     uuid.UUID
	ContractKind string
	TargetType   promoentity.TargetType
	TargetID     uuid.UUID
}

// hydratedPromotion is one candidate that survived hydration.
type hydratedPromotion struct {
	View     *promoTargetView
	SellerID uuid.UUID
	Response map[string]interface{}
}

// queryPool is the read-only DB surface needed for hydration and relationship
// filtering. Satisfied by *pgxpool.Pool.
type queryPool interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Handoff is the canonical delivery selection source (implemented by the single
// DeliveryHandoffService).
type Handoff interface {
	SelectForDelivery(ctx context.Context, limit int) ([]contractApp.DeliveryCandidate, error)
}

// TargetFilteredHandoff is the optional narrowing surface. When the handoff
// implements it, the bridge asks only for the target types this placement can
// host, so an ineligible candidate never consumes the candidate budget. When it
// does not, the bridge falls back to the unfiltered selection (the tab filter
// still applies afterwards, but a mismatched sample can starve the page).
type TargetFilteredHandoff interface {
	SelectForDeliveryTargets(ctx context.Context, limit int, allowedTargetTypes []string) ([]contractApp.DeliveryCandidate, error)
}

// TicketIssuer is the canonical delivery-ticket authority (implemented ONLY by
// DeliveryService's issue-only surface). Reusing the existing interface keeps
// this bridge decoupled from delivery internals and guarantees it can never
// qualify or charge.
type TicketIssuer = deliveryApp.TicketIssuer

// Measurement is the canonical delivery-measurement sink (inclusion events).
type Measurement interface {
	RecordIncluded(ctx context.Context, inclusions []deliveryApp.DeliveryInclusion) (map[uuid.UUID]uuid.UUID, error)
}

// ToWire converts the typed sidecar into the JSON shape the client already
// understands. Each entry carries its payload plus an explicit `inject_at`
// index (0-based, insert BEFORE that organic position), matching the
// promoted-sidecar contract used elsewhere in the app.
func ToWire(items []PromotedItem) []map[string]interface{} {
	if len(items) == 0 {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		wire := make(map[string]interface{}, len(item.Payload)+1)
		for k, v := range item.Payload {
			wire[k] = v
		}
		wire["inject_at"] = item.InjectAt
		out = append(out, wire)
	}
	return out
}

// Injector is the canonical Commerce promotion bridge.
type Injector struct {
	handoff     Handoff
	issuer      deliveryApp.TicketIssuer
	measurement Measurement
	db          queryPool
	log         *zap.Logger
}

// New builds the Commerce promotion bridge.
//
// REQUIRED DEPENDENCIES (owner finding #5): `handoff` and `issuer` must both be
// wired in production. A nil dependency fails CLOSED at injection time with an
// explicit error log rather than silently serving an un-billable card or
// loosening eligibility. `measurement` and `db` are optional (inclusion
// analytics only); injection still works without them.
func New(
	handoff Handoff,
	issuer deliveryApp.TicketIssuer,
	measurement Measurement,
	database queryPool,
	log *zap.Logger,
) *Injector {
	if log == nil {
		log = zap.NewNop()
	}
	return &Injector{
		handoff:     handoff,
		issuer:      issuer,
		measurement: measurement,
		db:          database,
		log:         log,
	}
}

// Validate reports whether the bridge has every REQUIRED dependency. Production
// wiring must call it at boot so a missing authority fails loudly during
// composition instead of silently serving no (or un-billable) promotions.
func (inj *Injector) Validate() error {
	if inj == nil {
		return errors.New("commerce promotion: injector is nil")
	}
	if inj.handoff == nil {
		return errors.New("commerce promotion: canonical delivery handoff is not wired")
	}
	if inj.issuer == nil {
		return errors.New("commerce promotion: canonical ticket issuer is not wired")
	}
	if inj.db == nil {
		return errors.New("commerce promotion: hydration database authority is not wired")
	}
	return nil
}

// PromotedItem is one promoted card plus its insertion index. The handler
// serialises these as the `promoted_items` sidecar.
type PromotedItem struct {
	InjectAt int
	Payload  map[string]interface{}
}

// Inject returns the promoted sidecar for one Commerce page.
//
// Geography: `geo` MUST be the canonical ViewerContext geography resolved by
// viewercontext.ResolveViewerGeography — the same authority the Feed uses.
// There is no second geography source and no fallback: an unhydrated overlay
// fails CLOSED (no promoted delivery), never treated as nationwide. A viewer
// without a primary address simply receives no promoted card on a
// city-targeted contract, which is exactly what the delivery authority would
// decide.
//
// It returns nil when: the bridge is disabled, the viewer is anonymous, the
// page is too thin, geography is unavailable, selection fails, no candidate
// remains after filtering, or no ticket could be issued. Commerce is ALWAYS
// served from the organic result in those cases (fail-open for delivery,
// fail-closed for billing).
//
// The organic list is never mutated: the sidecar carries an explicit inject_at
// index, matching the contract the mobile client already understands.
// Injector returns nil for a disabled bridge, and every handler must tolerate
// a nil receiver so commerce can boot without a promotion authority wired.
func (inj *Injector) Inject(
	ctx context.Context,
	viewerID uuid.UUID,
	geo viewercontext.GeographyOverlay,
	placement Placement,
	organicCount int,
) []PromotedItem {
	if inj == nil || inj.handoff == nil {
		return nil
	}
	// Anonymous viewers must never receive promoted delivery: a ticket binds a
	// viewer identity, and an unbound card could never be billed.
	if viewerID == uuid.Nil {
		return nil
	}
	// FAIL-CLOSED GEOGRAPHY. An unhydrated overlay means the caller did not
	// resolve geography from the canonical authority; guessing would silently
	// turn a city-targeted contract into a nationwide one.
	if !geo.IsHydrated() {
		inj.log.Warn("commerce promotion: geography not hydrated, refusing promoted delivery",
			zap.String("placement", string(placement)))
		return nil
	}
	if organicCount < minOrganicForInjection {
		return nil
	}

	candidates, err := inj.selectCandidates(ctx, placement)
	if err != nil {
		if errors.Is(err, contractApp.ErrDeliveryDisabled) {
			inj.log.Debug("commerce promotion: delivery disabled, skipping promoted delivery",
				zap.String("placement", string(placement)))
			return nil
		}
		inj.log.Warn("commerce promotion: canonical handoff failed, fail-open",
			zap.String("placement", string(placement)), zap.Error(err))
		return nil
	}
	if len(candidates) == 0 {
		return nil
	}

	// TAB SEPARATION: drop any candidate whose target type does not belong on
	// this placement before any hydration or ticketing work happens.
	eligible := make([]contractApp.DeliveryCandidate, 0, len(candidates))
	for _, c := range candidates {
		if !placement.accepts(c.TargetType) {
			continue
		}
		eligible = append(eligible, c)
	}
	if len(eligible) == 0 {
		return nil
	}

	// Viewer relationship eligibility (block/mute) is owned by blockcheck;
	// this bridge only applies the verdict. Fail-closed for delivery.
	eligible, err = inj.excludeViewerIneligible(ctx, viewerID, eligible)
	if err != nil {
		inj.log.Warn("commerce promotion: viewer relationship eligibility failed, no promotion",
			zap.String("placement", string(placement)), zap.Error(err))
		return nil
	}
	if len(eligible) == 0 {
		return nil
	}

	views := make([]promoTargetView, 0, len(eligible))
	for _, c := range eligible {
		views = append(views, promoTargetView{
			ContractID:   c.ContractID,
			SellerID:     c.SellerID,
			ContractKind: c.Kind,
			TargetType:   promoentity.TargetType(c.TargetType),
			TargetID:     c.TargetID,
		})
	}

	hydrated, err := inj.hydrate(ctx, placement, views)
	if err != nil {
		inj.log.Warn("commerce promotion: hydration failed, fail-open",
			zap.String("placement", string(placement)), zap.Error(err))
		return nil
	}
	if len(hydrated) == 0 {
		return nil
	}

	filtered := applySlotPolicy(hydrated)
	if len(filtered) == 0 {
		return nil
	}

	// TICKET ISSUANCE — the canonical authorization boundary. Issuance enforces
	// platform enablement, active contract, no self-delivery, geography, pacing,
	// kind-aware billability, AND the placement/target pairing. A card whose
	// ticket cannot be issued is not delivered.
	filtered = inj.issueTickets(ctx, filtered, placement, viewerID, geo)
	if len(filtered) == 0 {
		return nil
	}

	// INCLUSION MEASUREMENT — the analytics projection. This is NOT a billable
	// impression; qualification happens only when the client submits evidence.
	inj.recordIncluded(ctx, placement, filtered, viewerID)

	out := make([]PromotedItem, 0, len(filtered))
	for i, item := range filtered {
		injectAt := injectAtIndex + i
		if injectAt > organicCount {
			injectAt = organicCount
		}
		out = append(out, PromotedItem{InjectAt: injectAt, Payload: item.Response})
	}
	return out
}

// selectCandidates asks the canonical selection authority for candidates,
// narrowed to the target types this placement can host. The narrowing happens
// INSIDE selection, before the limit is applied, so a mismatched contract can
// never consume the candidate budget (owner finding #2).
func (inj *Injector) selectCandidates(ctx context.Context, placement Placement) ([]contractApp.DeliveryCandidate, error) {
	requestLimit := maxPromotedPerPage * 3

	// Prefer the filtering surface. DeliveryHandoffService implements it, so
	// production always takes this branch.
	if filtered, ok := inj.handoff.(TargetFilteredHandoff); ok {
		return filtered.SelectForDeliveryTargets(ctx, requestLimit, placement.acceptedTargetList())
	}
	// Fallback for narrow test doubles only. The tab filter below still
	// guarantees correctness; only sample efficiency is worse.
	return inj.handoff.SelectForDelivery(ctx, requestLimit)
}

// excludeViewerIneligible drops candidates whose seller the viewer has blocked
// or muted. The rule is owned by blockcheck; this bridge owns no rule of its own.
func (inj *Injector) excludeViewerIneligible(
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
	for _, c := range candidates {
		sellerIDs = append(sellerIDs, c.SellerID)
	}
	ineligible, err := blockcheck.IneligibleSet(ctx, inj.db, viewerID, sellerIDs)
	if err != nil {
		return nil, err
	}
	if len(ineligible) == 0 {
		return candidates, nil
	}
	filtered := make([]contractApp.DeliveryCandidate, 0, len(candidates))
	for _, c := range candidates {
		if ineligible[c.SellerID] {
			continue
		}
		filtered = append(filtered, c)
	}
	return filtered, nil
}

// applySlotPolicy enforces ONE card per page and prevents the same seller or
// the same promoted target from appearing twice.
func applySlotPolicy(items []hydratedPromotion) []hydratedPromotion {
	seenTargets := make(map[string]bool)
	seenSellers := make(map[uuid.UUID]bool)
	out := make([]hydratedPromotion, 0, len(items))
	for _, item := range items {
		if item.View == nil {
			continue
		}
		targetKey := string(item.View.TargetType) + ":" + item.View.TargetID.String()
		if seenTargets[targetKey] || seenSellers[item.SellerID] {
			continue
		}
		seenTargets[targetKey] = true
		seenSellers[item.SellerID] = true
		out = append(out, item)
		if len(out) >= maxPromotedPerPage {
			break
		}
	}
	return out
}

// issueTickets authorizes delivery for each surviving card. Fail-closed: a card
// without a server-issued ticket is never presented.
//
// GEOGRAPHY: the canonical ViewerContext overlay is forwarded verbatim to the
// delivery authority, which owns the geo-eligibility decision. An unhydrated
// overlay was already rejected by the caller, so `HasPrimary` here always
// reflects the real primary-address state: a viewer with no primary address
// will be refused by the authority on any city-targeted contract.
func (inj *Injector) issueTickets(
	ctx context.Context,
	items []hydratedPromotion,
	placement Placement,
	viewerID uuid.UUID,
	geo viewercontext.GeographyOverlay,
) []hydratedPromotion {
	if inj.issuer == nil {
		// Required dependency missing: this is a composition defect, not a
		// normal runtime state. Refuse to present un-billable cards.
		inj.log.Error("commerce promotion: ticket issuer is not wired, refusing promoted delivery",
			zap.String("placement", string(placement)))
		return nil
	}
	out := make([]hydratedPromotion, 0, len(items))
	for _, item := range items {
		if item.View == nil {
			continue
		}
		ticket, err := inj.issuer.IssueTicket(ctx, deliveryApp.IssueTicketInput{
			ContractID:       item.View.ContractID,
			TargetType:       item.View.TargetType,
			TargetID:         item.View.TargetID,
			ViewerID:         viewerID,
			ViewerCityID:     geo.CityID,
			ViewerHasPrimary: geo.HasGeography(),
			Surface:          placement.surface(),
			Placement:        string(placement),
		})
		if err != nil {
			if errors.Is(err, deliveryApp.ErrDeliveryDisabled) {
				inj.log.Debug("commerce promotion: delivery disabled at ticket issuance",
					zap.String("placement", string(placement)))
				return nil
			}
			inj.log.Warn("commerce promotion: delivery ticket not issued, card dropped",
				zap.String("placement", string(placement)),
				zap.String("contract_id", item.View.ContractID.String()),
				zap.Error(err))
			continue
		}
		item.Response["canonical_ticket_id"] = ticket.ID.String()
		out = append(out, item)
	}
	return out
}

// recordIncluded reports the cards actually served to the canonical measurement
// authority and stamps each card with its issued exposure identity.
func (inj *Injector) recordIncluded(
	ctx context.Context,
	placement Placement,
	items []hydratedPromotion,
	viewerID uuid.UUID,
) {
	if inj.measurement == nil || len(items) == 0 || viewerID == uuid.Nil {
		return
	}
	inclusions := make([]deliveryApp.DeliveryInclusion, 0, len(items))
	for _, item := range items {
		if item.View == nil {
			continue
		}
		inclusions = append(inclusions, deliveryApp.DeliveryInclusion{
			ContractID: item.View.ContractID,
			TargetType: string(item.View.TargetType),
			TargetID:   item.View.TargetID,
			ViewerID:   viewerID,
		})
	}
	if len(inclusions) == 0 {
		return
	}
	exposures, err := inj.measurement.RecordIncluded(ctx, inclusions)
	if err != nil {
		inj.log.Warn("commerce promotion: canonical measurement failed, fail-open",
			zap.String("placement", string(placement)), zap.Error(err))
		return
	}
	for _, item := range items {
		if item.View == nil {
			continue
		}
		if exposureID, ok := exposures[item.View.ContractID]; ok {
			item.Response["canonical_exposure_id"] = exposureID.String()
		}
	}
}

// ---------- Hydration ----------

type forSaleCard struct {
	ID           uuid.UUID
	Title        string
	PricePerUnit int64
	ImageURL     string
}

type auctionCard struct {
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

type externalProductCard struct {
	ID           uuid.UUID
	Title        string
	Description  *string
	ExternalURL  string
	CTAType      string
	MediaURL     *string
	MediaType    *string
	ThumbnailURL *string
}

type sellerInfo struct {
	UserID    uuid.UUID
	Username  string
	FarmName  string
	Lifecycle viewercontext.PublicLifecycleState
}

// hydrate batch-loads the card data for every candidate. Only target types that
// this placement accepts are hydrated; a candidate whose row cannot be loaded
// (hidden, deleted, ineligible) is silently dropped.
func (inj *Injector) hydrate(
	ctx context.Context,
	placement Placement,
	views []promoTargetView,
) ([]hydratedPromotion, error) {
	if inj.db == nil {
		return nil, fmt.Errorf("commerce promotion hydration has no database authority")
	}

	var forSaleIDs, auctionIDs, externalIDs, sellerIDs []uuid.UUID
	for _, v := range views {
		if !placement.accepts(string(v.TargetType)) {
			continue
		}
		sellerIDs = append(sellerIDs, v.SellerID)
		switch v.TargetType {
		case promoentity.TargetTypeForSale:
			forSaleIDs = append(forSaleIDs, v.TargetID)
		case promoentity.TargetTypeAuction:
			auctionIDs = append(auctionIDs, v.TargetID)
		case promoentity.TargetTypeExternalCreative:
			externalIDs = append(externalIDs, v.TargetID)
		}
	}

	forSaleByID := map[uuid.UUID]*forSaleCard{}
	if len(forSaleIDs) > 0 {
		cards, err := inj.fetchForSaleCards(ctx, forSaleIDs)
		if err != nil {
			return nil, err
		}
		forSaleByID = cards
	}
	auctionByID := map[uuid.UUID]*auctionCard{}
	if len(auctionIDs) > 0 {
		cards, err := inj.fetchAuctionCards(ctx, auctionIDs)
		if err != nil {
			return nil, err
		}
		auctionByID = cards
	}
	externalByID := map[uuid.UUID]*externalProductCard{}
	if len(externalIDs) > 0 {
		cards, err := inj.fetchExternalProductCards(ctx, externalIDs)
		if err != nil {
			return nil, err
		}
		externalByID = cards
	}
	sellers := map[uuid.UUID]*sellerInfo{}
	if len(sellerIDs) > 0 {
		infos, err := inj.fetchSellerInfos(ctx, sellerIDs)
		if err != nil {
			return nil, err
		}
		sellers = infos
	}

	out := make([]hydratedPromotion, 0, len(views))
	for i := range views {
		v := &views[i]
		seller := sellers[v.SellerID]
		username, farmName, lifecycle := "", "", "active"
		if seller != nil {
			username = seller.Username
			farmName = seller.FarmName
			lifecycle = string(seller.Lifecycle)
		}

		var payload map[string]interface{}
		switch v.TargetType {
		case promoentity.TargetTypeForSale:
			card, ok := forSaleByID[v.TargetID]
			if !ok {
				continue
			}
			payload = buildForSalePayload(v, card, username, farmName, lifecycle)
		case promoentity.TargetTypeAuction:
			card, ok := auctionByID[v.TargetID]
			if !ok {
				continue
			}
			payload = buildAuctionPayload(v, card, username, farmName, lifecycle)
		case promoentity.TargetTypeExternalCreative:
			card, ok := externalByID[v.TargetID]
			if !ok {
				continue
			}
			payload = buildExternalPayload(v, card, username, farmName, lifecycle)
		default:
			continue
		}
		payload["placement"] = string(placement)
		out = append(out, hydratedPromotion{View: v, SellerID: v.SellerID, Response: payload})
	}
	return out, nil
}

func (inj *Injector) fetchForSaleCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*forSaleCard, error) {
	rows, err := inj.db.Query(ctx, `
		SELECT fps.id, p.title, fps.price_per_unit, p.media_urls
		FROM for_sales fps
		JOIN products p ON p.id = fps.product_id
		JOIN users u ON u.id = fps.seller_id
		WHERE fps.id = ANY($1)
		  AND `+commerceshared.ForSalePublicDiscoveryPredicateSQL("fps", "u")+`
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce promotion: fetch for_sale cards: %w", err)
	}
	defer rows.Close()

	out := make(map[uuid.UUID]*forSaleCard)
	for rows.Next() {
		var card forSaleCard
		var mediaRaw json.RawMessage
		if err := rows.Scan(&card.ID, &card.Title, &card.PricePerUnit, &mediaRaw); err != nil {
			continue
		}
		card.ImageURL = firstMediaURL(mediaRaw)
		out[card.ID] = &card
	}
	return out, rows.Err()
}

func (inj *Injector) fetchAuctionCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*auctionCard, error) {
	rows, err := inj.db.Query(ctx, `
		SELECT a.id, p.title, a.start_price, a.current_bid, a.buy_now_price,
		       a.end_at, a.status, p.media_urls,
		       (SELECT COUNT(*) FROM auction_bids ab WHERE ab.auction_id = a.id)
		FROM auctions a
		LEFT JOIN products p ON p.id = a.product_id
		WHERE a.id = ANY($1)
		  AND a.status IN ('scheduled', 'active')
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce promotion: fetch auction cards: %w", err)
	}
	defer rows.Close()

	out := make(map[uuid.UUID]*auctionCard)
	for rows.Next() {
		var card auctionCard
		var mediaRaw json.RawMessage
		if err := rows.Scan(
			&card.ID, &card.Title, &card.StartPrice, &card.CurrentBid, &card.BuyNowPrice,
			&card.EndAt, &card.Status, &mediaRaw, &card.BidCount,
		); err != nil {
			continue
		}
		card.ImageURL = firstMediaURL(mediaRaw)
		out[card.ID] = &card
	}
	return out, rows.Err()
}

func (inj *Injector) fetchExternalProductCards(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*externalProductCard, error) {
	rows, err := inj.db.Query(ctx, `
		SELECT cc.id, cc.object_name, cc.description, cc.normalized_destination_url, cc.cta_type,
		       a.url, a.media_type, a.thumbnail_url
		FROM promotion_contract_creatives cc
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
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce promotion: fetch external creative cards: %w", err)
	}
	defer rows.Close()

	out := make(map[uuid.UUID]*externalProductCard)
	for rows.Next() {
		var card externalProductCard
		var mediaURL, mediaType, thumbURL *string
		if err := rows.Scan(
			&card.ID, &card.Title, &card.Description, &card.ExternalURL, &card.CTAType,
			&mediaURL, &mediaType, &thumbURL,
		); err != nil {
			continue
		}
		card.MediaURL = mediaURL
		card.MediaType = mediaType
		card.ThumbnailURL = thumbURL
		if card.MediaURL == nil || *card.MediaURL == "" {
			continue
		}
		out[card.ID] = &card
	}
	return out, rows.Err()
}

func (inj *Injector) fetchSellerInfos(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*sellerInfo, error) {
	rows, err := inj.db.Query(ctx, `
		SELECT u.id,
		       COALESCE(up.username, '') AS seller_username,
		       COALESCE(sp.store_name, '') AS seller_farm_name,
		       u.account_status,
		       (u.deleted_at IS NOT NULL)
		FROM users u
		LEFT JOIN user_profiles up ON up.user_id = u.id
		LEFT JOIN seller_profiles sp ON sp.user_id = u.id
		WHERE u.id = ANY($1)
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("commerce promotion: fetch seller infos: %w", err)
	}
	defer rows.Close()

	out := make(map[uuid.UUID]*sellerInfo)
	for rows.Next() {
		var info sellerInfo
		var accountStatus string
		var deleted bool
		if err := rows.Scan(&info.UserID, &info.Username, &info.FarmName, &accountStatus, &deleted); err != nil {
			continue
		}
		info.Lifecycle = viewercontext.CoarsenLifecycle(accountStatus, deleted)
		out[info.UserID] = &info
	}
	return out, rows.Err()
}

func firstMediaURL(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var urls []string
	if err := json.Unmarshal(raw, &urls); err == nil {
		if len(urls) > 0 {
			return urls[0]
		}
		return ""
	}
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

// ---------- Payload builders (wire contract) ----------

func buildForSalePayload(v *promoTargetView, card *forSaleCard, username, farmName, lifecycle string) map[string]interface{} {
	return map[string]interface{}{
		"type":             "promoted_for_sale",
		"contract_id":      v.ContractID.String(),
		"target_type":      string(promoentity.TargetTypeForSale),
		"for_sale_id":      card.ID.String(),
		"title":            card.Title,
		"price_per_unit":   card.PricePerUnit,
		"image_url":        card.ImageURL,
		"seller_username":  username,
		"seller_farm_name": farmName,
		"seller_lifecycle": lifecycle,
	}
}

func buildAuctionPayload(v *promoTargetView, card *auctionCard, username, farmName, lifecycle string) map[string]interface{} {
	payload := map[string]interface{}{
		"type":             "promoted_auction",
		"contract_id":      v.ContractID.String(),
		"target_type":      string(promoentity.TargetTypeAuction),
		"auction_id":       card.ID.String(),
		"title":            card.Title,
		"start_price":      card.StartPrice,
		"image_url":        card.ImageURL,
		"end_at":           card.EndAt.UTC().Format(time.RFC3339),
		"bid_count":        card.BidCount,
		"status":           card.Status,
		"seller_username":  username,
		"seller_farm_name": farmName,
		"seller_lifecycle": lifecycle,
	}
	if card.CurrentBid != nil {
		payload["current_bid"] = *card.CurrentBid
	}
	if card.BuyNowPrice != nil {
		payload["buy_now_price"] = *card.BuyNowPrice
	}
	return payload
}

func buildExternalPayload(v *promoTargetView, card *externalProductCard, username, farmName, lifecycle string) map[string]interface{} {
	mediaURL := ""
	if card != nil && card.MediaURL != nil {
		mediaURL = *card.MediaURL
	}
	payload := map[string]interface{}{
		"type":               "promoted_external",
		"contract_id":        v.ContractID.String(),
		"target_type":        string(promoentity.TargetTypeExternalCreative),
		"target_id":          v.TargetID.String(),
		"promoted":           true,
		"image_url":          mediaURL,
		"external_media_url": mediaURL,
		"seller_username":    username,
		"seller_farm_name":   farmName,
		"seller_lifecycle":   lifecycle,
	}
	if card != nil {
		payload["title"] = card.Title
		payload["description"] = card.Description
		payload["external_url"] = card.ExternalURL
		if card.CTAType != "" && card.CTAType != "LEGACY_UNSPECIFIED" {
			payload["cta_type"] = card.CTAType
		}
		if card.MediaType != nil {
			payload["media_type"] = *card.MediaType
		}
		if card.ThumbnailURL != nil {
			payload["thumbnail_url"] = *card.ThumbnailURL
		}
	}
	return payload
}
