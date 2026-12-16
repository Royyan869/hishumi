import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { DashboardPage } from './DashboardPage'

const { FakeApiError } = vi.hoisted(() => {
  class FakeApiError extends Error {
    status: number
    constructor(status: number, message = 'request failed') {
      super(message)
      this.name = 'ApiError'
      this.status = status
    }
  }
  return { FakeApiError }
})

const apiGetMock = vi.hoisted(() => vi.fn())
const kycMock = vi.hoisted(() => vi.fn())
const resolutionMock = vi.hoisted(() => vi.fn())
const supportMock = vi.hoisted(() => vi.fn())
const outboxMock = vi.hoisted(() => vi.fn())
const alertsMock = vi.hoisted(() => vi.fn())
const reconMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api/client', () => ({
  api: { get: apiGetMock },
  ApiError: FakeApiError,
}))
vi.mock('@/lib/api/sellers', () => ({ listPendingVerifications: kycMock }))
vi.mock('@/lib/api/resolutionCases', () => ({ listResolutionCases: resolutionMock }))
vi.mock('@/lib/api/support', () => ({ listSupportTickets: supportMock }))
vi.mock('@/lib/api/outbox', () => ({ getOutboxDeadLetters: outboxMock }))
vi.mock('@/lib/api/alerts', () => ({ getAlertStats: alertsMock }))
vi.mock('@/lib/api/reconciliation', () => ({ getLatestReconciliationResult: reconMock }))

const SUMMARY = {
  total_users: 120,
  active_users_today: 7,
  active_sellers: 3,
  total_orders: 45,
  orders_today: 5,
  pending_reports: 2,
  total_revenue: 9000,
}

function mockDashboard(summary = SUMMARY) {
  apiGetMock.mockImplementation((url: string) => {
    if (url === '/api/v1/admin/dashboard') {
      return Promise.resolve({
        success: true,
        data: { data: { summary, generated_at: '2026-06-10T03:00:00Z' } },
        timestamp: '2026-06-10T03:00:00Z',
      })
    }
    if (url.startsWith('/api/v1/admin/appeals')) {
      return Promise.resolve({ data: { appeals: [], count: 4 } })
    }
    if (url.startsWith('/api/v1/admin/warnings')) {
      return Promise.resolve({ data: { warnings: [], count: 0 } })
    }
    if (url.startsWith('/api/v1/admin/payouts/withdrawals')) {
      return Promise.resolve({ data: { withdrawals: [] }, meta: { total: 6 } })
    }
    throw new Error(`unexpected GET ${url}`)
  })
}

function mockAttentionAllOk() {
  kycMock.mockResolvedValue({ items: [], count: 2, total_pages: 1 })
  resolutionMock.mockImplementation((params?: { status?: string }) =>
    Promise.resolve({ cases: [], total: params?.status === 'awaiting_seller' ? 1 : 2 }),
  )
  supportMock.mockResolvedValue({ tickets: [], total: 0, totalPages: 0 })
  outboxMock.mockResolvedValue({ deadLetters: [], meta: { total: 0, total_pages: 0 } })
  alertsMock.mockResolvedValue({ total: 3, active: 2, acknowledged: 1, resolved: 0, false_positive: 0, by_severity: {}, by_type: {} })
  reconMock.mockResolvedValue({
    id: 'recon-1',
    checked_at: '2026-06-10T02:00:00Z',
    severity: 'passed',
    action_taken: 'none',
    auto_repaired: false,
    total_accounts: 128,
    mismatched_accounts: 0,
    details: {},
    created_at: '2026-06-10T02:00:00Z',
  })
}

function renderPage() {
  return render(
    <MemoryRouter>
      <DashboardPage />
    </MemoryRouter>,
  )
}

beforeEach(() => {
  vi.clearAllMocks()
  mockDashboard()
  mockAttentionAllOk()
})

describe('DashboardPage Phase 1C', () => {
  it('keeps Phase 1A business overview labels and shows a WIB timestamp', async () => {
    renderPage()
    expect(await screen.findByText('New Signups Today')).toBeTruthy()
    expect(screen.getByText('All Orders')).toBeTruthy()
    expect(screen.getByText('Open Cases')).toBeTruthy()
    expect(screen.queryByText('Active Users Today')).toBeNull()
    await waitFor(() => {
      expect(screen.getAllByText(/WIB/).length).toBeGreaterThan(0)
    })
  })

  it('distinguishes zero from unavailable and links every card to its route', async () => {
    alertsMock.mockRejectedValue(new FakeApiError(403, 'forbidden'))
    renderPage()

    // Zero stays a visible zero…
    const warningsCard = (await screen.findByText('Active Warnings')).closest('a')
    expect(warningsCard?.getAttribute('href')).toBe('/moderation/warnings')
    const warningsValue = within(warningsCard as HTMLElement).getByText('0')
    expect(warningsValue).toBeTruthy()

    // …while a denied endpoint becomes Unavailable, never a fake zero.
    const alertsCard = await screen.findByText('Unresolved Alerts')
    const alertsLink = alertsCard.closest('a')
    expect(alertsLink?.getAttribute('href')).toBe('/alerts')
    expect(within(alertsLink as HTMLElement).getByText('Unavailable')).toBeTruthy()
  })

  it('shows reconciliation severity, mismatch count, and WIB check time', async () => {
    renderPage()
    expect(await screen.findByText('Passed')).toBeTruthy()
    const reconCard = screen.getByText('Reconciliation Status').closest('a')
    expect(reconCard?.getAttribute('href')).toBe('/finance/reconciliation')
    expect(within(reconCard as HTMLElement).getByText(/mismatched of 128 accounts/)).toBeTruthy()
    expect(within(reconCard as HTMLElement).getByText(/WIB/)).toBeTruthy()
  })

  it('shows "No run yet" when reconciliation has never run', async () => {
    reconMock.mockRejectedValue(new FakeApiError(404, 'not found'))
    renderPage()
    expect(await screen.findByText('No run yet')).toBeTruthy()
  })

  it('shows initial loading state before data arrives', async () => {
    renderPage()
    expect(screen.getByRole('status')).toBeTruthy()
    expect(await screen.findByText('Business Overview')).toBeTruthy()
  })

  it('marks Open Resolution Cases unavailable when one leg fails (no partial sum)', async () => {
    resolutionMock.mockImplementation((params?: { status?: string }) =>
      params?.status === 'awaiting_seller'
        ? Promise.resolve({ cases: [], total: 5 })
        : Promise.reject(new Error('boom')),
    )
    renderPage()
    const label = await screen.findByText('Open Resolution Cases')
    const link = label.closest('a') as HTMLElement
    expect(within(link).getByText('Unavailable')).toBeTruthy()
  })

  it('marks reconciliation unavailable on server error (not "No run yet")', async () => {
    reconMock.mockRejectedValue(new FakeApiError(500, 'server error'))
    renderPage()
    const label = await screen.findByText('Reconciliation Status')
    const link = label.closest('a') as HTMLElement
    expect(within(link).getByText('Unavailable')).toBeTruthy()
    expect(screen.queryByText('No run yet')).toBeNull()
  })

  it('keeps stale data with a warning and hides the timestamp when refresh fails', async () => {
    renderPage()
    expect(await screen.findByText('All Orders')).toBeTruthy()
    expect(screen.getByText(/^Updated:/)).toBeTruthy()

    apiGetMock.mockImplementation((url: string) => {
      if (url === '/api/v1/admin/dashboard') {
        return Promise.reject(new Error('down'))
      }
      if (url.startsWith('/api/v1/admin/appeals')) {
        return Promise.resolve({ data: { appeals: [], count: 4 } })
      }
      if (url.startsWith('/api/v1/admin/warnings')) {
        return Promise.resolve({ data: { warnings: [], count: 0 } })
      }
      if (url.startsWith('/api/v1/admin/payouts/withdrawals')) {
        return Promise.resolve({ data: { withdrawals: [] }, meta: { total: 6 } })
      }
      throw new Error(`unexpected GET ${url}`)
    })
    fireEvent.click(screen.getByRole('button', { name: /refresh/i }))

    expect(await screen.findByText('Refresh failed — showing last loaded data.')).toBeTruthy()
    // Old data stays, but the timestamp must not pretend it is fresh.
    expect(screen.getByText('All Orders')).toBeTruthy()
    expect(screen.queryByText(/^Updated:/)).toBeNull()
  })
})
