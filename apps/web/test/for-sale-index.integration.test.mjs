// SLICE 5.1 — HTTP behavior of the public For Sale index (/for-sale).
//
// Proves against the REAL production server (`next start`) that:
//   - /for-sale renders 200 with real public listings linked to the
//     canonical /for-sale/[id] detail route
//   - the canonical + og:url are https://hishumi.com/for-sale
//   - pagination actually forwards `page` + `limit` upstream and renders
//     prev/next controls (next driven by the backend's own `has_more`, never
//     re-derived from page length)
//   - an over-shot page (empty beyond the end) renders an honest empty note
//     with a way back — never fabricated items
//   - an empty catalog renders an honest empty state
//   - an upstream failure produces 5xx with a DISTINCT error title
//   - invalid page params fall back honestly to page 1
//   - the header nav links to /for-sale; Home links "Lihat semua"
//   - no web mutation form and no active app deep link
//
// Dependency-free: node:test + node:http stub + `next start`. Requires a
// prior `npm run build`.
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

const KNOWN_ID = '11111111-1111-1111-1111-111111111111';
const PAGE2_ID = '22222222-2222-2222-2222-222222222222';
const SELLER_ID = '33333333-3333-3333-3333-333333333333';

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

function listItem(id) {
  return JSON.stringify({
    id,
    product_id: id,
    seller_id: SELLER_ID,
    title: `Produk ${id.slice(0, 8)}`,
    description: 'Deskripsi fixture.',
    media: [],
    media_urls: [],
    variety: 'Kohaku',
    size_cm: 40,
    age_months: 12,
    gender: null,
    breeder: null,
    bloodline: null,
    certificates: [],
    price: 1500000,
    quantity: 1,
    negotiation_enabled: false,
    visibility: 'public',
    status: 'active',
    lifecycle: 'active',
    seller_status: null,
    preparation_time: null,
    published_at: new Date().toISOString(),
    sold_at: null,
    withdrawn_at: null,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
    seller_username: 'fixture',
    seller_farm_name: 'Fixture Farm',
    seller_avatar_url: '',
    for_sale: { seller: { user: { id: SELLER_ID, username: 'fixture', avatar_url: 'https://cdn.example/personal.jpg', lifecycle: 'active' }, farm_name: 'Fixture Farm', store_image_url: 'https://cdn.example/store.jpg', lifecycle: 'active' } },
  });
}

const state = {
  api: null,
  apiPort: 0,
  web: null,
  webBase: '',
  listCalls: [],
  mode: 'full', // 'full' | 'empty' | 'fail'
};

function listBody(limit, page) {
  if (state.mode === 'fail') return null;
  if (state.mode === 'empty') {
    return JSON.stringify({ success: true, data: { for_sales: [], page, limit, total: 0, has_more: false } });
  }
  // 'full': every page comes back FULL (limit items) so the backend reports
  // has_more — except page >= 99, which simulates over-shooting past the end.
  if (page >= 99) {
    return JSON.stringify({ success: true, data: { for_sales: [], page, limit, total: 0, has_more: false } });
  }
  const items = Array.from({ length: limit }, (_, i) => {
    const id =
      page === 1 && i === 0
        ? KNOWN_ID
        : page === 2 && i === 0
          ? PAGE2_ID
          : `${page}${String(i).padStart(11, '0')}-0000-4000-8000-000000000000`;
    return JSON.parse(listItem(id));
  });
  return JSON.stringify({
    success: true,
    data: { for_sales: items, page, limit, total: 999, has_more: true },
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
    if (url.pathname === '/api/v1/for-sale' && !url.pathname.endsWith(KNOWN_ID)) {
      state.listCalls.push(url.search);
      const limit = Number(url.searchParams.get('limit') ?? '20');
      const page = Number(url.searchParams.get('page') ?? '1');
      if (state.mode === 'fail') {
        res.writeHead(500, { 'content-type': 'application/json' });
        res.end(JSON.stringify({ success: false, error: { code: 'INTERNAL', message: 'boom' } }));
        return;
      }
      res.writeHead(200, { 'content-type': 'application/json' });
      res.end(listBody(limit, page));
      return;
    }
    res.writeHead(404, { 'content-type': 'application/json' });
    res.end(JSON.stringify({ success: false, error: { code: 'NOT_FOUND', message: 'not found' } }));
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
      const res = await fetch(`${state.webBase}/`, { redirect: 'manual' });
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

async function fetchPage(pathname) {
  const res = await fetch(`${state.webBase}${pathname}`, { redirect: 'manual' });
  const html = await res.text();
  return { status: res.status, html };
}

// ── Positive proof ──────────────────────────────────────────────────────────

test('index page -> 200 with real listings linked to the canonical detail route', async () => {
  state.mode = 'full';
  state.listCalls.length = 0;
  const { status, html } = await fetchPage('/for-sale');
  assert.equal(status, 200);
  assert.match(html, /Produk 11111111/, 'first fixture title renders');
  assert.ok(html.includes(`href="/for-sale/${KNOWN_ID}"`), 'card links to /for-sale/[id]');
  assert.match(html, />Fixture Farm</, 'seller identity renders');
});

test('For Sale index does not render seller avatars from the nested seller projection', async () => {
  const { html } = await fetchPage('/for-sale');
  assert.ok(!html.includes('https://cdn.example/store.jpg'));
  assert.ok(!html.includes('https://cdn.example/personal.jpg'));
});

test('canonical + og:url use the https /for-sale URL', async () => {
  const { html } = await fetchPage('/for-sale');
  assert.match(html, /<link rel="canonical" href="https:\/\/hishumi\.com\/for-sale"/);
  assert.match(html, /<meta property="og:url" content="https:\/\/hishumi\.com\/for-sale"/);
});

// ── Pagination ──────────────────────────────────────────────────────────────

test('page 1 renders a next control and the upstream request carries page+limit', async () => {
  state.mode = 'full';
  state.listCalls.length = 0;
  const { html } = await fetchPage('/for-sale');
  assert.match(html, /Halaman berikutnya/, 'next control renders on a full page');
  assert.doesNotMatch(html, /Halaman sebelumnya/, 'no prev on page 1');
  assert.equal(state.listCalls.length, 1);
  const params = new URLSearchParams(state.listCalls[0]);
  assert.equal(params.get('page'), '1');
  assert.equal(params.get('limit'), '12');
});

test('page 2 forwards page=2 upstream and renders both prev and next', async () => {
  state.mode = 'full';
  state.listCalls.length = 0;
  const { status, html } = await fetchPage('/for-sale?page=2');
  assert.equal(status, 200);
  assert.match(html, /Produk 22222222/, 'page-2 fixture renders');
  assert.match(html, /Halaman sebelumnya/, 'prev control renders on page 2');
  assert.match(html, /Halaman berikutnya/, 'next control still renders on a full page 2');
  assert.match(html, />Halaman\s*(?:<!-- -->)?\s*2</, 'page indicator renders');
  const params = new URLSearchParams(state.listCalls.at(-1));
  assert.equal(params.get('page'), '2');
  assert.equal(params.get('limit'), '12');
});

test('prev from page 2 links back to the bare /for-sale URL', async () => {
  const { html } = await fetchPage('/for-sale?page=2');
  assert.ok(html.includes('href="/for-sale"'), 'page-2 prev links to /for-sale (page 1)');
});

test('over-shot page -> honest empty note with a way back, never fabricated items', async () => {
  state.mode = 'full';
  const { status, html } = await fetchPage('/for-sale?page=99');
  assert.equal(status, 200);
  assert.match(html, /Tidak ada produk pada halaman ini/);
  assert.ok(html.includes('href="/for-sale"'), 'offers a way back to page 1');
  assert.doesNotMatch(html, /Produk 11111111/, 'no items invented');
});

// ── Empty & failure states ──────────────────────────────────────────────────

test('empty catalog -> honest empty state on page 1', async () => {
  state.mode = 'empty';
  const { status, html } = await fetchPage('/for-sale');
  assert.equal(status, 200);
  assert.match(html, /Belum ada produk For Sale yang tersedia untuk publik saat ini\./);
  assert.doesNotMatch(html, /Halaman berikutnya/, 'no next control on an empty first page');
  const cards = html.match(/href="\/for-sale\//g) ?? [];
  assert.equal(cards.length, 0, 'no listing card is invented');
});

test('unreachable upstream -> 5xx with an honest failure title (distinct from empty)', async () => {
  state.mode = 'fail';
  let result;
  const deadline = Date.now() + 15000;
  for (;;) {
    const res = await fetch(`${state.webBase}/for-sale`, { redirect: 'manual' });
    const html = await res.text();
    const m = html.match(/<title>([^<]*)<\/title>/);
    result = { status: res.status, title: m ? m[1] : null };
    if (result.status >= 500) break;
    if (Date.now() > deadline) break;
    await delay(300);
  }
  assert.ok(result.status >= 500 && result.status < 600, `expected 5xx, got ${result.status}`);
  assert.match(result.title ?? '', /Gagal memuat katalog/);
  assert.doesNotMatch(result.title ?? '', /Belum ada/, 'failure must never read as an empty catalog');
  state.mode = 'full';
});

// ── Invalid page params ─────────────────────────────────────────────────────

test('invalid page params fall back honestly to page 1', async () => {
  state.mode = 'full';
  for (const raw of ['abc', '0', '-3', '1.5']) {
    state.listCalls.length = 0;
    const { status } = await fetchPage(`/for-sale?page=${encodeURIComponent(raw)}`);
    assert.equal(status, 200, `page=${raw} must still render`);
    const params = new URLSearchParams(state.listCalls[0]);
    assert.equal(params.get('page'), '1', `page=${raw} must fall back to upstream page=1`);
  }
});

// ── Navigation & read-only boundary ─────────────────────────────────────────

test('header carries the For Sale nav link on the index page', async () => {
  const { html } = await fetchPage('/for-sale');
  assert.ok(html.includes('href="/for-sale"'), 'header nav links to /for-sale');
});

test('Home links "Lihat semua" to the For Sale index', async () => {
  const { html } = await fetchPage('/');
  // React interleaves <!-- --> comment nodes between the interpolated text
  // segments, so match the stable prefix and the destination, not the raw
  // concatenation.
  assert.match(html, /Lihat semua/);
  assert.ok(html.includes('href="/for-sale"'), '"Lihat semua" targets /for-sale');
});

test('index page has no web mutation form and no active app deep link', async () => {
  const { html } = await fetchPage('/for-sale');
  assert.doesNotMatch(html, /<form/i, 'the web never posts a mutation');
  assert.doesNotMatch(html, /hishumi:\/\//, 'no custom-scheme deep link');
  assert.doesNotMatch(html, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
});

test('shared app-install banner renders once on the index page', async () => {
  const { html } = await fetchPage('/for-sale');
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one shared banner per page');
});
