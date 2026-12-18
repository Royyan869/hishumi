// S8-2A / W1 / 3B — HTTP status, canonical URL, single-route behavior, and the
// public content list of the public profile route `/profile/[id]`.
//
// Proves against the REAL production server (`next start`) that:
//   - a valid public profile id              -> 200 with the canonical identity
//   - a profile with public content          -> content cards link to /post/[id]
//   - a profile without content              -> honest empty state
//   - a content-list endpoint failure        -> profile still 200 + inline note
//   - a degraded (suspended) profile         -> 200 with a redacted identity
//     and NO content-list fetch/section
//   - a profile with empty optional fields   -> 200, honestly
//   - an unknown / invalid id                -> 404 with a not-found title
//   - an unreachable upstream API            -> 5xx with a distinct error title
//   - the canonical URL is https /profile/:id (link rel=canonical + og:url)
//   - the legacy `/user/:id` is NOT a route (4004) — one canonical profile route
//   - a bid-history username links to /profile/{id} AND that destination works
//   - no internal profile link emits `/user/:id`
//   - no raw UUID is ever DISPLAYED as identity
//   - no web mutation form is rendered
//   - degraded identities are noindex
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a prior
// `npm run build` (the test asserts .next/BUILD_ID exists).
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or a real device.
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

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const ACTIVE_ID = '11111111-1111-1111-1111-111111111111';
const SELLER_ID = '22222222-2222-2222-2222-222222222222';
const DEGRADED_ID = '33333333-3333-3333-3333-333333333333';
const EMPTY_ID = '44444444-4444-4444-4444-444444444444';
const CONTENTS_FAIL_ID = '77777777-7777-7777-7777-777777777777';
const FORSALE_FAIL_ID = '88888888-8888-8888-8888-888888888888';
const AUCTIONS_FAIL_ID = '89898989-8989-8989-8989-898989898989';
const NO_LISTINGS_ID = '81818181-8181-8181-8181-818181818181';
const NO_AUCTIONS_ID = '82828282-8282-8282-8282-828282828282';
const AUCTION_ID = '55555555-5555-5555-5555-555555555555';
const BIDDER_ID = '66666666-6666-6666-6666-666666666666';
const UNKNOWN_ID = '99999999-9999-9999-9999-999999999999';

const PROFILE_CONTENT_ITEM_ID = 'c1111111-1111-1111-1111-111111111111';
const PROFILE_CONTENT_ITEM_ID_2 = 'c2222222-2222-3333-4444-555555555555';
const SECRET_CONTENT_CAPTION = 'KONTEN-RAHASIA-JANGAN-BOCOR';

const PROFILE_FOR_SALE_ID_1 = 'f1111111-1111-1111-1111-111111111111';
const PROFILE_FOR_SALE_ID_2 = 'f2222222-2222-3333-4444-555555555555';
const SECRET_FOR_SALE_TITLE = 'PRODUK-RAHASIA-JANGAN-BOCOR';

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

function profileBody(id, overrides = {}) {
  return {
    id,
    username: 'alice',
    followers_count: 12,
    following_count: 3,
    is_seller: false,
    roles: ['buyer'],
    created_at: iso(-86400000),
    identity: { id, username: 'alice', avatar_url: null, lifecycle: 'active' },
    ...overrides,
  };
}

const PROFILES = {
  [ACTIVE_ID]: profileBody(ACTIVE_ID, {
    bio: 'Halo, saya alice.',
    // Non-seller: only the personal layer exists.
    avatar_url: 'https://cdn.example.com/alice-avatar.jpg',
  }),
  [SELLER_ID]: profileBody(SELLER_ID, {
    username: 'farmseller',
    store_name: 'Koi Farm',
    is_seller: true,
    seller_tier: 'pro',
    bio: 'Penjual koi terpercaya.',
    public_origin_line: 'Bandung, Jawa Barat',
    social_media: {
      instagram_handle: '@koi.farm',
      facebook_handle: 'Koi Farm',
      twitter_handle: null,
      tiktok_handle: null,
    },
    // Seller: both personal and store layers exist.
    avatar_url: 'https://cdn.example.com/seller-avatar.jpg',
    store_image_url: 'https://cdn.example.com/seller-store.jpg',
    cover_photo_url: 'https://cdn.example.com/cover.jpg',
    identity: { id: SELLER_ID, username: 'farmseller', avatar_url: null, lifecycle: 'active' },
  }),
  [EMPTY_ID]: profileBody(EMPTY_ID, { username: 'plain', created_at: null }),
  [CONTENTS_FAIL_ID]: profileBody(CONTENTS_FAIL_ID, { username: 'failposts' }),
  [FORSALE_FAIL_ID]: profileBody(FORSALE_FAIL_ID, {
    username: 'failforsale',
    is_seller: true,
    identity: { id: FORSALE_FAIL_ID, username: 'failforsale', avatar_url: null, lifecycle: 'active' },
  }),
  [AUCTIONS_FAIL_ID]: profileBody(AUCTIONS_FAIL_ID, {
    username: 'failauctions',
    is_seller: true,
    identity: { id: AUCTIONS_FAIL_ID, username: 'failauctions', avatar_url: null, lifecycle: 'active' },
  }),
  [NO_LISTINGS_ID]: profileBody(NO_LISTINGS_ID, {
    username: 'nosales',
    is_seller: true,
    identity: { id: NO_LISTINGS_ID, username: 'nosales', avatar_url: null, lifecycle: 'active' },
  }),
  [NO_AUCTIONS_ID]: profileBody(NO_AUCTIONS_ID, {
    username: 'noauctions',
    is_seller: true,
    identity: { id: NO_AUCTIONS_ID, username: 'noauctions', avatar_url: null, lifecycle: 'active' },
  }),
  // Suspended: the backend still emits username/store/bio, but lifecycle is
  // degraded — the web must redact the identity and suppress sensitive sections.
  [DEGRADED_ID]: profileBody(DEGRADED_ID, {
    username: 'secret_user',
    store_name: 'Secret Farm',
    is_seller: true,
    bio: 'rahasia',
    cover_photo_url: 'https://cdn.example.com/secret.jpg',
    identity: { id: DEGRADED_ID, username: 'secret_user', avatar_url: null, lifecycle: 'unavailable' },
  }),
  [BIDDER_ID]: profileBody(BIDDER_ID, { username: 'bidder_user' }),
};

const AUCTION_DETAIL = {
  id: AUCTION_ID,
  seller_id: SELLER_ID,
  product_id: AUCTION_ID,
  title: 'Fixture Lelang Profil',
  description: '',
  start_price: 1000000,
  bid_increment: 50000,
  buy_now_price: null,
  start_at: iso(-3600 * 1000),
  end_at: iso(3600 * 1000),
  current_bid: 1200000,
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
  auction: null,
  public_origin_line: '',
  bid_count: 1,
};

const AUCTION_BIDS = {
  auction_id: AUCTION_ID,
  bids: [
    {
      id: 'bid-1',
      auction_id: AUCTION_ID,
      bidder_id: BIDDER_ID,
      amount: 1200000,
      created_at: iso(-60000),
      bidder: { id: BIDDER_ID, username: 'bidder_user', avatar_url: null, lifecycle: 'active' },
    },
  ],
  count: 1,
  total: 1,
};

// Canonical GET /auctions?seller_id=... items (AuctionDetail list serializer).
// SELLER_ID gets two scheduled/active auctions; DEGRADED_ID is an ADVERSARIAL
// case — the stub would serve auctions, but the web must never fetch for a
// degraded identity. `next_cursor`/`has_more` are on the wire but must never
// be rendered by the web.
const PROFILE_AUCTION_ID_1 = 'a1111111-1111-1111-1111-111111111111';
const PROFILE_AUCTION_ID_2 = 'a2222222-2222-3333-4444-555555555555';
const SECRET_AUCTION_TITLE = 'LELANG-RAHASIA-JANGAN-BOCOR';

const SELLER_AUCTIONS = {
  data: [
    {
      id: PROFILE_AUCTION_ID_1,
      seller_id: SELLER_ID,
      product_id: PROFILE_AUCTION_ID_1,
      title: 'Lelang Kohaku Premium',
      description: 'Fixture lelang profil.',
      start_price: 1000000,
      bid_increment: 50000,
      buy_now_price: null,
      start_at: iso(-3600 * 1000),
      end_at: iso(3600 * 1000),
      current_bid: 1250000,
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
      media: [
        {
          id: 'au-media-1',
          type: 'image',
          url: 'https://cdn.example.com/au1.jpg',
          position: 0,
          thumbnail_url: 'https://cdn.example.com/au1-thumb.jpg',
          width: 800,
          height: 600,
          duration_ms: null,
          status: 'ready',
          created_at: iso(-7200 * 1000),
        },
      ],
      media_urls: ['https://cdn.example.com/au1.jpg'],
      auction: null,
      bid_count: 3,
    },
    {
      id: PROFILE_AUCTION_ID_2,
      seller_id: SELLER_ID,
      product_id: PROFILE_AUCTION_ID_2,
      title: 'Lelang Sanke Terjadwal',
      description: 'Fixture lelang profil kedua.',
      start_price: 800000,
      bid_increment: 25000,
      buy_now_price: null,
      start_at: iso(86400000),
      end_at: iso(172800000),
      current_bid: null,
      current_winner_id: null,
      settlement_method: null,
      status: 'scheduled',
      lifecycle: 'active',
      seller_status: null,
      created_at: iso(-3600000),
      updated_at: iso(0),
      seller_username: 'farmseller',
      seller_farm_name: 'Koi Farm',
      seller_avatar_url: '',
      media: [],
      media_urls: [],
      auction: null,
      bid_count: 0,
    },
  ],
  next_cursor: 'opaque-cursor-never-rendered',
  has_more: true,
};

// Canonical GET /users/:id/posts items (PostResponse serializer — same
// shape as content detail). ACTIVE_ID gets two public items; the degraded
// profile gets an ADVERSARIAL item the web must never fetch or render.
const ACTIVE_CONTENTS = {
  data: [
    {
      id: PROFILE_CONTENT_ITEM_ID,
      author_id: ACTIVE_ID,
      caption: 'Koi pertama saya',
      media: [
        {
          id: 'media-1',
          url: 'https://cdn.example.com/p1.jpg',
          type: 'image',
          position: 0,
          thumbnail_url: 'https://cdn.example.com/p1-thumb.jpg',
          status: 'ready',
        },
      ],
      visibility: 'public',
      status: 'active',
      lifecycle: 'active',
      created_at: iso(-86400000),
      updated_at: iso(-86400000),
      engagement: { likeCount: 3, commentCount: 1 },
    },
    {
      id: PROFILE_CONTENT_ITEM_ID_2,
      author_id: ACTIVE_ID,
      caption: 'Kolam koi saya',
      media: [],
      visibility: 'public',
      status: 'active',
      lifecycle: 'active',
      created_at: iso(-172800000),
      updated_at: iso(-172800000),
      engagement: { likeCount: 0, commentCount: 0 },
    },
  ],
  next_cursor: null,
  has_more: false,
};

const EMPTY_CONTENTS = { data: [], next_cursor: null, has_more: false };

// Canonical GET /for-sale?seller_id=... items (ForSaleDetail list serializer).
// SELLER_ID gets two active listings; DEGRADED_ID is an ADVERSARIAL case —
// the stub would serve products, but the web must never fetch for a degraded
// identity. `total` is present on the wire (a backend minimum) but must never
// be rendered as an exact count by the web.
const SELLER_FOR_SALES = {
  for_sales: [
    {
      id: PROFILE_FOR_SALE_ID_1,
      product_id: PROFILE_FOR_SALE_ID_1,
      seller_id: SELLER_ID,
      title: 'Koi Kohaku Premium',
      description: 'Fixture produk profil.',
      media: [
        {
          id: 'fs-media-1',
          type: 'image',
          url: 'https://cdn.example.com/fs1.jpg',
          position: 0,
          thumbnail_url: 'https://cdn.example.com/fs1-thumb.jpg',
          width: 800,
          height: 600,
          duration: 0,
          status: 'ready',
          created_at: iso(-86400000),
        },
      ],
      media_urls: ['https://cdn.example.com/fs1.jpg'],
      variety: 'Kohaku',
      size_cm: 40,
      age_months: 12,
      gender: null,
      breeder: null,
      bloodline: null,
      certificates: null,
      price: 2500000,
      quantity: 1,
      negotiation_enabled: false,
      visibility: 'public',
      status: 'active',
      lifecycle: 'active',
      seller_status: null,
      preparation_time: null,
      published_at: iso(-86400000),
      sold_at: null,
      withdrawn_at: null,
      created_at: iso(-86400000),
      updated_at: iso(0),
      seller_username: 'farmseller',
      seller_farm_name: 'Koi Farm',
      seller_avatar_url: '',
      for_sale: null,
    },
    {
      id: PROFILE_FOR_SALE_ID_2,
      product_id: PROFILE_FOR_SALE_ID_2,
      seller_id: SELLER_ID,
      title: 'Koi Sanke Juara',
      description: 'Fixture produk profil kedua.',
      media: [],
      media_urls: [],
      variety: 'Sanke',
      size_cm: null,
      age_months: null,
      gender: null,
      breeder: null,
      bloodline: null,
      certificates: null,
      price: 1750000,
      quantity: 2,
      negotiation_enabled: true,
      visibility: 'public',
      status: 'active',
      lifecycle: 'active',
      seller_status: null,
      preparation_time: null,
      published_at: iso(-172800000),
      sold_at: null,
      withdrawn_at: null,
      created_at: iso(-172800000),
      updated_at: iso(0),
      seller_username: 'farmseller',
      seller_farm_name: 'Koi Farm',
      seller_avatar_url: '',
      for_sale: null,
    },
  ],
  page: 1,
  limit: 6,
  // Backend contract: `total` is a MINIMUM (len of page), never an exact count.
  total: 2,
};

const EMPTY_FOR_SALES = { for_sales: [], page: 1, limit: 6, total: 0 };
const EMPTY_AUCTIONS = { data: [], next_cursor: null, has_more: false };

const DEGRADED_ADVERSARIAL_CONTENTS = {
  data: [
    {
      id: 'c9999999-9999-9999-9999-999999999999',
      author_id: DEGRADED_ID,
      caption: SECRET_CONTENT_CAPTION,
      media: [],
      visibility: 'public',
      status: 'active',
      lifecycle: 'active',
      created_at: iso(-86400000),
      updated_at: iso(-86400000),
    },
  ],
  next_cursor: null,
  has_more: false,
};

const state = { api: null, apiPort: 0, web: null, webBase: '', requests: [] };

function resetRequests() {
  state.requests = [];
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
    const segments = url.pathname.split('/').filter(Boolean);
    res.setHeader('content-type', 'application/json');
    const json = (status, body) => {
      res.writeHead(status);
      res.end(JSON.stringify(body));
    };

    // /api/v1/auctions?seller_id=... — the canonical public seller discovery
    // (scheduled/active only). Matched BEFORE the detail branch (which serves
    // /auctions/:id without a seller_id query).
    if (segments.join('/') === 'api/v1/auctions') {
      const sellerId = url.searchParams.get('seller_id');
      if (sellerId === AUCTIONS_FAIL_ID) {
        return json(500, { success: false, error: { code: 'INTERNAL' } });
      }
      if (sellerId === SELLER_ID) {
        return json(200, { success: true, data: SELLER_AUCTIONS });
      }
      // Every other seller (including adversarial DEGRADED_ID and unknown
      // ids) gets an honest empty list — never another seller's auctions.
      return json(200, { success: true, data: EMPTY_AUCTIONS });
    }

    if (segments.includes('auctions')) {
      const isBids = segments[segments.length - 1] === 'bids';
      if (isBids) return json(200, { success: true, data: AUCTION_BIDS });
      if (segments[segments.length - 1] === AUCTION_ID) {
        return json(200, { success: true, data: AUCTION_DETAIL });
      }
      return json(404, { success: false, error: { code: 'NOT_FOUND' } });
    }

    // /api/v1/for-sale?seller_id=... — the canonical public seller page.
    // Matched before the users branch (path contains no `users` segment).
    if (segments.join('/') === 'api/v1/for-sale') {
      const sellerId = url.searchParams.get('seller_id');
      if (sellerId === FORSALE_FAIL_ID) {
        return json(500, { success: false, error: { code: 'INTERNAL' } });
      }
      if (sellerId === SELLER_ID) {
        return json(200, { success: true, data: SELLER_FOR_SALES });
      }
      // Every other seller (including adversarial DEGRADED_ID and unknown
      // ids) gets an honest empty list — never another seller's products.
      return json(200, { success: true, data: EMPTY_FOR_SALES });
    }

    if (segments.includes('users')) {
      // /api/v1/users/:id/posts — matched BEFORE the profile detail route
      // (the posts path also contains a `users` segment and ends in
      // `posts`, not the id).
      if (segments[segments.length - 1] === 'posts') {
        const parentId = segments[segments.length - 2];
        if (parentId === CONTENTS_FAIL_ID) {
          return json(500, { success: false, error: { code: 'INTERNAL' } });
        }
        if (parentId === ACTIVE_ID) return json(200, { success: true, data: ACTIVE_CONTENTS });
        // Adversarial: the stub would happily serve content for the degraded
        // profile, but the web must never fetch it (no section is rendered).
        if (parentId === DEGRADED_ID) {
          return json(200, { success: true, data: DEGRADED_ADVERSARIAL_CONTENTS });
        }
        // All other known profiles (and unknown ids) get an honest empty list,
        // mirroring the backend's unknown-user behavior (200 empty, not 404).
        return json(200, { success: true, data: EMPTY_CONTENTS });
      }

      const id = segments[segments.length - 1];
      if (PROFILES[id]) return json(200, { success: true, data: PROFILES[id] });
      return json(404, { success: false, error: { code: 'NOT_FOUND' } });
    }

    return json(404, { success: false, error: { code: 'NOT_FOUND' } });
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

/** Canonical profile route. */
const profilePage = (id) => fetchPage(`${state.webBase}/profile/${id}`);

/** Visible text only: scripts/styles dropped, all tags stripped. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ');
}

// ── HTTP status contract (canonical route) ──────────────────────────────────

test('valid public profile -> 200 with the username as identity', async () => {
  const { status, html } = await profilePage(ACTIVE_ID);
  assert.equal(status, 200);
  assert.match(html, /@alice/);
  assert.match(html, /Halo, saya alice\./);
});

test('profile sidebar carries the shared four-item navigation without marking Komunitas active', async () => {
  const { status, html } = await profilePage(ACTIVE_ID);
  assert.equal(status, 200);
  const match = html.match(/<nav[^>]*aria-label="Jelajahi HiShumi"[^>]*>[\s\S]*?<\/nav>/);
  assert.ok(match, 'Jelajahi HiShumi sidebar renders on profile');
  const sidebar = match[0];
  const links = [...sidebar.matchAll(/<a\b([^>]*)>([\s\S]*?)<\/a>/g)].map(([, attrs, body]) => ({
    href: (attrs.match(/href="([^"]*)"/) ?? [])[1],
    label: visibleText(body).trim(),
    current: (attrs.match(/aria-current="([^"]*)"/) ?? [])[1] ?? null,
  }));
  assert.deepEqual(links, [
    { href: '/', label: 'Beranda', current: null },
    { href: '/for-sale', label: 'For Sale', current: null },
    { href: '/auction', label: 'Lelang', current: null },
    { href: '/post', label: 'Komunitas', current: null },
  ]);
  const text = visibleText(sidebar);
  assert.doesNotMatch(text, /\bCari\b/, 'Cari is removed from the sidebar');
  assert.ok(!sidebar.includes('href="/search"'), 'no /search href in the sidebar');
  assert.doesNotMatch(sidebar, /aria-current="page"/, 'no link is marked active on profile');
});

test('seller profile -> localized tabs and Tentang content follow the public profile contract', async () => {
  const { status, html, title } = await profilePage(SELLER_ID);
  assert.equal(status, 200);
  assert.match(title ?? '', /Koi Farm/);
  assert.match(html, /Koi Farm/);
  assert.match(html, /@farmseller/);
  assert.match(visibleText(html), /Penjual Pro/);
  assert.match(visibleText(html), /12/);
  assert.match(visibleText(html), /3/);

  assert.match(html, /<button[^>]*aria-selected="true"[^>]*>Koleksi<\/button>/);
  assert.match(html, /<button[^>]*aria-selected="false"[^>]*>Postingan<\/button>/);
  assert.match(html, />Ulasan<\/button>/);
  assert.match(html, />Tentang<\/button>/);
  assert.equal((html.match(/<button[^>]*role="tab"/g) ?? []).length, 8);
  assert.match(html, /aria-label="Konten profil"[^>]*role="tablist"/);
  assert.match(html, />Dijual</);
  assert.match(html, />Lelang</);

  // Header identity remains, while profile details are rendered by Tentang.
  assert.match(visibleText(html), /Penjual koi terpercaya\./);
  assert.match(visibleText(html), /Bandung, Jawa Barat/);
  assert.match(visibleText(html), /Desember 2026/);
  assert.match(visibleText(html), /@koi\.farm/);
  assert.match(visibleText(html), /Koi Farm/);
});

test('seller avatar: both store and personal layers render', async () => {
  const { status, html } = await profilePage(SELLER_ID);
  assert.equal(status, 200);
  assert.match(html, /<img[^>]*src="https:\/\/cdn\.example\.com\/seller-store\.jpg"/, 'the seller store layer renders');
  assert.match(html, /<img[^>]*src="https:\/\/cdn\.example\.com\/seller-avatar\.jpg"/, 'the seller personal layer renders');
});

test('non-seller avatar: only the personal layer renders', async () => {
  const { status, html } = await profilePage(ACTIVE_ID);
  assert.equal(status, 200);
  assert.match(html, /<img[^>]*src="https:\/\/cdn\.example\.com\/alice-avatar\.jpg"/, 'the personal layer renders');
  assert.doesNotMatch(html, /seller-store\.jpg/, 'no seller store layer is fabricated');
});

test('non-seller without an avatar renders the canonical person fallback', async () => {
  const { status, html } = await profilePage(EMPTY_ID);
  assert.equal(status, 200);
  assert.ok(html.includes('M12 12a4.5 4.5'), 'the canonical person fallback glyph renders');
});

test('profile cover: uploaded cover never renders the default behind it', async () => {
  const { status, html } = await profilePage(SELLER_ID);
  assert.equal(status, 200);
  assert.match(html, /<img[^>]*src="https:\/\/cdn\.example\.com\/cover\.jpg"/, 'the uploaded cover is the rendered image');
  assert.doesNotMatch(html, /cover_profile\.png/, 'the official default must not be painted behind an uploaded cover');
  assert.ok(
    html.includes('class="relative aspect-[9/4] w-full overflow-hidden bg-surface"'),
    'cover wrapper uses the 9:4 aspect ratio without a fixed height',
  );
});

test('profile cover: confirmed missing renders the official default', async () => {
  // Use a seller fixture without a cover: the pre-existing non-seller
  // SellerDualAvatar crash is outside the cover scope and would mask the
  // cover assertion. `NO_LISTINGS_ID` is an active seller with no cover.
  const { status, html } = await profilePage(NO_LISTINGS_ID);
  assert.equal(status, 200);
  assert.match(html, /<img[^>]*src="\/cover_profile\.png"/, 'a confirmed missing cover renders the official default');
});

test('non-seller profile -> Post and Tentang tabs are rendered, with Post selected', async () => {
  const { status, html } = await profilePage(ACTIVE_ID);
  assert.equal(status, 200);
  assert.match(html, /<button[^>]*aria-selected="true"[^>]*>Postingan<\/button>/);
  assert.match(html, />Tentang<\/button>/);
  assert.equal((html.match(/<button[^>]*role="tab"/g) ?? []).length, 3);
  assert.doesNotMatch(html, />Koleksi</);
  assert.doesNotMatch(html, /<button[^>]*role="tab"[^>]*>Koleksi<\/button>/);
  assert.doesNotMatch(html, /<button[^>]*role="tab"[^>]*>Dijual<\/button>/);
  assert.doesNotMatch(html, /<button[^>]*role="tab"[^>]*>Lelang<\/button>/);
});

test('Tentang omits absent fields and shows its empty state', async () => {
  const { html } = await profilePage(EMPTY_ID);
  assert.match(html, />Tentang<\/button>/);
  assert.match(visibleText(html), /Belum ada informasi publik\./);
  assert.doesNotMatch(visibleText(html), /Lokasi/);
  assert.doesNotMatch(visibleText(html), /Media sosial/);
  assert.doesNotMatch(visibleText(html), /Bergabung/);
});

test('profile tabs expose keyboard and ARIA relationships', async () => {
  const { html } = await profilePage(SELLER_ID);
  assert.match(html, /role="tablist"/);
  assert.match(html, /role="tab"/);
  assert.match(html, /aria-controls="[^"]+"/);
  assert.match(html, /role="tabpanel"/);
  assert.match(html, /tabindex="0"/i);
  assert.match(html, /tabindex="-1"/i);
});

test('unknown id -> 404 with not-found title', async () => {
  const { status, title } = await profilePage(UNKNOWN_ID);
  assert.equal(status, 404);
  assert.match(title ?? '', /Pengguna tidak ditemukan/);
});

test('invalid id -> 404', async () => {
  const { status } = await profilePage('not-a-uuid');
  assert.equal(status, 404);
});

// ── Canonical URL / metadata ────────────────────────────────────────────────

test('canonical + og:url use the https /profile/:id URL', async () => {
  const { html } = await profilePage(ACTIVE_ID);
  assert.match(
    html,
    new RegExp(`<link rel="canonical" href="https://hishumi.com/profile/${ACTIVE_ID}"`),
    'link rel=canonical must be the https /profile/:id URL',
  );
  assert.match(
    html,
    new RegExp(`<meta property="og:url" content="https://hishumi.com/profile/${ACTIVE_ID}"`),
    'og:url must be the https /profile/:id URL',
  );
  assert.doesNotMatch(html, /canonical" href="[^"]*\/user\//, 'no /user/ canonical');
});

// ── Single canonical route: no legacy /user/:id route ───────────────────────

test('legacy /user/:id is NOT a profile route -> 404 (no alternate authority)', async () => {
  const { status, html } = await fetchPage(`${state.webBase}/user/${BIDDER_ID}`);
  assert.equal(status, 404, '/user/:id must not serve a profile');
  assert.doesNotMatch(html, /@bidder_user/, 'no profile identity leaks from the removed route');
});

// ── Degraded identity ───────────────────────────────────────────────────────

test('degraded profile -> 200 redacted tombstone; username and media never shown', async () => {
  const { status, html } = await profilePage(DEGRADED_ID);
  assert.equal(status, 200, 'a suspended account is still 200, not 404');
  const text = visibleText(html);
  assert.match(text, /Pengguna tidak tersedia/);
  assert.ok(!text.includes('secret_user'), 'degraded username must never be displayed');
  assert.ok(!text.includes('Secret Farm'), 'degraded store name must never be displayed');
  assert.ok(!html.includes('cdn.example.com/secret.jpg'), 'degraded cover must not be rendered');
  assert.match(html, /<img[^>]*src="\/cover_profile\.png"/, 'a redacted identity renders the official public placeholder');
  assert.doesNotMatch(html, /Pengikut/, 'degraded profile hides the follower stats');
  assert.match(html, /<meta name="robots" content="noindex/, 'degraded profile is noindex');
});

// ── Empty optional fields ───────────────────────────────────────────────────

test('profile with empty optional fields -> 200, no fabricated data', async () => {
  const { status, html } = await profilePage(EMPTY_ID);
  assert.equal(status, 200);
  assert.match(html, /@plain/);
  assert.doesNotMatch(visibleText(html), /Penjual (Pro|Elite)/);
  assert.doesNotMatch(html, /Instagram|Facebook|Twitter|TikTok/);
});

// ── Public identity (no raw UUID as identity) ───────────────────────────────

test('raw profile UUID is never displayed as identity', async () => {
  const { html } = await profilePage(SELLER_ID);
  assert.ok(
    !visibleText(html).includes(SELLER_ID),
    'the account id is a URL key, never displayed text',
  );
});

// ── Auction bid-history -> canonical public profile ─────────────────────────

test('bid-history username links to /profile/{id} (never /user/) and it resolves', async () => {
  const { status, html } = await fetchPage(`${state.webBase}/auction/${AUCTION_ID}`);
  assert.equal(status, 200);
  assert.match(html, /@bidder_user/);

  const hrefs = [...html.matchAll(/href="(\/profile\/[^"]+)"/g)].map((m) => m[1]);
  assert.ok(hrefs.includes(`/profile/${BIDDER_ID}`), 'bidder username must link to /profile/{id}');
  assert.ok(
    !html.includes(`href="/user/${BIDDER_ID}"`),
    'the bid history must not emit the legacy /user/ link',
  );

  const destination = await fetchPage(`${state.webBase}/profile/${BIDDER_ID}`);
  assert.equal(destination.status, 200, 'the linked public profile must resolve');
  assert.match(destination.html, /@bidder_user/);
});

// ── Read-only boundary ──────────────────────────────────────────────────────

test('active profile -> app-only affordances, no web mutation form', async () => {
  const { html } = await profilePage(ACTIVE_ID);
  assert.match(html, /Ikuti/);
  assert.match(html, /Kirim pesan/);
  assert.doesNotMatch(html, /<form[^>]*method="post"/i, 'the web never posts a mutation');
});

test('Follow and message buttons are truly disabled with no active deep link', async () => {
  const { html } = await profilePage(ACTIVE_ID);
  assert.match(html, /<button[^>]*disabled[^>]*>\s*Ikuti\s*<\/button>/, 'Ikuti must carry disabled');
  assert.match(
    html,
    /<button[^>]*disabled[^>]*>\s*Kirim pesan\s*<\/button>/,
    'Kirim pesan must carry disabled',
  );
  assert.doesNotMatch(html, /hishumi:\/\//, 'no custom-scheme deep link on the page');
  assert.doesNotMatch(html, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
});

// ── Public content list (GET /users/:id/posts) ───────────────────────────

test('profile with public content -> cards render and link to /post/[id]', async () => {
  const { status, html } = await profilePage(ACTIVE_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Koi pertama saya/, 'first content caption renders');
  assert.match(text, /Kolam koi saya/, 'second content caption renders');
  assert.ok(
    html.includes(`href="/post/${PROFILE_CONTENT_ITEM_ID}"`),
    'content card links to the canonical content detail route',
  );
  assert.ok(
    html.includes(`href="/post/${PROFILE_CONTENT_ITEM_ID_2}"`),
    'every content card links to its detail route',
  );
  assert.match(text, /3 suka/, 'engagement renders only from the wire');
  assert.ok(!text.includes(ACTIVE_ID), 'raw author UUID is never displayed');
});

test('content list uses the canonical endpoint with the small page limit', async () => {
  resetRequests();
  await profilePage(ACTIVE_ID);
  const postsCalls = state.requests.filter((u) => u.includes('/posts'));
  assert.equal(postsCalls.length, 1, 'exactly one content-list request');
  assert.ok(
    postsCalls[0].startsWith(`/api/v1/users/${ACTIVE_ID}/posts`),
    `canonical path, got ${postsCalls[0]}`,
  );
  const keys = [...new URL(postsCalls[0], 'http://x').searchParams.keys()];
  assert.deepEqual(keys, ['limit'], 'only the canonical limit param is sent');
});

test('profile without content -> honest empty state, no fabricated cards', async () => {
  const { status, html } = await profilePage(EMPTY_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Belum ada postingan\./);
  assert.ok(!html.includes('href="/post/'), 'no content card is invented');
  assert.ok(!text.includes('Koi pertama saya'), 'no content leaked from another profile');
});

test('content-list failure -> profile still 200 with identity + inline note, no fake posts', async () => {
  const { status, html } = await profilePage(CONTENTS_FAIL_ID);
  assert.equal(status, 200, 'a content-list failure must not change the profile status');
  const text = visibleText(html);
  assert.match(text, /@failposts/, 'the profile identity still renders');
  assert.match(text, /Postingan tidak dapat dimuat saat ini/, 'inline failure note is shown');
  assert.ok(!text.includes('Belum ada postingan'), 'a failure is not an empty list');
  assert.ok(!html.includes('href="/post/'), 'no content card is invented on failure');
});

test('unknown profile -> 404 even though the content list would return empty', async () => {
  const { status, html } = await profilePage(UNKNOWN_ID);
  assert.equal(status, 404, 'the profile read is the identity gate');
  assert.ok(!html.includes('href="/post/'), 'no content list leaks on a 404 profile');
});

test('degraded profile -> content list is never fetched and never rendered', async () => {
  resetRequests();
  const { status, html } = await profilePage(DEGRADED_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.ok(
    !text.includes(SECRET_CONTENT_CAPTION),
    'adversarial content for a degraded author must never render',
  );
  assert.ok(!html.includes('href="/post/'), 'no content section on a degraded profile');
  const postsCalls = state.requests.filter((u) => u.includes('/posts'));
  assert.equal(postsCalls.length, 0, 'the content list is never fetched for a degraded identity');
});

// ── Public For Sale list (GET /for-sale?seller_id=) ─────────────────────────

test('seller profile with public listings -> cards render and link to /for-sale/[id]', async () => {
  const { status, html } = await profilePage(SELLER_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Koi Kohaku Premium/, 'first listing title renders');
  assert.match(text, /Koi Sanke Juara/, 'second listing title renders');
  assert.ok(
    html.includes(`href="/for-sale/${PROFILE_FOR_SALE_ID_1}"`),
    'listing card links to the canonical For Sale detail route',
  );
  assert.ok(
    html.includes(`href="/for-sale/${PROFILE_FOR_SALE_ID_2}"`),
    'every listing card links to its detail route',
  );
  assert.match(text, /2\.500\.000/, 'price renders from the wire');
});

test('for-sale list uses the canonical seller_id endpoint with the small page limit', async () => {
  resetRequests();
  await profilePage(SELLER_ID);
  const forSaleCalls = state.requests.filter((u) => u.includes('/for-sale'));
  assert.equal(forSaleCalls.length, 1, 'exactly one For Sale list request');
  assert.ok(
    forSaleCalls[0].startsWith('/api/v1/for-sale?'),
    `canonical path, got ${forSaleCalls[0]}`,
  );
  const params = new URL(forSaleCalls[0], 'http://x').searchParams;
  assert.deepEqual([...params.keys()].sort(), ['limit', 'seller_id'], 'only limit + seller_id');
  assert.equal(params.get('seller_id'), SELLER_ID, 'seller_id is the profile id');
  assert.equal(params.get('limit'), '6', 'explicit small first-page limit');
});

test('non-seller profile -> for-sale list is never fetched and no section renders', async () => {
  resetRequests();
  const { status, html } = await profilePage(ACTIVE_ID);
  assert.equal(status, 200);
  assert.ok(!html.includes('href="/for-sale/'), 'no For Sale section on a non-seller profile');
  assert.ok(!visibleText(html).includes('Belum ada produk For Sale'), 'no empty section on a non-seller');
  const forSaleCalls = state.requests.filter((u) => u.includes('/for-sale'));
  assert.equal(forSaleCalls.length, 0, 'the For Sale list is never fetched for a non-seller');
});

test('seller without public listings -> honest empty state, no fabricated cards', async () => {
  const { status, html } = await profilePage(NO_LISTINGS_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Belum ada produk For Sale\./);
  assert.ok(!html.includes('href="/for-sale/'), 'no listing card is invented');
  assert.ok(!text.includes('Koi Kohaku Premium'), 'no listing leaked from another seller');
});

test('for-sale list failure -> profile still 200 with identity + inline note, no fake listings', async () => {
  const { status, html } = await profilePage(FORSALE_FAIL_ID);
  assert.equal(status, 200, 'a For Sale list failure must not change the profile status');
  const text = visibleText(html);
  assert.match(text, /@failforsale/, 'the profile identity still renders');
  assert.match(text, /Produk For Sale tidak dapat dimuat saat ini/, 'inline failure note is shown');
  assert.ok(!text.includes('Belum ada produk For Sale'), 'a failure is not an empty list');
  assert.ok(!html.includes('href="/for-sale/'), 'no listing card is invented on failure');
});

test('degraded seller profile -> For Sale list is never fetched and never rendered', async () => {
  resetRequests();
  const { status, html } = await profilePage(DEGRADED_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.ok(
    !text.includes(SECRET_FOR_SALE_TITLE),
    'adversarial listing for a degraded seller must never render',
  );
  assert.ok(!html.includes('href="/for-sale/'), 'no For Sale section on a degraded profile');
  const forSaleCalls = state.requests.filter((u) => u.includes('/for-sale'));
  assert.equal(forSaleCalls.length, 0, 'the For Sale list is never fetched for a degraded identity');
});

test('seller profile never renders `total` as an exact product count', async () => {
  const { html } = await profilePage(SELLER_ID);
  const text = visibleText(html);
  // The wire carries `total: 2` (a backend MINIMUM). The web must never
  // present it as "2 produk" / "total 2" style exact-count claim.
  assert.doesNotMatch(text, /total/i, 'the backend minimum `total` is never displayed');
});

// ── Public Auction list (GET /auctions?seller_id=) ──────────────────────────

test('seller profile with public auctions -> cards render and link to /auction/[id]', async () => {
  const { status, html } = await profilePage(SELLER_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Lelang Kohaku Premium/, 'first auction title renders');
  assert.match(text, /Lelang Sanke Terjadwal/, 'second auction title renders');
  assert.ok(
    html.includes(`href="/auction/${PROFILE_AUCTION_ID_1}"`),
    'auction card links to the canonical Auction detail route',
  );
  assert.ok(
    html.includes(`href="/auction/${PROFILE_AUCTION_ID_2}"`),
    'every auction card links to its detail route',
  );
  // Active auctions intentionally omit a status badge; the card presents the
  // live price instead. Scheduled auctions expose the backend-derived label.
  assert.match(text, /Terjadwal/, 'scheduled status renders from the wire');
  assert.match(text, /1\.250\.000/, 'current bid renders from the wire');
});

test('auction list uses the canonical seller_id endpoint with the small page limit', async () => {
  resetRequests();
  await profilePage(SELLER_ID);
  const auctionCalls = state.requests.filter((u) => u.startsWith('/api/v1/auctions?'));
  assert.equal(auctionCalls.length, 1, 'exactly one Auction list request');
  const params = new URL(auctionCalls[0], 'http://x').searchParams;
  assert.deepEqual([...params.keys()].sort(), ['limit', 'seller_id'], 'only limit + seller_id');
  assert.equal(params.get('seller_id'), SELLER_ID, 'seller_id is the profile id');
  assert.equal(params.get('limit'), '6', 'explicit small first-page limit');
});

test('non-seller profile -> auction list is never fetched and no section renders', async () => {
  resetRequests();
  const { status, html } = await profilePage(ACTIVE_ID);
  assert.equal(status, 200);
  assert.ok(!html.includes('href="/auction/'), 'no Auction section on a non-seller profile');
  assert.ok(!visibleText(html).includes('Belum ada lelang'), 'no empty section on a non-seller');
  const auctionCalls = state.requests.filter((u) => u.startsWith('/api/v1/auctions?'));
  assert.equal(auctionCalls.length, 0, 'the Auction list is never fetched for a non-seller');
});

test('seller without public auctions -> honest empty state, no fabricated cards', async () => {
  const { status, html } = await profilePage(NO_AUCTIONS_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.match(text, /Belum ada lelang\./);
  assert.ok(!html.includes('href="/auction/'), 'no auction card is invented');
  assert.ok(!text.includes('Lelang Kohaku Premium'), 'no auction leaked from another seller');
});

test('auction list failure -> profile still 200 with identity + inline note, no fake auctions', async () => {
  const { status, html } = await profilePage(AUCTIONS_FAIL_ID);
  assert.equal(status, 200, 'an Auction list failure must not change the profile status');
  const text = visibleText(html);
  assert.match(text, /@failauctions/, 'the profile identity still renders');
  assert.match(text, /Lelang tidak dapat dimuat saat ini/, 'inline failure note is shown');
  assert.ok(!text.includes('Belum ada lelang'), 'a failure is not an empty list');
  assert.ok(!html.includes('href="/auction/'), 'no auction card is invented on failure');
});

test('degraded seller profile -> Auction list is never fetched and never rendered', async () => {
  resetRequests();
  const { status, html } = await profilePage(DEGRADED_ID);
  assert.equal(status, 200);
  const text = visibleText(html);
  assert.ok(
    !text.includes(SECRET_AUCTION_TITLE),
    'adversarial auction for a degraded seller must never render',
  );
  assert.ok(!html.includes('href="/auction/'), 'no Auction section on a degraded profile');
  const auctionCalls = state.requests.filter((u) => u.startsWith('/api/v1/auctions?'));
  assert.equal(auctionCalls.length, 0, 'the Auction list is never fetched for a degraded identity');
});

test('auction list never renders cursor or has_more as visible facts', async () => {
  const { html } = await profilePage(SELLER_ID);
  const text = visibleText(html);
  // The wire carries next_cursor + has_more=true; the web reads neither as UI.
  assert.ok(!text.includes('opaque-cursor'), 'the opaque cursor string is never displayed');
  assert.doesNotMatch(text, /has_more|load more|muat lebih/i, 'no pagination metadata is rendered');
});

// ── Upstream failure ────────────────────────────────────────────────────────

test('unreachable upstream -> 5xx with error title (distinct from not-found)', async () => {
  await new Promise((r) => state.api.close(r));
  state.api = null;

  let result;
  const deadline = Date.now() + 15000;
  for (;;) {
    result = await profilePage(ACTIVE_ID);
    if (result.status >= 500) break;
    if (Date.now() > deadline) break;
    await delay(300);
  }
  assert.ok(result.status >= 500 && result.status < 600, `expected 5xx, got ${result.status}`);
  assert.match(result.title ?? '', /Gagal memuat profil/);
  assert.doesNotMatch(result.title ?? '', /tidak ditemukan/);
});
