import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { OrderDetailModal } from './OrderDetailModal'

const useOrderDetailMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useOrders', () => ({
  useOrderDetail: useOrderDetailMock,
}))

function makeDetail(overrides = {}) {
  return {
    id: 'order-1',
    order_number: 'HS-0001',
    buyer_id: 'buyer-1',
    seller_id: 'seller-1',
    buyer_username: 'buyer1',
    buyer_avatar: null,
    seller_username: 'seller1',
    seller_farm_name: 'Green Farm',
    seller_avatar: null,
    status: 'paid',
    subtotal: 100000,
    shipping_total: 10000,
    commission_amount: 5000,
    service_fee_amount: 2000,
    total_payable_amount: 117000,
    buyer_funded_base_amount: 117000,
    refunded_amount: 0,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

function mockDetail(detail: unknown) {
  useOrderDetailMock.mockReturnValue({
    order: detail,
    loading: false,
    error: null,
    refetch: vi.fn(),
  })
}

describe('OrderDetailModal avatars', () => {
  beforeEach(() => {
    useOrderDetailMock.mockReset()
  })

  it('renders buyer and seller avatars at 40px', () => {
    mockDetail(
      makeDetail({
        buyer_avatar: 'https://cdn.hishumi.com/avatars/buyer1.jpg',
        seller_avatar: 'https://cdn.hishumi.com/avatars/seller1.jpg',
      })
    )

    render(<OrderDetailModal isOpen onClose={() => {}} orderData={{ id: 'order-1' } as never} />)

    const buyerImg = screen.getByRole('img', { name: '@buyer1' })
    expect(buyerImg.tagName).toBe('IMG')
    expect(buyerImg).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/buyer1.jpg')
    expect(buyerImg).toHaveClass('h-10', 'w-10')

    const sellerImg = screen.getByRole('img', { name: '@seller1' })
    expect(sellerImg).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/seller1.jpg')
  })

  it('renders the person icon when avatars are null (redacted)', () => {
    mockDetail(makeDetail())

    render(<OrderDetailModal isOpen onClose={() => {}} orderData={{ id: 'order-1' } as never} />)

    expect(screen.getByRole('img', { name: '@buyer1' }).tagName).not.toBe('IMG')
    expect(screen.getByRole('img', { name: '@seller1' }).tagName).not.toBe('IMG')
  })

  it('falls back to the person icon when an avatar image fails to load', () => {
    mockDetail(makeDetail({ buyer_avatar: 'https://cdn.hishumi.com/avatars/gone.jpg' }))

    render(<OrderDetailModal isOpen onClose={() => {}} orderData={{ id: 'order-1' } as never} />)

    fireEvent.error(screen.getByRole('img', { name: '@buyer1' }))
    expect(screen.getByRole('img', { name: '@buyer1' }).tagName).not.toBe('IMG')
  })
})
