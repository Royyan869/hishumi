// S6-3 — HTTP status + rendered outcome of /auction/[id].
//
// Proves against the REAL production server that:
//   - a valid public auction id            -> 200 (terminal states too)
//   - an unknown / non-public id           -> 404 with a not-found title
//   - an invalid id                        -> 404
//   - an unreachable upstream API          -> 5xx with a distinct error title
//   - a settled Buy Now (no winner id)     -> rendered as SOLD, not "no winner"
//   - ended without a sale                 -> rendered as no-sale
//   - waiting_settlement                   -> not presented as biddable
//   - the raw winner/bidder UUIDs are never DISPLAYED as identity
//   - the bid history failure is isolated from the entity read (200 + inline note)
//   - no web transaction CTA / form
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a prior
// `npm run build` (the test asserts .next/BUILD_ID exists).
//
// Run: npm run build && npm test

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';
import { formatWibDateTime } from '../src/lib/format.ts';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const ACTIVE_ID = '11111111-1111-1111-1111-111111111111';
const SOLD_BID_ID = '22222222-2222-2222-2222-222222222222';
const SOLD_BUY_NOW_ID = '33333333-3333-3333-3333-333333333333';
const NO_SALE_ID = '44444444-4444-4444-4444-444444444444';
const WAITING_ID = '55555555-5555-5555-5555-555555555555';
const CANCELLED_ID = '66666666-6666-6666-6666-666666666666';
const BIDDED_ID = '77777777-7777-7777-7777-777777777777';
const SCHEDULED_ID = '88888888-8888-8888-8888-888888888888';
const UNKNOWN_ID = '99999999-9999-9999-9999-999999999999';

// Distinctive so a leak is unambiguous.
const WINNER_ID = 'aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee';
const BIDDER_ID = 'bbbbbbbb-cccc-dddd-eeee-ffffffffffff';
const SELLER_ID = '12345678-1234-1234-1234-123456789012';

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

function detailBody(id, overrides = {}) {
  return {
    id,
    seller_id: '12345678-1234-1234-1234-123456789012',
    product_id: id,
    title: 'Fixture Lelang Verifikasi',
    description: 'Deskripsi fixture untuk uji regresi status.',
    start_price: 1000000,
    bid_increment: 50000,
    buy_now_price: 5000000,
    start_at: iso(-3600 * 1000),
    end_at: iso(3600 * 1000),
    current_bid: null,
    current_winner_id: null,
    settlement_method: null,
    status: 'active',
    lifecycle: 'active',
    seller_status: null,
    created_at: iso(-7200 * 1000),
    updated_at: iso(0),
    media: [],
    media_urls: [],
    auction: { seller: { user: { id: SELLER_ID, username: 'fixture_seller', avatar_url: 'https://cdn.example/personal.jpg', lifecycle: 'active' }, farm_name: 'Fixture Farm', store_image_url: 'https://cdn.example/store.jpg', lifecycle: 'active' } },
    variety: 'Kohaku',
    size_cm: 45,
    age_months: 18,
    gender: 'Female',
    breeder: 'Fixture Breeder',
    bloodline: 'Fixture Bloodline',
    certificates: [],
    preparation_time: '1_3_days',
    public_origin_line: '',
    bid_count: 0,
    ...overrides,
  };
}

const DETAILS = {
  [ACTIVE_ID]: detailBody(ACTIVE_ID),
  [SOLD_BID_ID]: detailBody(SOLD_BID_ID, {
    status: 'ended',
    lifecycle: 'unavailable',
    settlement_method: 'bid_win',
    current_bid: 1750000,
    current_winner_id: WINNER_ID,
  }),
  [SOLD_BUY_NOW_ID]: detailBody(SOLD_BUY_NOW_ID, {
    status: 'ended',
    lifecycle: 'unavailable',
    settlement_method: 'buy_now',
    // A settled Buy Now has NO winner id.
    current_winner_id: null,
    buy_now_price: 5000000,
  }),
  [NO_SALE_ID]: detailBody(NO_SALE_ID, { status: 'ended', lifecycle: 'unavailable' }),
  [WAITING_ID]: detailBody(WAITING_ID, { status: 'waiting_settlement', lifecycle: 'unavailable' }),
  [CANCELLED_ID]: detailBody(CANCELLED_ID, { status: 'cancelled', lifecycle: 'unavailable' }),
  // Distinct start/end instants so the countdown's target field is unambiguous.
  [SCHEDULED_ID]: detailBody(SCHEDULED_ID, {
    status: 'scheduled',
    lifecycle: 'active',
    start_at: iso(2 * 24 * 60 * 60 * 1000),
    end_at: iso(5 * 24 * 60 * 60 * 1000),
  }),
  [BIDDED_ID]: detailBody(BIDDED_ID, { current_bid: 1200000, bid_count: 1 }),
};

const BIDS = {
  [BIDDED_ID]: {
    auction_id: BIDDED_ID,
    bids: [
      {
        id: 'bid-1',
        auction_id: BIDDED_ID,
        bidder_id: BIDDER_ID,
        amount: 1200000,
        created_at: iso(-60000),
        bidder: { id: BIDDER_ID, username: 'bidder_user', avatar_url: null, lifecycle: 'active' },
      },
    ],
    count: 1,
    total: 1,
  },
};

const state = { api: null, apiPort: 0, web: null, webBase: '', bidsFail: false };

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
    const segments = new URL(req.url, 'http://x').pathname.split('/').filter(Boolean);
    const isBids = segments[segments.length - 1] === 'bids';
    const id = isBids ? segments[segments.length - 2] : segments[segments.length - 1];
    res.setHeader('content-type', 'application/json');

    if (isBids) {
      if (state.bidsFail) {
        res.writeHead(500);
        res.end(JSON.stringify({ success: false, error: { code: 'INTERNAL' } }));
        return;
      }
      res.writeHead(200);
      res.end(
        JSON.stringify({
          success: true,
          data: BIDS[id] ?? { auction_id: id, bids: [], count: 0, total: 0 },
        }),
      );
      return;
    }

    if (DETAILS[id]) {
      res.writeHead(200);
      res.end(JSON.stringify({ success: true, data: DETAILS[id] }));
    } else {
      res.writeHead(404);
      res.end(JSON.stringify({ success: false, error: { code: 'NOT_FOUND', message: 'no' } }));
    }
  });
  await new Promise((r) => state.api.listen(0, '127.0.0.1', r));
  state.apiPort = state.api.address().port;

  const webPort = await freePort();
  state.webBase = `http://127.0.0.1:${webPort}`;
  const nextBin = path.join(APP_DIR, 'node_modules', 'next', 'dist', 'bin', 'next');
  state.web = spawn(process.execPath, [nextBin, 'start', '-p', String(webPort)], {
    cwd: APP_DIR,
    env: {
      ...process.env,
      PORT: String(webPort),
      API_BASE_URL: `http://127.0.0.1:${state.apiPort}`,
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

async function fetchPage(url) {
  const res = await fetch(url, { redirect: 'manual' });
  const html = await res.text();
  const titleMatch = html.match(/<title>([^<]*)<\/title>/);
  return { status: res.status, html, title: titleMatch ? titleMatch[1] : null };
}

const page = (id) => fetchPage(`${state.webBase}/auction/${id}`);

/** Visible markup only: RSC flight <script> payload and href attributes dropped. */
function visibleMarkup(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/href="[^"]*"/g, 'href=""');
}

// ── HTTP status contract ────────────────────────────────────────────────────

test('valid public id -> 200 with entity title', async () => {
  const { status, title } = await page(ACTIVE_ID);
  assert.equal(status, 200);
  assert.match(title ?? '', /Fixture Lelang Verifikasi/);
});

test('active auction -> countdown targets end_at (hydration-safe server render)', async () => {
  const { status, html } = await page(ACTIVE_ID);
  assert.equal(status, 200);

  const visible = visibleMarkup(html);
  const start = formatWibDateTime(DETAILS[ACTIVE_ID].start_at);
  const end = formatWibDateTime(DETAILS[ACTIVE_ID].end_at);

  assert.ok(
    visible.includes(`<span title="Berakhir: ${end}">Berakhir: ${end}</span>`),
    'the active countdown element carries the end_at instant before the client clock exists',
  );
  assert.ok(!visible.includes(`Berakhir: ${start}`), 'the active countdown never uses start_at');

  // The countdown needs a clock, so SSR must not compute one: any DD:HH:MM:SS on
  // the server would differ from the client's first render and break hydration.
  assert.doesNotMatch(
    visible,
    /\b\d{2}:\d{2}:\d{2}:\d{2}\b/,
    'no countdown value is fabricated before the client is ready',
  );
});

test('scheduled auction -> countdown targets start_at (hydration-safe server render)', async () => {
  const { status, html } = await page(SCHEDULED_ID);
  assert.equal(status, 200);

  const visible = visibleMarkup(html);
  const start = formatWibDateTime(DETAILS[SCHEDULED_ID].start_at);
  const end = formatWibDateTime(DETAILS[SCHEDULED_ID].end_at);

  assert.ok(
    visible.includes(`<span title="Dimulai: ${start}">Dimulai: ${start}</span>`),
    'the scheduled countdown element carries the start_at instant before the client clock exists',
  );
  assert.ok(!visible.includes(`Dimulai: ${end}`), 'the scheduled countdown never uses end_at');
  assert.doesNotMatch(
    visible,
    /\b\d{2}:\d{2}:\d{2}:\d{2}\b/,
    'no countdown value is fabricated before the client is ready',
  );
});

test('non-countdown statuses render no countdown of either context', async () => {
  for (const id of [SOLD_BID_ID, SOLD_BUY_NOW_ID, NO_SALE_ID, WAITING_ID, CANCELLED_ID]) {
    const { status, html } = await page(id);
    assert.equal(status, 200, `${id} still serves 200`);

    const visible = visibleMarkup(html);
    assert.ok(!visible.includes('Dimulai dalam'), `${id}: no scheduled running label`);
    assert.ok(!visible.includes('Berakhir dalam'), `${id}: no active running label`);
    assert.ok(!visible.includes('Dimulai: '), `${id}: no scheduled countdown element`);
    assert.doesNotMatch(visible, /\b\d{2}:\d{2}:\d{2}:\d{2}\b/, `${id}: no countdown value`);
  }
});

test('seller card links to the canonical public profile via seller_id', async () => {
  const { status, html } = await page(ACTIVE_ID);
  assert.equal(status, 200);
  assert.ok(
    html.includes(`href="/profile/${SELLER_ID}"`),
    'the seller display name links to /profile/{seller_id}',
  );
  assert.match(html, />Fixture Farm</, 'the link text is the public farm name');
  assert.ok(html.includes('src="https://cdn.example/store.jpg"'), 'the nested seller store image is rendered');
  assert.ok(html.includes('src="https://cdn.example/personal.jpg"'), 'the nested seller personal avatar is rendered');
  assert.ok(
    !visibleMarkup(html).includes(SELLER_ID),
    'raw seller UUID is a key, never displayed text',
  );
});

test('unknown id -> 404 with not-found title', async () => {
  const { status, title } = await page(UNKNOWN_ID);
  assert.equal(status, 404);
  assert.match(title ?? '', /Lelang tidak ditemukan/);
});

test('invalid id -> 404', async () => {
  const { status } = await page('not-a-uuid');
  assert.equal(status, 404);
});

// ── Outcome rendering ───────────────────────────────────────────────────────

test('sold via bid-win -> "Terjual melalui lelang", winner UUID never shown', async () => {
  const { status, html } = await page(SOLD_BID_ID);
  assert.equal(status, 200);
  assert.match(html, /Terjual melalui lelang/);
  assert.doesNotMatch(html, /Berakhir tanpa penjualan/);
  assert.ok(!html.includes(WINNER_ID), 'raw winner UUID must never reach the page');
});

test('sold via Buy Now (no winner id) -> "Terjual melalui Beli Sekarang"', async () => {
  const { status, html } = await page(SOLD_BUY_NOW_ID);
  assert.equal(status, 200);
  assert.match(html, /Terjual melalui Beli Sekarang/);
  // The bug this scope fixes: it must NOT read as "no winner / no sale".
  assert.doesNotMatch(html, /Berakhir tanpa penjualan/);
});

test('ended without a sale -> "Berakhir tanpa penjualan"', async () => {
  const { status, html } = await page(NO_SALE_ID);
  assert.equal(status, 200);
  assert.match(html, /Berakhir tanpa penjualan/);
  assert.doesNotMatch(html, /Terjual melalui/);
});

test('waiting_settlement -> not presented as biddable', async () => {
  const { status, html } = await page(WAITING_ID);
  assert.equal(status, 200);
  assert.match(html, /Menunggu penyelesaian pembayaran/);
  assert.doesNotMatch(html, /Bidding dibuka/);
  assert.doesNotMatch(html, /Pasang Bid/);
  assert.doesNotMatch(html, /Beli Sekarang<\/button>/);
});

test('cancelled -> shows "Dibatalkan" with HTTP 200', async () => {
  const { status, html } = await page(CANCELLED_ID);
  assert.equal(status, 200);
  assert.match(html, /Dibatalkan/);
});

// ── Public identity (no raw UUIDs as identity) ──────────────────────────────

test('bidder identity is the username, linked to the public profile; UUID not displayed', async () => {
  const { status, html } = await page(BIDDED_ID);
  assert.equal(status, 200);
  // Username shown and linked to the CANONICAL public profile route (/profile/:id).
  assert.match(html, /@bidder_user/);
  assert.ok(html.includes(`href="/profile/${BIDDER_ID}"`), 'bidder username links to the public profile');
  assert.ok(
    !html.includes(`href="/user/${BIDDER_ID}"`),
    'the bid history must not emit the legacy /user/ link',
  );
  // The raw bidder UUID appears ONLY inside the profile href, never as
  // displayed text.
  assert.ok(
    !visibleMarkup(html).includes(BIDDER_ID),
    'raw bidder UUID must not be displayed as identity',
  );
});

// ── Read-only boundary ──────────────────────────────────────────────────────

test('live auction -> single app handoff notice, no web mutation form', async () => {
  const { html } = await page(ACTIVE_ID);
  assert.match(html, /Bidding dibuka/);
  assert.match(html, /Lanjutkan di Aplikasi HiShumi/);
  assert.match(
    html,
    /<form role="search"[^>]*action="\/search"[^>]*method="get"/i,
    'site-wide search remains a read-only GET form',
  );
  const auctionMain = html.match(/<main\b[\s\S]*?<\/main>/i)?.[0] ?? '';
  assert.ok(auctionMain, 'the auction detail content is rendered');
  assert.doesNotMatch(auctionMain, /<form\b/i, 'the auction detail never posts a mutation');
});

test('open auction shows the Owner-approved notice with no transaction buttons or deep links', async () => {
  const { html } = await page(ACTIVE_ID);
  assert.match(
    html,
    /Pembelian, penawaran, dan komunikasi dengan penjual hanya tersedia melalui aplikasi HiShumi\./,
    'Owner-approved caption present verbatim',
  );
  assert.doesNotMatch(html, /Pasang Bid<\/button>/, 'no Pasang Bid button remains');
  assert.doesNotMatch(html, /Beli Sekarang<\/button>/, 'no Beli Sekarang button remains');
  assert.doesNotMatch(html, /Chat dengan penjual<\/button>/, 'no Chat button remains');
  assert.doesNotMatch(html, /hishumi:\/\//, 'no custom-scheme deep link on the page');
  assert.doesNotMatch(html, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
});

// ── Bid-history failure isolation ───────────────────────────────────────────

test('bid history failure never hides the auction (200 + inline note)', async () => {
  state.bidsFail = true;
  try {
    const { status, html } = await page(ACTIVE_ID);
    assert.equal(status, 200, 'entity read succeeded; bid failure keeps the page 200');
    assert.match(html, /Fixture Lelang Verifikasi/);
    assert.match(html, /Riwayat bid tidak dapat dimuat/);
  } finally {
    state.bidsFail = false;
  }
});

// ── Upstream failure ────────────────────────────────────────────────────────

test('unreachable upstream -> 5xx with error title (distinct from not-found)', async () => {
  await new Promise((r) => state.api.close(r));
  state.api = null;

  let result;
  const deadline = Date.now() + 15000;
  for (;;) {
    result = await page(ACTIVE_ID);
    if (result.status >= 500) break;
    if (Date.now() > deadline) break;
    await delay(300);
  }
  assert.ok(result.status >= 500 && result.status < 600, `expected 5xx, got ${result.status}`);
  assert.match(result.title ?? '', /Gagal memuat lelang/);
  assert.doesNotMatch(result.title ?? '', /tidak ditemukan/);
});
