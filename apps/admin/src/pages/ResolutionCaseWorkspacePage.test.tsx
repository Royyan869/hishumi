import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ResolutionCaseWorkspacePage } from './ResolutionCaseWorkspacePage'
import { RequireCapability } from '@/components/auth/RequireCapability'
import { ApiError } from '@/lib/api/client'
import type { ResolutionCase, ResolutionCaseEvent } from '@/lib/api/resolutionCases'

const decideResolutionCaseMock = vi.hoisted(() => vi.fn())
const getResolutionCaseMock = vi.hoisted(() => vi.fn())
const retryResolutionSettlementMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api/resolutionCases', () => ({
  decideResolutionCase: decideResolutionCaseMock,
  getResolutionCase: getResolutionCaseMock,
  retryResolutionSettlement: retryResolutionSettlementMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

function makeCase(overrides: Partial<ResolutionCase> = {}): ResolutionCase {
  return {
    ID: 'case-1',
    OrderID: 'order-1',
    BuyerID: 'buyer-1',
    SellerID: 'seller-1',
    Status: 'admin_review',
    SettlementStatus: 'none',
    ReasonCode: 'item_damaged',
    Description: 'The item arrived cracked.',
    EvidenceURLs: ['https://cdn.example.test/evidence-1.jpg'],
    RequestedAmount: 100000,
    SellerResponseDeadline: '2026-12-09T00:00:00.000Z',
    SellerDecision: 'rejected',
    SellerNotes: 'The item was shipped intact.',
    SellerEvidenceURLs: ['https://cdn.example.test/seller-1.jpg'],
    OpenedAt: '2026-12-08T00:00:00.000Z',
    ...overrides,
  }
}

const events: ResolutionCaseEvent[] = [
  {
    ID: 'event-2',
    CaseID: 'case-1',
    ActorRole: 'admin',
    EventType: 'resolution.admin_decided',
    FromStatus: 'admin_review',
    ToStatus: 'resolved_refund',
    CreatedAt: '2026-12-08T01:00:00.000Z',
  },
]

function renderPage() {
  return render(
    <MemoryRouter initialEntries={['/resolution-cases/case-1']}>
      <Routes>
        <Route path="/resolution-cases/:id" element={<ResolutionCaseWorkspacePage />} />
        <Route path="/resolution-cases" element={<div>case-list</div>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('ResolutionCaseWorkspacePage', () => {
  beforeEach(() => {
    decideResolutionCaseMock.mockReset()
    getResolutionCaseMock.mockReset()
    retryResolutionSettlementMock.mockReset()
    useAuthMock.mockReturnValue({
      user: { id: 'admin-1' },
      capabilities: ['finance.resolution.manage'],
    })
    getResolutionCaseMock.mockResolvedValue({ case: makeCase(), events: [] })
  })

  it('renders the full case context needed for an Admin decision', async () => {
    getResolutionCaseMock.mockResolvedValue({ case: makeCase(), events })
    renderPage()

    expect(await screen.findByText('item damaged')).toBeInTheDocument()
    expect(screen.getByText('The item arrived cracked.')).toBeInTheDocument()
    expect(screen.getByText('Seller rejected — escalated to Admin')).toBeInTheDocument()
    expect(screen.getByText('The item was shipped intact.')).toBeInTheDocument()
    expect(screen.getByText('Seller deadline')).toBeInTheDocument()

    const buyerEvidence = screen
      .getAllByRole('link', { name: 'Evidence 1' })
      .find((link) => link.getAttribute('href') === 'https://cdn.example.test/evidence-1.jpg')
    expect(buyerEvidence).toBeDefined()
    expect(buyerEvidence).toHaveAttribute('rel', 'noreferrer noopener')
    const sellerEvidence = screen
      .getAllByRole('link', { name: 'Evidence 1' })
      .find((link) => link.getAttribute('href') === 'https://cdn.example.test/seller-1.jpg')
    expect(sellerEvidence).toBeDefined()

    expect(screen.getByText('resolution.admin_decided')).toBeInTheDocument()
    expect(screen.getByText('admin review → resolved refund')).toBeInTheDocument()
  })

  it('loads a case whose optional evidence and event arrays are empty', async () => {
    getResolutionCaseMock.mockResolvedValue({
      case: makeCase({ EvidenceURLs: [], SellerEvidenceURLs: [] }),
      events: [],
    })
    renderPage()

    expect(await screen.findByText('item damaged')).toBeInTheDocument()
    expect(screen.getAllByText('None provided')).toHaveLength(2)
    expect(screen.getByText('No events')).toBeInTheDocument()
  })

  it('does not render an unsafe evidence scheme as a link', async () => {
    getResolutionCaseMock.mockResolvedValue({
      case: makeCase({
        EvidenceURLs: ['https://cdn.example.test/ok.jpg', 'javascript:alert(1)'],
        SellerEvidenceURLs: [],
      }),
      events: [],
    })
    renderPage()

    expect(await screen.findByRole('link', { name: 'Evidence 1' })).toBeInTheDocument()
    expect(screen.getByText('Evidence 2 (unavailable)')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'Evidence 2' })).not.toBeInTheDocument()
  })

  it('renders a failed settlement and retries only through the backend action', async () => {
    getResolutionCaseMock.mockResolvedValue({
      case: makeCase({ Status: 'resolved_refund', SettlementStatus: 'failed' }),
      events: [],
    })
    retryResolutionSettlementMock.mockResolvedValue({ ID: 'case-1' })

    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('Failed')).toBeInTheDocument()
    expect(screen.getByText(/canonical backend retry action/)).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Retry failed settlement' }))

    await waitFor(() =>
      expect(retryResolutionSettlementMock).toHaveBeenCalledWith('case-1'),
    )
    expect(decideResolutionCaseMock).not.toHaveBeenCalled()
    expect(getResolutionCaseMock).toHaveBeenCalledTimes(2)
  })

  it('renders pending settlement as unconfirmed without a retry action', async () => {
    getResolutionCaseMock.mockResolvedValue({
      case: makeCase({ Status: 'resolved_refund', SettlementStatus: 'pending' }),
      events: [],
    })
    renderPage()

    expect(await screen.findByText('Pending / unconfirmed')).toBeInTheDocument()
    expect(screen.getByText(/gateway outcome is pending or unconfirmed/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Retry failed settlement' })).not.toBeInTheDocument()
  })

  it('renders succeeded settlement without a retry action', async () => {
    getResolutionCaseMock.mockResolvedValue({
      case: makeCase({
        Status: 'resolved_refund',
        SettlementStatus: 'succeeded',
        AdminDecision: 'full_refund',
        AdminDecisionAmount: 100000,
        ClosedAt: '2026-12-08T02:00:00.000Z',
      }),
      events: [],
    })
    renderPage()

    expect(await screen.findByText('Succeeded')).toBeInTheDocument()
    expect(screen.getByText('Full refund')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Retry failed settlement' })).not.toBeInTheDocument()
  })

  it('shows exactly the three canonical decisions and no amount input', async () => {
    renderPage()

    expect(await screen.findByRole('button', { name: 'Full refund' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Product-price refund' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Release to seller' })).toBeInTheDocument()
    expect(screen.queryByText(/partial refund/i)).not.toBeInTheDocument()
    expect(screen.queryByLabelText(/^amount/i)).not.toBeInTheDocument()
  })

  it.each([
    ['Full refund', 'full_refund'],
    ['Product-price refund', 'product_price_refund'],
    ['Release to seller', 'release'],
  ] as const)('submits the %s decision with canonical payload', async (label, decision) => {
    decideResolutionCaseMock.mockResolvedValue({ ID: 'case-1' })
    const user = userEvent.setup()
    renderPage()

    await user.type(await screen.findByLabelText(/Resolution notes/), 'evidence reviewed')
    await user.click(screen.getByRole('button', { name: label }))

    await waitFor(() =>
      expect(decideResolutionCaseMock).toHaveBeenCalledWith(
        'case-1',
        decision,
        'evidence reviewed',
      ),
    )
    const payload = decideResolutionCaseMock.mock.calls[0]
    expect(payload).toHaveLength(3)
  })

  it('handles a stale CASE_FINAL response by reloading and removing decision actions', async () => {
    const stale = new ApiError(
      409,
      { success: false, error: { code: 'CASE_FINAL', message: 'Resolution case is already final' } },
      'Resolution case is already final',
    )
    decideResolutionCaseMock.mockRejectedValue(stale)
    getResolutionCaseMock
      .mockResolvedValueOnce({ case: makeCase(), events: [] })
      .mockResolvedValueOnce({
        case: makeCase({ Status: 'resolved_release', SettlementStatus: 'succeeded' }),
        events: [],
      })

    const user = userEvent.setup()
    renderPage()

    await user.type(await screen.findByLabelText(/Resolution notes/), 'evidence reviewed')
    await user.click(screen.getByRole('button', { name: 'Full refund' }))

    expect(
      await screen.findByText(/Resolution case is already final.*latest case status has been loaded/),
    ).toBeInTheDocument()
    expect(screen.getByText('Resolved — released to seller')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Full refund' })).not.toBeInTheDocument()
    expect(getResolutionCaseMock).toHaveBeenCalledTimes(2)
  })

  it('renders an API error and retries the detail load', async () => {
    getResolutionCaseMock
      .mockRejectedValueOnce(new Error('Backend unavailable'))
      .mockResolvedValueOnce({ case: makeCase(), events: [] })

    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('Resolution case not found')).toBeInTheDocument()
    expect(screen.getByText('Backend unavailable')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Retry' }))

    expect(await screen.findByText('item damaged')).toBeInTheDocument()
    expect(getResolutionCaseMock).toHaveBeenCalledTimes(2)
  })

  it('denies an alert-only admin without finance.resolution.manage', () => {
    useAuthMock.mockReturnValue({
      user: { id: 'alert-reader' },
      capabilities: ['governance.alert.read'],
    })

    render(
      <MemoryRouter initialEntries={['/resolution-cases/case-1']}>
        <Routes>
          <Route
            path="/resolution-cases/:id"
            element={
              <RequireCapability cap="finance.resolution.manage">
                <ResolutionCaseWorkspacePage />
              </RequireCapability>
            }
          />
        </Routes>
      </MemoryRouter>,
    )

    expect(screen.getByText('Access Denied')).toBeInTheDocument()
    expect(getResolutionCaseMock).not.toHaveBeenCalled()
  })
})
