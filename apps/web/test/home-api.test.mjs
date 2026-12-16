// S7-2 — Home discovery list reads.
//
// Locks the shared API kernel usage for the public For Sale, Auction, and
// content feed endpoints: exact canonical query params, the header/cache
// contract, and error mapping. Dependency-free: node:test + stubbed global
// fetch, importing the real TypeScript module directly (Node type stripping).
//
// Run: npm test

import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { getForSaleList, getAuctionList, getFeed, ApiError } from '../src/lib/api.ts';

const REAL_FETCH = globalThis.fetch;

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

// ── For Sale list ───────────────────────────────────────────────────────────

test('getForSaleList: default -> /api/v1/for-sale with no query, one no-store GET', async () => {
  const data = { for_sales: [], page: 1, limit: 20, total: 0 };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getForSaleList();

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/for-sale');
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.headers.Accept, 'application/json');
  assert.equal(calls[0].init.method, undefined, 'read-only: GET only');
});

test('getForSaleList: page + limit -> canonical query string', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ for_sales: [], page: 1, limit: 6, total: 0 }));
  };

  await getForSaleList({ page: 1, limit: 6 });

  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/for-sale?page=1&limit=6');
});

test('getForSaleList: seller_id + limit -> canonical query string (profile seller page)', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ for_sales: [], page: 1, limit: 6, total: 0 }));
  };

  await getForSaleList({
    seller_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
    limit: 6,
  });

  assert.equal(
    calls[0].url,
    'http://localhost:8080/api/v1/for-sale?limit=6&seller_id=aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
  );
});

test('getForSaleList: all supported params -> canonical order (page, limit, seller_id)', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ for_sales: [], page: 2, limit: 10, total: 0 }));
  };

  await getForSaleList({
    page: 2,
    limit: 10,
    seller_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
  });

  assert.equal(
    calls[0].url,
    'http://localhost:8080/api/v1/for-sale?page=2&limit=10&seller_id=aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
  );
});

test('getForSaleList: 5xx -> ApiError (never a fabricated empty list)', async () => {
  globalThis.fetch = async () => reply(500, { success: false, error: { code: 'INTERNAL' } });
  await assert.rejects(getForSaleList(), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 500);
    return true;
  });
});

test('getForSaleList: network failure -> ApiError status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };
  await assert.rejects(getForSaleList(), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    return true;
  });
});

// ── Auction list ────────────────────────────────────────────────────────────

test('getAuctionList: default -> /api/v1/auctions with no query', async () => {
  const data = { data: [], next_cursor: '', has_more: false };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getAuctionList();

  assert.deepEqual(result, data);
  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/auctions');
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.method, undefined);
});

test('getAuctionList: limit -> canonical query string', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ data: [], next_cursor: '', has_more: false }));
  };

  await getAuctionList({ limit: 6 });

  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/auctions?limit=6');
});

test('getAuctionList: all supported params -> canonical order', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ data: [], next_cursor: '', has_more: false }));
  };

  await getAuctionList({
    status: 'active',
    seller_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
    limit: 5,
    cursor: '2026-01-01T00:00:00Z',
  });

  assert.equal(
    calls[0].url,
    'http://localhost:8080/api/v1/auctions?status=active&seller_id=aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa&limit=5&cursor=2026-01-01T00%3A00%3A00Z',
  );
});

test('getAuctionList: malformed 200 body -> ApiError', async () => {
  globalThis.fetch = async () => reply(200, { success: true });
  await assert.rejects(getAuctionList(), (err) => err instanceof ApiError);
});

// ── Post feed ────────────────────────────────────────────────────────────

test('getFeed: default -> /api/v1/feed with no query, one no-store GET', async () => {
  const data = { data: [], next_cursor: null, has_more: false };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getFeed();

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/feed');
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.headers.Accept, 'application/json');
  assert.equal(calls[0].init.method, undefined, 'read-only: GET only');
});

test('getFeed: limit -> canonical query string', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ data: [], next_cursor: null, has_more: false }));
  };

  await getFeed({ limit: 6 });

  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/feed?limit=6');
});

test('getFeed: cursor + limit -> canonical param order (cursor first)', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ data: [], next_cursor: null, has_more: false }));
  };

  await getFeed({ cursor: 'abc123', limit: 6 });

  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/feed?cursor=abc123&limit=6');
});

test('getFeed: 5xx -> ApiError (never a fabricated empty feed)', async () => {
  globalThis.fetch = async () => reply(500, { success: false, error: { code: 'INTERNAL' } });
  await assert.rejects(getFeed(), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 500);
    return true;
  });
});

test('getFeed: network failure -> ApiError status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };
  await assert.rejects(getFeed(), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    return true;
  });
});

test('getFeed: malformed 200 body -> ApiError', async () => {
  globalThis.fetch = async () => reply(200, { success: true });
  await assert.rejects(getFeed(), (err) => err instanceof ApiError);
});
