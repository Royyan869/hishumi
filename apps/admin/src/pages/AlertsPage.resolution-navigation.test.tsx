import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { AlertsPage } from './AlertsPage'
import type { Alert } from '@/types/alert'

const useAlertsMock = vi.hoisted(() => vi.fn())
const useAlertStatsMock = vi.hoisted(() => vi.fn())
const useAlertActionsMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useAlerts', () => ({
  useAlerts: useAlertsMock,
  useAlertStats: useAlertStatsMock,
  useAlertActions: useAlertActionsMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

const resolutionAlert: Alert = {
  id: 'alert-1',
  alert_type: 'resolution_admin_review',
  severity: 'high',
  entity_type: 'resolution_case',
  entity_id: 'case-1',
  message: 'Resolution case requires Admin Review.',
  metadata: { case_id: 'case-1' },
  status: 'open',
  created_at: '2026-12-08T00:00:00.000Z',
  updated_at: '2026-12-08T00:00:00.000Z',
}

function renderAlerts() {
  return render(
    <MemoryRouter initialEntries={['/alerts']}>
      <Routes>
        <Route path="/alerts" element={<AlertsPage />} />
        <Route path="/resolution-cases/:id" element={<div>case-workspace</div>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('AlertsPage resolution navigation', () => {
  beforeEach(() => {
    useAlertsMock.mockReset()
    useAlertStatsMock.mockReset()
    useAlertActionsMock.mockReset()
    useAuthMock.mockReset()

    useAlertsMock.mockReturnValue({
      alerts: [resolutionAlert],
      loading: false,
      error: null,
      count: 1,
      totalPages: 1,
      refetch: vi.fn(),
    })
    useAlertStatsMock.mockReturnValue({ stats: null, refetch: vi.fn() })
    useAlertActionsMock.mockReturnValue({
      acknowledge: vi.fn(),
      resolve: vi.fn(),
      markFalsePositive: vi.fn(),
      loading: false,
    })
  })

  it('opens the canonical Resolution workspace for a decision-capable admin', async () => {
    useAuthMock.mockReturnValue({
      user: { id: 'admin-1' },
      capabilities: ['governance.alert.read', 'finance.resolution.manage'],
    })
    const user = userEvent.setup()
    renderAlerts()

    const navigateLink = screen.getByTitle(
      'Navigate to resolution_case list (copy ID to filter)',
    )
    await user.click(navigateLink)

    expect(await screen.findByText('case-workspace')).toBeInTheDocument()
  })

  it('does not imply Resolution access to an alert-only reader', () => {
    useAuthMock.mockReturnValue({
      user: { id: 'alert-reader' },
      capabilities: ['governance.alert.read'],
    })
    renderAlerts()

    expect(
      screen.queryByTitle('Navigate to resolution_case list (copy ID to filter)'),
    ).not.toBeInTheDocument()
  })
})
