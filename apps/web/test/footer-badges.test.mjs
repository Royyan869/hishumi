// Footer store-badge contract (static source locks — no build, no server):
//   - badges visible with normal appearance, non-interactive until a real URL
//     is configured (per-badge nullable constants, no invented URLs)
//   - nav only targets routes that exist in src/app
//   - single canonical footer mounted once in the root layout
//   - global app-install banner untouched
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');

const FOOTER = 'src/components/site-footer.tsx';
const LAYOUT = 'src/app/layout.tsx';
const HOME_PAGE = 'src/app/page.tsx';
const BANNER = 'src/components/app-install-banner.tsx';

test('store URLs are nullable per-badge placeholders, never invented links', () => {
  const footer = src(FOOTER);
  assert.ok(footer.includes('const GOOGLE_PLAY_URL: string | null = null'), 'android URL independently nullable');
  assert.ok(footer.includes('const APP_STORE_URL: string | null = null'), 'ios URL independently nullable');
  assert.doesNotMatch(footer, /play\.google\.com|apps\.apple\.com/, 'no store URL invented');
  assert.doesNotMatch(footer, /hishumi:\/\//, 'no custom scheme invented');
  // Activation path exists: a configured URL renders a real link.
  assert.ok(footer.includes('<a href={url}'), 'setting a URL turns only that badge into a link');
});

test('badges default to non-interactive visuals with normal appearance', () => {
  const footer = src(FOOTER);
  assert.ok(footer.includes('role="img"'), 'visual-only badge semantics');
  assert.doesNotMatch(footer, /<button/, 'badges are never disabled buttons');
  assert.doesNotMatch(footer, /onClick/, 'badges carry no click handler');
  assert.doesNotMatch(footer, /disabled=|cursor-not-allowed|opacity-40|opacity-50/, 'no disabled-look styling');
  // Rendered output check: strip line comments (design notes) before asserting.
  const rendered = footer.replace(/^\/\/.*$/gm, '');
  assert.doesNotMatch(
    rendered,
    /segera hadir|coming soon|under development|placeholder/i,
    'no status/placeholder text',
  );
});

test('footer nav targets only routes that exist', () => {
  const footer = src(FOOTER);
  for (const route of ['/', '/post', '/for-sale', '/auction']) {
    assert.ok(footer.includes(`href: '${route}'`), `nav includes ${route}`);
  }
  assert.doesNotMatch(footer, /href="\/about"|href="\/help"|href="\/contact"|href="\/login"|href="\/register"/, 'no invented pages');
  assert.ok(!existsSync(path.join(WEB_DIR, 'src/app/about')), 'no about page exists — correctly omitted');
  assert.ok(existsSync(path.join(WEB_DIR, 'src/app/terms', 'page.tsx')), 'terms page exists for the legal link');
  assert.ok(existsSync(path.join(WEB_DIR, 'src/app/privacy', 'page.tsx')), 'privacy page exists for the legal link');
});

test('footer links the legal pages and help', () => {
  const footer = src(FOOTER);
  for (const href of ['href="/terms"', 'href="/privacy"', 'href="/buyer-policy"', 'href="/seller-policy"', 'href="/auction-rules"', 'href="/support"']) {
    assert.ok(footer.includes(href), `footer links ${href}`);
  }
});

test('single canonical footer mounted once in the root layout', () => {
  assert.ok(src(LAYOUT).includes('<SiteFooter />'), 'layout mounts the footer');
  assert.doesNotMatch(src(HOME_PAGE), /SiteFooter/, 'home page no longer mounts its own footer');
});

test('footer is responsive with no fixed pixel widths', () => {
  const footer = src(FOOTER);
  assert.ok(footer.includes('grid gap-8 md:grid-cols-'), 'multi-column on desktop');
  assert.ok(footer.includes('max-w-full') || footer.includes('w-full'), 'badges constrained to their column');
  assert.doesNotMatch(footer, /(?<!max-)w-\[\d+px\]/, 'no fixed pixel widths to overflow mobile');
});

test('global app-install banner is untouched by this scope', () => {
  const banner = src(BANNER);
  assert.ok(banner.includes('Gunakan aplikasi HiShumi'), 'banner copy unchanged');
  assert.ok(banner.includes('Buka aplikasi HiShumi'), 'banner promo button unchanged');
});
