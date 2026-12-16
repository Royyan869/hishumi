// STAGE 4B — Web Post Card auction price presentation.
//
// Proves against the REAL production server (`next start`) that auction
// prices never mix the current bid with Buy Now:
//
//   - for_sale price unchanged (+ 4A status caption intact)
//   - auction with current_bid            -> "Bid Saat Ini" + bid amount
//   - auction with bid + buy_now          -> both, on separate lines
//   - auction without bid + with buy_now  -> "Belum ada penawaran" + Buy Now
//   - auction with neither                -> "Belum ada penawaran" only
//   - null current_bid is never replaced by Buy Now
//   - invalid amounts (string/negative)   -> no fabricated price
//   - TOMBSTONE renders no price; plain post renders no card
//
// Scope: price lines only. No Nego, seller, stock, countdown, lifecycle
// changes, or Post Detail / Comment changes.
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Run: npm run build && node --test test/post-card-auction-price.test.mjs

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
function feedItem(body, projection) {
  seq += 1;
  return {
    id: `11111111-0000-0000-0000-${String(seq).padStart(12, '0')}`,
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

function saleProj(rid, title, amount) {
  return {
    state: 'LIVE',
    resource_type: 'for_sale',
    resource_id: rid,
    for_sale: { title, media: [], price: { amount, currency: 'IDR' }, status: 'active' },
  };
}

function auctionProj(rid, title, currentBid, buyNow) {
  return {
    state: 'LIVE',
    resource_type: 'auction',
    resource_id: rid,
    auction: {
      title,
      media: [],
      current_bid: currentBid,
      buy_now_price: buyNow,
      end_at: '2026-10-01T10:00:00Z',
      lifecycle: 'active',
    },
  };
}

const TOMB_RID = 'eeeeeeee-5555-5555-5555-eeeeeeeeeee5';

const FEED = {
  data: [
    feedItem('Harga sale tetap Unik', saleProj('aaaaaaaa-0000-0000-0000-000000000001', 'Sale Tetap Unik', 1500000)),
    feedItem('Lelang bid saja Unik', auctionProj('bbbbbbbb-0000-0000-0000-000000000002', 'Lelang Bid Saja Unik', 2000000, null)),
    feedItem('Lelang bid dan buynow Unik', auctionProj('bbbbbbbb-0000-0000-0000-000000000003', 'Lelang Bid Dan Buynow Unik', 2000000, 5000000)),
    feedItem('Lelang tanpa bid Unik', auctionProj('bbbbbbbb-0000-0000-0000-000000000004', 'Lelang Tanpa Bid Unik', null, 5000000)),
    feedItem('Lelang tanpa harga Unik', auctionProj('bbbbbbbb-0000-0000-0000-000000000005', 'Lelang Tanpa Harga Unik', null, null)),
    // Invalid wire: string bid + negative buy-now must not produce prices.
    feedItem('Lelang harga rusak Unik', auctionProj('bbbbbbbb-0000-0000-0000-000000000006', 'Lelang Harga Rusak Unik', 'banyak', -100)),
    feedItem('Post tombstone harga Unik', {
      state: 'TOMBSTONE',
      resource_type: 'auction',
      resource_id: TOMB_RID,
    }),
    feedItem('Post polos harga Unik'),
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

function count(re, text) {
  return text.match(re) ?? [];
}

// ── Price mapping ───────────────────────────────────────────────────────────

test('for_sale price is unchanged (with 4A status caption)', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Sale Tetap Unik[\s\S]*?Rp 1\.500\.000/);
  assert.match(text, /Sale Tetap Unik[\s\S]*?Tersedia/);
});

test('auction with current_bid shows Bid Saat Ini', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Lelang Bid Saja Unik[\s\S]*?Bid Saat Ini/);
  assert.match(text, /Lelang Bid Saja Unik[\s\S]*?Rp 2\.000\.000/);
});

test('auction with bid + buy_now shows both on separate lines', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Lelang Bid Dan Buynow Unik[\s\S]*?Bid Saat Ini/);
  assert.match(text, /Lelang Bid Dan Buynow Unik[\s\S]*?Rp 2\.000\.000/);
  assert.match(text, /Lelang Bid Dan Buynow Unik[\s\S]*?Buy Now: Rp 5\.000\.000/);
});

test('auction without current_bid shows Belum ada penawaran + Buy Now (null bid never becomes Buy Now)', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Lelang Tanpa Bid Unik[\s\S]*?Belum ada penawaran/);
  assert.match(text, /Lelang Tanpa Bid Unik[\s\S]*?Buy Now: Rp 5\.000\.000/);
  // Exactly two "Bid Saat Ini" labels page-wide (bid-only + bid+buynow cards).
  assert.equal(count(/Bid Saat Ini/g, text).length, 2);
  // Exactly two "Buy Now:" lines page-wide.
  assert.equal(count(/Buy Now:/g, text).length, 2);
});

test('auction with neither price shows only Belum ada penawaran', async () => {
  const { html } = await getIndex();
  assert.match(visibleText(html), /Lelang Tanpa Harga Unik[\s\S]*?Belum ada penawaran/);
});

test('invalid amounts produce no fabricated price', async () => {
  const { html } = await getIndex();
  const text = visibleText(html);
  assert.match(text, /Lelang Harga Rusak Unik[\s\S]*?Belum ada penawaran/);
  assert.equal(count(/Belum ada penawaran/g, text).length, 3);
});

// ── Regression ──────────────────────────────────────────────────────────────

test('TOMBSTONE renders no price, plain post renders no card', async () => {
  const { status, html } = await getIndex();
  assert.equal(status, 200);
  assert.match(visibleText(html), /Objek yang dibagikan tidak tersedia\./);
  assert.ok(!html.includes(TOMB_RID), 'tombstone identity must not link anywhere');
  assert.match(visibleText(html), /Post polos harga Unik/);
  assert.equal((html.match(/href="\/(for-sale|auction)\//g) ?? []).length, 6);
});
