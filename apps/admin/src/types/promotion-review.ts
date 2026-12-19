// Campaign review types — canonical promotion unified review lifecycle.

export type PromotionContractStatus =
  | 'pending_review'
  | 'prepared'
  | 'active'
  | 'paused'
  | 'finalizing'
  | 'rejected'
  | 'finalized'

export interface PromotionCreativeMedia {
  media_type: 'image' | 'video'
  storage_key: string
  url: string
  thumbnail_url?: string
  sort_order: number
}

export interface PromotionCreative {
  id: string
  contract_id: string
  object_name: string
  headline: string
  description?: string
  cta_type: 'LEARN_MORE' | 'VISIT_WEBSITE' | 'SHOP_NOW' | 'REGISTER' | 'LEGACY_UNSPECIFIED'
  destination_url: string
  normalized_destination_url: string
  content_hash: string
  status: 'active' | 'invalid'
  invalid_reason?: string
  media: PromotionCreativeMedia[]
}

export interface PromotionContract {
  id: string
  seller_id: string
  kind: 'internal' | 'external'
  status: PromotionContractStatus
  budget_rupiah: number
  cpm_rupiah: number
  duration_days: number
  credit_applied_rupiah: number
  amount_due_rupiah: number
  funding_expires_at?: string | null
  planned_start?: string | null
  planned_finish?: string | null
  submitted_at: string
  approved_at?: string | null
  rejected_at?: string | null
  reviewed_at?: string | null
  review_reason?: string | null
  approval_source?: string | null
  placement?: string | null
  city_ids: string[]
  creative?: PromotionCreative | null
}

export interface PromotionReviewListResponse {
  reviews: PromotionContract[]
  count: number
}

export const ctaLabels: Record<string, string> = {
  LEARN_MORE: 'Learn more',
  VISIT_WEBSITE: 'Visit website',
  SHOP_NOW: 'Shop now',
  REGISTER: 'Register',
  LEGACY_UNSPECIFIED: 'Legacy — no public CTA',
}

export const contractStatusLabels: Record<PromotionContractStatus, string> = {
  pending_review: 'Pending Review',
  prepared: 'Awaiting Payment',
  active: 'Active',
  paused: 'Paused',
  finalizing: 'Finalizing',
  rejected: 'Rejected',
  finalized: 'Finalized',
}
