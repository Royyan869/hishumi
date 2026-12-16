import { MemoryRouter } from 'react-router-dom'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { AdminsPage } from './AdminsPage'
import type { UserListItem } from '@/types'

const mockUsers: UserListItem[] = [
  {
    id: 'admin-123',
    username: 'ops-admin',
    email: 'ops-admin@hishumi.test',
    account_status: 'active',
    is_seller: false,
    is_buyer: false,
    is_admin: true,
    created_at: '2026-01-01T00:00:00Z',
  },
]

vi.mock('@/hooks/useUsers', () => ({
  useUsers: () => ({
    users: mockUsers,
    loading: false,
    error: null,
    total: mockUsers.length,
    refetch: vi.fn(),
  }),
}))

// P5-05: the "Manage" link must point at the actual registered route
// (/users/admins/:id per App.tsx) — the previous /admin/users/admins/:id
// link 404'd because no such route exists.
describe('AdminsPage', () => {
  it('links Manage to the registered /users/admins/:id route', () => {
    render(
      <MemoryRouter>
        <AdminsPage />
      </MemoryRouter>
    )

    const manageLink = screen.getByRole('link', { name: /manage/i })
    expect(manageLink).toHaveAttribute('href', '/users/admins/admin-123')
  })

  it('renders avatar_url from the canonical backend field at 32px', () => {
    mockUsers[0] = {
      ...mockUsers[0],
      avatar_url: 'https://cdn.hishumi.com/avatars/admin.jpg',
    }

    render(
      <MemoryRouter>
        <AdminsPage />
      </MemoryRouter>
    )

    const img = screen.getByRole('img', { name: 'ops-admin' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/admin.jpg')
    expect(img).toHaveClass('h-8', 'w-8')

    delete mockUsers[0].avatar_url
  })

  it('renders the person icon when avatar_url is absent (redacted)', () => {
    render(
      <MemoryRouter>
        <AdminsPage />
      </MemoryRouter>
    )

    // Fixture has no avatar_url: the person icon renders instead of Users icon.
    const fallback = screen.getByRole('img', { name: 'ops-admin' })
    expect(fallback.tagName).not.toBe('IMG')
    expect(fallback).toHaveClass('h-8', 'w-8', 'bg-surface-muted')
  })
})
