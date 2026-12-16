import { useCallback } from 'react'
import { useSearchParams } from 'react-router-dom'
import { isUuidLike } from '@/lib/api'

/**
 * Deep-link query parameter for opening a specific item's detail modal
 * (Phase 2D.2B: KYC `user_id`, appeal `appeal_id`, withdrawal `withdrawal_id`).
 *
 * Returns the validated UUID value (or null when absent/malformed) plus a
 * closer that removes ONLY this key while preserving every other query
 * parameter, using a history-replacing navigation so closing the modal does
 * not strand a stale entry and back/forward stays consistent.
 */
export function useDeepLinkParam(key: string): [string | null, () => void] {
  const [searchParams, setSearchParams] = useSearchParams()

  const raw = searchParams.get(key)
  const value = isUuidLike(raw) ? raw : null

  const clear = useCallback(() => {
    setSearchParams(
      (prev) => {
        if (!prev.has(key)) return prev
        const next = new URLSearchParams(prev)
        next.delete(key)
        return next
      },
      { replace: true }
    )
  }, [key, setSearchParams])

  return [value, clear]
}
