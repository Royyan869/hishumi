// Canonical auction countdown cadence — interval, self-correction, and zero stop.
//
// Drives the real ticker with an injected clock and scheduler, so the assertions
// prove behavior rather than the presence of code: one immediate tick, one
// one-second interval, recomputation from the absolute target (never a
// decrement), a single terminal tick at zero, and no residual timer after that
// or after disposal.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { startAuctionCountdownTicker } from '../src/components/auction/auction-countdown-ticker.ts';
import { auctionCountdownSnapshot } from '../src/components/auction/auction-countdown-core.ts';

const SECOND = 1000;
const NOW = Date.parse('2026-01-01T00:00:00.000Z');
const TARGET = NOW + 5 * SECOND;

function harness({ targetMs = TARGET, startNow = NOW } = {}) {
  let nowMs = startNow;
  const ticks = [];
  const timers = [];
  const cancelled = [];

  const scheduler = {
    schedule(handler, delayMs) {
      const timer = { handler, delayMs };
      timers.push(timer);
      return timer;
    },
    cancel(handle) {
      cancelled.push(handle);
    },
  };

  const stop = startAuctionCountdownTicker({
    targetMs,
    now: () => nowMs,
    onTick: (value) => ticks.push(value),
    scheduler,
  });

  return {
    ticks,
    timers,
    cancelled,
    stop,
    advance(ms) {
      nowMs += ms;
    },
    fire() {
      for (const timer of timers) {
        if (!cancelled.includes(timer)) timer.handler();
      }
    },
  };
}

test('ticker: ticks immediately on start and then schedules one one-second interval', () => {
  const ticker = harness();

  assert.deepEqual(ticker.ticks, [NOW], 'the client sees the countdown without waiting a second');
  assert.equal(ticker.timers.length, 1, 'exactly one interval is scheduled');
  assert.equal(ticker.timers[0].delayMs, SECOND);
  assert.equal(ticker.cancelled.length, 0);
});

test('ticker: each tick recomputes from the absolute target instead of decrementing', () => {
  const ticker = harness();

  ticker.advance(2500);
  ticker.fire();
  ticker.advance(1300);
  ticker.fire();

  assert.deepEqual(ticker.ticks, [NOW, NOW + 2500, NOW + 3800]);
  assert.deepEqual(
    ticker.ticks.map((value) => TARGET - value),
    [5000, 2500, 1200],
    'remaining time always comes from the target, so a late tick self-corrects',
  );
});

test('ticker: reaching the target emits one terminal tick and stops the interval', () => {
  const ticker = harness();

  ticker.advance(5 * SECOND);
  ticker.fire();

  assert.equal(ticker.ticks.at(-1), NOW + 5 * SECOND, 'the terminal tick still reaches the caller');
  assert.equal(ticker.cancelled.length, 1, 'the interval is cancelled at zero');
  assert.equal(ticker.timers.length, 1, 'no replacement interval is scheduled');

  const afterZero = ticker.ticks.length;
  ticker.advance(3 * SECOND);
  ticker.fire();

  assert.equal(ticker.ticks.length, afterZero, 'no further tick is emitted after zero');
});

test('ticker: a target that is already past emits the zero state once and never schedules', () => {
  const ticker = harness({ startNow: TARGET + 2 * SECOND });

  assert.deepEqual(ticker.ticks, [TARGET + 2 * SECOND]);
  assert.equal(ticker.timers.length, 0, 'an ended countdown does not start an interval');
  assert.equal(ticker.cancelled.length, 0, 'nothing was scheduled, so nothing needs cancelling');
});

test('ticker: disposal cancels the interval and silences late ticks', () => {
  const ticker = harness();

  ticker.stop();

  assert.equal(ticker.cancelled.length, 1, 'the interval is cancelled on dispose');

  const afterDispose = ticker.ticks.length;
  ticker.advance(4 * SECOND);
  ticker.fire();

  assert.equal(ticker.ticks.length, afterDispose, 'a disposed ticker never notifies again');

  ticker.stop();
  assert.equal(ticker.cancelled.length, 1, 'disposal is idempotent');
});

test('ticker: an unusable target never ticks and never schedules', () => {
  const ticker = harness({ targetMs: Number.NaN });

  assert.deepEqual(ticker.ticks, []);
  assert.equal(ticker.timers.length, 0);

  ticker.stop();
  assert.equal(ticker.cancelled.length, 0);
});

// ── Scheduled composition ──────────────────────────────────────────────────

test('ticker + core: a scheduled target counts toward start_at with the scheduled labels', () => {
  const startAt = NOW + 3 * 24 * 60 * 60 * SECOND;
  const ticker = harness({ targetMs: startAt });

  const running = auctionCountdownSnapshot({
    targetMs: startAt,
    nowMs: ticker.ticks[0],
    context: 'scheduled',
  });

  assert.equal(running.label, 'Dimulai dalam');
  assert.equal(running.time, '03:00:00:00');
  assert.equal(running.hasEnded, false);
});

test('ticker + core: a scheduled target stops at zero with the scheduled zero state', () => {
  const startAt = NOW + 2 * SECOND;
  const ticker = harness({ targetMs: startAt });

  ticker.advance(2 * SECOND);
  ticker.fire();

  const finalNow = ticker.ticks.at(-1);
  const zero = auctionCountdownSnapshot({
    targetMs: startAt,
    nowMs: finalNow,
    context: 'scheduled',
  });

  assert.equal(zero.time, '00:00:00:00');
  assert.equal(zero.label, 'Dimulai');
  assert.equal(zero.hasEnded, true);
  assert.equal(ticker.cancelled.length, 1, 'the scheduled ticker stops at zero');

  ticker.advance(SECOND);
  ticker.fire();
  assert.equal(ticker.ticks.at(-1), finalNow, 'no further ticks once start_at is reached');
});
