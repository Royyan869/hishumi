import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { UserDetailModal } from './UserDetailModal'

const useUserDetailMock = vi.hoisted(() => vi.fn())
const useUserActionsMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useUsers', () => ({
  useUserDetail: useUserDetailMock,
  useUserActions: useUserActionsMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

function makeUser(overrides = {}) {
  return {
    id: 'u1',
    username: 'rina',
    email: 'rina@hishumi.test',
    account_status: 'active',
    is_seller: false,
    is_buyer: true,
    is_admin: false,
    created_at: '2026-01-01T00:00:00Z',
    warning_count: 0,
    active_warning_count: 0,
    severe_warning_count: 0,
    email_verified: true,
    phone_verified: false,
    kyc_verified: false,
    avatar_url: null,
    ...overrides,
  }
}

function mockModal(detail: unknown) {
  useAuthMock.mockReturnValue({ user: { id: 'admin-1' }, capabilities: ['governance.user.read'] })
  useUserDetailMock.mockReturnValue({
    user: detail,
    loading: false,
    error: null,
    refetch: vi.fn(),
  })
  useUserActionsMock.mockReturnValue({
    suspend: vi.fn(),
    activate: vi.fn(),
    ban: vi.fn(),
    unban: vi.fn(),
    setRole: vi.fn(),
    loading: false,
  })
}

describe('UserDetailModal avatars', () => {
  beforeEach(() => {
    useUserDetailMock.mockReset()
    useUserActionsMock.mockReset()
    useAuthMock.mockReset()
  })

  it('renders avatar_url from its own field at 64px', () => {
    mockModal(makeUser({ avatar_url: 'https://cdn.hishumi.com/avatars/rina.jpg' }))

    render(
      <UserDetailModal
        isOpen
        onClose={() => {}}
        userData={makeUser() as never}
        onSuccess={vi.fn()}
      />
    )

    const img = screen.getByRole('img', { name: '@rina' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/rina.jpg')
    expect(img).toHaveClass('h-16', 'w-16')
  })

  it('renders the person icon when avatar_url is null (redacted)', () => {
    mockModal(makeUser())

    render(
      <UserDetailModal
        isOpen
        onClose={() => {}}
        userData={makeUser() as never}
        onSuccess={vi.fn()}
      />
    )

    expect(screen.getByRole('img', { name: '@rina' }).tagName).not.toBe('IMG')
  })

  it('falls back to the person icon when the avatar image fails to load', () => {
    mockModal(makeUser({ avatar_url: 'https://cdn.hishumi.com/avatars/gone.jpg' }))

    render(
      <UserDetailModal
        isOpen
        onClose={() => {}}
        userData={makeUser() as never}
        onSuccess={vi.fn()}
      />
    )

    fireEvent.error(screen.getByRole('img', { name: '@rina' }))
    expect(screen.getByRole('img', { name: '@rina' }).tagName).not.toBe('IMG')
  })
})
