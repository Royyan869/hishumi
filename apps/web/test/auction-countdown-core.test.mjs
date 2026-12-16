// Canonical auction countdown core — format, urgency, and label contract.
//
// Locks the web mirror of the mobile authority: four padded `DD:HH:MM:SS`
// segments, one zero rule, the Owner urgency thresholds exactly at their
// boundaries, and context-specific running/zero labels. Every instant is an
// argument, so the assertions below are deterministic and prove the core holds
// no clock of its own.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  AUCTION_COUNTDOWN_LABELS,
  auctionCountdownLabel,
  auctionCountdownSnapshot,
  auctionCountdownUrgency,
  formatAuctionCountdown,
} from '../src/components/auction/auction-countdown-core.ts';

const SECOND = 1000;
const MINUTE = 60 * SECOND;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const NOW = Date.parse('2026-01-01T00:00:00.000Z');

// ── Format ─────────────────────────────────────────────────────────────────

test('format: zero, negative, and unusable durations clamp to 00:00:00:00', () => {
  for (const value of [0, -1, -HOUR, -DAY, Number.NaN, Number.POSITIVE_INFINITY]) {
    assert.equal(formatAuctionCountdown(value), '00:00:00:00');
  }
});

test('format: sub-second remainder truncates to the zero shape', () => {
  assert.equal(formatAuctionCountdown(999), '00:00:00:00');
});

test('format: four padded segments under one day', () => {
  assert.equal(formatAuctionCountdown(SECOND), '00:00:00:01');
  assert.equal(formatAuctionCountdown(59 * SECOND), '00:00:00:59');
  assert.equal(formatAuctionCountdown(MINUTE), '00:00:01:00');
  assert.equal(formatAuctionCountdown(59 * MINUTE + 59 * SECOND), '00:00:59:59');
  assert.equal(formatAuctionCountdown(HOUR), '00:01:00:00');
  assert.equal(formatAuctionCountdown(23 * HOUR + 59 * MINUTE + 59 * SECOND), '00:23:59:59');
});

test('format: days are total days and hours are the remainder inside a day', () => {
  assert.equal(formatAuctionCountdown(DAY), '01:00:00:00');
  assert.equal(formatAuctionCountdown(DAY + SECOND), '01:00:00:01');
  assert.equal(formatAuctionCountdown(49 * HOUR), '02:01:00:00');
});

test('format: days pad to two digits and keep growing past 99', () => {
  assert.equal(formatAuctionCountdown(5 * DAY), '05:00:00:00');
  assert.equal(formatAuctionCountdown(25 * DAY), '25:00:00:00');
  assert.equal(formatAuctionCountdown(100 * DAY), '100:00:00:00');
});

test('format: fractional seconds truncate instead of rounding up', () => {
  assert.equal(formatAuctionCountdown(MINUTE + 1999), '00:00:01:01');
});

test('format: a duration above one day never renders as hours-only text', () => {
  const text = formatAuctionCountdown(DAY + 5 * HOUR);
  assert.equal(text, '01:05:00:00');
  assert.equal(text.split(':').length, 4, 'always four segments');
  assert.doesNotMatch(text, /hari|jam/);
});

// ── Urgency ────────────────────────────────────────────────────────────────

test('urgency: under one hour is critical', () => {
  assert.equal(auctionCountdownUrgency(0), 'critical');
  assert.equal(auctionCountdownUrgency(-HOUR), 'critical');
  assert.equal(auctionCountdownUrgency(HOUR - 1), 'critical');
  assert.equal(auctionCountdownUrgency(59 * MINUTE + 59 * SECOND), 'critical');
});

test('urgency: exactly one hour is warning (boundary)', () => {
  assert.equal(auctionCountdownUrgency(HOUR), 'warning');
});

test('urgency: between one and six hours is warning', () => {
  assert.equal(auctionCountdownUrgency(HOUR + 1), 'warning');
  assert.equal(auctionCountdownUrgency(5 * HOUR + 59 * MINUTE + 59 * SECOND), 'warning');
});

test('urgency: exactly six hours is normal (boundary)', () => {
  assert.equal(auctionCountdownUrgency(6 * HOUR), 'normal');
});

test('urgency: above six hours is normal', () => {
  assert.equal(auctionCountdownUrgency(6 * HOUR + 1), 'normal');
  assert.equal(auctionCountdownUrgency(30 * DAY), 'normal');
});

test('urgency: an unusable remaining duration is critical, never normal', () => {
  assert.equal(auctionCountdownUrgency(Number.NaN), 'critical');
});

// ── Labels ─────────────────────────────────────────────────────────────────

test('labels: scheduled counts toward start_at with its own zero label', () => {
  assert.equal(auctionCountdownLabel('scheduled', false), 'Dimulai dalam');
  assert.equal(auctionCountdownLabel('scheduled', true), 'Dimulai');
});

test('labels: active counts toward end_at with its own zero label', () => {
  assert.equal(auctionCountdownLabel('active', false), 'Berakhir dalam');
  assert.equal(auctionCountdownLabel('active', true), 'Berakhir');
});

test('labels: each context keeps distinct running and zero labels', () => {
  assert.notEqual(AUCTION_COUNTDOWN_LABELS.scheduled.ended, AUCTION_COUNTDOWN_LABELS.active.ended);
  for (const context of ['scheduled', 'active']) {
    assert.notEqual(
      AUCTION_COUNTDOWN_LABELS[context].running,
      AUCTION_COUNTDOWN_LABELS[context].ended,
      `${context}: the running label is never the zero label`,
    );
  }
});

// ── Snapshot ───────────────────────────────────────────────────────────────

test('snapshot: active auction counts toward end_at', () => {
  assert.deepEqual(
    auctionCountdownSnapshot({ targetMs: NOW + 2 * HOUR, nowMs: NOW, context: 'active' }),
    {
      remainingMs: 2 * HOUR,
      time: '00:02:00:00',
      label: 'Berakhir dalam',
      hasEnded: false,
      urgency: 'warning',
    },
  );
});

test('snapshot: scheduled auction counts toward start_at', () => {
  const snapshot = auctionCountdownSnapshot({
    targetMs: NOW + 30 * MINUTE,
    nowMs: NOW,
    context: 'scheduled',
  });
  assert.equal(snapshot.time, '00:00:30:00');
  assert.equal(snapshot.label, 'Dimulai dalam');
  assert.equal(snapshot.urgency, 'critical');
  assert.equal(snapshot.hasEnded, false);
});

test('snapshot: at the target the value is exactly zero and the zero label applies', () => {
  for (const context of ['scheduled', 'active']) {
    const snapshot = auctionCountdownSnapshot({ targetMs: NOW, nowMs: NOW, context });
    assert.equal(snapshot.remainingMs, 0);
    assert.equal(snapshot.time, '00:00:00:00');
    assert.equal(snapshot.hasEnded, true);
    assert.equal(snapshot.urgency, 'critical');
    assert.equal(snapshot.label, context === 'scheduled' ? 'Dimulai' : 'Berakhir');
  }
});

test('snapshot: a past target clamps to zero instead of going negative', () => {
  const snapshot = auctionCountdownSnapshot({
    targetMs: NOW - DAY,
    nowMs: NOW,
    context: 'active',
  });
  assert.equal(snapshot.remainingMs, 0);
  assert.equal(snapshot.time, '00:00:00:00');
  assert.equal(snapshot.hasEnded, true);
  assert.equal(snapshot.label, 'Berakhir');
});

test('snapshot: the urgency boundaries survive the snapshot', () => {
  const at = (remaining) =>
    auctionCountdownSnapshot({ targetMs: NOW + remaining, nowMs: NOW, context: 'active' });
  assert.equal(at(HOUR - 1).urgency, 'critical');
  assert.equal(at(HOUR).urgency, 'warning');
  assert.equal(at(6 * HOUR).urgency, 'normal');
});

test('snapshot: an unusable instant is null, never a fabricated ended countdown', () => {
  assert.equal(
    auctionCountdownSnapshot({ targetMs: Number.NaN, nowMs: NOW, context: 'active' }),
    null,
  );
  assert.equal(
    auctionCountdownSnapshot({ targetMs: NOW, nowMs: Number.NaN, context: 'active' }),
    null,
  );
  assert.equal(
    auctionCountdownSnapshot({
      targetMs: Number.POSITIVE_INFINITY,
      nowMs: NOW,
      context: 'scheduled',
    }),
    null,
  );
});

test('snapshot: identical instants always yield identical facts', () => {
  const input = { targetMs: NOW + 3 * HOUR + 7 * SECOND, nowMs: NOW, context: 'active' };
  const first = auctionCountdownSnapshot(input);
  const second = auctionCountdownSnapshot({ ...input });
  assert.deepEqual(first, second);
  assert.equal(first.time, '00:03:00:07', 'derived only from the supplied instants');
});
