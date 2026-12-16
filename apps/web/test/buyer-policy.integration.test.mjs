// Batch 4 — Buyer Policy (`/buyer-policy`) contract.
// Proves against the REAL production server (`next start`) that:
//   - the route is 200 and anonymous-readable
//   - content states the actual system behavior (roles, payment windows,
//     escrow + release, buyer duties, seller-managed shipping, cancel,
//     refund gates, one-case dispute, finality, help channels)
//   - no invented capability: no courier tracking, no shipping insurance,
//     no refund timelines, no escrow-freeze claim, no mandatory unboxing
//     video, no refund->appeal claim, no post-release refund, no fees
//   - metadata canonical points at the apex route URL
//   - footer links the page and the page keeps the shared chrome
//
// Run: npm run build && node --test --test-concurrency=1 test/buyer-policy.integration.test.mjs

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
      const res = await fetch(`${state.webBase}/buyer-policy`, { redirect: 'manual' });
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

test('/buyer-policy is anonymous-readable with the actual purchase rules', async () => {
  const res = await fetch(`${state.webBase}/buyer-policy`, { redirect: 'manual' });
  assert.equal(res.status, 200);
  const text = visibleText(await res.text());
  assert.match(text, /Kebijakan Pembeli/);
  assert.match(text, /jual beli terjadi antara pembeli dan penjual/);
  assert.match(text, /QRIS, e-wallet, dan kartu kredit: 15 menit/);
  assert.match(text, /Transfer bank \(virtual account\): 1 jam/);
  assert.match(text, /Gerai retail: 6 jam/);
  assert.match(text, /Metode lain: 30 menit/);
  assert.match(text, /otomatis 5 hari setelah barang dikirim/);
  assert.match(text, /satu kali perpanjangan 3 hari/);
  assert.match(text, /Terima Barang sebagai tanda persetujuan final/);
  assert.match(text, /tarif all-in/);
  assert.match(text, /tidak menyediakan\s+pelacakan kurir otomatis/);
  assert.match(text, /tidak dapat dibatalkan sepihak/);
  assert.match(text, /satu kasus penyelesaian/);
  assert.match(text, /minimal satu bukti berupa foto atau video/);
  assert.match(text, /Penjual memiliki waktu 24 jam/);
  assert.match(text, /bersifat final dan tidak dapat dibuka kembali/);
});

test('/buyer-policy states escrow behavior honestly', async () => {
  const html = await (await fetch(`${state.webBase}/buyer-policy`, { redirect: 'manual' })).text();
  const text = visibleText(html);
  assert.match(text, /dana tidak berpindah ke siapa pun sampai keputusan tersebut/);
  assert.match(text, /Setelah dana dilepas, transaksi\s+selesai dan tidak dapat di-refund/);
  assert.doesNotMatch(text, /dibekukan selama/i, 'no escrow-freeze claim');
  assert.doesNotMatch(text, /video unboxing wajib/i, 'no mandatory unboxing video');
  assert.doesNotMatch(
    text,
    /banding|naik banding/i,
    'no refund-to-appeal claim (appeals belong to moderation, per Terms)',
  );
});

test('/buyer-policy promises nothing unproven', async () => {
  const html = await (await fetch(`${state.webBase}/buyer-policy`, { redirect: 'manual' })).text();
  const text = visibleText(html);
  assert.doesNotMatch(mainHtml(html), /<form/i, 'no web form');
  assert.doesNotMatch(
    text,
    /garansi pengiriman|asuransi|1x24|2x24|3x24|jam operasional|SLA/i,
    'no guarantee/SLA/timeline promises',
  );
  assert.doesNotMatch(
    text,
    /biaya|kompensasi|denda|ongkir gratis/i,
    'no invented fees or compensation',
  );
});

test('/buyer-policy carries help channels and cross-links', async () => {
  const html = await (await fetch(`${state.webBase}/buyer-policy`, { redirect: 'manual' })).text();
  assert.ok(html.includes('href="mailto:support@hishumi.com"'), 'support mailto link');
  assert.ok(html.includes('href="mailto:privacy@hishumi.com"'), 'privacy mailto link');
  assert.ok(html.includes('href="/terms"'), 'links terms');
  assert.ok(html.includes('href="/privacy"'), 'links privacy');
  assert.ok(html.includes('href="/support"'), 'links support');
});

test('/buyer-policy carries the correct canonical metadata', async () => {
  const html = await (await fetch(`${state.webBase}/buyer-policy`, { redirect: 'manual' })).text();
  assert.ok(
    html.includes('href="https://hishumi.com/buyer-policy"'),
    'canonical points at the apex /buyer-policy URL',
  );
  assert.match(html, /<html[^>]*lang="id"/, 'Indonesian page language');
});

test('footer links /buyer-policy and the page keeps the shared chrome', async () => {
  for (const route of ['/', '/buyer-policy']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    assert.ok(html.includes('href="/buyer-policy"'), `footer links /buyer-policy on ${route}`);
    assert.ok(html.includes('<footer'), `footer present on ${route}`);
    const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
    assert.equal(banners.length, 1, `exactly one banner on ${route}`);
  }
});
