// Canonical content width contract for informational and public support pages.
// Protected discovery/detail pages keep their own max-w-content layout and are
// intentionally not covered here.
//
// Run: npm test

import { test } from 'node:test';
import assert from 'node:assert/strict';
import path from 'node:path';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const WEB_DIR = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = (rel) => readFileSync(path.join(WEB_DIR, rel), 'utf8');

const INFORMATIONAL_PAGES = [
  'src/app/about/page.tsx',
  'src/app/terms/page.tsx',
  'src/app/privacy/page.tsx',
  'src/app/buyer-policy/page.tsx',
  'src/app/seller-policy/page.tsx',
  'src/app/auction-rules/page.tsx',
  'src/app/support/page.tsx',
];

test('informational pages use the canonical max-w-4xl centered container', () => {
  for (const file of INFORMATIONAL_PAGES) {
    const source = src(file);
    assert.ok(source.includes('max-w-4xl'), `${file} uses max-w-4xl`);
    assert.ok(source.includes('mx-auto'), `${file} centers its container`);
    assert.ok(source.includes('px-4'), `${file} has mobile horizontal padding`);
    assert.ok(source.includes('sm:px-6'), `${file} has responsive horizontal padding`);
    assert.doesNotMatch(source, /max-w-prose/, `${file} no longer uses max-w-prose`);
    assert.doesNotMatch(source, /max-w-content/, `${file} no longer uses max-w-content`);
  }
});

test('about page uses the canonical width for hero and body sections', () => {
  const about = src('src/app/about/page.tsx');
  const matches = about.match(/max-w-4xl/g) ?? [];
  assert.equal(matches.length, 2, 'hero and body containers both use max-w-4xl');
});

test('search page and loading shell use the canonical width', () => {
  const search = src('src/components/search/search-view.tsx');
  assert.equal((search.match(/max-w-4xl/g) ?? []).length, 2, 'both search states use max-w-4xl');
  assert.doesNotMatch(search, /max-w-content/, 'search view no longer uses max-w-content');
  const loading = src('src/app/search/loading.tsx');
  assert.ok(loading.includes('max-w-4xl'), 'search loading shell uses max-w-4xl');
  assert.doesNotMatch(loading, /max-w-content/, 'search loading shell no longer uses max-w-content');
});
