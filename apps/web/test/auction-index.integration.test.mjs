// Auction index (/auction) — HTTP behavior against the REAL production server.
// Proves: catalog renders from GET /api/v1/auctions (limit 20) with ONLY
// contract-eligible rows (scheduled + active — the public discovery contract
// never returns ended/sold rows); cards link to /auction/[id]; seller links
// to /profile/[seller_id]; price/status follow the wire + deriveAuctionOutcome;
// cursor passthrough is opaque; terminal windows (next_cursor:"") show no next
// control; 400 cursor -> honest note; 5xx -> failure (never empty); header
// links Lelang; no active transaction CTA; single banner.
//
// SOLD presentation (ended + settlement_method -> sold label, no winner id
// needed) is covered at unit level in auction-api.test.mjs — never via a sold
// row served on this discovery route.
//
// Run: npm run build && node --test --test-concurrency=1 test/auction-index.integration.test.mjs

import { test, before, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const ACTIVE_ID = '11111111-1111-1111-1111-111111111111';
const ACTIVE2_ID = '44444444-4444-4444-4444-444444444444';
const SCHED_ID = '33333333-3333-3333-3333-333333333333';
const SELLER_ID = '55555555-5555-5555-5555-555555555555';
// Realistic opaque cursor: backend emits the last item's created_at (RFC3339).
const CURSOR_2 = '2026-09-01T10:00:00.123456789Z';

const ACTIVE_ITEM = {
  id: ACTIVE_ID,
  seller_id: SELLER_ID,
  product_id: ACTIVE_ID,
  title: 'Lelang Kohaku Meriah',
  description: 'Fixture',
  start_price: 1000000,
  bid_increment: 50000,
  buy_now_price: 5000000,
  start_at: '2026-08-30T10:00:00Z',
  end_at: '2026-12-01T10:00:00Z',
  current_bid: 2000000,
  current_winner_id: null,
  settlement_method: null,
  status: 'active',
  lifecycle: 'active',
  seller_status: null,
  created_at: '2026-09-01T10:00:00Z',
  updated_at: '2026-09-01T10:00:00Z',
  seller_username: 'farmseller',
  seller_farm_name: 'Koi Farm',
  seller_avatar_url: '',
  media: [],
  media_urls: [],
  auction: {
    id: ACTIVE_ID,
    title: 'Lelang Kohaku Meriah',
    thumbnail_url: 'https://cdn.example.com/au.jpg',
    current_bid: 2000000,
    buy_now_price: 5000000,
    end_at: '2026-12-01T10:00:00Z',
    lifecycle: 'active',
    seller: { user: { id: SELLER_ID, username: 'farmseller', avatar_url: 'https://cdn.example/personal.jpg', lifecycle: 'active' }, farm_name: 'Koi Farm', store_image_url: 'https://cdn.example/store.jpg', lifecycle: 'active' },
  },
  bid_count: 3,
};

// Second eligible window-1 row: active with bids. The public discovery
// contract admits only scheduled + active rows — ended/sold rows must never
// be served here (SOLD presentation is covered by deriveAuctionOutcome unit
// tests in auction-api.test.mjs).
const ACTIVE2_ITEM = {
  id: ACTIVE2_ID,
  seller_id: SELLER_ID,
  product_id: ACTIVE2_ID,
  title: 'Lelang Kohaku Semarak',
  description: 'Fixture',
  start_price: 1500000,
  bid_increment: 50000,
  buy_now_price: null,
  start_at: '2026-08-30T10:00:00Z',
  end_at: '2026-12-02T10:00:00Z',
  current_bid: 2500000,
  current_winner_id: null,
  settlement_method: null,
  status: 'active',
  lifecycle: 'active',
  seller_status: null,
  created_at: '2026-09-01T09:00:00Z',
  updated_at: '2026-09-01T09:00:00Z',
  seller_username: 'farmseller',
  seller_farm_name: 'Koi Farm',
  seller_avatar_url: '',
  media: [],
  media_urls: [],
  auction: {
    id: ACTIVE2_ID,
    title: 'Lelang Kohaku Semarak',
    thumbnail_url: 'https://cdn.example.com/au2.jpg',
    current_bid: 2500000,
    buy_now_price: null,
    end_at: '2026-12-02T10:00:00Z',
    lifecycle: 'active',
    seller: null,
  },
  bid_count: 5,
};

const SCHED_ITEM = {
  id: SCHED_ID,
  seller_id: SELLER_ID,
  product_id: SCHED_ID,
  title: 'Lelang Sanke Terjadwal',
  description: 'Fixture',
  start_price: 500000,
  bid_increment: 25000,
  buy_now_price: null,
  start_at: '2026-12-10T10:00:00Z',
  end_at: '2026-12-20T10:00:00Z',
  current_bid: null,
  current_winner_id: null,
  settlement_method: null,
  status: 'scheduled',
  lifecycle: 'active',
  seller_status: null,
  created_at: '2026-09-02T10:00:00Z',
  updated_at: '2026-09-02T10:00:00Z',
  seller_username: 'farmseller',
  seller_farm_name: 'Koi Farm',
  seller_avatar_url: '',
  media: [],
  media_urls: [],
  auction: {
    id: SCHED_ID,
    title: 'Lelang Sanke Terjadwal',
    thumbnail_url: null,
    current_bid: null,
    buy_now_price: null,
    end_at: '2026-12-20T10:00:00Z',
    lifecycle: 'active',
    seller: null,
  },
  bid_count: 0,
};

const state = {
  api: null,
  web: null,
  webBase: '',
  requests: [],
  fail: false,
  empty: false,
};

function resetState() {
  state.requests = [];
  state.fail = false;
  state.empty = false;
}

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

before(async () => {
  const buildId = path.join(APP_DIR, '.next', 'BUILD_ID');
  try {
    await import('node:fs').then((fs) => fs.promises.access(buildId));
  } catch {
    throw new Error('Missing .next/BUILD_ID — run `npm run build` before `npm test`.');
  }

  state.api = http.createServer((req, res) => {
    state.requests.push(req.url);
    const url = new URL(req.url, 'http://x');
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };

    if (url.pathname === '/api/v1/auctions') {
      if (state.fail) return json(500, { success: false, error: { code: 'INTERNAL' } });
      if (state.empty) {
        return json(200, { success: true, data: { data: [], next_cursor: '', has_more: false } });
      }
      const cursor = url.searchParams.get('cursor');
      if (cursor === null) {
        return json(200, {
          success: true,
          data: { data: [ACTIVE_ITEM, ACTIVE2_ITEM], next_cursor: CURSOR_2, has_more: true },
        });
      }
      if (cursor === CURSOR_2) {
        // Terminal window exactly as the backend emits it: empty-string cursor.
        return json(200, {
          success: true,
          data: { data: [SCHED_ITEM], next_cursor: '', has_more: false },
        });
      }
      return json(400, { success: false, error: { code: 'INVALID_CURSOR' } });
    }

    return json(404, { success: false, error: { code: 'NOT_FOUND' } });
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

beforeEach(() => resetState());

async function get(pathname) {
  const res = await fetch(`${state.webBase}${pathname}`, { redirect: 'manual' });
  const html = await res.text();
  return { status: res.status, html };
}

/** Visible text only: scripts/styles dropped, all tags stripped. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ');
}

// ── Catalog rendering ───────────────────────────────────────────────────────

test('Auction index -> 200 with auction cards from the stub API', async () => {
  const { status, html } = await get('/auction');
  assert.equal(status, 200);
  assert.match(html, /Lelang Kohaku Meriah/);
  assert.match(html, /Lelang Kohaku Semarak/);
  assert.match(html, /2\.000\.000/, 'current bid renders from the wire');
  assert.match(html, /Koi Farm/, 'seller identity renders');
});

test('Auction index does not render seller avatars from the nested seller projection', async () => {
  const { html } = await get('/auction');
  assert.ok(!html.includes('https://cdn.example/store.jpg'));
  assert.ok(!html.includes('https://cdn.example/personal.jpg'));
});

test('cards link to /auction/[id] and sellers to /profile/[seller_id]', async () => {
  const { html } = await get('/auction');
  assert.ok(html.includes(`href="/auction/${ACTIVE_ID}"`), 'card links to its detail');
  assert.ok(html.includes(`href="/auction/${ACTIVE2_ID}"`), 'second card links to its detail');
  assert.ok(
    html.includes(`href="/profile/${SELLER_ID}"`),
    'seller name links to /profile/{seller_id}',
  );
  assert.ok(!visibleText(html).includes(SELLER_ID), 'raw seller UUID is a key, never text');
});

test('price and status follow the wire and the outcome authority', async () => {
  const { html } = await get('/auction');
  const text = visibleText(html);
  assert.match(text, /Berlangsung/, 'active status badge from deriveAuctionOutcome');
  assert.match(text, /Mulai Rp 1\.000\.000/, 'no-bid card falls back to start price');
  assert.match(text, /3 bid/, 'bid count renders from the wire');
});

// SOLD presentation is NOT a discovery assertion: the public contract never
// serves ended rows here. `deriveAuctionOutcome` sold mapping (ended +
// bid_win/buy_now -> sold, no winner id needed) is unit-tested in
// auction-api.test.mjs.

test('only the canonical list endpoint is requested (limit 20, no status/seller filter)', async () => {
  await get('/auction');
  const apiCalls = state.requests.filter((u) => u.startsWith('/api/v1/'));
  assert.equal(apiCalls.length, 1);
  const url = new URL(apiCalls[0], 'http://x');
  assert.equal(url.pathname, '/api/v1/auctions');
  assert.deepEqual([...url.searchParams.keys()], ['limit']);
  assert.equal(url.searchParams.get('limit'), '20');
});

// ── Cursor pagination ───────────────────────────────────────────────────────

test('wire cursor passes through the next link opaquely (standard encoding)', async () => {
  const { html } = await get('/auction');
  const expected = `/auction?cursor=${encodeURIComponent(CURSOR_2)}`;
  assert.ok(html.includes(`href="${expected}"`), 'next link carries the opaque cursor encoded');
  const withCursor = state.requests.filter((u) => {
    if (!u.startsWith('/api/v1/auctions')) return false;
    return new URL(u, 'http://x').searchParams.has('cursor');
  });
  assert.equal(withCursor.length, 0, 'first window sends no cursor');
});

test('following the cursor renders the next window with no further next control', async () => {
  const { status, html } = await get('/auction?cursor=' + encodeURIComponent(CURSOR_2));
  assert.equal(status, 200);
  assert.match(visibleText(html), /Lelang Sanke Terjadwal/);
  assert.match(visibleText(html), /Terjadwal/, 'scheduled badge from the outcome authority');
  assert.ok(html.includes('href="/auction"'), 'a way back to the first window exists');
  assert.doesNotMatch(
    html,
    /href="\/auction\?cursor=/,
    'empty-string terminal cursor claims no next page',
  );
  const apiCalls = state.requests.filter((u) => u.startsWith('/api/v1/auctions'));
  assert.equal(apiCalls.length, 1);
  const sent = new URL(apiCalls[0], 'http://x').searchParams.get('cursor');
  assert.equal(sent, CURSOR_2, 'the opaque cursor arrives at the API unmodified');
});

// ── Failure vs empty ────────────────────────────────────────────────────────

test('invalid cursor -> honest invalid-link note with a way back', async () => {
  const { status, html } = await get('/auction?cursor=nope');
  assert.equal(status, 200);
  assert.match(visibleText(html), /Tautan halaman tidak valid/);
  assert.ok(html.includes('href="/auction"'), 'a way back to the catalog exists');
  assert.doesNotMatch(
    visibleText(html),
    /Belum ada lelang/,
    'an invalid cursor is not an empty catalog',
  );
});

test('API failure -> failure state, never an empty catalog', async () => {
  state.fail = true;
  const { status, html } = await get('/auction');
  assert.equal(status, 500, 'an upstream failure reads as a failure');
  const title = (html.match(/<title>([^<]*)<\/title>/) ?? [])[1] ?? '';
  assert.match(title, /Gagal memuat lelang/);
  assert.doesNotMatch(visibleText(html), /Belum ada lelang/, 'a failure is not an empty list');
});

test('empty catalog -> 200 with the honest empty state and no item links', async () => {
  state.empty = true;
  const { status, html } = await get('/auction');
  assert.equal(status, 200);
  assert.match(visibleText(html), /Belum ada lelang/);
  assert.ok(!html.includes('href="/auction/'), 'no item is invented');
  assert.doesNotMatch(html, /href="\/auction\?cursor=/, 'no pagination control on empty');
});

// ── Header, read-only boundary, banner ──────────────────────────────────────

test('header links Lelang without changing the other links', async () => {
  const { html } = await get('/auction');
  assert.ok(html.includes('href="/auction"'), 'header links to the Auction index');
  assert.match(html, />Lelang</, 'the header link text is Lelang');
  assert.ok(html.includes('href="/for-sale"'), 'For Sale link intact');
  assert.ok(html.includes('href="/post"'), 'Post link intact');
  assert.ok(html.includes('href="/search"'), 'Cari link intact');
});

test('no form or active transaction CTA on the index', async () => {
  const { html } = await get('/auction');
  assert.doesNotMatch(html, /<form/i, 'the web never posts a mutation');
  assert.doesNotMatch(html, /type="submit"/i, 'no submit control');
  assert.ok(!html.includes('>Pasang Bid<'), 'no Bid button on the index');
  assert.ok(!html.includes('>Beli Sekarang<'), 'no Buy Now button on the index');
});

test('shared banner appears exactly once (no duplicate promo)', async () => {
  const { html } = await get('/auction');
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one shared banner per page');
  assert.match(
    html,
    /<button[^>]*disabled[^>]*>\s*Buka aplikasi HiShumi\s*<\/button>/,
    'banner promo button stays disabled',
  );
});
