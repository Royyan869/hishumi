/** Canonical backend projection envelope shared by feed, post, and chat. */
export interface ResourceProjectionMedia {
  url: string;
  kind?: string | null;
  width?: number | null;
  height?: number | null;
}

export interface ResourceProjection {
  state: 'LIVE' | 'TOMBSTONE';
  resource_type: 'profile' | 'post' | 'for_sale' | 'auction' | 'order' | string;
  resource_id: string;
  viewer_capabilities?: {
    can_view?: boolean;
    can_interact?: boolean;
    blocked_by_tombstone?: boolean;
  };
  profile?: {
    username?: string;
    avatar_url?: string | null;
    store_name?: string | null;
    /** STAGE 6B: seller flag (backend seller_subscriptions-derived). */
    is_seller?: boolean | null;
    lifecycle?: string;
  };
  post?: {
    caption?: string | null;
    media?: ResourceProjectionMedia[] | null;
    lifecycle?: string;
    created_at?: string;
    author?: {
      id?: string;
      username?: string;
      avatar_url?: string | null;
      lifecycle?: string | null;
    } | null;
    nested_resource?: { resource_type: string; resource_id: string } | null;
  };
  for_sale?: {
    title?: string;
    media?: ResourceProjectionMedia[] | null;
    thumbnail_url?: string | null;
    price?: { amount?: number; currency?: string };
    status?: string;
    /** STAGE 4C: canonical product-level attribute, viewer-independent. */
    negotiation_enabled?: boolean | null;
    seller?: { username?: string; farm_name?: string | null } | null;
  };
  auction?: {
    title?: string;
    media?: ResourceProjectionMedia[] | null;
    thumbnail_url?: string | null;
    current_bid?: number | null;
    buy_now_price?: number | null;
    end_at?: string;
    lifecycle?: string;
    /** Canonical outcome authority (STAGE 4A): 'bid_win' | 'buy_now' | absent. */
    settlement_method?: string | null;
    seller?: { user?: { username?: string }; farm_name?: string | null } | null;
  };
  order?: {
    order_number?: string;
    thumbnail_url?: string | null;
    total?: { amount?: number; currency?: string };
  };
}
