import { api } from './client'

// ============================================================================
// ADMIN WORK INBOX API (Phase 2C.1)
// ============================================================================
// The canonical Admin Work Inbox: rows with audience = admin_work scoped to
// the authenticated admin. Personal and admin_alert rows never appear here.
// The audience column is the classification authority — this client never
// re-derives audience from type, actor, role, or capability.

/**
 * Inbox category vocabulary — identical to the backend closed vocabulary.
 * Applied server-side AFTER the audience predicate.
 */
export type AdminInboxCategory =
  | 'verification'
  | 'moderation'
  | 'appeal'
  | 'support'
  | 'resolution'
  | 'withdrawal'

export const ADMIN_INBOX_CATEGORIES: { value: AdminInboxCategory | ''; label: string }[] = [
  { value: '', label: 'All Categories' },
  { value: 'verification', label: 'Verification' },
  { value: 'moderation', label: 'Moderation' },
  { value: 'appeal', label: 'Appeal' },
  { value: 'support', label: 'Support' },
  { value: 'resolution', label: 'Resolution' },
  { value: 'withdrawal', label: 'Withdrawal' },
]

export type AdminInboxStatus = 'read' | 'unread' | 'all'

/**
 * Read-only domain work-status projection (Phase 2D.1B/2D.1C).
 * Resolved server-side from the canonical domain entity — never derived
 * client-side from type or payload. Absent on user notifications.
 */
export type WorkStatusState = 'available' | 'restricted' | 'missing' | 'unavailable'

export type WorkStatusDomain =
  | 'verification'
  | 'moderation'
  | 'appeal'
  | 'support'
  | 'resolution'
  | 'withdrawal'

export type SupportAssignmentState =
  | 'unassigned'
  | 'assigned_to_me'
  | 'assigned_to_other'

export interface WorkStatusProjection {
  state: WorkStatusState
  domain?: WorkStatusDomain
  /** Canonical status for single-axis domains. Never set for resolution. */
  status?: string
  terminal?: boolean
  /** Resolution only: business decision axis. */
  case_status?: string
  /** Resolution only: financial execution axis. */
  settlement_status?: string
  /** Resolution only: canonical closed_at marker. */
  closed?: boolean
  /** Support only: safe assignment state (never a UUID). */
  assignment?: SupportAssignmentState
}

/**
 * One inbox row. `audience` is always the stored row audience (admin_work
 * for every row of this endpoint) — rendered, never used for filtering.
 * `work_status` is the optional backend projection; user notifications and
 * older payloads omit it.
 */
export interface AdminInboxNotification {
  id: string
  user_id: string
  type: string
  title: string
  body: string
  actor_kind: string
  actor_display?: string
  data?: Record<string, unknown>
  audience: string
  is_read: boolean
  created_at: string
  work_status?: WorkStatusProjection | null
}

export interface AdminInboxPage {
  notifications: AdminInboxNotification[]
  total_count: number
  unread_count: number
  limit: number
  offset: number
  category: string
  status: string
}

interface AdminInboxEnvelope {
  data: AdminInboxPage
}

/**
 * Get the scoped Admin Work Inbox page.
 * GET /api/v1/admin/notifications
 */
export async function getAdminInbox(params?: {
  category?: AdminInboxCategory | ''
  status?: AdminInboxStatus
  limit?: number
  offset?: number
}): Promise<AdminInboxPage> {
  const queryParams = new URLSearchParams()
  if (params?.category) queryParams.append('category', params.category)
  if (params?.status) queryParams.append('status', params.status)
  queryParams.append('limit', String(params?.limit ?? 20))
  queryParams.append('offset', String(params?.offset ?? 0))

  const resp = await api.get<AdminInboxEnvelope>(
    `/api/v1/admin/notifications?${queryParams.toString()}`
  )
  return resp.data
}

/**
 * Get the scoped unread count (recipient = self, audience = admin_work).
 * GET /api/v1/admin/notifications/unread-count
 */
export async function getAdminInboxUnreadCount(): Promise<number> {
  const resp = await api.get<{ data: { count: number } }>(
    `/api/v1/admin/notifications/unread-count`
  )
  return resp.data.count
}

/**
 * Mark all scoped admin_work rows as read. Personal and admin_alert rows are
 * never touched (server-scoped update).
 * POST /api/v1/admin/notifications/read-all
 */
export async function markAllAdminInboxRead(): Promise<number> {
  const resp = await api.post<{ data: { success: boolean; unread_count: number } }>(
    `/api/v1/admin/notifications/read-all`,
    {}
  )
  return resp.data.unread_count
}

/**
 * Mark one notification as read. Reuses the existing user notification
 * operation, which enforces recipient ownership server-side.
 * POST /api/v1/notifications/:id/read
 */
export async function markInboxNotificationRead(notificationId: string): Promise<number> {
  const resp = await api.post<{ data: { success: boolean; unread_count: number } }>(
    `/api/v1/notifications/${notificationId}/read`,
    {}
  )
  return resp.data.unread_count
}

/**
 * Delete one notification. Reuses the existing user notification operation,
 * which enforces recipient ownership server-side.
 * DELETE /api/v1/notifications/:id
 */
export async function deleteInboxNotification(notificationId: string): Promise<void> {
  await api.delete(`/api/v1/notifications/${notificationId}`)
}

function dataString(data: Record<string, unknown> | undefined, key: string): string | null {
  const value = data?.[key]
  return typeof value === 'string' && value.length > 0 ? value : null
}

/**
 * UUID-shaped identifier check for deep-link construction. Notification
 * identifiers that reach the URL must be canonical entity IDs; a malformed
 * value falls back to the owning list route instead of producing a broken
 * detail URL.
 */
export function isUuidLike(value: string | null | undefined): value is string {
  return (
    typeof value === 'string' &&
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value)
  )
}

function dataId(data: Record<string, unknown> | undefined, key: string): string | null {
  const value = dataString(data, key)
  return isUuidLike(value) ? value : null
}

/**
 * Deep-link contract (Phase 2C.0 verified routes). Uses stored payload keys;
 * falls back to the list route of the owning domain when the identifier is
 * absent — never invents a detail route that does not exist.
 */
export function adminInboxDeepLink(n: AdminInboxNotification): string | null {
  const data = n.data
  switch (n.type) {
    case 'moderation.report.submitted': {
      const caseId = dataString(data, 'caseId')
      return caseId ? `/moderation/cases/${caseId}` : '/moderation/cases'
    }
    case 'moderation.appeal.submitted': {
      // Canonical appeal identity only — never the decision ID (separate table).
      const appealId = dataId(data, 'appealId')
      return appealId ? `/moderation/appeals?appeal_id=${appealId}` : '/moderation/appeals'
    }
    case 'support.ticket.created':
    case 'support.ticket.user_responded': {
      const ticketId = dataString(data, 'ticketId')
      return ticketId ? `/support/tickets/${ticketId}` : '/support/tickets'
    }
    case 'resolution.opened':
    case 'resolution.seller_accepted':
    case 'resolution.seller_rejected':
    case 'resolution.admin_review':
    case 'resolution.admin_decided.refund':
    case 'resolution.settled':
    case 'resolution.settlement_pending':
    case 'resolution.settlement_failed': {
      // N2-B: canonical UUID validation, consistent with appeal/withdrawal/
      // verification deep links. A malformed caseId falls back to the list
      // route instead of producing a broken detail URL. Never entity_id.
      const caseId = dataId(data, 'caseId')
      return caseId ? `/resolution-cases/${caseId}` : '/resolution-cases'
    }
    case 'withdrawal.requested': {
      const withdrawalId = dataId(data, 'withdrawalId')
      return withdrawalId ? `/finance/withdrawals?withdrawal_id=${withdrawalId}` : '/finance/withdrawals'
    }
    case 'seller.verification.submitted': {
      // Canonical key is the user/seller ID, not the user_verifications row ID.
      const sellerId = dataId(data, 'sellerId')
      return sellerId ? `/users/verifications?user_id=${sellerId}` : '/users/verifications'
    }
    default:
      return null
  }
}
