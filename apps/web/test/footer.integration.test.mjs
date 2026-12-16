// Final footer — renders on every page using the root layout.
// Proves against the REAL production server (`next start`):
//   - brand intro (Owner-approved l10n copy, no "pertama" claim), logo,
//     l10n copyright copy
//   - Marketplace nav links only the available public routes
//     (/, /post, /for-sale, /auction) — no invented pages
//   - operator identity (PT LABUDA + permitted address) and the
//     two official contact emails as mailto: links (no phone number)
//   - Google Play + App Store badges visible with a normal appearance,
//     non-interactive (no href, no store URLs, no status text)
//   - exactly one shared app-install banner; exactly one footer per page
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

/** Visible text only: scripts/styles dropped, all tags stripped. */
function visibleText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, '')
    .replace(/<style[\s\S]*?<\/style>/gi, '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ');
}

/** Raw footer element only, so page content can never satisfy footer assertions. */
function footerHtml(html) {
  const start = html.indexOf('<footer');
  const end = html.indexOf('</footer>', start);
  assert.ok(start >= 0 && end > start, 'a footer element is rendered');
  return html.slice(start, end);
}

test('footer carries the brand identity without the "pertama" claim', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  assert.ok(footer.includes('src="/app_logo_text.png"'), 'canonical wordmark logo');
  assert.ok(footer.includes('alt="HiShumi"'), 'logo names the brand');
  const text = visibleText(footer);
  assert.match(text, /Platform Koi Social Commerce/);
  assert.match(
    text,
    /HiShumi adalah platform social commerce yang dirancang khusus untuk komunitas koi Indonesia\./,
  );
  assert.doesNotMatch(text, /pertama/i, 'no "first" claim on web');
});

test('footer Marketplace nav links only the available public routes', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  for (const href of ['href="/"', 'href="/post"', 'href="/for-sale"', 'href="/auction"']) {
    assert.ok(footer.includes(href), `footer links ${href}`);
  }
  const text = visibleText(footer);
  assert.match(text, /Marketplace/);
  for (const href of ['/about', '/help', '/contact', '/login', '/register']) {
    assert.ok(!footer.includes(`href="${href}"`), `no ${href} link`);
  }
});

test('footer links the legal pages and help', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  for (const href of ['href="/terms"', 'href="/privacy"', 'href="/buyer-policy"', 'href="/seller-policy"', 'href="/auction-rules"', 'href="/support"']) {
    assert.ok(footer.includes(href), `footer links ${href}`);
  }
});

test('footer shows operator identity and official contact emails', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const text = visibleText(footer);
  assert.match(text, /Dikelola oleh PT LABUDA/, 'short operator name');
  assert.doesNotMatch(text, /PT LABUDA CIPTA ABADI/, 'no full legal name in footer');
  assert.match(text, /Bojonegoro, Kedu, Temanggung, Jawa Tengah/, 'permitted address only');
  assert.ok(footer.includes('href="mailto:support@hishumi.com"'), 'support mailto link');
  assert.ok(footer.includes('href="mailto:privacy@hishumi.com"'), 'privacy mailto link');
  assert.match(text, /support@hishumi\.com/, 'support address visible');
  assert.match(text, /privacy@hishumi\.com/, 'privacy address visible');
  assert.match(text, /Bantuan/, 'support purpose');
  assert.match(text, /privasi/i, 'privacy purpose');
  assert.doesNotMatch(footer, /tel:/i, 'no phone number link');
});

test('store badges are visible, normal, and non-interactive with no status text', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const footer = footerHtml(html);
  const text = visibleText(footer);
  assert.match(text, /Google Play/, 'Google Play badge visible');
  assert.match(text, /App Store/, 'App Store badge visible');
  assert.ok(footer.includes('role="img"'), 'badges are visual elements, not controls');
  assert.doesNotMatch(footer, /apps\.apple\.com|play\.google\.com/, 'no store URLs');
  assert.doesNotMatch(footer, /hishumi:\/\//, 'no custom scheme');
  assert.doesNotMatch(
    text,
    /segera hadir|coming soon|under development|segera tersedia/i,
    'no placeholder status text',
  );
  // No disabled treatment: badges render at full appearance inside the footer.
  assert.doesNotMatch(footer, /disabled/, 'no disabled treatment on badges');
  assert.doesNotMatch(footer, /opacity-40|opacity-50|cursor-not-allowed/, 'no faded control styling');
});

test('footer keeps the l10n copyright', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const text = visibleText(footerHtml(html));
  const year = new Date().getFullYear().toString();
  assert.ok(text.includes(`© ${year} Tim HiShumi`), 'copyright follows "© {year} Tim HiShumi"');
});

test('footer change adds no second banner and no duplicate footer', async () => {
  const html = await (await fetch(`${state.webBase}/`)).text();
  const banners = html.match(/aria-label="Promosi aplikasi HiShumi"/g) ?? [];
  assert.equal(banners.length, 1, 'exactly one shared banner per page');
  const navs = html.match(/aria-label="Navigasi footer"/g) ?? [];
  assert.equal(navs.length, 1, 'exactly one footer per page');
});

test('non-home layout pages render the same footer', async () => {
  for (const route of ['/search', '/post']) {
    const html = await (await fetch(`${state.webBase}${route}`)).text();
    const footer = footerHtml(html);
    const text = visibleText(footer);
    assert.match(text, /Platform Koi Social Commerce/, `brand intro on ${route}`);
    assert.match(text, /Google Play/, `store badges on ${route}`);
    const year = new Date().getFullYear().toString();
    assert.ok(text.includes(`© ${year} Tim HiShumi`), `copyright on ${route}`);
    assert.ok(footer.includes('aria-label="Navigasi footer"'), `footer nav on ${route}`);
  }
});
