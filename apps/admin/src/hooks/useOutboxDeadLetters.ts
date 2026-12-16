import { useCallback, useEffect, useState } from 'react'
import { getOutboxDeadLetters, replayOutboxDeadLetter, type OutboxDeadLetter } from '@/lib/api'

export function useOutboxDeadLetters() {
  const [deadLetters, setDeadLetters] = useState<OutboxDeadLetter[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<Error | null>(null)
  const [page, setPage] = useState(1)
  const [pageSize] = useState(20)
  const [total, setTotal] = useState(0)
  const [totalPages, setTotalPages] = useState(0)
  const [replayingId, setReplayingId] = useState<string | null>(null)
  const [actionMessage, setActionMessage] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)

  const fetchDeadLetters = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const response = await getOutboxDeadLetters({ page, page_size: pageSize })
      setDeadLetters(response.deadLetters)
      setTotal(response.meta?.total ?? 0)
      setTotalPages(response.meta?.total_pages ?? 0)
    } catch (err) {
      setError(err instanceof Error ? err : new Error('Failed to fetch outbox dead letters'))
    } finally {
      setLoading(false)
    }
  }, [page, pageSize])

  useEffect(() => {
    fetchDeadLetters()
  }, [fetchDeadLetters])

  const replay = useCallback(async (id: string) => {
    setReplayingId(id)
    setActionMessage(null)
    setActionError(null)
    try {
      const result = await replayOutboxDeadLetter(id)
      setActionMessage(
        `Event ${result.id} (${result.event_type}) was replayed and is now ${result.status}.`,
      )
      await fetchDeadLetters()
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'Failed to replay outbox event')
    } finally {
      setReplayingId(null)
    }
  }, [fetchDeadLetters])

  return {
    deadLetters,
    loading,
    error,
    page,
    setPage,
    total,
    totalPages,
    replay,
    replayingId,
    actionMessage,
    actionError,
    refetch: fetchDeadLetters,
  }
}
