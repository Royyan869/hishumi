package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/governance/evaluator"
	"github.com/hishumi/backend/internal/governance/verification/publickyc"
	"github.com/hishumi/backend/internal/governance/viewercontext"
	"github.com/hishumi/backend/internal/identity/auth"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/platform/mediastaging"
	"github.com/hishumi/backend/internal/platform/response"
	postApp "github.com/hishumi/backend/internal/social/post/application"
	"github.com/hishumi/backend/internal/social/post/delivery/http/dto"
	"github.com/hishumi/backend/internal/social/post/entity"
	postrepo "github.com/hishumi/backend/internal/social/post/infrastructure/repository"
	"github.com/hishumi/backend/pkg/db"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"
)

// buildPostAuthorCardWithLifecycle hydrates a lifecycle-aware author
// UserCard for the content_handler emit sites (CreatePost, UpdatePost,
// GetPost, ShareToFeed, GetUserPosts).
//
// SINGLE-QUERY construction: users + user_profiles + account lifecycle +
// canonical KYC state (EXISTS approved verification) in ONE round trip.
// There is never an open Rows handle overlapping a second query on the same
// transaction, so pgx can never report "conn busy" here and the connection
// lifecycle stays clean through Commit.
//
// PUBLIC BOUNDARY: raw account_status enum strings never leave this
// function. Only the coarsened public lifecycle vocabulary {active,
// unavailable, removed} crosses into publiccard.NewWithLifecycle. The KYC
// rule stays single-sourced via publickyc.ApprovedStatus (bind param).
//
// Contract:
//   - uuid.Nil input → error (caller defect; never a silent zero-value).
//   - no users row → publiccard.Anonymous(id) (username "", Lifecycle nil).
//   - blank stored username → "" (never synthesized); lifecycle coarsened.
//   - query failure → error. Callers fail the request; a failed hydration
//     must never serialize as a successful empty card.
func (h *PostHandler) buildPostAuthorCardWithLifecycle(
	ctx context.Context,
	tx db.Tx,
	id uuid.UUID,
) (publiccard.UserCard, error) {
	if id == uuid.Nil {
		return publiccard.UserCard{}, fmt.Errorf("content author card hydration: author id required")
	}
	const query = `
		SELECT
			u.id,
			COALESCE(p.username, '') AS username,
			p.avatar_url,
			u.account_status,
			(u.deleted_at IS NOT NULL) AS is_deleted,
			EXISTS(
				SELECT 1 FROM user_verifications v
				WHERE v.user_id = u.id AND v.status::text = $2
			) AS is_kyc_verified
		FROM users u
		LEFT JOIN user_profiles p ON p.user_id = u.id
		WHERE u.id = $1
	`
	var (
		userID        uuid.UUID
		username      string
		avatarURL     *string
		accountStatus string
		isDeleted     bool
		isKYCVerified bool
	)
	if err := tx.QueryRow(ctx, query, id, publickyc.ApprovedStatus).Scan(
		&userID, &username, &avatarURL, &accountStatus, &isDeleted, &isKYCVerified,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return publiccard.Anonymous(id), nil
		}
		return publiccard.UserCard{}, fmt.Errorf("content author card hydration: query failed: %w", err)
	}
	card := postAuthorCardFromRow(userID, username, avatarURL, accountStatus, isDeleted)
	card.IsKYCVerified = isKYCVerified
	return card, nil
}

// contentAuthorCardFromRow is the pure, DB-free per-row builder. Extracted
// for unit testability so the lifecycle coarsening rule + the wire shape can
// be exercised without a database. Mirrors chatParticipantCardFromRow (E4.2).
func postAuthorCardFromRow(
	id uuid.UUID,
	username string,
	avatarURL *string,
	accountStatus string,
	isDeleted bool,
) publiccard.UserCard {
	var avatar *string
	if avatarURL != nil && *avatarURL != "" {
		v := *avatarURL
		avatar = &v
	}
	lifecycle := string(viewercontext.CoarsenLifecycle(accountStatus, isDeleted))
	return publiccard.NewWithLifecycle(id, username, avatar, lifecycle)
}

// checkBidirectionalBlock reports whether a block exists in either direction
// between viewerID and targetID. Queries user_blocks directly, following the
// same inline-SQL pattern as buildPostAuthorCardWithLifecycle. Returns
// false (no block) when viewerID is uuid.Nil (anonymous viewer).
func (h *PostHandler) checkBidirectionalBlock(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	targetID uuid.UUID,
) (bool, error) {
	if viewerID == uuid.Nil {
		return false, nil
	}
	const query = `
		SELECT EXISTS(
			SELECT 1 FROM user_blocks
			WHERE (blocker_id = $1 AND blocked_id = $2)
			   OR (blocker_id = $2 AND blocked_id = $1)
		)
	`
	rows, err := tx.Query(ctx, query, viewerID, targetID)
	if err != nil {
		return false, fmt.Errorf("block check query failed: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		var blocked bool
		if err := rows.Scan(&blocked); err != nil {
			return false, fmt.Errorf("block check scan failed: %w", err)
		}
		return blocked, nil
	}
	return false, rows.Err()
}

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

// PostHandler handles HTTP requests for content operations.
type PostHandler struct {
	postService *postApp.PostService
	roleChecker auth.RoleChecker
	db          *db.DB
	log         *zap.Logger
	// contentDetailShadowRunner is the optional /posts/:id shadow
	// evaluator seam (Batch 3Q). When non-nil the GetPost handler
	// dispatches a fire-and-forget shadow run AFTER the response is
	// written. nil disables shadow telemetry; the runner is never on
	// the request-critical path.
	postDetailShadowRunner *evaluator.PostDetailShadowRunner
}

// NewPostHandler creates a new PostHandler. /posts/:id enforcement
// is unconditional. shadowRunner is observability-only and never determines
// enforcement.
func NewPostHandler(
	postService *postApp.PostService,
	roleChecker auth.RoleChecker,
	db *db.DB,
	log *zap.Logger,
	postDetailShadowRunner *evaluator.PostDetailShadowRunner,
) *PostHandler {
	if log == nil {
		log = zap.NewNop()
	}
	return &PostHandler{
		postService:            postService,
		roleChecker:            roleChecker,
		db:                     db,
		log:                    log,
		postDetailShadowRunner: postDetailShadowRunner,
	}
}

// CreatePostRequest holds the request body for creating content.
// This aligns with the Flutter CreatePost screen DTO.
//
// Caption is optional at the BINDING layer: a media-only post (empty
// caption + media) is legal — the service enforces the real invariant
// ("post must contain text or media"). Keeping `required,min=1` here would
// reject media-only creates at the door with a generic 400 that the client
// cannot tell apart from a malformed request, while the service-level
// check is the single authority for that rule. Overlong captions are still
// rejected here (max=5000).
type CreatePostRequest struct {
	Caption            string                         `json:"caption" binding:"max=5000"`
	Visibility         *string                        `json:"visibility"` // Optional: omitted defaults to public; explicit invalid values are rejected
	Media              []MediaInput                   `json:"media"`
	Tags               []string                       `json:"tags"`
	Mentions           []MentionOccurrenceInput       `json:"mentions"`
	TaggedUserIDs      []string                       `json:"tagged_user_ids"`
	Location           *LocationInput                 `json:"location"`
	ResourceOccurrence *dto.ResourceOccurrenceRequest `json:"resource_occurrence"`
}

// MentionOccurrenceInput is the canonical Mention payload for Post creation.
// Offsets are Unicode code points into the caption and the interval is
// half-open [start_offset, end_offset). Username is never identity authority.
type MentionOccurrenceInput struct {
	UserID      uuid.UUID `json:"user_id"`
	StartOffset int       `json:"start_offset"`
	EndOffset   int       `json:"end_offset"`
}

// MediaInput represents a media attachment in the request.
//
// DurationMs/Width/Height are client-provisional video metadata: validated
// for shape here, persisted as-is, and canonicalized by the video worker
// later. NEVER part of the idempotency fingerprint (see
// PostCreateMediaInput) — re-sending the same URL with refined metadata
// replays the original instead of forking a duplicate.
type MediaInput struct {
	URL        string  `json:"url" binding:"required"`
	Type       string  `json:"type" binding:"required,oneof=image video"`
	Blurhash   *string `json:"blurhash,omitempty"`
	DurationMs *int    `json:"duration_ms,omitempty"`
	Width      *int    `json:"width,omitempty"`
	Height     *int    `json:"height,omitempty"`
}

// validateMediaInput rejects malformed provisional metadata with 400-shaped
// errors. Mirrors the commerce media_request rules: dimensions positive,
// duration non-negative, and positive when a video provides it.
func validateMediaInput(m MediaInput) error {
	if strings.TrimSpace(m.URL) == "" {
		return fmt.Errorf("media URL is required")
	}
	if m.Width != nil && *m.Width <= 0 {
		return fmt.Errorf("width must be positive when provided")
	}
	if m.Height != nil && *m.Height <= 0 {
		return fmt.Errorf("height must be positive when provided")
	}
	if m.DurationMs != nil {
		if *m.DurationMs < 0 {
			return fmt.Errorf("duration_ms must be non-negative when provided")
		}
		if m.Type == "video" && *m.DurationMs == 0 {
			return fmt.Errorf("video duration_ms must be positive when provided")
		}
	}
	return nil
}

// LocationInput is the post's OWN place. `label` is the place name the author
// typed (never the author's profile address). The optional pin lets other users
// open the place in the Hishumi viewer; it is a pair, and it is never required.
type LocationInput struct {
	Label     string   `json:"label"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

// PostResponse represents the response DTO for content.
// This aligns with the Flutter content model.
//
// PUBLIC BOUNDARY:
//   - `status` is the COARSENED public lifecycle ("active" / "removed").
//     The raw internal enum (active/deleted) is never emitted — see
//     entity.Status.PublicLifecycle.
//   - `is_hidden` is intentionally absent. Hidden/moderated items are filtered
//     by the handler before serialization; the flag itself never crosses the
//     boundary. Visibility coarsens into the `status` lifecycle.
type PostResponse struct {
	ID         uuid.UUID         `json:"id"`
	AuthorID   uuid.UUID         `json:"author_id"`
	Caption    string            `json:"caption"`
	Media      []MediaResponse   `json:"media"`
	Tags       []string          `json:"tags,omitempty"`
	Location   *LocationResponse `json:"location,omitempty"`
	Visibility string            `json:"visibility,omitempty"`
	Status     string            `json:"status"` // coarsened: active|unavailable|removed
	// D1 — top-level canonical governance lifecycle field, identical to
	// card.lifecycle. Mirror of the feed handler's top-level `lifecycle`
	// key (feed_handler.go). The mobile content DTO reads this directly
	// via the new optional `lifecycle` field added in D1. Vocabulary:
	// {active, unavailable, removed}. The pre-existing `status` field
	// already carries the same coarsened value; `lifecycle` is the
	// canonical convergence-aligned name.
	Lifecycle string `json:"lifecycle,omitempty"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`

	// SHARE CONTRACT V1: Repost attribution fields
	OriginalAuthorID   *uuid.UUID                         `json:"original_author_id,omitempty"`
	ResourceProjection *commerceshared.ResourceProjection `json:"resource_projection,omitempty"`

	// C7C — Engagement stats for content detail responses.
	// Always non-nil on content detail/create/update responses.
	// Populated with available data (like count); zeros for untracked metrics.
	Engagement *EngagementResponse `json:"engagement,omitempty"`

	// C7C — Per-viewer engagement flag (authenticated callers only).
	IsLiked *bool `json:"is_liked,omitempty"`

	// PUBLICCARD BATCH 2D: Canonical PostCard exposure (additive).
	// New clients SHOULD consume the nested card, which is the canonical
	// PublicCard seam shared with feed / search.
	Card *publiccard.PostCard `json:"card,omitempty"`

	// Canonical Post Mention relation — one entry per persisted occurrence,
	// ordered by text position. Source: mention_occurrences.
	Mentions []postApp.MentionOccurrenceResponse `json:"mentions,omitempty"`

	// Tag People is an independent relation from Mention.
	TaggedUsers     []postApp.TaggedUserResponse `json:"tagged_users,omitempty"`
	TaggedUserCount int                          `json:"tagged_user_count,omitempty"`
}

// EngagementResponse holds engagement metrics for a content item.
// C7C: Canonical fields only — likeCount and commentCount are live queries.
// viewCount, shareCount, saveCount, reportCount removed — backend does not
// provide authoritative values for these fields on content.
type EngagementResponse struct {
	LikeCount    int `json:"likeCount"`
	CommentCount int `json:"commentCount"`
}

// UserPostListResponse is the paginated envelope for GET /users/:id/posts.
// Cursor is opaque to callers; next_cursor is null on the terminal page.
type UserPostListResponse struct {
	Data       []PostResponse `json:"data"`
	NextCursor *string        `json:"next_cursor"`
	HasMore    bool           `json:"has_more"`
}

// TaggedUserListResponse is the canonical full Tag People list for one Post.
type TaggedUserListResponse struct {
	Data  []postApp.TaggedUserResponse `json:"data"`
	Total int                          `json:"total"`
}

// MediaResponse represents a media attachment in the response.
//
// `thumbnail_url` is the Lambda-derived frame: the poster for videos, the
// list variant for images — the same rule comments and feed already use.
// `duration_ms`/`width`/`height` emit whatever is persisted (NULL when
// unknown); the client renders the static mat / hides the duration badge.
type MediaResponse struct {
	ID           uuid.UUID `json:"id"`
	URL          string    `json:"url"`
	Type         string    `json:"type"`
	Position     int       `json:"position"`
	Blurhash     *string   `json:"blurhash,omitempty"`
	ThumbnailURL *string   `json:"thumbnail_url,omitempty"`
	DurationMs   *int      `json:"duration_ms,omitempty"`
	Width        *int      `json:"width,omitempty"`
	Height       *int      `json:"height,omitempty"`
	// Processing state, always a vocabulary string (legacy rows read
	// as ready — see mediaref.NormalizeStatus).
	Status string `json:"status"`
}

// LocationResponse is the post's OWN place. `label` is the display authority.
// The pin is present only when the author attached one.
type LocationResponse struct {
	Label     string   `json:"label"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

// ToPostResponse converts an entity.Post to PostResponse.
//
// PUBLIC BOUNDARY (Batch 2D):
//
//   - The legacy flat fields (`author_id`, `status`, …) are retained for
//     mobile compat.
//
//   - The canonical PublicCard `card` block is populated only when the
//     caller supplies a hydrated author UserCard via
//     ToPostResponseWithAuthorAndProjection (the variant below).
//     Callers without transaction access fall through to a card-less
//     response — the wire shape stays valid because `card` is omitempty.
//
//     The content `card` media refs are built from the ALREADY RESOLVED
//     `media[].url` values, so the flat array and the card never disagree
//     and there is exactly one media read-resolution authority per response.
//
// MEDIA READ RESOLUTION (content media convergence): `media[].url` is the
// surface the mobile app renders (FeedCard / content detail), so every
// emitted URL is projected through the shared mediaresolve authority —
// the same authority for-sale / auction / avatars / chat / resource
// projections already use. Fail-open: an unresolvable reference is
// emitted unchanged, never erased.
func ToPostResponse(post *entity.Post, media []*entity.PostMedia) PostResponse {
	// Derive caption from Caption field
	caption := ""
	if post.Caption != nil {
		caption = *post.Caption
	}

	// Derive visibility from is_hidden status
	visibility := string(post.Visibility.Normalize())
	if post.Visibility == "" {
		if post.IsHidden {
			visibility = "private"
		} else {
			visibility = "public"
		}
	}

	publicLifecycle := post.Status.PublicLifecycle()
	resp := PostResponse{
		ID:         post.ID,
		AuthorID:   post.AuthorID,
		Caption:    caption,
		Media:      make([]MediaResponse, len(media)),
		Tags:       post.Tags, // populated from post_hashtags via GetByID
		Visibility: visibility,
		Status:     publicLifecycle, // coarsened: active|unavailable|removed
		// D1 — canonical lifecycle field, identical to status today.
		// Mirrors feed_handler.go's top-level `lifecycle` emission so
		// mobile DTOs can consume the same wire shape across surfaces.
		Lifecycle: publicLifecycle,
		CreatedAt: post.CreatedAt.Format(time.RFC3339),
		UpdatedAt: post.UpdatedAt.Format(time.RFC3339),
	}

	// Location is included when present: the label is the display authority,
	// the pin only when the author attached one.
	if hasNonEmptyValue(post.LocationLabel) || post.Latitude != nil {
		loc := &LocationResponse{Label: derefOrEmpty(post.LocationLabel)}
		if post.Latitude != nil && post.Longitude != nil {
			lat, lng := *post.Latitude, *post.Longitude
			loc.Latitude = &lat
			loc.Longitude = &lng
		}
		resp.Location = loc
	}

	for i, m := range media {
		// The display URL is PERSISTED when a derivative is proven, otherwise
		// the original (image) / empty + processing (video). Never synthesized.
		thumbnail := commerceshared.DisplayThumbnailURL(m.MediaURL, string(m.MediaType), m.Status, m.ThumbnailURL)
		resp.Media[i] = MediaResponse{
			ID:         m.ID,
			URL:        resolveReadablePostMediaReference(m.MediaURL),
			Type:       string(m.MediaType),
			Position:   m.Position,
			Blurhash:   m.Blurhash,
			DurationMs: m.DurationMs,
			Width:      m.Width,
			Height:     m.Height,
			Status:     string(mediaref.NormalizeStatus(m.Status)),
		}
		if thumbnail != "" {
			resp.Media[i].ThumbnailURL = &thumbnail
		}
	}

	attribution := postApp.BuildPostAttributionContext(post)
	if attribution.OriginalAuthorID != nil {
		resp.OriginalAuthorID = attribution.OriginalAuthorID
	}
	return resp
}

// ToPostResponseWithProjection attaches the canonical resource projection.
func ToPostResponseWithProjection(post *entity.Post, media []*entity.PostMedia, projection *commerceshared.ResourceProjection) PostResponse {
	resp := ToPostResponse(post, media)
	resp.ResourceProjection = projection
	return resp
}

// ToPostResponseWithAuthorAndProjection attaches both the author card and
// the canonical resource projection.
//
// MEDIA READ RESOLUTION: the card media refs are projected from the resolved
// `media[].url` values produced by ToPostResponse (single authority:
// resolveReadablePostMediaReference → mediaresolve). The card must never
// carry the raw persisted `post_media.media_url` reference alongside
// resolved flat media — that split was the competing authority this
// convergence removed.
func ToPostResponseWithAuthorAndProjection(
	post *entity.Post,
	media []*entity.PostMedia,
	author *publiccard.UserCard,
	projection *commerceshared.ResourceProjection,
) PostResponse {
	resp := ToPostResponseWithProjection(post, media, projection)

	var caption *string
	if post.Caption != nil && *post.Caption != "" {
		c := *post.Caption
		caption = &c
	}
	mediaURLs := make([]string, 0, len(resp.Media))
	for _, m := range resp.Media {
		if m.URL != "" {
			mediaURLs = append(mediaURLs, m.URL)
		}
	}

	card := publiccard.NewPostCard(
		post.ID,
		"post",
		caption,
		mediaURLs,
		post.Status.PublicLifecycle(),
		post.CreatedAt,
		author,
	)
	resp.Card = &card
	return resp
}

func (h *PostHandler) loadPostResourceProjection(
	ctx context.Context,
	tx db.Tx,
	viewerID uuid.UUID,
	postID uuid.UUID,
) (*commerceshared.ResourceProjection, error) {
	resolver := postApp.NewPostResourceProjectionResolver()
	return resolver.ResolvePostResourceProjection(ctx, tx, viewerID, postID)
}

// loadTaggedUserViews is the one Tag People read seam used by Create, Detail,
// user post lists, and the full tagged-users endpoint. Mention and Tag People
// remain separate; this helper never reads mention_occurrences.
func (h *PostHandler) loadTaggedUserViews(
	ctx context.Context,
	tx db.Tx,
	postIDs []uuid.UUID,
	perPostLimit int,
) (map[uuid.UUID][]postApp.TaggedUserView, map[uuid.UUID]int, error) {
	return postApp.LoadTaggedUserViews(
		ctx,
		tx,
		postrepo.NewTaggedUserRepository(),
		postIDs,
		perPostLimit,
	)
}

// loadMentionOccurrenceViews is the one Post Mention read seam used by Create,
// Detail, user post lists, and the feed. It reads only mention_occurrences and
// never reads mention_occurrences.
func (h *PostHandler) loadMentionOccurrenceViews(
	ctx context.Context,
	tx db.Tx,
	postIDs []uuid.UUID,
) (map[uuid.UUID][]postApp.MentionOccurrenceView, error) {
	return postApp.LoadMentionOccurrenceViews(
		ctx,
		tx,
		postrepo.NewMentionRepository(),
		postIDs,
	)
}

func attachTaggedUsersToResponse(
	resp *PostResponse,
	views []postApp.TaggedUserView,
	count int,
) {
	if resp == nil {
		return
	}
	if count > 0 {
		resp.TaggedUserCount = count
	}
	resp.TaggedUsers = postApp.TaggedUserResponses(views)
}

// CreatePost handles POST /api/v1/posts
//
// Authorization:
// - Any active user can create content
//
// Requires Idempotency-Key header for safe retries.
// Idempotency is handled in the service layer within the same transaction.
func (h *PostHandler) CreatePost(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context (set by auth middleware)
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

	// Extract Idempotency-Key header
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		response.BadRequest(c, "Idempotency-Key header required")
		return
	}

	// Parse request body
	var req CreatePostRequest
	if err := bindStrictPostJSON(c, &req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Execute create within transaction — idempotent, actor-scoped, single persistence authority.
	var newPost *entity.Post
	var isReplay bool
	err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error

		// Extract and validate the post's own place. The label is free display
		// text; the pin is optional but must be a real pair.
		var locationLabel *string
		var latitude, longitude *float64
		if req.Location != nil {
			labelStr := strings.TrimSpace(req.Location.Label)
			const maxLocationLabelLength = 200
			if len([]rune(labelStr)) > maxLocationLabelLength {
				response.BadRequest(c, fmt.Sprintf("location label exceeds maximum length of %d characters", maxLocationLabelLength))
				return fmt.Errorf("location label too long: %d characters", len([]rune(labelStr)))
			}
			if labelStr != "" {
				locationLabel = &labelStr
			}
			if (req.Location.Latitude == nil) != (req.Location.Longitude == nil) {
				response.BadRequest(c, "location latitude and longitude must be provided together")
				return fmt.Errorf("location pin must be a pair")
			}
			if req.Location.Latitude != nil {
				lat, lng := *req.Location.Latitude, *req.Location.Longitude
				if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
					response.BadRequest(c, "location coordinates out of range")
					return fmt.Errorf("location coordinates out of range")
				}
				latitude, longitude = &lat, &lng
			}
		}

		var occurrence *entity.PostResourceOccurrenceIdentity
		if req.ResourceOccurrence != nil {
			if req.ResourceOccurrence.Preview != nil {
				response.BadRequest(c, "Invalid request: resource_occurrence.preview is not supported")
				return fmt.Errorf("resource_occurrence.preview is not supported")
			}
			op := entity.PostResourceOccurrenceOperation(req.ResourceOccurrence.Operation)
			rt := entity.PostResourceOccurrenceResourceType(req.ResourceOccurrence.ResourceType)
			if !op.IsValid() || !rt.IsValid() {
				response.BadRequest(c, "Invalid request: invalid resource occurrence")
				return fmt.Errorf("invalid resource occurrence")
			}
			if op == entity.PostResourceOccurrenceOperationDirectCommerceInsertPost && !rt.CanDirectCommerceInsert() {
				response.BadRequest(c, "Invalid request: invalid resource occurrence")
				return fmt.Errorf("invalid resource occurrence")
			}
			// Share to Feed has exactly one canonical write path: POST /api/v1/shares.
			// The generic content-create endpoint only accepts direct_commerce_insert_post.
			if op == entity.PostResourceOccurrenceOperationShareToFeed {
				response.BadRequest(c, "Invalid request: share_to_feed is not supported here; use POST /api/v1/shares")
				return fmt.Errorf("share_to_feed must go through the canonical share endpoint")
			}
			occurrence = &entity.PostResourceOccurrenceIdentity{
				Operation:    op,
				ResourceType: rt,
				ResourceID:   req.ResourceOccurrence.ResourceID,
			}
		}

		visibility := entity.VisibilityPublic
		if req.Visibility != nil {
			visibility = entity.Visibility(*req.Visibility)
			if !visibility.IsValid() {
				response.BadRequest(c, "Invalid request: invalid visibility value")
				return fmt.Errorf("invalid visibility: %s", *req.Visibility)
			}
		}

		var mentions []postApp.MentionOccurrenceInput
		if len(req.Mentions) > 0 {
			mentions = make([]postApp.MentionOccurrenceInput, len(req.Mentions))
			for i, mention := range req.Mentions {
				mentions[i] = postApp.MentionOccurrenceInput{
					UserID:      mention.UserID,
					StartOffset: mention.StartOffset,
					EndOffset:   mention.EndOffset,
				}
			}
		}

		var taggedUserIDs []uuid.UUID
		for _, idStr := range req.TaggedUserIDs {
			uid, parseErr := uuid.Parse(idStr)
			if parseErr != nil || uid == uuid.Nil {
				response.BadRequest(c, "Invalid tagged user ID")
				return fmt.Errorf("invalid tagged user id: %s", idStr)
			}
			taggedUserIDs = append(taggedUserIDs, uid)
		}

		// Owner order is preserved exactly — position 0 is canonical cover
		// media regardless of image/video type. No photos-first rebucket.
		var mediaInputs []postApp.PostCreateMediaInput
		if len(req.Media) > 0 {
			mediaInputs = make([]postApp.PostCreateMediaInput, len(req.Media))
			for i, m := range req.Media {
				if err := validateMediaInput(m); err != nil {
					response.BadRequest(c, "Invalid media: "+err.Error())
					return fmt.Errorf("invalid media metadata: %w", err)
				}
				mediaInputs[i] = postApp.PostCreateMediaInput{
					URL:        m.URL,
					Type:       entity.MediaType(m.Type),
					Blurhash:   m.Blurhash,
					DurationMs: m.DurationMs,
					Width:      m.Width,
					Height:     m.Height,
				}
			}
		}

		// Media staging: lock this intent's live markers so the orphan worker
		// cannot reclaim in-flight content media mid-create; reject keys
		// whose staging already expired.
		if lerr := mediastaging.LockIntent(ctx, tx, idempotencyKey); lerr != nil {
			return fmt.Errorf("media staging lock failed: %w", lerr)
		}
		var mediaURLs []string
		for _, m := range req.Media {
			mediaURLs = append(mediaURLs, m.URL)
		}
		mediaKeys := mediastaging.KeysFromReadURLs(mediaURLs, "", "")
		if serr := mediastaging.RequireKeysLive(ctx, tx, idempotencyKey, mediaKeys); serr != nil {
			return serr
		}

		var created bool
		if req.ResourceOccurrence != nil {
			newPost, created, err = h.postService.CreatePostWithResourceOccurrenceIdempotent(ctx, tx, userID, idempotencyKey, req.Caption, visibility, locationLabel, latitude, longitude, occurrence, req.Tags, mentions, taggedUserIDs, mediaInputs)
		} else {
			newPost, created, err = h.postService.CreatePostIdempotent(ctx, tx, userID, idempotencyKey, req.Caption, visibility, locationLabel, latitude, longitude, req.Tags, mentions, taggedUserIDs, mediaInputs)
		}
		if err != nil {
			return err
		}
		isReplay = !created
		_ = isReplay
		if created {
			// Media is now owned by a valid content row — drop staging.
			if cerr := mediastaging.ConsumeIntent(ctx, tx, idempotencyKey); cerr != nil {
				return fmt.Errorf("media staging consume failed: %w", cerr)
			}
		}
		return nil
	})

	if err != nil {
		if errors.Is(err, entity.ErrIdempotencyConflict) {
			response.Error(c, 409, "IDEMPOTENCY_CONFLICT", "Idempotency-Key already used with different payload")
			return
		}
		if mediastaging.IsStagingExpired(err) {
			response.Error(c, 400, "MEDIA_STAGING_EXPIRED",
				"Media staged for this creation intent has expired; re-upload and retry")
			return
		}
		if strings.Contains(err.Error(), "post must contain text or media") {
			response.BadRequest(c, "Post must contain text or media")
			return
		}
		if errors.Is(err, entity.ErrTooManyTaggedUsers) {
			response.Error(c, http.StatusBadRequest, "TAG_LIMIT_EXCEEDED", err.Error())
			return
		}
		if errors.Is(err, entity.ErrInvalidTaggedUser) {
			response.Error(c, http.StatusBadRequest, "INVALID_TAGGED_USER", err.Error())
			return
		}
		if errors.Is(err, entity.ErrInvalidMentionOccurrence) {
			response.Error(c, http.StatusBadRequest, "INVALID_MENTION_OCCURRENCE", err.Error())
			return
		}
		var targetNotFound *postApp.ShareTargetNotFoundError
		if errors.As(err, &targetNotFound) {
			response.Error(c, http.StatusBadRequest, "SHARE_TARGET_NOT_FOUND", targetNotFound.Error())
			return
		}
		h.log.Error("Failed to create content",
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to create content")
		return
	}

	// Fetch media and author card for the response in a single tx.
	// Hydration is fatal: the mutation already committed, but a read failure
	// here is genuine infrastructure failure — the client retries with the
	// same Idempotency-Key and converges on the replay path. A failed author
	// hydration must never serialize as a successful empty card.
	var media []*entity.PostMedia
	var authorCard publiccard.UserCard
	var projection *commerceshared.ResourceProjection
	var taggedViews map[uuid.UUID][]postApp.TaggedUserView
	var taggedCounts map[uuid.UUID]int
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		media, err = h.postService.GetPostMedia(ctx, tx, newPost.ID)
		if err != nil {
			return err
		}
		authorCard, err = h.buildPostAuthorCardWithLifecycle(ctx, tx, newPost.AuthorID)
		if err != nil {
			return err
		}
		projection, err = h.loadPostResourceProjection(ctx, tx, userID, newPost.ID)
		if err != nil {
			return err
		}
		taggedViews, taggedCounts, err = h.loadTaggedUserViews(ctx, tx, []uuid.UUID{newPost.ID}, 0)
		return err
	})
	if err != nil {
		h.log.Error("Failed to hydrate created post for response",
			zap.String("post_id", newPost.ID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to create content")
		return
	}

	// Convert to response DTO
	postResp := ToPostResponseWithAuthorAndProjection(newPost, media, &authorCard, projection)
	postResp.Engagement = &EngagementResponse{} // C7C: new content, all counts zero
	attachTaggedUsersToResponse(&postResp, taggedViews[newPost.ID], postApp.TaggedUserCount(newPost.ID, taggedCounts))
	response.Created(c, postResp)
}

// resolveReadablePostMediaReference projects a persisted content media
// reference (post_media.media_url) onto the canonical readable URL using
// the shared mediaresolve authority. Storage keys and raw bucket URLs become
// the configured CDN (or presigned GET) URL; valid external absolute URLs are
// passed through by the resolver itself.
//
// Fail-open: when the reference is empty the empty string is returned, and
// when resolution fails the trimmed raw reference is returned unchanged so a
// persisted reference can never be erased by a resolution failure. This
// mirrors the fail-open contract already used by for-sale / auction / chat
// projections.
func resolveReadablePostMediaReference(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	resolved, err := mediaresolve.ResolveMediaReadURL(trimmed)
	if err != nil {
		if errors.Is(err, mediaresolve.ErrSensitiveMediaReference) {
			return ""
		}
		return trimmed
	}
	return resolved
}

// UpdatePostRequest holds the request body for updating content.
// Only caption can be updated - legacy title and body fields removed.
type UpdatePostRequest struct {
	Caption    *string `json:"caption,omitempty"`
	Visibility *string `json:"visibility,omitempty"` // public, followers_only, private
}

func bindStrictPostJSON(c *gin.Context, dst any) error {
	raw, err := c.GetRawData()
	if err != nil {
		return err
	}

	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(dst); err != nil {
			return err
		}
	}
	return binding.Validator.ValidateStruct(dst)
}

// UpdatePost handles PUT /api/v1/posts/{id}
//
// Authorization:
// - Only author can update their content
//
// No application-level idempotency: content update is an owner-authorized
// state replacement of caption/visibility with no repeatable side effects.
// The Idempotency-Key header is intentionally NOT required on this route.
func (h *PostHandler) UpdatePost(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse content ID
	idStr := c.Param("id")
	postID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid content ID")
		return
	}

	// Get user ID from context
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

	// Parse request body
	var req UpdatePostRequest
	if err := bindStrictPostJSON(c, &req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	// Get content to verify ownership
	var post *entity.Post
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		post, err = h.postService.GetPost(ctx, tx, postID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to get content",
			zap.String("post_id", postID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.NotFound(c, "Post not found")
		return
	}

	// Authorization (canonical): owner-only. There is NO admin override path
	// on content update — an internal operator acting on another user's
	// content has no route through this endpoint. The governance moderation
	// pipeline (Case → Decision → Enforcement) is the canonical privileged
	// content-state authority; it never calls this handler. The service
	// re-enforces the same owner-only rule as defense in depth.
	if post.AuthorID != userID {
		response.Forbidden(c, "You can only update your own content")
		return
	}

	// Validate visibility if provided (nil = omitted = no change).
	if req.Visibility != nil {
		vis := entity.Visibility(*req.Visibility)
		if !vis.IsValid() {
			response.BadRequest(c, "Invalid request: invalid visibility value")
			return
		}
	}

	// Execute update within transaction
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.postService.UpdateCaptionAndVisibility(ctx, tx, userID, postID, req.Caption, req.Visibility)
	})

	if err != nil {
		// Defense in depth: surface the service-level owner-only rule as a
		// proper 403 instead of a 500 (mirrors DeletePost).
		if errors.Is(err, auth.ErrOwnerRequired) {
			response.Forbidden(c, "You can only update your own content")
			return
		}
		h.log.Error("Failed to update content",
			zap.String("post_id", postID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to update content")
		return
	}

	// Fetch updated content for response
	var updatedPost *entity.Post
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		updatedPost, err = h.postService.GetPost(ctx, tx, postID)
		return err
	})

	if err != nil {
		h.log.Error("Failed to fetch updated content",
			zap.String("post_id", postID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Post updated but failed to fetch")
		return
	}

	// Fetch media and author card for the response in a single tx.
	// Hydration is fatal: a failed author hydration must never serialize as
	// a successful empty card.
	var media []*entity.PostMedia
	var authorCard publiccard.UserCard
	var projection *commerceshared.ResourceProjection
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		media, err = h.postService.GetPostMedia(ctx, tx, postID)
		if err != nil {
			return err
		}
		authorCard, err = h.buildPostAuthorCardWithLifecycle(ctx, tx, updatedPost.AuthorID)
		if err != nil {
			return err
		}
		projection, err = h.loadPostResourceProjection(ctx, tx, userID, postID)
		return err
	})
	if err != nil {
		h.log.Error("Failed to hydrate updated post for response",
			zap.String("post_id", postID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Post updated but failed to fetch")
		return
	}

	postResp := ToPostResponseWithAuthorAndProjection(updatedPost, media, &authorCard, projection)
	postResp.Engagement = &EngagementResponse{} // C7C: best-effort zero (update doesn't re-query counts)
	response.Success(c, postResp)
}

// DeletePost handles DELETE /api/v1/posts/{id}
//
// Authorization:
// - Only author can delete their content
func (h *PostHandler) DeletePost(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse content ID
	idStr := c.Param("id")
	postID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid content ID")
		return
	}

	// Get user ID from context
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

	// Execute delete within transaction
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		return h.postService.DeletePost(ctx, tx, userID, postID)
	})

	if err != nil {
		h.log.Error("Failed to delete content",
			zap.String("post_id", postID.String()),
			zap.String("user_id", userID.String()),
			zap.Error(err),
		)

		// Check for authorization error
		if err == auth.ErrOwnerRequired {
			response.Forbidden(c, "You can only delete your own content")
			return
		}

		response.InternalServerError(c, "Failed to delete content")
		return
	}

	response.SuccessWithMessage(c, "Post deleted successfully", gin.H{
		"post_id": postID,
	})
}

// GetPost retrieves a single content by ID.
//
// GET /api/v1/posts/{id}
//
// Authorization:
// - Deleted/moderated content is hidden unless admin
func (h *PostHandler) GetPost(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse content ID
	idStr := c.Param("id")
	postID, err := uuid.Parse(idStr)
	if err != nil {
		response.BadRequest(c, "Invalid content ID")
		return
	}

	// F1-W3B — Canonical Pattern A ViewerContext construction at the
	// HTTP boundary. /posts/:id is anonymous-permissive per
	// content-detail-visibility-doctrine §2.6; AnonymousViewer is a
	// legitimate outcome here and the derived userID = uuid.Nil
	// preserves the existing handler semantics exactly. The pre-tx
	// invocation passes nil tx for the cheap construction path; the
	// post-tx re-invocation (inside the transaction below) wires inline
	// viewer-lifecycle hydration.
	vc := constructPostDetailViewerContext(c, nil, h.log)
	userID := vc.Identity().CanonicalUserID

	// F1-W3B — load content + build canonical TargetContext +
	// relationship overlay inside ONE tx so the evaluator + shadow
	// runner consume pre-hydrated canonical types. Order:
	//   1. Re-construct the ViewerContext WITH tx — inline viewer
	//      lifecycle hydration via hydratePostDetailViewerLifecycle.
	//   2. Load the requested content row.
	//   3. Build the canonical TargetContext (owner lifecycle +
	//      content moderation).
	//   4. Attach the bidirectional block overlay to the VC.
	//   5. Hydrate media + author card for the response payload.
	var post *entity.Post
	var media []*entity.PostMedia
	var authorCard publiccard.UserCard
	var projection *commerceshared.ResourceProjection
	var tc *viewercontext.TargetContext
	var likeCount int
	var commentCount int
	var isLiked bool
	var mentionViews map[uuid.UUID][]postApp.MentionOccurrenceView
	var taggedViews map[uuid.UUID][]postApp.TaggedUserView
	var taggedCounts map[uuid.UUID]int
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		vc = constructPostDetailViewerContext(c, tx, h.log)
		var loadErr error
		post, loadErr = h.postService.GetPostVisibleToViewer(ctx, tx, userID, postID)
		if loadErr != nil {
			return loadErr
		}

		tc = hydratePostDetailTargetContext(ctx, tx, post, h.log)
		vc = hydratePostDetailRelationship(ctx, tx, vc, post, h.log)

		// Best-effort response hydration for enrichment (media, projection,
		// engagement, mentions, tagged users): failures degrade the response
		// shape without failing the request. Author identity is NOT
		// best-effort — a hydration failure is genuine infrastructure
		// failure and aborts the request (no silent zero-value card).
		if m, mediaErr := h.postService.GetPostMedia(ctx, tx, postID); mediaErr == nil {
			media = m
		}
		card, cardErr := h.buildPostAuthorCardWithLifecycle(ctx, tx, post.AuthorID)
		if cardErr != nil {
			return cardErr
		}
		authorCard = card
		if proj, projErr := h.loadPostResourceProjection(ctx, tx, userID, post.ID); projErr == nil {
			projection = proj
		}
		// C7C — best-effort engagement hydration.
		if lc, lcErr := h.postService.GetLikeCount(ctx, tx, postID); lcErr == nil {
			likeCount = lc
		}
		if cc, ccErr := h.postService.GetCommentCount(ctx, tx, postID); ccErr == nil {
			commentCount = cc
		}
		if userID != uuid.Nil {
			if liked, likedErr := h.postService.IsLiked(ctx, tx, userID, postID); likedErr == nil {
				isLiked = liked
			}
		}
		// Canonical mention hydration — read from mention_occurrences only.
		if mv, mErr := h.loadMentionOccurrenceViews(ctx, tx, []uuid.UUID{postID}); mErr == nil {
			mentionViews = mv
		}
		// Tag People is hydrated from post_tagged_users only.
		if tv, tc, tErr := h.loadTaggedUserViews(ctx, tx, []uuid.UUID{postID}, 0); tErr == nil {
			taggedViews = tv
			taggedCounts = tc
		}
		return nil
	})

	if err != nil {
		// Not-found vs infrastructure failure is classified from the error TYPE
		// (entity.ErrPostNotFound), never a string match or a blanket 404.
		// Unknown id and undisplayable content (private / followers-only /
		// deleted / hidden / inactive author / malformed repost) collapse to ONE
		// honest, non-leaking 404; any other failure (DB / transaction / query)
		// is a genuine infrastructure error and must surface as 5xx.
		if errors.Is(err, entity.ErrPostNotFound) {
			response.NotFound(c, "Post not found")
			return
		}
		h.log.Error("Failed to get content",
			zap.String("post_id", postID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve content")
		return
	}
	if media == nil {
		media = []*entity.PostMedia{}
	}

	// Hide deleted/moderated content unless admin. The legacy gate runs
	// FIRST so the canonical enforce path can only further-restrict
	// (per the F1-W3B further-restrict contract). IsHidden is gated
	// here — it must never reach a non-admin caller, nor cross the
	// boundary as a field.
	if post.Status == entity.StatusDeleted || post.IsHidden {
		isAdmin := false
		if userID != uuid.Nil {
			isAdmin, _ = h.roleChecker.IsAdmin(ctx, userID)
		}
		if !isAdmin {
			response.NotFound(c, "Post not found")
			// BATCH 3Q / F1-W3B — dispatch /posts/:id shadow
			// evaluator on the 404 gate path. The runner is
			// observability-only; the 404 response above is already
			// written. Pre-hydrated canonical (vc, tc, content) are
			// passed in; the runner does NO DB work.
			h.postDetailShadowRunner.Run(vc, tc, post, evaluator.LegacyPostDetailOutcome404)
			return
		}
	}

	// D1 / F1-W3B — synchronous fail-CLOSED enforcement.
	//
	// Enforcement is unconditional and independent of
	// contentDetailShadowRunner existence. The shadow runner is
	// observability-only.
	//
	// After the legacy gate passes, the handler runs EvaluatePostDetail
	// + AdaptPostDetailDecision and converts any non-ALLOW outcome
	// (DENY / TOMBSTONE / REDACT / UNKNOWN) into HTTP 404. This implements
	// doctrine §8.5 (fail-CLOSED on UNKNOWN; detail surface never silently
	// passes an unhydrated decision).
	//
	// F1-W3B — the helper consumes the same pre-hydrated canonical
	// (vc, tc, content) the handler built inside WithTx. The evaluator
	// package owns NO SQL, NO pool, NO hydration helpers.
	enf := evaluator.EnforcePostDetail(vc, tc, post)
	if !enf.Allow {
		response.NotFound(c, "Post not found")
		h.log.Info("post_detail enforce 404",
			zap.String("post_id", post.ID.String()),
			zap.String("reason", string(enf.Reason)),
			zap.String("shadow_decision", string(enf.ShadowDecision)),
		)
		// Dispatch the async shadow runner with LegacyOutcome=200
		// because the legacy gate authorized the response BEFORE
		// enforcement converted it to 404. This preserves shadow
		// telemetry's denominator (the shadow seam continues to observe
		// what the legacy gate allowed, not what enforce converted).
		h.postDetailShadowRunner.Run(vc, tc, post, evaluator.LegacyPostDetailOutcome200)
		return
	}

	postResp := ToPostResponseWithAuthorAndProjection(post, media, &authorCard, projection)
	// C7C — attach engagement stats to content detail response.
	postResp.Engagement = &EngagementResponse{LikeCount: likeCount, CommentCount: commentCount}
	if userID != uuid.Nil {
		postResp.IsLiked = &isLiked
	}
	// Attach canonical Mention occurrences from WithTx hydration.
	if len(mentionViews[postID]) > 0 {
		postResp.Mentions = postApp.MentionOccurrenceResponses(mentionViews[postID])
	}
	attachTaggedUsersToResponse(&postResp, taggedViews[postID], postApp.TaggedUserCount(postID, taggedCounts))
	response.Success(c, postResp)

	// BATCH 3Q / F1-W3B — dispatch /posts/:id shadow evaluator on
	// the success path. Fired AFTER response.Success so the response
	// is fully written before the goroutine spawns. Pre-hydrated
	// canonical (vc, tc, content) — the runner does NO DB work.
	// nil-safe when shadow is disabled.
	h.postDetailShadowRunner.Run(vc, tc, post, evaluator.LegacyPostDetailOutcome200)
}

func (h *PostHandler) GetTrendingPosts(c *gin.Context) {
	ctx := c.Request.Context()
	limit := 20
	if s := c.Query("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 50 {
		limit = 50
	}
	cursor := c.Query("cursor")
	if cursor != "" {
		parts := strings.Split(cursor, "|")
		if len(parts) != 3 {
			response.BadRequest(c, "Invalid cursor format")
			return
		}
		if _, e := strconv.Atoi(parts[0]); e != nil {
			response.BadRequest(c, "Invalid cursor")
			return
		}
		if _, e := time.Parse(time.RFC3339Nano, parts[1]); e != nil {
			response.BadRequest(c, "Invalid cursor")
			return
		}
		if _, e := uuid.Parse(parts[2]); e != nil {
			response.BadRequest(c, "Invalid cursor")
			return
		}
	}
	vc := constructUserPostViewerContext(c, nil, h.log)
	viewerID := vc.Identity().CanonicalUserID
	var rows []postrepo.TrendingPost
	var next string
	if err := h.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		rows, next, e = h.postService.ListTrending(ctx, tx, viewerID, limit, cursor)
		return e
	}); err != nil {
		response.InternalServerError(c, "Failed to fetch trending posts")
		return
	}
	items := make([]PostResponse, 0, len(rows))
	for _, row := range rows {
		var media []*entity.PostMedia
		_ = h.db.WithTx(ctx, func(tx db.Tx) error {
			var e error
			media, e = h.postService.GetPostMedia(ctx, tx, row.Post.ID)
			return e
		})
		item := ToPostResponseWithAuthorAndProjection(row.Post, media, nil, nil)
		item.Engagement = &EngagementResponse{LikeCount: row.Score, CommentCount: 0}
		items = append(items, item)
	}
	var nextPtr *string
	if next != "" {
		nextPtr = &next
	}
	response.Success(c, UserPostListResponse{Data: items, NextCursor: nextPtr, HasMore: next != ""})
}

// GetPostTaggedUsers handles GET /api/v1/posts/:id/tagged-users.
//
// The list is an independent Tag People projection and follows the same post
// visibility authority as Post Detail. It never reads mention_occurrences.
func (h *PostHandler) GetPostTaggedUsers(c *gin.Context) {
	ctx := c.Request.Context()
	postID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid post ID")
		return
	}

	vc := constructPostDetailViewerContext(c, nil, h.log)
	userID := vc.Identity().CanonicalUserID

	var views []postApp.TaggedUserView
	var total int
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		vc = constructPostDetailViewerContext(c, tx, h.log)
		post, loadErr := h.postService.GetPostVisibleToViewer(ctx, tx, userID, postID)
		if loadErr != nil {
			return loadErr
		}
		tc := hydratePostDetailTargetContext(ctx, tx, post, h.log)
		vc = hydratePostDetailRelationship(ctx, tx, vc, post, h.log)
		if enforce := evaluator.EnforcePostDetail(vc, tc, post); !enforce.Allow {
			return entity.ErrPostNotFound
		}
		byPost, counts, taggedErr := h.loadTaggedUserViews(ctx, tx, []uuid.UUID{postID}, 0)
		if taggedErr != nil {
			return taggedErr
		}
		views = byPost[postID]
		total = postApp.TaggedUserCount(postID, counts)
		return nil
	})
	if err != nil {
		if errors.Is(err, entity.ErrPostNotFound) {
			response.NotFound(c, "Post not found")
			return
		}
		h.log.Error("Failed to get post tagged users",
			zap.String("post_id", postID.String()),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to retrieve tagged users")
		return
	}

	response.Success(c, TaggedUserListResponse{
		Data:  postApp.TaggedUserResponses(views),
		Total: total,
	})
}

// GetUserPosts handles GET /api/v1/users/:id/posts
//
// Returns the public active content for a target user. Auth is optional;
// anonymous callers receive the same view as authenticated non-blocked viewers.
//
// Governance overlays applied:
//   - is_hidden = false enforced at repository (hidden/moderated items excluded).
//   - status = 'active' + deleted_at IS NULL enforced at repository.
//   - Bidirectional block: viewer↔target block denies with 403.
//   - Author lifecycle coarsened via viewercontext.CoarsenLifecycle; raw
//     account_status never leaves the handler.
//   - PublicCard emitted on every item via card.author.lifecycle.
//
// Pagination: cursor-based (opaque composite created_at|id). Callers pass the
// next_cursor value from a prior response verbatim as ?cursor=. A null
// next_cursor signals the terminal page.
func (h *PostHandler) GetUserPosts(c *gin.Context) {
	ctx := c.Request.Context()

	// Parse target user UUID.
	targetID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.BadRequest(c, "Invalid user ID")
		return
	}

	// Parse pagination params; clamp limit to [1, 50], default 20.
	limit := 20
	if s := c.Query("limit"); s != "" {
		if n, pErr := strconv.Atoi(s); pErr == nil && n > 0 {
			limit = n
		}
	}
	if limit > 50 {
		limit = 50
	}
	cursor := c.Query("cursor")

	// Validate composite cursor format (created_at|id) at HTTP boundary.
	// Empty cursor is valid (first page). Non-empty cursor must be
	// RFC3339Nano|UUID. Invalid cursor → 400, not silent first-page fallback.
	if cursor != "" {
		parts := strings.SplitN(cursor, "|", 2)
		if len(parts) != 2 {
			response.BadRequest(c, "Invalid cursor format")
			return
		}
		if _, tErr := time.Parse(time.RFC3339Nano, parts[0]); tErr != nil {
			response.BadRequest(c, "Invalid cursor: invalid timestamp")
			return
		}
		if _, uErr := uuid.Parse(parts[1]); uErr != nil {
			response.BadRequest(c, "Invalid cursor: invalid ID")
			return
		}
	}

	// F1-W2 — Canonical Pattern A ViewerContext construction at the
	// HTTP boundary. Replaces the prior silent `var viewerID
	// uuid.UUID; if exists ...` zero-UUID fallback (F6 forbidden
	// pattern). /users/:id/posts is anonymous-permissive per the
	// docstring above; AnonymousViewer is a legitimate outcome and
	// the derived viewerID = uuid.Nil preserves the existing handler
	// semantics — block governance below correctly short-circuits
	// when viewerID is uuid.Nil (anonymous viewers cannot be in a
	// user_blocks relationship by definition).
	vc := constructUserPostViewerContext(c, nil, h.log)
	viewerID := vc.Identity().CanonicalUserID

	// Block governance: deny if a bidirectional block exists between viewer
	// and target. Fail-open on infra error (do not deny on transient DB failure).
	if viewerID != uuid.Nil {
		var blocked bool
		if bErr := h.db.WithTx(ctx, func(tx db.Tx) error {
			var e error
			blocked, e = h.checkBidirectionalBlock(ctx, tx, viewerID, targetID)
			return e
		}); bErr != nil {
			h.log.Warn("block check failed for GetUserPosts",
				zap.String("viewer_id", viewerID.String()),
				zap.String("target_id", targetID.String()),
				zap.Error(bErr),
			)
		} else if blocked {
			response.Forbidden(c, "Post not accessible")
			return
		}
	}

	// Fetch content list via existing service / repository layer.
	// Hidden, deleted, and non-active content excluded at the repository.
	var posts []*entity.Post
	var nextCursorStr string
	if lErr := h.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		posts, nextCursorStr, e = h.postService.ListByAuthor(ctx, tx, targetID, viewerID, limit, cursor)
		return e
	}); lErr != nil {
		h.log.Error("ListByAuthor failed for GetUserPosts",
			zap.String("target_id", targetID.String()),
			zap.Error(lErr),
		)
		response.InternalServerError(c, "Failed to fetch user content")
		return
	}

	if len(posts) == 0 {
		response.Success(c, UserPostListResponse{
			Data:       []PostResponse{},
			NextCursor: nil,
			HasMore:    false,
		})
		return
	}

	// Hydrate the author card once — all items share the same author.
	// Fatal on failure: a zero-value card must never be serialized as data.
	var authorCard publiccard.UserCard
	if hErr := h.db.WithTx(ctx, func(tx db.Tx) error {
		var e error
		authorCard, e = h.buildPostAuthorCardWithLifecycle(ctx, tx, targetID)
		return e
	}); hErr != nil {
		h.log.Error("author card hydration failed for GetUserPosts",
			zap.String("target_id", targetID.String()),
			zap.Error(hErr),
		)
		response.InternalServerError(c, "Failed to fetch user content")
		return
	}

	// Batch-fetch media and build response items in one transaction.
	// A single item's media failure is non-fatal; it degrades to empty media
	// so the rest of the list remains visible.
	items := make([]PostResponse, 0, len(posts))
	if mErr := h.db.WithTx(ctx, func(tx db.Tx) error {
		postIDs := make([]uuid.UUID, 0, len(posts))
		for _, post := range posts {
			postIDs = append(postIDs, post.ID)
		}
		taggedViews, taggedCounts, taggedErr := h.loadTaggedUserViews(ctx, tx, postIDs, 0)
		if taggedErr != nil {
			h.log.Warn("tagged users hydration failed for GetUserPosts",
				zap.String("target_id", targetID.String()),
				zap.Error(taggedErr),
			)
			taggedViews = map[uuid.UUID][]postApp.TaggedUserView{}
			taggedCounts = map[uuid.UUID]int{}
		}
		mentionViews, mentionErr := h.loadMentionOccurrenceViews(ctx, tx, postIDs)
		if mentionErr != nil {
			h.log.Warn("mentions hydration failed for GetUserPosts",
				zap.String("target_id", targetID.String()),
				zap.Error(mentionErr),
			)
			mentionViews = map[uuid.UUID][]postApp.MentionOccurrenceView{}
		}
		for _, ct := range posts {
			media, fetchErr := h.postService.GetPostMedia(ctx, tx, ct.ID)
			if fetchErr != nil {
				h.log.Warn("media fetch failed for content item in GetUserPosts",
					zap.String("post_id", ct.ID.String()),
					zap.Error(fetchErr),
				)
				media = []*entity.PostMedia{}
			}
			var projection *commerceshared.ResourceProjection
			if proj, projErr := h.loadPostResourceProjection(ctx, tx, viewerID, ct.ID); projErr == nil {
				projection = proj
			}
			resp := ToPostResponseWithAuthorAndProjection(ct, media, &authorCard, projection)

			// C7C — canonical engagement hydration, same live-count authority
			// as GET /posts/:id (no stored/denormalized counters).
			var likeCount, commentCount int
			if lc, lcErr := h.postService.GetLikeCount(ctx, tx, ct.ID); lcErr == nil {
				likeCount = lc
			}
			if cc, ccErr := h.postService.GetCommentCount(ctx, tx, ct.ID); ccErr == nil {
				commentCount = cc
			}
			resp.Engagement = &EngagementResponse{LikeCount: likeCount, CommentCount: commentCount}

			// Per-viewer is_liked only for authenticated viewers (anonymous
			// callers omit the field, mirroring content detail).
			if viewerID != uuid.Nil {
				if liked, likedErr := h.postService.IsLiked(ctx, tx, viewerID, ct.ID); likedErr == nil {
					resp.IsLiked = &liked
				}
			}

			// Canonical mention hydration.
			if views := mentionViews[ct.ID]; len(views) > 0 {
				resp.Mentions = postApp.MentionOccurrenceResponses(views)
			}
			attachTaggedUsersToResponse(&resp, taggedViews[ct.ID], postApp.TaggedUserCount(ct.ID, taggedCounts))

			items = append(items, resp)
		}
		return nil
	}); mErr != nil {
		h.log.Warn("media batch transaction failed for GetUserPosts",
			zap.String("target_id", targetID.String()),
			zap.Error(mErr),
		)
	}

	var nextCursorPtr *string
	if nextCursorStr != "" {
		nextCursorPtr = &nextCursorStr
	}

	response.Success(c, UserPostListResponse{
		Data:       items,
		NextCursor: nextCursorPtr,
		HasMore:    nextCursorStr != "",
	})
}

// ============================================================================
// SHARE TO FEED: canonical internal share endpoint
// ============================================================================

// CreateShareRequest holds the request body for sharing an object to feed.
// Single resource-agnostic contract for ALL share types:
// - target_type is required: content | for_sale | auction | profile
// - target_id is the canonical ID of the shared source object
// - caption is optional (Slice A: empty caption succeeds)
type CreateShareRequest struct {
	TargetType string `json:"target_type" binding:"required"` // content | for_sale | auction | profile
	TargetID   string `json:"target_id" binding:"required"`   // Canonical ID of the shared source object
	Caption    string `json:"caption"`
}

// ShareToFeed handles POST /api/v1/shares
//
// - Creates a NEW Post row owned by the sharer (the feed entry)
// - Persists one share_to_feed occurrence identifying the source object
// - Attribution (original_author_id) is server-derived for content shares
// - Source object is NOT mutated and its internals are NOT copied
//
// Authorization:
//   - Any active user can share any displayable object
//   - A content (post) source must be public; followers_only/private sources
//     are rejected by the canonical service rule even for followers/owner
func (h *PostHandler) ShareToFeed(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID from context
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

	// Parse request body strictly. Unknown wire keys (including any legacy
	// repost attribution/preview fields) are rejected; attribution and preview
	// are server-derived, never client-supplied.
	var req CreateShareRequest
	if err := bindStrictPostJSON(c, &req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}

	targetType := entity.ShareTargetType(req.TargetType)
	switch targetType {
	case entity.ShareTargetTypePost,
		entity.ShareTargetTypeForSale,
		entity.ShareTargetTypeAuction,
		entity.ShareTargetTypeProfile:
		// valid share target type
	default:
		response.BadRequest(c, "Invalid target_type: "+req.TargetType)
		return
	}

	targetID, err := uuid.Parse(req.TargetID)
	if err != nil {
		response.BadRequest(c, "Invalid target_id format")
		return
	}

	// Execute share within transaction
	var repost *entity.Post
	err = h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		repost, err = h.postService.CreateShareToFeed(ctx, tx, userID, &postApp.CreateShareToFeedRequest{
			TargetType: targetType,
			TargetID:   targetID,
			Caption:    req.Caption,
		})
		return err
	})

	if err != nil {
		// Map service-level EnsureActive errors to typed 403s so the mobile
		// client can react with the canonical blocked-action UX instead of a
		// generic 500. Route middleware already gates email-verified; this
		// branch covers the account-status half of the doctrine.
		switch {
		case errors.Is(err, auth.ErrAccountSuspended):
			response.Error(c, http.StatusForbidden, "ACCOUNT_SUSPENDED", "Your account has been suspended.")
			return
		case errors.Is(err, auth.ErrAccountBanned):
			response.Error(c, http.StatusForbidden, "ACCOUNT_BANNED", "Your account has been banned.")
			return
		case errors.Is(err, postApp.ErrRepostOriginalNotPublic):
			response.Error(c, http.StatusForbidden, "REPOST_ORIGINAL_NOT_PUBLIC", "Only public posts can be shared to the feed.")
			return
		}
		var targetNotFound *postApp.ShareTargetNotFoundError
		if errors.As(err, &targetNotFound) {
			response.Error(c, http.StatusBadRequest, "SHARE_TARGET_NOT_FOUND", targetNotFound.Error())
			return
		}
		h.log.Error("Failed to share to feed",
			zap.String("user_id", userID.String()),
			zap.String("target_type", req.TargetType),
			zap.String("target_id", req.TargetID),
			zap.Error(err),
		)
		response.InternalServerError(c, "Failed to share to feed")
		return
	}

	// Fetch the author card and resource projection so the response carries
	// the canonical PublicCard and resource_projection blocks. Fatal on
	// hydration failure: a zero-value card must never be serialized as data.
	// The share already committed; the client retries and converges.
	var media []*entity.PostMedia
	var authorCard publiccard.UserCard
	var projection *commerceshared.ResourceProjection
	if hydrateErr := h.db.WithTx(ctx, func(tx db.Tx) error {
		var err error
		authorCard, err = h.buildPostAuthorCardWithLifecycle(ctx, tx, repost.AuthorID)
		if err != nil {
			return err
		}
		projection, err = h.loadPostResourceProjection(ctx, tx, userID, repost.ID)
		return err
	}); hydrateErr != nil {
		h.log.Error("Failed to hydrate share response",
			zap.String("post_id", repost.ID.String()),
			zap.Error(hydrateErr),
		)
		response.InternalServerError(c, "Failed to share to feed")
		return
	}

	// Convert to response DTO
	postResp := ToPostResponseWithAuthorAndProjection(repost, media, &authorCard, projection)
	postResp.Engagement = &EngagementResponse{} // C7C: new share entry, all counts zero
	response.Created(c, postResp)
}
