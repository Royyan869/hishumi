import { describe, expect, it, vi, beforeEach } from 'vitest'

const apiGetMock = vi.hoisted(() => vi.fn())
const apiPostMock = vi.hoisted(() => vi.fn())
const apiPutMock = vi.hoisted(() => vi.fn())
const apiDeleteMock = vi.hoisted(() => vi.fn())

vi.mock('./client', () => ({
  api: {
    get: apiGetMock,
    post: apiPostMock,
    put: apiPutMock,
    delete: apiDeleteMock,
  },
}))

import {
  createGreetingTemplate,
  getSupportTemplates,
  getSupportTicketMessages,
  sendSupportTicketMessage,
  updateGreetingTemplate,
  deleteQuickReply,
} from './support'

const message = {
  id: 'msg-1',
  room_id: 'room-1',
  sender_id: 'admin-1',
  sender_type: 'admin' as const,
  message_type: 'text',
  body: 'kami cek dulu ya',
  created_at: '2026-09-19T00:00:00Z',
}

describe('support conversation API client', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
    apiPostMock.mockReset()
  })

  it('unwraps the canonical nested data envelope for ticket messages', async () => {
    apiGetMock.mockResolvedValue({
      success: true,
      data: { data: [message] },
    })

    const messages = await getSupportTicketMessages('ticket-1')

    expect(apiGetMock).toHaveBeenCalledWith(
      '/api/v1/admin/support/tickets/ticket-1/messages'
    )
    expect(messages).toHaveLength(1)
    // The canonical sender taxonomy comes from the server, never inferred.
    expect(messages[0].sender_type).toBe('admin')
    expect(messages[0].sender_id).toBe('admin-1')
  })

  it('returns an empty list when no conversation exists', async () => {
    apiGetMock.mockResolvedValue({ success: true, data: { data: [] } })

    const messages = await getSupportTicketMessages('ticket-2')

    expect(messages).toEqual([])
  })

  it('sends an agent reply through the admin conversation endpoint', async () => {
    apiPostMock.mockResolvedValue({
      success: true,
      message: 'Message sent',
      data: { ticket_id: 'ticket-1', chat_room_id: 'room-1' },
    })

    await sendSupportTicketMessage('ticket-1', {
      type: 'agent',
      message: 'kami cek dulu ya',
    })

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/support/tickets/ticket-1/messages',
      { type: 'agent', message: 'kami cek dulu ya' }
    )
  })
})

const greeting = {
  id: 'greet-1',
  tone: 'friendly' as const,
  locale: 'id',
  body: 'Halo',
  sort_order: 1,
  is_active: true,
  created_at: '2026-09-19T00:00:00Z',
  updated_at: '2026-09-19T00:00:00Z',
}

describe('support template API client (backend authority)', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
    apiPostMock.mockReset()
    apiPutMock.mockReset()
    apiDeleteMock.mockReset()
  })

  it('loads both template families, including inactive rows', async () => {
    apiGetMock.mockResolvedValue({
      success: true,
      data: {
        greetings: [greeting],
        quick_replies: [],
      },
    })

    const result = await getSupportTemplates()

    expect(apiGetMock).toHaveBeenCalledWith(
      '/api/v1/admin/support/templates?include_inactive=true'
    )
    expect(result.greetings).toEqual([greeting])
    expect(result.quick_replies).toEqual([])
  })

  it('creates a greeting through the admin endpoint', async () => {
    apiPostMock.mockResolvedValue({
      success: true,
      data: { greeting },
    })

    const created = await createGreetingTemplate({
      tone: 'friendly',
      body: 'Halo',
    })

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/support/greeting-templates',
      { tone: 'friendly', body: 'Halo' }
    )
    expect(created).toEqual(greeting)
  })

  it('updates a greeting through its id-scoped endpoint', async () => {
    apiPutMock.mockResolvedValue({
      success: true,
      data: { greeting: { ...greeting, body: 'Halo lagi' } },
    })

    const updated = await updateGreetingTemplate('greet-1', {
      tone: 'friendly',
      body: 'Halo lagi',
    })

    expect(apiPutMock).toHaveBeenCalledWith(
      '/api/v1/admin/support/greeting-templates/greet-1',
      { tone: 'friendly', body: 'Halo lagi' }
    )
    expect(updated.body).toBe('Halo lagi')
  })

  it('deletes a quick reply through its id-scoped endpoint', async () => {
    apiDeleteMock.mockResolvedValue({ success: true })

    await deleteQuickReply('quick-1')

    expect(apiDeleteMock).toHaveBeenCalledWith(
      '/api/v1/admin/support/quick-replies/quick-1'
    )
  })
})
