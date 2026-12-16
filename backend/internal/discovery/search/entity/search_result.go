package entity

import (
	"time"

	"github.com/google/uuid"
	productentity "github.com/hishumi/backend/internal/commerce/product/entity"
)

// ForSalePreview represents a simplified forSale for search results.
//
// PHASE 5 STAGE 1 — SELLER/FARM CONTRACT CONVERGENCE (additive):
//   - SellerUsername  ← user_profiles.username (NEVER store_name)
//   - SellerFarmName  ← seller_profiles.store_name (NEVER username)
//   - SellerAvatarURL ← user_profiles.avatar_url
type ForSalePreview struct {
	ID          uuid.UUID
	Title       string
	Description string
	Variety     string
	Price       int64
	MediaURLs   []productentity.ProductMedia
	SellerID    uuid.UUID
	CreatedAt   time.Time

	// Phase 5 Stage 1 additive seller convergence fields.
	SellerUsername  string // user_profiles.username
	SellerFarmName  string // seller_profiles.store_name
	SellerAvatarURL string // user_profiles.avatar_url

	// Expired-seller visibility — raw user/subscription truth for the
	// forSale's seller. Carried INSIDE the service boundary only; the
	// search handler coarsens via viewercontext.CoarsenLifecycle /
	// CoarsenSellerTrust before emitting the SellerCard. Empty
	// SellerSubscriptionStatus means the seller has no subscription row
	// (treated as "unavailable" by CoarsenSellerTrust).
	SellerAccountStatus      string
	SellerIsDeleted          bool
	SellerSubscriptionStatus string
	SellerIsKYCVerified      bool

	// Owner-approved search location projection: denormalized from the
	// seller's primary address (addresses.province_id / city_id). NULL
	// when the seller has no valid primary address — the listing is
	// excluded from Search until the seller adds one.
	ProvinceID *string
	CityID     *string

	// Canonical commerce card data (needed so Search renders the SAME
	// ForSaleCard as Marketplace). These are loaded from the same
	// for_sales/products rows the browse surface reads — never synthesized.
	QuantityAvailable  int
	InventoryModel     string
	NegotiationEnabled bool
	Status             string
	UpdatedAt          time.Time
	SizeCm             *int
	AgeMonths          *int
	Gender             *string
	Breeder            *string
	Bloodline          *string
	Certificates       []string
	PreparationTime    *string
}

// PostPreview represents a simplified content for search results.
//
// Author identity fields are sourced from user_profiles (the canonical
// public identity binding). PRIVACY: full_name is KYC/private and is
// not projected here.
// users.email is NEVER used as a public author field per
// viewer-context-contract.md §4.1.
//
// MEDIA AUTHORITY: MediaURLs carries the PERSISTED post_media.media_url
// references loaded by SearchPost. They are storage references, never read
// URLs. The delivery projection resolves them through the shared mediaresolve
// authority (search_projection_adapter.go) before they reach the wire — this
// layer must never resolve, rewrite, or type-infer media.
//
// MediaTypes is the persisted post_media.media_type (image|video) aligned 1:1
// with MediaURLs by the SAME ordering. It is the authoritative type — the
// delivery projection uses it to pick a SAFE thumbnail (image variant or video
// poster), never a raw video reference, and never by inferring from a suffix.
type PostPreview struct {
	ID         uuid.UUID
	AuthorID   uuid.UUID
	Type       string
	Caption    string
	MediaURLs  []string
	MediaTypes []string
	// MediaThumbnails / MediaStatuses are the PERSISTED display derivative and
	// lifecycle, aligned 1:1 with MediaURLs. The delivery projection uses them
	// through commerceshared.DisplayThumbnailURL — never a synthesized variant.
	MediaThumbnails     []string
	MediaStatuses       []string
	CreatedAt           time.Time
	AuthorUsername      string  // user_profiles.username, '' when profile row absent
	AuthorAvatarURL     *string // user_profiles.avatar_url, nil when not set
	AuthorIsKYCVerified bool    // user_verifications.status == approved
}

// UserPreview represents a simplified user for search results.
type UserPreview struct {
	ID                      uuid.UUID
	Username                string
	AvatarURL               *string
	IsFollowedByCurrentUser bool // true when the authenticated viewer follows this user
	IsKYCVerified           bool // user_verifications.status == approved
}

// AuctionPreview represents a simplified auction for search results.
// AUCTION SEARCH ELIGIBILITY (owner decision):
// Only auctions with status scheduled or active are searchable.
// Ended auctions are NOT discoverable via search.
// Cancelled and lapsed auctions are also excluded.
//
// PHASE 5 STAGE 1 — SELLER/FARM CONTRACT CONVERGENCE (additive):
//   - SellerUsername  ← user_profiles.username (NEVER store_name)
//   - SellerFarmName  ← seller_profiles.store_name (NEVER username)
//   - SellerAvatarURL ← user_profiles.avatar_url
type AuctionPreview struct {
	ID          uuid.UUID
	SellerID    uuid.UUID
	ProductID   uuid.UUID
	Title       string
	Description string
	StartPrice  int64
	CurrentBid  *int64
	BuyNowPrice *int64
	StartAt     time.Time
	EndAt       time.Time
	Status      string // public phase: "scheduled" or "active" only
	// MediaURLs carries the ordered PERSISTED product media (canonical
	// products.media_urls objects). The delivery projection resolves the card
	// thumbnail through the shared commerce card resolver — this layer never
	// flattens media to a bare URL.
	MediaURLs []productentity.ProductMedia
	BidCount  int // Number of bids (for sorting)
	CreatedAt time.Time

	// Phase 5 Stage 1 additive seller convergence fields.
	SellerUsername  string // user_profiles.username (canonical public identity)
	SellerFarmName  string // seller_profiles.store_name (business display)
	SellerAvatarURL string // user_profiles.avatar_url

	// Expired-seller visibility — raw user/subscription truth for the
	// auction's seller. Carried INSIDE the service boundary only; the
	// search handler coarsens before emitting the SellerCard.
	SellerAccountStatus      string
	SellerIsDeleted          bool
	SellerSubscriptionStatus string
	SellerIsKYCVerified      bool

	// Owner-approved search location projection: denormalized from the
	// seller's primary address. NULL when seller has no valid primary
	// address — the auction is excluded from Search.
	ProvinceID *string
	CityID     *string

	// Canonical commerce card data (needed so Search renders the SAME
	// AuctionCard as Marketplace). Loaded from the same auctions/products
	// rows the browse surface reads — never synthesized.
	Variety         string
	BidIncrement    int64
	UpdatedAt       time.Time
	SizeCm          *int
	AgeMonths       *int
	Gender          *string
	Breeder         *string
	Bloodline       *string
	Certificates    []string
	PreparationTime *string
}

// SearchFilters represents common search filters.
//
// MinPrice/MaxPrice are optional inclusive bounds consumed ONLY by the
// Auction search path (Current Bid — auctions.current_bid). Content and
// Users ignore them; nil means "no bound" and is never coerced to zero.
// Auctions with current_bid IS NULL have no Bid Saat Ini and therefore
// do not match when a price bound is present (no Start Price fallback).
type SearchFilters struct {
	Query    string
	Limit    int
	Offset   int
	SortBy   string // "relevance", "created_at"
	SortDir  string // "asc", "desc"
	MinPrice *int64 // inclusive lower bound on current_bid; nil = no bound
	MaxPrice *int64 // inclusive upper bound on current_bid; nil = no bound
	// Varieties is the optional exact-match variety filter (OR within the
	// field) on the resolved variety display name (master display_name or
	// custom text) — the ES keyword field variety_name. Empty = no filter.
	Varieties []string

	// Koi attribute filters. Ranges exclude NULL values when a bound is
	// present (SQL NULL comparison is never true). Exact filters use OR
	// within a field; different fields are ANDed.
	MinSizeCm       *int
	MaxSizeCm       *int
	MinAgeMonths    *int
	MaxAgeMonths    *int
	Genders         []string
	Breeders        []string
	Bloodlines      []string
	HasCertificates *bool

	// Auction-only filters.
	HasBuyNow         *bool // auctions.buy_now_price IS NOT NULL
	EndingWithinHours *int  // 24 / 72 / 168 hours from NOW(); nil = no window

	// Optional location filter: exact-match on the denormalized seller
	// primary address codes (for_sales.province_id / auctions.province_id).
	// Nil = no location filter. Consumed by Auction and For Sale search.
	LocationProvinceID *string
	LocationCityID     *string
}

// ForSaleCursor is the canonical keyset cursor for For Sale search: the
// (score, created_at, id) triple of the last raw row examined on the
// previous page. Ordering is relevance-first (_score desc) with recency
// and id tie-breaks (created_at desc, id desc), so the keyset predicate
// is a strict tuple comparison — ties can never skip or repeat rows
// across pages. The same triple doubles as the Elasticsearch search_after
// boundary. Wire form is opaque: "<score>|<RFC3339Nano created_at>|<uuid>".
type ForSaleCursor struct {
	Score     float64
	CreatedAt time.Time
	ID        uuid.UUID
}

// ForSaleCandidate is one Elasticsearch search hit for For Sale: the
// relevance score plus the indexed created_at at full precision, enough
// to continue the ranked keyset.
type ForSaleCandidate struct {
	Score     float64
	ID        uuid.UUID
	CreatedAt time.Time
}

// ForSaleSearchFilters is the canonical filter set for For Sale search.
// The surface is deliberately narrow: query + limit + keyset cursor +
// optional inclusive price bounds on the canonical listing price
// (for_sales.price_per_unit). Ordering is relevance-ranked (exact and
// whole-token above prefix above infix) with recency and id tie-breaks;
// there is no sort or facet surface. Nil MinPrice/MaxPrice means "no
// bound" and is never coerced to zero.
type ForSaleSearchFilters struct {
	Query    string
	Limit    int
	Cursor   *ForSaleCursor
	MinPrice *int64 // inclusive lower bound on price_per_unit; nil = no bound
	MaxPrice *int64 // inclusive upper bound on price_per_unit; nil = no bound
	// Varieties is the optional exact-match variety filter (OR within the
	// field) on the resolved variety display name (master display_name or
	// custom text) — the ES keyword field variety_name. Empty = no filter.
	Varieties []string

	// Koi attribute filters. Ranges exclude NULL values when a bound is
	// present. Exact filters use OR within a field; fields are ANDed.
	MinSizeCm       *int
	MaxSizeCm       *int
	MinAgeMonths    *int
	MaxAgeMonths    *int
	Genders         []string
	Breeders        []string
	Bloodlines      []string
	HasCertificates *bool

	// For Sale-only: canonical for_sales.negotiation_enabled flag.
	NegotiationEnabled *bool

	// Optional location filter: exact-match on for_sales.province_id /
	// for_sales.city_id. Nil = no location filter.
	LocationProvinceID *string
	LocationCityID     *string
}
