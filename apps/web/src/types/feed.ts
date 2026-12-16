// Wire types for the public content feed endpoint (GET /api/v1/feed).
//
// Verified against the backend working tree:
//   internal/social/feed/delivery/http/feed_handler.go (GetFeed — Guest Home:
//   AnonymousViewer → global public content discovery; cursor pagination)
//   internal/social/feed/delivery/http/feed_share_projection.go
//     (feedItemToResponseCanonicalWithProjection — item wire shape)
//   internal/social/feed/entity/feed_item.go (FeedMedia, FeedResult)
//   internal/pkg/publiccard (UserCard author card)
//
// The feed item is a PROJECTION of Post, not the canonical Post
// detail shape: the text column is `body` (SQL alias of posts.caption),
// author identity is the embedded `author` UserCard plus flat legacy
// `author_username`/`author_avatar` fields, and engagement is emitted ONLY
// as the canonical `engagement` object (`likeCount` / `commentCount`).
// Anonymous viewers receive public discovery without promotions. Repost
// resource_projection is included and independently visibility-filtered by
// the canonical projection resolver.
import type { ResourceProjection } from '@/types/resource-projection';

export interface FeedMediaItem {
  url: string;
  /** "image" | "video" */
  type: string;
  position: number;
  kind?: string | null;
  width?: number | null;
  height?: number | null;
  duration_ms?: number | null;
  status?: string | null;
  /** Lambda thumbnail variant — the surface list cards render. */
  thumbnail_url?: string | null;
  blurhash?: string | null;
}

/** publiccard.UserCard — the canonical public-safe author identity. */
export interface FeedAuthorCard {
  id: string;
  username?: string;
  avatar_url?: string | null;
  /** Coarsened public lifecycle: "active" | "unavailable" | "removed". */
  lifecycle?: string | null;
  followers_count?: number;
  following_count?: number;
}

export interface FeedEngagement {
  commentCount?: number;
  likeCount?: number;
}

/** One organic content item in the feed (`type` is "post" | "repost"). */
export interface FeedPostItem {
  id: string;
  /** Raw author UUID — a navigation key, never rendered as identity. */
  author_id: string;
  type: string;
  /** Coarsened public lifecycle on the wire `status` slot. */
  status: string;
  lifecycle?: string | null;
  visibility?: string;
  /** Post text (SQL alias of posts.caption). */
  body: string;
  caption?: string;
  created_at: string;
  updated_at: string;
  media: FeedMediaItem[];
  author?: FeedAuthorCard | null;
  /** Legacy flat author fields kept on the wire alongside the card. */
  author_username?: string;
  author_avatar?: string | null;
  /** Canonical engagement projection (ONE representation for Feed). */
  engagement?: FeedEngagement | null;
  original_author_id?: string | null;
  original_author_lifecycle?: string | null;
  resource_projection?: ResourceProjection | null;
}

/**
 * GET /api/v1/feed envelope payload. Cursor-paginated (`next_cursor` is an
 * opaque token; null on the terminal page; `has_more` from a LIMIT+1 probe).
 * The Home slice reads the first page only and never sends a cursor.
 */
export interface FeedListResponse {
  data: FeedPostItem[];
  next_cursor?: string | null;
  has_more?: boolean;
}
