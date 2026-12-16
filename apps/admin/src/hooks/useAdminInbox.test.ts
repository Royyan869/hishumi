import { renderHook, waitFor, act } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'

const getAdminInboxMock = vi.hoisted(() => vi.fn())
const getAdminInboxUnreadCountMock = vi.hoisted(() => vi.fn())
const markAllAdminInboxReadMock = vi.hoisted(() => vi.fn())
const markInboxNotificationReadMock = vi.hoisted(() => vi.fn())
const deleteInboxNotificationMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api', () => ({
  getAdminInbox: getAdminInboxMock,
  getAdminInboxUnreadCount: getAdminInboxUnreadCountMock,
  markAllAdminInboxRead: markAllAdminInboxReadMock,
  markInboxNotificationRead: markInboxNotificationReadMock,
  deleteInboxNotification: deleteInboxNotificationMock,
  ADMIN_INBOX_CATEGORIES: [],
}))

import { useAdminInbox } from './useAdminInbox'

const page = (overrides = {}) => ({
  notifications: [
    {
      id: 'n1',
      user_id: 'admin-1',
      type: 'withdrawal.requested',
      title: 'T',
      body: 'B',
      actor_kind: 'system',
      audience: 'admin_work',
      is_read: false,
      created_at: '2026-12-12T00:00:00Z',
    },
  ],
  total_count: 1,
  unread_count: 1,
  limit: 20,
  offset: 0,
  category: '',
  status: 'all',
  ...overrides,
})

/**
 * The inbox badge is the SCOPED unread count (recipient = self, audience =
 * admin_work) that rides on the scoped list response / scoped count
 * endpoint. This hook never touches the global unread count.
 */
describe('useAdminInbox (scoped count authority)', () => {
  beforeEach(() => {
    getAdminInboxMock.mockReset()
    getAdminInboxUnreadCountMock.mockReset()
    markAllAdminInboxReadMock.mockReset()
    markInboxNotificationReadMock.mockReset()
    deleteInboxNotificationMock.mockReset()
    getAdminInboxMock.mockResolvedValue(page())
    getAdminInboxUnreadCountMock.mockResolvedValue(1)
  })

  it('exposes the scoped unread count from the scoped endpoint', async () => {
    const { result } = renderHook(() => useAdminInbox({}))

    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(getAdminInboxMock).toHaveBeenCalledTimes(1)
    expect(result.current.unreadCount).toBe(1)
    expect(result.current.total).toBe(1)
  })

  it('markAllRead flips local rows and stores the scoped count', async () => {
    markAllAdminInboxReadMock.mockResolvedValue(0)
    const { result } = renderHook(() => useAdminInbox({}))

    await waitFor(() => expect(result.current.loading).toBe(false))

    await act(async () => {
      await result.current.markAllRead()
    })

    expect(markAllAdminInboxReadMock).toHaveBeenCalledTimes(1)
    expect(result.current.notifications.every((n) => n.is_read)).toBe(true)
    expect(result.current.unreadCount).toBe(0)
  })

  it('markOneRead flips only that row and refreshes the scoped count', async () => {
    markInboxNotificationReadMock.mockResolvedValue(2)
    getAdminInboxUnreadCountMock.mockResolvedValue(2)
    getAdminInboxMock.mockResolvedValue(
      page({
        notifications: [
          { ...page().notifications[0], id: 'n1' },
          { ...page().notifications[0], id: 'n2' },
        ],
        total_count: 2,
        unread_count: 2,
      })
    )
    const { result } = renderHook(() => useAdminInbox({}))

    await waitFor(() => expect(result.current.loading).toBe(false))

    await act(async () => {
      await result.current.markOneRead('n1')
    })

    expect(result.current.notifications.find((n) => n.id === 'n1')?.is_read).toBe(true)
    expect(result.current.notifications.find((n) => n.id === 'n2')?.is_read).toBe(false)
    expect(getAdminInboxUnreadCountMock).toHaveBeenCalled()
  })
})
