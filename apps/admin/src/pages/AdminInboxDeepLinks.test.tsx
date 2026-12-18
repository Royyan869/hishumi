import { MemoryRouter, useSearchParams } from 'react-router-dom'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('@/lib/firebase', () => ({ auth: {} }))
vi.mock('firebase/auth', () => ({ signOut: vi.fn().mockResolvedValue(undefined) }))

const useUserVerificationsMock = vi.hoisted(() => vi.fn())
const useVerificationDetailMock = vi.hoisted(() => vi.fn())
const useVerificationActionsMock = vi.hoisted(() => vi.fn())
const useAppealsListMock = vi.hoisted(() => vi.fn())
const useAppealMock = vi.hoisted(() => vi.fn())
const useAppealReviewMock = vi.hoisted(() => vi.fn())
const useWithdrawalsListMock = vi.hoisted(() => vi.fn())
const useWithdrawalDetailMock = vi.hoisted(() => vi.fn())
const useWithdrawalActionsMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useUserVerifications', () => ({
  useUserVerifications: useUserVerificationsMock,
  useVerificationDetail: useVerificationDetailMock,
  useVerificationActions: useVerificationActionsMock,
  usePendingBankAccounts: () => ({
    items: [], loading: false, error: null, total: 0, totalPages: 0, refetch: vi.fn(),
  }),
}))

vi.mock('@/hooks/useAppeals', () => ({
  useAppeals: useAppealsListMock,
  useAppeal: useAppealMock,
  useAppealReview: useAppealReviewMock,
}))

vi.mock('@/hooks/useWithdrawals', () => ({
  useWithdrawals: useWithdrawalsListMock,
  useWithdrawalDetail: useWithdrawalDetailMock,
  useWithdrawalActions: useWithdrawalActionsMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

import { UserVerificationsPage } from './UserVerificationsPage'
import { AppealsPage } from './AppealsPage'
import { WithdrawalsPage } from './WithdrawalsPage'

const KYC_ID = 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee'
const APPEAL_ID = 'bbbbbbbb-cccc-dddd-eeee-ffffffffffff'
const DECISION_ID = 'cccccccc-dddd-eeee-ffff-000000000000'
const WITHDRAWAL_ID = 'dddddddd-eeee-ffff-0000-111111111111'
const UNKNOWN_ID = 'eeeeeeee-ffff-0000-1111-222222222222'

function SearchProbe() {
  const [params] = useSearchParams()
  return <div data-testid="search-probe">{params.toString()}</div>
}

function renderWithEntry(ui: React.ReactNode, entry: string) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      {ui}
      <SearchProbe />
    </MemoryRouter>
  )
}

function authCaps(capabilities: string[]) {
  useAuthMock.mockReturnValue({ user: { id: 'admin-1' }, capabilities })
}

beforeEach(() => {
  vi.clearAllMocks()
  authCaps(['seller.verification.review', 'moderation.appeal.read', 'finance.withdraw.read'])
  useUserVerificationsMock.mockReturnValue({
    items: [], loading: false, error: null, page: 1, setPage: vi.fn(),
    total: 0, totalPages: 0, refetch: vi.fn(),
  })
  useVerificationActionsMock.mockReturnValue({
    approve: vi.fn(), reject: vi.fn(), requestResubmission: vi.fn(),
    suspend: vi.fn(), revoke: vi.fn(), investigate: vi.fn(), restore: vi.fn(),
    approveBank: vi.fn(), rejectBank: vi.fn(),
    loading: false, error: null, clearError: vi.fn(),
  })
  useAppealsListMock.mockReturnValue({
    appeals: [], loading: false, error: null, page: 1, setPage: vi.fn(),
    limit: 20, count: 0, refetch: vi.fn(),
  })
  useAppealReviewMock.mockReturnValue({ reviewAppeal: vi.fn(), loading: false, error: null })
  useWithdrawalsListMock.mockReturnValue({
    withdrawals: [], loading: false, error: null, total: 0, refetch: vi.fn(),
    page: 1, setPage: vi.fn(), totalPages: 0,
  })
  useWithdrawalActionsMock.mockReturnValue({
    approve: vi.fn(), reject: vi.fn(), markProcessed: vi.fn(), approveIris: vi.fn(),
    recover: vi.fn(), loading: false, error: null,
  })
})

function mockVerificationDetail(userId: string | null) {
  useVerificationDetailMock.mockImplementation((id: string | null) => {
    if (!id) return { detail: null, loading: false, error: null }
    if (id === KYC_ID) {
      return {
        detail: {
          status: 'pending_review', user_id: KYC_ID, username: 'kyc-user',
          store_name: null, submitted_at: '2026-12-01T00:00:00Z', reason: null,
          documents: [], bank_accounts: [],
        },
        loading: false, error: null,
      }
    }
    return { detail: null, loading: false, error: new Error(`verification not found: ${id}`) }
  })
  void userId
}

describe('KYC deep link (?user_id=)', () => {
  it('opens the verification detail directly from the URL without a row click', async () => {
    mockVerificationDetail(KYC_ID)
    renderWithEntry(<UserVerificationsPage />, `/users/verifications?user_id=${KYC_ID}`)

    expect(await screen.findByText('Verification Review')).toBeInTheDocument()
    // Filter option + modal badge share the label.
    expect(screen.getAllByText('Pending Review').length).toBeGreaterThanOrEqual(2)
    // Detail came from the detail endpoint, not from a list lookup.
    expect(useVerificationDetailMock).toHaveBeenCalledWith(KYC_ID)
  })

  it('reopens the same item on refresh (same URL)', async () => {
    mockVerificationDetail(KYC_ID)
    const first = renderWithEntry(<UserVerificationsPage />, `/users/verifications?user_id=${KYC_ID}`)
    expect(await first.findByText('Verification Review')).toBeInTheDocument()
    first.unmount()

    renderWithEntry(<UserVerificationsPage />, `/users/verifications?user_id=${KYC_ID}`)
    expect(await screen.findByText('Verification Review')).toBeInTheDocument()
  })

  it('close removes only user_id and preserves unrelated query params', async () => {
    const user = userEvent.setup()
    mockVerificationDetail(KYC_ID)
    renderWithEntry(<UserVerificationsPage />, `/users/verifications?user_id=${KYC_ID}&status=approved`)

    expect(await screen.findByText('Verification Review')).toBeInTheDocument()
    await user.click(screen.getByLabelText('Close dialog'))

    await waitFor(() => {
      expect(screen.queryByText('Verification Review')).not.toBeInTheDocument()
    })
    expect(screen.getByTestId('search-probe').textContent).toBe('status=approved')
  })

  it('ignores a malformed user_id and renders the list normally', () => {
    mockVerificationDetail(null)
    renderWithEntry(<UserVerificationsPage />, '/users/verifications?user_id=not-a-uuid')

    expect(screen.queryByText('Verification Review')).not.toBeInTheDocument()
    expect(screen.getByText('User Verifications')).toBeInTheDocument()
    expect(useVerificationDetailMock).toHaveBeenCalledWith(null)
  })

  it('shows a clear error for a well-formed but unknown ID without opening another item', async () => {
    mockVerificationDetail(UNKNOWN_ID)
    renderWithEntry(<UserVerificationsPage />, `/users/verifications?user_id=${UNKNOWN_ID}`)

    expect(await screen.findByText('Failed to load verification detail')).toBeInTheDocument()
  })
})

describe('Appeal deep link (?appeal_id=)', () => {
  const appealRow = {
    id: APPEAL_ID, decision_id: DECISION_ID, status: 'pending' as const,
    message: 'I did not violate the rules', created_at: '2026-12-01T00:00:00Z',
  }

  function mockAppealDetail(id: string | null) {
    useAppealMock.mockImplementation((appealId: string | null) => {
      if (!appealId) return { appealDetail: null, loading: false, error: null, refetch: vi.fn() }
      if (appealId === APPEAL_ID) {
        return {
          appealDetail: { ...appealRow, original_case: null },
          loading: false, error: null, refetch: vi.fn(),
        }
      }
      return { appealDetail: null, loading: false, error: new Error(`appeal not found: ${appealId}`), refetch: vi.fn() }
    })
    void id
  }

  it('opens the appeal detail directly from the URL by appeal ID', async () => {
    mockAppealDetail(APPEAL_ID)
    renderWithEntry(<AppealsPage />, `/moderation/appeals?appeal_id=${APPEAL_ID}`)

    expect(await screen.findByText('Appeal Details')).toBeInTheDocument()
    // Fetched by appeal ID — the list is empty, so no list-wide lookup supplied it.
    expect(useAppealMock).toHaveBeenCalledWith(APPEAL_ID)
    expect(screen.getByText(APPEAL_ID)).toBeInTheDocument()
  })

  it('close removes only appeal_id and preserves unrelated query params', async () => {
    const user = userEvent.setup()
    mockAppealDetail(APPEAL_ID)
    renderWithEntry(<AppealsPage />, `/moderation/appeals?appeal_id=${APPEAL_ID}&status=pending`)

    expect(await screen.findByText('Appeal Details')).toBeInTheDocument()
    await user.click(screen.getByLabelText('Close dialog'))

    await waitFor(() => {
      expect(screen.queryByText('Appeal Details')).not.toBeInTheDocument()
    })
    expect(screen.getByTestId('search-probe').textContent).toBe('status=pending')
  })

  it('ignores a malformed appeal_id and renders the queue normally', () => {
    mockAppealDetail(null)
    renderWithEntry(<AppealsPage />, '/moderation/appeals?appeal_id=bogus')

    expect(screen.queryByText('Appeal Details')).not.toBeInTheDocument()
    expect(screen.getByText('Appeals Queue')).toBeInTheDocument()
  })

  it('shows a clear error for a well-formed but unknown ID without opening another item', async () => {
    mockAppealDetail(UNKNOWN_ID)
    renderWithEntry(<AppealsPage />, `/moderation/appeals?appeal_id=${UNKNOWN_ID}`)

    expect(await screen.findByText('Failed to load appeal')).toBeInTheDocument()
  })

  it('keeps read-only viewing without review capability and hides decision controls', async () => {
    authCaps(['moderation.appeal.read'])
    mockAppealDetail(APPEAL_ID)
    renderWithEntry(<AppealsPage />, `/moderation/appeals?appeal_id=${APPEAL_ID}`)

    expect(await screen.findByText('Appeal Details')).toBeInTheDocument()
    expect(
      screen.getByText(/do not have permission to submit a decision/)
    ).toBeInTheDocument()
    expect(screen.queryByText('Approve Appeal')).not.toBeInTheDocument()
    expect(screen.queryByText('Reject Appeal')).not.toBeInTheDocument()
  })
})

describe('Withdrawal deep link (?withdrawal_id=)', () => {
  const withdrawalDetail = {
    id: WITHDRAWAL_ID, seller_id: 'seller-1', amount: 100000, fee_amount: 4000,
    total_debit_amount: 104000, status: 'REQUESTED' as const,
    bank_name_snapshot: 'BCA', account_number_snapshot: '123', account_holder_snapshot: 'Seller',
    created_at: '2026-12-01T00:00:00Z', updated_at: '2026-12-01T00:00:00Z',
  }

  function mockWithdrawalDetail(id: string | null) {
    useWithdrawalDetailMock.mockImplementation((wid: string | null) => {
      if (!wid) return { withdrawal: null, loading: false, error: null, refetch: vi.fn() }
      if (wid === WITHDRAWAL_ID) {
        return { withdrawal: withdrawalDetail, loading: false, error: null, refetch: vi.fn() }
      }
      return { withdrawal: null, loading: false, error: new Error(`withdrawal not found: ${wid}`), refetch: vi.fn() }
    })
    void id
  }

  it('opens the withdrawal detail directly from the URL by withdrawal ID', async () => {
    mockWithdrawalDetail(WITHDRAWAL_ID)
    renderWithEntry(<WithdrawalsPage />, `/finance/withdrawals?withdrawal_id=${WITHDRAWAL_ID}`)

    expect(await screen.findByText('Withdrawal Details')).toBeInTheDocument()
    expect(useWithdrawalDetailMock).toHaveBeenCalledWith(WITHDRAWAL_ID)
    // Read-only detail visible without the review capability.
    expect(screen.getByText('BCA')).toBeInTheDocument()
  })

  it('close removes only withdrawal_id and preserves unrelated query params', async () => {
    const user = userEvent.setup()
    mockWithdrawalDetail(WITHDRAWAL_ID)
    renderWithEntry(<WithdrawalsPage />, `/finance/withdrawals?withdrawal_id=${WITHDRAWAL_ID}&status=REQUESTED`)

    expect(await screen.findByText('Withdrawal Details')).toBeInTheDocument()
    await user.click(screen.getByLabelText('Close dialog'))

    await waitFor(() => {
      expect(screen.queryByText('Withdrawal Details')).not.toBeInTheDocument()
    })
    expect(screen.getByTestId('search-probe').textContent).toBe('status=REQUESTED')
  })

  it('ignores a malformed withdrawal_id and renders the list normally', () => {
    mockWithdrawalDetail(null)
    renderWithEntry(<WithdrawalsPage />, '/finance/withdrawals?withdrawal_id=nope')

    expect(screen.queryByText('Withdrawal Details')).not.toBeInTheDocument()
    expect(screen.getByText('Withdrawal Requests')).toBeInTheDocument()
  })

  it('shows a clear error for a well-formed but unknown ID without opening another item', async () => {
    mockWithdrawalDetail(UNKNOWN_ID)
    renderWithEntry(<WithdrawalsPage />, `/finance/withdrawals?withdrawal_id=${UNKNOWN_ID}`)

    expect(await screen.findByText('Failed to load withdrawal')).toBeInTheDocument()
  })

  it('keeps mutating actions gated behind finance.withdraw.review', async () => {
    authCaps(['finance.withdraw.read'])
    mockWithdrawalDetail(WITHDRAWAL_ID)
    renderWithEntry(<WithdrawalsPage />, `/finance/withdrawals?withdrawal_id=${WITHDRAWAL_ID}`)

    expect(await screen.findByText('Withdrawal Details')).toBeInTheDocument()
    // Action buttons render disabled with a capability hint, never enabled.
    const approveButtons = screen.queryAllByText(/Approve|Mark.*Paid|Release/)
    for (const b of approveButtons) {
      const button = b.closest('button')
      if (button) expect(button).toBeDisabled()
    }
  })
})

describe('deep link does not disturb list behavior', () => {
  it('row click still opens the withdrawal modal when no query param is present', async () => {
    const user = userEvent.setup()
    const row = { ...{
      id: WITHDRAWAL_ID, seller_id: 'seller-1', amount: 100000, fee_amount: 4000,
      total_debit_amount: 104000, status: 'REQUESTED' as const,
      bank_name_snapshot: 'BCA', account_number_snapshot: '123', account_holder_snapshot: 'Seller',
      created_at: '2026-12-01T00:00:00Z',
    } }
    useWithdrawalsListMock.mockReturnValue({
      withdrawals: [row], loading: false, error: null, total: 1, refetch: vi.fn(),
      page: 1, setPage: vi.fn(), totalPages: 0,
    })
    useWithdrawalDetailMock.mockImplementation(() => ({
      withdrawal: { ...row, updated_at: '2026-12-01T00:00:00Z' },
      loading: false, error: null, refetch: vi.fn(),
    }))
    renderWithEntry(<WithdrawalsPage />, '/finance/withdrawals')

    expect(screen.queryByText('Withdrawal Details')).not.toBeInTheDocument()
    await user.click(screen.getByText('Review'))
    expect(await screen.findByText('Withdrawal Details')).toBeInTheDocument()
    expect(screen.getByTestId('search-probe').textContent).toBe('')
  })
})
