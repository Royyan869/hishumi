import { MemoryRouter } from 'react-router-dom'
import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { SupportTicketDetailPage } from './SupportTicketDetailPage'

const useSupportTicketDetailMock = vi.hoisted(() => vi.fn())
const useSupportMessagesMock = vi.hoisted(() => vi.fn())
const useSupportTicketActionsMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useSupport', () => ({
  useSupportTicketDetail: useSupportTicketDetailMock,
  useSupportMessages: useSupportMessagesMock,
  useSupportTicketActions: useSupportTicketActionsMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

vi.mock('react-router-dom', async (importOriginal) => {
  const actual = await importOriginal<typeof import('react-router-dom')>()
  return {
    ...actual,
    useParams: () => ({ id: 'ticket-1' }),
    useNavigate: () => vi.fn(),
  }
})

function makeTicket(overrides = {}) {
  return {
    id: 'ticket-1',
    user_id: 'user-1',
    username: 'support-user',
    seller_farm_name: null,
    category: 'order_issue',
    status: 'open',
    priority: 'high',
    escalation: 'none',
    subject: 'Order has not arrived',
    description: 'details',
    order_id: null,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    sla: {
      first_response_time_seconds: 120,
      first_response_overdue: false,
      resolution_time_seconds: null,
      resolution_overdue: false,
      is_overdue: false,
      next_action: 'reply',
    },
    user_avatar: null,
    ...overrides,
  }
}

function mockPage(ticket: unknown) {
  useAuthMock.mockReturnValue({ user: { id: 'admin-1' }, capabilities: ['support.ticket.read'] })
  useSupportTicketDetailMock.mockReturnValue({
    ticket,
    loading: false,
    error: null,
    refetch: vi.fn(),
  })
  useSupportMessagesMock.mockReturnValue({
    messages: [],
    loading: false,
    error: null,
    refetch: vi.fn(),
  })
  useSupportTicketActionsMock.mockReturnValue({
    loading: false,
    error: null,
    claimTicket: vi.fn(),
    resolveTicket: vi.fn(),
    closeTicket: vi.fn(),
    setWaitingForUser: vi.fn(),
    updatePriority: vi.fn(),
    updateCategory: vi.fn(),
  })
}

describe('SupportTicketDetailPage avatars', () => {
  beforeEach(() => {
    useSupportTicketDetailMock.mockReset()
    useSupportMessagesMock.mockReset()
    useSupportTicketActionsMock.mockReset()
    useAuthMock.mockReset()
  })

  it('renders user_avatar from its own field at 32px on bg-border', () => {
    mockPage(makeTicket({ user_avatar: 'https://cdn.hishumi.com/avatars/u1.jpg' }))

    render(
      <MemoryRouter>
        <SupportTicketDetailPage />
      </MemoryRouter>
    )

    const img = screen.getByRole('img', { name: 'support-user' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/u1.jpg')
    expect(img).toHaveClass('h-8', 'w-8')
  })

  it('renders the person icon when user_avatar is null (redacted)', () => {
    mockPage(makeTicket())

    render(
      <MemoryRouter>
        <SupportTicketDetailPage />
      </MemoryRouter>
    )

    const fallback = screen.getByRole('img', { name: 'support-user' })
    expect(fallback.tagName).not.toBe('IMG')
    expect(fallback).toHaveClass('bg-border')
  })

  it('falls back to the person icon when the avatar image fails to load', () => {
    mockPage(makeTicket({ user_avatar: 'https://cdn.hishumi.com/avatars/gone.jpg' }))

    render(
      <MemoryRouter>
        <SupportTicketDetailPage />
      </MemoryRouter>
    )

    fireEvent.error(screen.getByRole('img', { name: 'support-user' }))
    expect(screen.getByRole('img', { name: 'support-user' }).tagName).not.toBe('IMG')
  })
})
