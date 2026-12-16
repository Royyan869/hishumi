package shared

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/pkg/publiccard"
)

// CANONICAL RESOURCE PROJECTION ENVELOPE (scope #3 convergence).
//
// This is the single wire shape for resource projections on EVERY surface:
// content detail, feed, search, comment, chat message attachment, chat room
// list. Before this type existed the chat module and the content module each
// owned a private envelope whose payloads disagreed (price scalar vs money
// object, payload-level can_interact vs envelope-level capabilities,
// image_url vs media[], flat seller vs SellerCard). Two envelopes for one
// resource = dual authority. Both are being killed in favor of this type.
//
// Wire contract (strict, state-specific — see ResourceProjection.Validate):
//
//	LIVE:      {state, resource_type, resource_id,
//	            viewer_capabilities, <payload>}
//	TOMBSTONE: {state, resource_type, resource_id, viewer_capabilities}
//
// Decisions locked during convergence:
//   - resource_id is ALWAYS present (content contract; a tombstone still has
//     to be identifiable for dedup/audit — chat's former ID omission died).
//   - navigation target is CLIENT-owned: the envelope carries identity
//     (resource_type + resource_id), never a route. The client derives the
//     internal route from that identity.
//   - viewer_capabilities is ENVELOPE-level; the former commerce_actions
//     viewer capability matrix was purged — product attributes (e.g. the
//     for_sale `negotiation_enabled` flag) live on the payload.
//   - price is a money object {amount, currency} (chat's "canonical live
//     money envelope"); the content scalar died.
//   - seller is always publiccard.SellerCard (tier-gated public card);
//     chat's flat ForSaleLiveSeller died.
//   - media is always []mediaref.MediaRef plus optional thumbnail_url;
//     chat's singular image_url died.
//   - Display policy: the canonical stream reference cards render the
//     read-only price/total; discovery surfaces keep their own presentation.
//     The envelope carries price on LIVE for all surfaces — rendering is not
//     the envelope's concern.

// ProjectionState is the locked lifecycle state of a canonical projection.
type ProjectionState string

const (
	ProjectionStateLive      ProjectionState = "LIVE"
	ProjectionStateTombstone ProjectionState = "TOMBSTONE"
)

// ProjectionResourceType is the canonical resource vocabulary. It replaces the
// two former per-module enums (content PostResourceOccurrenceResourceType
// and chat ResourceOccurrenceResourceType), whose wire values were identical
// duplicates.
type ProjectionResourceType string

const (
	ProjectionResourceTypeProfile ProjectionResourceType = "profile"
	ProjectionResourceTypePost    ProjectionResourceType = "post"
	ProjectionResourceTypeForSale ProjectionResourceType = "for_sale"
	ProjectionResourceTypeAuction ProjectionResourceType = "auction"
	// ProjectionResourceTypeOrder is a TRANSACTION reference: the order is the
	// authority for identity and business state; the projection is a read-only
	// display envelope assembled from the order row. A conversation surface may
	// carry it as a card, never as order/status authority.
	ProjectionResourceTypeOrder ProjectionResourceType = "order"
)

// IsValid reports whether t is in the canonical vocabulary.
func (t ProjectionResourceType) IsValid() bool {
	switch t {
	case ProjectionResourceTypeProfile, ProjectionResourceTypePost,
		ProjectionResourceTypeForSale, ProjectionResourceTypeAuction,
		ProjectionResourceTypeOrder:
		return true
	default:
		return false
	}
}

// ProjectionViewerCapabilities is the envelope-level viewer truth. It is
// present in BOTH states: in TOMBSTONE it carries the honest
// blocked_by_tombstone=true explanation.
type ProjectionViewerCapabilities struct {
	CanView     bool `json:"can_view"`
	CanInteract bool `json:"can_interact"`
	// CanManage is the canonical Commerce OWNERSHIP capability for the viewer
	// (ViewerCapabilities.Role == "owner", i.e. viewer == product seller),
	// evaluated by the SAME authority that powers the detail wire
	// (EvaluateForSaleViewerCapabilities / EvaluateAuctionViewerCapabilities).
	// It authorizes owner-only management actions; it is NOT Shipping Quote
	// offer eligibility (see CanOfferShippingQuote). Surfaces never derive
	// ownership from a message/bubble sender.
	CanManage bool `json:"can_manage"`
	// CanOfferShippingQuote is the canonical Commerce eligibility for the
	// viewer to offer a private Shipping Quote to the conversation counterpart
	// for THIS resource. It is conversation-scoped: the Chat read path asks the
	// Shipping commerce authority and carries the answer here. Surfaces only
	// render it; they must never derive it from status, winner identity, role or
	// a local snapshot.
	//
	// False is the fail-closed default for every non-chat surface and for any
	// context the Shipping authority did not explicitly approve.
	CanOfferShippingQuote bool `json:"can_offer_shipping_quote"`
	BlockedByTombstone    bool `json:"blocked_by_tombstone"`
}

// LivePrice is the canonical live money envelope {amount, currency}.
type LivePrice struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// LivePriceCurrencyIDR is the single currency of the canonical live money
// envelope — every commerce surface prices in IDR today; the field exists so
// the currency is explicit on the wire instead of implied by convention.
const LivePriceCurrencyIDR = "IDR"

// NestedResourceIndicator captures the depth-1 nested identity (identity only).
type NestedResourceIndicator struct {
	ResourceType ProjectionResourceType `json:"resource_type"`
	ResourceID   uuid.UUID              `json:"resource_id"`
}

// ProfileLivePayload is the LIVE profile payload.
type ProfileLivePayload struct {
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatar_url,omitempty"`
	// StoreName/IsSeller are best-effort: surfaces that cannot source seller
	// identity omit them (absent = unknown, never a fabricated false).
	StoreName *string `json:"store_name,omitempty"`
	IsSeller  bool    `json:"is_seller,omitempty"`
	// Tier is the public seller reputation badge, sourced ONLY through
	// publiccard.GatedSellerTier (flag + both lifecycle axes + basic-tier
	// gates). Nil tier is omitted; producers never compute tier themselves.
	Tier      *string `json:"tier,omitempty"`
	Lifecycle string  `json:"lifecycle"`
	// IsKYCVerified is the canonical public KYC indicator, derived from
	// user_verifications.status == approved. Never the eight-state lifecycle,
	// never a legacy flag.
	IsKYCVerified bool `json:"is_kyc_verified"`
}

// PostLivePayload is the LIVE content payload.
type PostLivePayload struct {
	Caption        *string                  `json:"caption"`
	Media          []mediaref.MediaRef      `json:"media"`
	Lifecycle      string                   `json:"lifecycle"`
	CreatedAt      string                   `json:"created_at"`
	Author         publiccard.UserCard      `json:"author"`
	NestedResource *NestedResourceIndicator `json:"nested_resource,omitempty"`
}

// ForSaleLivePayload is the LIVE For Sale payload.
type ForSaleLivePayload struct {
	Title             string              `json:"title"`
	Media             []mediaref.MediaRef `json:"media"`
	ThumbnailURL      *string             `json:"thumbnail_url,omitempty"`
	Price             LivePrice           `json:"price"`
	Status            string              `json:"status"`
	Visibility        string              `json:"visibility,omitempty"`
	InventoryModel    string              `json:"inventory_model"`
	QuantityAvailable int                 `json:"quantity_available"`
	// NegotiationEnabled is the canonical PRODUCT-LEVEL negotiation attribute:
	// the listing is negotiable, active and in stock. It is viewer-independent
	// (never derived from authentication, seller trust, role or a capability
	// evaluation). Surfaces render it as the informational "Nego" attribute.
	NegotiationEnabled bool                  `json:"negotiation_enabled"`
	Seller             publiccard.SellerCard `json:"seller"`
}

// AuctionLivePayload is the LIVE auction payload.
type AuctionLivePayload struct {
	Title        string              `json:"title"`
	Media        []mediaref.MediaRef `json:"media"`
	ThumbnailURL *string             `json:"thumbnail_url,omitempty"`
	CurrentBid   *int64              `json:"current_bid,omitempty"`
	BuyNowPrice  *int64              `json:"buy_now_price,omitempty"`
	EndAt        string              `json:"end_at"`
	// Lifecycle is the canonical public auction PHASE vocabulary:
	// {scheduled, active, waiting_settlement, ended, cancelled}. It is sourced
	// from auctionentity.Status.PublicPhase() — Commerce owns the value.
	// `lapsed` is not public and coarsens to `cancelled`.
	Lifecycle string `json:"lifecycle"`
	// HasWinner is the minimal outcome discriminator for an `ended` phase
	// (ended+winner vs ended+no-winner). Sourced from the canonical winner
	// authority (Auction.WinnerID()). Conversation reads it; it never derives
	// the outcome itself. Nil means the producer did not set it.
	//
	// NOTE: a settled Buy Now has NO winner, so has_winner alone cannot tell a
	// Buy Now sale apart from an ended-without-sale run — read SettlementMethod
	// for that ("sold" = ended AND SettlementMethod != nil).
	HasWinner *bool `json:"has_winner,omitempty"`
	// SettlementMethod is the canonical outcome authority: 'bid_win' |
	// 'buy_now' | absent (no committed settlement). Sourced from
	// Auction.SettlementMethod. A non-nil value on an `ended` phase means the
	// auction was SOLD (including Buy Now, which carries no winner).
	SettlementMethod *string               `json:"settlement_method,omitempty"`
	Seller           publiccard.SellerCard `json:"seller"`
}

// OrderLivePayload is the LIVE order-context payload.
//
// AUTHORITY: every field is a verbatim read of the canonical order row. The
// conversation renders it; it never derives lifecycle, totals or media.
type OrderLivePayload struct {
	OrderNumber  string    `json:"order_number"`
	ThumbnailURL *string   `json:"thumbnail_url,omitempty"`
	Total        LivePrice `json:"total"`
}

// ResourceProjection is the sealed canonical projection envelope.
type ResourceProjection struct {
	State        ProjectionState
	ResourceType ProjectionResourceType
	ResourceID   uuid.UUID

	ViewerCapabilities ProjectionViewerCapabilities

	Profile *ProfileLivePayload
	Post    *PostLivePayload
	ForSale *ForSaleLivePayload
	Auction *AuctionLivePayload
	Order   *OrderLivePayload
}

// NewLiveResourceProjection builds a LIVE envelope and validates it.
func NewLiveResourceProjection(
	rt ProjectionResourceType,
	id uuid.UUID,
	payload any,
	caps ProjectionViewerCapabilities,
) (ResourceProjection, error) {
	p := ResourceProjection{
		State:              ProjectionStateLive,
		ResourceType:       rt,
		ResourceID:         id,
		ViewerCapabilities: caps,
	}
	switch v := payload.(type) {
	case ProfileLivePayload:
		p.Profile = &v
	case *ProfileLivePayload:
		p.Profile = v
	case PostLivePayload:
		p.Post = &v
	case *PostLivePayload:
		p.Post = v
	case ForSaleLivePayload:
		p.ForSale = &v
	case *ForSaleLivePayload:
		p.ForSale = v
	case AuctionLivePayload:
		p.Auction = &v
	case *AuctionLivePayload:
		p.Auction = v
	case OrderLivePayload:
		p.Order = &v
	case *OrderLivePayload:
		p.Order = v
	default:
		return ResourceProjection{}, fmt.Errorf("shared: unsupported payload type %T", payload)
	}
	if err := p.Validate(); err != nil {
		return ResourceProjection{}, err
	}
	return p, nil
}

// NewTombstoneResourceProjection builds a TOMBSTONE envelope. The resource ID
// is preserved (canonical contract — identity survives death for dedup/audit);
// any payload is forbidden.
func NewTombstoneResourceProjection(rt ProjectionResourceType, id uuid.UUID) (ResourceProjection, error) {
	p := ResourceProjection{
		State:              ProjectionStateTombstone,
		ResourceType:       rt,
		ResourceID:         id,
		ViewerCapabilities: ProjectionViewerCapabilities{BlockedByTombstone: true},
	}
	if err := p.Validate(); err != nil {
		return ResourceProjection{}, err
	}
	return p, nil
}

// Validate enforces the canonical contract.
func (p ResourceProjection) Validate() error {
	if p.State != ProjectionStateLive && p.State != ProjectionStateTombstone {
		return fmt.Errorf("shared: invalid projection state %q", p.State)
	}
	if !p.ResourceType.IsValid() {
		return fmt.Errorf("shared: invalid resource type %q", p.ResourceType)
	}
	if p.ResourceID == uuid.Nil {
		return fmt.Errorf("shared: %s projection requires resource id", p.State)
	}

	payloadCount := 0
	for _, set := range []bool{
		p.Profile != nil, p.Post != nil, p.ForSale != nil, p.Auction != nil, p.Order != nil,
	} {
		if set {
			payloadCount++
		}
	}

	switch p.State {
	case ProjectionStateLive:
		if payloadCount != 1 {
			return fmt.Errorf("shared: LIVE projection requires exactly one payload")
		}
		caps := p.ViewerCapabilities
		if !caps.CanView {
			return fmt.Errorf("shared: LIVE projection requires can_view=true")
		}
		if caps.BlockedByTombstone {
			return fmt.Errorf("shared: LIVE projection requires blocked_by_tombstone=false")
		}
		switch p.ResourceType {
		case ProjectionResourceTypeProfile:
			if p.Profile == nil {
				return fmt.Errorf("shared: LIVE profile projection requires profile payload")
			}
			if caps.CanInteract {
				return fmt.Errorf("shared: LIVE profile projection requires can_interact=false")
			}
		case ProjectionResourceTypePost:
			if p.Post == nil {
				return fmt.Errorf("shared: LIVE content projection requires content payload")
			}
			if caps.CanInteract {
				return fmt.Errorf("shared: LIVE content projection requires can_interact=false")
			}
		case ProjectionResourceTypeForSale:
			if p.ForSale == nil {
				return fmt.Errorf("shared: LIVE for_sale projection requires for_sale payload")
			}
		case ProjectionResourceTypeAuction:
			if p.Auction == nil {
				return fmt.Errorf("shared: LIVE auction projection requires auction payload")
			}
		case ProjectionResourceTypeOrder:
			if p.Order == nil {
				return fmt.Errorf("shared: LIVE order projection requires order payload")
			}
		}
	case ProjectionStateTombstone:
		if payloadCount != 0 {
			return fmt.Errorf("shared: TOMBSTONE projection forbids payloads")
		}
		caps := p.ViewerCapabilities
		if caps.CanView || caps.CanInteract || caps.CanOfferShippingQuote || !caps.BlockedByTombstone {
			return fmt.Errorf("shared: TOMBSTONE projection requires can_view=false, can_interact=false, blocked_by_tombstone=true")
		}
	}
	return nil
}

// MarshalJSON emits the strict state-specific envelope.
func (p ResourceProjection) MarshalJSON() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}

	switch p.State {
	case ProjectionStateLive:
		aux := struct {
			State              string                       `json:"state"`
			ResourceType       string                       `json:"resource_type"`
			ResourceID         string                       `json:"resource_id"`
			ViewerCapabilities ProjectionViewerCapabilities `json:"viewer_capabilities"`
			Profile            *ProfileLivePayload          `json:"profile,omitempty"`
			Post               *PostLivePayload             `json:"post,omitempty"`
			ForSale            *ForSaleLivePayload          `json:"for_sale,omitempty"`
			Auction            *AuctionLivePayload          `json:"auction,omitempty"`
			Order              *OrderLivePayload            `json:"order,omitempty"`
		}{
			State:              string(p.State),
			ResourceType:       string(p.ResourceType),
			ResourceID:         p.ResourceID.String(),
			ViewerCapabilities: p.ViewerCapabilities,
			Profile:            p.Profile,
			Post:               p.Post,
			ForSale:            p.ForSale,
			Auction:            p.Auction,
			Order:              p.Order,
		}
		return json.Marshal(aux)
	case ProjectionStateTombstone:
		aux := struct {
			State              string                       `json:"state"`
			ResourceType       string                       `json:"resource_type"`
			ResourceID         string                       `json:"resource_id"`
			ViewerCapabilities ProjectionViewerCapabilities `json:"viewer_capabilities"`
		}{
			State:              string(p.State),
			ResourceType:       string(p.ResourceType),
			ResourceID:         p.ResourceID.String(),
			ViewerCapabilities: p.ViewerCapabilities,
		}
		return json.Marshal(aux)
	default:
		return nil, fmt.Errorf("shared: unreachable projection state %q", p.State)
	}
}
