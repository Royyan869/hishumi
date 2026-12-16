// Wire types for the public For Sale detail endpoint.
// Verified against backend/internal/commerce/forsale/delivery/http:
//   for_sale_handler.go (GetForSale + for_saleToResponseWithSeller)
//   for_sale_response_projection.go (detail additions)
//   commerce/shared/media_wire.go (MediaWireItem shape)

import type { PublicSellerCard } from '@/types/public-card';

export interface ForSaleMediaItem {
  id: string;
  type: string; // "image" | "video" (from media type vocabulary)
  url: string;
  position: number;
  thumbnail_url: string;
  width: number;
  height: number;
  duration: number;
  status: string;
  created_at: string;
  blurhash?: string;
}

export type ForSaleSellerCard = PublicSellerCard;

export interface ForSaleCard {
  id: string;
  title: string;
  thumbnail?: string | null;
  price: number;
  currency?: string | null;
  lifecycle?: string | null;
  seller?: ForSaleSellerCard | null;
}

// `status`/`lifecycle` carry the coarsened public vocabulary
// {active, sold, unavailable}. Kept as string because the backend owns the
// vocabulary and may add values; the UI renders an honest fallback.
export interface ForSaleDetail {
  id: string;
  product_id: string;
  seller_id: string;
  title: string;
  description: string;
  media: ForSaleMediaItem[];
  media_urls: string[];
  variety: string | null;
  size_cm: number | null;
  age_months: number | null;
  gender: string | null;
  breeder: string | null;
  bloodline: string | null;
  certificates: unknown;
  price: number;
  quantity: number;
  /**
   * Canonical inventory identity from the backend (`unique` | `inventory`).
   * `quantity` is the stock fact only — never infer this mode from quantity:
   * an `inventory` listing stays inventory with 1 or 0 remaining, and a
   * `unique` item always has quantity 1.
   */
  inventory_model: 'unique' | 'inventory';
  negotiation_enabled: boolean;
  visibility: string;
  status: string;
  lifecycle: string;
  seller_status: string | null;
  preparation_time: unknown;
  published_at: string | null;
  sold_at: string | null;
  withdrawn_at: string | null;
  created_at: string;
  updated_at: string;
  for_sale: ForSaleCard | null;
  public_origin_line?: string;
  viewer_capabilities?: unknown;
  viewer_negotiation_id?: string;
}

/**
 * GET /api/v1/for-sale envelope payload. Public browse returns active,
 * in-stock listings from market-authority sellers. `total` is the EXACT
 * number of eligible rows for the current filter (a real COUNT over the same
 * predicate as the page query), and `has_more` is the backend's own
 * continuation flag — never re-derive either from page length. Each item is
 * the shared list serializer — a strict subset of the detail shape
 * (`public_origin_line`/`viewer_capabilities` are detail-only).
 */
export interface ForSaleListResponse {
  for_sales: ForSaleDetail[];
  page: number;
  limit: number;
  total: number;
  has_more?: boolean;
}
