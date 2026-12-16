import { renderHook, waitFor, act } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'

const getAdminInboxMock = vi.hoisted(() => vi.fn())
const getAdminInboxUnreadCountMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api', () => ({
  getAdminInbox: getAdminInboxMock,
  getAdminInboxUnreadCount: getAdminInboxUnreadCountMock,
  adminInboxDeepLink: vi.fn(),
}))

import { useAdminInboxBadge, ADMIN_WORK_INBOX_BADGE_LIMIT } from './useAdminInboxBadge'
import { ADMIN_WORK_INBOX_MUTATED_EVENT } from '@/lib/adminInboxEvents'

const row = (id: string) => ({
  id,
  user_id: 'admin-1',
  type: 'withdrawal.requested',
  title: `Title ${id}`,
  body: `Body ${id}`,
  actor_kind: 'system',
  audience: 'admin_work',
  is_read: false,
  created_at: '2026-12-12T00:00:00Z',
})

const page = (notifications: ReturnType<typeof row>[], unread_count = 999) => ({
  notifications,
  total_count: notifications.length,
  // Deliberately wrong sentinel: the badge must ignore list-attached count.
  unread_count,
  limit: 6,
  offset: 0,
  category: '',
  status: 'unread',
})

describe('useAdminInboxBadge (scoped badge authority)', () => {
  beforeEach(() => {
    getAdminInboxMock.mockReset()
    getAdminInboxUnreadCountMock.mockReset()
    getAdminInboxMock.mockResolvedValue(page([row('n1'), row('n2')]))
    getAdminInboxUnreadCountMock.mockResolvedValue(3)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('fetches the scoped unread count on mount', async () => {
    const { result } = renderHook(() => useAdminInboxBadge())
    await waitFor(() => expect(result.current.loading).toBe(false))
    expect(getAdminInboxUnreadCountMock).toHaveBeenCalledTimes(1)
    expect(result.current.unreadCount).toBe(3)
  })

  it('fetches at most 6 newest unread items and ignores list-attached unread_count', async () => {
    const { result } = renderHook(() => useAdminInboxBadge())
    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(getAdminInboxMock).toHaveBeenCalledTimes(1)
    expect(getAdminInboxMock).toHaveBeenCalledWith({
      limit: ADMIN_WORK_INBOX_BADGE_LIMIT,
      offset: 0,
      status: 'unread',
    })
    expect(ADMIN_WORK_INBOX_BADGE_LIMIT).toBe(6)
    expect(result.current.notifications).toHaveLength(2)
    // List payload carried unread_count=999; badge must show the scoped
    // endpoint value (3), never the list-attached number.
    expect(result.current.unreadCount).toBe(3)
  })

  it('window focus refreshes the scoped count', async () => {
    const { result } = renderHook(() => useAdminInboxBadge())
    await waitFor(() => expect(result.current.loading).toBe(false))
    getAdminInboxUnreadCountMock.mockClear()

    await act(async () => {
      window.dispatchEvent(new Event('focus'))
    })

    await waitFor(() => expect(getAdminInboxUnreadCountMock).toHaveBeenCalledTimes(1))
  })

  it('visibility visible refreshes count and recent list', async () => {
    const { result } = renderHook(() => useAdminInboxBadge())
    await waitFor(() => expect(result.current.loading).toBe(false))
    getAdminInboxUnreadCountMock.mockClear()
    getAdminInboxMock.mockClear()

    await act(async () => {
      Object.defineProperty(document, 'visibilityState', {
        configurable: true,
        get: () => 'visible',
      })
      document.dispatchEvent(new Event('visibilitychange'))
    })

    await waitFor(() => expect(getAdminInboxUnreadCountMock).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(getAdminInboxMock).toHaveBeenCalledTimes(1))
  })

  it('inbox mutation event triggers a scoped refresh with no payload authority', async () => {
    const { result } = renderHook(() => useAdminInboxBadge())
    await waitFor(() => expect(result.current.loading).toBe(false))
    getAdminInboxUnreadCountMock.mockClear()
    getAdminInboxMock.mockClear()

    await act(async () => {
      window.dispatchEvent(new CustomEvent(ADMIN_WORK_INBOX_MUTATED_EVENT))
    })

    await waitFor(() => expect(getAdminInboxUnreadCountMock).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(getAdminInboxMock).toHaveBeenCalledTimes(1))
  })

  it('uses no polling interval (no refetch without a trigger)', async () => {
    const { result, unmount } = renderHook(() => useAdminInboxBadge())
    await waitFor(() => expect(result.current.loading).toBe(false))
    const countCalls = getAdminInboxUnreadCountMock.mock.calls.length
    const listCalls = getAdminInboxMock.mock.calls.length
    // No focus/visibility/mutation event fires here: a polling hook would
    // refetch on its own. Wait past typical 30s-hook granularity scaled
    // down — any timer-driven refetch shows up as extra calls.
    await new Promise((resolve) => setTimeout(resolve, 250))
    expect(getAdminInboxUnreadCountMock.mock.calls.length).toBe(countCalls)
    expect(getAdminInboxMock.mock.calls.length).toBe(listCalls)
    unmount()
  })

  it('cleans up listeners on unmount', async () => {
    const removeEventListenerSpy = vi.spyOn(window, 'removeEventListener')
    const removeDocumentSpy = vi.spyOn(document, 'removeEventListener')
    const { result, unmount } = renderHook(() => useAdminInboxBadge())
    await waitFor(() => expect(result.current.loading).toBe(false))
    unmount()
    expect(removeEventListenerSpy).toHaveBeenCalledWith('focus', expect.any(Function))
    expect(removeDocumentSpy).toHaveBeenCalledWith('visibilitychange', expect.any(Function))
    expect(removeEventListenerSpy).toHaveBeenCalledWith(
      ADMIN_WORK_INBOX_MUTATED_EVENT,
      expect.any(Function)
    )
  })
})
