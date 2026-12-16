import { MemoryRouter } from 'react-router-dom'
import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { OrdersPage } from './OrdersPage'

const useOrdersMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useOrders', () => ({
  useOrders: useOrdersMock,
  useOrderDetail: () => ({ order: null, loading: false, error: null, refetch: vi.fn() }),
}))

function makeOrder(overrides = {}) {
  return {
    id: 'order-1',
    order_number: 'HS-0001',
    buyer_id: 'buyer-1',
    seller_id: 'seller-1',
    source_type: 'for_sale',
    status: 'paid',
    subtotal: 100000,
    shipping_total: 10000,
    commission_amount: 5000,
    service_fee_amount: 2000,
    total_payable_amount: 117000,
    buyer_funded_base_amount: 117000,
    created_at: '2026-01-01T00:00:00Z',
    buyer_username: 'buyer1',
    buyer_avatar: null,
    seller_username: 'seller1',
    seller_farm_name: 'Green Farm',
    seller_avatar: null,
    ...overrides,
  }
}

function mockOrders(orders: unknown[]) {
  useOrdersMock.mockReturnValue({
    orders,
    loading: false,
    error: null,
    total: orders.length,
    page: 1,
    setPage: vi.fn(),
    totalPages: 1,
    refetch: vi.fn(),
  })
}

describe('OrdersPage avatars', () => {
  beforeEach(() => {
    useOrdersMock.mockReset()
  })

  it('renders buyer and seller avatars from their own fields at 24px on bg-border', () => {
    mockOrders([
      makeOrder({
        buyer_avatar: 'https://cdn.hishumi.com/avatars/buyer1.jpg',
        seller_avatar: 'https://cdn.hishumi.com/avatars/seller1.jpg',
      }),
    ])

    render(
      <MemoryRouter>
        <OrdersPage />
      </MemoryRouter>
    )

    const buyerImg = screen.getByRole('img', { name: 'buyer1' })
    expect(buyerImg.tagName).toBe('IMG')
    expect(buyerImg).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/buyer1.jpg')
    expect(buyerImg).toHaveClass('h-6', 'w-6')

    const sellerImg = screen.getByRole('img', { name: 'seller1' })
    expect(sellerImg).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/seller1.jpg')
    expect(sellerImg).toHaveClass('h-6', 'w-6')
  })

  it('renders the person icon when avatars are null (redacted), never a broken image', () => {
    mockOrders([makeOrder()])

    render(
      <MemoryRouter>
        <OrdersPage />
      </MemoryRouter>
    )

    expect(screen.getByRole('img', { name: 'buyer1' }).tagName).not.toBe('IMG')
    expect(screen.getByRole('img', { name: 'seller1' }).tagName).not.toBe('IMG')
    expect(document.querySelectorAll('img[src=""]')).toHaveLength(0)
  })

  it('falls back to the person icon when an avatar image fails to load', () => {
    mockOrders([
      makeOrder({ buyer_avatar: 'https://cdn.hishumi.com/avatars/gone.jpg' }),
    ])

    render(
      <MemoryRouter>
        <OrdersPage />
      </MemoryRouter>
    )

    fireEvent.error(screen.getByRole('img', { name: 'buyer1' }))
    const fallback = screen.getByRole('img', { name: 'buyer1' })
    expect(fallback.tagName).not.toBe('IMG')
    expect(fallback).toHaveClass('bg-border')
  })
})
