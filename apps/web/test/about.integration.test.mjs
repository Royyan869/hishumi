// Public About page (`/about`) contract.
// Proves against the REAL production server (`next start`) that:
//   - /about is 200 and anonymous-readable
//   - the approved Hero, Latar Belakang, Gagasan HiShumi, and Pengelola
//     sections render with the approved headline and operator identity
//   - excluded feature-promotion/investor content is absent
//   - no links are emitted from the page (nothing points at a missing route)
//   - canonical metadata and Indonesian language are present
//   - the shared footer and single app-install banner remain mounted
//
// Run: npm run build && node --test --test-concurrency=1 test/about.integration.test.mjs

import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import net from 'node:net';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';
import { readFileSync } from 'node:fs';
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
      const res = await fetch(`${state.webBase}/about`, { redirect: 'manual' });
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
    .replace(/&quot;/g, '"')
    .replace(/&#x27;/g, "'")
    .replace(/\s+/g, ' ');
}

/** Main page content only, so the shared chrome cannot satisfy page assertions. */
function mainHtml(html) {
  const start = html.indexOf('<main');
  const end = html.indexOf('</main>', start);
  assert.ok(start >= 0 && end > start, 'a main element is rendered');
  return html.slice(start, end);
}

test('/about is anonymous-readable with the approved sections and copy', async () => {
  const res = await fetch(`${state.webBase}/about`, { redirect: 'manual' });
  assert.equal(res.status, 200);
  const text = visibleText(mainHtml(await res.text()));
  assert.match(text, /Tentang HiShumi/);
  assert.match(text, /Menyatukan komunitas dan aktivitas jual-beli koi dalam satu ekosistem\./);
  assert.match(text, /Latar Belakang/);
  assert.match(text, /Aktivitas komunitas, komunikasi, penemuan produk, dan transaksi koi masih tersebar di berbagai kanal\./);
  assert.match(text, /Alur penemuan hingga transaksi terfragmentasi\./);
  assert.match(text, /Informasi harga dan detail produk belum selalu tersedia\./);
  assert.match(text, /Pengguna perlu berpindah kanal\./);
  assert.match(text, /Gagasan HiShumi/);
  assert.match(text, /bukan sekadar marketplace yang ditambahkan fitur sosial/i);
  assert.match(text, /social commerce yang berangkat dari perilaku dan kebutuhan komunitas koi/);
  assert.match(text, /menyatukan aktivitas sosial dan komersial dalam satu platform/);
  assert.match(text, /Pengelola/);
  assert.match(text, /PT Labuda Cipta Abadi/);
  assert.match(text, /Bojonegoro, Kedu, Temanggung, Jawa Tengah/);
});

test('/about excludes feature-promotion and investor-only content', async () => {
  const html = await (await fetch(`${state.webBase}/about`, { redirect: 'manual' })).text();
  const main = mainHtml(html);
  const text = visibleText(main);

  assert.doesNotMatch(text, /Satu ekosistem, berbagai aktivitas/i);
  assert.doesNotMatch(text, /For Sale/);
  assert.doesNotMatch(text, /Lelang/);
  assert.doesNotMatch(text, /Promotion|Promosi/);
  assert.doesNotMatch(
    text,
    /investor|pendanaan|funding|target pertumbuhan|estimasi pasar|valuasi|20\.000|150\.000|95%/i,
    'no investor/growth/validation claims',
  );
  assert.doesNotMatch(text, /Rp\s?\d|subscription|komisi/i, 'no business-model figures');
});

test('/about emits no links that could point at unavailable routes', async () => {
  const html = await (await fetch(`${state.webBase}/about`, { redirect: 'manual' })).text();
  const main = mainHtml(html);
  const hrefs = [...main.matchAll(/href="([^"]+)"/g)].map((match) => match[1]);
  assert.deepEqual(hrefs, [], 'about page emits no links');
  assert.doesNotMatch(main, /<form/i, 'no web form on about page');
});

test('/about carries canonical metadata and Indonesian language', async () => {
  const html = await (await fetch(`${state.webBase}/about`, { redirect: 'manual' })).text();
  assert.ok(
    html.includes('href="https://hishumi.com/about"'),
    'canonical points at the apex /about URL',
  );
  assert.match(html, /<title>Tentang HiShumi — HiShumi<\/title>/);
  assert.match(html, /<html[^>]*lang="id"/, 'Indonesian page language');
  assert.match(
    html,
    /<meta[^>]*property="og:url"[^>]*content="https:\/\/hishumi\.com\/about"/,
    'og:url points at the apex /about URL',
  );
});

test('/about section headings stack above their content without two-column layout', () => {
  const source = readFileSync(path.join(APP_DIR, 'src/app/about/page.tsx'), 'utf8');
  for (const id of ['about-background', 'about-idea', 'about-operator']) {
    const match = source.match(
      new RegExp(`<section\\b[^>]*aria-labelledby="${id}"[^>]*>[\\s\\S]*?</section>`),
    );
    assert.ok(match, `section ${id} exists`);
    const section = match[0];
    const headingIndex = section.indexOf('<h2');
    const contentIndex = section.indexOf('<div');
    assert.ok(headingIndex >= 0, `${id} has a section heading`);
    assert.ok(contentIndex > headingIndex, `${id} puts content after the heading`);
    assert.doesNotMatch(section, /grid-cols|lg:grid-cols|md:grid-cols/, `${id} is not a two-column grid`);
    assert.doesNotMatch(section, /lg:flex-row|md:flex-row|sm:flex-row/, `${id} does not switch to horizontal layout`);
  }
});

test('/about keeps the shared footer and single app-install banner', async () => {
  const html = await (await fetch(`${state.webBase}/about`, { redirect: 'manual' })).text();
  assert.ok(html.includes('<footer'), 'global footer remains mounted');
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one banner on /about');
});
