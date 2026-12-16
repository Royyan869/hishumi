import { type ClassValue, clsx } from "clsx"
import { twMerge } from "tailwind-merge"

/**
 * Merge Tailwind CSS classes with clsx
 */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

/**
 * Format number as Indonesian Rupiah
 */
export function formatRupiah(amount: number): string {
  return new Intl.NumberFormat('id-ID', {
    style: 'currency',
    currency: 'IDR',
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
  }).format(amount)
}

/**
 * Format a whole-Rupiah integer exactly, without floating-point arithmetic.
 *
 * HiShumi money is always a whole Rupiah integer (no cents/sen), and system
 * ledger balances can be extremely large — the BANK_SETTLEMENT / PLATFORM_BANK
 * reserve floats are Rp 9 000 000 000 000 000. Digit grouping is therefore done
 * on the exact integer value via BigInt (thousands groups joined with "."),
 * never through locale/float formatting that could round a large value.
 *
 * A value above Number.MAX_SAFE_INTEGER (9 007 199 254 740 991) cannot be held
 * exactly by a JSON number; if one ever arrives we still print it but mark it,
 * rather than silently presenting an imprecise figure as exact.
 */
export function formatIdr(amount: number): string {
  if (!Number.isFinite(amount)) return 'Rp —'
  const integer = Math.trunc(amount)
  const suffix = Number.isSafeInteger(integer) ? '' : ' (approx.)'
  return `Rp ${groupThousands(BigInt(integer))}${suffix}`
}

function groupThousands(value: bigint): string {
  const negative = value < 0n
  const digits = (negative ? -value : value).toString()
  const grouped = digits.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
  return negative ? `-${grouped}` : grouped
}

/**
 * Format a non-negative duration in seconds into a compact human label.
 *
 * Used for backend-owned lifecycle facts such as `total_paused_seconds`; the
 * UI never derives a duration by subtracting timestamps itself.
 */
export function formatDurationSeconds(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0s'

  const total = Math.floor(seconds)
  const days = Math.floor(total / 86_400)
  const hours = Math.floor((total % 86_400) / 3_600)
  const minutes = Math.floor((total % 3_600) / 60)
  const remainingSeconds = total % 60

  const parts: string[] = []
  if (days > 0) parts.push(`${days}d`)
  if (hours > 0) parts.push(`${hours}h`)
  if (minutes > 0) parts.push(`${minutes}m`)
  if (remainingSeconds > 0 && days === 0 && hours === 0) {
    parts.push(`${remainingSeconds}s`)
  }

  return parts.length > 0 ? parts.join(' ') : '0s'
}

/**
 * Format date to Indonesian format
 */
export function formatDate(date: Date | string): string {
  const dateObj = typeof date === 'string' ? new Date(date) : date
  return new Intl.DateTimeFormat('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric'
  }).format(dateObj)
}

/**
 * Format date and time to Indonesian format
 */
export function formatDateTime(date: Date | string): string {
  const dateObj = typeof date === 'string' ? new Date(date) : date
  return new Intl.DateTimeFormat('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
  }).format(dateObj)
}

/**
 * Truncate text with ellipsis
 */
export function truncate(text: string, maxLength: number): string {
  if (text.length <= maxLength) return text
  return text.substring(0, maxLength) + '...'
}

/**
 * Sleep utility for delays
 */
export function sleep(ms: number): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, ms))
}
