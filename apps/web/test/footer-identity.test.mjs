// Batch 1 — footer identity/contact contract (static source locks).
// Display standard: short operator "PT LABUDA", address "Bojonegoro, Kedu,
// Temanggung, Jawa Tengah", support@hishumi.com (bantuan/pertanyaan/
// pengaduan), privacy@hishumi.com (privasi/data pribadi), no phone,
// badges stay inert until real URLs exist. The full legal entity
// "PT LABUDA CIPTA ABADI" appears only in legal documents, never here.
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const footer = readFileSync(path.join(WEB_DIR, 'src/components/site-footer.tsx'), 'utf8');

test('operator identity uses only the permitted business truth', () => {
  assert.ok(footer.includes('Dikelola oleh PT LABUDA'), 'short operator name shown');
  // Comments document the standard; only rendered copy counts here.
  const rendered = footer.replace(/^\/\/.*$/gm, '');
  assert.doesNotMatch(rendered, /PT LABUDA CIPTA ABADI/, 'no full legal name in general UI');
  assert.ok(
    footer.includes('Bojonegoro, Kedu, Temanggung, Jawa Tengah'),
    'permitted address shown',
  );
  assert.doesNotMatch(footer, /Jl\.|Jalan|No\. \d+|RT\/RW|Kode Pos/i, 'no invented street-level address');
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

test('existing marketplace nav is preserved', () => {
  for (const route of ['/', '/post', '/for-sale', '/auction']) {
    assert.ok(footer.includes(`href: '${route}'`), `nav keeps ${route}`);
  }
});

test('footer links the public help page', () => {
  assert.ok(footer.includes('href="/support"'), 'footer links /support');
  assert.match(footer, /Pusat Bantuan/, 'help link label in Indonesian');
});
