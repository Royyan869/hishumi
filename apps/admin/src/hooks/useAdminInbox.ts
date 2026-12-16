import { useState, useEffect, useCallback } from 'react'
import {
  getAdminInbox,
  getAdminInboxUnreadCount,
  markAllAdminInboxRead,
  markInboxNotificationRead,
  deleteInboxNotification,
  type AdminInboxNotification,
  type AdminInboxCategory,
  type AdminInboxStatus,
} from '@/lib/api'
import type { ApiError } from '@/lib/api'
import { emitAdminWorkInboxMutated } from '@/lib/adminInboxEvents'

const PAGE_SIZE = 20

interface UseAdminInboxParams {
  category?: AdminInboxCategory | ''
  status?: AdminInboxStatus
}

interface UseAdminInboxResult {
  notifications: AdminInboxNotification[]
  loading: boolean
  error: Error | null
  total: number
  totalPages: number
  unreadCount: number
  page: number
  setPage: (page: number) => void
  markOneRead: (id: string) => Promise<void>
  markAllRead: () => Promise<void>
  remove: (id: string) => Promise<void>
  actionError: Error | null
  refetch: () => Promise<void>
}

export function useAdminInbox(params: UseAdminInboxParams = {}): UseAdminInboxResult {
  // Depend on scalar filter values, not the params object identity (same
  // infinite-refetch hazard documented on the other admin list hooks).
  const { category, status } = params

  const [notifications, setNotifications] = useState<AdminInboxNotification[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<Error | null>(null)
  const [actionError, setActionError] = useState<Error | null>(null)
  const [total, setTotal] = useState(0)
  const [totalPages, setTotalPages] = useState(0)
  const [unreadCount, setUnreadCount] = useState(0)
  const [page, setPage] = useState(1)

  const fetchInbox = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const response = await getAdminInbox({
        category: category || undefined,
        status: status && status !== 'all' ? status : undefined,
        limit: PAGE_SIZE,
        offset: (page - 1) * PAGE_SIZE,
      })
      setNotifications(response.notifications ?? [])
      setTotal(response.total_count ?? 0)
      setTotalPages(Math.max(1, Math.ceil((response.total_count ?? 0) / PAGE_SIZE)))
      // The scoped unread count rides on the list response (same category
      // scope) — never the global unread count.
      setUnreadCount(response.unread_count ?? 0)
    } catch (err) {
      const error = err as ApiError
      setError(new Error(error.message))
    } finally {
      setLoading(false)
    }
  }, [category, status, page])

  useEffect(() => {
    fetchInbox()
  }, [fetchInbox])

  // Realtime without a global socket: the admin shell has no notification
  // event bus, so the inbox refetches its SCOPED unread count (and the
  // visible page) when the operator returns to the tab. This never reads the
  // global unread count and never changes the realtime payload contract.
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') {
        getAdminInboxUnreadCount()
          .then(setUnreadCount)
          .catch(() => {})
        fetchInbox()
      }
    }
    const onFocus = () => {
      getAdminInboxUnreadCount()
        .then(setUnreadCount)
        .catch(() => {})
    }
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onFocus)
    return () => {
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onFocus)
    }
  }, [fetchInbox])

  const markOneRead = useCallback(
    async (id: string) => {
      setActionError(null)
      try {
        await markInboxNotificationRead(id)
        setNotifications((prev) => prev.map((n) => (n.id === id ? { ...n, is_read: true } : n)))
        setUnreadCount(await getAdminInboxUnreadCount())
        emitAdminWorkInboxMutated()
      } catch (err) {
        const error = err as ApiError
        setActionError(new Error(error.message))
        throw error
      }
    },
    []
  )

  const markAllRead = useCallback(async () => {
    setActionError(null)
    try {
      const unread = await markAllAdminInboxRead()
      setNotifications((prev) => prev.map((n) => ({ ...n, is_read: true })))
      setUnreadCount(unread)
      emitAdminWorkInboxMutated()
    } catch (err) {
      const error = err as ApiError
      setActionError(new Error(error.message))
      throw error
    }
  }, [])

  const remove = useCallback(
    async (id: string) => {
      setActionError(null)
      try {
        await deleteInboxNotification(id)
        setNotifications((prev) => prev.filter((n) => n.id !== id))
        setTotal((prev) => Math.max(0, prev - 1))
        setUnreadCount(await getAdminInboxUnreadCount())
        emitAdminWorkInboxMutated()
      } catch (err) {
        const error = err as ApiError
        setActionError(new Error(error.message))
        throw error
      }
    },
    []
  )

  return {
    notifications,
    loading,
    error,
    total,
    totalPages,
    unreadCount,
    page,
    setPage,
    markOneRead,
    markAllRead,
    remove,
    actionError,
    refetch: fetchInbox,
  }
}
