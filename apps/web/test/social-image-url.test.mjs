import assert from 'node:assert/strict';
import { test, beforeEach, afterEach } from 'node:test';
import {
  fallbackSocialImage,
  toAbsoluteSocialImage,
} from '../src/lib/site-url.ts';

// S-3 correction: only HTTPS (or HTTPS-resolvable) image URLs may ever be
// published. Plain HTTP and unresolvable inputs collapse to null so callers
// substitute the brand fallback.

const REAL_ENV = { ...process.env };

beforeEach(() => {
  for (const key of Object.keys(process.env)) delete process.env[key];
  process.env.NODE_ENV = 'test';
});

afterEach(() => {
  for (const key of Object.keys(process.env)) delete process.env[key];
  Object.assign(process.env, REAL_ENV);
});

test('valid HTTPS CDN URLs are kept as-is', () => {
  assert.equal(
    toAbsoluteSocialImage('https://cdn.example.com/koi-thumb.jpg'),
    'https://cdn.example.com/koi-thumb.jpg',
  );
  assert.equal(
    toAbsoluteSocialImage('HTTPS://cdn.example.com/upper.jpg'),
    'HTTPS://cdn.example.com/upper.jpg',
  );
});

test('absolute HTTP URLs are rejected, never published', () => {
  assert.equal(toAbsoluteSocialImage('http://cdn.example.com/koi.jpg'), null);
  assert.equal(toAbsoluteSocialImage('HTTP://cdn.example.com/upper.jpg'), null);
  assert.equal(toAbsoluteSocialImage('  http://cdn.example.com/spaced.jpg  '), null);
});

test('protocol-relative URLs resolve to HTTPS', () => {
  assert.equal(
    toAbsoluteSocialImage('//cdn.example.com/koi.jpg'),
    'https://cdn.example.com/koi.jpg',
  );
});

test('root-relative URLs resolve against the canonical apex', () => {
  assert.equal(
    toAbsoluteSocialImage('/media/koi-thumb.jpg'),
    'https://hishumi.com/media/koi-thumb.jpg',
  );
});

test('invalid or unsupported inputs collapse to null (fallback)', () => {
  for (const value of [null, undefined, '', '   ', 'img/koi.jpg', 'ftp://cdn.example.com/koi.jpg', 'data:image/png;base64,xx']) {
    assert.equal(toAbsoluteSocialImage(value), null, `must reject: ${JSON.stringify(value)}`);
  }
});

test('brand fallback is an absolute HTTPS apex URL', () => {
  assert.equal(fallbackSocialImage(), 'https://hishumi.com/app_logo.png');
  assert.ok(fallbackSocialImage().startsWith('https://'));
});
