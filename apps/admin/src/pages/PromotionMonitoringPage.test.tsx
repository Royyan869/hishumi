import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type {
  PromotionContractDetail,
  PromotionContractListItem,
} from '@/types/promotion-monitoring'
import { formatDateTime } from '@/lib/utils'
import { PromotionMonitoringPage } from './PromotionMonitoringPage'

const getPromotionContractsMock = vi.hoisted(() => vi.fn())
const getPromotionContractMock = vi.hoisted(() => vi.fn())
const stopPromotionContractMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api', () => ({
  getPromotionContracts: getPromotionContractsMock,
  getPromotionContract: getPromotionContractMock,
  stopPromotionContract: stopPromotionContractMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

const CONTRACT_ID = '11111111-1111-1111-1111-111111111111'
const TARGET_ID = '44444444-4444-4444-4444-444444444444'
const ALLOCATION_ACCOUNT_ID = '33333333-3333-3333-3333-333333333333'
const BILLING_ID = '55555555-5555-5555-5555-555555555555'

function makeContract(
  overrides: Partial<PromotionContractListItem> = {}
): PromotionContractListItem {
  return {
    contract_id: CONTRACT_ID,
    seller_id: '22222222-2222-2222-2222-222222222222',
    seller_username: 'seller-one',
    seller_email: 'seller@example.com',
    kind: 'internal',
    status: 'finalized',
    created_at: '2026-11-02T08:00:00Z',
    planned_start: '2026-11-02T09:00:00Z',
    planned_finish: '2026-11-05T09:00:00Z',
    finalized_at: '2026-11-05T09:05:00Z',
    paused_at: null,
    total_paused_seconds: 0,
    pause_reason: null,
    terminal_reason: null,
    budget_rupiah: 30_000,
    cpm_rupiah: 500,
    duration_days: 3,
    credit_applied_rupiah: 10_000,
    amount_due_rupiah: 20_000,
    funding_status: 'paid',
    direct_funded_rupiah: 20_000,
    credit_funded_rupiah: 10_000,
    allocation_balance_rupiah: 0,
    qvi_count: 2,
    qvi_charge_rupiah: 1,
    released_to_credit_rupiah: 9_999,
    released_to_refund_pending_rupiah: 20_000,
    past_planned_finish_awaiting_finalization: false,
    ...overrides,
  }
}

function makeDetail(overrides: Partial<PromotionContractDetail> = {}): PromotionContractDetail {
  return {
    ...makeContract(),
    allocation_account_id: ALLOCATION_ACCOUNT_ID,
    qvi_period: [
      { date: '2026-11-02', count: 1, charge_rupiah: 0 },
      { date: '2026-11-03', count: 1, charge_rupiah: 1 },
    ],
    qvi_by_surface: [
      { surface: 'feed', placement: 'feed_slot_1', count: 2, charge_rupiah: 1 },
    ],
    delivery_events: { included_count: 1, impression_count: 1, click_count: 0 },
    ticket_counts: [
      { status: 'issued', count: 0 },
      { status: 'consumed', count: 2 },
      { status: 'invalidated', count: 1 },
    ],
    targets: [
      {
        target_type: 'for_sale',
        target_id: TARGET_ID,
        position: 0,
        added_at: '2026-11-02T08:00:00Z',
      },
    ],
    geographies: [{ city_id: '3171', city_name: 'Jakarta Pusat', province_id: '31' }],
    billing: {
      id: BILLING_ID,
      status: 'paid',
      gross_amount: 20_000,
      created_at: '2026-11-02T08:00:00Z',
      updated_at: '2026-11-02T08:01:00Z',
    },
    late_capture_refund_rupiah: 5_000,
    qvi_charge_ledger_rupiah: 1,
    ...overrides,
  }
}

function makeListResponse(
  contracts: PromotionContractListItem[],
  overrides: Partial<{
    total_count: number
    page: number
    page_size: number
  }> = {}
) {
  const counts = new Map<string, number>()
  for (const contract of contracts) {
    counts.set(contract.status, (counts.get(contract.status) ?? 0) + 1)
  }
  return {
    contracts,
    total_count: contracts.length,
    status_counts: ['prepared', 'active', 'paused', 'finalizing', 'finalized'].map(
      (status) => ({
        status,
        count: counts.get(status) ?? 0,
      })
    ),
    page: 1,
    page_size: 20,
    ...overrides,
  }
}

function expectDefaultListParams() {
  expect(getPromotionContractsMock).toHaveBeenCalledWith({
    page: 1,
    page_size: 20,
    status: undefined,
    kind: undefined,
    seller_id: undefined,
    created_from: undefined,
    created_to: undefined,
  })
}

describe('PromotionMonitoringPage', () => {
  beforeEach(() => {
    getPromotionContractsMock.mockReset()
    getPromotionContractMock.mockReset()
    stopPromotionContractMock.mockReset()
    useAuthMock.mockReset()
    useAuthMock.mockReturnValue({ capabilities: ['promotion.contract.stop'] })
    getPromotionContractsMock.mockResolvedValue(makeListResponse([makeContract()]))
  })

  it('renders the contract list, summary, money, and operational indicator', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({ past_planned_finish_awaiting_finalization: true }),
      ])
    )

    render(<PromotionMonitoringPage />)

    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))
    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Promotion Monitoring' })).toBeInTheDocument()
    expect(screen.getByText('seller-one')).toBeInTheDocument()

    const summary = screen.getByTestId('promotion-summary')
    for (const label of [
      'Total Contracts',
      'Prepared',
      'Active',
      'Paused',
      'Finalizing',
      'Finalized',
    ]) {
      expect(within(summary).getByText(label)).toBeInTheDocument()
    }

    const totalCard = within(summary).getByText('Total Contracts').parentElement as HTMLElement
    expect(within(totalCard).getByText('1')).toBeInTheDocument()
    const finalizedCard = within(summary).getByText('Finalized').parentElement as HTMLElement
    expect(within(finalizedCard).getByText('1')).toBeInTheDocument()

    // Operational indicator, not a lifecycle status.
    expect(screen.getByText('Past planned finish')).toBeInTheDocument()

    // Backend integer money is formatted, never recomputed.
    expect(screen.getAllByText('Rp 30.000').length).toBeGreaterThan(0)
    expect(screen.getAllByText(/Rp 9\.999/).length).toBeGreaterThan(0)
    expect(screen.getAllByText(/Rp 20\.000/).length).toBeGreaterThan(0)

    expectDefaultListParams()
  })

  it('applies filters, resets pagination, and clears filters', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([makeContract()], { total_count: 45 })
    )

    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))
    expect(await screen.findByText('Page 1 of 3')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    await waitFor(() =>
      expect(getPromotionContractsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 2 })
      )
    )

    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'active' } })
    fireEvent.change(screen.getByLabelText('Kind'), { target: { value: 'internal' } })
    fireEvent.change(screen.getByLabelText('Seller ID'), {
      target: { value: ' seller-uuid ' },
    })
    fireEvent.change(screen.getByLabelText('Created From'), {
      target: { value: '2026-01-01' },
    })
    fireEvent.change(screen.getByLabelText('Created To'), {
      target: { value: '2026-01-31' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Apply Filters' }))

    await waitFor(() =>
      expect(getPromotionContractsMock).toHaveBeenLastCalledWith({
        page: 1,
        page_size: 20,
        status: 'active',
        kind: 'internal',
        seller_id: 'seller-uuid',
        created_from: '2026-01-01',
        created_to: '2026-01-31',
      })
    )

    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    await waitFor(() =>
      expect(getPromotionContractsMock).toHaveBeenLastCalledWith({
        page: 1,
        page_size: 20,
        status: undefined,
        kind: undefined,
        seller_id: undefined,
        created_from: undefined,
        created_to: undefined,
      })
    )
  })

  it('paginates with page and changes page_size', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([], { total_count: 45 })
    )

    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(screen.getByText('Page 1 of 3')).toBeInTheDocument())

    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    await waitFor(() =>
      expect(getPromotionContractsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 2, page_size: 20 })
      )
    )
    expect(screen.getByText('Page 2 of 3')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('Rows per page'), {
      target: { value: '50' },
    })
    await waitFor(() =>
      expect(getPromotionContractsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ page: 1, page_size: 50 })
      )
    )
    expect(screen.queryByText('Page 1 of 1')).not.toBeInTheDocument()
  })

  it('opens the detail by contract id and renders all monitoring sections', async () => {
    getPromotionContractMock.mockResolvedValue(makeDetail())

    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))

    fireEvent.click(
      screen.getByRole('button', { name: `View contract ${CONTRACT_ID}` })
    )

    await waitFor(() =>
      expect(getPromotionContractMock).toHaveBeenCalledWith(CONTRACT_ID)
    )
    expect(
      await screen.findByRole('heading', { name: 'Promotion Contract Detail' })
    ).toBeInTheDocument()

    for (const title of [
      'Lifecycle',
      'Contract',
      'Funding',
      'Allocation',
      'Qualified Viewable Impressions',
      'Delivery Events',
      'Tickets',
      'Targets',
      'Geography',
      'Finalization',
    ]) {
      expect(screen.getByRole('heading', { name: title })).toBeInTheDocument()
    }

    const qviSection = screen
      .getByRole('heading', { name: 'Qualified Viewable Impressions' })
      .closest('section') as HTMLElement
    expect(within(qviSection).getByText('2026-11-02')).toBeInTheDocument()
    expect(within(qviSection).getByText('2026-11-03')).toBeInTheDocument()
    expect(within(qviSection).getByText('feed_slot_1')).toBeInTheDocument()
    expect(within(qviSection).getAllByText('Rp 1').length).toBeGreaterThanOrEqual(1)

    const deliverySection = screen
      .getByRole('heading', { name: 'Delivery Events' })
      .closest('section') as HTMLElement
    expect(within(deliverySection).getAllByText('1')).toHaveLength(2)
    expect(within(deliverySection).getByText('0')).toBeInTheDocument()

    const ticketsSection = screen
      .getByRole('heading', { name: 'Tickets' })
      .closest('section') as HTMLElement
    expect(within(ticketsSection).getByText('issued')).toBeInTheDocument()
    expect(within(ticketsSection).getByText('consumed')).toBeInTheDocument()
    expect(within(ticketsSection).getByText('invalidated')).toBeInTheDocument()
    expect(within(ticketsSection).getByText('2')).toBeInTheDocument()

    const targetsSection = screen
      .getByRole('heading', { name: 'Targets' })
      .closest('section') as HTMLElement
    expect(within(targetsSection).getByText(TARGET_ID)).toBeInTheDocument()

    const geographySection = screen
      .getByRole('heading', { name: 'Geography' })
      .closest('section') as HTMLElement
    expect(within(geographySection).getByText('Jakarta Pusat')).toBeInTheDocument()

    const finalizationSection = screen
      .getByRole('heading', { name: 'Finalization' })
      .closest('section') as HTMLElement
    expect(within(finalizationSection).getByText('Rp 9.999')).toBeInTheDocument()
    expect(within(finalizationSection).getByText('Rp 20.000')).toBeInTheDocument()
    expect(within(finalizationSection).getByText('Rp 5.000')).toBeInTheDocument()

    // No finalization reason and no lifecycle mutation controls.
    expect(screen.queryByText(/finalization reason/i)).not.toBeInTheDocument()
    for (const name of [
      /^activate$/i,
      /^finalize$/i,
      /^cancel$/i,
      /^refund$/i,
      /^release$/i,
      /^pause$/i,
      /^resume$/i,
    ]) {
      expect(screen.queryByRole('button', { name })).not.toBeInTheDocument()
    }
  })

  it('renders a paused external campaign with backend pause facts only', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({
          kind: 'external',
          status: 'paused',
          paused_at: '2026-11-04T10:00:00Z',
          total_paused_seconds: 7_200,
          pause_reason: 'TARGET_INELIGIBLE',
          finalized_at: null,
          terminal_reason: null,
        }),
      ])
    )

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()
    expect(screen.getAllByText('Paused').length).toBeGreaterThan(0)
    expect(screen.getAllByText('External').length).toBeGreaterThan(0)
    expect(
      screen.getByText(`Paused at ${formatDateTime('2026-11-04T10:00:00Z')}`)
    ).toBeInTheDocument()
    expect(screen.getByText('Accumulated paused 2h')).toBeInTheDocument()
    expect(screen.getByText('Target Ineligible')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: `Stop contract ${CONTRACT_ID}` })
    ).toBeInTheDocument()
  })

  it('shows a manual pause reason without inventing a terminal reason', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({
          status: 'paused',
          paused_at: '2026-11-04T10:00:00Z',
          pause_reason: 'SELLER_REQUESTED',
          finalized_at: null,
          terminal_reason: null,
        }),
      ])
    )

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()
    expect(screen.getByText('Seller Requested')).toBeInTheDocument()
    expect(screen.queryByText('Stopped by seller')).not.toBeInTheDocument()
  })

  it('shows an unrecorded pause reason neutrally', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({
          status: 'paused',
          paused_at: '2026-11-04T10:00:00Z',
          pause_reason: null,
          finalized_at: null,
          terminal_reason: null,
        }),
      ])
    )

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()
    expect(screen.getByText('Not Recorded')).toBeInTheDocument()
    expect(screen.queryByText('Seller Requested')).not.toBeInTheDocument()
    expect(screen.queryByText('Target Ineligible')).not.toBeInTheDocument()
  })

  it('shows the raw backend code for an unknown pause reason', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({
          status: 'paused',
          paused_at: '2026-11-04T10:00:00Z',
          pause_reason: 'FUTURE_PAUSE_REASON',
          finalized_at: null,
          terminal_reason: null,
        }),
      ])
    )

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()
    expect(screen.getByText('Unknown pause reason')).toBeInTheDocument()
    expect(screen.getByText('Reported code: FUTURE_PAUSE_REASON')).toBeInTheDocument()
  })

  it('shows a stopped campaign as finalized plus its terminal reason', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({
          status: 'finalized',
          finalized_at: '2026-11-06T10:00:00Z',
          terminal_reason: 'ADMIN_STOPPED',
        }),
      ])
    )

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('Stopped by admin')).toBeInTheDocument()
    expect(screen.getAllByText('Finalized').length).toBeGreaterThan(0)
  })

  it('handles an unknown terminal reason without treating the raw code as the label', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({
          status: 'finalized',
          terminal_reason: 'FUTURE_REASON_V2',
        }),
      ])
    )

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('Unknown terminal reason')).toBeInTheDocument()
    expect(screen.getByText('Reported code: FUTURE_REASON_V2')).toBeInTheDocument()
  })

  it('shows the paused status filter and sends it to the backend', async () => {
    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))

    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'paused' } })
    fireEvent.click(screen.getByRole('button', { name: 'Apply Filters' }))

    await waitFor(() =>
      expect(getPromotionContractsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ status: 'paused' })
      )
    )
  })

  it('hides Admin Stop without promotion.contract.stop, even for a stoppable campaign', async () => {
    useAuthMock.mockReturnValue({ capabilities: ['finance.withdraw.read'] })
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({ status: 'active', finalized_at: null, terminal_reason: null }),
      ])
    )

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: `Stop contract ${CONTRACT_ID}` })
    ).not.toBeInTheDocument()
  })

  it('hides Admin Stop for a terminal campaign', async () => {
    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()
    expect(screen.getAllByText('Finalized').length).toBeGreaterThan(0)
    expect(
      screen.queryByRole('button', { name: `Stop contract ${CONTRACT_ID}` })
    ).not.toBeInTheDocument()
  })

  it('requires confirmation, sends no mutation on cancel, and refreshes after success', async () => {
    const active = makeContract({
      status: 'active',
      finalized_at: null,
      terminal_reason: null,
    })
    const stopped = makeContract({
      status: 'finalized',
      finalized_at: '2026-11-06T10:00:00Z',
      terminal_reason: 'ADMIN_STOPPED',
    })
    getPromotionContractsMock
      .mockResolvedValueOnce(makeListResponse([active]))
      .mockResolvedValueOnce(makeListResponse([stopped]))
    stopPromotionContractMock.mockResolvedValue({
      message: 'Promotion contract stopped',
      contract_id: CONTRACT_ID,
    })

    render(<PromotionMonitoringPage />)
    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: `Stop contract ${CONTRACT_ID}` }))
    expect(
      screen.getByRole('heading', { name: 'Stop Promotion Campaign' })
    ).toBeInTheDocument()
    expect(stopPromotionContractMock).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(stopPromotionContractMock).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: `Stop contract ${CONTRACT_ID}` }))
    fireEvent.click(screen.getByRole('button', { name: 'Stop Campaign' }))

    await waitFor(() =>
      expect(stopPromotionContractMock).toHaveBeenCalledWith(CONTRACT_ID)
    )
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(2))

    expect(await screen.findByText('Stopped by admin')).toBeInTheDocument()
    expect(
      screen.getByText('Campaign stopped. Campaign data was refreshed from the backend.')
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: `Stop contract ${CONTRACT_ID}` })
    ).not.toBeInTheDocument()
  })

  it('shows a rejected stop without mutating the campaign status locally', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({ status: 'active', finalized_at: null, terminal_reason: null }),
      ])
    )
    stopPromotionContractMock.mockRejectedValue(
      Object.assign(new Error('Promotion contract is already finalized'), {
        status: 409,
      })
    )

    render(<PromotionMonitoringPage />)
    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: `Stop contract ${CONTRACT_ID}` }))
    fireEvent.click(screen.getByRole('button', { name: 'Stop Campaign' }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Promotion contract is already finalized')
    expect(getPromotionContractsMock).toHaveBeenCalledTimes(1)
    expect(screen.getAllByText('Active').length).toBeGreaterThan(0)
    expect(screen.queryByText(/Campaign stopped/)).not.toBeInTheDocument()
  })

  it('surfaces a backend capability rejection instead of faking success', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({ status: 'active', finalized_at: null, terminal_reason: null }),
      ])
    )
    stopPromotionContractMock.mockRejectedValue(
      Object.assign(new Error('promotion.contract.stop capability required'), {
        status: 403,
      })
    )

    render(<PromotionMonitoringPage />)
    expect(await screen.findByText('seller@example.com')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: `Stop contract ${CONTRACT_ID}` }))
    fireEvent.click(screen.getByRole('button', { name: 'Stop Campaign' }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('promotion.contract.stop capability required')
    expect(getPromotionContractsMock).toHaveBeenCalledTimes(1)
    expect(screen.queryByText(/Campaign stopped/)).not.toBeInTheDocument()
  })

  it('opens the same stop confirmation from the detail modal', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({ status: 'active', finalized_at: null, terminal_reason: null }),
      ])
    )
    getPromotionContractMock.mockResolvedValue(
      makeDetail({ status: 'active', finalized_at: null, terminal_reason: null })
    )

    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))

    fireEvent.click(screen.getByRole('button', { name: `View contract ${CONTRACT_ID}` }))
    await screen.findByRole('heading', { name: 'Promotion Contract Detail' })

    fireEvent.click(
      screen.getByRole('button', { name: `Stop campaign ${CONTRACT_ID}` })
    )

    expect(
      screen.getByRole('heading', { name: 'Stop Promotion Campaign' })
    ).toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: 'Promotion Contract Detail' })
    ).not.toBeInTheDocument()
    expect(stopPromotionContractMock).not.toHaveBeenCalled()
  })

  it('shows pause reason in the detail lifecycle section without mixing terminal reason', async () => {
    getPromotionContractsMock.mockResolvedValue(
      makeListResponse([
        makeContract({
          status: 'paused',
          paused_at: '2026-11-04T10:00:00Z',
          pause_reason: 'TARGET_INELIGIBLE',
          finalized_at: null,
          terminal_reason: null,
        }),
      ])
    )
    getPromotionContractMock.mockResolvedValue(
      makeDetail({
        status: 'paused',
        paused_at: '2026-11-04T10:00:00Z',
        pause_reason: 'TARGET_INELIGIBLE',
        finalized_at: null,
        terminal_reason: null,
      })
    )

    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))

    fireEvent.click(screen.getByRole('button', { name: `View contract ${CONTRACT_ID}` }))
    await screen.findByRole('heading', { name: 'Promotion Contract Detail' })

    const lifecycle = screen
      .getByRole('heading', { name: 'Lifecycle' })
      .closest('section') as HTMLElement
    expect(within(lifecycle).getByText('Pause Reason')).toBeInTheDocument()
    expect(within(lifecycle).getByText('Target Ineligible')).toBeInTheDocument()
    expect(within(lifecycle).getByText('Not terminal')).toBeInTheDocument()
  })

  it('shows an empty state when no contracts exist', async () => {
    getPromotionContractsMock.mockResolvedValue(makeListResponse([]))

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('No Promotion Contracts')).toBeInTheDocument()
    expect(
      screen.getByText('No promotion contracts have been created.')
    ).toBeInTheDocument()
  })

  it('shows a filtered no-result state and clears filters', async () => {
    getPromotionContractsMock.mockResolvedValue(makeListResponse([]))

    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))

    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'active' } })
    fireEvent.click(screen.getByRole('button', { name: 'Apply Filters' }))

    expect(
      await screen.findByText('No promotion contracts match the current filters.')
    ).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
    await waitFor(() =>
      expect(getPromotionContractsMock).toHaveBeenLastCalledWith(
        expect.objectContaining({ status: undefined })
      )
    )
  })

  it('shows the initial loading state', () => {
    getPromotionContractsMock.mockReturnValue(new Promise(() => undefined))

    render(<PromotionMonitoringPage />)

    expect(screen.getByRole('status')).toBeInTheDocument()
  })

  it('shows an error state and retries', async () => {
    getPromotionContractsMock
      .mockRejectedValueOnce(new Error('boom'))
      .mockResolvedValueOnce(makeListResponse([]))

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('boom')).toBeInTheDocument()
    expect(screen.getByText('Failed to load promotion contracts')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))

    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(2))
    expect(await screen.findByText('No Promotion Contracts')).toBeInTheDocument()
  })

  it('shows access denied for a forbidden response without a retry action', async () => {
    const forbidden = Object.assign(
      new Error('Access denied. You do not have sufficient permissions for this action.'),
      { status: 403 }
    )
    getPromotionContractsMock.mockRejectedValue(forbidden)

    render(<PromotionMonitoringPage />)

    expect(await screen.findByText('Access denied')).toBeInTheDocument()
    expect(
      screen.getByText(
        'Access denied. You do not have sufficient permissions for this action.'
      )
    ).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument()
  })

  it('shows access denied in the detail modal for a forbidden response', async () => {
    getPromotionContractMock.mockRejectedValue(
      Object.assign(new Error('Access denied.'), { status: 403 })
    )

    render(<PromotionMonitoringPage />)
    await waitFor(() => expect(getPromotionContractsMock).toHaveBeenCalledTimes(1))

    fireEvent.click(
      screen.getByRole('button', { name: `View contract ${CONTRACT_ID}` })
    )

    expect(await screen.findByText('Access denied')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Retry' })).not.toBeInTheDocument()
  })
})
