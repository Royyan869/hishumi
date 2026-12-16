import { api } from './client'
import type { PromotionContract, PromotionReviewListResponse } from '@/types/promotion-review'

// ============================================================================
// CAMPAIGN REVIEW API
// Capability: promotion.contract.review
// ============================================================================

export async function listPromotionReviews(params?: {
  limit?: number
  offset?: number
}): Promise<PromotionReviewListResponse> {
  const q = new URLSearchParams()
  if (params?.limit) q.append('limit', String(params.limit))
  if (params?.offset) q.append('offset', String(params.offset))
  const qs = q.toString()
  const resp = await api.get<{ data: PromotionReviewListResponse }>(
    `/api/v1/admin/promotions/reviews${qs ? `?${qs}` : ''}`
  )
  return resp.data
}

export async function approvePromotionCampaign(id: string): Promise<PromotionContract> {
  const resp = await api.post<{ data: { contract: PromotionContract } }>(
    `/api/v1/admin/promotions/contracts/${id}/approve`,
    {}
  )
  return resp.data.contract
}

export async function rejectPromotionCampaign(id: string, reason: string): Promise<PromotionContract> {
  const resp = await api.post<{ data: { contract: PromotionContract } }>(
    `/api/v1/admin/promotions/contracts/${id}/reject`,
    { reason }
  )
  return resp.data.contract
}

export async function invalidatePromotionCreative(id: string, reason: string): Promise<void> {
  await api.post(`/api/v1/admin/promotions/contracts/${id}/creative/invalidate`, { reason })
}

export async function restorePromotionCreative(id: string): Promise<void> {
  await api.post(`/api/v1/admin/promotions/contracts/${id}/creative/restore`, {})
}
