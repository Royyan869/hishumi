import { render, screen, fireEvent } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { WithdrawalDetailModal } from './WithdrawalDetailModal'
import type { WithdrawalDetail } from '@/types'

const useAuthMock = vi.fn()
const useWithdrawalDetailMock = vi.fn()
const useWithdrawalActionsMock = vi.fn()

vi.mock('@/hooks/useAuth', () => ({
  useAuth: () => useAuthMock(),
}))

vi.mock('@/hooks/useWithdrawals', () => ({
  useWithdrawalDetail: (...args: unknown[]) => useWithdrawalDetailMock(...args),
  useWithdrawalActions: (...args: unknown[]) => useWithdrawalActionsMock(...args),
}))

function makeWithdrawal(overrides: Partial<WithdrawalDetail> = {}): WithdrawalDetail {
  return {
    id: 'wd_123',
    seller_id: 'seller_1',
    amount: 250000,
    fee_amount: 500000,
    total_debit_amount: 750000,
    status: 'REQUESTED',
    bank_name_snapshot: 'BCA',
    account_number_snapshot: '1234567890',
    account_holder_snapshot: 'Seller One',
    created_at: '2026-01-01T00:00:00.000Z',
    updated_at: '2026-01-01T00:00:00.000Z',
    external_reference_id: undefined,
    gateway_reference_id: undefined,
    submitted_at: null,
    settled_at: null,
    failure_reason: null,
    retry_count: 0,
    seller_username: 'sellerone',
    seller_farm_name: 'Farm One',
    seller_avatar: null,
    seller_email: 'seller@example.com',
    ...overrides,
  }
}

describe('WithdrawalDetailModal', () => {
  beforeEach(() => {
    useAuthMock.mockReturnValue({
      user: { id: 'admin_1' },
      capabilities: ['finance.withdraw.review'],
    })
    useWithdrawalDetailMock.mockReturnValue({
      withdrawal: null,
      loading: false,
      refetch: vi.fn(),
    })
    useWithdrawalActionsMock.mockReturnValue({
      approve: vi.fn(),
      reject: vi.fn(),
      markProcessed: vi.fn(),
      approveIris: vi.fn(),
      recover: vi.fn(),
      loading: false,
      error: null,
      clearError: vi.fn(),
    })
  })

  it('shows approve and reject actions for requested withdrawals', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({ status: 'REQUESTED' })}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.getByText('Approve')).toBeInTheDocument()
    expect(screen.getByText('Reject')).toBeInTheDocument()
    expect(screen.queryByText('Mark as Paid')).not.toBeInTheDocument()
  })

  it('shows manual completion only for processing withdrawals without a gateway ref', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({ status: 'PROCESSING' })}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.getByText('Mark as Paid')).toBeInTheDocument()
    expect(screen.queryByText(/submitted to the payment gateway/i)).not.toBeInTheDocument()
  })

  it('hides manual completion once a gateway reference exists', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({
          status: 'PROCESSING',
          external_reference_id: 'WD_abc_123',
          gateway_reference_id: 'GW_abc_123',
        })}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.queryByText('Mark as Paid')).not.toBeInTheDocument()
    expect(screen.getByText(/submitted to the payment gateway/i)).toBeInTheDocument()
    expect(screen.getByText('Payment Gateway Reference')).toBeInTheDocument()
  })

  it('shows the Iris release action for awaiting-approval withdrawals', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({
          status: 'AWAITING_APPROVAL',
          gateway_reference_no: 'REF-1',
        })}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.getByText('Release at Iris')).toBeInTheDocument()
    expect(screen.queryByText('Approve')).not.toBeInTheDocument()
  })

  it('shows requeue and refund recovery actions for retryable failures', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({ status: 'FAILED_RETRYABLE' })}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.getByText('Requeue Retry')).toBeInTheDocument()
    expect(screen.getByText('Refund & Close')).toBeInTheDocument()
    expect(screen.queryByText('Attach Reference')).not.toBeInTheDocument()
  })

  it('offers provider verification (not a blind refund) for ambiguous submissions', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({ status: 'SUBMISSION_UNCERTAIN' })}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.getByText('Verify with Iris')).toBeInTheDocument()
    expect(screen.getByText('Attach Reference')).toBeInTheDocument()
    expect(screen.queryByText('Refund & Close')).not.toBeInTheDocument()
    expect(screen.queryByText('Requeue Retry')).not.toBeInTheDocument()
  })

  it('hides all actions for terminal failures', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({ status: 'FAILED_FINAL' })}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.getByText('This withdrawal cannot be modified')).toBeInTheDocument()
    expect(screen.queryByText('Refund & Close')).not.toBeInTheDocument()
  })

  it('surfaces provider-verification failures to the operator', async () => {
    useWithdrawalActionsMock.mockReturnValue({
      approve: vi.fn(),
      reject: vi.fn(),
      markProcessed: vi.fn(),
      approveIris: vi.fn(),
      recover: vi.fn(),
      loading: false,
      error: 'Provider returned an unrecognized status; no transition applied',
      clearError: vi.fn(),
    })

    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({ status: 'SUBMISSION_UNCERTAIN' })}
        onSuccess={vi.fn()}
      />
    )

    expect(await screen.findByText(/unrecognized status/i)).toBeInTheDocument()
  })

  it('renders seller_avatar from its own field at 48px', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({
          seller_avatar: 'https://cdn.hishumi.com/avatars/seller1.jpg',
        })}
        onSuccess={vi.fn()}
      />
    )

    const img = screen.getByRole('img', { name: 'sellerone' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/seller1.jpg')
    expect(img).toHaveClass('h-12', 'w-12')
  })

  it('renders the person icon when seller_avatar is null (redacted)', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal()}
        onSuccess={vi.fn()}
      />
    )

    const fallback = screen.getByRole('img', { name: 'sellerone' })
    expect(fallback.tagName).not.toBe('IMG')
    expect(fallback).toHaveClass('bg-surface-muted')
  })

  it('falls back to the person icon when the avatar image fails to load', () => {
    render(
      <WithdrawalDetailModal
        isOpen
        onClose={vi.fn()}
        withdrawalData={makeWithdrawal({
          seller_avatar: 'https://cdn.hishumi.com/avatars/gone.jpg',
        })}
        onSuccess={vi.fn()}
      />
    )

    fireEvent.error(screen.getByRole('img', { name: 'sellerone' }))
    expect(screen.getByRole('img', { name: 'sellerone' }).tagName).not.toBe('IMG')
  })
})
