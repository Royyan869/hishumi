// Batch 3C — public legal pages (`/terms`, `/privacy`) contract.
// Proves against the REAL production server (`next start`) that:
//   - both routes are 200 and anonymous-readable
//   - version + date labels match the canonical document version
//   - operator identity, both official emails (mailto), and cross-links exist
//   - no web form, no ticket/report creation claim, no ETA/SLA/retention
//     figures, no compliance claim, no age gate, no invented capability
//   - metadata canonical points at the apex route URL
//   - footer links both pages and both pages keep the shared chrome
//
// Run: npm run build && node --test --test-concurrency=1 test/legal-pages.integration.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath } from 'node:url';

const APP_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const VERSION = '2026-12-16';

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
      const res = await fetch(`${state.webBase}/terms`, { redirect: 'manual' });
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

test('/terms is anonymous-readable with the canonical sections', async () => {
  const res = await fetch(`${state.webBase}/terms`, { redirect: 'manual' });
  assert.equal(res.status, 200);
  const text = visibleText(await res.text());
  assert.match(text, new RegExp(`Versi ${VERSION}`));
  assert.match(text, /Penerimaan & Pencatatan Persetujuan/);
  assert.match(text, /Penggunaan Layanan/);
  assert.match(text, /Konten Pengguna/);
  assert.match(text, /Aktivitas yang Dilarang/);
  assert.match(text, /Penangguhan, Pemblokiran, dan Banding/);
  assert.match(text, /PT LABUDA CIPTA ABADI/);
  assert.match(text, /dapat diajukan banding/);
});

test('/privacy is anonymous-readable with the canonical sections', async () => {
  const res = await fetch(`${state.webBase}/privacy`, { redirect: 'manual' });
  assert.equal(res.status, 200);
  const text = visibleText(await res.text());
  assert.match(text, new RegExp(`Versi ${VERSION}`));
  assert.match(text, /Data yang Kami Kumpulkan/);
  assert.match(text, /Tujuan Penggunaan Data/);
  assert.match(text, /Pembagian Data/);
  assert.match(text, /Keamanan Data/);
  assert.match(text, /Penyimpanan Data/);
  assert.match(text, /Hak Anda/);
  assert.match(text, /tidak memakai cookie pelacakan/);
  assert.match(text, /Transfer Lintas Negara/);
});

test('legal pages stay honest: no forms, no fabricated promises', async () => {
  for (const route of ['/terms', '/privacy']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    const text = visibleText(html);
    assert.doesNotMatch(mainHtml(html), /<form/i, `no web form on ${route}`);
    assert.doesNotMatch(html, /tel:/i, `no phone number on ${route}`);
    // Note: the honest disclaimer "tidak ada sistem yang 100% aman" is
    // intentional — the ban below targets guarantee-style promises only.
    assert.doesNotMatch(
      text,
      /jam operasional|SLA|1x24|2x24|3x24|90 hari|2 tahun|garansi|menjamin 100%|100% aman dan terjamin/i,
      `no invented SLA/retention/guarantee on ${route}`,
    );
    assert.doesNotMatch(
      text,
      /telah mematuhi|sesuai dengan UU PDP|GDPR compliant|kepatuhan penuh/i,
      `no compliance claim on ${route}`,
    );
    // Note: the honest disclosure "tidak menyediakan verifikasi usia" is
    // intentional — the ban below targets fabricated gate mechanisms only.
    assert.doesNotMatch(
      text,
      /wajib verifikasi usia|verifikasi usia saat mendaftar|age gate/i,
      `no age-gate mechanism claim on ${route}`,
    );
    // Portability/withdrawal/objection may only be mentioned as UNAVAILABLE —
    // never as an offered right (matches the proven backend surface).
    for (const noun of ['ekspor portabel', 'penarikan persetujuan', 'keberatan pemrosesan']) {
      const idx = text.toLowerCase().indexOf(noun);
      if (idx >= 0) {
        const window = text.slice(idx, idx + noun.length + 140).toLowerCase();
        assert.match(
          window,
          /belum tersedia/,
          `${noun} on ${route} must only appear as unavailable`,
        );
      }
    }
  }
  const privacy = visibleText(
    await (await fetch(`${state.webBase}/privacy`, { redirect: 'manual' })).text(),
  );
  assert.match(privacy, /belum tersedia/, 'unavailable rights are stated, not promised');
  assert.match(privacy, /belum ditetapkan/, 'missing safeguards are stated, not promised');
});

test('legal pages carry operator identity, emails, and cross-links', async () => {
  for (const route of ['/terms', '/privacy']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    assert.ok(html.includes('href="mailto:support@hishumi.com"'), `support mailto on ${route}`);
    assert.ok(html.includes('href="mailto:privacy@hishumi.com"'), `privacy mailto on ${route}`);
  }
  const terms = await (await fetch(`${state.webBase}/terms`, { redirect: 'manual' })).text();
  assert.ok(terms.includes('href="/privacy"'), 'terms links privacy');
  assert.ok(terms.includes('href="/support"'), 'terms links support');
  const privacy = await (await fetch(`${state.webBase}/privacy`, { redirect: 'manual' })).text();
  assert.ok(privacy.includes('href="/terms"'), 'privacy links terms');
  assert.ok(privacy.includes('href="/support"'), 'privacy links support');
});

test('legal pages carry the correct canonical metadata', async () => {
  for (const route of ['/terms', '/privacy']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    assert.ok(
      html.includes(`href="https://hishumi.com${route}"`),
      `canonical points at the apex ${route} URL`,
    );
    assert.match(html, /<html[^>]*lang="id"/, `Indonesian page language on ${route}`);
  }
});

test('footer links both legal pages and both pages keep the shared chrome', async () => {
  for (const route of ['/', '/terms', '/privacy']) {
    const html = await (await fetch(`${state.webBase}${route}`, { redirect: 'manual' })).text();
    assert.ok(html.includes('href="/terms"'), `footer links /terms on ${route}`);
    assert.ok(html.includes('href="/privacy"'), `footer links /privacy on ${route}`);
    assert.ok(html.includes('<footer'), `footer present on ${route}`);
    const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
    assert.equal(banners.length, 1, `exactly one banner on ${route}`);
  }
});
