'use strict';
/**
 * Integration proof: handler + REAL ffmpeg/ffprobe (no execFile patching).
 * Only S3 is mocked. Run inside an environment that has ffmpeg at
 * FFMPEG_PATH or /opt/bin/ffmpeg (Docker: mount layer binaries at /opt/bin).
 *
 *   FFMPEG_PATH=/opt/bin/ffmpeg node test/integration.real.js
 */
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const os = require('node:os');
const { execFileSync } = require('node:child_process');
const { S3Client, GetObjectCommand, PutObjectCommand, HeadObjectCommand } = require('@aws-sdk/client-s3');

function findFfmpeg() {
  if (process.env.FFMPEG_PATH && fs.existsSync(process.env.FFMPEG_PATH)) return process.env.FFMPEG_PATH;
  for (const c of ['/opt/bin/ffmpeg', '/usr/bin/ffmpeg']) {
    if (fs.existsSync(c)) return c;
  }
  return null;
}

const ffmpegPath = findFfmpeg();
if (!ffmpegPath) {
  console.log('SKIP: no ffmpeg found (set FFMPEG_PATH or mount /opt/bin/ffmpeg)');
  process.exit(0); // soft-skip so CI without ffmpeg is not red
}
const ffprobePath = ffmpegPath.replace(/ffmpeg(\.exe)?$/i, (m) => m.replace('ffmpeg', 'ffprobe'));
assert.ok(fs.existsSync(ffprobePath), `ffprobe missing at ${ffprobePath}`);

// Mock S3 only.
const putCalls = [];
let getObjectImpl = null;
const realSend = S3Client.prototype.send;
S3Client.prototype.send = async function (command) {
  if (command instanceof PutObjectCommand) {
    putCalls.push(command.input);
    return { ETag: 'mock' };
  }
  if (command instanceof HeadObjectCommand) return { Metadata: {} };
  if (command instanceof GetObjectCommand) return getObjectImpl(command.input);
  return realSend.call(this, command);
};

// Handler reads FFMPEG from env at load — set before require.
process.env.FFMPEG_PATH = ffmpegPath;
const { handler } = require('../index.js');

async function main() {
  const tmp = await fs.promises.mkdtemp(path.join(os.tmpdir(), 'vint-'));
  const genInput = path.join(tmp, 'gen.mp4');
  execFileSync(ffmpegPath, [
    '-y', '-f', 'lavfi', '-i', 'testsrc=duration=1:size=128x96:rate=10',
    '-c:v', 'libx264', '-pix_fmt', 'yuv420p',
    genInput,
  ], { stdio: 'pipe' });
  const mp4 = await fs.promises.readFile(genInput);
  console.log('fixture mp4 bytes', mp4.length);

  getObjectImpl = async () => ({
    ContentLength: mp4.length,
    Body: (async function* () { yield mp4; })(),
  });

  const res = await handler({
    Records: [{ s3: { bucket: { name: 'hishumi-uploads' }, object: { key: 'videos/content/real.mp4' } } }],
  });
  const body = JSON.parse(res.body);
  console.log('handler body', body);
  console.log('puts', putCalls.map((p) => ({ key: p.Key, len: p.Body?.length, meta: p.Metadata })));

  assert.equal(body.processed, 1, `expected processed, got ${JSON.stringify(body)}`);
  const poster = putCalls.find((p) => p.Key === 'videos/content/real_poster.jpg');
  const remux = putCalls.find((p) => p.Key === 'videos/content/real.mp4');
  assert.ok(poster && poster.Body.length > 0, 'poster bytes written');
  assert.ok(remux && remux.Body.length > 0, 'remux bytes written');
  assert.equal(remux.Metadata['hishumi-processed'], 'faststart');
  assert.equal(poster.Body[0], 0xff, 'poster JPEG SOI 0xFF');
  assert.equal(poster.Body[1], 0xd8, 'poster JPEG SOI 0xD8');

  // Second invocation with marker present → skip (no extra puts).
  const putsBefore = putCalls.length;
  S3Client.prototype.send = async function (command) {
    if (command instanceof PutObjectCommand) { putCalls.push(command.input); return {}; }
    if (command instanceof HeadObjectCommand) return { Metadata: { 'hishumi-processed': 'faststart' } };
    throw new Error('unexpected');
  };
  const res2 = await handler({
    Records: [{ s3: { bucket: { name: 'hishumi-uploads' }, object: { key: 'videos/content/real.mp4' } } }],
  });
  const body2 = JSON.parse(res2.body);
  assert.equal(body2.skipped, 1, 'second hop skipped');
  assert.equal(putCalls.length, putsBefore, 'no additional puts on re-invocation');

  await fs.promises.rm(tmp, { recursive: true, force: true });
  console.log('INTEGRATION_PASS');
}

main().catch((e) => { console.error('INTEGRATION_FAIL', e); process.exit(1); });
