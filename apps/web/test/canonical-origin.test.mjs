import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { test } from 'node:test';
import { PRODUCTION_ORIGIN, resolveSiteUrl } from '../src/lib/site-url.ts';

// S-1: https://hishumi.com is the sole production canonical origin
// (HTTPS apex, no www, no trailing slash).
test('production canonical origin is the HTTPS apex domain', () => {
  assert.equal(PRODUCTION_ORIGIN, 'https://hishumi.com');
});

test('production builds always resolve to the apex, ignoring env', () => {
  const hostile = [
    'https://preview-123.vercel.app',
    'https://hishumi-web-staging.up.railway.app',
    'https://www.hishumi.com',
    'http://localhost:3000',
    'http://localhost:8080',
    'https://hishumi.com/',
    'https://hishumi.com///',
    '',
    '   ',
  ];
  for (const value of hostile) {
    assert.equal(
      resolveSiteUrl({ NODE_ENV: 'production', NEXT_PUBLIC_SITE_URL: value }),
      'https://hishumi.com',
      `env value leaked into production canonical: ${JSON.stringify(value)}`,
    );
  }
  assert.equal(resolveSiteUrl({ NODE_ENV: 'production' }), 'https://hishumi.com');
});

test('production keeps the exact apex value unchanged', () => {
  assert.equal(
    resolveSiteUrl({ NODE_ENV: 'production', NEXT_PUBLIC_SITE_URL: 'https://hishumi.com' }),
    'https://hishumi.com',
  );
});

test('non-production honors an explicit local origin for development', () => {
  assert.equal(
    resolveSiteUrl({ NODE_ENV: 'development', NEXT_PUBLIC_SITE_URL: 'http://localhost:3000' }),
    'http://localhost:3000',
  );
});

test('non-production strips trailing slashes and falls back to apex when unset', () => {
  assert.equal(
    resolveSiteUrl({ NODE_ENV: 'development', NEXT_PUBLIC_SITE_URL: 'http://localhost:3000///' }),
    'http://localhost:3000',
  );
  assert.equal(resolveSiteUrl({ NODE_ENV: 'development' }), 'https://hishumi.com');
  assert.equal(resolveSiteUrl({ NODE_ENV: 'test', NEXT_PUBLIC_SITE_URL: '   ' }), 'https://hishumi.com');
});

test('root layout resolves metadataBase through the single canonical authority', () => {
  const layout = readFileSync(new URL('../src/app/layout.tsx', import.meta.url), 'utf8');

  assert.match(layout, /resolveSiteUrl/);
  assert.match(layout, /metadataBase:\s*new URL\(resolveSiteUrl\(\)\)/);
  // No second origin source: no host literal may remain in the layout.
  assert.doesNotMatch(layout, /https?:\/\//);
  assert.doesNotMatch(layout, /www\./);
});

test('no route emits a hardcoded host in canonical or og:url', () => {
  // Canonicals and og:url are relative paths resolved via metadataBase; a
  // literal host in any route file would bypass the single authority.
  const appDir = new URL('../src/app/', import.meta.url);
  const pageFiles = collectFiles(appDir, 'page.tsx');
  assert.ok(pageFiles.length > 0, 'expected route pages under src/app');

  for (const file of pageFiles) {
    const source = readFileSync(file, 'utf8');
    assert.doesNotMatch(source, /https?:\/\//, `hardcoded host in ${file}`);
    assert.doesNotMatch(source, /www\.hishumi\.com/, `www host in ${file}`);
  }
});

function collectFiles(dir, name) {
  const found = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const url = new URL(`${entry.name}${entry.isDirectory() ? '/' : ''}`, dir);
    if (entry.isDirectory()) {
      found.push(...collectFiles(url, name));
    } else if (entry.name === name) {
      found.push(url);
    }
  }
  return found;
}
