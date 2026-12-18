// S7-2 — HTTP behavior of the public Home / discovery page (/).
//
// Proves against the REAL production server (`next start`) that:
//   - Home is 200 and renders For Sale and Auction discovery items only; Post
//     discovery remains exclusively on its dedicated routes
//   - only the canonical For Sale and Auction list endpoints are requested
//   - empty lists render honest empty states, never dummy items
//   - For Sale and Auction failures stay 200 and show an error note for that
//     section only (never a fabricated empty list or fake 404)
//   - no web mutation form is rendered
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a prior
// `npm run build`.
//
// Run: npm run build && npm test

import { test, before, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const FORSALE_ID = '11111111-1111-1111-1111-111111111111';
const AUCTION_ID = '22222222-2222-2222-2222-222222222222';
const CONTENT_ID = '33333333-3333-3333-3333-333333333333';
const CONTENT_AUTHOR_ID = '44444444-4444-4444-4444-444444444444';
const SELLER_ID = '55555555-5555-5555-5555-555555555555';
// A second feed item whose author lifecycle is degraded — the stub serves it
// adversarially, but the web must render the redaction label as PLAIN TEXT
// (never a profile link) per the fail-closed identity contract.
const DEGRADED_FEED_ID = '66666666-6666-6666-6666-666666666666';
const DEGRADED_FEED_AUTHOR_ID = '77777777-7777-7777-7777-777777777777';
const SECRET_FEED_AUTHOR = 'gone_feed_user';

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

const FORSALE_ITEM = {
  id: FORSALE_ID,
  product_id: FORSALE_ID,
  seller_id: SELLER_ID,
  title: 'Koi Kohaku Indah',
  description: 'Fixture',
  media: [],
  media_urls: [],
  variety: 'Kohaku',
  size_cm: 45,
  age_months: 18,
  gender: 'Female',
  breeder: 'Fixture',
  bloodline: 'Fixture',
  certificates: [],
  price: 1500000,
  quantity: 1,
  negotiation_enabled: false,
  visibility: 'public',
  status: 'active',
  lifecycle: 'active',
  seller_status: null,
  preparation_time: '1_3_days',
  published_at: iso(-86400000),
  sold_at: null,
  withdrawn_at: null,
  created_at: iso(-86400000),
  updated_at: iso(0),
  seller_username: 'farmseller',
  seller_farm_name: 'Koi Farm',
  seller_avatar_url: '',
  for_sale: {
    id: FORSALE_ID,
    title: 'Koi Kohaku Indah',
    thumbnail: 'https://cdn.example.com/fs.jpg',
    price: 1500000,
    currency: null,
    lifecycle: 'active',
    seller: null,
  },
};

const AUCTION_ITEM = {
  id: AUCTION_ID,
  seller_id: SELLER_ID,
  product_id: AUCTION_ID,
  title: 'Lelang Showa Juara',
  description: 'Fixture',
  start_price: 1000000,
  bid_increment: 50000,
  buy_now_price: null,
  start_at: iso(-3600 * 1000),
  end_at: iso(3600 * 1000),
  current_bid: 2000000,
  current_winner_id: null,
  settlement_method: null,
  status: 'active',
  lifecycle: 'active',
  seller_status: null,
  created_at: iso(-7200 * 1000),
  updated_at: iso(0),
  seller_username: 'farmseller',
  seller_farm_name: 'Koi Farm',
  seller_avatar_url: '',
  media: [],
  media_urls: [],
  auction: {
    id: AUCTION_ID,
    title: 'Lelang Showa Juara',
    thumbnail_url: 'https://cdn.example.com/au.jpg',
    current_bid: 2000000,
    buy_now_price: null,
    end_at: iso(3600 * 1000),
    lifecycle: 'active',
    seller: null,
  },
  bid_count: 3,
};

// Canonical /api/v1/feed wire item (feed_share_projection.go shape): text in
// `body`/`caption`, author as an embedded UserCard, and engagement as the ONE
// canonical `engagement` object.
const FEED_ITEM = {
  id: CONTENT_ID,
  author_id: CONTENT_AUTHOR_ID,
  type: 'post',
  status: 'active',
  lifecycle: 'active',
  visibility: 'public',
  body: 'Koi peliharaan saya sedang tumbuh sehat',
  caption: 'Koi peliharaan saya sedang tumbuh sehat',
  created_at: iso(-7200000),
  updated_at: iso(-7200000),
  media: [
    {
      url: 'https://cdn.example.com/feed-koi.jpg',
      type: 'image',
      position: 0,
      kind: 'image',
      width: 800,
      height: 600,
      duration_ms: null,
      status: 'ready',
      thumbnail_url: 'https://cdn.example.com/feed-koi-thumb.jpg',
    },
  ],
  author: {
    id: CONTENT_AUTHOR_ID,
    username: 'feedauthor',
    avatar_url: 'https://cdn.example.com/avatar.jpg',
    lifecycle: 'active',
  },
  author_username: 'feedauthor',
  author_avatar: 'https://cdn.example.com/avatar.jpg',
  engagement: { commentCount: 2, likeCount: 7 },
};

// Adversarial degraded-author feed item: the stub serves it, but the web must
// render the redaction label as plain text — never a profile link.
const DEGRADED_FEED_ITEM = {
  id: DEGRADED_FEED_ID,
  author_id: DEGRADED_FEED_AUTHOR_ID,
  type: 'post',
  status: 'active',
  lifecycle: 'active',
  visibility: 'public',
  body: 'Post dengan penulis non-aktif',
  caption: 'Post dengan penulis non-aktif',
  created_at: iso(-7200000),
  updated_at: iso(-7200000),
  media: [],
  author: {
    id: DEGRADED_FEED_AUTHOR_ID,
    username: SECRET_FEED_AUTHOR,
    avatar_url: null,
    lifecycle: 'unavailable',
  },
  author_username: SECRET_FEED_AUTHOR,
  author_avatar: null,
  engagement: { commentCount: 0, likeCount: 0 },
};

const state = {
  api: null,
  web: null,
  webBase: '',
  requests: [],
  failForSale: false,
  failAuction: false,
  failFeed: false,
  empty: false,
};

function resetState() {
  state.requests = [];
  state.failForSale = false;
  state.failAuction = false;
  state.failFeed = false;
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
    const pathname = new URL(req.url, 'http://x').pathname;
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };

    if (pathname === '/api/v1/for-sale') {
      if (state.failForSale) return json(500, { success: false, error: { code: 'INTERNAL' } });
      const items = state.empty ? [] : [FORSALE_ITEM];
      return json(200, { success: true, data: { for_sales: items, page: 1, limit: 6, total: items.length } });
    }

    if (pathname === '/api/v1/auctions') {
      if (state.failAuction) return json(500, { success: false, error: { code: 'INTERNAL' } });
      const items = state.empty ? [] : [AUCTION_ITEM];
      return json(200, { success: true, data: { data: items, next_cursor: '', has_more: false } });
    }

    if (pathname === '/api/v1/feed') {
      if (state.failFeed) return json(500, { success: false, error: { code: 'INTERNAL' } });
      const items = state.empty ? [] : [FEED_ITEM, DEGRADED_FEED_ITEM];
      return json(200, { success: true, data: { data: items, next_cursor: null, has_more: false } });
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

async function home() {
  const res = await fetch(state.webBase, { redirect: 'manual' });
  const html = await res.text();
  const titleMatch = html.match(/<title>([^<]*)<\/title>/);
  return { status: res.status, html, title: titleMatch ? titleMatch[1] : null };
}

/** Visible text only: scripts/styles dropped, all tags stripped. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ');
}

// ── Positive proof ──────────────────────────────────────────────────────────

test('Home -> 200 with For Sale and Auction items and no Post/feed section', async () => {
  const { status, html } = await home();
  assert.equal(status, 200);
  // For Sale card.
  assert.match(html, /Koi Kohaku Indah/);
  assert.ok(html.includes(`href="/for-sale/${FORSALE_ID}"`), 'For Sale card links to its detail');
  assert.match(html, /1\.500\.000/, 'For Sale price is rendered');
  assert.doesNotMatch(html, /Koi Farm/, 'Homepage does not render Post/feed seller identity');
  // Auction card.
  assert.match(html, /Lelang Showa Juara/);
  assert.ok(html.includes(`href="/auction/${AUCTION_ID}"`), 'Auction card links to its detail');
  assert.match(html, /2\.000\.000/, 'auction current bid is rendered');
  // Homepage is not a Post/feed surface; dedicated Post routes remain separate.
  const text = visibleText(html);
  assert.doesNotMatch(text, /Koi peliharaan saya sedang tumbuh sehat|@feedauthor|7 suka|2 komentar/);
  assert.doesNotMatch(html, new RegExp(`href="/post/${CONTENT_ID}"`));
  assert.doesNotMatch(html, /id="post"/);
  assert.match(html, /href="\/post"/, 'the community pillar still links to the Post index');
});

test('only canonical For Sale and Auction endpoints are requested upstream; feed is never fetched', async () => {
  await home();
  const apiCalls = state.requests.filter((u) => u.startsWith('/api/v1/'));
  const paths = apiCalls.map((u) => new URL(u, 'http://x').pathname).sort();
  assert.deepEqual([...new Set(paths)], ['/api/v1/auctions', '/api/v1/for-sale']);
  assert.equal(paths.includes('/api/v1/feed'), false, 'Homepage must not fetch the Post feed');

  // No fabricated query params: Home only ever sends `limit`.
  for (const call of apiCalls) {
    const keys = [...new URL(call, 'http://x').searchParams.keys()];
    assert.deepEqual(keys, ['limit'], `unexpected query params on ${call}`);
  }
});

test('Homepage does not render feed identity data', async () => {
  const { html } = await home();
  const text = visibleText(html);
  assert.doesNotMatch(text, /@feedauthor|Pengguna tidak tersedia|Koi peliharaan saya sedang tumbuh sehat/);
  assert.doesNotMatch(html, new RegExp(`/profile/${CONTENT_AUTHOR_ID}`));
});

// ── Card identity navigation (Slice 3D) ─────────────────────────────────────

test('Homepage does not require seller profile cards from removed Post/feed content', async () => {
  const { html } = await home();
  assert.doesNotMatch(html, new RegExp(`/profile/${CONTENT_AUTHOR_ID}`));
  assert.doesNotMatch(visibleText(html), /@feedauthor|Pengguna tidak tersedia/);
});

test('Homepage does not render Post author profile links', async () => {
  const { html } = await home();
  const profileHrefs = [...html.matchAll(/href="(\/profile\/[^"]+)"/g)].map((m) => m[1]);
  assert.doesNotMatch(html, new RegExp(`/profile/${CONTENT_AUTHOR_ID}`));
});

test('card main click still opens the entity detail route', async () => {
  const { html } = await home();
  // Each card keeps its primary detail link as a sibling of the identity
  // link — no nested anchors, detail navigation preserved.
  assert.ok(html.includes(`href="/for-sale/${FORSALE_ID}"`), 'For Sale main link intact');
  assert.ok(html.includes(`href="/auction/${AUCTION_ID}"`), 'Auction main link intact');
  assert.doesNotMatch(html, new RegExp(`href="/post/${CONTENT_ID}"`), 'Homepage has no Post card');
  // No <a> nested inside another <a> (invalid markup would break both links).
  assert.doesNotMatch(
    html,
    /<a\b[^>]*>(?:(?!<\/a>)[\s\S])*<a\b/,
    'no nested interactive anchors on cards',
  );
});

// ── Empty → honest empty states ─────────────────────────────────────────────

test('empty lists -> 200 with honest empty states and no dummy items', async () => {
  state.empty = true;
  const { status, html } = await home();
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Belum ada produk For Sale/);
  assert.match(text, /Belum ada lelang/);
  assert.doesNotMatch(text, /Belum ada postingan komunitas publik|Daftar postingan tidak dapat dimuat/);
  assert.ok(!html.includes('href="/for-sale/'), 'no For Sale item when the list is empty');
  assert.ok(!html.includes('href="/auction/'), 'no Auction item when the list is empty');
  assert.ok(!html.includes('href="/post/'), 'no Post item on Homepage');
  assert.ok(!text.includes('Koi Kohaku Indah'), 'no hardcoded product leaked into an empty Home');
  assert.ok(!text.includes('Lelang Showa Juara'), 'no hardcoded auction leaked into an empty Home');
  assert.ok(!text.includes('Koi peliharaan'), 'no hardcoded content leaked into an empty Home');
});

// ── Per-section failure isolation ───────────────────────────────────────────

test('For Sale failure -> 200, other sections still shown, failure is NOT an empty list', async () => {
  state.failForSale = true;
  const { status, html } = await home();
  assert.equal(status, 200, 'a section failure must not change the page status');
  const text = visibleText(html);
  assert.match(text, /Daftar For Sale tidak dapat dimuat/);
  assert.doesNotMatch(text, /Belum ada produk For Sale/, 'a failure is not an empty list');
  assert.ok(html.includes(`href="/auction/${AUCTION_ID}"`), 'the healthy Auction section still renders');
  assert.doesNotMatch(text, /Koi peliharaan saya sedang tumbuh sehat/);
  assert.ok(!html.includes('href="/for-sale/'), 'no For Sale item is invented');
});

test('Auction failure -> 200, other sections still shown, failure is NOT an empty list', async () => {
  state.failAuction = true;
  const { status, html } = await home();
  assert.equal(status, 200, 'a section failure must not change the page status');
  const text = visibleText(html);
  assert.match(text, /Daftar lelang tidak dapat dimuat/);
  assert.doesNotMatch(text, /Belum ada lelang/, 'a failure is not an empty list');
  assert.ok(html.includes(`href="/for-sale/${FORSALE_ID}"`), 'the healthy For Sale section still renders');
  assert.doesNotMatch(text, /Koi peliharaan saya sedang tumbuh sehat/);
  assert.ok(!html.includes('href="/auction/'), 'no Auction item is invented');
  assert.ok(!text.includes('Lelang Showa Juara'), 'no hardcoded auction leaked in');
});

test('all sections fail -> 200 with three error notes (no crash, no fake 404)', async () => {
  state.failForSale = true;
  state.failAuction = true;
  const { status, html } = await home();
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Daftar For Sale tidak dapat dimuat/);
  assert.match(text, /Daftar lelang tidak dapat dimuat/);
  assert.doesNotMatch(text, /Daftar postingan tidak dapat dimuat|Belum ada postingan komunitas publik/);
});

// ── Read-only boundary ──────────────────────────────────────────────────────

test('Home renders no web mutation form', async () => {
  const { html } = await home();
  assert.doesNotMatch(html, /<form[^>]*method="post"/i, 'the web never posts a mutation');
});

test('Home carries the shared app-install banner (once, disabled promo, no active link)', async () => {
  const { html } = await home();
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one shared banner per page');
  assert.match(
    html,
    /<button[^>]*disabled[^>]*>\s*Buka aplikasi HiShumi\s*<\/button>/,
    'banner promo button must be disabled',
  );
  assert.match(html, /aria-label="Tutup promosi aplikasi"/, 'banner close control renders');
  assert.doesNotMatch(html, /hishumi:\/\//, 'no custom-scheme deep link on the page');
  assert.doesNotMatch(html, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
  assert.doesNotMatch(
    html,
    /Ingin menawar, membeli, atau mengobrol/,
    'the old per-page Home promo card is gone',
  );
});

// ── Slice 1: brand hero + three pillars ─────────────────────────────────────

test('Home introduces the brand pillars with honest links only (public domain indexes)', async () => {
  const { status, html } = await home();
  assert.equal(status, 200);
  const text = visibleText(html);
  // Brand hero.
  assert.match(text, /Jual Beli dan Terhubung dalam Komunitas Koi/);
  assert.match(text, /HiShumi menghadirkan ruang untuk menjelajahi produk/);
  assert.doesNotMatch(text, /tampilan publik untuk membaca/, 'the hero disclaimer sentence is gone');
  assert.doesNotMatch(text, /Tiga cara memanfaatkan/, 'the pillars subtitle is gone');
  // Three pillars: For Sale, Auction, Komunitas — no Profile section, no
  // fabricated stats, rankings, or testimonials.
  assert.match(text, /Jelajahi HiShumi/);
  assert.match(text, /For Sale/);
  assert.match(text, /Lelang/);
  assert.match(text, /Komunitas/);
  assert.doesNotMatch(text, /testimoni/i, 'no fabricated testimonials');
  assert.doesNotMatch(text, /peringkat/i, 'no fabricated rankings');
  // Owner decision: each pillar links to its public domain index
  // (/for-sale, /auction, /post) — the same targets as the section CTAs
  // and the header/footer navigation.
  const pilarAt = html.indexOf('id="pilar"');
  assert.ok(pilarAt >= 0, 'the pillars section renders');
  const pilarEnd = html.indexOf('</section>', pilarAt);
  assert.ok(pilarEnd > pilarAt, 'the pillars section closes');
  const pillars = html.slice(pilarAt, pilarEnd);
  assert.ok(pillars.includes('href="/for-sale"'), 'for sale pillar links to the For Sale index');
  assert.ok(pillars.includes('href="/auction"'), 'auction pillar links to the Auction index');
  assert.ok(pillars.includes('href="/post"'), 'community pillar links to the Post index');
  assert.ok(html.includes('href="/auction"'), 'header links to the Auction index');
  assert.ok(html.includes('href="/post"'), 'header links to the Post index');
  assert.doesNotMatch(html, /href="\/profile"/, 'no profile index route is linked');
});

test('Home does not render the Jelajahi HiShumi sidebar while keeping the pillars section', async () => {
  const { html } = await home();
  assert.ok(
    !html.includes('aria-label="Jelajahi HiShumi"'),
    'sidebar nav is not rendered on Home',
  );
  assert.ok(
    !html.includes('aria-label="Informasi pendukung"'),
    'sidebar aside is not rendered on Home',
  );
  const pilarAt = html.indexOf('id="pilar"');
  const pilarEnd = html.indexOf('</section>', pilarAt);
  assert.ok(pilarAt >= 0 && pilarEnd > pilarAt, 'Home pillars section stays rendered');
  const pillars = html.slice(pilarAt, pilarEnd);
  assert.match(visibleText(pillars), /Jelajahi HiShumi/);
  assert.ok(pillars.includes('href="/for-sale"'), 'For Sale pillar intact');
  assert.ok(pillars.includes('href="/auction"'), 'Lelang pillar intact');
  assert.ok(pillars.includes('href="/post"'), 'Komunitas pillar intact');
});

test('Home keeps the canonical section order: pillars -> For Sale -> Lelang', async () => {
  const { html } = await home();
  const order = ['id="pilar"', 'id="for-sale"', 'id="lelang"'].map((marker) => {
    const at = html.indexOf(marker);
    assert.ok(at >= 0, `${marker} is rendered`);
    return at;
  });
  const sorted = [...order].sort((a, b) => a - b);
  assert.deepEqual(order, sorted, 'sections render in canonical order');
  const h1 = html.indexOf('Jual Beli dan Terhubung dalam Komunitas Koi');
  assert.ok(h1 >= 0 && h1 < order[0], 'brand hero precedes the pillars');
});
