import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiMocks = vi.hoisted(() => ({
  listPendingVerifications: vi.fn(),
  getVerificationDetail: vi.fn(),
  approveVerification: vi.fn(),
  rejectVerification: vi.fn(),
  requestVerificationResubmission: vi.fn(),
  suspendVerification: vi.fn(),
  revokeVerification: vi.fn(),
  investigateVerification: vi.fn(),
  restoreVerification: vi.fn(),
  listPendingBankAccounts: vi.fn(),
  approveBankAccount: vi.fn(),
  rejectBankAccount: vi.fn(),
}))

vi.mock('@/lib/api', () => apiMocks)

import { usePendingBankAccounts } from './useUserVerifications'

function bankItem(id: string) {
  return {
    id,
    user_id: `user-${id}`,
    username: `user-${id}`,
    full_name: 'Budi Santoso',
    kyc_status: 'approved',
    bank_name: 'Bank Central Asia',
    bank_code: 'BCA',
    account_number: '****6789',
    account_holder_name: 'Budi Santoso',
    is_default: true,
    status: 'pending_review' as const,
    created_at: '2026-12-01T00:00:00Z',
  }
}

function pendingBankPage(page: number, totalPages: number, count: number, ids: string[]) {
  return {
    items: ids.map(bankItem),
    count,
    page,
    page_size: 20,
    total_pages: totalPages,
  }
}

describe('usePendingBankAccounts pagination', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('requests page 1 with the page size and follows backend total_pages', async () => {
    apiMocks.listPendingBankAccounts.mockResolvedValueOnce(
      pendingBankPage(1, 4, 50, ['bank-1'])
    )

    const { result } = renderHook(() => usePendingBankAccounts(1, 20))

    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(apiMocks.listPendingBankAccounts).toHaveBeenCalledWith(1, 20)
    expect(result.current.page).toBe(1)
    expect(result.current.total).toBe(50)
    expect(result.current.totalPages).toBe(4)
    expect(result.current.items.map((item) => item.id)).toEqual(['bank-1'])
  })

  it('requests page 2 after setPage and refetches the active page after mutation', async () => {
    apiMocks.listPendingBankAccounts
      .mockResolvedValueOnce(pendingBankPage(1, 2, 21, ['bank-1']))
      .mockResolvedValueOnce(pendingBankPage(2, 2, 21, ['bank-2']))
      .mockResolvedValueOnce(pendingBankPage(2, 2, 21, ['bank-2-refreshed']))

    const { result } = renderHook(() => usePendingBankAccounts(1, 20))
    await waitFor(() => expect(result.current.loading).toBe(false))

    act(() => {
      result.current.setPage(2)
    })

    await waitFor(() => expect(result.current.page).toBe(2))
    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(apiMocks.listPendingBankAccounts).toHaveBeenLastCalledWith(2, 20)
    expect(result.current.items.map((item) => item.id)).toEqual(['bank-2'])

    await act(async () => {
      await result.current.refetch()
    })

    expect(apiMocks.listPendingBankAccounts).toHaveBeenLastCalledWith(2, 20)
    expect(result.current.items.map((item) => item.id)).toEqual(['bank-2-refreshed'])
    expect(result.current.totalPages).toBe(2)
  })

  it('moves from an emptied page after mutation to the nearest previous page without looping', async () => {
    apiMocks.listPendingBankAccounts
      .mockResolvedValueOnce(pendingBankPage(1, 2, 21, ['bank-1']))
      .mockResolvedValueOnce(pendingBankPage(2, 2, 21, ['bank-2']))
      .mockResolvedValueOnce(pendingBankPage(2, 1, 20, []))
      .mockResolvedValueOnce(pendingBankPage(1, 1, 20, ['bank-1']))

    const { result } = renderHook(() => usePendingBankAccounts(1, 20))
    await waitFor(() => expect(result.current.loading).toBe(false))

    act(() => {
      result.current.setPage(2)
    })
    await waitFor(() => expect(result.current.page).toBe(2))
    await waitFor(() => expect(result.current.loading).toBe(false))

    // Mutation on page 2 empties it; the refreshed response says page 1 is the
    // only remaining page.
    await act(async () => {
      await result.current.refetch()
    })

    await waitFor(() => expect(result.current.page).toBe(1))
    await waitFor(() => expect(result.current.loading).toBe(false))

    expect(apiMocks.listPendingBankAccounts).toHaveBeenNthCalledWith(1, 1, 20)
    expect(apiMocks.listPendingBankAccounts).toHaveBeenNthCalledWith(2, 2, 20)
    expect(apiMocks.listPendingBankAccounts).toHaveBeenNthCalledWith(3, 2, 20)
    expect(apiMocks.listPendingBankAccounts).toHaveBeenNthCalledWith(4, 1, 20)
    expect(result.current.items.map((item) => item.id)).toEqual(['bank-1'])
    expect(result.current.totalPages).toBe(1)

    await new Promise((resolve) => setTimeout(resolve, 40))
    expect(apiMocks.listPendingBankAccounts).toHaveBeenCalledTimes(4)
  })
})
