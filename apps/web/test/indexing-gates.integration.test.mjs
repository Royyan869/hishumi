// S-4 Tahap 1 — status indexing gates for For Sale and Auction detail pages,
// plus regression for Post / Profile / Search policy rows.
//
// Proves against the REAL production server (`next start`) that:
//   For Sale: active -> indexable; sold / withdrawn -> noindex,follow + HTTP 200;
//     deferred / unknown -> existing 404; upstream 500 -> existing 500 behavior.
//   Auction: scheduled / active -> indexable; waiting_settlement / ended /
//     cancelled -> noindex,follow + HTTP 200; unknown -> 404; 500 -> 500.
//   Regression: caption-less active post -> indexable; unknown post -> 404;
//     active profile -> indexable; degraded profile -> noindex + neutral;
//     /search -> noindex.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a prior
// `npm run build`.
//
// Run: npm run build && node --test --test-concurrency=1 test/indexing-gates.integration.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

const SALE_ACTIVE = '11111111-1111-1111-1111-111111111111';
const SALE_SOLD = '22222222-2222-2222-2222-222222222222';
const SALE_WITHDRAWN = '33333333-3333-3333-3333-333333333333';
const SALE_DEFERRED = '44444444-4444-4444-4444-444444444444';
const SALE_FAIL = '55555555-5555-5555-5555-555555555555';
const SALE_UNKNOWN = '99999999-9999-9999-9999-999999999999';

const AUC_SCHEDULED = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa';
const AUC_ACTIVE = 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb';
const AUC_WAITING = 'cccccccc-cccc-cccc-cccc-cccccccccccc';
const AUC_ENDED = 'dddddddd-dddd-dddd-dddd-dddddddddddd';
const AUC_CANCELLED = 'eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee';
const AUC_FAIL = 'ffffffff-ffff-ffff-ffff-ffffffffffff';
const AUC_UNKNOWN = '99999999-9999-9999-9999-999999999998';

const POST_BARE = '10000000-0000-4000-8000-000000000000';
const POST_UNKNOWN = '99999999-9999-9999-9999-999999999997';

const PROFILE_ACTIVE = '20000000-0000-4000-8000-000000000000';
const PROFILE_DEGRADED = '30000000-0000-4000-8000-000000000000';

function saleBody(id, status) {
  return {
    id,
    seller_id: 'dddddddd-dddd-dddd-dddd-dddddddddddd',
    title: `Produk ${status} ${id.slice(0, 8)}`,
    description: `Deskripsi ${status}.`,
    media: [],
    variety: 'Kohaku',
    price: 1500000,
    quantity: status === 'active' ? 1 : 0,
    visibility: 'public',
    status,
    lifecycle: status,
    created_at: iso(-86400000),
    updated_at: iso(-3600 * 1000),
    for_sale: { thumbnail: null },
    public_origin_line: '',
  };
}

const SALES = {
  [SALE_ACTIVE]: saleBody(SALE_ACTIVE, 'active'),
  // Wire coarsening: withdrawn surfaces as `unavailable`.
  [SALE_SOLD]: saleBody(SALE_SOLD, 'sold'),
  [SALE_WITHDRAWN]: saleBody(SALE_WITHDRAWN, 'unavailable'),
};

function auctionBody(id, status) {
  return {
    id,
    seller_id: 'dddddddd-dddd-dddd-dddd-dddddddddddd',
    title: `Lelang ${status} ${id.slice(0, 8)}`,
    description: `Deskripsi ${status}.`,
    start_price: 1000000,
    start_at: iso(-3600 * 1000),
    end_at: iso(3600 * 1000),
    status,
    lifecycle: status === 'active' ? 'active' : 'unavailable',
    created_at: iso(-7200 * 1000),
    updated_at: iso(0),
    media: [],
    auction: { thumbnail_url: null },
    public_origin_line: '',
    bid_count: 0,
  };
}

const AUCTIONS = {
  [AUC_SCHEDULED]: auctionBody(AUC_SCHEDULED, 'scheduled'),
  [AUC_ACTIVE]: auctionBody(AUC_ACTIVE, 'active'),
  [AUC_WAITING]: auctionBody(AUC_WAITING, 'waiting_settlement'),
  [AUC_ENDED]: auctionBody(AUC_ENDED, 'ended'),
  [AUC_CANCELLED]: auctionBody(AUC_CANCELLED, 'cancelled'),
};

function profileBody(id, degraded) {
  return {
    id,
    username: degraded ? 'secret_user' : 'alice',
    followers_count: 0,
    following_count: 0,
    is_seller: false,
    roles: ['buyer'],
    created_at: iso(-86400000),
    identity: {
      id,
      username: degraded ? 'secret_user' : 'alice',
      avatar_url: null,
      lifecycle: degraded ? 'unavailable' : 'active',
    },
    bio: degraded ? 'rahasia' : 'Halo, saya alice.',
    avatar_url: null,
    cover_photo_url: null,
  };
}

const state = { api: null, web: null, webBase: '' };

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

before(async () => {
  const buildId = path.join(APP_DIR, '.next', 'BUILD_ID');
  try {
    await import('node:fs').then((fs) => fs.promises.access(buildId));
  } catch {
    throw new Error('Missing .next/BUILD_ID — run `npm run build` before `npm test`.');
  }

  state.api = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://x');
    const seg = url.pathname.split('/').filter(Boolean);
    const last = seg[seg.length - 1];
    if (last === 'comments') return json(res, 200, { success: true, data: { comments: [], limit: 20 } });
    if (last === 'bids') {
      return json(res, 200, { success: true, data: { auction_id: seg[seg.length - 2], bids: [], count: 0, total: 0 } });
    }
    if (seg.includes('users') && seg.includes('posts')) {
      return json(res, 200, { success: true, data: { data: [], next_cursor: null, has_more: false } });
    }
    if (url.pathname.includes('/ratings')) return json(res, 500, { success: false });
    if (seg[0] === 'api' && seg[1] === 'v1' && seg[2] === 'posts') {
      if (seg[3] === POST_BARE) {
        return json(res, 200, {
          success: true,
          data: {
            id: POST_BARE,
            author_id: PROFILE_ACTIVE,
            caption: null,
            media: [],
            visibility: 'public',
            status: 'active',
            lifecycle: 'active',
            created_at: iso(-86400000),
            updated_at: iso(-86400000),
            engagement: { likeCount: 0, commentCount: 0 },
            card: {
              id: POST_BARE, type: 'post', caption: null, lifecycle: 'active', created_at: iso(-86400000),
              author: { id: PROFILE_ACTIVE, username: 'alice', avatar_url: null, lifecycle: 'active' },
            },
          },
        });
      }
      return json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    if (seg[0] === 'api' && seg[1] === 'v1' && seg[2] === 'for-sale') {
      if (seg[3] === SALE_FAIL) return json(res, 500, { success: false, error: { code: 'INTERNAL' } });
      const item = SALES[seg[3]];
      return item
        ? json(res, 200, { success: true, data: item })
        : json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    if (seg[0] === 'api' && seg[1] === 'v1' && seg[2] === 'auctions') {
      if (seg[3] === AUC_FAIL) return json(res, 500, { success: false, error: { code: 'INTERNAL' } });
      const item = AUCTIONS[seg[3]];
      return item
        ? json(res, 200, { success: true, data: item })
        : json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    if (seg[0] === 'api' && seg[1] === 'v1' && seg[2] === 'users') {
      if (seg[3] === PROFILE_ACTIVE) return json(res, 200, { success: true, data: profileBody(PROFILE_ACTIVE, false) });
      if (seg[3] === PROFILE_DEGRADED) return json(res, 200, { success: true, data: profileBody(PROFILE_DEGRADED, true) });
      return json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    return json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
  });
  await new Promise((r) => state.api.listen(0, '127.0.0.1', r));

  const webPort = await freePort();
  state.webBase = `http://127.0.0.1:${webPort}`;
  const nextBin = path.join(APP_DIR, 'node_modules', 'next', 'dist', 'bin', 'next');
  state.web = spawn(process.execPath, [nextBin, 'start', '-p', String(webPort)], {
    cwd: APP_DIR,
    env: {
      ...process.env,
      PORT: String(webPort),
      API_BASE_URL: `http://127.0.0.1:${state.api.address().port}`,
      NEXT_PUBLIC_SITE_URL: 'https://hishumi.com',
      ROBOTS_INDEXING_ENABLED: 'true',
    },
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  const deadline = Date.now() + 30000;
  for (;;) {
    try {
      const res = await fetch(state.webBase, { redirect: 'manual' });
      if (res.status) break;
    } catch {
      /* not up yet */
    }
    if (Date.now() > deadline) throw new Error('web server did not become ready in time');
    await delay(300);
  }
});

after(async () => {
  if (state.web) state.web.kill();
  if (state.api) await new Promise((r) => state.api.close(r));
});

async function get(pathname) {
  const res = await fetch(`${state.webBase}${pathname}`, { redirect: 'manual' });
  return { status: res.status, html: await res.text() };
}

function headOf(html) {
  const end = html.indexOf('</head>');
  assert.ok(end > 0, 'response has a <head>');
  return html.slice(0, end);
}

function robotsOf(head) {
  return head.match(/<meta[^>]*name="robots"[^>]*content="([^"]*)"[^>]*>/)?.[1] ?? null;
}

test('for-sale active is indexable', async () => {
  const { status, html } = await get(`/for-sale/${SALE_ACTIVE}`);
  assert.equal(status, 200);
  assert.equal(robotsOf(headOf(html)), null);
});

test('for-sale sold and withdrawn are noindex,follow but stay HTTP 200', async () => {
  for (const id of [SALE_SOLD, SALE_WITHDRAWN]) {
    const { status, html } = await get(`/for-sale/${id}`);
    assert.equal(status, 200, `${id} stays 200`);
    assert.equal(robotsOf(headOf(html)), 'noindex, follow', `${id} is noindex,follow`);
  }
});

test('for-sale deferred and unknown keep the existing 404', async () => {
  for (const id of [SALE_DEFERRED, SALE_UNKNOWN]) {
    const { status } = await get(`/for-sale/${id}`);
    assert.equal(status, 404, `${id} is 404`);
  }
});

test('for-sale upstream failure keeps the existing 500 behavior', async () => {
  const { status } = await get(`/for-sale/${SALE_FAIL}`);
  assert.equal(status, 500);
});

test('auction scheduled and active are indexable', async () => {
  for (const id of [AUC_SCHEDULED, AUC_ACTIVE]) {
    const { status, html } = await get(`/auction/${id}`);
    assert.equal(status, 200, `${id} is 200`);
    assert.equal(robotsOf(headOf(html)), null, `${id} is indexable`);
  }
});

test('auction waiting_settlement, ended and cancelled are noindex,follow but stay HTTP 200', async () => {
  for (const id of [AUC_WAITING, AUC_ENDED, AUC_CANCELLED]) {
    const { status, html } = await get(`/auction/${id}`);
    assert.equal(status, 200, `${id} stays 200`);
    assert.equal(robotsOf(headOf(html)), 'noindex, follow', `${id} is noindex,follow`);
  }
});

test('auction unknown keeps the existing 404 and failure keeps 500', async () => {
  assert.equal((await get(`/auction/${AUC_UNKNOWN}`)).status, 404);
  assert.equal((await get(`/auction/${AUC_FAIL}`)).status, 500);
});

test('regression: caption-less active post stays indexable, unknown post stays 404', async () => {
  const bare = await get(`/post/${POST_BARE}`);
  assert.equal(bare.status, 200);
  assert.equal(robotsOf(headOf(bare.html)), null);
  assert.equal((await get(`/post/${POST_UNKNOWN}`)).status, 404);
});

test('regression: active profile indexable, degraded profile noindex with neutral metadata', async () => {
  const active = await get(`/profile/${PROFILE_ACTIVE}`);
  assert.equal(active.status, 200);
  assert.equal(robotsOf(headOf(active.html)), null);

  const degraded = await get(`/profile/${PROFILE_DEGRADED}`);
  assert.equal(degraded.status, 200);
  const head = headOf(degraded.html);
  assert.equal(robotsOf(head), 'noindex, nofollow');
  assert.match(head, /Profil ini tidak tersedia untuk publik/);
  assert.ok(!head.includes('secret_user'), 'degraded username never reaches metadata');
});

test('regression: search stays noindex', async () => {
  const { html } = await get('/search?q=koi');
  assert.equal(robotsOf(headOf(html)), 'noindex, follow');
});
