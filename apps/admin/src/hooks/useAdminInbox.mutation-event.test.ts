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
import { ADMIN_WORK_INBOX_MUTATED_EVENT } from '@/lib/adminInboxEvents'

const page = () => ({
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
})

describe('useAdminInbox mutation sync event', () => {
  beforeEach(() => {
    getAdminInboxMock.mockReset().mockResolvedValue(page())
    getAdminInboxUnreadCountMock.mockReset().mockResolvedValue(1)
    markAllAdminInboxReadMock.mockReset()
    markInboxNotificationReadMock.mockReset()
    deleteInboxNotificationMock.mockReset()
  })

  it('emits the local sync event after markAllRead succeeds', async () => {
    markAllAdminInboxReadMock.mockResolvedValue(0)
    const listener = vi.fn()
    window.addEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, listener)
    try {
      const { result } = renderHook(() => useAdminInbox({}))
      await waitFor(() => expect(result.current.loading).toBe(false))
      await act(async () => {
        await result.current.markAllRead()
      })
      expect(listener).toHaveBeenCalledTimes(1)
    } finally {
      window.removeEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, listener)
    }
  })

  it('emits the local sync event after markOneRead succeeds', async () => {
    markInboxNotificationReadMock.mockResolvedValue(0)
    const listener = vi.fn()
    window.addEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, listener)
    try {
      const { result } = renderHook(() => useAdminInbox({}))
      await waitFor(() => expect(result.current.loading).toBe(false))
      await act(async () => {
        await result.current.markOneRead('n1')
      })
      expect(listener).toHaveBeenCalledTimes(1)
    } finally {
      window.removeEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, listener)
    }
  })

  it('emits the local sync event after delete succeeds and never on failure', async () => {
    deleteInboxNotificationMock.mockResolvedValue(undefined)
    const listener = vi.fn()
    window.addEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, listener)
    try {
      const { result } = renderHook(() => useAdminInbox({}))
      await waitFor(() => expect(result.current.loading).toBe(false))
      await act(async () => {
        await result.current.remove('n1')
      })
      expect(listener).toHaveBeenCalledTimes(1)

      markAllAdminInboxReadMock.mockRejectedValue({ message: 'boom' })
      await act(async () => {
        await expect(result.current.markAllRead()).rejects.toBeTruthy()
      })
      expect(listener).toHaveBeenCalledTimes(1)
    } finally {
      window.removeEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, listener)
    }
  })
})
