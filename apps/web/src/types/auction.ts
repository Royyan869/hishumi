// Wire types for the public Auction detail + bids endpoints.
//
// Verified against the backend working tree:
//   internal/commerce/auction/delivery/http/auction_handler.go
//     (auctionToResponseWithSeller, auctionToDetailResponseWithSeller,
//      ListBids + bidToResponseWithBidderCard)
//   internal/commerce/auction/delivery/http/auction_detail_response_projection.go
//   internal/pkg/publiccard/{auction_card,publiccard,seller_card}.go
//   internal/commerce/shared/media_wire.go (identical media shape to For Sale)

import type { PublicSellerCard, PublicUserCard } from '@/types/public-card';

export interface AuctionMediaItem {
  id: string;
  type: string; // "image" | "video"
  url: string;
  position: number;
  thumbnail_url: string;
  width: number | null;
  height: number | null;
  duration: number | null;
  status: string;
  created_at: string;
  blurhash?: string;
}

/** publiccard.UserCard — the canonical public-safe bidder identity. */
export type AuctionUserCard = PublicUserCard;
export type AuctionSellerCard = PublicSellerCard;

/** publiccard.AuctionCard — the nested coarsened card. */
export interface AuctionCard {
  id: string;
  title: string;
  thumbnail_url?: string | null;
  current_bid?: number | null;
  buy_now_price?: number | null;
  end_at: string;
  lifecycle?: string | null;
  seller?: AuctionSellerCard | null;
}

export interface AuctionViewerCapabilities {
  role?: string;
  can_manage?: boolean;
  can_edit?: boolean;
  can_promote?: boolean;
  can_chat?: boolean;
  can_negotiate?: boolean;
  can_buy?: boolean;
  can_bid?: boolean;
  can_buy_now?: boolean;
}

/**
 * `settlement_method` is the authority that distinguishes a completed sale:
 * 'bid_win' | 'buy_now' | null (no committed settlement). `current_winner_id`
 * is NOT the sole sold signal (a settled Buy Now has no winner).
 */
export type AuctionSettlementMethod = 'bid_win' | 'buy_now' | null;

export interface AuctionDetail {
  id: string;
  seller_id: string;
  product_id: string;
  title: string;
  description: string;
  start_price: number;
  bid_increment: number;
  buy_now_price: number | null;
  start_at: string;
  end_at: string;
  current_bid: number | null;
  /** Raw bid-winner id. NEVER rendered as public identity. */
  current_winner_id: string | null;
  settlement_method: AuctionSettlementMethod;
  /** Public phase vocabulary: scheduled|active|waiting_settlement|ended|cancelled. */
  status: string;
  lifecycle: string;
  seller_status: string | null;
  created_at: string;
  updated_at: string;
  media: AuctionMediaItem[];
  media_urls: string[];
  auction: AuctionCard | null;
  variety?: string | null;
  size_cm?: number | null;
  age_months?: number | null;
  gender?: string | null;
  breeder?: string | null;
  bloodline?: string | null;
  certificates?: unknown;
  preparation_time?: unknown;
  public_origin_line?: string;
  viewer_capabilities?: AuctionViewerCapabilities | null;
  /** True total bid count (detail endpoint adds it). */
  bid_count?: number;
}

export interface AuctionBid {
  id: string;
  auction_id: string;
  /** Raw bidder UUID — a navigation key, never rendered as identity. */
  bidder_id: string;
  amount: number;
  created_at: string;
  bidder: AuctionUserCard | null;
}

/** GET /api/v1/auctions/:id/bids envelope payload. */
export interface AuctionBidsResponse {
  auction_id: string;
  bids: AuctionBid[];
  count: number;
  total: number;
}

/**
 * GET /api/v1/auctions envelope payload. Default browse is public discovery
 * (scheduled/active, market-authority sellers only) with cursor pagination.
 * Each item is the shared list serializer — a strict subset of the detail
 * shape (`public_origin_line`/`viewer_capabilities` are detail-only).
 */
export interface AuctionListResponse {
  data: AuctionDetail[];
  next_cursor: string;
  has_more: boolean;
}
