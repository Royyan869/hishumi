// Regression test for G1: HTTP status semantics of /for-sale/[id].
//
// Proves, against the REAL production server, that:
//   - a valid public For Sale id  -> 200
//   - an unknown / non-public id  -> 404
//   - an unreachable upstream API -> 5xx
// and that not-found and upstream-failure produce DIFFERENT metadata titles.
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

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const KNOWN_ID = '11111111-1111-1111-1111-111111111111';
const SELLER_ID = '22222222-2222-2222-2222-222222222222';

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

function detailBody(id) {
  return JSON.stringify({
    success: true,
    data: {
      id,
      product_id: id,
      seller_id: '22222222-2222-2222-2222-222222222222',
      title: 'Fixture Koi Verifikasi',
      description: 'Deskripsi fixture untuk uji regresi status.',
      media: [],
      media_urls: [],
      variety: 'Kohaku',
      size_cm: 45,
      age_months: 18,
      gender: 'Female',
      breeder: 'Fixture Breeder',
      bloodline: 'Fixture Bloodline',
      certificates: [],
      price: 1234000,
      quantity: 1,
      negotiation_enabled: false,
      visibility: 'public',
      status: 'active',
      lifecycle: 'active',
      seller_status: null,
      preparation_time: '1_3_days',
      published_at: new Date().toISOString(),
      sold_at: null,
      withdrawn_at: null,
      created_at: new Date().toISOString(),
      updated_at: new Date().toISOString(),
      for_sale: { seller: { user: { id: '22222222-2222-2222-2222-222222222222', username: 'fixture', avatar_url: 'https://cdn.example/personal.jpg', lifecycle: 'active' }, farm_name: 'Fixture Farm', store_image_url: 'https://cdn.example/store.jpg', lifecycle: 'active' } },
      public_origin_line: '',
    },
  });
}

const state = { api: null, apiPort: 0, web: null, webBase: '' };

before(async () => {
  const buildId = path.join(APP_DIR, '.next', 'BUILD_ID');
  try {
    await import('node:fs').then((fs) => fs.promises.access(buildId));
  } catch {
    throw new Error('Missing .next/BUILD_ID — run `npm run build` before `npm test`.');
  }

  // Stub upstream API: known id -> 200 envelope, anything else -> 404 envelope.
  state.api = http.createServer((req, res) => {
    const id = new URL(req.url, 'http://x').pathname.split('/').pop();
    if (id === KNOWN_ID) {
      res.writeHead(200, { 'content-type': 'application/json' });
      res.end(detailBody(KNOWN_ID));
    } else {
      res.writeHead(404, { 'content-type': 'application/json' });
      res.end(JSON.stringify({ success: false, error: { code: 'NOT_FOUND', message: 'not found' } }));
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

  // Wait for readiness.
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

async function statusAndTitle(url) {
  const res = await fetch(url, { redirect: 'manual' });
  const body = await res.text();
  const m = body.match(/<title>([^<]*)<\/title>/);
  return { status: res.status, title: m ? m[1] : null };
}

test('valid public id -> 200 with entity title', async () => {
  const { status, title } = await statusAndTitle(`${state.webBase}/for-sale/${KNOWN_ID}`);
  assert.equal(status, 200);
  assert.match(title ?? '', /Fixture Koi Verifikasi/);
});

test('available listing shows the single app handoff notice, no transaction buttons', async () => {
  const res = await fetch(`${state.webBase}/for-sale/${KNOWN_ID}`, { redirect: 'manual' });
  const html = await res.text();
  assert.equal(res.status, 200);
  assert.match(html, /Lanjutkan di Aplikasi HiShumi/, 'Owner-approved label present');
  assert.match(
    html,
    /Pembelian, penawaran, dan komunikasi dengan penjual hanya tersedia melalui aplikasi HiShumi\./,
    'Owner-approved caption present verbatim',
  );
  assert.doesNotMatch(html, /<button[^>]*>\s*Beli\s*<\/button>/, 'no Beli button remains');
  assert.doesNotMatch(html, /Chat dengan penjual<\/button>/, 'no Chat button remains');
  assert.doesNotMatch(html, /hishumi:\/\//, 'no custom-scheme deep link on the page');
  assert.doesNotMatch(html, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
});

test('seller card links to the canonical public profile via seller_id', async () => {
  const res = await fetch(`${state.webBase}/for-sale/${KNOWN_ID}`, { redirect: 'manual' });
  const html = await res.text();
  assert.equal(res.status, 200);
  assert.ok(
    html.includes(`href="/profile/${SELLER_ID}"`),
    'the seller display name links to /profile/{seller_id}',
  );
  assert.match(html, />Fixture Farm</, 'the link text is the public farm name');
  assert.ok(html.includes('src="https://cdn.example/store.jpg"'), 'the nested seller store image is rendered');
  assert.ok(html.includes('src="https://cdn.example/personal.jpg"'), 'the nested seller personal avatar is rendered');
  const text = html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/href="[^"]*"/g, 'href=""')
    .replace(/<[^>]+>/g, ' ');
  assert.ok(!text.includes(SELLER_ID), 'raw seller UUID is a key, never displayed text');
});

test('unknown id -> 404 with not-found title', async () => {
  const { status, title } = await statusAndTitle(
    `${state.webBase}/for-sale/33333333-3333-3333-3333-333333333333`,
  );
  assert.equal(status, 404);
  assert.match(title ?? '', /Produk tidak ditemukan/);
});

test('invalid id -> 404', async () => {
  const { status } = await statusAndTitle(`${state.webBase}/for-sale/not-a-uuid`);
  assert.equal(status, 404);
});

test('unreachable upstream -> 5xx with error title (distinct from not-found)', async () => {
  // Close the stub API to simulate an unreachable upstream.
  await new Promise((r) => state.api.close(r));
  state.api = null;

  let result;
  const deadline = Date.now() + 15000;
  for (;;) {
    result = await statusAndTitle(`${state.webBase}/for-sale/${KNOWN_ID}`);
    if (result.status >= 500) break;
    if (Date.now() > deadline) break;
    await delay(300);
  }
  assert.ok(result.status >= 500 && result.status < 600, `expected 5xx, got ${result.status}`);
  assert.match(result.title ?? '', /Gagal memuat produk/);
  assert.doesNotMatch(result.title ?? '', /tidak ditemukan/);
});
