import { MemoryRouter } from 'react-router-dom'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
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
  isUuidLike: (value: string | null | undefined) =>
    typeof value === 'string' &&
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value),
}))

vi.mock('@/lib/api', () => apiMocks)

import { UserVerificationsPage } from './UserVerificationsPage'
import { formatDateTime } from '@/lib/utils'
import type { AdminVerificationDocument, UserVerificationDetail } from '@/types'

const KYC_ID = 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'
const BANK_ID = 'bbbbbbbb-cccc-dddd-eeee-ffffffffffff'

function makeBankAccount(overrides: Partial<UserVerificationDetail['bank_accounts'][number]> = {}) {
  return {
    id: BANK_ID,
    bank_name: 'Bank Central Asia',
    bank_code: 'BCA',
    account_number: '****6789',
    account_holder_name: 'Budi S.',
    is_default: true,
    status: 'pending_review' as const,
    ...overrides,
  }
}

function makeDetail(overrides: Partial<UserVerificationDetail> = {}): UserVerificationDetail {
  return {
    user_id: KYC_ID,
    username: 'kyc-user',
    store_name: null,
    status: 'approved',
    full_name: 'Budi Santoso',
    submitted_at: '2026-11-01T00:00:00Z',
    documents: [],
    bank_accounts: [makeBankAccount()],
    ...overrides,
  }
}

function makeDocument(overrides: Partial<AdminVerificationDocument> = {}): AdminVerificationDocument {
  return {
    id: 'doc-1',
    document_type: 'identity_ktp',
    document_name: 'KTP',
    view_url: 'https://example.test/doc',
    status: 'approved',
    submitted_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

function makePendingBank(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    user_id: `user-${id}`,
    username: `user-${id}`,
    full_name: 'Budi Santoso',
    kyc_status: 'approved',
    bank_name: 'Bank Central Asia',
    bank_code: 'BCA',
    account_number: `****${id.slice(-4)}`,
    account_holder_name: `Holder ${id}`,
    is_default: false,
    status: 'pending_review' as const,
    created_at: '2026-12-01T00:00:00Z',
    ...overrides,
  }
}

function renderPage(entry = '/users/verifications') {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <UserVerificationsPage />
    </MemoryRouter>
  )
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMocks.listPendingVerifications.mockResolvedValue({
    items: [],
    count: 0,
    total_pages: 0,
  })
  apiMocks.listPendingBankAccounts.mockResolvedValue({
    items: [],
    count: 0,
    page: 1,
    page_size: 20,
    total_pages: 0,
  })
  apiMocks.getVerificationDetail.mockResolvedValue(makeDetail())
  apiMocks.approveBankAccount.mockResolvedValue({
    message: 'Bank account approved for withdrawal',
    bank_account_id: BANK_ID,
    status: 'approved',
  })
  apiMocks.rejectBankAccount.mockResolvedValue({
    message: 'Bank account rejected for withdrawal',
    bank_account_id: BANK_ID,
    status: 'rejected',
  })
})

describe('UserVerificationsPage KTP evidence', () => {
  it('shows submission times and marks only the timestamp-latest KTP as latest', async () => {
    const oldKtp1 = '2026-01-10T08:00:00Z'
    const latestKtp = '2026-03-15T12:30:00Z'
    const oldKtp2 = '2026-02-20T09:15:00Z'

    apiMocks.getVerificationDetail.mockResolvedValue(makeDetail({
      documents: [
        makeDocument({ id: 'ktp-old-1', submitted_at: oldKtp1, view_url: 'https://example.test/ktp-old-1' }),
        makeDocument({ id: 'ktp-latest', submitted_at: latestKtp, view_url: 'https://example.test/ktp-latest' }),
        makeDocument({ id: 'ktp-old-2', submitted_at: oldKtp2, view_url: '' }),
      ],
    }))

    renderPage(`/users/verifications?user_id=${KYC_ID}`)

    expect(await screen.findByText('Latest KTP submission')).toBeInTheDocument()
    expect(screen.getAllByText('Earlier KTP submission')).toHaveLength(2)

    const latestTimestamp = screen.getByText(`Submitted ${formatDateTime(latestKtp)}`)
    const latestCard = latestTimestamp.closest('.rounded-lg') as HTMLElement | null
    expect(latestCard).not.toBeNull()
    expect(within(latestCard as HTMLElement).getByText('Latest KTP submission')).toBeInTheDocument()
    expect(within(latestCard as HTMLElement).getByRole('link', { name: /View/ })).toHaveAttribute(
      'href',
      'https://example.test/ktp-latest'
    )

    const oldTimestamp = screen.getByText(`Submitted ${formatDateTime(oldKtp2)}`)
    const oldCard = oldTimestamp.closest('.rounded-lg') as HTMLElement | null
    expect(oldCard).not.toBeNull()
    expect(within(oldCard as HTMLElement).getByText('Earlier KTP submission')).toBeInTheDocument()
    expect(within(oldCard as HTMLElement).getByText('Evidence link unavailable')).toBeInTheDocument()
    expect(within(oldCard as HTMLElement).queryByRole('link')).not.toBeInTheDocument()
  })
})

describe('UserVerificationsPage bank account review', () => {
  it('shows the KYC legal name and bank holder name side by side with the masked account number', async () => {
    apiMocks.getVerificationDetail.mockResolvedValue(makeDetail({
      full_name: 'Siti Aminah',
      bank_accounts: [
        makeBankAccount({
          bank_name: 'Bank Mandiri',
          bank_code: 'MANDIRI',
          account_number: '****4321',
          account_holder_name: 'Siti A.',
        }),
      ],
    }))

    renderPage(`/users/verifications?user_id=${KYC_ID}`)

    expect(await screen.findByText('Bank Mandiri (MANDIRI)')).toBeInTheDocument()
    expect(screen.getByText('****4321')).toBeInTheDocument()

    const kycNameLabels = screen.getAllByText('KYC Legal Name (KTP)')
    expect(kycNameLabels.some((label) => label.parentElement?.textContent?.includes('Siti Aminah'))).toBe(true)

    const holderLabel = screen.getByText('Bank Account Holder Name')
    expect(holderLabel.parentElement).toHaveTextContent('Siti A.')
    expect(holderLabel.parentElement).not.toHaveTextContent('Siti Aminah')
  })

  it('renders deleted bank status without offering bank review actions', async () => {
    apiMocks.getVerificationDetail.mockResolvedValue(makeDetail({
      bank_accounts: [makeBankAccount({ status: 'deleted' })],
    }))

    renderPage(`/users/verifications?user_id=${KYC_ID}`)

    expect(await screen.findByText('Deleted')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Approve' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Reject' })).not.toBeInTheDocument()
  })

  it('closes the modal and refreshes list and queue after approving a bank account', async () => {
    const user = userEvent.setup()
    renderPage(`/users/verifications?user_id=${KYC_ID}`)

    await screen.findByText('Budi S.')
    const verificationCallsBefore = apiMocks.listPendingVerifications.mock.calls.length
    const bankCallsBefore = apiMocks.listPendingBankAccounts.mock.calls.length

    await user.click(screen.getByRole('button', { name: 'Approve' }))

    expect(apiMocks.approveBankAccount).toHaveBeenCalledWith(KYC_ID, BANK_ID)
    await waitFor(() => expect(screen.queryByText('Verification Review')).not.toBeInTheDocument())
    await waitFor(() =>
      expect(apiMocks.listPendingVerifications.mock.calls.length).toBeGreaterThan(verificationCallsBefore)
    )
    await waitFor(() =>
      expect(apiMocks.listPendingBankAccounts.mock.calls.length).toBeGreaterThan(bankCallsBefore)
    )
  })

  it('closes the modal and refreshes list and queue after rejecting a bank account', async () => {
    const user = userEvent.setup()
    renderPage(`/users/verifications?user_id=${KYC_ID}`)

    await screen.findByText('Budi S.')
    const verificationCallsBefore = apiMocks.listPendingVerifications.mock.calls.length
    const bankCallsBefore = apiMocks.listPendingBankAccounts.mock.calls.length

    await user.click(screen.getByRole('button', { name: 'Reject' }))

    expect(apiMocks.rejectBankAccount).toHaveBeenCalledWith(KYC_ID, BANK_ID, undefined)
    await waitFor(() => expect(screen.queryByText('Verification Review')).not.toBeInTheDocument())
    await waitFor(() =>
      expect(apiMocks.listPendingVerifications.mock.calls.length).toBeGreaterThan(verificationCallsBefore)
    )
    await waitFor(() =>
      expect(apiMocks.listPendingBankAccounts.mock.calls.length).toBeGreaterThan(bankCallsBefore)
    )
  })

  it('shows mutation errors and does not refresh or close as if successful', async () => {
    const user = userEvent.setup()
    apiMocks.approveBankAccount.mockRejectedValueOnce(new Error('Bank account is no longer pending review'))
    renderPage(`/users/verifications?user_id=${KYC_ID}`)

    await screen.findByText('Budi S.')
    const verificationCallsBefore = apiMocks.listPendingVerifications.mock.calls.length
    const bankCallsBefore = apiMocks.listPendingBankAccounts.mock.calls.length

    await user.click(screen.getByRole('button', { name: 'Approve' }))

    expect(await screen.findByText('Bank account is no longer pending review')).toBeInTheDocument()
    expect(screen.getByText('Verification Review')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Approve' })).toBeEnabled()
    expect(apiMocks.listPendingVerifications.mock.calls.length).toBe(verificationCallsBefore)
    expect(apiMocks.listPendingBankAccounts.mock.calls.length).toBe(bankCallsBefore)
  })
})

describe('UserVerificationsPage pending bank account pagination', () => {
  it('advances to page 2 through AdminPagination and shows the backend total pages', async () => {
    const user = userEvent.setup()
    apiMocks.listPendingBankAccounts.mockImplementation(async (page: number) => ({
      items: [makePendingBank(page === 1 ? 'bank-page-1' : 'bank-page-2', {
        account_holder_name: page === 1 ? 'Holder Page One' : 'Holder Page Two',
      })],
      count: 21,
      page,
      page_size: 20,
      total_pages: 2,
    }))

    renderPage()

    expect(await screen.findByText('Holder Page One')).toBeInTheDocument()
    expect(screen.getByText('Page 1 of 2')).toBeInTheDocument()
    expect(apiMocks.listPendingBankAccounts).toHaveBeenCalledWith(1, 20)

    await user.click(screen.getByRole('button', { name: 'Next' }))

    await waitFor(() => expect(apiMocks.listPendingBankAccounts).toHaveBeenLastCalledWith(2, 20))
    expect(await screen.findByText('Holder Page Two')).toBeInTheDocument()
    expect(screen.getByText('Page 2 of 2')).toBeInTheDocument()
  })
})
