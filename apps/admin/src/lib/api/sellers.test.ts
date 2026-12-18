import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiGetMock = vi.hoisted(() => vi.fn())
const apiPostMock = vi.hoisted(() => vi.fn())

vi.mock('./client', () => ({
  api: {
    get: apiGetMock,
    post: apiPostMock,
  },
}))

import { listPendingBankAccounts, approveBankAccount, rejectBankAccount } from './sellers'

function pendingPage() {
  return {
    data: {
      items: [],
      count: 0,
      page: 1,
      page_size: 20,
      total_pages: 0,
    },
  }
}

describe('admin bank account review API client', () => {
  beforeEach(() => {
    apiGetMock.mockReset()
    apiPostMock.mockReset()
  })

  it('passes page and page_size to the pending bank account queue endpoint', async () => {
    apiGetMock.mockResolvedValue(pendingPage())

    await listPendingBankAccounts(2, 20)

    expect(apiGetMock).toHaveBeenCalledWith(
      '/api/v1/admin/bank-accounts/pending?page=2&page_size=20'
    )
  })

  it('posts bank account approve to the canonical review endpoint', async () => {
    apiPostMock.mockResolvedValue({
      data: { message: 'ok', bank_account_id: 'bank-1', status: 'approved' },
    })

    await approveBankAccount('user-1', 'bank-1')

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/user-verifications/user-1/bank-accounts/bank-1/approve',
      {}
    )
  })

  it('posts bank account reject to the canonical review endpoint', async () => {
    apiPostMock.mockResolvedValue({
      data: { message: 'ok', bank_account_id: 'bank-1', status: 'rejected' },
    })

    await rejectBankAccount('user-1', 'bank-1')

    expect(apiPostMock).toHaveBeenCalledWith(
      '/api/v1/admin/user-verifications/user-1/bank-accounts/bank-1/reject',
      {}
    )
  })
})
