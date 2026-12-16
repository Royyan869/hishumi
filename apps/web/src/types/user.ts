// Wire types for the public Profile endpoint (GET /api/v1/users/:id).
//
// Verified against the backend working tree:
//   internal/identity/user/delivery/http/dto/user_response.go (PublicUserResponse)
//   internal/pkg/publiccard/publiccard.go (UserCard)
//   internal/identity/user/application/user_profile_service.go (GetPublicProfile)
//
// The projection is public-safe by construction: it carries NO auth identity
// (email/phone/firebase_uid), NO KYC flags, and NO raw account_status. When the
// identity lifecycle is degraded the backend already suppresses avatar/cover/
// store/social/origin; the web re-applies the same suppression defensively.

/** publiccard.UserCard — the canonical public-safe identity block. */
export interface PublicUserIdentity {
  id: string;
  username?: string;
  avatar_url?: string | null;
  /** Coarsened public lifecycle: "active" | "unavailable" | "removed". */
  lifecycle?: string | null;
  followers_count?: number;
  following_count?: number;
}

/**
 * Optional social handles. Presence of a value is the visibility authority;
 * the whole object is omitted when the target exposes none.
 */
export interface PublicSocialMedia {
  instagram_handle?: string | null;
  facebook_handle?: string | null;
  twitter_handle?: string | null;
  tiktok_handle?: string | null;
}

/**
 * PublicUserResponse — the only permitted public profile projection. Optional
 * pointer fields are omitted from the wire when empty, so consumers must treat
 * them as nullable.
 */
export interface PublicUserProfile {
  id: string;
  username: string;
  bio?: string | null;
  avatar_url?: string | null;
  cover_photo_url?: string | null;
  followers_count: number;
  following_count: number;
  is_seller: boolean;
  roles: string[];
  created_at: string;
  identity?: PublicUserIdentity | null;
  social_media?: PublicSocialMedia | null;
  /** Public reputation badge ("pro" | "elite"); omitted unless gated in. */
  seller_tier?: string | null;
  store_name?: string | null;
  store_image_url?: string | null;
  store_image_updated_at?: string | null;
  /** Buyer-facing origin ("City, Province"); the only public location line. */
  public_origin_line?: string | null;
}
