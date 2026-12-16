// S6-3 — Auction public read + outcome contract.
//
// Locks (a) the shared API kernel usage for the two Auction reads and (b) the
// canonical outcome derivation from `status` + `settlement_method`. A settled
// Buy Now has NO winner id, so the sold/unsold distinction must never come from
// `current_winner_id`. Dependency-free: node:test + stubbed global fetch,
// importing the real TypeScript modules directly (Node type stripping).
//
// Run: npm test

import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { getAuction, getAuctionBids, ApiError, NotFoundError } from '../src/lib/api.ts';
import { deriveAuctionOutcome } from '../src/components/auction/auction-outcome.ts';

const REAL_FETCH = globalThis.fetch;
const KNOWN_ID = '11111111-1111-1111-1111-111111111111';

let calls;

beforeEach(() => {
  calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    throw new Error('unexpected fetch call in test');
  };
});

afterEach(() => {
  globalThis.fetch = REAL_FETCH;
});

function reply(status, body) {
  return {
    ok: status >= 200 && status < 300,
    status,
    async json() {
      return body;
    },
  };
}

function okEnvelope(data) {
  return { success: true, data, timestamp: '2026-01-01T00:00:00Z' };
}

// ── API kernel usage ────────────────────────────────────────────────────────

test('getAuction: success -> data via one no-store GET', async () => {
  const data = { id: KNOWN_ID, title: 'Lelang', status: 'active', settlement_method: null };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getAuction(KNOWN_ID);

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, `http://localhost:8080/api/v1/auctions/${KNOWN_ID}`);
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.method, undefined, 'read-only: GET only');
});

test('getAuction: 404 -> NotFoundError', async () => {
  globalThis.fetch = async () => reply(404, { success: false, error: { code: 'NOT_FOUND' } });
  await assert.rejects(getAuction(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getAuction: 400 (invalid id) -> NotFoundError', async () => {
  globalThis.fetch = async () => reply(400, { success: false, error: { code: 'BAD_REQUEST' } });
  await assert.rejects(getAuction(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getAuction: 5xx -> ApiError (never coerced to 404)', async () => {
  globalThis.fetch = async () => reply(500, { success: false, error: { code: 'INTERNAL' } });
  await assert.rejects(getAuction(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.ok(!(err instanceof NotFoundError));
    assert.equal(err.status, 500);
    return true;
  });
});

test('getAuction: network failure -> ApiError status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };
  await assert.rejects(getAuction(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    return true;
  });
});

test('getAuctionBids: success -> payload; path is the /bids sub-resource', async () => {
  const data = { auction_id: KNOWN_ID, bids: [], count: 0, total: 0 };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getAuctionBids(KNOWN_ID);

  assert.deepEqual(result, data);
  assert.equal(calls[0].url, `http://localhost:8080/api/v1/auctions/${KNOWN_ID}/bids`);
  assert.equal(calls[0].init.cache, 'no-store');
});

test('getAuctionBids: 5xx -> ApiError (separate from the entity read)', async () => {
  globalThis.fetch = async () => reply(503, { success: false });
  await assert.rejects(getAuctionBids(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 503);
    return true;
  });
});

// ── Outcome derivation (the single authority) ───────────────────────────────

const outcomeOf = (status, settlement_method) => deriveAuctionOutcome({ status, settlement_method });

test('outcome: scheduled -> terjadwal, not biddable', () => {
  const o = outcomeOf('scheduled', null);
  assert.equal(o.kind, 'scheduled');
  assert.equal(o.openForBidding, false);
  assert.equal(o.sold, false);
});

test('outcome: active -> berlangsung, biddable', () => {
  const o = outcomeOf('active', null);
  assert.equal(o.kind, 'active');
  assert.equal(o.openForBidding, true);
});

test('outcome: waiting_settlement -> awaiting payment, NOT biddable', () => {
  for (const method of ['bid_win', 'buy_now', null]) {
    const o = outcomeOf('waiting_settlement', method);
    assert.equal(o.kind, 'awaiting_payment');
    assert.equal(o.openForBidding, false);
    assert.equal(o.sold, false);
  }
});

test('outcome: ended + bid_win -> sold via bid', () => {
  const o = outcomeOf('ended', 'bid_win');
  assert.equal(o.kind, 'sold_bid');
  assert.equal(o.label, 'Terjual melalui lelang');
  assert.equal(o.sold, true);
  assert.equal(o.openForBidding, false);
});

test('outcome: ended + buy_now -> sold via Buy Now (no winner id needed)', () => {
  const o = outcomeOf('ended', 'buy_now');
  assert.equal(o.kind, 'sold_buy_now');
  assert.equal(o.label, 'Terjual melalui Beli Sekarang');
  assert.equal(o.sold, true);
  assert.equal(o.openForBidding, false);
});

test('outcome: ended + no settlement -> ended without sale (NOT sold)', () => {
  const o = outcomeOf('ended', null);
  assert.equal(o.kind, 'ended_without_sale');
  assert.equal(o.sold, false);
});

test('outcome: cancelled -> dibatalkan', () => {
  const o = outcomeOf('cancelled', null);
  assert.equal(o.kind, 'cancelled');
  assert.equal(o.sold, false);
});

test('outcome: lapsed -> not live, not sold', () => {
  const o = outcomeOf('lapsed', null);
  assert.equal(o.kind, 'lapsed');
  assert.equal(o.openForBidding, false);
  assert.equal(o.sold, false);
});

test('outcome: unknown status -> honest unknown', () => {
  assert.equal(outcomeOf('weird', null).kind, 'unknown');
  assert.equal(outcomeOf('', null).kind, 'unknown');
});

test('outcome: a sold Buy Now and an ended-without-sale are DISTINCT', () => {
  assert.notEqual(outcomeOf('ended', 'buy_now').kind, outcomeOf('ended', null).kind);
});
