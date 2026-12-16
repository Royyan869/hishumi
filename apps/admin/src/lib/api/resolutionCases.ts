import { api } from './client'

export type ResolutionStatus =
  | 'awaiting_seller'
  | 'admin_review'
  | 'resolved_refund'
  | 'resolved_product_refund'
  | 'resolved_release'

export interface ResolutionCaseEvent {
  ID: string
  CaseID: string
  ActorID?: string
  ActorRole: string
  EventType: string
  FromStatus?: string
  ToStatus?: string
  Metadata?: unknown
  CreatedAt: string
}

export interface ResolutionCase {
  ID: string
  OrderID: string
  BuyerID: string
  SellerID: string
  Status: ResolutionStatus
  SettlementStatus: string
  ReasonCode: string
  Description?: string
  EvidenceURLs?: string[]
  RequestedAmount: number
  ApprovedAmount?: number
  SellerResponseDeadline?: string
  SellerRespondedAt?: string
  SellerDecision?: string
  SellerNotes?: string
  SellerEvidenceURLs?: string[]
  AdminDecision?: string
  AdminDecisionAmount?: number
  AdminNotes?: string
  DecidedAt?: string
  ClosedAt?: string
  OpenedAt: string
  RefundID?: string
}

export async function listResolutionCases(params?: {
  status?: string
  order_id?: string
  limit?: number
  offset?: number
}) {
  const q = new URLSearchParams()
  if (params?.status) q.append('status', params.status)
  if (params?.order_id) q.append('order_id', params.order_id)
  q.append('limit', String(params?.limit ?? 50))
  q.append('offset', String(params?.offset ?? 0))
  const resp = await api.get<{
    data: { cases: ResolutionCase[] | null; total: number } | null
  }>(`/api/v1/admin/resolution-cases?${q.toString()}`)
  const data = resp.data
  // `cases` is a required array in the admin list contract. Older/defective
  // server versions serialized an empty queue as JSON null; normalize it here
  // so the page never receives a null collection it would call .length on.
  return {
    cases: Array.isArray(data?.cases) ? data.cases : [],
    total: typeof data?.total === 'number' ? data.total : 0,
  }
}

export async function getResolutionCase(id: string) {
  const resp = await api.get<{ data: { case: ResolutionCase; events: ResolutionCaseEvent[] } }>(
    `/api/v1/admin/resolution-cases/${id}`,
  )
  return resp.data
}

export async function decideResolutionCase(
  id: string,
  decision: 'full_refund' | 'product_price_refund' | 'release',
  notes: string,
) {
  const resp = await api.post<{ data: ResolutionCase }>(
    `/api/v1/admin/resolution-cases/${id}/decision`,
    { decision, notes },
  )
  return resp.data
}

export async function retryResolutionSettlement(id: string) {
  const resp = await api.post<{ data: ResolutionCase }>(
    `/api/v1/admin/resolution-cases/${id}/retry-settlement`,
    {},
  )
  return resp.data
}
