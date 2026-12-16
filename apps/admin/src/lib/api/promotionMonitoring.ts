import { api } from './client'
import type {
  PromotionContractDetail,
  PromotionContractListResponse,
} from '@/types/promotion-monitoring'

// ============================================================================
// ADMIN PROMOTION MONITORING API
//
// Backend:
//   GET  /api/v1/admin/promotions/contracts        (finance.withdraw.read)
//   GET  /api/v1/admin/promotions/contracts/:id    (finance.withdraw.read)
//   POST /api/v1/admin/promotions/contracts/:id/stop
//        (promotion.contract.stop)
//
// The stop route reads no request body. The canonical lifecycle remains on the
// backend: this client only submits the action and the UI re-reads the
// campaign afterwards.
// ============================================================================

export interface PromotionContractListParams {
  page?: number
  page_size?: number
  status?: string
  kind?: string
  seller_id?: string
  created_from?: string
  created_to?: string
}

/**
 * List promotion contracts with monitoring aggregates.
 * GET /api/v1/admin/promotions/contracts
 */
export async function getPromotionContracts(
  params?: PromotionContractListParams
): Promise<PromotionContractListResponse> {
  const queryParams = new URLSearchParams()
  queryParams.append('page', String(params?.page ?? 1))
  queryParams.append('page_size', String(params?.page_size ?? 20))
  if (params?.status) queryParams.append('status', params.status)
  if (params?.kind) queryParams.append('kind', params.kind)
  if (params?.seller_id) queryParams.append('seller_id', params.seller_id)
  if (params?.created_from) queryParams.append('created_from', params.created_from)
  if (params?.created_to) queryParams.append('created_to', params.created_to)

  const resp = await api.get<{ data: PromotionContractListResponse }>(
    `/api/v1/admin/promotions/contracts?${queryParams.toString()}`
  )
  return resp.data
}

/**
 * Read one promotion contract's full monitoring projection.
 * GET /api/v1/admin/promotions/contracts/:id
 */
export async function getPromotionContract(contractId: string): Promise<PromotionContractDetail> {
  const resp = await api.get<{ data: { contract: PromotionContractDetail } }>(
    `/api/v1/admin/promotions/contracts/${encodeURIComponent(contractId)}`
  )
  return resp.data.contract
}

export interface AdminStopPromotionResponse {
  message: string
  contract_id: string
}

/**
 * Stop a promotion campaign under the dedicated admin authority.
 *
 * POST /api/v1/admin/promotions/contracts/:id/stop
 * Requires: promotion.contract.stop
 *
 * The backend keeps lifecycle authority: it finalizes the campaign, records
 * ADMIN_STOPPED, and releases the remaining allocation exactly once. Callers
 * must re-read the contract rather than optimistically mutating local status.
 */
export async function stopPromotionContract(
  contractId: string
): Promise<AdminStopPromotionResponse> {
  const resp = await api.post<{ data: AdminStopPromotionResponse }>(
    `/api/v1/admin/promotions/contracts/${encodeURIComponent(contractId)}/stop`,
    {}
  )
  return resp.data
}
