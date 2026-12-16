import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiGetMock = vi.hoisted(() => vi.fn())
const apiPostMock = vi.hoisted(() => vi.fn())

vi.mock('./client', () => ({
  api: {
    get: apiGetMock,
    post: apiPostMock,
  },
}))

import {
  getPromotionContract,
  getPromotionContracts,
  stopPromotionContract,
} from './promotionMonitoring'

describe('promotion monitoring API client', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
    apiPostMock.mockReset()
  })

  it('requests the contract list with pagination and filters', async () => {
    const response = {
      contracts: [],
      total_count: 0,
      status_counts: [],
      page: 2,
      page_size: 50,
    }
    apiGetMock.mockResolvedValue({ data: response })

    const result = await getPromotionContracts({
      page: 2,
      page_size: 50,
      status: 'active',
      kind: 'internal',
      seller_id: 'seller-uuid',
      created_from: '2026-01-01',
      created_to: '2026-01-31',
    })

    expect(apiGetMock).toHaveBeenCalledWith(
      '/api/v1/admin/promotions/contracts?page=2&page_size=50&status=active&kind=internal&seller_id=seller-uuid&created_from=2026-01-01&created_to=2026-01-31'
    )
    expect(result).toEqual(response)
  })

  it('uses the canonical default page and page size', async () => {
    apiGetMock.mockResolvedValue({
      data: { contracts: [], total_count: 0, status_counts: [], page: 1, page_size: 20 },
    })

    await getPromotionContracts()

    expect(apiGetMock).toHaveBeenCalledWith(
      '/api/v1/admin/promotions/contracts?page=1&page_size=20'
    )
  })

  it('requests contract detail by encoded contract id', async () => {
    const contract = {
      contract_id: 'contract-1',
      seller_id: 'seller-1',
      seller_username: 'seller',
      seller_email: 'seller@example.com',
      kind: 'internal',
      status: 'active',
      created_at: '2026-11-02T10:00:00Z',
      planned_start: '2026-11-02T10:00:00Z',
      planned_finish: '2026-11-05T10:00:00Z',
      finalized_at: null,
      paused_at: null,
      total_paused_seconds: 0,
      pause_reason: null,
      terminal_reason: null,
      budget_rupiah: 30000,
      cpm_rupiah: 500,
      duration_days: 3,
      credit_applied_rupiah: 10000,
      amount_due_rupiah: 20000,
      funding_status: 'paid',
      direct_funded_rupiah: 20000,
      credit_funded_rupiah: 10000,
      allocation_balance_rupiah: 29999,
      qvi_count: 2,
      qvi_charge_rupiah: 1,
      released_to_credit_rupiah: 0,
      released_to_refund_pending_rupiah: 0,
      past_planned_finish_awaiting_finalization: false,
      allocation_account_id: 'allocation-1',
      qvi_period: [],
      qvi_by_surface: [],
      delivery_events: { included_count: 0, impression_count: 0, click_count: 0 },
      ticket_counts: [],
      targets: [],
      geographies: [],
      billing: null,
      late_capture_refund_rupiah: 0,
      qvi_charge_ledger_rupiah: 1,
    }
    apiGetMock.mockResolvedValue({ data: { contract } })

    const result = await getPromotionContract('contract/with space')

    expect(apiGetMock).toHaveBeenCalledWith(
      '/api/v1/admin/promotions/contracts/contract%2Fwith%20space'
    )
    expect(result).toEqual(contract)
  })

  it('stops a contract through the canonical admin stop route with no body fields', async () => {
    const response = {
      message: 'Promotion contract stopped',
      contract_id: 'contract-1',
    }
    apiPostMock.mockResolvedValue({ data: response })

    const result = await stopPromotionContract('contract/with space')

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/promotions/contracts/contract%2Fwith%20space/stop',
      {}
    )
    expect(result).toEqual(response)
  })
})
