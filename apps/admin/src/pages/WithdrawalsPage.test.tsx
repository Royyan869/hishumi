import { MemoryRouter } from 'react-router-dom'
import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { WithdrawalsPage } from './WithdrawalsPage'

const useWithdrawalsMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useWithdrawals', () => ({
  useWithdrawals: useWithdrawalsMock,
  useWithdrawalDetail: () => ({ withdrawal: null, loading: false, error: null, refetch: vi.fn() }),
  useWithdrawalActions: () => ({}),
}))

function makeWithdrawal(overrides = {}) {
  return {
    id: 'wd-1',
    seller_id: 'seller-1',
    amount: 500000,
    fee_amount: 5000,
    total_debit_amount: 500000,
    status: 'REQUESTED',
    bank_name_snapshot: 'BCA',
    account_number_snapshot: '1234567890',
    account_holder_snapshot: 'Seller One',
    created_at: '2026-01-01T00:00:00Z',
    seller_username: 'seller1',
    seller_farm_name: 'Green Farm',
    seller_avatar: null,
    ...overrides,
  }
}

function mockWithdrawals(rows: unknown[]) {
  useWithdrawalsMock.mockReturnValue({
    withdrawals: rows,
    loading: false,
    error: null,
    total: rows.length,
    page: 1,
    setPage: vi.fn(),
    totalPages: 1,
    refetch: vi.fn(),
  })
}

describe('WithdrawalsPage avatars', () => {
  beforeEach(() => {
    useWithdrawalsMock.mockReset()
  })

  it('renders seller_avatar from its own field at 24px on bg-border', () => {
    mockWithdrawals([
      makeWithdrawal({ seller_avatar: 'https://cdn.hishumi.com/avatars/seller1.jpg' }),
    ])

    render(
      <MemoryRouter>
        <WithdrawalsPage />
      </MemoryRouter>
    )

    const img = screen.getByRole('img', { name: 'seller1' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/seller1.jpg')
    expect(img).toHaveClass('h-6', 'w-6')
  })

  it('renders the person icon when seller_avatar is null (redacted)', () => {
    mockWithdrawals([makeWithdrawal()])

    render(
      <MemoryRouter>
        <WithdrawalsPage />
      </MemoryRouter>
    )

    expect(screen.getByRole('img', { name: 'seller1' }).tagName).not.toBe('IMG')
  })

  it('falls back to the person icon when the avatar image fails to load', () => {
    mockWithdrawals([
      makeWithdrawal({ seller_avatar: 'https://cdn.hishumi.com/avatars/gone.jpg' }),
    ])

    render(
      <MemoryRouter>
        <WithdrawalsPage />
      </MemoryRouter>
    )

    fireEvent.error(screen.getByRole('img', { name: 'seller1' }))
    const fallback = screen.getByRole('img', { name: 'seller1' })
    expect(fallback.tagName).not.toBe('IMG')
    expect(fallback).toHaveClass('bg-border')
  })
})
