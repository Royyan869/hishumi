import { MemoryRouter } from 'react-router-dom'
import { render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/lib/firebase', () => ({ auth: {} }))
vi.mock('firebase/auth', () => ({ signOut: vi.fn().mockResolvedValue(undefined) }))

const useAdminInboxMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useAdminInbox', () => ({
  useAdminInbox: useAdminInboxMock,
}))

import { AdminInboxPage } from './AdminInboxPage'
import type { AdminInboxNotification } from '@/lib/api'

const ASSIGNEE_UUID = 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'

function row(
  overrides: Partial<AdminInboxNotification> & { type: string }
): AdminInboxNotification {
  return {
    id: `n-${overrides.type}`,
    user_id: 'admin-1',
    title: 'Work item',
    body: 'Details',
    actor_kind: 'system',
    audience: 'admin_work',
    is_read: false,
    created_at: '2026-12-12T00:00:00Z',
    ...overrides,
  }
}

function hookState(notifications: AdminInboxNotification[], extra = {}) {
  return {
    notifications,
    loading: false,
    error: null,
    total: notifications.length,
    totalPages: 1,
    unreadCount: notifications.filter((n) => !n.is_read).length,
    page: 1,
    setPage: vi.fn(),
    markOneRead: vi.fn(),
    markAllRead: vi.fn(),
    remove: vi.fn(),
    actionError: null,
    refetch: vi.fn(),
    ...extra,
  }
}

function renderPage() {
  return render(
    <MemoryRouter>
      <AdminInboxPage />
    </MemoryRouter>
  )
}

const SIX_DOMAIN_ROWS: AdminInboxNotification[] = [
  row({
    id: 'n-kyc',
    type: 'seller.verification.submitted',
    data: { sellerId: 'user-1' },
    work_status: { state: 'available', domain: 'verification', status: 'pending_review', terminal: false },
  }),
  row({
    id: 'n-mod',
    type: 'moderation.report.submitted',
    data: { caseId: 'case-1' },
    work_status: { state: 'available', domain: 'moderation', status: 'resolved', terminal: true },
  }),
  row({
    id: 'n-appeal',
    type: 'moderation.appeal.submitted',
    data: { appealId: 'a-1' },
    work_status: { state: 'available', domain: 'appeal', status: 'pending', terminal: false },
  }),
  row({
    id: 'n-support',
    type: 'support.ticket.created',
    is_read: true,
    data: { ticketId: 't-1' },
    work_status: {
      state: 'available',
      domain: 'support',
      status: 'in_progress',
      terminal: false,
      assignment: 'assigned_to_me',
    },
  }),
  row({
    id: 'n-resolution',
    type: 'resolution.settlement_failed',
    data: { caseId: 'c-1' },
    work_status: {
      state: 'available',
      domain: 'resolution',
      case_status: 'resolved_product_refund',
      settlement_status: 'failed',
      closed: false,
      terminal: false,
    },
  }),
  row({
    id: 'n-withdrawal',
    type: 'withdrawal.requested',
    data: { withdrawalId: 'w-1' },
    work_status: { state: 'available', domain: 'withdrawal', status: 'SETTLED', terminal: true },
  }),
]

describe('AdminInboxPage work status (2D.1C)', () => {
  beforeEach(() => {
    useAdminInboxMock.mockReset()
  })

  it('renders the correct status for all six domains with KYC current-status context', () => {
    useAdminInboxMock.mockReturnValue(hookState(SIX_DOMAIN_ROWS))
    renderPage()

    expect(screen.getByText('Pending review')).toBeInTheDocument()
    expect(screen.getByText('Current status')).toBeInTheDocument()
    expect(screen.getByText('Resolved')).toBeInTheDocument()
    expect(screen.getByText('Pending')).toBeInTheDocument()
    expect(screen.getByText('In progress')).toBeInTheDocument()
    expect(screen.getByText('SETTLED')).toBeInTheDocument()
  })

  it('renders resolution as two separate lifecycle badges plus the closed marker', () => {
    useAdminInboxMock.mockReturnValue(hookState(SIX_DOMAIN_ROWS))
    renderPage()

    const cell = screen.getByLabelText('Resolution work status')
    expect(within(cell).getByText('Case:')).toBeInTheDocument()
    expect(within(cell).getByText('Settlement:')).toBeInTheDocument()
    expect(within(cell).getByText('Resolved · product refund')).toBeInTheDocument()
    expect(within(cell).getByText('Failed')).toBeInTheDocument()
    expect(within(cell).getByText('Open')).toBeInTheDocument()
  })

  it('renders support assignment state without any admin UUID', () => {
    useAdminInboxMock.mockReturnValue(hookState(SIX_DOMAIN_ROWS))
    const { container } = renderPage()

    expect(screen.getByText('Assigned to you')).toBeInTheDocument()
    expect(container.innerHTML).not.toContain(ASSIGNEE_UUID)
  })

  it('renders restricted, missing, and unavailable states with the required meaning', () => {
    useAdminInboxMock.mockReturnValue(
      hookState([
        row({ id: 'n-r', type: 'support.ticket.created', work_status: { state: 'restricted', domain: 'support' } }),
        row({ id: 'n-m', type: 'withdrawal.requested', work_status: { state: 'missing', domain: 'withdrawal' } }),
        row({ id: 'n-u', type: 'moderation.report.submitted', work_status: { state: 'unavailable', domain: 'moderation' } }),
      ])
    )
    renderPage()

    expect(screen.getByText('Restricted access')).toBeInTheDocument()
    expect(screen.getByText('Work data not found')).toBeInTheDocument()
    expect(screen.getByText('Status unavailable')).toBeInTheDocument()
  })

  it('keeps terminal items openable and read/unread visually separate from work status', () => {
    useAdminInboxMock.mockReturnValue(hookState(SIX_DOMAIN_ROWS))
    renderPage()

    // Terminal rows (Resolved moderation, SETTLED withdrawal) still navigate.
    const openButtons = screen.getAllByText('Open')
    expect(openButtons.length).toBeGreaterThan(0)

    // Notification state (per-row badges) and work state (per-row column)
    // are distinct: the filter <option> also reads "Unread", so count badges.
    const unreadBadges = screen.getAllByText('Unread')
    expect(unreadBadges.length).toBeGreaterThanOrEqual(5)
    const readBadges = screen.getAllByText('Read')
    expect(readBadges.length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('Notification')).toBeInTheDocument()
    expect(screen.getByText('Work status')).toBeInTheDocument()
  })

  it('falls back safely when work_status is absent without breaking user rows', () => {
    useAdminInboxMock.mockReturnValue(
      hookState([
        row({ id: 'n-legacy', type: 'order.created', work_status: undefined }),
        row({ id: 'n-null', type: 'support.ticket.created', work_status: null }),
      ])
    )
    renderPage()

    expect(screen.getAllByText('Status unavailable')).toHaveLength(2)
    // User-notification-style rows without projection still render actions.
    expect(screen.getAllByText('Mark read')).toHaveLength(2)
  })

  it('keeps pagination and filters unchanged', () => {
    useAdminInboxMock.mockReturnValue(
      hookState(SIX_DOMAIN_ROWS, { totalPages: 3, total: 60 })
    )
    renderPage()

    expect(screen.getByText('Category:')).toBeInTheDocument()
    expect(screen.getByText('Status:')).toBeInTheDocument()
    // Pagination control renders when more than one page exists.
    expect(screen.getByText('Previous')).toBeInTheDocument()
    expect(screen.getByText('Next')).toBeInTheDocument()
  })

  it('keeps the table horizontally scrollable on narrow viewports', () => {
    useAdminInboxMock.mockReturnValue(hookState(SIX_DOMAIN_ROWS))
    const { container } = renderPage()

    const scroller = container.querySelector('.overflow-auto')
    expect(scroller).not.toBeNull()
  })
})
