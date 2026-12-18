// Footer — renders on every page using the root layout.
// Proves against the REAL production server (`next start`):
//   - logo and Beranda are removed, with old brand copy gone too
//   - Fitur links use canonical labels (Komunitas, For Sale, Lelang)
//   - Bantuan & Kontak holds /support and both official mailto links
//   - Informasi holds /about and all five legal documents
//   - Unduh Aplikasi is the fourth main column with both store badges
//   - legal links are not repeated in the bottom strip
//   - Google Play + App Store badges remain visible, non-interactive visuals
//   - bottom strip only shows the dynamic copyright
//   - exactly one footer and one shared app-install banner per page
//   - footer present on home AND non-home layout pages
//
// Run: npm run build && node --test --test-concurrency=1 test/footer.integration.test.mjs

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
      const res = await fetch(`${state.webBase}/search`, { redirect: 'manual' });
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

/** Raw footer element only, so page content can never satisfy footer assertions. */
function footerHtml(html) {
  const start = html.indexOf('<footer');
  const end = html.indexOf('</footer>', start);
  assert.ok(start >= 0 && end > start, 'a footer element is rendered');
  return html.slice(start, end);
}

function navByHeading(footer, headingId) {
  const match = footer.match(
    new RegExp(`<nav[^>]*aria-labelledby="${headingId}"[^>]*>[\\s\\S]*?</nav>`),
  );
  assert.ok(match, `nav labelled by ${headingId} exists`);
  return match[0];
}

function linksIn(html) {
  return [...html.matchAll(/<a\b[^>]*href="([^"]*)"[^>]*>([\s\S]*?)<\/a>/g)].map((match) => ({
    href: match[1],
    label: visibleText(match[2]).trim(),
  }));
}

test('footer omits the logo and Beranda without old brand copy', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  assert.ok(!footer.includes('app_logo_text.png'), 'wordmark logo removed');
  assert.doesNotMatch(footer, /<img\b/, 'footer renders no image');
  assert.ok(!footer.includes('href="/"'), 'Beranda link target removed');

  const text = visibleText(footer);
  assert.doesNotMatch(text, /\bBeranda\b/, 'Beranda link label removed');
  assert.doesNotMatch(text, /Platform Koi Social Commerce/, 'old tagline removed');
  assert.doesNotMatch(text, /HiShumi adalah platform social commerce/, 'old intro removed');
  assert.doesNotMatch(text, /Dikelola oleh PT LABUDA/, 'operator line removed');
  assert.doesNotMatch(text, /Bojonegoro|Kedu|Temanggung|Jawa Tengah/, 'company address removed');
  assert.doesNotMatch(text, /PT LABUDA CIPTA ABADI/, 'full legal name not in footer');
});

test('footer Fitur group uses canonical labels and links', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const fitur = navByHeading(footer, 'footer-fitur-heading');
  assert.match(visibleText(fitur), /Fitur/);
  assert.deepEqual(linksIn(fitur), [
    { href: '/post', label: 'Komunitas' },
    { href: '/for-sale', label: 'For Sale' },
    { href: '/auction', label: 'Lelang' },
  ]);
  assert.doesNotMatch(visibleText(footer), /Marketplace/, 'old heading removed');
});

test('footer Bantuan & Kontak group holds support and both emails', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const bantuan = navByHeading(footer, 'footer-bantuan-heading');
  assert.match(visibleText(bantuan), /Bantuan & Kontak/);
  assert.deepEqual(linksIn(bantuan), [
    { href: '/support', label: 'Pusat Bantuan' },
    { href: 'mailto:support@hishumi.com', label: 'support@hishumi.com' },
    { href: 'mailto:privacy@hishumi.com', label: 'privacy@hishumi.com' },
  ]);
});

test('footer Informasi group holds About and all legal documents', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const informasi = navByHeading(footer, 'footer-informasi-heading');
  assert.match(visibleText(informasi), /Informasi/);
  assert.deepEqual(linksIn(informasi), [
    { href: '/about', label: 'Tentang Kami' },
    { href: '/terms', label: 'Syarat & Ketentuan' },
    { href: '/privacy', label: 'Kebijakan Privasi' },
    { href: '/buyer-policy', label: 'Kebijakan Pembeli' },
    { href: '/seller-policy', label: 'Kebijakan Penjual' },
    { href: '/auction-rules', label: 'Aturan Lelang' },
  ]);
});

test('footer Unduh Aplikasi column is part of the main area before the bottom strip', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const match = footer.match(
    /<section[^>]*aria-labelledby="footer-unduh-heading"[^>]*>[\s\S]*?<\/section>/,
  );
  assert.ok(match, 'Unduh Aplikasi column exists');
  const unduh = match[0];
  assert.match(visibleText(unduh), /Unduh Aplikasi/);
  assert.match(visibleText(unduh), /Google Play/);
  assert.match(visibleText(unduh), /App Store/);
  const bottomStart = footer.lastIndexOf('border-t');
  assert.ok(footer.indexOf(unduh) < bottomStart, 'store badges live in the main grid, not the bottom');
});

test('footer legal links are not duplicated in the bottom strip', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  assert.ok(!footer.includes('Navigasi legal'), 'old legal strip nav removed');
  for (const href of [
    '/about',
    '/terms',
    '/privacy',
    '/buyer-policy',
    '/seller-policy',
    '/auction-rules',
  ]) {
    const count = (footer.match(new RegExp(`href="${href}"`, 'g')) ?? []).length;
    assert.equal(count, 1, `${href} appears exactly once`);
  }
  const bottomArea = footer.slice(footer.lastIndexOf('</section>') + '</section>'.length);
  assert.deepEqual(linksIn(bottomArea), [], 'bottom strip contains no links');
  assert.doesNotMatch(
    bottomArea,
    /role="img"|Google Play|App Store/,
    'bottom strip contains no store badges',
  );
  const year = new Date().getFullYear();
  assert.equal(
    visibleText(bottomArea).trim(),
    `© ${year} Tim HiShumi`,
    'bottom strip only contains the copyright',
  );
});

test('footer emits only the approved internal link set', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const internalHrefs = linksIn(footer)
    .map((link) => link.href)
    .filter((href) => href.startsWith('/'))
    .sort();
  assert.deepEqual(internalHrefs, [
    '/about',
    '/auction',
    '/auction-rules',
    '/buyer-policy',
    '/for-sale',
    '/post',
    '/privacy',
    '/seller-policy',
    '/support',
    '/terms',
  ]);
});

test('store badges are visible, normal, and non-interactive with no status text', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const text = visibleText(footer);
  assert.match(text, /Google Play/, 'Google Play badge visible');
  assert.match(text, /App Store/, 'App Store badge visible');
  const badgeTags = [...footer.matchAll(/<div\b[^>]*role="img"[^>]*>/g)].map((match) => match[0]);
  assert.equal(badgeTags.length, 2, 'two visual-only badges');
  for (const tag of badgeTags) {
    assert.match(tag, /aria-label="(Google Play|App Store)"/, 'badge has an accessible name');
    assert.doesNotMatch(tag, /href=|tabindex=|onclick=/i, 'badge is not interactive');
    assert.doesNotMatch(tag, /cursor-pointer|hover:/i, 'badge has no click/hover affordance');
  }
  assert.doesNotMatch(footer, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
  assert.doesNotMatch(footer, /hishumi:\/\//, 'no custom scheme');
  assert.doesNotMatch(
    text,
    /segera hadir|coming soon|under development|segera tersedia/i,
    'no placeholder status text',
  );
  assert.doesNotMatch(footer, /disabled/, 'no disabled treatment on badges');
  assert.doesNotMatch(footer, /opacity-40|opacity-50|cursor-not-allowed/, 'no faded control styling');
});

test('footer keeps the l10n copyright', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const text = visibleText(footerHtml(html));
  const year = new Date().getFullYear().toString();
  assert.ok(text.includes(`© ${year} Tim HiShumi`), 'copyright follows "© {year} Tim HiShumi"');
});

test('footer appears once and adds no second banner', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one shared banner per page');
  const footers = html.match(/<footer\b/g) ?? [];
  assert.equal(footers.length, 1, 'exactly one footer per page');
});

test('non-home layout pages render the same footer', async () => {
  for (const route of ['/search', '/post', '/about']) {
    const html = await (await fetch(`${state.webBase}${route}`)).text();
    const footer = footerHtml(html);
    const text = visibleText(footer);
    assert.ok(!footer.includes('app_logo_text.png'), `logo removed on ${route}`);
    assert.ok(!footer.includes('href="/"'), `Beranda link removed on ${route}`);
    assert.match(text, /Fitur/, `Fitur group on ${route}`);
    assert.match(text, /Unduh Aplikasi/, `download group on ${route}`);
    assert.match(text, /Google Play/, `store badges on ${route}`);
    const year = new Date().getFullYear().toString();
    assert.ok(text.includes(`© ${year} Tim HiShumi`), `copyright on ${route}`);
    assert.ok(footer.includes('href="/about"'), `Informasi About link on ${route}`);
  }
});
