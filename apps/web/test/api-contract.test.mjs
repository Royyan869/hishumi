// S1 — shared public-read API foundation contract.
//
// Locks the ONE server-side public GET path (src/lib/api.ts): envelope parsing,
// HTTP error mapping, network-failure and malformed-response handling, and the
// server-only API_BASE_URL boundary. Dependency-free: node:test + stubbed
// global fetch, importing the real TypeScript module directly (Node type
// stripping). No network, no Next build required.
//
// Run: npm test

import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import {
  getForSale,
  getForSaleCached,
  ApiError,
  NotFoundError,
} from '../src/lib/api.ts';

const REAL_FETCH = globalThis.fetch;
const REAL_API_BASE_URL = process.env.API_BASE_URL;
const REAL_PUBLIC_API_BASE_URL = process.env.NEXT_PUBLIC_API_BASE_URL;
const KNOWN_ID = '11111111-1111-1111-1111-111111111111';

let calls;

function restoreEnv() {
  setOrDelete('API_BASE_URL', REAL_API_BASE_URL);
  setOrDelete('NEXT_PUBLIC_API_BASE_URL', REAL_PUBLIC_API_BASE_URL);
}

function setOrDelete(key, value) {
  if (value === undefined) {
    delete process.env[key];
  } else {
    process.env[key] = value;
  }
}

/** Minimal Response stand-in: only ok/status/json are read by the module. */
function reply(status, body) {
  return {
    ok: status >= 200 && status < 300,
    status,
    async json() {
      return body;
    },
  };
}

function replyWithRawJson(status, raw) {
  return {
    ok: status >= 200 && status < 300,
    status,
    async json() {
      return JSON.parse(raw);
    },
  };
}

function okEnvelope(data) {
  return { success: true, data, timestamp: '2026-01-01T00:00:00Z' };
}

beforeEach(() => {
  calls = [];
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    throw new Error('unexpected fetch call in test');
  };
});

afterEach(() => {
  globalThis.fetch = REAL_FETCH;
  restoreEnv();
});

test('success -> returns data from a single GET with no-store + JSON Accept', async () => {
  const data = { id: KNOWN_ID, title: 'Koi' };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getForSale(KNOWN_ID);

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1, 'exactly one upstream GET');
  assert.equal(calls[0].url, `http://localhost:8080/api/v1/for-sale/${KNOWN_ID}`);
  assert.equal(calls[0].init.cache, 'no-store', 'freshness is never an uncontrolled cache');
  assert.equal(calls[0].init.headers.Accept, 'application/json');
  assert.equal(calls[0].init.method, undefined, 'read-only: no method means GET');
});

test('404 (valid envelope) -> NotFoundError', async () => {
  globalThis.fetch = async () =>
    reply(404, { success: false, error: { code: 'NOT_FOUND', message: 'For sale not found' } });

  await assert.rejects(getForSale(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('404 (non-JSON body) still -> NotFoundError (honest non-leaking not-found)', async () => {
  globalThis.fetch = async () => replyWithRawJson(404, '<html>not json</html>');

  await assert.rejects(getForSale(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('400 (invalid id) -> NotFoundError per the proven resource contract', async () => {
  globalThis.fetch = async () =>
    reply(400, { success: false, error: { code: 'BAD_REQUEST', message: 'Invalid for_sale ID' } });

  await assert.rejects(getForSale(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('5xx -> ApiError (never coerced to 404)', async () => {
  globalThis.fetch = async () =>
    reply(500, {
      success: false,
      error: { code: 'INTERNAL_SERVER_ERROR', message: 'Failed to retrieve for_sales' },
    });

  await assert.rejects(getForSale(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError, 'upstream failure is an ApiError');
    assert.ok(!(err instanceof NotFoundError), '5xx must NOT become NotFoundError');
    assert.equal(err.status, 500);
    assert.equal(err.code, 'INTERNAL_SERVER_ERROR');
    assert.match(err.message, /Failed to retrieve/);
    return true;
  });
});

test('503 upstream -> ApiError with its status preserved', async () => {
  globalThis.fetch = async () => reply(503, { success: false });

  await assert.rejects(getForSale(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.ok(!(err instanceof NotFoundError));
    assert.equal(err.status, 503);
    return true;
  });
});

test('network failure -> ApiError with status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };

  await assert.rejects(getForSale(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    assert.match(err.message, /unable to reach/i);
    return true;
  });
});

test('malformed: non-JSON body on 200 -> ApiError (Unexpected API response)', async () => {
  globalThis.fetch = async () => replyWithRawJson(200, '{not json');

  await assert.rejects(getForSale(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 200);
    assert.match(err.message, /unexpected api response/i);
    return true;
  });
});

test('malformed: success=false on 200 -> ApiError', async () => {
  globalThis.fetch = async () => reply(200, { success: false, error: { code: 'X' } });

  await assert.rejects(getForSale(KNOWN_ID), (err) => err instanceof ApiError);
});

test('malformed: success=true but data missing -> ApiError', async () => {
  globalThis.fetch = async () => reply(200, { success: true });

  await assert.rejects(getForSale(KNOWN_ID), (err) => err instanceof ApiError);
});

test('malformed: JSON null body on 200 -> ApiError', async () => {
  globalThis.fetch = async () => replyWithRawJson(200, 'null');

  await assert.rejects(getForSale(KNOWN_ID), (err) => err instanceof ApiError);
});

test('server-only base URL: reads API_BASE_URL, trims trailing slash, ignores NEXT_PUBLIC_*', async () => {
  process.env.API_BASE_URL = 'https://api.hishumi.com//';
  process.env.NEXT_PUBLIC_API_BASE_URL = 'https://leaked.example';
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ id: KNOWN_ID }));
  };

  await getForSale(KNOWN_ID);

  assert.equal(calls[0].url, `https://api.hishumi.com/api/v1/for-sale/${KNOWN_ID}`);
  assert.ok(
    !calls[0].url.includes('leaked.example'),
    'server-only variable is the authority; NEXT_PUBLIC_* must never leak into the request',
  );
});

test('id is URL-encoded in the path', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(404, { success: false });
  };

  await assert.rejects(getForSale('a/b c?d'), (err) => err instanceof NotFoundError);

  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/for-sale/a%2Fb%20c%3Fd');
});

test('request-scoped dedupe wrapper is the same public read (non-RSC call resolves)', async () => {
  const data = { id: KNOWN_ID, title: 'Cached' };
  globalThis.fetch = async () => reply(200, okEnvelope(data));

  const result = await getForSaleCached(KNOWN_ID);

  assert.deepEqual(result, data);
});
