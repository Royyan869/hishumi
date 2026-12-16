import { useCallback, useEffect, useState } from 'react'
import {
  getAdminInbox,
  getAdminInboxUnreadCount,
  type AdminInboxNotification,
} from '@/lib/api'
import { ADMIN_WORK_INBOX_MUTATED_EVENT } from '@/lib/adminInboxEvents'

// Maximum unread items shown in the AppBar quick-access popover.
// Locked Owner decision 2D.3B: at most 6 newest unread notifications.
export const ADMIN_WORK_INBOX_BADGE_LIMIT = 6

interface UseAdminInboxBadgeResult {
  unreadCount: number
  notifications: AdminInboxNotification[]
  loading: boolean
  error: Error | null
  refetchCount: () => Promise<void>
  refetchRecent: () => Promise<void>
  refetch: () => Promise<void>
}

/**
 * Pure data fetchers (no state). Each callback below consumes exactly one
 * of these, keeping the count authority and the list authority separate:
 * the badge never reads the list-attached `unread_count`.
 */
async function fetchBadgeCount(): Promise<number> {
  return getAdminInboxUnreadCount()
}

async function fetchBadgeRecent(): Promise<AdminInboxNotification[]> {
  const page = await getAdminInbox({
    limit: ADMIN_WORK_INBOX_BADGE_LIMIT,
    offset: 0,
    status: 'unread',
  })
  return page.notifications ?? []
}

/**
 * Scoped Work Inbox badge state for the Admin AppBar.
 *
 * - Badge count authority is ALWAYS `getAdminInboxUnreadCount()`
 *   (recipient = self, audience = admin_work, no category filter).
 * - Popover list authority is `getAdminInbox({ limit: 6, offset: 0,
 *   status: 'unread' })`. The list-attached `unread_count` is ignored.
 * - No polling, no WebSocket, no global state manager, no personal or
 *   admin_alert reads.
 */
export function useAdminInboxBadge(): UseAdminInboxBadgeResult {
  const [unreadCount, setUnreadCount] = useState(0)
  const [notifications, setNotifications] = useState<AdminInboxNotification[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<Error | null>(null)

  const refetchCount = useCallback(async () => {
    try {
      const count = await fetchBadgeCount()
      setUnreadCount(count)
    } catch {
      // Focus/visibility refresh failures are swallowed so returning to
      // the tab never breaks the shell. The last known count stays.
    }
  }, [])

  const refetchRecent = useCallback(async () => {
    try {
      // Authority note: only the row list is consumed here. The
      // list-attached `unread_count` is deliberately ignored so the
      // badge never inherits a category/status-scoped number.
      const rows = await fetchBadgeRecent()
      setNotifications(rows)
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err : new Error('Failed to load work inbox'))
    }
  }, [])

  // `loading` starts true via useState and is cleared after the first fetch
  // settles (same shape as the other admin list hooks). Refetches are
  // silent so an open popover updates in place.
  const refetch = useCallback(async () => {
    try {
      const count = await fetchBadgeCount()
      setUnreadCount(count)
    } catch {
      // Swallowed (see refetchCount).
    }
    try {
      const rows = await fetchBadgeRecent()
      setNotifications(rows)
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err : new Error('Failed to load work inbox'))
    }
    setLoading(false)
  }, [])

  useEffect(() => {
    const load = async () => {
      try {
        const count = await fetchBadgeCount()
        setUnreadCount(count)
      } catch {
        // Swallowed (see refetchCount).
      }
      try {
        const rows = await fetchBadgeRecent()
        setNotifications(rows)
        setError(null)
      } catch (err) {
        setError(err instanceof Error ? err : new Error('Failed to load work inbox'))
      }
      setLoading(false)
    }
    load()
  }, [])

  // Tab-focus and tab-visible refresh. `focus` refreshes the cheap scoped
  // count only; `visible` refreshes both count and the recent list.
  // Failures are swallowed (see refetchCount); list failures surface via
  // `error` state for the popover retry UI.
  useEffect(() => {
    const onFocus = () => {
      void refetchCount()
    }
    const onVisible = () => {
      if (document.visibilityState === 'visible') {
        void refetchCount()
        void refetchRecent()
      }
    }
    // Inbox mutations elsewhere in the shell (mark-one-read, mark-all,
    // delete) emit a local event after success. The payload carries no
    // count — refetch the canonical scoped numbers from REST.
    const onMutated = () => {
      void refetchCount()
      void refetchRecent()
    }
    document.addEventListener('visibilitychange', onVisible)
    window.addEventListener('focus', onFocus)
    window.addEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, onMutated)
    return () => {
      document.removeEventListener('visibilitychange', onVisible)
      window.removeEventListener('focus', onFocus)
      window.removeEventListener(ADMIN_WORK_INBOX_MUTATED_EVENT, onMutated)
    }
  }, [refetchCount, refetchRecent])

  return {
    unreadCount,
    notifications,
    loading,
    error,
    refetchCount,
    refetchRecent,
    refetch,
  }
}
