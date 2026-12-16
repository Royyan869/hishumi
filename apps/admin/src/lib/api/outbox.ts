import { api } from './client'

/** One dead-letter outbox event as exposed to operators (payload excluded). */
export interface OutboxDeadLetter {
  id: string
  aggregate_type: string
  aggregate_id: string
  event_type: string
  status: string
  retry_count: number
  idempotency_key: string
  last_error: string
  dead_letter_at: string | null
  created_at: string
  updated_at: string
}

interface OutboxDeadLetterListResponse {
  data: { dead_letters: OutboxDeadLetter[] }
  meta?: {
    page: number
    per_page: number
    total: number
    total_pages: number
  }
}

/** GET /api/v1/admin/outbox/dead-letters */
export async function getOutboxDeadLetters(params?: {
  page?: number
  page_size?: number
}): Promise<{ deadLetters: OutboxDeadLetter[]; meta?: OutboxDeadLetterListResponse['meta'] }> {
  const query = new URLSearchParams()
  query.append('page', String(params?.page ?? 1))
  query.append('page_size', String(params?.page_size ?? 20))

  const resp = await api.get<OutboxDeadLetterListResponse>(
    `/api/v1/admin/outbox/dead-letters?${query.toString()}`,
  )

  return {
    deadLetters: resp.data?.dead_letters ?? [],
    meta: resp.meta,
  }
}

/** POST /api/v1/admin/outbox/dead-letters/:id/replay */
export async function replayOutboxDeadLetter(id: string): Promise<{
  id: string
  event_type: string
  idempotency_key: string
  status: string
  replayed: boolean
}> {
  const resp = await api.post<{
    data: {
      id: string
      event_type: string
      idempotency_key: string
      status: string
      replayed: boolean
    }
  }>(`/api/v1/admin/outbox/dead-letters/${id}/replay`, {})

  return resp.data
}
