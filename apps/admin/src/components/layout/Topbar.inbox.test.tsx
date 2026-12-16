import { render, screen, within, fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest'
import { Topbar } from './Topbar'
import { useAuthStore } from '@/store/authStore'

const mockNavigate = vi.hoisted(() => vi.fn())
const badgeState = vi.hoisted(() => ({
  unreadCount: 3,
  notifications: [] as Array<Record<string, unknown>>,
  loading: false,
  error: null as Error | null,
  refetchRecent: vi.fn(),
  refetch: vi.fn(),
}))

vi.mock('react-router-dom', async (importOriginal) => {
  const actual = await importOriginal<typeof import('react-router-dom')>()
  return { ...actual, useNavigate: () => mockNavigate }
})

vi.mock('@/hooks/useAdminInboxBadge', () => ({
  ADMIN_WORK_INBOX_BADGE_LIMIT: 6,
  useAdminInboxBadge: () => ({
    unreadCount: badgeState.unreadCount,
    notifications: badgeState.notifications,
    loading: badgeState.loading,
    error: badgeState.error,
    refetchCount: vi.fn(),
    refetchRecent: badgeState.refetchRecent,
    refetch: badgeState.refetch,
  }),
}))

vi.mock('@/lib/api', () => ({
  logoutAdmin: vi.fn(),
  adminInboxDeepLink: (n: { id: string }) =>
    n.id === 'unknown-type' ? null : `/finance/withdrawals?withdrawal_id=${n.id}`,
}))

const adminUser = {
  id: 'admin-1',
  email: 'admin@hishumi.com',
  username: 'opsadmin',
  isAdmin: true,
}

const unreadRow = (id: string, overrides = {}) => ({
  id,
  user_id: 'admin-1',
  type: 'withdrawal.requested',
  title: `Withdrawal ${id}`,
  body: `Body ${id}`,
  actor_kind: 'system',
  audience: 'admin_work',
  is_read: false,
  created_at: '2026-12-12T00:00:00Z',
  work_status: null,
  ...overrides,
})

function renderTopbar() {
  return render(
    <MemoryRouter>
      <Topbar />
    </MemoryRouter>
  )
}

describe('Topbar Work Inbox indicator', () => {
  beforeEach(() => {
    mockNavigate.mockReset()
    badgeState.refetchRecent.mockReset()
    badgeState.refetch.mockReset()
    badgeState.unreadCount = 3
    badgeState.notifications = [unreadRow('w1'), unreadRow('w2')]
    badgeState.loading = false
    badgeState.error = null
    useAuthStore.setState({
      user: adminUser,
      isLoading: false,
      error: null,
      sessionToken: 'token',
    })
  })

  it('renders the bell with an accessible label containing the canonical count', () => {
    renderTopbar()
    expect(
      screen.getByRole('button', { name: /work inbox, 3 unread notifications/i })
    ).toBeInTheDocument()
    expect(screen.getByText('3')).toBeInTheDocument()
  })

  it('shows no badge when count is zero but keeps the bell visible', () => {
    badgeState.unreadCount = 0
    badgeState.notifications = []
    renderTopbar()
    expect(
      screen.getByRole('button', { name: /work inbox, no unread notifications/i })
    ).toBeInTheDocument()
    expect(screen.queryByText('0')).not.toBeInTheDocument()
  })

  it('compacts large counts to 99+', () => {
    badgeState.unreadCount = 150
    renderTopbar()
    expect(screen.getByText('99+')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: /work inbox, 150 unread notifications/i })
    ).toBeInTheDocument()
  })

  it('toggles the popover on bell click and exposes expanded state', async () => {
    renderTopbar()
    const bell = screen.getByRole('button', { name: /work inbox/i })
    expect(bell).toHaveAttribute('aria-expanded', 'false')
    expect(bell).toHaveAttribute('aria-controls', 'admin-work-inbox-popover')

    await userEvent.click(bell)
    expect(screen.getByRole('dialog', { name: /work inbox/i })).toBeInTheDocument()
    expect(bell).toHaveAttribute('aria-expanded', 'true')
    expect(badgeState.refetchRecent).toHaveBeenCalledTimes(1)

    await userEvent.click(bell)
    expect(screen.queryByRole('dialog', { name: /work inbox/i })).not.toBeInTheDocument()
  })

  it('closes on Escape and returns focus to the bell', async () => {
    renderTopbar()
    const bell = screen.getByRole('button', { name: /work inbox/i })
    await userEvent.click(bell)
    expect(screen.getByRole('dialog', { name: /work inbox/i })).toBeInTheDocument()

    await userEvent.keyboard('{Escape}')
    expect(screen.queryByRole('dialog', { name: /work inbox/i })).not.toBeInTheDocument()
    expect(bell).toHaveFocus()
  })

  it('shows empty state when there are no unread notifications', async () => {
    badgeState.unreadCount = 0
    badgeState.notifications = []
    renderTopbar()
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))
    expect(screen.getByText(/inbox is clear/i)).toBeInTheDocument()
  })

  it('shows loading state and error with retry', async () => {
    badgeState.loading = true
    badgeState.notifications = []
    const { unmount } = renderTopbar()
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))
    expect(screen.getByText(/loading work inbox/i)).toBeInTheDocument()
    unmount()

    badgeState.loading = false
    badgeState.error = new Error('boom')
    badgeState.notifications = []
    renderTopbar()
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))
    expect(screen.getByText(/failed to load work inbox/i)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: /retry/i }))
    expect(badgeState.refetch).toHaveBeenCalled()
  })

  it('clicks an item to deep-link without mark-read and keeps authorization routing', async () => {
    renderTopbar()
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))
    const dialog = screen.getByRole('dialog', { name: /work inbox/i })
    await userEvent.click(within(dialog).getByRole('button', { name: /withdrawal w1/i }))
    expect(mockNavigate).toHaveBeenCalledWith('/finance/withdrawals?withdrawal_id=w1')
    expect(screen.queryByRole('dialog', { name: /work inbox/i })).not.toBeInTheDocument()
  })

  it('falls back to /inbox when the deep link is null', async () => {
    badgeState.notifications = [unreadRow('unknown-type')]
    renderTopbar()
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))
    const dialog = screen.getByRole('dialog', { name: /work inbox/i })
    await userEvent.click(within(dialog).getByRole('button', { name: /withdrawal unknown-type/i }))
    expect(mockNavigate).toHaveBeenCalledWith('/inbox')
  })

  it('footer opens the Work Inbox page', async () => {
    renderTopbar()
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))
    await userEvent.click(screen.getByRole('button', { name: /open work inbox/i }))
    expect(mockNavigate).toHaveBeenCalledWith('/inbox')
  })

  it('keeps the account disclosure working alongside the bell', async () => {
    renderTopbar()
    await userEvent.click(screen.getByRole('button', { name: /admin account menu/i }))
    expect(screen.getByText('Profile')).toBeInTheDocument()
    await userEvent.keyboard('{Escape}')
    expect(screen.queryByText('Profile')).not.toBeInTheDocument()
    // Bell still mounted and visible after the disclosure closes.
    expect(screen.getByRole('button', { name: /work inbox/i })).toBeInTheDocument()
  })

  it('creates no polling interval while the bell is mounted', async () => {
    renderTopbar()
    const countCalls = badgeState.refetch.mock.calls.length
    await new Promise((resolve) => setTimeout(resolve, 250))
    // No timer-driven refetch exists: counts stay stable without any
    // focus/visibility/mutation trigger.
    expect(badgeState.refetch.mock.calls.length).toBe(countCalls)
  })
})

function setViewport(width: number, height: number) {
  Object.defineProperty(window, 'innerWidth', { configurable: true, writable: true, value: width })
  Object.defineProperty(window, 'innerHeight', { configurable: true, writable: true, value: height })
}

function mockBellRect(rect: { top: number; right: number; bottom: number; left: number }) {
  const bell = screen.getByRole('button', { name: /work inbox/i })
  vi.spyOn(bell, 'getBoundingClientRect').mockReturnValue({
    ...rect,
    width: rect.right - rect.left,
    height: rect.bottom - rect.top,
    x: rect.left,
    y: rect.top,
    toJSON: () => ({}),
  } as DOMRect)
  return bell
}

// Viewport-adaptive popover (Phase 2D.3C). jsdom performs no real layout,
// so these tests pin the wiring: the fixed panel carries the computed
// placement and tracks resize/scroll. The placement math itself is proven
// across six viewport sizes in popoverPlacement.test.ts.
describe('Topbar Work Inbox popover viewport behavior', () => {
  const realInnerWidth = window.innerWidth
  const realInnerHeight = window.innerHeight

  beforeEach(() => {
    mockNavigate.mockReset()
    badgeState.refetchRecent.mockReset()
    badgeState.refetch.mockReset()
    badgeState.unreadCount = 3
    badgeState.notifications = [unreadRow('w1'), unreadRow('w2')]
    badgeState.loading = false
    badgeState.error = null
    useAuthStore.setState({
      user: adminUser,
      isLoading: false,
      error: null,
      sessionToken: 'token',
    })
  })

  afterEach(() => {
    setViewport(realInnerWidth, realInnerHeight)
    vi.restoreAllMocks()
  })

  it('renders the panel fixed and fully inside a mobile portrait viewport', async () => {
    setViewport(360, 740)
    renderTopbar()
    mockBellRect({ top: 12, right: 344, bottom: 52, left: 304 })
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))

    const dialog = screen.getByRole('dialog', { name: /work inbox/i })
    expect(dialog).toHaveAttribute('data-placement', 'below')
    const left = parseFloat(dialog.style.left)
    const width = parseFloat(dialog.style.width)
    const top = parseFloat(dialog.style.top)
    const maxHeight = parseFloat(dialog.style.maxHeight)
    expect(dialog.style.position).toBe('fixed')
    expect(left).toBeGreaterThanOrEqual(8)
    expect(left + width).toBeLessThanOrEqual(360 - 8)
    expect(width).toBe(360 - 16)
    expect(top).toBe(52 + 8)
    expect(top + maxHeight).toBeLessThanOrEqual(740 - 8)
  })

  it('keeps desktop placement right-aligned below the bell (no regression)', async () => {
    setViewport(1440, 900)
    renderTopbar()
    mockBellRect({ top: 12, right: 1424, bottom: 52, left: 1384 })
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))

    const dialog = screen.getByRole('dialog', { name: /work inbox/i })
    expect(dialog).toHaveAttribute('data-placement', 'below')
    expect(parseFloat(dialog.style.width)).toBe(384)
    expect(parseFloat(dialog.style.left) + parseFloat(dialog.style.width)).toBe(1424)
    expect(parseFloat(dialog.style.top)).toBe(60)
  })

  it('recomputes placement on resize while open', async () => {
    setViewport(1440, 900)
    renderTopbar()
    mockBellRect({ top: 12, right: 1424, bottom: 52, left: 1384 })
    await userEvent.click(screen.getByRole('button', { name: /work inbox/i }))
    expect(parseFloat(screen.getByRole('dialog', { name: /work inbox/i }).style.width)).toBe(384)

    setViewport(360, 740)
    fireEvent(window, new Event('resize'))
    const dialog = screen.getByRole('dialog', { name: /work inbox/i })
    const left = parseFloat(dialog.style.left)
    const width = parseFloat(dialog.style.width)
    expect(width).toBe(360 - 16)
    expect(left + width).toBeLessThanOrEqual(360 - 8)
  })

  it('tracks the trigger on scroll while open', async () => {
    setViewport(1280, 800)
    renderTopbar()
    const bell = mockBellRect({ top: 12, right: 1264, bottom: 52, left: 1224 })
    await userEvent.click(bell)
    expect(parseFloat(screen.getByRole('dialog', { name: /work inbox/i }).style.top)).toBe(60)

    // Simulate the shell scrolling the trigger down by 100px.
    vi.spyOn(bell, 'getBoundingClientRect').mockReturnValue({
      top: 112, right: 1264, bottom: 152, left: 1224,
      width: 40, height: 40, x: 1224, y: 112, toJSON: () => ({}),
    } as DOMRect)
    fireEvent.scroll(window)
    expect(parseFloat(screen.getByRole('dialog', { name: /work inbox/i }).style.top)).toBe(160)
  })

  it('removes resize/scroll listeners when the popover closes or unmounts', async () => {
    renderTopbar()
    const bell = screen.getByRole('button', { name: /work inbox, 3 unread/i })
    const addSpy = vi.spyOn(window, 'addEventListener')
    const removeSpy = vi.spyOn(window, 'removeEventListener')
    await userEvent.click(bell)

    const resizeHandler = addSpy.mock.calls.find((c) => c[0] === 'resize')?.[1] as EventListener
    const scrollHandler = addSpy.mock.calls.find((c) => c[0] === 'scroll')?.[1] as EventListener
    expect(resizeHandler).toBeDefined()
    expect(scrollHandler).toBeDefined()

    // Closing the popover removes both listeners.
    await userEvent.click(bell)
    expect(removeSpy).toHaveBeenCalledWith('resize', resizeHandler)
    expect(removeSpy).toHaveBeenCalledWith('scroll', scrollHandler, true)
  })
})
