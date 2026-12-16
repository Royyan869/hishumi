// ============================================================================
// ORDER TYPES - Based on backend API responses
// ============================================================================

/**
 * Order status values from backend
 */
export type OrderStatus =
  | 'pending_payment'
  | 'paid'
  | 'shipped'
  | 'completed'
  | 'cancelled'
  | 'cancelled_timeout'
  | 'expired'
  | 'refunded'
  | 'partially_refunded'

/**
 * Escrow status values from backend
 */
export type EscrowStatus = 'holding' | 'released' | 'refunded'

/**
 * Source type values from backend
 */
export type SourceType = 'for_sale' | 'auction' | 'negotiation'

// Status constants to avoid hardcoded strings
export const ORDER_STATUS = {
  PENDING_PAYMENT: 'pending_payment',
  PAID: 'paid',
  SHIPPED: 'shipped',
  COMPLETED: 'completed',
  CANCELLED: 'cancelled',
  CANCELLED_TIMEOUT: 'cancelled_timeout',
  EXPIRED: 'expired',
  REFUNDED: 'refunded',
  PARTIALLY_REFUNDED: 'partially_refunded',
} as const

export const ESCROW_STATUS = {
  HOLDING: 'holding',
  RELEASED: 'released',
  REFUNDED: 'refunded',
} as const

export const SOURCE_TYPE = {
  FOR_SALE: 'for_sale',
  AUCTION: 'auction',
  NEGOTIATION: 'negotiation',
} as const

/**
 * Order list item (from GET /api/v1/admin/orders)
 */
export interface OrderListItem {
  id: string
  order_number: string
  buyer_id: string
  seller_id: string
  source_type: SourceType
  status: OrderStatus
  subtotal: number
  shipping_total: number
  commission_amount: number
  service_fee_amount: number
  total_payable_amount: number
  buyer_funded_base_amount: number
  // Derived from the immutable order media snapshot at read time.
  media_thumbnail_url?: string | null
  created_at: string
  // Computed fields for display
  buyer_username?: string | null
  buyer_avatar?: string | null
  seller_username?: string | null
  seller_farm_name?: string | null
  seller_avatar?: string | null
}

/**
 * Order list response
 */
export interface OrdersListResponse {
  orders: OrderListItem[]
}

/**
 * Order item detail
 */
export interface OrderItemDetail {
  product_id: string
  product_title: string
  quantity: number
  unit_price: number
  subtotal: number
}

/**
 * Shipping address detail (destination — location from address_snapshot,
 * recipient contact from frozen order columns)
 */
export interface ShippingAddressDetail {
  id?: string | null
  recipient_name: string
  recipient_phone: string
  province: string
  city: string
  address: string
  postal_code: string
  notes?: string | null
}

/**
 * Shipping origin detail (seller's location from origin_snapshot,
 * sender contact from frozen order columns)
 */
export interface ShippingOriginDetail {
  sender_name: string
  sender_phone: string
  province: string
  city: string
  district?: string | null
  village?: string | null
  address: string
  postal_code: string
  notes?: string | null
}

/**
 * Refund summary (within order context).
 * Surfaces gateway settlement state for admin visibility.
 */
export interface RefundSummary {
  id: string
  status: string
  reason: string
  gateway_status: 'unsubmitted' | 'pending' | 'succeeded' | 'failed'
  gateway_attempts: number
  gateway_refund_id?: string | null
  last_gateway_error?: string | null
  requested_amount: number
  created_at: string
  updated_at: string
}

/**
 * Timeline event
 */
export interface TimelineEvent {
  event: string
  timestamp: string
  actor_id?: string | null
  actor_name?: string | null
  metadata?: Record<string, unknown> | null
}

/**
 * Full order detail (from GET /api/v1/admin/orders/:id)
 */
export interface OrderDetail {
  id: string
  order_number: string
  buyer_id: string
  seller_id: string
  source_type: SourceType
  source_id: string
  // source_status: current governance status of the underlying fixed-price sale/auction
  // at query time (read-only). Nil for negotiation orders.
  source_status?: string | null
  status: OrderStatus
  // Live view of the canonical escrow row (escrows table — sole authority).
  // Absent/empty for unpaid orders (they never have an escrow row).
  escrow_status?: EscrowStatus | null
  subtotal: number
  shipping_total: number
  commission_amount: number
  service_fee_amount?: number
  total_payable_amount?: number
  buyer_funded_base_amount: number
  refunded_amount: number
  // Derived from the immutable order media snapshot (orders.media_snapshot)
  // through the canonical media resolver. One order-level display image.
  media_thumbnail_url?: string | null
  shipping_option?: string | null
  tracking_number?: string | null
  auto_release_at?: string | null
  created_at: string
  updated_at: string
  // Payment info
  payment?: {
    gross_amount: number
    service_fee_amount?: number
  } | null
  // User info
  buyer_username?: string | null
  buyer_avatar?: string | null
  seller_username?: string | null
  seller_farm_name?: string | null
  seller_avatar?: string | null
  // Items
  items?: OrderItemDetail[]
  // Shipping source + origin (I1-C1: where shipping cost originated + seller origin)
  shipping_source?: 'for_sale' | 'shipping_quote' | null
  shipping_origin?: ShippingOriginDetail | null
  // Shipping address
  shipping_address?: ShippingAddressDetail | null
  // Refund info (if exists)
  refund?: RefundSummary | null
  // Timeline
  timeline?: TimelineEvent[]
}

/**
 * Orders query parameters
 */
export interface OrdersQueryParams {
  status?: OrderStatus | ''
  source?: SourceType | ''
  date_from?: string
  date_to?: string
  page?: number
  page_size?: number
  search?: string
}

// ============================================================================
// LABELS & VARIANTS
// ============================================================================

export const orderStatusLabels: Record<OrderStatus, string> = {
  pending_payment: 'Pending Payment',
  paid: 'Paid',
  shipped: 'Shipped',
  completed: 'Completed',
  cancelled: 'Cancelled',
  cancelled_timeout: 'Cancelled (Timeout)',
  expired: 'Expired',
  refunded: 'Refunded',
  partially_refunded: 'Partially Refunded',
}

export const orderStatusVariants: Record<OrderStatus, 'success' | 'warning' | 'error' | 'info' | 'pending'> = {
  pending_payment: 'pending',
  paid: 'info',
  shipped: 'info',
  completed: 'success',
  cancelled: 'error',
  cancelled_timeout: 'error',
  expired: 'error',
  refunded: 'warning',
  partially_refunded: 'warning',
}

export const escrowStatusLabels: Record<EscrowStatus, string> = {
  holding: 'Holding',
  released: 'Released',
  refunded: 'Refunded',
}

export const escrowStatusVariants: Record<EscrowStatus, 'success' | 'warning' | 'error' | 'info' | 'pending'> = {
  holding: 'pending',
  released: 'success',
  refunded: 'warning',
}

export const sourceTypeLabels: Record<SourceType, string> = {
  for_sale: 'For Sale',
  auction: 'Auction',
  negotiation: 'Negotiation',
}

// Source status labels — covers all fixed-price sale and auction status values.
export const sourceStatusLabels: Record<string, string> = {
  // Fixed-price sale statuses
  draft: 'Draft',
  active: 'Active',
  sold: 'Sold',
  withdrawn: 'Withdrawn',
  // Auction statuses
  scheduled: 'Scheduled',
  waiting_settlement: 'Waiting Settlement',
  expired_bnr: 'Expired (BNR)',
  ended: 'Ended',
  cancelled: 'Cancelled',
}

export const sourceStatusVariants: Record<string, 'success' | 'warning' | 'error' | 'info' | 'default'> = {
  // Fixed-price sale
  draft: 'default',
  active: 'success',
  sold: 'info',
  withdrawn: 'error',
  // Auction
  scheduled: 'info',
  waiting_settlement: 'warning',
  expired_bnr: 'error',
  ended: 'default',
  cancelled: 'error',
}
