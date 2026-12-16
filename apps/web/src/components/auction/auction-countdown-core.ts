/**
 * Canonical auction countdown core (web).
 *
 * One duration rule, one display format, one zero rule, one urgency law —
 * mirroring the mobile authority
 * (`apps/mobile .../auction/presentation/widgets/auction_countdown_core.dart`):
 * - Display format is always `DD:HH:MM:SS` (four padded segments). Days are the
 *   total elapsed days, hours are the remainder inside a day.
 * - Zero, negative, and unusable durations clamp to `00:00:00:00`.
 * - Urgency is critical under one hour, warning under six hours, else normal.
 *   Exactly one hour is warning; exactly six hours is normal.
 * - At zero the running label is replaced by the context's zero label.
 *
 * Time is presentation only: this module never decides auction status and must
 * never gate bidding. It also holds no clock — every instant is an argument, so
 * results are deterministic and safe for server render and client hydration.
 */

export type AuctionCountdownUrgency = 'normal' | 'warning' | 'critical';

/** Which absolute instant the countdown is measuring toward. */
export type AuctionCountdownContext = 'scheduled' | 'active';

export interface AuctionCountdownLabels {
  /** Label while time remains (e.g. `Berakhir dalam`). */
  readonly running: string;
  /** Label once the target is reached (e.g. `Berakhir`). */
  readonly ended: string;
}

/** Owner-locked labels per context; never re-declare these at a call site. */
export const AUCTION_COUNTDOWN_LABELS: Readonly<
  Record<AuctionCountdownContext, AuctionCountdownLabels>
> = {
  scheduled: { running: 'Dimulai dalam', ended: 'Dimulai' },
  active: { running: 'Berakhir dalam', ended: 'Berakhir' },
};

export interface AuctionCountdownSnapshot {
  /** Clamped remaining milliseconds. Never negative. */
  readonly remainingMs: number;
  /** Canonical `DD:HH:MM:SS` text. */
  readonly time: string;
  /** Running label, or the context's zero label once `hasEnded` is true. */
  readonly label: string;
  /** True when the target instant has been reached. Presentation only. */
  readonly hasEnded: boolean;
  /** Urgency bucket derived from the clamped remaining duration. */
  readonly urgency: AuctionCountdownUrgency;
}

export interface AuctionCountdownSnapshotInput {
  /** Absolute target instant in epoch milliseconds (`end_at`, or `start_at`). */
  readonly targetMs: number;
  /** Absolute current instant in epoch milliseconds, supplied by the caller. */
  readonly nowMs: number;
  readonly context: AuctionCountdownContext;
}

const SECOND_MS = 1000;
const MINUTE_SECONDS = 60;
const HOUR_SECONDS = 60 * MINUTE_SECONDS;
const DAY_SECONDS = 24 * HOUR_SECONDS;

const HOUR_MS = HOUR_SECONDS * SECOND_MS;
const WARNING_THRESHOLD_MS = 6 * HOUR_MS;

function pad2(value: number): string {
  return String(value).padStart(2, '0');
}

function clampRemainingMs(remainingMs: number): number {
  if (!Number.isFinite(remainingMs) || remainingMs <= 0) return 0;
  return remainingMs;
}

/**
 * Formats a remaining duration as `DD:HH:MM:SS`.
 *
 * Sub-second remainders truncate to `00:00:00:00`; the terminal fact is carried
 * separately by {@link AuctionCountdownSnapshot.hasEnded}.
 */
export function formatAuctionCountdown(remainingMs: number): string {
  const totalSeconds = Math.floor(clampRemainingMs(remainingMs) / SECOND_MS);
  const days = Math.floor(totalSeconds / DAY_SECONDS);
  const hours = Math.floor((totalSeconds % DAY_SECONDS) / HOUR_SECONDS);
  const minutes = Math.floor((totalSeconds % HOUR_SECONDS) / MINUTE_SECONDS);
  const seconds = totalSeconds % MINUTE_SECONDS;
  return [days, hours, minutes, seconds].map(pad2).join(':');
}

/**
 * Canonical urgency thresholds (Owner decision):
 * `< 1 hour` critical, `< 6 hours` warning, otherwise normal.
 */
export function auctionCountdownUrgency(remainingMs: number): AuctionCountdownUrgency {
  const safe = clampRemainingMs(remainingMs);
  if (safe < HOUR_MS) return 'critical';
  if (safe < WARNING_THRESHOLD_MS) return 'warning';
  return 'normal';
}

/** Resolves the context's running label, or its zero label once ended. */
export function auctionCountdownLabel(
  context: AuctionCountdownContext,
  hasEnded: boolean,
): string {
  const labels = AUCTION_COUNTDOWN_LABELS[context];
  return hasEnded ? labels.ended : labels.running;
}

/**
 * Derives the canonical facts for one render from absolute instants.
 *
 * Returns `null` when an instant is unusable, so a caller with a malformed or
 * missing target renders its honest absolute-time fallback instead of a
 * fabricated ended countdown.
 */
export function auctionCountdownSnapshot(
  input: AuctionCountdownSnapshotInput,
): AuctionCountdownSnapshot | null {
  const { targetMs, nowMs, context } = input;
  if (!Number.isFinite(targetMs) || !Number.isFinite(nowMs)) return null;

  const remainingMs = clampRemainingMs(targetMs - nowMs);
  const hasEnded = remainingMs <= 0;
  return {
    remainingMs,
    time: formatAuctionCountdown(remainingMs),
    label: auctionCountdownLabel(context, hasEnded),
    hasEnded,
    urgency: auctionCountdownUrgency(remainingMs),
  };
}
