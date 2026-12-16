// ============================================================================
// ADMIN PROMOTION MONITORING TYPES
// Based on GET /api/v1/admin/promotions/contracts
//           GET /api/v1/admin/promotions/contracts/:id
//
// Read-only projections. Money is always an integer Rupiah value from the
// backend; the UI only formats it.
// ============================================================================

export type PromotionContractStatus =
  | 'prepared'
  | 'active'
  | 'paused'
  | 'finalizing'
  | 'finalized'

export type PromotionContractKind = 'internal' | 'external'

/**
 * Canonical lifecycle statuses exposed by the backend
 * (`promotion_contracts.status`). `stopped` is NOT a status: a stopped
 * campaign is `finalized` with terminal_reason SELLER_STOPPED/ADMIN_STOPPED.
 */
export const promotionContractStatuses: PromotionContractStatus[] = [
  'prepared',
  'active',
  'paused',
  'finalizing',
  'finalized',
]

export interface PromotionContractListItem {
  contract_id: string
  seller_id: string
  seller_username: string | null
  seller_email: string

  kind: PromotionContractKind | string
  status: PromotionContractStatus | string

  created_at: string
  planned_start: string | null
  planned_finish: string | null
  finalized_at: string | null

  /** Start of the CURRENT pause. Null unless status is paused. */
  paused_at: string | null
  /** Accumulated completed pause time. The active pause is not included. */
  total_paused_seconds: number
  /** Why the contract most recently entered paused. Null when not recorded. */
  pause_reason: string | null
  /** Why the contract reached finalized. Null while non-terminal. */
  terminal_reason: string | null

  budget_rupiah: number
  cpm_rupiah: number
  duration_days: number
  credit_applied_rupiah: number
  amount_due_rupiah: number

  funding_status: string | null
  direct_funded_rupiah: number
  credit_funded_rupiah: number

  allocation_balance_rupiah: number

  qvi_count: number
  qvi_charge_rupiah: number

  released_to_credit_rupiah: number
  released_to_refund_pending_rupiah: number

  /** Derived operational indicator only — never a lifecycle status. */
  past_planned_finish_awaiting_finalization: boolean
}

export interface PromotionStatusCount {
  status: string
  count: number
}

export interface PromotionContractListResponse {
  contracts: PromotionContractListItem[]
  total_count: number
  status_counts: PromotionStatusCount[]
  page: number
  page_size: number
}

export interface PromotionQVIPeriodPoint {
  /** UTC day, YYYY-MM-DD. */
  date: string
  count: number
  charge_rupiah: number
}

export interface PromotionQVISurfaceBreakdown {
  surface: string
  placement: string
  count: number
  charge_rupiah: number
}

export interface PromotionDeliveryEventCounts {
  included_count: number
  impression_count: number
  click_count: number
}

export interface PromotionTicketStatusCount {
  status: string
  count: number
}

export interface PromotionContractTarget {
  target_type: string
  target_id: string
  position: number
  added_at: string
}

export interface PromotionContractGeography {
  city_id: string
  city_name: string
  province_id: string
}

export interface PromotionBilling {
  id: string
  status: string
  gross_amount: number
  created_at: string
  updated_at: string
}

export interface PromotionContractDetail extends PromotionContractListItem {
  allocation_account_id: string

  qvi_period: PromotionQVIPeriodPoint[]
  qvi_by_surface: PromotionQVISurfaceBreakdown[]
  delivery_events: PromotionDeliveryEventCounts
  ticket_counts: PromotionTicketStatusCount[]

  targets: PromotionContractTarget[]
  geographies: PromotionContractGeography[]

  billing: PromotionBilling | null

  /** Separate from the finalization release split. */
  late_capture_refund_rupiah: number
  /** PROMOTION_ALLOCATION debit movement for promotion_qi. */
  qvi_charge_ledger_rupiah: number
}

// ============================================================================
// PRESENTATION LABELS
// ============================================================================

export const promotionStatusLabels: Record<string, string> = {
  prepared: 'Prepared',
  active: 'Active',
  paused: 'Paused',
  finalizing: 'Finalizing',
  finalized: 'Finalized',
}

export const promotionStatusVariants: Record<
  string,
  'default' | 'success' | 'warning' | 'error' | 'info' | 'pending'
> = {
  prepared: 'pending',
  active: 'success',
  paused: 'warning',
  finalizing: 'warning',
  finalized: 'default',
}

export const promotionKindLabels: Record<string, string> = {
  internal: 'Internal',
  external: 'External',
}

/**
 * Pause reasons are separate from terminal reasons. Null means the backend did
 * not record a cause (historical row), never "manual pause".
 */
export const promotionPauseReasonLabels: Record<string, string> = {
  SELLER_REQUESTED: 'Seller Requested',
  TARGET_INELIGIBLE: 'Target Ineligible',
}

export const promotionPauseReasonVariants: Record<
  string,
  'default' | 'success' | 'warning' | 'error' | 'info' | 'pending'
> = {
  SELLER_REQUESTED: 'info',
  TARGET_INELIGIBLE: 'warning',
}

/**
 * Terminal reasons are separate from lifecycle status. A stopped campaign is
 * finalized with SELLER_STOPPED or ADMIN_STOPPED; it is never a `stopped`
 * status invented by the UI.
 */
export const promotionTerminalReasonLabels: Record<string, string> = {
  PAYMENT_EXPIRED: 'Payment expired',
  FUNDING_FAILED: 'Funding failed',
  SCHEDULE_COMPLETED: 'Schedule completed',
  SELLER_STOPPED: 'Stopped by seller',
  ADMIN_STOPPED: 'Stopped by admin',
  TARGET_INELIGIBLE: 'Target ineligible',
}

export const promotionTerminalReasonVariants: Record<
  string,
  'default' | 'success' | 'warning' | 'error' | 'info' | 'pending'
> = {
  PAYMENT_EXPIRED: 'warning',
  FUNDING_FAILED: 'error',
  SCHEDULE_COMPLETED: 'default',
  SELLER_STOPPED: 'warning',
  ADMIN_STOPPED: 'error',
  TARGET_INELIGIBLE: 'warning',
}

/**
 * UI visibility mirror of the backend's stoppable source states
 * (prepared, active, paused). The backend remains the lifecycle authority and
 * rejects finalizing/finalized campaigns even if this helper is bypassed.
 */
export function canStopPromotionContract(status: string): boolean {
  return status === 'prepared' || status === 'active' || status === 'paused'
}

/** Minimal contract facts required by the admin stop confirmation. */
export type PromotionStopTarget = Pick<
  PromotionContractListItem,
  'contract_id' | 'seller_username' | 'seller_email' | 'kind' | 'status'
>

export const promotionFundingStatusVariants: Record<
  string,
  'default' | 'success' | 'warning' | 'error' | 'info' | 'pending'
> = {
  pending: 'pending',
  paid: 'success',
  failed: 'error',
}

export const promotionTicketStatusVariants: Record<
  string,
  'default' | 'success' | 'warning' | 'error' | 'info' | 'pending'
> = {
  issued: 'pending',
  consumed: 'success',
  invalidated: 'default',
}
