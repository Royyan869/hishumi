// Footer store-badge and layout contract (static source locks — no build, no server):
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

test('footer internal links all target routes that exist', () => {
  const footer = src(FOOTER);
  const routes = new Set([
    ...[...footer.matchAll(/href:\s*'([^']+)'/g)].map((match) => match[1]),
    ...[...footer.matchAll(/href="(\/[^"]*)"/g)].map((match) => match[1]),
  ]);
  assert.deepEqual(
    [...routes].sort(),
    [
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
    ],
  );
  for (const route of routes) {
    const pageFile =
      route === '/'
        ? path.join(WEB_DIR, 'src/app/page.tsx')
        : path.join(WEB_DIR, `src/app${route}/page.tsx`);
    assert.ok(existsSync(pageFile), `route ${route} has a page`);
  }
});

test('footer links the legal pages, help, and about', () => {
  const footer = src(FOOTER);
  for (const href of [
    'href: \'/about\'',
    'href="/support"',
    'href: \'/terms\'',
    'href: \'/privacy\'',
    'href: \'/buyer-policy\'',
    'href: \'/seller-policy\'',
    'href: \'/auction-rules\'',
  ]) {
    assert.ok(footer.includes(href), `footer links ${href}`);
  }
});

test('single canonical footer mounted once in the root layout', () => {
  assert.ok(src(LAYOUT).includes('<SiteFooter />'), 'layout mounts the footer');
  assert.doesNotMatch(src(HOME_PAGE), /SiteFooter/, 'home page no longer mounts its own footer');
});

test('footer uses semantic grouped landmarks for all four columns', () => {
  const footer = src(FOOTER);
  for (const id of [
    'footer-fitur-heading',
    'footer-bantuan-heading',
    'footer-informasi-heading',
    'footer-unduh-heading',
  ]) {
    assert.ok(footer.includes(`aria-labelledby="${id}"`), `column labelled by ${id}`);
    assert.ok(footer.includes(`id="${id}"`), `heading id ${id} exists`);
  }
  assert.ok(footer.includes('<h2'), 'group headings are semantic headings');
  assert.ok(footer.includes('<ul'), 'group links use lists');
});

test('global app-install banner is untouched by this scope', () => {
  const banner = src(BANNER);
  assert.ok(banner.includes('Gunakan aplikasi HiShumi'), 'banner copy unchanged');
  assert.ok(banner.includes('Buka aplikasi HiShumi'), 'banner promo button unchanged');
});
