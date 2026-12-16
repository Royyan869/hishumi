import { useState } from 'react'
import { User } from 'lucide-react'
import { cn } from '@/lib/utils'

// Size map — the only allowed avatar sizes in the admin app.
const SIZES = {
  sm: 'h-8 w-8',
  md: 'h-10 w-10',
  lg: 'h-16 w-16',
} as const

// Exact pixel sizes — every size used by avatar consumers, preserved
// verbatim during the raw-<img> standardization (Phase 2D.3D.2B).
// All classes below already exist in the codebase, so Tailwind generates
// them without any configuration change.
const PX_SIZES = {
  24: 'h-6 w-6',
  32: 'h-8 w-8',
  40: 'h-10 w-10',
  48: 'h-12 w-12',
  64: 'h-16 w-16',
  96: 'h-24 w-24',
} as const

// Icon scales with the circle, mirroring mobile's ProfileAvatar ratio.
// Measured from the pre-standardization consumers: 32px→h-4, 40px→h-5,
// 48px→h-6, 96px→h-12, 64px→h-8 (lg).
const ICON_SIZES = {
  sm: 'h-4 w-4',
  md: 'h-5 w-5',
  lg: 'h-8 w-8',
} as const

const PX_ICON_SIZES: Record<AvatarPx, string> = {
  24: 'h-4 w-4',
  32: 'h-4 w-4',
  40: 'h-5 w-5',
  48: 'h-6 w-6',
  64: 'h-8 w-8',
  96: 'h-12 w-12',
}

export type AvatarSize = keyof typeof SIZES
export type AvatarPx = keyof typeof PX_SIZES

// Fallback background tones — preserved verbatim per consumer.
const TONES = {
  muted: 'bg-surface-muted',
  border: 'bg-border',
} as const

export type AvatarTone = keyof typeof TONES

interface AvatarProps {
  /** Canonical user photo URL (user_profiles.avatar_url). */
  src?: string | null
  /** Stable user id — used as the img fallback alt, never rendered as text. */
  userId?: string
  /** Display name for the img alt attribute only. */
  name?: string
  size?: AvatarSize
  /**
   * Exact pixel size. Overrides `size` when provided — the SIZES class is
   * not emitted at all, so no conflicting width/height classes compete.
   */
  px?: AvatarPx
  /**
   * Fallback background. Defaults to `muted`; pass `border` for consumers
   * that rendered on `bg-border` before standardization.
   */
  tone?: AvatarTone
  className?: string
}

/**
 * CANONICAL avatar for the admin web app.
 *
 * Business truth (Owner decision 2026-09-24, same doctrine as mobile):
 * - A user avatar is ALWAYS the user's photo, or the person icon when there
 *   is no photo. Initials do not exist anywhere — not even for admins.
 * - The dashboard admin account is read-only here (no avatar upload), but it
 *   still renders through this component: one truth, zero exceptions.
 *
 * Error behavior (Owner decision Phase 2D.3D.2B):
 * - empty/null URL → person icon
 * - image load failure → the same person icon (no broken-image icon)
 * - a new URL after a failure renders normally (failure is tracked per URL,
 *   never latched across URL changes)
 */
export function Avatar({ src, userId, name, size = 'sm', px, tone = 'muted', className }: AvatarProps) {
  const normalized = src?.trim() || null
  // Failure is tracked per normalized URL: a new URL after an error renders
  // the new image instead of inheriting the old failure.
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const failed = normalized !== null && failedSrc === normalized

  const sizeClass = px !== undefined ? PX_SIZES[px] : SIZES[size]
  const iconClass = px !== undefined ? PX_ICON_SIZES[px] : ICON_SIZES[size]

  if (!normalized || failed) {
    return (
      <div
        className={cn(
          'flex items-center justify-center rounded-full shrink-0',
          TONES[tone],
          sizeClass,
          className
        )}
        aria-label={name || userId || 'user avatar'}
        role="img"
      >
        <User className={cn('text-muted-foreground', iconClass)} />
      </div>
    )
  }

  return (
    <img
      src={normalized}
      alt={name || userId || 'user avatar'}
      onError={() => setFailedSrc(normalized)}
      className={cn(
        'rounded-full object-cover shrink-0',
        sizeClass,
        className
      )}
    />
  )
}
