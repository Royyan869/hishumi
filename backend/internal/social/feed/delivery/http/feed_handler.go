package http

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/evaluator"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	identityquery "github.com/hishumi/backend/internal/identity/query"
	"github.com/hishumi/backend/internal/platform/response"
	feedApp "github.com/hishumi/backend/internal/social/feed/application"
	"github.com/hishumi/backend/internal/social/feed/entity"
	graphquery "github.com/hishumi/backend/internal/social/graph/query"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	postquery "github.com/hishumi/backend/internal/social/post/query"
	"github.com/hishumi/backend/pkg/db"
	"go.uber.org/zap"
)

// derefOrEmpty safely dereferences a string pointer, returning empty string if nil.
// Used to prevent empty string leaks in location responses.
func derefOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// hasNonEmptyValue returns true if the pointer is non-nil and points to a non-empty string.
// Used to guard against empty string leaks in conditional logic.
func hasNonEmptyValue(s *string) bool {
	return s != nil && *s != ""
}

// FeedHandler handles HTTP requests for feed operations.
type FeedHandler struct {
	feedService       *feedApp.FeedService
	db                *db.DB
	log               *zap.Logger
	shadowRunner      *evaluator.FeedShadowRunner // optional; nil disables shadow observability
	promotionInjector *FeedPromotionInjector      // optional; nil disables promotion injection
	identityQuery     identityquery.Reader
	postQuery         postquery.Reader
	graphQuery        graphquery.Reader
}

// SetIdentityQuery wires the Identity owner query contract used to resolve
// viewer geography and viewer/author lifecycle facts. It is required for
// viewer-context overlay hydration; no direct users SQL is issued by Feed.
func (h *FeedHandler) SetIdentityQuery(reader identityquery.Reader) {
	h.identityQuery = reader
}

// SetPostQuery wires the Social/Post owner query contract used to resolve
// post moderation facts (is_hidden) without direct posts SQL.
func (h *FeedHandler) SetPostQuery(reader postquery.Reader) {
	h.postQuery = reader
}

// SetGraphQuery wires the Social/Graph owner query contract used to resolve
// bidirectional block relationship facts without direct user_blocks SQL.
func (h *FeedHandler) SetGraphQuery(reader graphquery.Reader) {
	h.graphQuery = reader
}

// NewFeedHandler creates a new FeedHandler. /feed enforcement is
// unconditional. shadowRunner is observability-only and never gates
// business enforcement.
func NewFeedHandler(
	feedService *feedApp.FeedService,
	database *db.DB,
	log *zap.Logger,
	shadowRunner *evaluator.FeedShadowRunner,
	promotionInjector *FeedPromotionInjector,
) *FeedHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &FeedHandler{
		feedService:       feedService,
		db:                database,
		log:               log,
		shadowRunner:      shadowRunner,
		promotionInjector: promotionInjector,
	}
}

// GetFeedRequest holds query parameters for getting feed.
type GetFeedRequest struct {
	Cursor *string `form:"cursor" binding:"omitempty"` // opaque continuation cursor from prior page
	Limit  int     `form:"limit" binding:"omitempty,min=1,max=50"`
}

// GetFeed handles GET /api/v1/feed
//
// Retrieves the authenticated user's feed with content from followed users.
//
// Query parameters:
//   - cursor: opaque continuation cursor returned in the previous
//     response (treat as opaque on the client; format is internal and
//     may change without notice). Omit for the first page.
//   - limit: Number of items to return (default 20, max 50)
//
// Response:
//   - data: Array of feed items
//   - next_cursor: Opaque cursor for next page; null on the terminal page
//   - has_more: Boolean indicating if more results exist (derived from
//     a LIMIT+1 probe, not from a boundary-equality heuristic)
func (h *FeedHandler) GetFeed(c *gin.Context) {
	ctx := c.Request.Context()

	// GUEST HOME (Owner canonical): /feed serves BOTH anonymous and
	// authenticated viewers through ONE authority — the ViewerContext
	// decides the policy:
	//   - AnonymousViewer  → global public content discovery only
	//     (repository visibility clause: public content, no follow graph,
	//     no blocks/mutes; Priority Group 1).
	//   - Authenticated    → follow/own + public discovery (Priority 0 + 1).
	// F1-W3A Pattern A construction stays at the HTTP boundary; the post-tx
	// re-invocation (inside WithTx below) wires inline viewer-lifecycle
	// hydration. F8 closed: raw c.Get("user_id") is never the visibility
	// authority — the ViewerContext is.
	vc := constructFeedViewerContext(c, nil, h.identityQuery)
	isAnonymous := vc.IsAnonymous()
	callerID := vc.Identity().CanonicalUserID // uuid.Nil for anonymous

	// Parse query parameters
	var req GetFeedRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	// Set default limit if not provided
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}

	// Decode opaque cursor. Empty / nil → first page; malformed → 400.
	// The decoder enforces (ts, id) presence; intermediate clients that
	// fabricate cursors will reliably fail closed here.
	var cursor *entity.FeedCursor
	if req.Cursor != nil && *req.Cursor != "" {
		decoded, err := entity.DecodeFeedCursor(*req.Cursor)
		if err != nil {
			response.BadRequest(c, "Invalid cursor")
			return
		}
		cursor = decoded
	}

	// Get feed from service. F1-W3A — overlay hydration is now
	// caller-batched at the handler boundary inside the same tx so
	// the evaluator package no longer touches the DB. Order:
	//   1. Re-construct the ViewerContext WITH tx — this triggers
	//      inline viewer-lifecycle hydration via
	//      hydrateFeedViewerLifecycle (mirror of
	//      constructSearchPostViewerContext at
	//      search_viewercontext.go:96).
	//   2. Run the existing repository query (SQL authority unchanged).
	//   3. Build the canonical TargetContext from the page (per-row
	//      author lifecycle + content moderation).
	//   4. Attach the bidirectional block overlay to the VC.
	var result *entity.FeedResult
	var tc *viewercontext.TargetContext
	var origAuthorLifecycles map[uuid.UUID]string // FIX-3: original-author lifecycle map for reposts
	var viewerLikes map[uuid.UUID]bool
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		vc = constructFeedViewerContext(c, tx, h.identityQuery)
		isAnonymous = vc.IsAnonymous()
		// Geography is an authenticated-viewer overlay; anonymous viewers
		// have no primary address.
		if !isAnonymous {
			vc = vc.WithGeography(viewercontext.ResolveViewerGeography(ctx, h.identityQuery, tx, callerID))
		}
		var err error
		result, err = h.feedService.GetFeed(ctx, tx, callerID, cursor, limit)
		if err != nil {
			return err
		}
		// Canonical viewer Like state for this page. One batch query over the
		// Post ids that actually made it into the feed result; anonymous
		// viewers resolve to false because they have no Like relationship.
		viewerLikes, err = batchFeedViewerLikes(ctx, tx, callerID, result.Items)
		if err != nil {
			return err
		}
		tc = hydrateFeedTargetContext(ctx, tx, h.identityQuery, h.postQuery, result.Items)
		// Relationship/block overlay is authenticated-only — an anonymous
		// viewer has no social graph (the repository already excludes
		// blocks/mutes through the $1 = nil clause).
		if !isAnonymous {
			vc = hydrateFeedRelationship(ctx, tx, h.graphQuery, vc, result.Items)
		}
		// FIX-3 — batch-hydrate original-author lifecycle for reposts.
		origAuthorLifecycles = hydrateOriginalAuthorLifecycles(ctx, tx, h.identityQuery, result.Items)
		return nil
	})

	if err != nil {
		h.log.Error("Failed to get feed",
			zap.String("caller_id", callerID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve feed")
		return
	}

	// Snapshot the original SQL result BEFORE enforce filtering so the
	// fire-and-forget shadow runner downstream can observe divergence
	// on the same row set in both shadow and enforce modes — the
	// telemetry denominator stays comparable across the flip
	// (Batch 3M, ack #4 in batch prompt).
	originalItems := result.Items

	// BATCH 3M / C1 / F1-W3A — synchronous further-restrict enforcement.
	//
	// Enforcement is unconditional and independent of shadowRunner
	// existence. h.shadowRunner is observability-only and never gates
	// business enforcement.
	//
	// The handler runs EvaluateFeedItem + AdaptFeedDecision over the
	// legacy SQL result. C1 convergence: the adapter coarsens TOMBSTONE →
	// "removed" and REDACT → "unavailable" into a LifecycleOverrides map
	// (mirror of /search/posts's enforcement.LifecycleOverrides). DENY
	// rows drop; UNKNOWN rows fail OPEN (kept).
	//
	// F1-W3A — the enforcement helper consumes the same pre-hydrated
	// (vc, tc) the handler built inside WithTx. The evaluator package
	// owns NO SQL, NO pool, NO hydration helpers. Telemetry counter
	// names, label sets, and emission cardinality are unchanged.
	//
	// Pagination authority unchanged: result.HasMore / result.NextCursor
	// stay pre-filter (repository values). After enforce, the response
	// may carry fewer than `limit` rows with has_more=true; the mobile
	// client's cursor-stall + has_more handling (Batch 3G) tolerates
	// that without infinite-loop risk.
	enf := evaluator.EnforceFeed(vc, tc, originalItems)
	result.Items = enf.Filtered
	lifecycleOverrides := enf.LifecycleOverrides

	// Convert feed items to response format. lifecycleOverrides is nil
	// when no row took the override path; the renderer short-circuits
	// cleanly in that case.
	projections := make(map[uuid.UUID]*commerceshared.ResourceProjection)
	// Resource projections are resolved for every viewer. The resolver applies
	// canonical visibility rules and emits tombstones for inaccessible sources,
	// so guest discovery can render public repost targets without leaking private
	// content.
	if len(result.Items) > 0 {
		if loaded, projErr := loadFeedPostResourceProjections(ctx, h.db, callerID, result.Items); projErr == nil {
			projections = loaded
		} else {
			h.log.Warn("failed to load feed content resource projections", zap.Error(projErr))
		}
	}

	// C7C — engagement counts, batched ONCE for the whole page (N+1 fix).
	// Same authority as the former per-item queries (top-level non-deleted
	// comments; total post_likes). Fail-open: a failed batch leaves that
	// metric at 0 for the page, never blocks the feed.
	commentCounts, likeCounts := h.batchFeedEngagementCounts(ctx, result.Items)
	taggedViews, taggedCounts := h.batchFeedTaggedUsers(ctx, result.Items)
	mentionViews := h.batchFeedMentions(ctx, result.Items)

	items := make([]map[string]interface{}, len(result.Items))
	for i, item := range result.Items {
		resp, err := feedItemToResponseCanonicalStrict(item, lifecycleOverrides, origAuthorLifecycles, projections[item.ID])
		if err != nil {
			h.log.Warn("failed to render feed item with canonical projection", zap.String("item_id", item.ID.String()), zap.Error(err))
			resp = feedItemToResponseCanonical(item, lifecycleOverrides, origAuthorLifecycles)
		}
		// Canonical engagement block: the ONE representation consumed by mobile
		// and web. Flat likeCount/commentCount are not emitted.
		cc := commentCounts[item.ID]
		lc := likeCounts[item.ID]
		resp["engagement"] = map[string]interface{}{"commentCount": cc, "likeCount": lc}
		// Canonical per-viewer Like state projected by the Post feed surface.
		// The map is batch-resolved once per page; anonymous viewers have no
		// Like relationship and therefore resolve to false.
		resp["is_liked"] = viewerLikes[item.ID]
		preview := postApp.TaggedUserResponses(taggedViews[item.ID])
		if preview == nil {
			preview = []postApp.TaggedUserResponse{}
		}
		resp["tagged_users_preview"] = preview
		resp["tagged_users_count"] = postApp.TaggedUserCount(item.ID, taggedCounts)
		resp["mentions"] = postApp.MentionOccurrenceResponses(mentionViews[item.ID])
		items[i] = resp
	}

	// PHASE C / F1-W3A — Feed evaluator shadow observability. Fire-
	// and-forget. The runner is the caller (ViewerContext Contract §5.1)
	// and never affects the response, pagination, or legacy authority.
	// nil-safe: when shadow is disabled, this is a no-op.
	//
	// IMPORTANT (Batch 3M): passes the ORIGINAL pre-filter slice so
	// shadow divergence cells stay denominator-consistent with what the
	// legacy SQL allowed. F1-W3A: also passes the pre-hydrated (vc, tc)
	// so the goroutine no longer touches the DB.
	h.shadowRunner.Run(vc, tc, originalItems)

	// P3A — Promotion injection. Fetch active promoted items, hydrate
	// card data, and interleave into the organic feed at slot positions.
	// FAIL-OPEN: if anything errors, items stays unchanged. viewerID is the
	// audience fact carried into canonical delivery measurement; geography
	// is the canonical viewer primary address. Anonymous Guest Home stays a
	// pure public content discovery feed (no viewer-audience measurement) —
	// commerce discovery lives on the Explore/For Sale surfaces.
	if !isAnonymous {
		geo := vc.Geography()
		items = h.promotionInjector.InjectPromotionsWithGeography(ctx, callerID, geo.CityID, geo.HasPrimary, items)
	}

	// Re-encode the next cursor at the HTTP boundary. nil cursor →
	// JSON null (json.Marshal renders the typed *string nil as null).
	var nextCursorOut *string
	if encoded := entity.EncodeFeedCursor(result.NextCursor); encoded != "" {
		nextCursorOut = &encoded
	}

	response.Success(c, gin.H{
		"data":        items,
		"next_cursor": nextCursorOut,
		"has_more":    result.HasMore,
	})
}

// batchFeedEngagementCounts resolves per-content comment (top-level,
// non-deleted) and like counts for a whole feed page in TWO aggregate queries,
// replacing the former two-queries-per-item loop (C7C N+1 fix).
//
// Authority parity with the former per-item queries:
//   - comments: target_type='post' AND deleted_at IS NULL AND parent_id IS NULL
//   - likes:    total rows in post_likes per post_id
//
// Fail-open: any error (or an absent row) yields 0 for that metric; the feed is
// never blocked. A content with no comments/likes is simply absent from the
// map, which the caller reads as 0.
func (h *FeedHandler) batchFeedEngagementCounts(
	ctx context.Context,
	items []*entity.FeedItem,
) (map[uuid.UUID]int, map[uuid.UUID]int) {
	comments := make(map[uuid.UUID]int)
	likes := make(map[uuid.UUID]int)
	if h.db == nil {
		return comments, likes
	}

	ids := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, item := range items {
		if item == nil || item.ID == uuid.Nil {
			continue
		}
		if _, dup := seen[item.ID]; dup {
			continue
		}
		seen[item.ID] = struct{}{}
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 {
		return comments, likes
	}

	if rows, err := h.db.Pool().Query(ctx, `
		SELECT target_id, COUNT(*) FROM comments
		WHERE target_type = 'post'
		  AND target_id = ANY($1)
		  AND deleted_at IS NULL
		  AND parent_id IS NULL
		GROUP BY target_id
	`, ids); err == nil {
		for rows.Next() {
			var id uuid.UUID
			var count int
			if scanErr := rows.Scan(&id, &count); scanErr == nil {
				comments[id] = count
			}
		}
		rows.Close()
	}

	if rows, err := h.db.Pool().Query(ctx, `
		SELECT post_id, COUNT(*) FROM post_likes
		WHERE post_id = ANY($1)
		GROUP BY post_id
	`, ids); err == nil {
		for rows.Next() {
			var id uuid.UUID
			var count int
			if scanErr := rows.Scan(&id, &count); scanErr == nil {
				likes[id] = count
			}
		}
		rows.Close()
	}

	return comments, likes
}

// batchFeedViewerLikes resolves the authenticated viewer's Like state for the
// Post ids in one feed page using ONE query. Anonymous viewers have no Like
// relationship and resolve to an empty map (every Post reads false).
//
// The query is scoped to the exact ids that entered the feed result, so a
// viewer's Like relationship for a Post outside this page can never leak into
// the projection.
func batchFeedViewerLikes(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	items []*entity.FeedItem,
) (map[uuid.UUID]bool, error) {
	liked := make(map[uuid.UUID]bool)
	if viewerID == uuid.Nil || tx == nil || len(items) == 0 {
		return liked, nil
	}

	ids := make([]uuid.UUID, 0, len(items))
	seen := make(map[uuid.UUID]struct{}, len(items))
	for _, item := range items {
		if item == nil || item.ID == uuid.Nil {
			continue
		}
		if _, dup := seen[item.ID]; dup {
			continue
		}
		seen[item.ID] = struct{}{}
		ids = append(ids, item.ID)
	}
	if len(ids) == 0 {
		return liked, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT post_id
		FROM post_likes
		WHERE user_id = $1
		  AND post_id = ANY($2)
	`, viewerID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var postID uuid.UUID
		if scanErr := rows.Scan(&postID); scanErr != nil {
			return nil, scanErr
		}
		liked[postID] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return liked, nil
}

func loadFeedPostResourceProjections(
	ctx context.Context,
	database *db.DB,
	viewerID uuid.UUID,
	items []*entity.FeedItem,
) (map[uuid.UUID]*commerceshared.ResourceProjection, error) {
	if database == nil || len(items) == 0 {
		return map[uuid.UUID]*commerceshared.ResourceProjection{}, nil
	}

	postIDs := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		if item != nil && item.ID != uuid.Nil {
			postIDs = append(postIDs, item.ID)
		}
	}
	if len(postIDs) == 0 {
		return map[uuid.UUID]*commerceshared.ResourceProjection{}, nil
	}

	resolver := postApp.NewPostResourceProjectionResolver()
	var projections map[uuid.UUID]*commerceshared.ResourceProjection
	err := database.WithTx(ctx, func(tx db.Tx) error {
		var err error
		// Feed is a public-discovery surface. Resolve occurrences as an
		// anonymous viewer so a seller's or exact recipient's detail
		// entitlement can never make a private For Sale live in the feed.
		projections, err = resolver.ResolvePostResourceProjections(ctx, tx, uuid.Nil, postIDs)
		return err
	})
	if err != nil {
		return nil, err
	}
	return projections, nil
}
