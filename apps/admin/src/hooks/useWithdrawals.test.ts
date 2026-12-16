import { renderHook, waitFor, act } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'

const apiGetMock = vi.hoisted(() => vi.fn())
const apiPostMock = vi.hoisted(() => vi.fn())

vi.mock('@/lib/api', () => ({
  api: {
    get: apiGetMock,
    post: apiPostMock,
  },
}))

import { useWithdrawals, useWithdrawalDetail, useWithdrawalActions } from './useWithdrawals'

describe('useWithdrawals (PASS_20E envelope unwrap regression)', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
  })

  it('unwraps the {data, meta} envelope backend actually returns', async () => {
    apiGetMock.mockResolvedValue({
      success: true,
      data: { withdrawals: [{ id: 'w1', seller_id: 's1', amount: 10000 }] },
      meta: { page: 1, per_page: 20, total: 1, total_pages: 1 },
      timestamp: '2026-01-01T00:00:00Z',
    })

    const { result } = renderHook(() => useWithdrawals())

    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(result.current.withdrawals).toHaveLength(1)
    expect(result.current.withdrawals[0].id).toBe('w1')
    expect(result.current.total).toBe(1)
    expect(result.current.totalPages).toBe(1)
  })

  it('renders an empty list (not an error) when the envelope has zero withdrawals', async () => {
    apiGetMock.mockResolvedValue({
      success: true,
      data: { withdrawals: [] },
      meta: { page: 1, per_page: 20, total: 0, total_pages: 0 },
      timestamp: '2026-01-01T00:00:00Z',
    })

    const { result } = renderHook(() => useWithdrawals())

    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(result.current.withdrawals).toEqual([])
    expect(result.current.total).toBe(0)
    expect(result.current.error).toBeNull()
  })
})

describe('useWithdrawalDetail (PASS_20E envelope unwrap regression)', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
  })

  it('unwraps data.withdrawal from the detail envelope', async () => {
    apiGetMock.mockResolvedValue({
      success: true,
      data: { withdrawal: { id: 'w1', seller_id: 's1', amount: 5000 } },
      timestamp: '2026-01-01T00:00:00Z',
    })

    const { result } = renderHook(() => useWithdrawalDetail('w1'))

    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(result.current.withdrawal?.id).toBe('w1')
  })
})

describe('useWithdrawalActions (provider approval + operator recovery)', () => {
  beforeEach(() => {
    apiPostMock.mockReset()
  })

  it('posts the optional OTP to the approve-iris endpoint', async () => {
    apiPostMock.mockResolvedValue({ status: 'SUBMITTED', already_advanced: false })

    const { result } = renderHook(() => useWithdrawalActions('w1'))
    await act(async () => {
      await result.current.approveIris('123456')
    })

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/payouts/withdrawals/w1/approve-iris',
      { otp: '123456' }
    )
  })

  it('sends an empty body when no OTP is provided', async () => {
    apiPostMock.mockResolvedValue({ status: 'SUBMITTED', already_advanced: false })

    const { result } = renderHook(() => useWithdrawalActions('w1'))
    await act(async () => {
      await result.current.approveIris()
    })

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/payouts/withdrawals/w1/approve-iris',
      {}
    )
  })

  it('posts a recovery command to the recover endpoint', async () => {
    apiPostMock.mockResolvedValue({ action: 'refund', ledger_posted: true })

    const { result } = renderHook(() => useWithdrawalActions('w1'))
    await act(async () => {
      await result.current.recover({
        action: 'refund',
        reason: 'gateway rejected; returning funds',
      })
    })

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/payouts/withdrawals/w1/recover',
      {
        action: 'refund',
        reason: 'gateway rejected; returning funds',
      }
    )
  })

  it('posts a provider-verification recovery command', async () => {
    apiPostMock.mockResolvedValue({ resolution: 'failed', provider_status: 'failed' })

    const { result } = renderHook(() => useWithdrawalActions('w1'))
    await act(async () => {
      await result.current.recover({
        action: 'verify_provider',
        reason: 'ambiguous submission review',
      })
    })

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/payouts/withdrawals/w1/recover',
      {
        action: 'verify_provider',
        reason: 'ambiguous submission review',
      }
    )
  })

  it('surfaces a recovery failure as an error and returns null', async () => {
    apiPostMock.mockRejectedValue(new Error('withdraw: recovery action not allowed for current status'))

    const { result } = renderHook(() => useWithdrawalActions('w1'))
    let returned: unknown = 'unset'
    await act(async () => {
      returned = await result.current.recover({ action: 'retry', reason: 'requeue' })
    })

    expect(returned).toBeNull()
    expect(result.current.error).toContain('not allowed')
  })
})
