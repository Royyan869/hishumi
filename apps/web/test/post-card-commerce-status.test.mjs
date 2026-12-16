// STAGE 4A — Web Post Card commerce status & lifecycle caption.
//
// Proves against the REAL production server (`next start`) that the feed
// Post Card renders the backend status/lifecycle verbatim below the price:
//
// For Sale (`for_sale.status`): active->Tersedia, sold->Terjual,
//   unavailable->Tidak tersedia, unknown/null->neutral (never a claim).
// Auction (`auction.lifecycle`): scheduled->Dijadwalkan, active->Aktif,
//   waiting_settlement->Menunggu penyelesaian, cancelled->Dibatalkan,
//   ended + settlement_method->Terjual, ended without it->Berakhir tanpa
//   pemenang (even with has_winner true), unknown/null->neutral.
//
// Regression: LIVE still renders, TOMBSTONE keeps the old fallback, a post
// without projection renders no commerce card.
//
// Scope: status/lifecycle caption only. No Nego, no-bid label, Buy Now row,
// seller, stock, countdown, or Post Detail / Comment changes.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && node --test test/post-card-commerce-status.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const AUTHOR_ID = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa';

const author = {
  id: AUTHOR_ID,
  username: 'feedauthor',
  avatar_url: null,
  lifecycle: 'active',
};

let seq = 0;
function saleItem(name, status) {
  seq += 1;
  const rid = `aaaaaaaa-0000-0000-0000-${String(seq).padStart(12, '0')}`;
  return {
    id: `11111111-0000-0000-0000-${String(seq).padStart(12, '0')}`,
    author_id: AUTHOR_ID,
    type: 'post',
    status: 'active',
    lifecycle: 'active',
    visibility: 'public',
    body: `Status sale ${name} Unik`,
    caption: `Status sale ${name} Unik`,
    created_at: '2026-09-01T10:00:00Z',
    updated_at: '2026-09-01T10:00:00Z',
    media: [],
    author,
    author_username: 'feedauthor',
    author_avatar: null,
    engagement: { commentCount: 0, likeCount: 0 },
    resource_projection: {
      state: 'LIVE',
      resource_type: 'for_sale',
      resource_id: rid,
      for_sale: {
        title: `Sale ${name} Unik`,
        media: [],
        price: { amount: 100000, currency: 'IDR' },
        ...(status === null ? {} : { status }),
      },
    },
  };
}

function auctionItem(name, lifecycle, extra = {}) {
  seq += 1;
  const rid = `bbbbbbbb-0000-0000-0000-${String(seq).padStart(12, '0')}`;
  return {
    id: `22222222-0000-0000-0000-${String(seq).padStart(12, '0')}`,
    author_id: AUTHOR_ID,
    type: 'post',
    status: 'active',
    lifecycle: 'active',
    visibility: 'public',
    body: `Status auction ${name} Unik`,
    caption: `Status auction ${name} Unik`,
    created_at: '2026-09-01T10:00:00Z',
    updated_at: '2026-09-01T10:00:00Z',
    media: [],
    author,
    author_username: 'feedauthor',
    author_avatar: null,
    engagement: { commentCount: 0, likeCount: 0 },
    resource_projection: {
      state: 'LIVE',
      resource_type: 'auction',
      resource_id: rid,
      auction: {
        title: `Auction ${name} Unik`,
        media: [],
        current_bid: 500000,
        buy_now_price: null,
        end_at: '2026-10-01T10:00:00Z',
        ...(lifecycle === null ? {} : { lifecycle }),
        ...extra,
      },
    },
  };
}

const TOMB_ID = 'cccccccc-3333-3333-3333-ccccccccccc3';
const PLAIN_ID = 'dddddddd-4444-4444-4444-ddddddddddd4';

function plainItem(id, body, projection) {
  return {
    id,
    author_id: AUTHOR_ID,
    type: 'post',
    status: 'active',
    lifecycle: 'active',
    visibility: 'public',
    body,
    caption: body,
    created_at: '2026-09-01T10:00:00Z',
    updated_at: '2026-09-01T10:00:00Z',
    media: [],
    author,
    author_username: 'feedauthor',
    author_avatar: null,
    engagement: { commentCount: 0, likeCount: 0 },
    ...(projection === undefined ? {} : { resource_projection: projection }),
  };
}

const FEED = {
  data: [
    saleItem('Tersedia', 'active'),
    saleItem('Terjual', 'sold'),
    saleItem('TidakTersedia', 'unavailable'),
    saleItem('Netral', 'withdrawn'),
    saleItem('Null', null),
    auctionItem('Dijadwalkan', 'scheduled'),
    auctionItem('Aktif', 'active'),
    auctionItem('Menunggu', 'waiting_settlement'),
    auctionItem('Dibatalkan', 'cancelled'),
    auctionItem('TerjualBid', 'ended', { settlement_method: 'bid_win' }),
    auctionItem('TanpaPemenang', 'ended', { settlement_method: null }),
    // has_winner true WITHOUT settlement_method must NOT read as sold.
    auctionItem('WinnerTanpaSettle', 'ended', { settlement_method: null, has_winner: true }),
    auctionItem('Netral', 'lapsed'),
    auctionItem('Null', null),
    plainItem(TOMB_ID, 'Post tombstone Unik', {
      state: 'TOMBSTONE',
      resource_type: 'for_sale',
      resource_id: 'eeeeeeee-5555-5555-5555-eeeeeeeeeee5',
    }),
    plainItem(PLAIN_ID, 'Post polos status Unik'),
  ],
  next_cursor: null,
  has_more: false,
};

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

before(async () => {
  const buildId = path.join(APP_DIR, '.next', 'BUILD_ID');
  try {
    await import('node:fs').then((fs) => fs.promises.access(buildId));
  } catch {
    throw new Error('Missing .next/BUILD_ID — run `npm run build` before `npm test`.');
  }

  state.api = http.createServer((req, res) => {
    const url = new URL(req.url, 'http://x');
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };

    if (url.pathname === '/api/v1/feed') {
      return json(200, { success: true, data: FEED });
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

async function getIndex() {
  const res = await fetch(`${state.webBase}/post`, { redirect: 'manual' });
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

function commerceLinks(html) {
  return html.match(/href="\/(for-sale|auction)\//g) ?? [];
}

// ── For Sale status ─────────────────────────────────────────────────────────

test('for_sale active/sold/unavailable render Tersedia/Terjual/Tidak tersedia', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Status sale Tersedia Unik[\s\S]*?Tersedia/);
  assert.match(text, /Sale Terjual Unik[\s\S]*?Terjual/);
  assert.match(text, /Sale TidakTersedia Unik[\s\S]*?Tidak tersedia/);
});

test('for_sale unknown/null status renders a neutral label, never a claim', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Sale Netral Unik[\s\S]*?Status tidak tersedia/);
  assert.match(text, /Sale Null Unik[\s\S]*?Status tidak tersedia/);
});

// ── Auction lifecycle ───────────────────────────────────────────────────────

test('auction scheduled/active/waiting_settlement/cancelled render phases', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Auction Dijadwalkan Unik[\s\S]*?Dijadwalkan/);
  assert.match(text, /Auction Aktif Unik[\s\S]*?Aktif/);
  assert.match(text, /Auction Menunggu Unik[\s\S]*?Menunggu penyelesaian/);
  assert.match(text, /Auction Dibatalkan Unik[\s\S]*?Dibatalkan/);
});

test('ended + settlement_method renders Terjual', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Auction TerjualBid Unik[\s\S]*?Terjual/);
});

test('ended without settlement_method renders Berakhir tanpa pemenang', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Auction TanpaPemenang Unik[\s\S]*?Berakhir tanpa pemenang/);
});

test('ended + has_winner true but settlement_method null still Berakhir tanpa pemenang', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Auction WinnerTanpaSettle Unik[\s\S]*?Berakhir tanpa pemenang/);
});

test('auction unknown/null lifecycle renders a neutral label', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Auction Netral Unik[\s\S]*?Status tidak tersedia/);
  assert.match(text, /Auction Null Unik[\s\S]*?Status tidak tersedia/);
});

// ── Regression ──────────────────────────────────────────────────────────────

test('LIVE projections still render, TOMBSTONE keeps fallback, plain post has no card', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  // 14 LIVE commerce items above (5 sale + 9 auction).
  assert.equal(commerceLinks(html).length, 14);
  assert.match(visibleText(html), /Objek yang dibagikan tidak tersedia\./);
  assert.match(visibleText(html), /Post polos status Unik/);
});
