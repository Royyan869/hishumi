// S7-1 / 3B — Public profile read + user content list + identity/lifecycle.
//
// Locks (a) the shared API kernel usage for the public profile read and the
// per-user public content list, and (b) the canonical lifecycle coarsening +
// identity pairing that the profile surface renders. Dependency-free:
// node:test + stubbed global fetch, importing the real TypeScript modules
// directly (Node type stripping).
//
// Run: npm test

import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import {
  getPublicProfile,
  getUserPosts,
  getUserRatings,
  getUserRatingSummary,
  ApiError,
  NotFoundError,
} from '../src/lib/api.ts';
import {
  parsePublicLifecycle,
  lifecycleRedactionLabel,
  resolveProfileIdentity,
} from '../src/components/user/profile-lifecycle.ts';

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

test('getPublicProfile: success -> data via one no-store GET', async () => {
  const data = { id: KNOWN_ID, username: 'alice', followers_count: 1, following_count: 2 };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getPublicProfile(KNOWN_ID);

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, `http://localhost:8080/api/v1/users/${KNOWN_ID}`);
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.method, undefined, 'read-only: GET only');
});

test('getPublicProfile: 404 (unknown / soft-deleted / blocked) -> NotFoundError', async () => {
  globalThis.fetch = async () => reply(404, { success: false, error: { code: 'NOT_FOUND' } });
  await assert.rejects(getPublicProfile(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getPublicProfile: 400 (invalid id) -> NotFoundError', async () => {
  globalThis.fetch = async () => reply(400, { success: false, error: { code: 'BAD_REQUEST' } });
  await assert.rejects(getPublicProfile(KNOWN_ID), (err) => err instanceof NotFoundError);
});

test('getPublicProfile: suspended account still returns 200 (not coerced to 404)', async () => {
  const data = {
    id: KNOWN_ID,
    username: 'bob',
    identity: { id: KNOWN_ID, username: 'bob', avatar_url: null, lifecycle: 'unavailable' },
  };
  globalThis.fetch = async () => reply(200, okEnvelope(data));

  const result = await getPublicProfile(KNOWN_ID);
  assert.equal(result.identity.lifecycle, 'unavailable');
});

test('getPublicProfile: 5xx -> ApiError (never coerced to 404)', async () => {
  globalThis.fetch = async () => reply(500, { success: false, error: { code: 'INTERNAL' } });
  await assert.rejects(getPublicProfile(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.ok(!(err instanceof NotFoundError));
    assert.equal(err.status, 500);
    return true;
  });
});

test('getPublicProfile: network failure -> ApiError status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };
  await assert.rejects(getPublicProfile(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    return true;
  });
});

test('getPublicProfile: id is URL-encoded in the path', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(404, { success: false });
  };

  await assert.rejects(getPublicProfile('a/b c?d'), (err) => err instanceof NotFoundError);

  assert.equal(calls[0].url, 'http://localhost:8080/api/v1/users/a%2Fb%20c%3Fd');
});

// ── User content list (GET /users/:id/posts) ─────────────────────────────

test('getUserPosts: success -> data via one no-store GET at /users/:id/posts', async () => {
  const data = {
    data: [
      {
        id: 'cccccccc-1111-2222-3333-444444444444',
        author_id: KNOWN_ID,
        caption: 'Post publik',
        media: [],
        status: 'active',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
    ],
    next_cursor: null,
    has_more: false,
  };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init });
    return reply(200, okEnvelope(data));
  };

  const result = await getUserPosts(KNOWN_ID, { limit: 6 });

  assert.deepEqual(result, data);
  assert.equal(calls.length, 1);
  assert.equal(
    calls[0].url,
    `http://localhost:8080/api/v1/users/${KNOWN_ID}/posts?limit=6`,
  );
  assert.equal(calls[0].init.cache, 'no-store');
  assert.equal(calls[0].init.headers.Accept, 'application/json');
  assert.equal(calls[0].init.method, undefined, 'read-only: GET only');
});

test('getUserPosts: default (no params) -> no query string', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ data: [], next_cursor: null, has_more: false }));
  };

  await getUserPosts(KNOWN_ID);

  assert.equal(calls[0].url, `http://localhost:8080/api/v1/users/${KNOWN_ID}/posts`);
});

test('getUserPosts: empty list -> honest empty data (not an error)', async () => {
  globalThis.fetch = async () =>
    reply(200, okEnvelope({ data: [], next_cursor: null, has_more: false }));

  const result = await getUserPosts(KNOWN_ID);

  assert.deepEqual(result.data, []);
  assert.equal(result.has_more, false);
});

test('getUserPosts: 5xx -> ApiError (never coerced to an empty list)', async () => {
  globalThis.fetch = async () => reply(500, { success: false, error: { code: 'INTERNAL' } });
  await assert.rejects(getUserPosts(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 500);
    return true;
  });
});

test('getUserPosts: network failure -> ApiError status 0', async () => {
  globalThis.fetch = async () => {
    throw new TypeError('fetch failed');
  };
  await assert.rejects(getUserPosts(KNOWN_ID), (err) => {
    assert.ok(err instanceof ApiError);
    assert.equal(err.status, 0);
    return true;
  });
});

test('getUserPosts: id is URL-encoded in the path', async () => {
  globalThis.fetch = async (url) => {
    calls.push({ url });
    return reply(200, okEnvelope({ data: [], next_cursor: null, has_more: false }));
  };

  await getUserPosts('a/b c?d');

  assert.equal(
    calls[0].url,
    'http://localhost:8080/api/v1/users/a%2Fb%20c%3Fd/posts',
  );
});

test('ratings API: public bare list and summary use anonymous no-store requests', async () => {
  const list = [{ id: 'r1', rating_value: 5, comment: null, created_at: '2026-01-01T00:00:00Z', reviewer_username: 'buyer', reviewer_avatar: null }];
  const summary = { total_ratings: 1, average_rating: 5, one_star_count: 0, two_star_count: 0, three_star_count: 0, four_star_count: 0, five_star_count: 1 };
  globalThis.fetch = async (url, init) => { calls.push({ url, init }); return reply(200, okEnvelope(url.endsWith('/summary') ? summary : list)); };
  assert.deepEqual(await getUserRatings(KNOWN_ID, { limit: 20 }), list);
  assert.deepEqual(await getUserRatingSummary(KNOWN_ID), summary);
  assert.equal(calls[0].url, `http://localhost:8080/api/v1/users/${KNOWN_ID}/ratings?limit=20`);
  assert.equal(calls[1].url, `http://localhost:8080/api/v1/users/${KNOWN_ID}/ratings/summary`);
  for (const call of calls) { assert.equal(call.init.cache, 'no-store'); assert.equal(call.init.headers.Accept, 'application/json'); assert.equal(call.init.headers.Authorization, undefined); }
});

test('ratings API: empty list is valid and malformed/http/network failures reject', async () => {
  globalThis.fetch = async () => reply(200, okEnvelope([]));
  assert.deepEqual(await getUserRatings(KNOWN_ID), []);
  globalThis.fetch = async () => reply(200, { success: false });
  await assert.rejects(getUserRatingSummary(KNOWN_ID), (err) => err instanceof ApiError);
  globalThis.fetch = async () => reply(500, { success: false });
  await assert.rejects(getUserRatings(KNOWN_ID), (err) => err instanceof ApiError && err.status === 500);
  globalThis.fetch = async () => { throw new TypeError('failed'); };
  await assert.rejects(getUserRatingSummary(KNOWN_ID), (err) => err instanceof ApiError && err.status === 0);
});

// ── Lifecycle coarsening (fail-closed) ──────────────────────────────────────

test('lifecycle: active -> active', () => {
  assert.equal(parsePublicLifecycle('active'), 'active');
  assert.equal(parsePublicLifecycle('ACTIVE'), 'active');
});

test('lifecycle: removed vocabulary -> removed', () => {
  for (const raw of ['removed', 'deleted', 'banned']) {
    assert.equal(parsePublicLifecycle(raw), 'removed', `${raw} -> removed`);
  }
});

test('lifecycle: unavailable/unknown/null -> unavailable (fail closed)', () => {
  for (const raw of ['unavailable', 'suspended', 'degraded', 'restricted', 'weird', '', null, undefined]) {
    assert.equal(parsePublicLifecycle(raw), 'unavailable', `${String(raw)} -> unavailable`);
  }
});

test('lifecycle: redaction labels; active has none', () => {
  assert.equal(lifecycleRedactionLabel('removed'), 'Pengguna dihapus');
  assert.equal(lifecycleRedactionLabel('unavailable'), 'Pengguna tidak tersedia');
  assert.equal(lifecycleRedactionLabel('active'), null);
});

// ── Identity pairing + degradation ──────────────────────────────────────────

test('identity: store name primary, @handle secondary for a seller', () => {
  const identity = resolveProfileIdentity({
    id: KNOWN_ID,
    username: 'alice',
    store_name: 'Koi Farm',
    identity: { id: KNOWN_ID, lifecycle: 'active' },
  });
  assert.equal(identity.degraded, false);
  assert.equal(identity.primary, 'Koi Farm');
  assert.equal(identity.secondary, '@alice');
});

test('identity: handle-only when the user has no store', () => {
  const identity = resolveProfileIdentity({
    id: KNOWN_ID,
    username: 'alice',
    store_name: '',
    identity: { id: KNOWN_ID, lifecycle: 'active' },
  });
  assert.equal(identity.primary, '@alice');
  assert.equal(identity.secondary, null);
});

test('identity: degraded profile renders the redaction label, never the username', () => {
  const identity = resolveProfileIdentity({
    id: KNOWN_ID,
    username: 'secret_user',
    store_name: 'Secret Farm',
    identity: { id: KNOWN_ID, lifecycle: 'unavailable' },
  });
  assert.equal(identity.degraded, true);
  assert.equal(identity.primary, 'Pengguna tidak tersedia');
  assert.equal(identity.secondary, null);
  assert.ok(!JSON.stringify(identity).includes('secret_user'));
});
