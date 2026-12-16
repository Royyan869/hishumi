// Batch 5 — Seller Policy (`/seller-policy`) contract.
// Proves against the REAL production server (`next start`) that:
//   - the route is 200 and anonymous-readable
//   - content states the actual seller rules (profile vs authority,
//     strict prerequisites, async activation, 365-day term, stacking
//     renewal, no grace, expiry effects, honesty, listing, order, shipping,
//     payout review, moderation+appeal, promotion via app, help)
//   - no invented figures: no seed fee/duration as production pricing, no
//     CPM/budget, no payout timelines, no courier tracking, no insurance
//   - metadata canonical points at the apex route URL
//   - footer links the page and the page keeps the shared chrome
//
// Run: npm run build && node --test --test-concurrency=1 test/seller-policy.integration.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const state = { web: null, webBase: '' };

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

  const webPort = await freePort();
  state.webBase = `http://127.0.0.1:${webPort}`;
  const nextBin = path.join(APP_DIR, 'node_modules', 'next', 'dist', 'bin', 'next');
  state.web = spawn(process.execPath, [nextBin, 'start', '-p', String(webPort)], {
    cwd: APP_DIR,
    env: { ...process.env, PORT: String(webPort) },
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  const deadline = Date.now() + 30000;
  for (;;) {
    try {
      const res = await fetch(`${state.webBase}/seller-policy`, { redirect: 'manual' });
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
});

/** Visible text only: scripts/styles dropped, all tags stripped, entities decoded. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ');
}

/** Main page content only, so the global header search form never counts. */
function mainHtml(html) {
  const start = html.indexOf('<main');
  const end = html.indexOf('</main>', start);
  assert.ok(start >= 0 && end > start, 'a main element is rendered');
  return html.slice(start, end);
}

test('/seller-policy is anonymous-readable with the actual seller rules', async () => {
  const res = await fetch(`${state.webBase}/seller-policy`, { redirect: 'manual' });
  assert.equal(res.status, 200);
  const text = visibleText(await res.text());
  assert.match(text, /Kebijakan Penjual/);
  assert.match(text, /Membuat profil\s+penjual saja belum berarti/);
  assert.match(text, /surel terverifikasi, username, nomor telepon, alamat\s+utama, dan profil penjual/);
  assert.match(text, /diaktifkan setelah pembayaran terkonfirmasi/);
  assert.match(text, /batas waktu 24 jam/);
  assert.match(text, /berlaku 365 hari/);
  assert.match(text, /menumpuk di ujung masa aktif/);
  assert.match(text, /Tidak ada masa tenggang/);
  assert.match(text, /produk For\s+Sale disembunyikan dari katalog/);
  assert.match(text, /tarif all-in/);
  assert.match(text, /nomor resi untuk pengiriman kurir, atau bukti pengiriman untuk pengiriman manual/);
  assert.match(text, /ditinjau admin\s+sebelum diteruskan/);
  assert.match(text, /dapat diajukan banding/);
  assert.match(text, /melewati\s+peninjauan admin sebelum dapat didanai/);
});

test('/seller-policy publishes no unproven figures or capabilities', async () => {
  const html = await (await fetch(`${state.webBase}/seller-policy`, { redirect: 'manual' })).text();
  const text = visibleText(html);
  assert.doesNotMatch(mainHtml(html), /<form/i, 'no web form');
  assert.doesNotMatch(text, /70\.000|70000/, 'no seed fee as production pricing');
  assert.doesNotMatch(text, /CPM|7\.500|7500|minimum budget/i, 'no seed promotion figures');
  assert.doesNotMatch(
    text,
    /1-3 hari kerja|pencairan .* hari|cair dalam/i,
    'no payout timelines',
  );
  // Note: the honest disclosure "tidak menyediakan pelacakan kurir
  // otomatis" is intentional — the ban below targets availability claims.
  assert.doesNotMatch(
    text,
    /terintegrasi dengan kurir|integrasi kurir|tracking otomatis tersedia|lacak .* otomatis/i,
    'no courier tracking availability claim',
  );
  assert.doesNotMatch(text, /asuransi|garansi|kompensasi/i, 'no insurance/guarantee promises');
  // No grace period exists: the page must state its absence, never offer one.
  assert.match(text, /Tidak ada masa tenggang/, 'absence of grace is stated');
  assert.doesNotMatch(
    text,
    /masa tenggang \d|grace period/i,
    'no grace period offered',
  );
});

test('/seller-policy carries help channels and cross-links', async () => {
  const html = await (await fetch(`${state.webBase}/seller-policy`, { redirect: 'manual' })).text();
  assert.ok(html.includes('href="mailto:support@hishumi.com"'), 'support mailto link');
  assert.ok(html.includes('href="mailto:privacy@hishumi.com"'), 'privacy mailto link');
  assert.ok(html.includes('href="/terms"'), 'links terms');
  assert.ok(html.includes('href="/privacy"'), 'links privacy');
  assert.ok(html.includes('href="/buyer-policy"'), 'links buyer-policy');
  assert.ok(html.includes('href="/support"'), 'links support');
});

test('/seller-policy carries the correct canonical metadata', async () => {
  const html = await (await fetch(`${state.webBase}/seller-policy`, { redirect: 'manual' })).text();
  assert.ok(
    html.includes('href="https://hishumi.com/seller-policy"'),
    'canonical points at the apex /seller-policy URL',
  );
  assert.match(html, /<html[^>]*lang="id"/, 'Indonesian page language');
});

test('footer links /seller-policy and the page keeps the shared chrome', async () => {
  for (const route of ['/', '/seller-policy']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    assert.ok(html.includes('href="/seller-policy"'), `footer links /seller-policy on ${route}`);
    assert.ok(html.includes('<footer'), `footer present on ${route}`);
    const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
    assert.equal(banners.length, 1, `exactly one banner on ${route}`);
  }
});
