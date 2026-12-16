import assert from 'node:assert/strict';
import { test } from 'node:test';
import { formatWibDateTime } from '../src/lib/format.ts';

test('WIB formatter normalizes RFC3339 offsets to the same Asia/Jakarta wall clock', () => {
  const wibSpelling = formatWibDateTime('2026-01-01T00:00:00+07:00');
  const utcSpelling = formatWibDateTime('2025-12-31T17:00:00Z');

  assert.equal(wibSpelling, utcSpelling);
  assert.match(wibSpelling, /1 Januari 2026/);
  assert.match(wibSpelling, /00[.:]00 WIB/);
});

test('WIB formatter shifts a UTC instant into the next WIB calendar day', () => {
  const formatted = formatWibDateTime('2025-12-31T17:30:00Z');

  assert.match(formatted, /1 Januari 2026/);
  assert.match(formatted, /00[.:]30 WIB/);
});

test('WIB formatter rejects unusable timestamps honestly', () => {
  assert.equal(formatWibDateTime(null), null);
  assert.equal(formatWibDateTime(undefined), null);
  assert.equal(formatWibDateTime('not-a-timestamp'), null);
});
