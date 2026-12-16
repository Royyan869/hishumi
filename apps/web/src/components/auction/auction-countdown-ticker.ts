/**
 * Canonical auction countdown cadence (web).
 *
 * The one ticker for auction countdowns. It owns only WHEN to recompute, never
 * the facts: each tick reports the supplied clock reading and the caller derives
 * the display from {@link auctionCountdownSnapshot}, which recomputes from the
 * absolute target every time (a delayed or coalesced tick self-corrects).
 *
 * Rules:
 * - The first tick fires immediately on start, so a hydrated surface shows the
 *   countdown as soon as the client is ready instead of after one second.
 * - Ticks every second while time remains.
 * - Once the target is reached the interval is cancelled and no further tick is
 *   emitted; the final tick still reaches the caller so the zero state renders.
 * - The returned function disposes the ticker and is idempotent, so unmount and
 *   target changes can never leave an interval running.
 *
 * Clock and scheduler are injected, so behavior is deterministic in tests and
 * this module holds no ambient time or framework dependency.
 */

export interface AuctionCountdownScheduler {
  schedule(handler: () => void, delayMs: number): unknown;
  cancel(handle: unknown): void;
}

export interface AuctionCountdownTickerOptions {
  /** Absolute target instant in epoch milliseconds. */
  readonly targetMs: number;
  /** Current instant supplier; the only clock the ticker reads. */
  readonly now: () => number;
  /** Receives the clock reading for each tick, including the terminal one. */
  readonly onTick: (nowMs: number) => void;
  /** Test seam; defaults to the host interval timer. */
  readonly scheduler?: AuctionCountdownScheduler;
}

const AUCTION_COUNTDOWN_INTERVAL_MS = 1000;

const defaultScheduler: AuctionCountdownScheduler = {
  schedule(handler, delayMs) {
    return setInterval(handler, delayMs);
  },
  cancel(handle) {
    clearInterval(handle as ReturnType<typeof setInterval>);
  },
};

/** Starts the countdown ticker and returns its idempotent disposer. */
export function startAuctionCountdownTicker(options: AuctionCountdownTickerOptions): () => void {
  const { targetMs, now, onTick } = options;
  const scheduler = options.scheduler ?? defaultScheduler;

  if (!Number.isFinite(targetMs)) return () => {};

  let handle: unknown = undefined;
  let scheduled = false;
  let stopped = false;

  const stop = () => {
    stopped = true;
    if (!scheduled) return;
    scheduled = false;
    scheduler.cancel(handle);
    handle = undefined;
  };

  const tick = () => {
    if (stopped) return;
    const nowMs = now();
    const reachedTarget = targetMs - nowMs <= 0;
    // Stop before notifying so an ended countdown can never keep ticking even
    // if the consumer throws while rendering the zero state.
    if (reachedTarget) stop();
    onTick(nowMs);
  };

  tick();
  if (!stopped) {
    handle = scheduler.schedule(tick, AUCTION_COUNTDOWN_INTERVAL_MS);
    scheduled = true;
  }

  return stop;
}
