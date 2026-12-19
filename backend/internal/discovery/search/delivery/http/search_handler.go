package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	searchApp "github.com/hishumi/backend/internal/discovery/search/application"
	"github.com/hishumi/backend/internal/discovery/search/entity"
	"github.com/hishumi/backend/internal/governance/evaluator"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/pkg/blockcheck"
	"github.com/hishumi/backend/internal/pkg/sellerdisplay"
	"github.com/hishumi/backend/internal/platform/response"
	graphquery "github.com/hishumi/backend/internal/social/graph/query"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	postquery "github.com/hishumi/backend/internal/social/post/query"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// SearchHandler handles HTTP requests for search operations.
type SearchHandler struct {
	searchService *searchApp.SearchService
	db            *db.DB
	log           *zap.Logger

	// searchContentShadowRunner is the shadow telemetry seam for
	// /search/posts. Observability-only; never determines business enforcement.
	searchPostShadowRunner *evaluator.SearchPostShadowRunner

	// P3B — Optional promotion injector. When non-nil, appends a
	// promoted_items sidecar to forSale and auction search responses.
	// Nil disables injection entirely.
	promotionInjector *SearchPromotionInjector
	identityQuery     identityquery.Reader
	postQuery         postquery.Reader
	graphQuery        graphquery.Reader
}

// SetIdentityQuery wires the Identity owner query contract used to resolve
// viewer geography and viewer/author lifecycle facts. It is required for
// viewer-context overlay hydration; no direct users SQL is issued by Search.
func (h *SearchHandler) SetIdentityQuery(reader identityquery.Reader) {
	h.identityQuery = reader
}

// SetPostQuery wires the Social/Post owner query contract used to resolve
// post moderation facts (is_hidden) without direct posts SQL.
func (h *SearchHandler) SetPostQuery(reader postquery.Reader) {
	h.postQuery = reader
}

// SetGraphQuery wires the Social/Graph owner query contract used to resolve
// bidirectional block relationship facts without direct user_blocks SQL.
func (h *SearchHandler) SetGraphQuery(reader graphquery.Reader) {
	h.graphQuery = reader
}

// NewSearchHandler creates a new SearchHandler. /search/posts
// enforcement is unconditional. shadowRunner is observability-only.
func NewSearchHandler(
	searchService *searchApp.SearchService,
	database *db.DB,
	log *zap.Logger,
	searchPostShadowRunner *evaluator.SearchPostShadowRunner,
	promotionInjector *SearchPromotionInjector,
) *SearchHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &SearchHandler{
		searchService:          searchService,
		db:                     database,
		log:                    log,
		searchPostShadowRunner: searchPostShadowRunner,
		promotionInjector:      promotionInjector,
	}
}

// ============================================================================
// FOR SALE SEARCH
// ============================================================================

// SearchForSalesRequest holds query parameters for the canonical For Sale
// search. Deliberately narrow: query + limit + opaque keyset cursor +
// optional inclusive price bounds. There is no sort or facet surface on
// this endpoint. min_price/max_price are nil when absent (never zero).
type SearchForSalesRequest struct {
	Query              string   `form:"q" binding:"required"`
	Limit              int      `form:"limit" binding:"omitempty,min=1,max=50"`
	Cursor             string   `form:"cursor" binding:"omitempty"`
	MinPrice           *int64   `form:"min_price" binding:"omitempty,min=0"`
	MaxPrice           *int64   `form:"max_price" binding:"omitempty,min=0"`
	Varieties          []string `form:"variety"`
	MinSizeCm          *int     `form:"min_size_cm" binding:"omitempty,min=0"`
	MaxSizeCm          *int     `form:"max_size_cm" binding:"omitempty,min=0"`
	MinAgeMonths       *int     `form:"min_age_months" binding:"omitempty,min=0"`
	MaxAgeMonths       *int     `form:"max_age_months" binding:"omitempty,min=0"`
	Genders            []string `form:"gender"`
	Breeders           []string `form:"breeder"`
	Bloodlines         []string `form:"bloodline"`
	HasCertificates    *bool    `form:"has_certificates"`
	NegotiationEnabled *bool    `form:"negotiation_enabled"`
	LocationProvinceID *string  `form:"province_id" binding:"omitempty"`
	LocationCityID     *string  `form:"city_id" binding:"omitempty"`
}

// parseForSaleSearchCursor decodes the opaque wire cursor produced by this
// handler: "<score>|<RFC3339Nano created_at>|<uuid>". Malformed cursors
// (including pre-relevance 2-part cursors, which cannot resume a
// score-ordered keyset) are a client error, never a silent reset to page
// one.
func parseForSaleSearchCursor(raw string) (*entity.ForSaleCursor, error) {
	parts := strings.Split(raw, "|")
	if len(parts) != 3 {
		return nil, fmt.Errorf("cursor must be score|created_at|id")
	}
	score, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return nil, fmt.Errorf("cursor score: %w", err)
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[1])
	if err != nil {
		return nil, fmt.Errorf("cursor created_at: %w", err)
	}
	id, err := uuid.Parse(parts[2])
	if err != nil {
		return nil, fmt.Errorf("cursor id: %w", err)
	}
	return &entity.ForSaleCursor{Score: score, CreatedAt: createdAt, ID: id}, nil
}

// SearchForSales handles GET /api/v1/search/for-sale?q=
//
// CANONICAL FOR SALE SEARCH AUTHORITY — this discovery handler is the only
// implementation behind the public route. Text matching runs on the
// Elasticsearch For Sale index (tiered: whole-token, prefix, n-gram
// infix); ordering is relevance-ranked with recency/id tie-breaks, and
// the (score, created_at, id) keyset cursor keeps pagination exact.
// PostgreSQL re-validates eligibility and hydrates every display field.
// Response contract (consumed by mobile ForSaleSearchResponseDto):
//
//	{ for_sales: [...], next_cursor: string|null, has_more: bool,
//	  promoted_items?: [...] }
//
// Organic rows carry the canonical seller projection (identity scalars +
// dual lifecycle axes on the nested for_sale PublicCard). The promoted
// sidecar is produced by the canonical SearchPromotionInjector — viewer-
// bound, deduped against the organic page, never mixed into organic
// ranking. Engine failures answer 503 SEARCH_UNAVAILABLE — never an SQL
// fallback.
func (h *SearchHandler) SearchForSales(c *gin.Context) {
	ctx := c.Request.Context()

	var req SearchForSalesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if req.MinPrice != nil && req.MaxPrice != nil && *req.MinPrice > *req.MaxPrice {
		response.BadRequest(c, "Invalid request")
		return
	}
	if !validRange(req.MinSizeCm, req.MaxSizeCm) || !validRange(req.MinAgeMonths, req.MaxAgeMonths) {
		response.BadRequest(c, "Invalid request")
		return
	}

	filters := entity.ForSaleSearchFilters{
		Query:              req.Query,
		Limit:              req.Limit,
		MinPrice:           req.MinPrice,
		MaxPrice:           req.MaxPrice,
		Varieties:          normalizeFilterValues(req.Varieties),
		MinSizeCm:          req.MinSizeCm,
		MaxSizeCm:          req.MaxSizeCm,
		MinAgeMonths:       req.MinAgeMonths,
		MaxAgeMonths:       req.MaxAgeMonths,
		Genders:            normalizeFilterValues(req.Genders),
		Breeders:           normalizeFilterValues(req.Breeders),
		Bloodlines:         normalizeFilterValues(req.Bloodlines),
		HasCertificates:    req.HasCertificates,
		NegotiationEnabled: req.NegotiationEnabled,
		LocationProvinceID: req.LocationProvinceID,
		LocationCityID:     req.LocationCityID,
	}
	if req.Cursor != "" {
		cursor, err := parseForSaleSearchCursor(req.Cursor)
		if err != nil {
			response.BadRequest(c, "Invalid cursor format")
			return
		}
		filters.Cursor = cursor
	}

	// Extract viewer ID for block filtering and promoted delivery binding.
	var viewerID uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if id, ok := userIDVal.(uuid.UUID); ok {
			viewerID = id
		}
	}

	var forSales []*entity.ForSalePreview
	var nextCursor *entity.ForSaleCursor

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		forSales, nextCursor, err = h.searchService.SearchForSales(ctx, tx, filters)
		if err != nil {
			return err
		}

		// Block enforcement: remove forSales from blocked sellers. The
		// keyset cursor was computed by the repository from the RAW page,
		// so a block-shortened page never skips eligible rows downstream.
		if viewerID != uuid.Nil && len(forSales) > 0 {
			sellerIDs := make([]uuid.UUID, 0, len(forSales))
			for _, l := range forSales {
				sellerIDs = append(sellerIDs, l.SellerID)
			}
			blockedSet, _ := blockcheck.BlockedSet(ctx, tx, viewerID, sellerIDs)
			if len(blockedSet) > 0 {
				filtered := make([]*entity.ForSalePreview, 0, len(forSales))
				for _, l := range forSales {
					if !blockedSet[l.SellerID] {
						filtered = append(filtered, l)
					}
				}
				forSales = filtered
			}
		}

		return nil
	})

	if err != nil {
		if respondSearchDomainError(c, err) {
			return
		}
		h.log.Error("Failed to search forSales", zap.Error(err))
		response.InternalServerError(c, "Failed to search forSales")
		return
	}

	// P3B — canonical promoted sidecar for For Sale search, geo-aware
	// (primary address). Same injector and delivery-ticket billing path as
	// auction search.
	organicIDs := make([]uuid.UUID, 0, len(forSales))
	organicSellerIDs := make([]uuid.UUID, 0, len(forSales))
	for _, l := range forSales {
		organicIDs = append(organicIDs, l.ID)
		organicSellerIDs = append(organicSellerIDs, l.SellerID)
	}
	geo := viewercontext.ResolveViewerGeography(ctx, h.identityQuery, nil, viewerID)
	promotedSidecar := h.promotionInjector.GetPromotedSidecarWithGeography(ctx, organicIDs, organicSellerIDs, viewerID, geo.CityID, geo.HasPrimary)

	var nextCursorWire *string
	if nextCursor != nil {
		cursor := fmt.Sprintf("%s|%s|%s",
			strconv.FormatFloat(nextCursor.Score, 'g', -1, 64),
			nextCursor.CreatedAt.Format(time.RFC3339Nano),
			nextCursor.ID.String())
		nextCursorWire = &cursor
	}

	responseData := gin.H{
		"for_sales": forSalePreviewsToResponse(forSales),
		"has_more":  nextCursor != nil,
	}
	if nextCursorWire != nil {
		responseData["next_cursor"] = *nextCursorWire
	}
	if len(promotedSidecar) > 0 {
		responseData["promoted_items"] = promotedSidecar
	}
	response.Success(c, responseData)
}

// ============================================================================
// CONTENT SEARCH
// ============================================================================

// SearchPostRequest holds query parameters for content search.
type SearchPostRequest struct {
	Query   string `form:"q" binding:"required"`
	Limit   int    `form:"limit" binding:"omitempty,min=1,max=50"`
	Offset  int    `form:"offset" binding:"omitempty,min=0"`
	SortBy  string `form:"sort" binding:"omitempty,oneof=relevance created_at"`
	SortDir string `form:"sort_dir" binding:"omitempty,oneof=asc desc"`
}

// SearchPost handles GET /api/v1/search/posts?q=
//
// Pattern A — Public Discovery ViewerContext propagation (per
// docs/03-architecture/viewer-context-contract.md §6 and
// docs/05-rollout/search-content-viewercontext-runtime-threading-task-
// design.md):
//
//   - ViewerContext is constructed at the HTTP boundary
//     (constructSearchPostViewerContext): AuthenticatedViewer if
//     user_id is present and resolvable, AnonymousViewer otherwise.
//   - Viewer-side overlays (identity, viewer_lifecycle, capability,
//     moderation) are hydrated at construction time from middleware-
//     resolved values per task-design §6.1.
//   - Target-side overlays (target_lifecycle for per-row author,
//     target_moderation for per-row content, relationship for viewer ×
//     per-row author) are hydrated caller-batched-after-candidate-set
//     per task-design §6.2 — caller hydrates truth, repository does NOT
//     hydrate, evaluator does NOT fetch.
//   - The ViewerContext + TargetContext are held for the request lifetime
//     and discarded after response. The future search shadow seam runtime
//     landing material task (Sequence A second-half per docs/05-rollout/
//     search-shadow-seam-landing-task-design.md §6.4) will consume them
//     to emit per-endpoint divergence / overlay completeness telemetry;
//     this threading task does NOT register telemetry per task-design
//     §7.2.
//   - The legacy gin.H response shape and SQL filter behavior are
//     byte-for-byte preserved per task-design §7.6 / §10.2 / §10.5,
//     EXCEPT for the additive `has_more` field landed in Batch 3E (see
//     searchContentHasMore docstring + the inline contract comment near
//     the response.Success call). The legacy fields (query / contents /
//     total / limit / offset) are unchanged in name, type, and meaning.
func (h *SearchHandler) SearchPost(c *gin.Context) {
	ctx := c.Request.Context()

	var req SearchPostRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	filters := entity.SearchFilters{
		Query:   req.Query,
		Limit:   req.Limit,
		Offset:  req.Offset,
		SortBy:  req.SortBy,
		SortDir: req.SortDir,
	}

	// vc is declared before WithTx so it remains accessible after the
	// transaction closes (shadow runner dispatch + response write).
	var vc *viewercontext.ViewerContext
	var posts []*entity.PostPreview
	var total int
	var targetCtx *viewercontext.TargetContext
	// E9.1 — author lifecycle map built inside WithTx; used after tx closes.
	var authorLifecycleByID map[uuid.UUID]string
	var resourceProjections map[uuid.UUID]*commerceshared.ResourceProjection

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		// Construct canonical Pattern A ViewerContext inside the transaction
		// scope so the lifecycle DB query reuses the existing tx per
		// docs/05-rollout/search-content-viewer-lifecycle-hydration-runtime-
		// task-design.md §5.2 / §5.3.
		vc = constructSearchPostViewerContext(c, tx, h.identityQuery)

		var err error
		posts, total, err = h.searchService.SearchPost(ctx, tx, vc, filters)
		if err != nil {
			return err
		}

		// Caller-batched target-side overlay hydration per task-design
		// §6.2. Hydration runs at the handler boundary; the repository
		// signature remains unchanged per §6.4.
		targetCtx = hydrateSearchPostTargetContext(ctx, tx, h.identityQuery, h.postQuery, posts)

		// Caller-batched viewer × per-row author relationship hydration
		// per task-design §5.4. The hydrated relationship overlay is
		// attached to the ViewerContext via WithRelationship (immutability-
		// preserving copy per viewer-context-contract.md §8.3).
		vc = hydrateSearchPostRelationship(ctx, tx, h.graphQuery, vc, posts)
		// E9.1 — batch-hydrate content author lifecycle inside tx scope.
		authorLifecycleByID = hydratePostAuthorLifecycle(ctx, tx, h.identityQuery, posts)
		resourceProjections = hydrateSearchPostResourceProjections(ctx, tx, vc, posts)

		return nil
	})

	if err != nil {
		h.log.Error("Failed to search content", zap.Error(err))
		response.InternalServerError(c, "Failed to search content")
		return
	}

	// BATCH 3B — Synchronous enforcement pass.
	//
	// Enforcement is unconditional. The helper runs the SAME pure
	// EvaluateSearchPost decision the shadow runner observes; rows
	// adapter.Include=false are dropped, rows with a LifecycleOverride
	// have their card.Lifecycle coarsened. The legacy SQL filter at
	// search_repository_impl.go preserves projection-coupling
	// invariants (hidden/deleted physically absent), so enforcement is
	// strictly further-restrict-only — it cannot recover undershare.
	enforcement := evaluator.EnforceSearchPost(vc, targetCtx, posts)

	// Shadow observability — runner is fire-and-forget telemetry only;
	// never determines the business gate.
	h.searchPostShadowRunner.Run(vc, targetCtx, posts)

	// BATCH 3E — `has_more` pagination hint.
	//
	// Client-facing semantic per /search/posts response contract:
	//
	//   - `total`     : SQL pre-enforcement candidate count. Stable across
	//                   pages for a given query; can be larger than the sum
	//                   of `contents.length` across all pages once enforce
	//                   mode drops rows. NOT a "results available to viewer"
	//                   count.
	//   - `contents`  : post-enforcement visible rows for THIS page.
	//   - `has_more`  : pagination hint derived from the SQL pre-enforcement
	//                   total. True iff the next offset (`offset + limit`)
	//                   would still fall inside `total`. NOT a guarantee
	//                   that the next page contains any visible rows after
	//                   enforcement — clients MUST treat an empty `contents`
	//                   on a subsequent fetch as terminal even when this
	//                   field is true.
	//
	// Rationale for "Option 1" (pre-enforcement-only) over the alternative
	// `has_more = ... AND len(filtered) > 0`: a fully-dropped middle page
	// (every row evaluator-denied) does not imply later pages are also
	// dropped. The pre-enforcement-only form preserves the client's option
	// to keep paginating past such pages; the empty-page-stop rule is
	// applied client-side per the contract above.
	response.Success(c, gin.H{
		"query": req.Query,
		"posts": contentPreviewsToResponseWithProjections(enforcement.Filtered, enforcement.LifecycleOverrides, authorLifecycleByID, resourceProjections),
		// `total` deliberately remains the SQL pre-enforcement count.
		// See Batch 3B "TOTAL COUNT DECISION" — shrinking total to the
		// post-filter page count would break paging semantics for
		// clients that compute next-page offsets from it.
		"total":    total,
		"limit":    req.Limit,
		"offset":   req.Offset,
		"has_more": searchPostHasMore(req.Offset, req.Limit, total),
	})
}

// searchContentHasMore is the pure derivation of the /search/posts
// response `has_more` pagination hint. Pre-enforcement-only form: true
// iff a next offset would still fall inside the SQL candidate `total`.
//
// Returns false when `limit <= 0` (caller did not request pagination)
// regardless of total — emitting `has_more: true` on a no-pagination
// request would invite confused clients to fetch a non-existent page.
func searchPostHasMore(offset, limit, total int) bool {
	if limit <= 0 {
		return false
	}
	if offset < 0 {
		offset = 0
	}
	return offset+limit < total
}

// ============================================================================
// USER SEARCH
// ============================================================================

// SearchUsersRequest holds query parameters for user search.
type SearchUsersRequest struct {
	Query  string `form:"q" binding:"required"`
	Limit  int    `form:"limit" binding:"omitempty,min=1,max=50"`
	Offset int    `form:"offset" binding:"omitempty,min=0"`
}

// respondSearchDomainError maps the canonical search-domain sentinels to
// structured contract errors:
//   - ErrSearchUnavailable → 503 SEARCH_UNAVAILABLE (never an empty 200,
//     never an SQL fallback — Search has one text-matching authority);
//   - ErrQueryTooBroad → 400 QUERY_TOO_BROAD (the exact-eligible-total
//     contract refuses partial answers on over-broad queries).
//
// Returns true when the error was handled.
func respondSearchDomainError(c *gin.Context, err error) bool {
	if errors.Is(err, entity.ErrSearchUnavailable) {
		response.Error(c, http.StatusServiceUnavailable, "SEARCH_UNAVAILABLE", "Search is temporarily unavailable")
		return true
	}
	if errors.Is(err, entity.ErrQueryTooBroad) {
		response.Error(c, http.StatusBadRequest, "QUERY_TOO_BROAD", "Query matches too many accounts; add more characters")
		return true
	}
	return false
}

// SearchUsers handles GET /api/v1/search/users?q=
//
// CANONICAL USER SEARCH AUTHORITY: prefix matching over the Elasticsearch
// Users index (single text-matching engine); PostgreSQL re-validates
// account eligibility for the candidate page before anything reaches the
// wire. Response contract unchanged for consumers:
// { query, users[], total, limit, offset }.
func (h *SearchHandler) SearchUsers(c *gin.Context) {
	ctx := c.Request.Context()

	var req SearchUsersRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	filters := entity.SearchFilters{
		Query:  req.Query,
		Limit:  req.Limit,
		Offset: req.Offset,
	}

	// Extract viewer ID for block filtering
	var viewerID uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if id, ok := userIDVal.(uuid.UUID); ok {
			viewerID = id
		}
	}

	var users []*entity.UserPreview
	var total int

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		users, total, err = h.searchService.SearchUsers(ctx, tx, filters)
		if err != nil {
			return err
		}

		// Block enforcement: remove blocked users from results. The
		// reported total stays the engine's pre-validation candidate
		// count — pagination never treats viewer-scoped blocks as a
		// change in the underlying result set.
		if viewerID != uuid.Nil {
			userIDs := make([]uuid.UUID, 0, len(users))
			for _, u := range users {
				userIDs = append(userIDs, u.ID)
			}
			blockedSet, _ := blockcheck.BlockedSet(ctx, tx, viewerID, userIDs)
			if len(blockedSet) > 0 {
				filtered := make([]*entity.UserPreview, 0, len(users))
				for _, u := range users {
					if !blockedSet[u.ID] {
						filtered = append(filtered, u)
					}
				}
				users = filtered
			}

			// Follow state: batch lookup — one query for all remaining results.
			// Fail-open: if the query fails, IsFollowedByCurrentUser remains false.
			followedSet, _ := followedByViewerSet(ctx, tx, viewerID, users)
			for _, u := range users {
				u.IsFollowedByCurrentUser = followedSet[u.ID]
			}
		}

		return nil
	})

	if err != nil {
		if respondSearchDomainError(c, err) {
			return
		}
		h.log.Error("Failed to search users", zap.Error(err))
		response.InternalServerError(c, "Failed to search users")
		return
	}

	response.Success(c, gin.H{
		"query":  req.Query,
		"users":  userPreviewsToResponse(users),
		"total":  total,
		"limit":  req.Limit,
		"offset": req.Offset,
	})
}

// ============================================================================
// AUCTION SEARCH
// ============================================================================

// SearchAuctionsRequest holds query parameters for auction search.
// min_price/max_price are optional inclusive bounds on Current Bid
// (auctions.current_bid) only — never Start Price or Buy Now.
// nil means "no bound" and is never coerced to zero. Auctions without a
// bid (current_bid IS NULL) do not match when a bound is present.
type SearchAuctionsRequest struct {
	Query              string   `form:"q" binding:"required"`
	Limit              int      `form:"limit" binding:"omitempty,min=1,max=50"`
	Offset             int      `form:"offset" binding:"omitempty,min=0"`
	SortBy             string   `form:"sort" binding:"omitempty,oneof=relevance created_at end_at"`
	SortDir            string   `form:"sort_dir" binding:"omitempty,oneof=asc desc"`
	MinPrice           *int64   `form:"min_price" binding:"omitempty,min=0"`
	MaxPrice           *int64   `form:"max_price" binding:"omitempty,min=0"`
	Varieties          []string `form:"variety"`
	MinSizeCm          *int     `form:"min_size_cm" binding:"omitempty,min=0"`
	MaxSizeCm          *int     `form:"max_size_cm" binding:"omitempty,min=0"`
	MinAgeMonths       *int     `form:"min_age_months" binding:"omitempty,min=0"`
	MaxAgeMonths       *int     `form:"max_age_months" binding:"omitempty,min=0"`
	Genders            []string `form:"gender"`
	Breeders           []string `form:"breeder"`
	Bloodlines         []string `form:"bloodline"`
	HasCertificates    *bool    `form:"has_certificates"`
	HasBuyNow          *bool    `form:"has_buy_now"`
	EndingWithinHours  *int     `form:"ending_within_hours" binding:"omitempty,oneof=24 72 168"`
	LocationProvinceID *string  `form:"province_id" binding:"omitempty"`
	LocationCityID     *string  `form:"city_id" binding:"omitempty"`
}

// SearchAuctions handles GET /api/v1/search/auctions?q=
//
// CANONICAL AUCTION SEARCH AUTHORITY: tiered matching (whole-token,
// prefix, n-gram infix) over the Elasticsearch Auction index (single
// text-matching engine, NO SQL fallback); PostgreSQL re-validates
// public status, seller lifecycle and market authority for the
// candidate set before anything reaches the wire. Engine failures
// answer 503 SEARCH_UNAVAILABLE via respondSearchDomainError — never an
// empty 200. Response contract unchanged for consumers:
// { query, auctions[], total, limit, offset, promoted_items? }.
// Sort options: relevance (_score + deterministic tie-breakers),
// created_at, end_at. Eligible statuses: scheduled, active only.
func (h *SearchHandler) SearchAuctions(c *gin.Context) {
	ctx := c.Request.Context()

	var req SearchAuctionsRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}
	if req.MinPrice != nil && req.MaxPrice != nil && *req.MinPrice > *req.MaxPrice {
		response.BadRequest(c, "Invalid request")
		return
	}
	if !validRange(req.MinSizeCm, req.MaxSizeCm) || !validRange(req.MinAgeMonths, req.MaxAgeMonths) {
		response.BadRequest(c, "Invalid request")
		return
	}

	filters := entity.SearchFilters{
		Query:              req.Query,
		Limit:              req.Limit,
		Offset:             req.Offset,
		SortBy:             req.SortBy,
		SortDir:            req.SortDir,
		MinPrice:           req.MinPrice,
		MaxPrice:           req.MaxPrice,
		Varieties:          normalizeFilterValues(req.Varieties),
		MinSizeCm:          req.MinSizeCm,
		MaxSizeCm:          req.MaxSizeCm,
		MinAgeMonths:       req.MinAgeMonths,
		MaxAgeMonths:       req.MaxAgeMonths,
		Genders:            normalizeFilterValues(req.Genders),
		Breeders:           normalizeFilterValues(req.Breeders),
		Bloodlines:         normalizeFilterValues(req.Bloodlines),
		HasCertificates:    req.HasCertificates,
		HasBuyNow:          req.HasBuyNow,
		EndingWithinHours:  req.EndingWithinHours,
		LocationProvinceID: req.LocationProvinceID,
		LocationCityID:     req.LocationCityID,
	}

	// Extract viewer ID for block filtering
	var viewerID uuid.UUID
	if userIDVal, exists := c.Get("user_id"); exists {
		if id, ok := userIDVal.(uuid.UUID); ok {
			viewerID = id
		}
	}

	var auctions []*entity.AuctionPreview
	var total int
	// E8.1 — Seller user-identity lifecycle batched inside the same tx.
	var sellerLifecycle map[uuid.UUID]string

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		auctions, total, err = h.searchService.SearchAuctions(ctx, tx, filters)
		if err != nil {
			return err
		}

		// Block enforcement: remove auctions from blocked sellers
		if viewerID != uuid.Nil {
			sellerIDs := make([]uuid.UUID, 0, len(auctions))
			for _, a := range auctions {
				sellerIDs = append(sellerIDs, a.SellerID)
			}
			blockedSet, _ := blockcheck.BlockedSet(ctx, tx, viewerID, sellerIDs)
			if len(blockedSet) > 0 {
				filtered := make([]*entity.AuctionPreview, 0, len(auctions))
				for _, a := range auctions {
					if !blockedSet[a.SellerID] {
						filtered = append(filtered, a)
					}
				}
				auctions = filtered
				// `total` stays the repository's exact eligible match count
				// (pre-block), mirroring SearchUsers. Viewer-scoped blocks
				// must never rewrite the pagination authority: shrinking it
				// to this page's length would make the client's offset walk
				// stop early on a viewer-scoped filter that the next page
				// does not necessarily share.
			}
		}

		sellerLifecycle = hydrateSellerUserLifecycleFromAuctions(ctx, tx, auctions)
		return nil
	})

	if err != nil {
		if respondSearchDomainError(c, err) {
			return
		}
		h.log.Error("Failed to search auctions", zap.Error(err))
		response.InternalServerError(c, "Failed to search auctions")
		return
	}

	// P3B — Build promoted sidecar for auction search — geo-aware.
	organicAuctionIDs := make([]uuid.UUID, 0, len(auctions))
	organicAuctionSellerIDs := make([]uuid.UUID, 0, len(auctions))
	for _, a := range auctions {
		organicAuctionIDs = append(organicAuctionIDs, a.ID)
		organicAuctionSellerIDs = append(organicAuctionSellerIDs, a.SellerID)
	}
	geo2 := viewercontext.ResolveViewerGeography(ctx, h.identityQuery, nil, viewerID)
	auctionPromotedSidecar := h.promotionInjector.GetPromotedSidecarWithGeography(ctx, organicAuctionIDs, organicAuctionSellerIDs, viewerID, geo2.CityID, geo2.HasPrimary)

	auctionResponseData := gin.H{
		"query":    req.Query,
		"auctions": auctionPreviewsToResponse(auctions, sellerLifecycle),
		"total":    total,
		"limit":    req.Limit,
		"offset":   req.Offset,
	}
	if len(auctionPromotedSidecar) > 0 {
		auctionResponseData["promoted_items"] = auctionPromotedSidecar
	}
	response.Success(c, auctionResponseData)
}

// ============================================================================
// SEARCH HISTORY
// ============================================================================

// GetSearchHistory handles GET /api/v1/search/history
func (h *SearchHandler) GetSearchHistory(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	limit := 20
	if l := c.Query("limit"); l != "" {
		if parsedLimit := parseIntOrDefault(l, 20); parsedLimit > 0 && parsedLimit <= 50 {
			limit = parsedLimit
		}
	}

	var history []*entity.SearchHistory
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		history, err = h.searchService.GetSearchHistory(ctx, tx, userID, limit)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get search history", zap.Error(err))
		response.InternalServerError(c, "Failed to get search history")
		return
	}

	response.Success(c, gin.H{
		"history": searchHistoryToResponse(history),
	})
}

// AddSearchHistoryRequest holds request body for adding search history.
type AddSearchHistoryRequest struct {
	Query string `json:"query" binding:"required"`
}

// AddSearchHistory handles POST /api/v1/search/history
func (h *SearchHandler) AddSearchHistory(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	var req AddSearchHistoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.searchService.RecordSearch(ctx, tx, userID, req.Query)
	})

	if err != nil {
		h.log.Error("Failed to add search history", zap.Error(err))
		response.InternalServerError(c, "Failed to add search history")
		return
	}

	response.Success(c, gin.H{
		"message": "Search history added",
	})
}

// ClearSearchHistory handles DELETE /api/v1/search/history
func (h *SearchHandler) ClearSearchHistory(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.searchService.ClearSearchHistory(ctx, tx, userID)
	})

	if err != nil {
		h.log.Error("Failed to clear search history", zap.Error(err))
		response.InternalServerError(c, "Failed to clear search history")
		return
	}

	response.Success(c, gin.H{
		"message": "Search history cleared",
	})
}

// DeleteSearchHistory handles DELETE /api/v1/search/history/:id
func (h *SearchHandler) DeleteSearchHistory(c *gin.Context) {
	ctx := c.Request.Context()

	userIDVal, exists := c.Get("user_id")
	if !exists {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	userID, ok := userIDVal.(uuid.UUID)
	if !ok {
		response.InternalServerError(c, "Invalid user ID in context")
		return
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid history ID")
		return
	}

	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.searchService.DeleteSearchHistory(ctx, tx, id, userID)
	})

	if err != nil {
		h.log.Error("Failed to delete search history", zap.Error(err))
		response.InternalServerError(c, "Failed to delete search history")
		return
	}

	response.Success(c, gin.H{
		"message": "Search history deleted",
	})
}

// ============================================================================
// RESPONSE CONVERTERS
// ============================================================================

// hydrateSellerUserLifecycleFromAuctions batch-hydrates the coarsened user-
// identity lifecycle for every distinct seller across the auction page via
// sellerdisplay.FetchMany. Returns a map keyed by seller_id; missing keys
// (or empty map on hydration error) → caller falls back to nil lifecycle.
//
// E8.1 — no N+1, no raw account_status leakage. Coarsening happens at
// viewercontext.CoarsenLifecycle (single canonical site). Top-level
// seller.lifecycle is NOT populated by this helper.
func hydrateSellerUserLifecycleFromAuctions(ctx context.Context, tx db.Tx, auctions []*entity.AuctionPreview) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string, len(auctions))
	if len(auctions) == 0 {
		return out
	}
	ids := make([]uuid.UUID, 0, len(auctions))
	seen := make(map[uuid.UUID]struct{}, len(auctions))
	for _, a := range auctions {
		if a.SellerID == uuid.Nil {
			continue
		}
		if _, ok := seen[a.SellerID]; ok {
			continue
		}
		seen[a.SellerID] = struct{}{}
		ids = append(ids, a.SellerID)
	}
	infos, err := sellerdisplay.FetchMany(ctx, tx, ids)
	if err != nil {
		return out
	}
	for id, info := range infos {
		out[id] = string(viewercontext.CoarsenLifecycle(info.AccountStatus, info.IsDeleted))
	}
	return out
}

// hydrateContentAuthorLifecycle batch-hydrates the coarsened user-identity
// lifecycle for every distinct content author across the content page via a
// direct users table query. Returns a map keyed by author_id; missing keys
// (or empty map on hydration error) → caller falls back to empty string,
// which NewWithLifecycle treats as nil lifecycle (rollback-safe).
//
// E9.1 — no N+1, no raw account_status leakage. Coarsening happens at
// viewercontext.CoarsenLifecycle (single canonical site).
// Slot-persistence: NO `WHERE u.deleted_at IS NULL` filter so tombstoned
// authors surface as lifecycle="removed" rather than falling through to the
// anonymous nil-lifecycle path. Mirrors E4.2 / E6 / E8.1 slot-persistence
// doctrine.
func hydratePostAuthorLifecycle(
	ctx context.Context,
	tx db.Tx,
	identityReader identityquery.Reader,
	posts []*entity.PostPreview,
) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string, len(posts))
	if tx == nil || identityReader == nil || len(posts) == 0 {
		return out
	}
	ids := make([]uuid.UUID, 0, len(posts))
	seen := make(map[uuid.UUID]struct{}, len(posts))
	for _, c := range posts {
		if c.AuthorID == uuid.Nil {
			continue
		}
		if _, ok := seen[c.AuthorID]; ok {
			continue
		}
		seen[c.AuthorID] = struct{}{}
		ids = append(ids, c.AuthorID)
	}
	if len(ids) == 0 {
		return out
	}
	factsByID, err := identityReader.GetUsersLifecycleFacts(ctx, tx, ids)
	if err != nil {
		return out
	}
	for id, facts := range factsByID {
		out[id] = string(viewercontext.CoarsenLifecycle(facts.AccountStatus, facts.IsDeleted))
	}
	return out
}

// forSalePreviewsToResponse renders the /search/for-sale rows. The seller
// projection (identity scalars + dual lifecycle axes) is built from the
// SQL-loaded seller truth on each preview; no separate hydration map.
func forSalePreviewsToResponse(forSales []*entity.ForSalePreview) []map[string]interface{} {
	return newSearchProjectionAdapter().forSalePreviewsToResponse(forSales)
}

// contentPreviewsToResponseWithProjections renders the /search/posts rows,
// optionally attaching the canonical resource projection for each row.
//
// BATCH 3B — accepts an optional `lifecycleOverrides` map keyed by
// PostPreview.ID. When the map is non-nil and contains an entry for
// the current row, the emitted PostCard's Lifecycle field is
// coarsened to that value (canonical vocabulary: "active" / "unavailable"
// / "removed"). When the map is nil or lacks the row's key, the card's
// Lifecycle is emitted with the surface's existing semantics (nil today
// because PostPreview does not carry status).
//
// Pass nil for shadow-mode callers; pass enforcement.LifecycleOverrides
// for enforce-mode callers. The map is read-only and not mutated.
//
// MEDIA: content media read resolution happens inside the projection adapter
// (the shared mediaresolve authority); this handler layer never touches media.
func contentPreviewsToResponseWithProjections(
	posts []*entity.PostPreview,
	lifecycleOverrides map[uuid.UUID]string,
	authorLifecycleByID map[uuid.UUID]string,
	projections map[uuid.UUID]*commerceshared.ResourceProjection,
) []map[string]interface{} {
	return newSearchProjectionAdapter().contentPreviewsToResponseWithProjections(posts, lifecycleOverrides, authorLifecycleByID, projections)
}

func userPreviewsToResponse(users []*entity.UserPreview) []map[string]interface{} {
	return newSearchProjectionAdapter().userPreviewsToResponse(users)
}

func searchHistoryToResponse(history []*entity.SearchHistory) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(history))
	for _, h := range history {
		result = append(result, map[string]interface{}{
			"id":         h.ID.String(),
			"query":      h.Query,
			"created_at": h.CreatedAt.Format(time.RFC3339),
		})
	}
	return result
}

func hydrateSearchPostResourceProjections(
	ctx context.Context,
	tx db.Tx,
	vc *viewercontext.ViewerContext,
	posts []*entity.PostPreview,
) map[uuid.UUID]*commerceshared.ResourceProjection {
	if tx == nil || len(posts) == 0 {
		return map[uuid.UUID]*commerceshared.ResourceProjection{}
	}

	postIDs := make([]uuid.UUID, 0, len(posts))
	for _, content := range posts {
		if content != nil && content.ID != uuid.Nil {
			postIDs = append(postIDs, content.ID)
		}
	}
	if len(postIDs) == 0 {
		return map[uuid.UUID]*commerceshared.ResourceProjection{}
	}

	viewerID := uuid.Nil
	if vc != nil && !vc.IsAnonymous() {
		viewerID = vc.Identity().CanonicalUserID
	}

	resolver := postApp.NewPostResourceProjectionResolver()
	projections, err := resolver.ResolvePostResourceProjections(ctx, tx, viewerID, postIDs)
	if err != nil {
		return map[uuid.UUID]*commerceshared.ResourceProjection{}
	}
	return projections
}

// auctionPreviewsToResponse converts auction previews to API response format.
//
// E8.1 — accepts an optional `sellerUserLifecycleByID` map keyed by
// AuctionPreview.SellerID. When the map is non-nil and contains an entry,
// the emitted AuctionCard's nested seller.user.lifecycle is set to that
// coarsened value (canonical vocabulary: "active" / "unavailable" /
// "removed"). Top-level seller.lifecycle stays nil per E8 axis-boundary
// doctrine.
func auctionPreviewsToResponse(auctions []*entity.AuctionPreview, sellerUserLifecycleByID map[uuid.UUID]string) []map[string]interface{} {
	return newSearchProjectionAdapter().auctionPreviewsToResponse(auctions, sellerUserLifecycleByID)
}

func parseIntOrDefault(s string, defaultValue int) int {
	var result int
	if _, err := fmt.Sscanf(s, "%d", &result); err != nil {
		return defaultValue
	}
	return result
}

// followedByViewerSet returns the set of user IDs (from candidates) that the
// viewer is already following. Used for batch enrichment of user search results.
//
// Pattern mirrors blockcheck.BlockedSet: one query, fail-open (empty set on error).
// Anonymous viewers (uuid.Nil) always receive an empty set.
func followedByViewerSet(ctx context.Context, tx db.Tx, viewerID uuid.UUID, candidates []*entity.UserPreview) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool)
	if viewerID == uuid.Nil || len(candidates) == 0 {
		return result, nil
	}

	ids := make([]uuid.UUID, 0, len(candidates))
	for _, u := range candidates {
		ids = append(ids, u.ID)
	}

	rows, err := tx.Query(ctx, `
		SELECT following_id
		FROM user_follows
		WHERE follower_id = $1 AND following_id = ANY($2)
	`, viewerID, ids)
	if err != nil {
		return result, fmt.Errorf("followedByViewerSet query failed: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return result, fmt.Errorf("followedByViewerSet scan failed: %w", err)
		}
		result[id] = true
	}
	return result, rows.Err()
}

// normalizeFilterValues trims repeated exact-match filter values and drops
// blanks. Empty result = no filter (never an empty IN() set).
func normalizeFilterValues(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// validRange reports whether optional inclusive bounds form a valid range.
func validRange(min, max *int) bool {
	return min == nil || max == nil || *min <= *max
}
