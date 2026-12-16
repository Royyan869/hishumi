import { useState, useEffect, useCallback } from 'react'
import {
  listPendingVerifications,
  getVerificationDetail,
  approveVerification,
  rejectVerification,
  requestVerificationResubmission,
  suspendVerification,
  revokeVerification,
  investigateVerification,
  restoreVerification,
  markBankAccountReviewed,
} from '@/lib/api'
import type { UserVerificationListItem, UserVerificationDetail } from '@/types'

export function useUserVerifications(status?: string) {
  const [items, setItems] = useState<UserVerificationListItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<Error | null>(null)
  const [page, setPage] = useState(1)
  const [pageSize] = useState(20)
  const [total, setTotal] = useState(0)
  const [totalPages, setTotalPages] = useState(0)

  const fetchList = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const resp = await listPendingVerifications(status, page, pageSize)
      setItems(resp.items)
      setTotal(resp.count)
      setTotalPages(resp.total_pages)
    } catch (err) {
      setError(err instanceof Error ? err : new Error('Failed to load verifications'))
    } finally {
      setLoading(false)
    }
  }, [status, page, pageSize])

  useEffect(() => {
    fetchList()
  }, [fetchList])

  // Auto-refresh every 30s for operational awareness
  useEffect(() => {
    const interval = setInterval(() => {
      fetchList()
    }, 30_000)
    return () => clearInterval(interval)
  }, [fetchList])

  return { items, loading, error, page, setPage, pageSize, total, totalPages, refetch: fetchList }
}

export function useVerificationDetail(userId: string | null) {
  const [detail, setDetail] = useState<UserVerificationDetail | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<Error | null>(null)

  const fetchDetail = useCallback(async (id: string) => {
    setLoading(true)
    setError(null)
    try {
      const resp = await getVerificationDetail(id)
      setDetail(resp)
    } catch (err) {
      setError(err instanceof Error ? err : new Error('Failed to load detail'))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    if (userId) {
      fetchDetail(userId)
    } else {
      setDetail(null)
    }
  }, [userId, fetchDetail])

  return { detail, loading, error }
}

export function useVerificationActions() {
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const clearError = () => setError(null)

  const approve = async (userId: string, reason?: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await approveVerification(userId, reason)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to approve')
      return false
    } finally {
      setLoading(false)
    }
  }

  const reject = async (userId: string, reason: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await rejectVerification(userId, reason)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to reject')
      return false
    } finally {
      setLoading(false)
    }
  }

  const requestResubmission = async (userId: string, reason: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await requestVerificationResubmission(userId, reason)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to request resubmission')
      return false
    } finally {
      setLoading(false)
    }
  }

  const suspend = async (userId: string, reason: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await suspendVerification(userId, reason)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to suspend')
      return false
    } finally {
      setLoading(false)
    }
  }

  const revoke = async (userId: string, reason: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await revokeVerification(userId, reason)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to revoke')
      return false
    } finally {
      setLoading(false)
    }
  }

  const investigate = async (userId: string, reason: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await investigateVerification(userId, reason)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to investigate')
      return false
    } finally {
      setLoading(false)
    }
  }

  const restore = async (userId: string, reason?: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await restoreVerification(userId, reason)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to restore')
      return false
    } finally {
      setLoading(false)
    }
  }

  const markBankReviewed = async (userId: string, bankAccountId: string): Promise<boolean> => {
    setLoading(true)
    setError(null)
    try {
      await markBankAccountReviewed(userId, bankAccountId)
      return true
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to mark bank account as reviewed')
      return false
    } finally {
      setLoading(false)
    }
  }

  return { approve, reject, requestResubmission, suspend, revoke, investigate, restore, markBankReviewed, loading, error, clearError }
}
