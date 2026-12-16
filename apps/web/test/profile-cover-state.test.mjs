import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import {
  isCoverImageFailed,
  resolveProfileCoverState,
} from '../src/components/user/profile-cover-state.ts';

test('cover state: active identity with a URL is present', () => {
  assert.equal(
    resolveProfileCoverState({
      degraded: false,
      coverUrl: 'https://cdn.example.com/cover.jpg',
    }),
    'present',
  );
});

test('cover state: active identity without a URL is confirmed missing', () => {
  assert.equal(
    resolveProfileCoverState({ degraded: false, coverUrl: null }),
    'missing',
  );
});

test('cover state: degraded identity is redacted, never missing', () => {
  assert.equal(
    resolveProfileCoverState({
      degraded: true,
      coverUrl: 'https://cdn.example.com/cover.jpg',
    }),
    'redacted',
  );
  assert.equal(
    resolveProfileCoverState({ degraded: true, coverUrl: null }),
    'redacted',
  );
});

test('cover image error is keyed to the exact failed URL', () => {
  assert.equal(
    isCoverImageFailed(
      'https://cdn.example.com/old.jpg',
      'https://cdn.example.com/old.jpg',
    ),
    true,
  );
});

test('a stale failure never marks a newer URL as failed', () => {
  assert.equal(
    isCoverImageFailed(
      'https://cdn.example.com/old.jpg',
      'https://cdn.example.com/new.jpg',
    ),
    false,
  );
  assert.equal(isCoverImageFailed('https://cdn.example.com/old.jpg', null), false);
  assert.equal(isCoverImageFailed(null, 'https://cdn.example.com/new.jpg'), false);
});

test('cover component wires image failure to an explicit default-free error surface', async () => {
  const source = await readFile(
    new URL('../src/components/user/profile-cover.tsx', import.meta.url),
    'utf8',
  );

  assert.match(
    source,
    /onError=\{\(\) => setFailedUrl\(coverUrl\)\}/,
    'the image error must record the exact failed URL',
  );

  const defaultHelper = source.slice(
    source.indexOf('function DefaultCover'),
    source.indexOf('function CoverError'),
  );
  const errorHelper = source.slice(
    source.indexOf('function CoverError'),
    source.indexOf('export function ProfileCover'),
  );

  assert.match(defaultHelper, /DEFAULT_COVER_SRC/, 'the official default belongs only to the default surface');
  assert.match(errorHelper, /Foto sampul tidak dapat dimuat/, 'the error surface is explicit');
  assert.doesNotMatch(
    errorHelper,
    /DEFAULT_COVER_SRC|cover_profile\.png/,
    'an image error must never render the official default',
  );
});
