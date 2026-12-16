import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { render, screen, fireEvent } from '@testing-library/react'
import { describe, expect, it, vi, beforeEach } from 'vitest'
import { AdminDetailPage } from './AdminDetailPage'

const useUserDetailMock = vi.hoisted(() => vi.fn())
const useUserActionsMock = vi.hoisted(() => vi.fn())
const useCapabilitiesMock = vi.hoisted(() => vi.fn())
const useUserCapabilitiesMock = vi.hoisted(() => vi.fn())
const useCapabilityActionsMock = vi.hoisted(() => vi.fn())
const useAuthMock = vi.hoisted(() => vi.fn())

vi.mock('@/hooks/useUsers', () => ({
  useUserDetail: useUserDetailMock,
  useUserActions: useUserActionsMock,
}))

vi.mock('@/hooks/useCapabilities', () => ({
  useCapabilities: useCapabilitiesMock,
  useUserCapabilities: useUserCapabilitiesMock,
  useCapabilityActions: useCapabilityActionsMock,
}))

vi.mock('@/hooks/useAuth', () => ({
  useAuth: useAuthMock,
}))

function makeUser(overrides = {}) {
  return {
    id: 'admin-1',
    username: 'ops-admin',
    email: 'ops-admin@hishumi.test',
    account_status: 'active',
    is_seller: false,
    is_buyer: false,
    is_admin: true,
    role: 'admin',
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

function mockPage(user: unknown) {
  useAuthMock.mockReturnValue({ user: { id: 'other-admin' }, capabilities: [] })
  useUserDetailMock.mockReturnValue({ user, loading: false, error: null, refetch: vi.fn() })
  useUserActionsMock.mockReturnValue({ setRole: vi.fn(), loading: false, error: null, clearError: vi.fn() })
  useCapabilitiesMock.mockReturnValue({ capabilities: [], loading: false })
  useUserCapabilitiesMock.mockReturnValue({
    userCapabilities: [],
    loading: false,
    refetch: vi.fn(),
    total: 0,
    role: 'admin',
    fullAccess: true,
    missingCapabilities: [],
  })
  useCapabilityActionsMock.mockReturnValue({
    assign: vi.fn(),
    revoke: vi.fn(),
    loading: false,
    error: null,
    clearError: vi.fn(),
  })
}

function renderDetailPage() {
  return render(
    <MemoryRouter initialEntries={['/users/admins/admin-1']}>
      <Routes>
        <Route path="/users/admins/:id" element={<AdminDetailPage />} />
      </Routes>
    </MemoryRouter>
  )
}

describe('AdminDetailPage avatars', () => {
  beforeEach(() => {
    useUserDetailMock.mockReset()
    useUserActionsMock.mockReset()
    useCapabilitiesMock.mockReset()
    useUserCapabilitiesMock.mockReset()
    useCapabilityActionsMock.mockReset()
    useAuthMock.mockReset()
  })

  it('renders avatar_url from its own field at 96px', () => {
    mockPage(makeUser({ avatar_url: 'https://cdn.hishumi.com/avatars/admin.jpg' }))
    renderDetailPage()

    const img = screen.getByRole('img', { name: 'ops-admin' })
    expect(img.tagName).toBe('IMG')
    expect(img).toHaveAttribute('src', 'https://cdn.hishumi.com/avatars/admin.jpg')
    expect(img).toHaveClass('h-24', 'w-24')
  })

  it('renders the person icon when avatar_url is null (redacted)', () => {
    mockPage(makeUser())
    renderDetailPage()

    expect(screen.getByRole('img', { name: 'ops-admin' }).tagName).not.toBe('IMG')
  })

  it('falls back to the person icon when the avatar image fails to load', () => {
    mockPage(makeUser({ avatar_url: 'https://cdn.hishumi.com/avatars/gone.jpg' }))
    renderDetailPage()

    fireEvent.error(screen.getByRole('img', { name: 'ops-admin' }))
    expect(screen.getByRole('img', { name: 'ops-admin' }).tagName).not.toBe('IMG')
  })
})
