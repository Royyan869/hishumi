// Wire types for the public Post detail endpoint (GET /api/v1/posts/:id).
//
// Verified against the backend working tree:
//   internal/social/post/delivery/http/post_handler.go
//     (PostResponse, MediaResponse, ToPostResponseWithAuthorAndProjection)
//   internal/social/post/application/post_service.go
//     (GetPostVisibleToViewer — public / followers_only / private)
//   internal/pkg/publiccard (UserCard, PostCard) + internal/pkg/mediaref.MediaRef
//
// Public-safe by construction: the endpoint is anonymous-permissive but
// non-leaking — not-found, private, followers-only (anonymous), deleted,
// hidden, blocked, and evaluator-denied all collapse to HTTP 404. The response
// carries NO raw internal enum and NO hidden flag.
import type { ResourceProjection } from '@/types/resource-projection';

export interface PostMedia {
  id: string;
  url: string;
  /** "image" | "video" */
  type: string;
  position: number;
  blurhash?: string | null;
  thumbnail_url?: string | null;
  duration_ms?: number | null;
  width?: number | null;
  height?: number | null;
  status: string;
}

/** publiccard.UserCard — the canonical public-safe author identity. */
export interface PostAuthorCard {
  id: string;
  username?: string;
  avatar_url?: string | null;
  lifecycle?: string | null;
  followers_count?: number;
  following_count?: number;
}

/** publiccard.PostCard — the nested coarsened card (additive seam). */
export interface PostCard {
  id: string;
  type: string;
  caption?: string | null;
  media?: { url: string }[] | null;
  lifecycle?: string | null;
  created_at: string;
  author?: PostAuthorCard | null;
  shared_for_sale?: unknown;
  shared_auction?: unknown;
}

export interface PostEngagement {
  likeCount: number;
  commentCount: number;
}

export interface PostLocation {
  city: string;
  province: string;
}

export interface PostDetail {
  id: string;
  /** Raw author UUID — a navigation key, never rendered as identity. */
  author_id: string;
  caption: string;
  media: PostMedia[];
  tags?: string[];
  location?: PostLocation | null;
  visibility?: string;
  /** Coarsened public lifecycle: active | unavailable | removed. */
  status: string;
  lifecycle?: string;
  created_at: string;
  updated_at: string;
  original_author_id?: string | null;
  engagement?: PostEngagement | null;
  is_liked?: boolean | null;
  card?: PostCard | null;
  mentioned_user_ids?: string[] | null;
  resource_projection?: ResourceProjection | null;
}

/**
 * A single comment on a Post post (GET /api/v1/posts/:id/comments).
 * Verified against backend CommentResponse
 * (internal/social/post/application/comment_response.go):
 * public-safe author card (publiccard.UserCard), body, thread parent, and
 * created_at. `body` is a pointer on the wire (media-only comments omit it).
 *
 * Commerce-reference comments (`type === 'commerce_reference'`) carry an
 * identity-only `reference` plus the viewer-aware `resource_projection`
 * envelope (LIVE payload or TOMBSTONE) for `for_sale` / `auction` targets —
 * the ONLY reference types the backend persists for comments. Display data
 * always comes from `resource_projection`; `reference` alone is never enough
 * to render a resource. `media` / `mentions` remain out of scope for this
 * read-only text+commerce list slice.
 */
export interface PostComment {
  id: string;
  /** Raw author UUID — a navigation key, never rendered as identity. */
  author_id: string;
  /** Public-safe author identity (publiccard.UserCard shape). */
  author?: PostAuthorCard | null;
  body?: string | null;
  parent_id?: string | null;
  created_at: string;
  /** 'normal' | 'commerce_reference' — mirrors backend CommentType. */
  type?: string | null;
  /** Identity-only reference (targetType/targetId) — never display truth. */
  reference?: {
    targetType?: string | null;
    targetId?: string | null;
  } | null;
  /** Viewer-aware LIVE|TOMBSTONE envelope (commerce-reference only). */
  resource_projection?: ResourceProjection | null;
  /**
   * Embedded engagement (backend `CommentResponse.engagement`).
   * likeCount: likes on this comment (top-level and replies).
   * replyCount: direct replies (top-level only; always 0/absent for replies).
   * isLiked: viewer's like state when authenticated; never rendered as a
   * Web control (read-only surface). All fields nullable: null/missing hides
   * the number, 0 renders as 0. Never coerce null to zero.
   */
  engagement?: CommentEngagement | null;
}

/** Embedded per-comment engagement — mirrors backend CommentEngagement. */
export interface CommentEngagement {
  likeCount?: number | null;
  replyCount?: number | null;
  isLiked?: boolean | null;
}

/**
 * GET /api/v1/posts/:id/comments envelope payload. Ordered by created_at
 * ASC (repository cursor). `next_cursor` is present only when more
 * pages exist; `limit` echoes the server-applied page size (default 20, max 50).
 */
export interface PostCommentsResponse {
  comments: PostComment[];
  limit: number;
  next_cursor?: string;
}

/**
 * GET /api/v1/users/:id/posts envelope payload. Items use the SAME
 * PostResponse serializer as the Post detail endpoint
 * (ToPostResponseWithAuthorAndProjection in post_handler.go), so the
 * item type is PostDetail — no parallel DTO. Ordered created_at DESC with
 * an opaque composite `next_cursor` (null on the terminal page) and
 * `has_more` from a LIMIT+1 probe (limit default 20, max 50). Unknown users
 * return an honest empty list from the backend — the profile read is the
 * identity gate, not this list.
 */
export interface UserPostsResponse {
  data: PostDetail[];
  next_cursor: string | null;
  has_more: boolean;
}
