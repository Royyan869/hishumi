import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { useNavigate } from 'react-router-dom'
import { LogOut, User, ChevronDown, Sun, Moon, Monitor, Menu, Bell } from 'lucide-react'
import { useAuthStore } from '@/store/authStore'
import { useTheme, type ThemeMode } from '@/lib/theme'
import { logoutAdmin, adminInboxDeepLink } from '@/lib/api'
import { formatDate } from '@/lib/utils'
import { Avatar } from '@/components/ui/Avatar'
import { WorkStatusView } from '@/components/common/AdminInboxWorkStatus'
import { useAdminInboxBadge } from '@/hooks/useAdminInboxBadge'
import {
  computePopoverPlacement,
  isSamePlacement,
  type PopoverPlacement,
} from './popoverPlacement'

interface TopbarProps {
  /** Opens the mobile navigation drawer. */
  onMenuClick?: () => void
  /** True while the mobile navigation drawer is open. */
  isNavOpen?: boolean
  /** Ref to the mobile menu trigger, so focus can return when the drawer closes. */
  menuButtonRef?: RefObject<HTMLButtonElement | null>
}

/**
 * Admin top bar.
 *
 * The page title is owned by each page (`type-page-title`), so the shell does
 * not render a second, competing title. This bar carries only shell-level
 * chrome: the mobile navigation trigger, the Work Inbox indicator, and the
 * account menu.
 */
export function Topbar({ onMenuClick, isNavOpen = false, menuButtonRef }: TopbarProps) {
  const { user } = useAuthStore()
  const navigate = useNavigate()
  const { mode, setMode } = useTheme()
  const [isDropdownOpen, setIsDropdownOpen] = useState(false)
  const menuContainerRef = useRef<HTMLDivElement>(null)

  // Work Inbox indicator (Phase 2D.3B): read-only quick access. The badge
  // count comes from the scoped unread-count endpoint only; the popover
  // list shows at most 6 newest unread rows. Opening the popover or
  // clicking an item never marks anything as read.
  const {
    unreadCount,
    notifications: inboxNotifications,
    loading: inboxLoading,
    error: inboxError,
    refetchRecent,
    refetch: refetchBadge,
  } = useAdminInboxBadge()
  const [isInboxOpen, setIsInboxOpen] = useState(false)
  const inboxButtonRef = useRef<HTMLButtonElement>(null)
  // Viewport-aware popover geometry (Phase 2D.3C): the panel is fixed and
  // clamped into the visible viewport on EVERY size. Computed from the
  // bell's client rect on open and on viewport/scroll changes while open.
  const [inboxPlacement, setInboxPlacement] = useState<PopoverPlacement | null>(null)
  const displayCount = unreadCount > 99 ? '99+' : String(unreadCount)
  const inboxLabel =
    unreadCount > 0
      ? `Work inbox, ${unreadCount} unread notifications`
      : 'Work inbox, no unread notifications'

  const handleSignOut = async () => {
    try {
      logoutAdmin()
      window.location.href = '/login'
    } catch (error) {
      console.error('Sign out error:', error)
    }
  }

  // Escape closes the account disclosure. Focus stays on the trigger, which
  // is the native source of the disclosure.
  useEffect(() => {
    if (!isDropdownOpen) return
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setIsDropdownOpen(false)
        menuContainerRef.current?.querySelector<HTMLButtonElement>('button')?.focus()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [isDropdownOpen])

  // Escape closes the Work Inbox popover. Focus returns to the bell, which
  // is the native source of the popover (same pattern as the disclosure).
  useEffect(() => {
    if (!isInboxOpen) return
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setIsInboxOpen(false)
        inboxButtonRef.current?.focus()
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [isInboxOpen])

  // Recompute the fixed panel geometry from the bell's current client rect.
  // The no-change guard keeps resize/scroll listeners from causing render
  // loops. Only called from event handlers, never from an effect body.
  const updateInboxPlacement = useCallback(() => {
    const rect = inboxButtonRef.current?.getBoundingClientRect()
    if (!rect) return
    const next = computePopoverPlacement(
      { width: window.innerWidth, height: window.innerHeight },
      rect
    )
    setInboxPlacement((prev) => (isSamePlacement(prev, next) ? prev : next))
  }, [])

  const handleToggleInbox = () => {
    if (!isInboxOpen) {
      // Opening the quick-access popover is a read-only action: refresh
      // the recent list, never mark anything as read. Position is fixed
      // from the bell's current rect so the first paint is already inside
      // the viewport.
      setIsDropdownOpen(false)
      updateInboxPlacement()
      void refetchRecent()
    }
    setIsInboxOpen(!isInboxOpen)
  }

  const handleCloseInbox = () => {
    setIsInboxOpen(false)
  }

  const handleOpenInboxItem = (notificationId: string) => {
    const item = inboxNotifications.find((n) => n.id === notificationId)
    const deepLink = item ? adminInboxDeepLink(item) : null
    // Explicit fallback to the inbox itself when the type has no detail
    // route. Never invents a URL and never marks the item as read.
    setIsInboxOpen(false)
    navigate(deepLink ?? '/inbox')
  }

  const handleOpenInboxPage = () => {
    setIsInboxOpen(false)
    navigate('/inbox')
  }

  // Keep the fixed panel inside the viewport while open: recompute on
  // viewport resize and on any scroll (capture phase, since scroll does not
  // bubble). The placement guard prevents update loops. Listeners are
  // removed on close/unmount.
  useEffect(() => {
    if (!isInboxOpen) return
    const onViewportChange = () => {
      updateInboxPlacement()
    }
    window.addEventListener('resize', onViewportChange)
    window.addEventListener('scroll', onViewportChange, true)
    return () => {
      window.removeEventListener('resize', onViewportChange)
      window.removeEventListener('scroll', onViewportChange, true)
    }
  }, [isInboxOpen, updateInboxPlacement])

  return (
    <header className="sticky top-0 z-30 flex h-16 shrink-0 items-center justify-between border-b border-border bg-surface px-4 sm:px-6">
      {/* Mobile navigation trigger — the only way to reach navigation below lg. */}
      <button
        ref={menuButtonRef}
        type="button"
        onClick={onMenuClick}
        aria-label={isNavOpen ? 'Close navigation menu' : 'Open navigation menu'}
        aria-expanded={isNavOpen}
        aria-controls="admin-sidebar"
        className="inline-flex h-10 w-10 items-center justify-center rounded-lg text-muted-foreground hover:bg-surface-muted hover:text-foreground lg:hidden"
      >
        <Menu className="h-5 w-5" aria-hidden="true" />
      </button>

      {/* Right-side shell chrome: Work Inbox indicator + account menu.
          Both stay mounted on every breakpoint so the bell remains visible
          when the sidebar is an overlay drawer on tablet/mobile. */}
      <div className="ml-auto flex items-center gap-1">
      {/* Work Inbox indicator. The wrapper needs no positioning context:
          the panel is fixed and clamped into the viewport (see
          popoverPlacement). */}
      <div>
        <button
          ref={inboxButtonRef}
          type="button"
          onClick={handleToggleInbox}
          aria-expanded={isInboxOpen}
          aria-controls="admin-work-inbox-popover"
          aria-label={inboxLabel}
          className="relative inline-flex h-10 w-10 items-center justify-center rounded-lg text-muted-foreground hover:bg-surface-muted hover:text-foreground transition-colors"
        >
          <Bell className="h-5 w-5" aria-hidden="true" />
          {unreadCount > 0 && (
            <span
              aria-hidden="true"
              className="absolute -right-0.5 -top-0.5 inline-flex min-h-5 min-w-5 items-center justify-center rounded-full border border-border bg-destructive px-1 text-[11px] font-semibold leading-5 text-white"
            >
              {displayCount}
            </span>
          )}
        </button>

        {isInboxOpen && (
          <>
            {/* Backdrop */}
            <div
              className="fixed inset-0 z-40"
              onClick={handleCloseInbox}
            />

            <div
              id="admin-work-inbox-popover"
              role="dialog"
              aria-label="Work inbox"
              data-placement={inboxPlacement?.placement ?? 'below'}
              style={
                inboxPlacement
                  ? {
                      position: 'fixed',
                      top: inboxPlacement.top,
                      left: inboxPlacement.left,
                      width: inboxPlacement.width,
                      maxHeight: inboxPlacement.maxHeight,
                    }
                  : undefined
              }
              className="z-50 flex flex-col overflow-hidden overflow-x-hidden rounded-lg border border-border bg-surface shadow-lg"
            >
              <div className="shrink-0 border-b border-border px-4 py-3">
                <p className="type-label">Work Inbox</p>
                <p className="type-caption">
                  {unreadCount > 0
                    ? `${unreadCount} unread notifications`
                    : 'No unread notifications'}
                </p>
              </div>

              <div className="min-h-0 flex-1 overflow-y-auto p-2">
                {inboxLoading && inboxNotifications.length === 0 ? (
                  <p className="type-body px-2 py-6 text-center text-muted-foreground">
                    Loading work inbox…
                  </p>
                ) : inboxError && inboxNotifications.length === 0 ? (
                  <div className="space-y-2 px-2 py-4 text-center">
                    <p className="type-body text-destructive">Failed to load work inbox</p>
                    <p className="type-caption">{inboxError.message}</p>
                    <button
                      type="button"
                      onClick={() => void refetchBadge()}
                      className="rounded-lg px-3 py-1.5 type-body hover:bg-surface-muted"
                    >
                      Retry
                    </button>
                  </div>
                ) : inboxNotifications.length === 0 ? (
                  <p className="type-body px-2 py-6 text-center text-muted-foreground">
                    Inbox is clear. New verification, moderation, appeal, support, resolution, and withdrawal items will appear here.
                  </p>
                ) : (
                  <ul className="space-y-1">
                    {inboxNotifications.map((n) => (
                      <li key={n.id}>
                        <button
                          type="button"
                          onClick={() => handleOpenInboxItem(n.id)}
                          className="flex w-full flex-col gap-1 rounded-lg px-3 py-2 text-left hover:bg-surface-muted transition-colors"
                        >
                          <span className="type-label line-clamp-2 min-w-0 break-words">{n.title}</span>
                          <span className="type-secondary line-clamp-2 min-w-0 break-words">{n.body}</span>
                          <span className="flex items-center justify-between gap-2">
                            <span className="type-caption">{formatDate(n.created_at)}</span>
                            <WorkStatusView workStatus={n.work_status} />
                          </span>
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>

              <div className="shrink-0 border-t border-border p-2">
                <button
                  type="button"
                  onClick={handleOpenInboxPage}
                  className="flex w-full items-center justify-center gap-2 rounded-lg px-3 py-2 type-body hover:bg-surface-muted transition-colors"
                >
                  Open Work Inbox
                </button>
              </div>
            </div>
          </>
        )}
      </div>

      {/* User Menu */}
      <div className="relative" ref={menuContainerRef}>
        <button
          type="button"
          onClick={() => {
            setIsDropdownOpen(!isDropdownOpen)
            if (!isDropdownOpen) setIsInboxOpen(false)
          }}
          aria-expanded={isDropdownOpen}
          aria-controls="admin-account-menu"
          aria-label="Open admin account menu"
          className="flex items-center gap-3 rounded-lg px-3 py-2 hover:bg-surface-muted transition-colors"
        >
          {/* Avatar — canonical: photo or person icon. No initials,
              including for the read-only admin account itself. */}
          <Avatar
            src={user?.avatarUrl}
            userId={user?.username || user?.email}
            name={user?.username || user?.email}
            size="sm"
          />

          {/* User Info — canonical username from user_profiles */}
          <div className="hidden text-left sm:block">
            <p className="type-label">
              {user?.username ? `@${user.username}` : 'Admin'}
            </p>
            <p className="type-caption">
              {user?.email}
            </p>
          </div>

          <ChevronDown className="h-4 w-4 text-muted-foreground" />
        </button>

        {/* Dropdown Menu */}
        {isDropdownOpen && (
          <>
            {/* Backdrop */}
            <div
              className="fixed inset-0 z-40"
              onClick={() => setIsDropdownOpen(false)}
            />

            {/* Disclosure panel (not an ARIA menu — it contains a radiogroup). */}
            <div
              id="admin-account-menu"
              className="absolute right-0 top-full mt-2 w-56 rounded-lg border border-border bg-surface shadow-lg z-50"
            >
              <div className="p-3 border-b border-border">
                <p className="type-label">
                  {user?.username ? `@${user.username}` : 'Admin'}
                </p>
                <p className="type-caption">{user?.email}</p>
              </div>

              <div className="p-1">
                <div className="border-b border-border px-3 py-2">
                  <p className="mb-2 text-xs font-medium uppercase tracking-wide text-muted-foreground">Theme</p>
                  <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Theme preference">
                    {([
                      ['system', Monitor, 'System'],
                      ['light', Sun, 'Light'],
                      ['dark', Moon, 'Dark'],
                    ] as const).map(([value, Icon, label]) => (
                      <button
                        key={value}
                        type="button"
                        role="radio"
                        aria-checked={mode === value}
                        aria-label={label}
                        onClick={() => setMode(value as ThemeMode)}
                        className={`flex flex-col items-center gap-1 rounded-md px-1 py-2 text-xs ${mode === value ? 'bg-surface-muted text-foreground' : 'text-muted-foreground hover:bg-surface-muted'}`}
                      >
                        <Icon className="h-4 w-4" />
                        {label}
                      </button>
                    ))}
                  </div>
                </div>

                <button
                  type="button"
                  onClick={() => {
                    setIsDropdownOpen(false)
                    navigate('/profile')
                  }}
                  className="flex w-full items-center gap-3 rounded-lg px-3 py-2 type-body hover:bg-surface-muted"
                >
                  <User className="h-4 w-4" />
                  Profile
                </button>

                <button
                  type="button"
                  onClick={() => {
                    setIsDropdownOpen(false)
                    handleSignOut()
                  }}
                  className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm text-destructive hover:bg-destructive-bg"
                >
                  <LogOut className="h-4 w-4" />
                  Sign Out
                </button>
              </div>
            </div>
          </>
        )}
      </div>
      </div>
    </header>
  )
}
