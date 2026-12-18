// Footer identity and information architecture contract.
// Static source locks matching the project's no-build footer test pattern.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const footer = readFileSync(path.join(WEB_DIR, 'src/components/site-footer.tsx'), 'utf8');

test('footer omits the logo and Beranda link', () => {
  assert.ok(!footer.includes('/app_logo_text.png'), 'wordmark logo removed');
  assert.ok(!footer.includes('href="/"'), 'home link removed');
  assert.doesNotMatch(footer, /\bBeranda\b/, 'Beranda label removed');
  const rendered = footer.replace(/^\/\/.*$/gm, '');
  assert.doesNotMatch(rendered, /<img\b/, 'no image rendered in footer');
  assert.doesNotMatch(rendered, /Platform Koi Social Commerce/, 'old tagline removed');
  assert.doesNotMatch(
    rendered,
    /HiShumi adalah platform social commerce/,
    'old brand description removed',
  );
  assert.doesNotMatch(rendered, /Dikelola oleh PT LABUDA/, 'operator line removed');
  assert.doesNotMatch(rendered, /Bojonegoro, Kedu, Temanggung, Jawa Tengah/, 'address removed');
  assert.doesNotMatch(rendered, /PT LABUDA CIPTA ABADI/, 'full legal name not in footer');
});

test('both official emails render as mailto links with clear purposes', () => {
  assert.ok(footer.includes('href="mailto:support@hishumi.com"'), 'support mailto link');
  assert.ok(footer.includes('href="mailto:privacy@hishumi.com"'), 'privacy mailto link');
  assert.match(footer, /Bantuan/, 'support purpose in Indonesian');
  assert.match(footer, /privasi/i, 'privacy purpose in Indonesian');
});

test('no phone number is exposed', () => {
  assert.doesNotMatch(footer, /tel:/i, 'no tel: link');
  assert.doesNotMatch(footer, /\+62|08\d{8,}|\(0274\)|telepon/i, 'no phone number text');
});

test('store badges stay inert without invented URLs', () => {
  assert.ok(footer.includes('const GOOGLE_PLAY_URL: string | null = null'), 'android URL nullable');
  assert.ok(footer.includes('const APP_STORE_URL: string | null = null'), 'ios URL nullable');
  assert.doesNotMatch(footer, /play\.google\.com|apps\.apple\.com/, 'no store URL invented');
});

test('footer groups follow canonical product and information labels', () => {
  assert.ok(footer.includes('Fitur'), 'Fitur heading present');
  assert.ok(!footer.includes('Marketplace'), 'old Marketplace heading removed');
  assert.ok(footer.includes("label: 'Komunitas'"), 'canonical social feature label');
  assert.ok(!footer.includes("label: 'Post'"), 'old Post label removed');
  assert.ok(footer.includes("label: 'For Sale'"), 'For Sale label present');
  assert.ok(footer.includes("label: 'Lelang'"), 'Lelang label present');
  assert.ok(footer.includes("label: 'Tentang Kami'"), 'About link label present');
  assert.ok(footer.includes('Bantuan &amp; Kontak'), 'help and contact group heading');
  assert.ok(footer.includes('Informasi'), 'information group heading');
  assert.ok(footer.includes('Unduh Aplikasi'), 'download group heading');
  for (const route of ['/post', '/for-sale', '/auction', '/about', '/terms', '/privacy', '/buyer-policy', '/seller-policy', '/auction-rules']) {
    assert.ok(footer.includes(`href: '${route}'`), `grouped link ${route}`);
  }
});

test('footer links the public help and about pages', () => {
  assert.ok(footer.includes('href="/support"'), 'footer links /support');
  assert.match(footer, /Pusat Bantuan/, 'help link label in Indonesian');
  assert.ok(footer.includes('href: \'/about\''), 'footer links /about');
});
