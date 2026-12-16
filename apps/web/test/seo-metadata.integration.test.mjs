// S-3 — rendered social/metadata hygiene of every public route.
//
// Proves against the REAL production server (`next start`) that the emitted
// HTML head (not just the metadata declarations) carries:
//   - absolute, canonical social images (backend absolute URLs kept,
//     root-relative backend paths resolved against the apex origin)
//   - the brand fallback image wherever content has no usable media
//   - root Open Graph/Twitter defaults on pages without their own block
//   - route-specific overrides that replace the root defaults
//   - consistent Twitter cards (summary_large_image with an image)
//   - noindex,follow on the global 404
//   - no preview/localhost/Railway/www hosts anywhere in head output
//   - S-1 canonicals and S-2 sitemap/robots unchanged (regression)
//
// NOTE: upstream is a local STUB — this proves the web contract against the
// stub, not the real backend or production.
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a prior
// `npm run build`.
//
// Run: npm run build && node --test --test-concurrency=1 test/seo-metadata.integration.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const APEX = 'https://hishumi.com';
const FALLBACK = `${APEX}/app_logo.png`;
const CDN_POST = 'https://cdn.example.com/koi-thumb.jpg';
const CDN_FORSALE = 'https://cdn.example.com/produk.jpg';
const CDN_AUCTION = 'https://cdn.example.com/lelang.jpg';
const CDN_COVER = 'https://cdn.example.com/cover.jpg';

const POST_MEDIA_ID = '11111111-1111-1111-1111-111111111111';
const POST_BARE_ID = '22222222-2222-2222-2222-222222222222';
const SALE_ABS_ID = '33333333-3333-3333-3333-333333333333';
const SALE_REL_ID = '44444444-4444-4444-4444-444444444444';
const SALE_BARE_ID = '55555555-5555-5555-5555-555555555555';
const SALE_HTTP_ID = 'aaaaaaaa-1111-2222-3333-444444444444';
const AUCTION_MEDIA_ID = '66666666-6666-6666-6666-666666666666';
const AUCTION_BARE_ID = '77777777-7777-7777-7777-777777777777';
const PROFILE_COVER_ID = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa';
const PROFILE_BARE_ID = 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb';

const iso = (offsetMs) => new Date(Date.now() + offsetMs).toISOString();

function postBody(id, overrides = {}) {
  return {
    id,
    author_id: 'cccccccc-cccc-cccc-cccc-cccccccccccc',
    caption: `Caption fixture ${id}`,
    media: [],
    tags: [],
    location: null,
    visibility: 'public',
    status: 'active',
    lifecycle: 'active',
    created_at: iso(-86400000),
    updated_at: iso(-86400000),
    engagement: { likeCount: 0, commentCount: 0 },
    card: {
      id,
      type: 'post',
      caption: `Caption fixture ${id}`,
      lifecycle: 'active',
      created_at: iso(-86400000),
      author: { id: 'cccccccc-cccc-cccc-cccc-cccccccccccc', username: 'penulis', avatar_url: null, lifecycle: 'active' },
    },
    ...overrides,
  };
}

const POSTS = {
  [POST_MEDIA_ID]: postBody(POST_MEDIA_ID, {
    caption: 'Koi kohaku kesayangan sedang tumbuh sehat',
    media: [{ id: 'm1', url: 'https://cdn.example.com/koi.jpg', type: 'image', position: 0, thumbnail_url: CDN_POST, status: 'ready' }],
  }),
  [POST_BARE_ID]: postBody(POST_BARE_ID, { caption: 'Post tanpa media sama sekali' }),
};

function saleBody(id, overrides = {}) {
  return {
    id,
    product_id: id,
    seller_id: 'dddddddd-dddd-dddd-dddd-dddddddddddd',
    title: `Produk fixture ${id}`,
    description: `Deskripsi produk fixture ${id}.`,
    media: [],
    media_urls: [],
    variety: 'Kohaku',
    size_cm: 40,
    price: 1500000,
    quantity: 1,
    visibility: 'public',
    status: 'active',
    lifecycle: 'active',
    created_at: iso(-86400000),
    updated_at: iso(-86400000),
    for_sale: { thumbnail: null },
    public_origin_line: '',
    ...overrides,
  };
}

const SALES = {
  [SALE_ABS_ID]: saleBody(SALE_ABS_ID, {
    title: 'Kohaku Istimewa',
    media: [{ url: CDN_FORSALE, type: 'image' }],
  }),
  // Root-relative backend path: must resolve against the canonical apex.
  [SALE_REL_ID]: saleBody(SALE_REL_ID, {
    title: 'Kohaku Relatif',
    for_sale: { thumbnail: '/media/koi-thumb.jpg' },
  }),
  [SALE_BARE_ID]: saleBody(SALE_BARE_ID, { title: 'Produk Tanpa Foto' }),
  // Absolute HTTP media: must never be published (downgrade risk) — fallback.
  [SALE_HTTP_ID]: saleBody(SALE_HTTP_ID, {
    title: 'Produk HTTP',
    media: [{ url: 'http://cdn.example.com/plain.jpg', type: 'image' }],
  }),
};

function auctionBody(id, overrides = {}) {
  return {
    id,
    seller_id: 'dddddddd-dddd-dddd-dddd-dddddddddddd',
    product_id: id,
    title: `Lelang fixture ${id}`,
    description: `Deskripsi lelang fixture ${id}.`,
    start_price: 1000000,
    bid_increment: 50000,
    buy_now_price: null,
    start_at: iso(-3600 * 1000),
    end_at: iso(3600 * 1000),
    current_bid: null,
    current_winner_id: null,
    settlement_method: null,
    status: 'active',
    lifecycle: 'active',
    created_at: iso(-7200 * 1000),
    updated_at: iso(0),
    media: [],
    media_urls: [],
    auction: { thumbnail_url: null },
    public_origin_line: '',
    bid_count: 0,
    ...overrides,
  };
}

const AUCTIONS = {
  [AUCTION_MEDIA_ID]: auctionBody(AUCTION_MEDIA_ID, {
    title: 'Lelang Kohaku Meriah',
    media: [{ url: CDN_AUCTION, type: 'image' }],
  }),
  [AUCTION_BARE_ID]: auctionBody(AUCTION_BARE_ID, { title: 'Lelang Tanpa Foto' }),
};

function profileBody(id, overrides = {}) {
  return {
    id,
    username: `user_${id.slice(0, 4)}`,
    followers_count: 0,
    following_count: 0,
    is_seller: false,
    roles: ['buyer'],
    created_at: iso(-86400000),
    identity: { id, username: `user_${id.slice(0, 4)}`, avatar_url: null, lifecycle: 'active' },
    bio: `Bio fixture ${id}.`,
    avatar_url: null,
    cover_photo_url: null,
    ...overrides,
  };
}

const PROFILES = {
  [PROFILE_COVER_ID]: profileBody(PROFILE_COVER_ID, {
    username: 'koifarm',
    cover_photo_url: CDN_COVER,
    avatar_url: 'https://cdn.example.com/avatar.jpg',
  }),
  [PROFILE_BARE_ID]: profileBody(PROFILE_BARE_ID, { username: 'plainuser' }),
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

function json(res, status, body) {
  res.writeHead(status, { 'content-type': 'application/json' });
  res.end(JSON.stringify(body));
}

function envelope(data) {
  return { success: true, data };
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
    const segments = url.pathname.split('/').filter(Boolean);

    // Comments / bids / user lists first (their paths also contain the entity segment).
    if (segments[segments.length - 1] === 'comments') {
      return json(res, 200, envelope({ comments: [], limit: 20 }));
    }
    if (segments[segments.length - 1] === 'bids') {
      const auctionId = segments[segments.length - 2];
      return json(res, 200, envelope({ auction_id: auctionId, bids: [], count: 0, total: 0 }));
    }
    if (segments.includes('posts') && segments.includes('users')) {
      return json(res, 200, envelope({ data: [], next_cursor: null, has_more: false }));
    }
    if (url.pathname.includes('/ratings')) {
      return json(res, 500, { success: false, error: { code: 'INTERNAL' } });
    }

    if (url.pathname === '/api/v1/feed') {
      return json(res, 200, envelope({ data: [], next_cursor: null, has_more: false }));
    }
    if (url.pathname === '/api/v1/for-sale') {
      return json(res, 200, envelope({ for_sales: [], page: 1, limit: 12, total: 0, has_more: false }));
    }
    if (url.pathname === '/api/v1/auctions') {
      return json(res, 200, envelope({ data: [], next_cursor: '', has_more: false }));
    }
    if (segments[0] === 'api' && segments[1] === 'v1' && segments[2] === 'posts') {
      const item = POSTS[segments[3]];
      return item
        ? json(res, 200, envelope(item))
        : json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    if (segments[0] === 'api' && segments[1] === 'v1' && segments[2] === 'for-sale') {
      const item = SALES[segments[3]];
      return item
        ? json(res, 200, envelope(item))
        : json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    if (segments[0] === 'api' && segments[1] === 'v1' && segments[2] === 'auctions') {
      const item = AUCTIONS[segments[3]];
      return item
        ? json(res, 200, envelope(item))
        : json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
    }
    if (segments[0] === 'api' && segments[1] === 'v1' && segments[2] === 'users') {
      const item = PROFILES[segments[3]];
      return item
        ? json(res, 200, envelope(item))
        : json(res, 404, { success: false, error: { code: 'NOT_FOUND' } });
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

function metaContent(head, attr, value) {
  const tag = head.match(new RegExp(`<meta[^>]*${attr}="${value}"[^>]*>`, 's'))?.[0];
  assert.ok(tag, `expected <meta ${attr}="${value}">`);
  return tag.match(/content="([^"]*)"/)?.[1] ?? null;
}

function titleOf(head) {
  return head.match(/<title>([^<]*)<\/title>/)?.[1] ?? null;
}

function canonicalOf(head) {
  return head.match(/<link[^>]*rel="canonical"[^>]*>/)?.[0].match(/href="([^"]*)"/)?.[1] ?? null;
}

test('detail pages keep absolute backend images and resolve relative paths against the apex', async () => {
  const post = headOf((await get(`/post/${POST_MEDIA_ID}`)).html);
  assert.equal(metaContent(post, 'property', 'og:image'), CDN_POST);

  const saleAbs = headOf((await get(`/for-sale/${SALE_ABS_ID}`)).html);
  assert.equal(metaContent(saleAbs, 'property', 'og:image'), CDN_FORSALE);

  const saleRel = headOf((await get(`/for-sale/${SALE_REL_ID}`)).html);
  assert.equal(metaContent(saleRel, 'property', 'og:image'), `${APEX}/media/koi-thumb.jpg`);

  const auction = headOf((await get(`/auction/${AUCTION_MEDIA_ID}`)).html);
  assert.equal(metaContent(auction, 'property', 'og:image'), CDN_AUCTION);

  const profile = headOf((await get(`/profile/${PROFILE_COVER_ID}`)).html);
  assert.equal(metaContent(profile, 'property', 'og:image'), CDN_COVER);

  for (const h of [post, saleAbs, saleRel, auction, profile]) {
    const img = metaContent(h, 'property', 'og:image');
    assert.ok(img.startsWith('https://'), `og:image is absolute HTTPS: ${img}`);
    assert.ok(!img.includes('localhost') && !img.includes('preview') && !img.includes('railway'), `no stray host: ${img}`);
  }

  // Plain-HTTP backend media must never surface as a *social* image. (The
  // framework may still emit its own image preload for the body <img> —
  // body media rendering is out of scope; the social contract below is
  // what S-3 governs.)
  const saleHttpHead = headOf((await get(`/for-sale/${SALE_HTTP_ID}`)).html);
  assert.equal(metaContent(saleHttpHead, 'property', 'og:image'), FALLBACK);
  assert.equal(metaContent(saleHttpHead, 'name', 'twitter:image'), FALLBACK);
  for (const tag of ['property|og:image', 'name|twitter:image']) {
    const [attr, key] = tag.split('|');
    assert.ok(metaContent(saleHttpHead, attr, key).startsWith('https://'));
  }
});

test('pages without usable media fall back to the brand image', async () => {
  const paths = [
    `/post/${POST_BARE_ID}`,
    `/for-sale/${SALE_BARE_ID}`,
    `/for-sale/${SALE_HTTP_ID}`,
    `/auction/${AUCTION_BARE_ID}`,
    `/profile/${PROFILE_BARE_ID}`,
    '/',
    '/post',
    '/for-sale',
    '/auction',
    '/search',
  ];
  for (const p of paths) {
    const h = headOf((await get(p)).html);
    assert.equal(metaContent(h, 'property', 'og:image'), FALLBACK, `fallback og:image on ${p}`);
    assert.equal(metaContent(h, 'name', 'twitter:image'), FALLBACK, `fallback twitter:image on ${p}`);
    assert.equal(metaContent(h, 'name', 'twitter:card'), 'summary_large_image', `large card on ${p}`);
  }
});

test('root defaults appear on pages without their own social block', async () => {
  const { status, html } = await get('/rute-tidak-ada-xyz');
  assert.equal(status, 404);
  const h = headOf(html);
  assert.equal(metaContent(h, 'property', 'og:site_name'), 'HiShumi');
  assert.equal(metaContent(h, 'property', 'og:locale'), 'id_ID');
  assert.equal(metaContent(h, 'property', 'og:type'), 'website');
  assert.equal(metaContent(h, 'property', 'og:image'), FALLBACK);
  assert.equal(metaContent(h, 'name', 'twitter:card'), 'summary_large_image');
});

test('route metadata overrides the root defaults', async () => {
  const post = headOf((await get(`/post/${POST_MEDIA_ID}`)).html);
  assert.equal(metaContent(post, 'property', 'og:type'), 'article');
  assert.equal(metaContent(post, 'property', 'og:title'), 'Koi kohaku kesayangan sedang tumbuh sehat');
  assert.equal(titleOf(post), 'Koi kohaku kesayangan sedang tumbuh sehat — HiShumi');

  const sale = headOf((await get(`/for-sale/${SALE_ABS_ID}`)).html);
  assert.equal(metaContent(sale, 'property', 'og:title'), 'Kohaku Istimewa');
  assert.equal(titleOf(sale), 'Kohaku Istimewa — HiShumi');

  const auction = headOf((await get(`/auction/${AUCTION_MEDIA_ID}`)).html);
  assert.equal(metaContent(auction, 'property', 'og:title'), 'Lelang Kohaku Meriah');
  assert.equal(titleOf(auction), 'Lelang Kohaku Meriah — HiShumi');

  const profile = headOf((await get(`/profile/${PROFILE_COVER_ID}`)).html);
  assert.equal(metaContent(profile, 'property', 'og:type'), 'profile');
  assert.equal(titleOf(profile), '@koifarm — HiShumi');
});

test('profile twitter card is consistent with the available image', async () => {
  const withCover = headOf((await get(`/profile/${PROFILE_COVER_ID}`)).html);
  assert.equal(metaContent(withCover, 'name', 'twitter:card'), 'summary_large_image');
  assert.equal(metaContent(withCover, 'name', 'twitter:image'), CDN_COVER);
  assert.equal(metaContent(withCover, 'property', 'og:image'), metaContent(withCover, 'name', 'twitter:image'));
});

test('global 404 is noindex,follow and keeps the shared chrome', async () => {
  const { status, html } = await get('/rute-tidak-ada-xyz');
  assert.equal(status, 404);
  const h = headOf(html);
  assert.match(h, /<meta[^>]*name="robots"[^>]*content="noindex, follow"[^>]*>/);
  assert.equal(canonicalOf(h), null);
});

test('canonical and og:url stay on the apex origin everywhere', async () => {
  // Next strips the trailing slash for the root identity.
  const cases = [
    ['/', APEX, APEX],
    ['/post', `${APEX}/post`, `${APEX}/post`],
    ['/for-sale', `${APEX}/for-sale`, `${APEX}/for-sale`],
    ['/auction', `${APEX}/auction`, `${APEX}/auction`],
    ['/search', `${APEX}/search`, `${APEX}/search`],
    [`/post/${POST_MEDIA_ID}`, `${APEX}/post/${POST_MEDIA_ID}`, `${APEX}/post/${POST_MEDIA_ID}`],
    [`/for-sale/${SALE_ABS_ID}`, `${APEX}/for-sale/${SALE_ABS_ID}`, `${APEX}/for-sale/${SALE_ABS_ID}`],
    [`/auction/${AUCTION_MEDIA_ID}`, `${APEX}/auction/${AUCTION_MEDIA_ID}`, `${APEX}/auction/${AUCTION_MEDIA_ID}`],
    [`/profile/${PROFILE_COVER_ID}`, `${APEX}/profile/${PROFILE_COVER_ID}`, `${APEX}/profile/${PROFILE_COVER_ID}`],
  ];
  for (const [p, canonical, ogUrl] of cases) {
    const h = headOf((await get(p)).html);
    assert.equal(canonicalOf(h), canonical, `canonical on ${p}`);
    assert.equal(metaContent(h, 'property', 'og:url'), ogUrl, `og:url on ${p}`);
  }
});

test('no head output points at a non-canonical host', async () => {
  const paths = ['/', '/post', '/for-sale', '/auction', '/search', `/post/${POST_BARE_ID}`, `/for-sale/${SALE_REL_ID}`, `/auction/${AUCTION_BARE_ID}`, `/profile/${PROFILE_BARE_ID}`, '/rute-tidak-ada-xyz'];
  for (const p of paths) {
    const h = headOf((await get(p)).html).toLowerCase();
    assert.ok(!h.includes('localhost'), `no localhost in head of ${p}`);
    assert.ok(!h.includes('vercel.app'), `no preview host in head of ${p}`);
    assert.ok(!h.includes('railway'), `no railway host in head of ${p}`);
    assert.ok(!h.includes('www.hishumi.com'), `no www host in head of ${p}`);
  }
});

test('S-1/S-2 regression: sitemap and robots still behave', async () => {
  const sitemap = await get('/sitemap.xml');
  assert.equal(sitemap.status, 200);
  assert.ok(sitemap.html.includes('<loc>https://hishumi.com/</loc>'));
  const robots = await get('/robots.txt');
  assert.equal(robots.status, 200);
  assert.match(robots.html, /^Allow: \/$/m);
  assert.match(robots.html, /^Sitemap: https:\/\/hishumi\.com\/sitemap\.xml$/m);
});
