// Batch 2 — public help page (`/support`) contract.
// Proves against the REAL production server (`next start`) that:
//   - /support is 200 and anonymous-readable
//   - content covers the five Owner-approved sections without inventing
//     capabilities (no web form, no ticket-creation claim, no ETA/SLA,
//     no phone number, no deep-link/custom-scheme URLs)
//   - official emails render as mailto: links
//   - footer links to /support; the page keeps the shared footer/banner
//   - metadata canonical is https://hishumi.com/support
//
// Run: npm run build && node --test --test-concurrency=1 test/support.integration.test.mjs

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
      const res = await fetch(`${state.webBase}/support`, { redirect: 'manual' });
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

/** Visible text only: scripts/styles dropped, all tags stripped. */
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

test('/support is anonymous-readable with the help sections', async () => {
  const res = await fetch(`${state.webBase}/support`, { redirect: 'manual' });
  assert.equal(res.status, 200);
  const html = await res.text();
  const text = visibleText(html);
  assert.match(text, /Bantuan & Dukungan/);
  assert.match(text, /dapat dibaca tanpa login/);
  assert.match(text, /Pusat Bantuan/);
  assert.match(text, /Pertanyaan dan bantuan akun/);
  assert.match(text, /Pelaporan konten atau penjual/);
  assert.match(text, /Privasi dan data pribadi/);
  assert.match(text, /Konfirmasi pengaduan/);
});

test('/support channels are honest: app steps plus official emails, nothing invented', async () => {
  const html = await (await fetch(`${state.webBase}/support`, { redirect: 'manual' })).text();
  const text = visibleText(html);
  assert.match(text, /Tiket Saya/);
  assert.match(text, /support@hishumi\.com/);
  assert.match(text, /privacy@hishumi\.com/);
  assert.ok(html.includes('href="mailto:support@hishumi.com"'), 'support mailto link');
  assert.ok(html.includes('href="mailto:privacy@hishumi.com"'), 'privacy mailto link');
  assert.match(text, /tidak menyediakan formulir laporan/);
  assert.match(text, /laporan anonim tidak dapat dikirim/);
  assert.match(text, /tidak membuat tiket atau laporan apa pun/);
  assert.doesNotMatch(mainHtml(html), /<form/i, 'no web form');
  assert.doesNotMatch(html, /tel:/i, 'no phone number');
  assert.doesNotMatch(html, /hishumi:\/\//i, 'no custom scheme deep link');
  assert.doesNotMatch(
    text,
    /jam operasional|SLA|1x24|2x24|3x24|menit setelah|garansi/i,
    'no invented SLA/ETA promises',
  );
});

test('/support carries the correct canonical metadata', async () => {
  const html = await (await fetch(`${state.webBase}/support`, { redirect: 'manual' })).text();
  assert.ok(
    html.includes('href="https://hishumi.com/support"'),
    'canonical points at the apex /support URL',
  );
  assert.match(html, /<html[^>]*lang="id"/, 'Indonesian page language');
});

test('footer links to /support and the page keeps the shared chrome', async () => {
  for (const route of ['/', '/support']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    assert.ok(html.includes('href="/support"'), `footer links /support on ${route}`);
    assert.ok(html.includes('<footer'), `footer present on ${route}`);
    const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
    assert.equal(banners.length, 1, `exactly one banner on ${route}`);
  }
});
