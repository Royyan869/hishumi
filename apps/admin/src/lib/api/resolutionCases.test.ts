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
  decideResolutionCase,
  getResolutionCase,
  listResolutionCases,
  retryResolutionSettlement,
} from './resolutionCases'

describe('resolutionCases API', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
    apiPostMock.mockReset()
  })

  it('lists cases with canonical filters and pagination', async () => {
    apiGetMock.mockResolvedValue({ data: { cases: [], total: 0 } })

    await listResolutionCases({
      status: 'admin_review',
      order_id: 'order-1',
      limit: 10,
      offset: 20,
    })

    expect(apiGetMock).toHaveBeenCalledWith(
      '/api/v1/admin/resolution-cases?status=admin_review&order_id=order-1&limit=10&offset=20',
    )
  })

  it('normalizes a null cases collection to the required empty array', async () => {
    apiGetMock.mockResolvedValue({ data: { cases: null, total: 0 } })

    const result = await listResolutionCases()

    expect(result).toEqual({ cases: [], total: 0 })
  })

  it('falls back to an empty queue when the response data is missing', async () => {
    apiGetMock.mockResolvedValue({ data: null })

    const result = await listResolutionCases()

    expect(result).toEqual({ cases: [], total: 0 })
  })

  it('loads one case with its audit trail', async () => {
    apiGetMock.mockResolvedValue({ data: { case: { ID: 'case-1' }, events: [] } })

    const result = await getResolutionCase('case-1')

    expect(apiGetMock).toHaveBeenCalledWith('/api/v1/admin/resolution-cases/case-1')
    expect(result.case.ID).toBe('case-1')
  })

  it.each([
    ['full_refund'],
    ['product_price_refund'],
    ['release'],
  ] as const)('posts the canonical %s decision without an amount', async (decision) => {
    apiPostMock.mockResolvedValue({ data: { ID: 'case-1' } })

    await decideResolutionCase('case-1', decision, 'evidence reviewed')

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/resolution-cases/case-1/decision',
      { decision, notes: 'evidence reviewed' },
    )
    const body = apiPostMock.mock.calls[0][1] as Record<string, unknown>
    expect(body).not.toHaveProperty('amount')
    expect(body).not.toHaveProperty('requested_amount')
  })

  it('retries settlement through the canonical backend action', async () => {
    apiPostMock.mockResolvedValue({ data: { ID: 'case-1' } })

    await retryResolutionSettlement('case-1')

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/resolution-cases/case-1/retry-settlement',
      {},
    )
  })

  it('propagates backend API errors unchanged', async () => {
    apiPostMock.mockRejectedValue(new Error('Resolution case is already final'))

    await expect(
      decideResolutionCase('case-1', 'full_refund', 'evidence reviewed'),
    ).rejects.toThrow('Resolution case is already final')
  })
})
