// S-4 Tahap 2 — dynamic sitemap collection over anonymous public endpoints.
//
// Proves against the REAL production server (`next start`) that the sitemap:
//   - walks the full feed cursor (multi-page, limit 50) into /post/:id URLs
//   - walks the full for-sale catalog (page/limit 100, total/has_more) into
//     /for-sale/:id URLs
//   - walks the auction browse (cursor, limit 50) admitting ONLY scheduled
//     and active phases
//   - terminates on repeating cursors, deduplicates overlapping windows,
//     and never emits search / profiles / terminal URLs / lastmod
//   - fail-closes to a valid empty sitemap when any source errors
//   - stays empty when ROBOTS_INDEXING_ENABLED is not 'true'
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a prior
// `npm run build`.
//
// Run: npm run build && node --test --test-concurrency=1 test/dynamic-sitemap.integration.test.mjs

import { test } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const STATICS = [
  'https://hishumi.com/',
  'https://hishumi.com/post',
  'https://hishumi.com/for-sale',
  'https://hishumi.com/auction',
  'https://hishumi.com/support',
  'https://hishumi.com/terms',
  'https://hishumi.com/privacy',
  'https://hishumi.com/buyer-policy',
  'https://hishumi.com/seller-policy',
  'https://hishumi.com/auction-rules',
];

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.on('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const { port } = srv.address();
      srv.close(() => resolve(port));
    });
  });
}

function json(res, status, body) {
  res.writeHead(status, { 'content-type': 'application/json' });
  res.end(JSON.stringify(body));
}

const ok = (data) => ({ success: true, data });

async function bootPair(stubHandler, webEnv) {
  const api = http.createServer(stubHandler);
  await new Promise((r) => api.listen(0, '127.0.0.1', r));

  const webPort = await freePort();
  const base = `http://127.0.0.1:${webPort}`;
  const nextBin = path.join(APP_DIR, 'node_modules', 'next', 'dist', 'bin', 'next');
  const env = {
    ...process.env,
    PORT: String(webPort),
    API_BASE_URL: `http://127.0.0.1:${api.address().port}`,
    NEXT_PUBLIC_SITE_URL: 'https://hishumi.com',
    ...webEnv,
  };
  const proc = spawn(process.execPath, [nextBin, 'start', '-p', String(webPort)], {
    cwd: APP_DIR,
    env,
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  const deadline = Date.now() + 30000;
  for (;;) {
    try {
      const res = await fetch(base, { redirect: 'manual' });
      if (res.status) break;
    } catch {
      /* not up yet */
    }
    if (Date.now() > deadline) {
      proc.kill();
      await new Promise((r) => api.close(r));
      throw new Error('web server did not become ready in time');
    }
    await delay(300);
  }

  return {
    base,
    async close() {
      proc.kill();
      await new Promise((r) => api.close(r));
    },
  };
}

async function getSitemap(base) {
  const res = await fetch(`${base}/sitemap.xml`, { redirect: 'manual' });
  return { status: res.status, contentType: res.headers.get('content-type') ?? '', text: await res.text() };
}

function locs(xml) {
  return [...xml.matchAll(/<loc>([^<]+)<\/loc>/g)].map((m) => m[1]);
}

const seenLimits = [];
function trackLimit(url) {
  seenLimits.push(`${url.pathname}:${url.searchParams.get('limit')}`);
}

// ---- Stub A: clean multi-page sources ------------------------------------
function stubClean(req, res) {
  const url = new URL(req.url, 'http://x');
  trackLimit(url);
  if (url.pathname === '/api/v1/feed') {
    const cursor = url.searchParams.get('cursor');
    if (cursor === null) {
      return json(res, 200, ok({ data: [{ id: 'p1' }, { id: 'p2' }], next_cursor: 'c1', has_more: true }));
    }
    if (cursor === 'c1') {
      return json(res, 200, ok({ data: [{ id: 'p3' }], next_cursor: 'c2', has_more: true }));
    }
    if (cursor === 'c2') {
      return json(res, 200, ok({ data: [{ id: 'p4' }], next_cursor: null, has_more: false }));
    }
    return json(res, 400, { success: false });
  }
  if (url.pathname === '/api/v1/for-sale') {
    const page = url.searchParams.get('page');
    if (page === '1') {
      return json(res, 200, ok({ for_sales: [{ id: 'f1' }, { id: 'f2' }], page: 1, limit: 100, total: 3, has_more: true }));
    }
    if (page === '2') {
      return json(res, 200, ok({ for_sales: [{ id: 'f3' }], page: 2, limit: 100, total: 3, has_more: false }));
    }
    return json(res, 400, { success: false });
  }
  if (url.pathname === '/api/v1/auctions') {
    const cursor = url.searchParams.get('cursor');
    if (cursor === null) {
      return json(res, 200, ok({
        data: [{ id: 'aSched', status: 'scheduled' }, { id: 'aEnd', status: 'ended' }],
        next_cursor: 'k1', has_more: true,
      }));
    }
    if (cursor === 'k1') {
      return json(res, 200, ok({
        data: [
          { id: 'aAct', status: 'active' },
          { id: 'aCan', status: 'cancelled' },
          { id: 'aWait', status: 'waiting_settlement' },
        ],
        next_cursor: '', has_more: false,
      }));
    }
    return json(res, 400, { success: false });
  }
  return json(res, 404, { success: false });
}

// ---- Stub B: pathological pagination (repeating cursors, duplicate ids) ---
function stubPathological(req, res) {
  const url = new URL(req.url, 'http://x');
  if (url.pathname === '/api/v1/feed') {
    return json(res, 200, ok({ data: [{ id: 'q1' }, { id: 'q2' }], next_cursor: 'same', has_more: true }));
  }
  if (url.pathname === '/api/v1/for-sale') {
    const page = url.searchParams.get('page');
    if (page === '1') {
      return json(res, 200, ok({ for_sales: [{ id: 'g1' }, { id: 'g1' }], page: 1, limit: 100, total: 9, has_more: true }));
    }
    return json(res, 200, ok({ for_sales: [{ id: 'g1' }], page: 2, limit: 100, total: 9, has_more: false }));
  }
  if (url.pathname === '/api/v1/auctions') {
    return json(res, 200, ok({
      data: [
        { id: 'm1', status: 'scheduled' },
        { id: 'm1', status: 'scheduled' },
        { id: 'm2', status: 'ended' },
        { id: 'm3', status: 'cancelled' },
        { id: 'm4', status: 'waiting_settlement' },
        { id: 'mAct', status: 'active' },
      ],
      next_cursor: 'same', has_more: true,
    }));
  }
  return json(res, 404, { success: false });
}

// ---- Stub C: one source hard-fails ----------------------------------------
function stubOneFailure(req, res) {
  const url = new URL(req.url, 'http://x');
  if (url.pathname === '/api/v1/feed') {
    return json(res, 200, ok({ data: [{ id: 'p1' }], next_cursor: null, has_more: false }));
  }
  if (url.pathname === '/api/v1/for-sale') {
    return json(res, 200, ok({ for_sales: [{ id: 'f1' }], page: 1, limit: 100, total: 1, has_more: false }));
  }
  if (url.pathname === '/api/v1/auctions') {
    return json(res, 500, { success: false, error: { code: 'INTERNAL' } });
  }
  return json(res, 404, { success: false });
}

test('sitemap walks every page and admits exactly the indexable set', async () => {
  seenLimits.length = 0;
  const pair = await bootPair(stubClean, { ROBOTS_INDEXING_ENABLED: 'true' });
  try {
    const { status, contentType, text } = await getSitemap(pair.base);
    assert.equal(status, 200);
    assert.match(contentType, /xml/);
    assert.deepEqual(locs(text), [
      ...STATICS,
      'https://hishumi.com/post/p1',
      'https://hishumi.com/post/p2',
      'https://hishumi.com/post/p3',
      'https://hishumi.com/post/p4',
      'https://hishumi.com/for-sale/f1',
      'https://hishumi.com/for-sale/f2',
      'https://hishumi.com/for-sale/f3',
      'https://hishumi.com/auction/aSched',
      'https://hishumi.com/auction/aAct',
    ]);
    assert.ok(!text.includes('lastmod'), 'no lastmod signal');
    assert.ok(!text.includes('/search'), 'no search URL');
    assert.ok(!text.includes('/profile/'), 'no profile URL');
    assert.ok(!text.includes('aEnd') && !text.includes('aCan') && !text.includes('aWait'), 'no terminal auction URL');
    assert.ok(seenLimits.includes('/api/v1/feed:50'), 'feed walk uses the max limit');
    assert.ok(seenLimits.includes('/api/v1/for-sale:100'), 'catalog walk uses the max limit');
    assert.ok(seenLimits.includes('/api/v1/auctions:50'), 'auction walk uses the max limit');
  } finally {
    await pair.close();
  }
});

test('sitemap terminates on repeating cursors and deduplicates', async () => {
  const pair = await bootPair(stubPathological, { ROBOTS_INDEXING_ENABLED: 'true' });
  try {
    const { status, text } = await getSitemap(pair.base);
    assert.equal(status, 200);
    const found = locs(text);
    assert.deepEqual(found, [
      ...STATICS,
      'https://hishumi.com/post/q1',
      'https://hishumi.com/post/q2',
      'https://hishumi.com/for-sale/g1',
      'https://hishumi.com/auction/m1',
      'https://hishumi.com/auction/mAct',
    ]);
    assert.equal(new Set(found).size, found.length, 'no duplicate URLs');
    assert.ok(!text.includes('m2') && !text.includes('m3') && !text.includes('m4'), 'terminal phases excluded');
  } finally {
    await pair.close();
  }
});

test('sitemap fail-closes to a valid empty sitemap when a source errors', async () => {
  const pair = await bootPair(stubOneFailure, { ROBOTS_INDEXING_ENABLED: 'true' });
  try {
    const { status, contentType, text } = await getSitemap(pair.base);
    assert.equal(status, 200);
    assert.match(contentType, /xml/);
    assert.deepEqual(locs(text), [], 'no partial sitemap is published as complete');
    assert.ok(text.includes('<urlset'), 'still a valid urlset document');
  } finally {
    await pair.close();
  }
});

test('sitemap stays empty when the flag is explicitly false', async () => {
  const pair = await bootPair(stubClean, { ROBOTS_INDEXING_ENABLED: 'false' });
  try {
    const { status, text } = await getSitemap(pair.base);
    assert.equal(status, 200);
    assert.deepEqual(locs(text), []);
  } finally {
    await pair.close();
  }
});
