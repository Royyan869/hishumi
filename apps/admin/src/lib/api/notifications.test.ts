import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/lib/firebase', () => ({ auth: {} }))
vi.mock('firebase/auth', () => ({ signOut: vi.fn().mockResolvedValue(undefined) }))

import {
  getAdminInbox,
  getAdminInboxUnreadCount,
  markAllAdminInboxRead,
  markInboxNotificationRead,
  deleteInboxNotification,
  adminInboxDeepLink,
  type AdminInboxNotification,
} from './notifications'

function mockFetchJson(body: unknown) {
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      json: () => Promise.resolve(body),
    })
  )
}

function lastFetchCall(): [string, RequestInit | undefined] {
  const fetchMock = globalThis.fetch as unknown as ReturnType<typeof vi.fn>
  const [url, init] = fetchMock.mock.calls[fetchMock.mock.calls.length - 1] as [
    string,
    RequestInit | undefined,
  ]
  return [url, init]
}

function row(type: string, data?: Record<string, unknown>): AdminInboxNotification {
  return {
    id: 'n1',
    user_id: 'admin-1',
    type,
    title: 'T',
    body: 'B',
    actor_kind: 'system',
    data,
    audience: 'admin_work',
    is_read: false,
    created_at: '2026-12-12T00:00:00Z',
  }
}

describe('admin inbox API client', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('lists through the scoped admin endpoint with filters and safe pagination', async () => {
    mockFetchJson({ data: { notifications: [], total_count: 0, unread_count: 0 } })
    await getAdminInbox({ category: 'support', status: 'unread', limit: 20, offset: 40 })
    const [url, init] = lastFetchCall()
    expect(url).toContain('/api/v1/admin/notifications?')
    expect(url).toContain('category=support')
    expect(url).toContain('status=unread')
    expect(url).toContain('limit=20')
    expect(url).toContain('offset=40')
    expect(init?.method).toBe('GET')
  })

  it('reads the scoped unread count, never the global one', async () => {
    mockFetchJson({ data: { count: 3 } })
    await expect(getAdminInboxUnreadCount()).resolves.toBe(3)
    const [url] = lastFetchCall()
    expect(url).toContain('/api/v1/admin/notifications/unread-count')
  })

  it('marks all read through the scoped endpoint', async () => {
    mockFetchJson({ data: { success: true, unread_count: 0 } })
    await expect(markAllAdminInboxRead()).resolves.toBe(0)
    const [url, init] = lastFetchCall()
    expect(url).toContain('/api/v1/admin/notifications/read-all')
    expect(init?.method).toBe('POST')
  })

  it('reuses the existing read-one and delete operations', async () => {
    mockFetchJson({ data: { success: true, unread_count: 1 } })
    await markInboxNotificationRead('notif-1')
    let [url, init] = lastFetchCall()
    expect(url).toContain('/api/v1/notifications/notif-1/read')
    expect(init?.method).toBe('POST')

    mockFetchJson({})
    await deleteInboxNotification('notif-1')
    ;[url, init] = lastFetchCall()
    expect(url).toContain('/api/v1/notifications/notif-1')
    expect(init?.method).toBe('DELETE')
  })
})

describe('admin inbox deep-link contract', () => {
  it.each([
    ['moderation.report.submitted', { caseId: 'case-1' }, '/moderation/cases/case-1'],
    ['moderation.report.submitted', {}, '/moderation/cases'],
    ['moderation.appeal.submitted', { appealId: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee' }, '/moderation/appeals?appeal_id=aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'],
    ['moderation.appeal.submitted', {}, '/moderation/appeals'],
    ['support.ticket.created', { ticketId: 't-1' }, '/support/tickets/t-1'],
    ['support.ticket.user_responded', {}, '/support/tickets'],
    ['resolution.seller_rejected', { caseId: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee' }, '/resolution-cases/aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'],
    ['resolution.admin_review', { caseId: 'bbbbbbbb-cccc-dddd-eeee-ffffffffffff' }, '/resolution-cases/bbbbbbbb-cccc-dddd-eeee-ffffffffffff'],
    ['resolution.settlement_failed', {}, '/resolution-cases'],
    ['withdrawal.requested', { withdrawalId: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee' }, '/finance/withdrawals?withdrawal_id=aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'],
    ['withdrawal.requested', {}, '/finance/withdrawals'],
    ['seller.verification.submitted', { sellerId: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee' }, '/users/verifications?user_id=aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'],
    ['seller.verification.submitted', {}, '/users/verifications'],
  ])('%s links correctly', (type, data, expected) => {
    expect(adminInboxDeepLink(row(type, data))).toBe(expected)
  })

  it('falls back to list routes for malformed deep-link identifiers', () => {
    expect(adminInboxDeepLink(row('seller.verification.submitted', { sellerId: 'not-a-uuid' }))).toBe('/users/verifications')
    expect(adminInboxDeepLink(row('moderation.appeal.submitted', { appealId: 'decision-1' }))).toBe('/moderation/appeals')
    expect(adminInboxDeepLink(row('withdrawal.requested', { withdrawalId: '' }))).toBe('/finance/withdrawals')
  })

  it('rejects malformed resolution caseIds instead of building a broken detail URL', () => {
    // N2-B: consistent UUID validation — never entity_id, never a junk path.
    expect(adminInboxDeepLink(row('resolution.opened', { caseId: 'c-1' }))).toBe('/resolution-cases')
    expect(adminInboxDeepLink(row('resolution.seller_rejected', { caseId: '' }))).toBe('/resolution-cases')
    expect(adminInboxDeepLink(row('resolution.settlement_failed', { caseId: 'not-a-uuid' }))).toBe('/resolution-cases')
    expect(adminInboxDeepLink(row('resolution.settled', { entity_id: 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee' }))).toBe('/resolution-cases')
  })

  it('never uses the decision ID as the appeal ID', () => {
    const decisionId = 'bbbbbbbb-cccc-dddd-eeee-ffffffffffff'
    expect(
      adminInboxDeepLink(row('moderation.appeal.submitted', { decisionId }))
    ).toBe('/moderation/appeals')
  })

  it('uses data.caseId for settlement notifications (attempt UUIDs never reach the link builder)', () => {
    const caseId = 'cccccccc-dddd-eeee-ffff-000000000000'
    expect(
      adminInboxDeepLink(row('resolution.settlement_failed', { caseId }))
    ).toBe(`/resolution-cases/${caseId}`)
    expect(
      adminInboxDeepLink(row('resolution.settlement_pending', { caseId }))
    ).toBe(`/resolution-cases/${caseId}`)
  })

  it('returns null for unknown types instead of inventing a route', () => {
    expect(adminInboxDeepLink(row('order.created', {}))).toBeNull()
    expect(adminInboxDeepLink(row('money.refund_failed', {}))).toBeNull()
  })
})
