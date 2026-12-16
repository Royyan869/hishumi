package application

import (
	"time"

	"github.com/google/uuid"
	commerceshared "github.com/hishumi/backend/internal/commerce/shared"
	"github.com/hishumi/backend/internal/pkg/mediaref"
	"github.com/hishumi/backend/internal/pkg/publiccard"
	"github.com/hishumi/backend/internal/platform/mediaresolve"
	"github.com/hishumi/backend/internal/social/post/entity"
)

// CommentMediaResponse represents a foto+video attachment on a comment.
type CommentMediaResponse struct {
	ID           uuid.UUID `json:"id"`
	StorageKey   string    `json:"storage_key"`
	MediaURL     string    `json:"media_url"`
	MediaType    string    `json:"media_type"`
	Position     int       `json:"position"`
	ThumbnailURL string    `json:"thumbnail_url,omitempty"`
	Blurhash     *string   `json:"blurhash,omitempty"`
	DurationMs   *int      `json:"duration_ms,omitempty"`
	Width        *int      `json:"width,omitempty"`
	Height       *int      `json:"height,omitempty"`
	Status       string    `json:"status"`
}

// CommentReference is the identity-only reference attached to a Comment.
// Display data (title, price, status, media) comes from ResourceProjection and
// is never copied into this field.
type CommentReference struct {
	TargetType entity.ShareTargetType `json:"targetType"`
	TargetID   string                 `json:"targetId"`
}

// CommentResponse represents a comment with its optional canonical resource
// projection (commerce-reference comments only).
// This is the response format for comment list and detail endpoints.
//
// PUBLIC BOUNDARY (Phase 2A):
//   - `author` is the canonical CommentAuthorCard (publiccard.UserCard).
//     JSON shape matches the previous authorref.AuthorRef so this is a
//     drop-in replacement; the difference is doctrinal — the card is the
//     canonical exposure type, not an "additive ref".
// CommentEngagement carries batched engagement counts for a comment.
// All counts are viewer-independent global aggregates (same authority family
// as post EngagementResponse); only isLiked is viewer-specific and is omitted
// for anonymous readers. Pointer fields distinguish unavailable (nil, hidden)
// from genuine zero (non-nil, rendered).
type CommentEngagement struct {
	LikeCount  *int  `json:"likeCount,omitempty"`
	ReplyCount *int  `json:"replyCount,omitempty"`
	IsLiked    *bool `json:"isLiked,omitempty"`
}

type CommentResponse struct {
	ID       uuid.UUID `json:"id"`
	TargetID uuid.UUID `json:"target_id"`
	AuthorID uuid.UUID `json:"author_id"`
	// Author info embedded for proper UI rendering (legacy flat fields).
	AuthorUsername  string  `json:"author_username,omitempty"`
	AuthorAvatarURL *string `json:"author_avatar_url,omitempty"`
	// Canonical CommentAuthorCard (Phase 2A PublicCard landing).
	Author    *publiccard.UserCard `json:"author,omitempty"`
	Body      *string              `json:"body,omitempty"`
	Type      string               `json:"type"`
	ParentID  *uuid.UUID           `json:"parent_id,omitempty"` // Set for replies
	Reference *CommentReference    `json:"reference,omitempty"`
	// ResourceProjection is the viewer-aware envelope for a commerce-reference
	// comment (for_sale / auction), resolved by the canonical projection
	// authority — LIVE payload or TOMBSTONE. The legacy `forSale` snapshot
	// preview has no consumer and is deleted; comments answer exactly like
	// chat, content detail, feed and search.
	ResourceProjection *commerceshared.ResourceProjection `json:"resource_projection,omitempty"`
	Engagement *CommentEngagement `json:"engagement,omitempty"`
	Media              []CommentMediaResponse             `json:"media,omitempty"` // foto+video attachments (max 5)
	// Mentions is the canonical Comment Mention projection: every occurrence
	// from mention_occurrences, ordered by start_offset. Repeated occurrences
	// of the same user remain separate entries. Omitted when there are none.
	Mentions  []MentionOccurrenceResponse `json:"mentions,omitempty"`
	CreatedAt time.Time                   `json:"created_at"`
	// EditedAt is the canonical edit marker for a comment body: non-nil ONLY
	// after the author edits the comment. It is independent of updated_at
	// (which soft-delete / moderation restore also mutate). Omitted when the
	// comment has never been edited.
	EditedAt  *time.Time `json:"edited_at,omitempty"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// NewCommentResponse creates a comment response from a comment entity.
// For commerce-reference comments, the viewer-aware resource projection should
// be provided separately by the caller (canonical projection authority).
// Author info (username, avatar) should be provided for proper UI rendering.
//
// E3.2 — authorLifecycle is the coarsened public user lifecycle for the
// comment author, sourced upstream from users.account_status +
// users.deleted_at via viewercontext.CoarsenLifecycle. Pass an empty
// string when the surface has not hydrated lifecycle truth; the embedded
// UserCard will then carry a nil Lifecycle slot (legacy / rollback-safe
// shape). Non-empty values MUST be one of {"active", "unavailable",
// "removed"}; raw enum strings (e.g. "suspended", "banned") MUST NEVER
// flow into this parameter — coarsening is the caller's responsibility.
func NewCommentResponse(
	comment *entity.Comment,
	projection *commerceshared.ResourceProjection,
	authorUsername string,
	authorAvatarURL *string,
	authorLifecycle string,
) *CommentResponse {
	return NewCommentResponseWithMedia(comment, projection, nil, authorUsername, authorAvatarURL, authorLifecycle)
}

// NewCommentResponseWithMedia is the foto+video-aware variant.
func NewCommentResponseWithMedia(
	comment *entity.Comment,
	projection *commerceshared.ResourceProjection,
	media []*entity.CommentMedia,
	authorUsername string,
	authorAvatarURL *string,
	authorLifecycle string,
) *CommentResponse {
	// ONE avatar authority: the persisted reference (storage key or fresh/expired
	// read URL) is projected onto its canonical readable URL here, once, and
	// feeds both the card and the flat field, so they can never disagree.
	authorAvatarURL = mediaresolve.ResolveOptional(authorAvatarURL)
	// Canonical CommentAuthorCard mirrors the hydrated values that populate
	// the canonical author card.
	//
	// PUBLIC BOUNDARY: DisplayName is always nil on this surface. The
	// upstream query in fetchCommentAuthorsInfo previously COALESCE'd
	// p.full_name (KYC/private data) into the name column, which leaked
	// through DisplayName whenever a user had filled in their legal name.
	// publiccard.NewWithLifecycle does not accept a display_name source —
	// DisplayName stays nil by construction.
	//
	// E3.2 — Lifecycle is now populated from the coarsened public state
	// computed at the comment_handler prosection layer. The wire slot
	// flips from null → {"active" | "unavailable"} for live users.
	// "removed" remains structurally unreachable for now because the
	// comment SQL still filters `WHERE u.deleted_at IS NULL` (a
	// deliberate scope boundary — relaxing that filter is a separate
	// doctrine decision and is out of scope for E3.2).
	authorCard := publiccard.NewWithLifecycle(
		comment.AuthorID,
		authorUsername,
		authorAvatarURL,
		authorLifecycle,
	)
	resp := &CommentResponse{
		ID:              comment.ID,
		TargetID:        comment.TargetID,
		AuthorID:        comment.AuthorID,
		AuthorUsername:  authorUsername,
		AuthorAvatarURL: authorAvatarURL,
		Author:          &authorCard,
		Body:            comment.Body,
		Type:            string(comment.Type),
		ParentID:        comment.ParentID, // Include parent_id for reply threading
		CreatedAt:       comment.CreatedAt,
		EditedAt:        comment.EditedAt,
		DeletedAt:       comment.DeletedAt,
	}

	// Reference is identity only. The display envelope is ResourceProjection.
	if comment.Reference != nil {
		resp.Reference = &CommentReference{
			TargetType: comment.Reference.TargetType,
			TargetID:   comment.Reference.TargetID,
		}
	}

	// Commerce-reference comments carry the canonical viewer-aware envelope
	// (LIVE or TOMBSTONE) instead of a snapshot preview.
	if comment.IsCommerceReference() && projection != nil {
		resp.ResourceProjection = projection
	}

	// Foto+video attachments resolve onto the canonical CloudFront read URL
	// like every other media surface — raw persisted references must never
	// reach the wire (a raw S3 URL 403s once the bucket sits behind OAC).
	if len(media) > 0 {
		resp.Media = make([]CommentMediaResponse, 0, len(media))
		for _, m := range media {
			item := CommentMediaResponse{
				ID:         m.ID,
				StorageKey: m.StorageKey,
				MediaURL:   commerceshared.ResolveReadableMediaReference(m.MediaURL),
				MediaType:  string(m.MediaType),
				Position:   m.Position,
				Blurhash:   m.Blurhash,
				DurationMs: m.DurationMs,
				Width:      m.Width,
				Height:     m.Height,
				Status:     string(mediaref.NormalizeStatus(m.Status)),
			}
			// Display thumbnail: persisted derivative only, otherwise the
			// original (image) / empty + processing (video). Never synthesized.
			item.ThumbnailURL = commerceshared.DisplayThumbnailURL(
				m.MediaURL, string(m.MediaType), m.Status, m.ThumbnailURL,
			)
			resp.Media = append(resp.Media, item)
		}
	}

	return resp
}
