import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ResolutionCasesPage } from './ResolutionCasesPage'
import { RequireCapability } from '@/components/auth/RequireCapability'
import type { ResolutionCase } from '@/lib/api/resolutionCases'

const listResolutionCasesMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api/resolutionCases', () => ({
  listResolutionCases: listResolutionCasesMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

function makeCase(overrides: Partial<ResolutionCase> = {}): ResolutionCase {
  return {
    ID: '12345678-abcd-4abc-9abc-123456789abc',
    OrderID: '87654321-abcd-4abc-9abc-123456789abc',
    BuyerID: 'buyer-1',
    SellerID: 'seller-1',
    Status: 'admin_review',
    SettlementStatus: 'none',
    ReasonCode: 'item_damaged',
    RequestedAmount: 100000,
    OpenedAt: '2026-12-08T00:00:00.000Z',
    ...overrides,
  }
}

function renderList() {
  return render(
    <MemoryRouter initialEntries={['/resolution-cases']}>
      <Routes>
        <Route path="/resolution-cases" element={<ResolutionCasesPage />} />
        <Route path="/resolution-cases/:id" element={<div>case-detail</div>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('ResolutionCasesPage', () => {
  beforeEach(() => {
    listResolutionCasesMock.mockReset()
    useAuthMock.mockReturnValue({
      user: { id: 'admin-1' },
      capabilities: ['finance.resolution.manage'],
    })
  })

  it('renders the loading state before the first load completes', () => {
    listResolutionCasesMock.mockReturnValue(new Promise(() => {}))
    renderList()
    expect(screen.getByRole('status')).toBeInTheDocument()
  })

  it('renders an empty state when the queue has no cases', async () => {
    listResolutionCasesMock.mockResolvedValue({ cases: [], total: 0 })
    renderList()
    expect(await screen.findByText('No resolution cases')).toBeInTheDocument()
  })

  it('renders escalated cases and opens the workspace', async () => {
    listResolutionCasesMock.mockResolvedValue({ cases: [makeCase()], total: 1 })
    const user = userEvent.setup()
    renderList()

    expect(await screen.findByText('item damaged')).toBeInTheDocument()
    expect(screen.getAllByText('Admin review').length).toBeGreaterThan(0)
    expect(screen.getByText('1 cases')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Review' }))
    expect(await screen.findByText('case-detail')).toBeInTheDocument()
  })

  it('renders an error and retries the canonical list request', async () => {
    listResolutionCasesMock
      .mockRejectedValueOnce(new Error('Backend unavailable'))
      .mockResolvedValueOnce({ cases: [], total: 0 })

    const user = userEvent.setup()
    renderList()

    expect(await screen.findByText('Failed to load cases')).toBeInTheDocument()
    expect(screen.getByText('Backend unavailable')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Retry' }))

    await waitFor(() => expect(listResolutionCasesMock).toHaveBeenCalledTimes(2))
    expect(await screen.findByText('No resolution cases')).toBeInTheDocument()
  })

  it('denies an alert-only admin without finance.resolution.manage', () => {
    useAuthMock.mockReturnValue({
      user: { id: 'alert-reader' },
      capabilities: ['governance.alert.read'],
    })
    listResolutionCasesMock.mockResolvedValue({ cases: [], total: 0 })

    render(
      <MemoryRouter>
        <RequireCapability cap="finance.resolution.manage">
          <ResolutionCasesPage />
        </RequireCapability>
      </MemoryRouter>,
    )

    expect(screen.getByText('Access Denied')).toBeInTheDocument()
    expect(listResolutionCasesMock).not.toHaveBeenCalled()
  })
})
