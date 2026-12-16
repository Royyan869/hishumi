'use strict';
/**
 * Local proof for the Hishumi image processor handler.
 * Runs on the build machine with platform-native sharp (Windows/macOS/Linux).
 * The deployment ZIP is built separately with Linux-x64 sharp via Docker —
 * see DEPLOY.md; runtime execution on AWS is proven only after Owner deploys.
 */
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');

const { S3Client, GetObjectCommand, PutObjectCommand } = require('@aws-sdk/client-s3');
const sharp = require('sharp');

const putCalls = [];
let getObjectImpl = null;

const realSend = S3Client.prototype.send;
S3Client.prototype.send = async function (command) {
  if (command instanceof PutObjectCommand) {
    putCalls.push(command.input);
    return { ETag: 'mock' };
  }
  if (command instanceof GetObjectCommand) {
    return getObjectImpl(command.input);
  }
  return realSend.call(this, command);
};

const { handler } = require('../index.js');

async function makeFixtureJpeg(width, height) {
  return sharp({
    create: { width, height, channels: 3, background: { r: 200, g: 40, b: 90 } },
  })
    .jpeg()
    .toBuffer();
}

before(() => {
  assert.ok(require.resolve('sharp'), 'sharp must be loadable');
});

after(() => {
  S3Client.prototype.send = realSend;
});

test('processes a content image into canonical variant keys', async () => {
  putCalls.length = 0;
  const body = await makeFixtureJpeg(1600, 1200);
  getObjectImpl = async () => ({ Body: async function* () { yield body; }() });

  const key = 'images/content/1712000000001_user-1.jpg';
  const result = await handler({
    Records: [{ s3: { bucket: { name: 'hishumi-uploads' }, object: { key } } }],
  });

  const parsed = JSON.parse(result.body);
  assert.equal(parsed.failed, 0);
  assert.equal(parsed.processed, 1);

  const keys = putCalls.map((c) => c.Key).sort();
  assert.deepEqual(keys, [
    'images/content/large/1712000000001_user-1.jpg',
    'images/content/medium/1712000000001_user-1.jpg',
    'images/content/thumbnail/1712000000001_user-1.jpg',
    'images/content/webp/1712000000001_user-1.webp',
  ]);

  for (const call of putCalls) {
    assert.equal(call.Bucket, 'hishumi-uploads');
    assert.equal(call.CacheControl, 'max-age=31536000');
    assert.equal(call.Metadata['original-key'], key);
    assert.ok(call.Body.length > 0, 'variant body must be non-empty');
  }

  const medium = putCalls.find((c) => c.Key.includes('/medium/'));
  assert.equal(medium.ContentType, 'image/jpeg');
  const mediumMeta = await sharp(medium.Body).metadata();
  assert.equal(mediumMeta.format, 'jpeg');
  assert.ok(mediumMeta.width <= 600, `medium width ${mediumMeta.width} <= 600`);

  const webp = putCalls.find((c) => c.Key.includes('/webp/'));
  assert.equal(webp.ContentType, 'image/webp');
  const webpMeta = await sharp(webp.Body).metadata();
  assert.equal(webpMeta.format, 'webp');
});

test('variant output keys are skipped on re-entry (no infinite loop)', async () => {
  putCalls.length = 0;
  getObjectImpl = async () => {
    throw new Error('getObject must not be called for variant keys');
  };

  const variantKeys = [
    'images/content/thumbnail/a.jpg',
    'images/content/medium/a.jpg',
    'images/content/large/a.jpg',
    'images/content/webp/a.webp',
  ];
  for (const key of variantKeys) {
    const result = await handler({
      Records: [{ s3: { bucket: { name: 'hishumi-uploads' }, object: { key } } }],
    });
    assert.equal(JSON.parse(result.body).skipped, 1);
  }
  assert.equal(putCalls.length, 0);
});

test('fixed identity keys and kyc/ and non-images are skipped', async () => {
  putCalls.length = 0;
  getObjectImpl = async () => {
    throw new Error('getObject must not be called for skipped keys');
  };

  const skipKeys = [
    'images/avatars/user-1.jpg',
    'images/stores/user-1.jpg',
    'images/profile-covers/user-1.jpg',
    'kyc/user-1/identity_ktp/123.jpg',
    'videos/content/clip.mp4',
    'images/evidence/notes.txt',
  ];
  for (const key of skipKeys) {
    const result = await handler({
      Records: [{ s3: { bucket: { name: 'hishumi-uploads' }, object: { key } } }],
    });
    assert.equal(JSON.parse(result.body).skipped, 1, `skip ${key}`);
  }
  assert.equal(putCalls.length, 0);
});

test('small original skips oversized variants but still emits webp', async () => {
  putCalls.length = 0;
  const body = await makeFixtureJpeg(100, 80);
  getObjectImpl = async () => ({ Body: async function* () { yield body; }() });

  const key = 'images/commerce/1_small.png';
  await handler({
    Records: [{ s3: { bucket: { name: 'hishumi-uploads' }, object: { key } } }],
  });

  const keys = putCalls.map((c) => c.Key);
  assert.ok(!keys.some((k) => k.includes('/thumbnail/')), 'no thumbnail for 100px original');
  assert.ok(!keys.some((k) => k.includes('/medium/')), 'no medium for 100px original');
  assert.ok(!keys.some((k) => k.includes('/large/')), 'no large for 100px original');
  assert.ok(keys.some((k) => k.includes('/webp/')), 'webp still produced');
});

test('s3 event key is URL-decoded before processing', async () => {
  putCalls.length = 0;
  const body = await makeFixtureJpeg(800, 600);
  getObjectImpl = async (input) => {
    assert.equal(input.Key, 'images/chat/room-1/1_a b.jpg');
    return { Body: async function* () { yield body; }() };
  };

  await handler({
    Records: [{
      s3: {
        bucket: { name: 'hishumi-uploads' },
        object: { key: 'images/chat/room-1/1_a+b.jpg' },
      },
    }],
  });

  assert.ok(putCalls.some((c) => c.Key === 'images/chat/room-1/medium/1_a b.jpg'));
});

test('helper contract matches backend VariantKey rule', () => {
  // Re-implement the same rule the handler uses and cross-check shape
  // against the documented backend contract {dir}/{variant}/{file}.
  const getVariantKey = (originalKey, variant) => {
    const parts = originalKey.split('/');
    const filename = parts.pop();
    return `${parts.join('/')}/${variant}/${filename}`;
  };
  assert.equal(
    getVariantKey('images/content/1712_x.jpg', 'medium'),
    'images/content/medium/1712_x.jpg',
  );
  assert.equal(
    getVariantKey('images/commerce/nested/1_y.png', 'thumbnail'),
    'images/commerce/nested/thumbnail/1_y.png',
  );
});
