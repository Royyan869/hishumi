// S8-3A — Public Post detail + comment list reads (API kernel contract).
//
// Locks the shared API kernel usage for GET /api/v1/posts/:id and
// GET /api/v1/posts/:id/comments: exact path, header/cache contract, and
// error mapping (invalid/not-found/invisible -> NotFoundError; genuine
// upstream failure -> ApiError, never coerced to 404). Dependency-free:
// node:test + stubbed global fetch, importing the real TypeScript module
// directly (Node type stripping).
//
// Run: npm test

import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import {
  getPost,
  getPostComments,
  ApiError,
  NotFoundError,
} from '../src/lib/api.ts';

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

test('getPost: success -> data via one no-store GET at /posts/:id', async () => {
  const data = { id: KNOWN_ID, caption: 'Halo', media: [], status: 'active' };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getPost(KNOWN_ID);

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, `http://localhost:8080/api/v1/posts/${KNOWN_ID}`);
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.headers.Accept, 'application/json');
  assert.equal(calls[0].init.method, undefined, 'read-only: GET only');
});

test('getPost: 404 (not-found / private / followers-only / hidden) -> NotFoundError', async () => {
  globalThis.fetch = async () => reply(404, { success: false, error: { code: 'NOT_FOUND' } });
  await assert.rejects(getPost(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getPost: 400 (invalid id) -> NotFoundError', async () => {
  globalThis.fetch = async () =>
    reply(400, { success: false, error: { code: 'BAD_REQUEST', message: 'Invalid content ID' } });
  await assert.rejects(getPost(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getPost: 5xx -> ApiError (never coerced to 404 or an empty success)', async () => {
  globalThis.fetch = async () => reply(500, { success: false, error: { code: 'INTERNAL' } });
  await assert.rejects(getPost(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.ok(!(err instanceof NotFoundError));
    assert.equal(err.status, 500);
    return true;
  });
});

test('getPost: network failure -> ApiError status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };
  await assert.rejects(getPost(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    return true;
  });
});

test('getPost: id is URL-encoded in the path', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(404, { success: false });
  };

  await assert.rejects(getPost('a/b c?d'), (err) => err instanceof NotFoundError);

  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/posts/a%2Fb%20c%3Fd');
});

// ── Comment list (GET /posts/:id/comments) ───────────────────────────────

test('getPostComments: success -> data via one no-store GET at /posts/:id/comments', async () => {
  const data = {
    comments: [
      {
        id: 'cccccccc-1111-2222-3333-444444444444',
        author_id: 'dddddddd-1111-2222-3333-444444444444',
        author: { id: 'dddddddd-1111-2222-3333-444444444444', username: 'bob', lifecycle: 'active' },
        body: 'Koinya bagus',
        parent_id: null,
        created_at: '2026-01-01T00:00:00Z',
      },
    ],
    limit: 20,
  };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getPostComments(KNOWN_ID);

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1);
  assert.equal(
    calls[0].url,
    `http://localhost:8080/api/v1/posts/${KNOWN_ID}/comments`,
  );
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.headers.Accept, 'application/json');
  assert.equal(calls[0].init.method, undefined, 'read-only: GET only');
});

test('getPostComments: empty list -> returns empty comments (honest empty, not an error)', async () => {
  globalThis.fetch = async () => reply(200, okEnvelope({ comments: [], limit: 20 }));

  const result = await getPostComments(KNOWN_ID);

  assert.deepEqual(result.comments, []);
});

test('getPostComments: 404 (parent not-found / private / followers-only) -> NotFoundError', async () => {
  globalThis.fetch = async () =>
    reply(404, { success: false, error: { code: 'NOT_FOUND', message: 'Post not found' } });
  await assert.rejects(getPostComments(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getPostComments: 400 (invalid id) -> NotFoundError', async () => {
  globalThis.fetch = async () =>
    reply(400, { success: false, error: { code: 'BAD_REQUEST', message: 'Invalid content ID' } });
  await assert.rejects(getPostComments(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getPostComments: 5xx -> ApiError (never coerced to 404 or an empty list)', async () => {
  globalThis.fetch = async () => reply(500, { success: false, error: { code: 'INTERNAL' } });
  await assert.rejects(getPostComments(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.ok(!(err instanceof NotFoundError));
    assert.equal(err.status, 500);
    return true;
  });
});

test('getPostComments: network failure -> ApiError status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };
  await assert.rejects(getPostComments(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    return true;
  });
});

test('getPostComments: id is URL-encoded in the path', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(404, { success: false });
  };

  await assert.rejects(getPostComments('a/b c?d'), (err) => err instanceof NotFoundError);

  assert.equal(
    calls[0].url,
    'http://localhost:8080/api/v1/posts/a%2Fb%20c%3Fd/comments',
  );
});
