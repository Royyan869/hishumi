'use strict';
/**
 * Local proof for the Hishumi video processor handler.
 *
 * Two layers:
 *  1) Unit tests with mocked S3 + mocked execFile — recursion guard, skip
 *     rules, marker stamping, failure handling. No ffmpeg required.
 *  2) Integration tests with real ffmpeg/ffprobe (FFMPEG_PATH env or PATH)
 *     against a tiny generated MP4 — only run when ffmpeg is available.
 */
const { test, before, after } = require('node:test');
const assert = require('node:assert/strict');
const path = require('node:path');
const fs = require('node:fs');
const os = require('node:os');
const { execFile } = require('node:child_process');

const { S3Client, GetObjectCommand, PutObjectCommand, HeadObjectCommand } = require('@aws-sdk/client-s3');

// ---------------------------------------------------------------------------
// Mock plumbing
// ---------------------------------------------------------------------------
const putCalls = [];
const headCalls = [];
let getObjectImpl = null;
let headObjectImpl = null;
let execFileCalls = [];
let execFileImpl = null;

const realSend = S3Client.prototype.send;
S3Client.prototype.send = async function (command) {
  if (command instanceof PutObjectCommand) {
    putCalls.push(command.input);
    return { ETag: 'mock-put' };
  }
  if (command instanceof HeadObjectCommand) {
    headCalls.push(command.input);
    return headObjectImpl(command.input);
  }
  if (command instanceof GetObjectCommand) {
    return getObjectImpl(command.input);
  }
  return realSend.call(this, command);
};

// Patch child_process.execFile BEFORE requiring the handler (it promisifies at load).
// The mock writes the output files ffmpeg would produce so the handler's
// readFile(out.mp4 / poster.jpg) steps succeed without a real ffmpeg.
// realExecMode=true delegates to the real binary (integration tests) — the
// handler holds a load-time promisify() of THIS function, so we cannot
// swap childProcess.execFile later and expect the handler to see it.
const childProcess = require('node:child_process');
const realExecFile = childProcess.execFile;
let realExecMode = false;
let realFfmpegBin = null;
let realFfprobeBin = null;
childProcess.execFile = (file, args, opts, cb) => {
  const callback = typeof opts === 'function' ? opts : cb;
  if (realExecMode) {
    const bin = file.includes('ffprobe') ? realFfprobeBin : realFfmpegBin;
    execFileCalls.push({ file: bin, args });
    return realExecFile(bin, args, { maxBuffer: 32 * 1024 * 1024 }, (err, stdout, stderr) => {
      const outPath = args[args.length - 1];
      const exists = typeof outPath === 'string' && outPath.includes('/') ? fs.existsSync(outPath) : 'n/a';
      if (err) console.error('[realExec] FAIL', bin, '->', err.message, 'stderr:', String(stderr).slice(0, 400));
      else console.error('[realExec] OK', bin, 'out=', outPath, 'exists=', exists, 'cwd=', process.cwd());
      callback(err, stdout, stderr);
    });
  }
  execFileCalls.push({ file, args });
  Promise.resolve()
    .then(async () => {
      const result = await execFileImpl(file, args);
      const out = args[args.length - 1];
      if (typeof out === 'string' && (out.endsWith('out.mp4') || out.endsWith('poster.jpg'))) {
        await fs.promises.writeFile(out, out.endsWith('poster.jpg')
          ? Buffer.from([0xff, 0xd8, 0xff, 0xdb, 0x00, 0x43])
          : Buffer.from('ftypisomremux'));
      }
      return result;
    })
    .then((result) => callback(null, result?.stdout ?? '', result?.stderr ?? ''))
    .catch((err) => callback(err));
};

const { handler } = require('../index.js');

after(() => {
  S3Client.prototype.send = realSend;
  childProcess.execFile = realExecFile;
});

function s3Event(key, bucket = 'hishumi-uploads') {
  return { Records: [{ s3: { bucket: { name: bucket }, object: { key } } }] };
}

function resetMocks() {
  putCalls.length = 0;
  headCalls.length = 0;
  execFileCalls.length = 0;
  getObjectImpl = null;
  headObjectImpl = null;
  execFileImpl = null;
}

// ---------------------------------------------------------------------------
// Unit tests (mocked S3 + mocked exec)
// ---------------------------------------------------------------------------

test('already-processed object is skipped before any ffmpeg work', async () => {
  resetMocks();
  headObjectImpl = async () => ({ Metadata: { 'hishumi-processed': 'faststart' } });
  getObjectImpl = async () => { throw new Error('GetObject must not run'); };
  execFileImpl = async () => { throw new Error('ffmpeg must not run'); };

  const res = await handler(s3Event('videos/content/1_a.mp4'));
  const body = JSON.parse(res.body);
  assert.equal(body.skipped, 1);
  assert.equal(body.processed, 0);
  assert.equal(body.failed, 0);
  assert.equal(putCalls.length, 0);
  assert.equal(execFileCalls.length, 0);
  assert.equal(headCalls.length, 1);
});

test('non-mp4, poster, variant, kyc, non-video keys are skipped', async () => {
  resetMocks();
  headObjectImpl = async () => ({ Metadata: {} });
  getObjectImpl = async () => { throw new Error('must not GetObject'); };
  execFileImpl = async () => { throw new Error('must not ffmpeg'); };

  const skipKeys = [
    'videos/content/clip_poster.jpg',
    'videos/content/medium/clip.mp4',
    'videos/content/thumbnail/clip.mp4',
    'videos/content/large/clip.mp4',
    'videos/content/webp/clip.mp4',
    'images/content/pic.jpg',
    'kyc/user-1/identity_ktp/x.mp4',
    'videos/chat/room/notes.txt',
  ];
  for (const key of skipKeys) {
    const res = await handler(s3Event(key));
    assert.equal(JSON.parse(res.body).skipped, 1, `skip ${key}`);
  }
  assert.equal(putCalls.length, 0);
  assert.equal(headCalls.length, 0, 'skipped-by-extension keys never HEAD');
});

test('fresh mp4: marker checked, poster written first, remux stamped', async () => {
  resetMocks();
  headObjectImpl = async () => ({ Metadata: {} });
  getObjectImpl = async () => ({
    ContentLength: 1024,
    Body: (async function* () { yield Buffer.from('fake-mp4'); })(),
  });
  // ffmpeg remux writes out.mp4; poster frame writes poster.jpg
  execFileImpl = async (file, args) => {
    const out = args[args.length - 1];
    if (out.endsWith('out.mp4')) return { stdout: '' };
    if (out.endsWith('poster.jpg')) return { stdout: '' };
    if (file.includes('ffprobe')) return { stdout: '2.0\n' };
    throw new Error(`unexpected exec: ${file} ${args.join(' ')}`);
  };

  const res = await handler(s3Event('videos/content/1712_x.mp4'));
  const body = JSON.parse(res.body);
  assert.equal(body.processed, 1);
  assert.equal(body.failed, 0);

  assert.equal(putCalls.length, 2);
  const posterPut = putCalls.find((p) => p.Key === 'videos/content/1712_x_poster.jpg');
  const remuxPut = putCalls.find((p) => p.Key === 'videos/content/1712_x.mp4');
  assert.ok(posterPut, 'poster key must be {name}_poster.jpg');
  assert.ok(remuxPut, 'remux writes the SAME source key');
  assert.equal(remuxPut.Metadata['hishumi-processed'], 'faststart');
  assert.equal(remuxPut.ContentType, 'video/mp4');
  assert.equal(posterPut.ContentType, 'image/jpeg');
  // Poster MUST be written before the marked remux (failure-window contract).
  assert.ok(
    putCalls.indexOf(posterPut) < putCalls.indexOf(remuxPut),
    'poster write precedes marked remux',
  );
});

test('self-PUT follow-up (marker present) terminates the loop', async () => {
  resetMocks();
  // First call: unmarked → processes; then simulate the S3 self-event by
  // flipping HEAD to report the marker (as the remux PUT just wrote).
  let processedOnce = false;
  headObjectImpl = async () => ({
    Metadata: processedOnce ? { 'hishumi-processed': 'faststart' } : {},
  });
  getObjectImpl = async () => ({
    ContentLength: 1024,
    Body: (async function* () { yield Buffer.from('fake-mp4'); })(),
  });
  execFileImpl = async (file, args) => {
    const out = args[args.length - 1];
    if (out.endsWith('out.mp4') || out.endsWith('poster.jpg')) {
      if (out.endsWith('out.mp4')) processedOnce = true; // marker lands with remux PUT
      return { stdout: '' };
    }
    if (file.includes('ffprobe')) return { stdout: '1.5\n' };
    return { stdout: '' };
  };

  // Hop 1: user upload
  const hop1 = JSON.parse((await handler(s3Event('videos/content/loop.mp4'))).body);
  assert.equal(hop1.processed, 1);
  // Hop 2: S3 re-delivery of the in-place remux PUT
  const hop2 = JSON.parse((await handler(s3Event('videos/content/loop.mp4'))).body);
  assert.equal(hop2.skipped, 1);
  assert.equal(hop2.processed, 0);
  // Total puts bounded: one poster + one remux from hop1 only
  assert.equal(putCalls.length, 2);
});

test('ffmpeg failure → failed count, no marker PUT on source', async () => {
  resetMocks();
  headObjectImpl = async () => ({ Metadata: {} });
  getObjectImpl = async () => ({
    ContentLength: 1024,
    Body: (async function* () { yield Buffer.from('fake-mp4'); })(),
  });
  execFileImpl = async (file, args) => {
    const out = args[args.length - 1];
    if (out.endsWith('out.mp4')) throw new Error('ffmpeg remux failed');
    return { stdout: '' };
  };

  const res = await handler(s3Event('videos/content/bad.mp4'));
  assert.equal(res.statusCode, 500);
  const body = JSON.parse(res.body);
  assert.equal(body.failed, 1);
  assert.equal(body.processed, 0);
  // No marked remux PUT — object stays unprocessed for retry/readiness timeout.
  assert.ok(!putCalls.some((p) => p.Key === 'videos/content/bad.mp4'));
});

test('oversized video rejected before ffmpeg', async () => {
  resetMocks();
  headObjectImpl = async () => ({ Metadata: {} });
  getObjectImpl = async () => ({
    ContentLength: 200 * 1024 * 1024, // 200 MB > 100 * 1.5
    Body: (async function* () { yield Buffer.alloc(0); })(),
  });
  execFileImpl = async () => { throw new Error('ffmpeg must not run'); };

  const res = await handler(s3Event('videos/content/huge.mp4'));
  assert.equal(res.statusCode, 500);
  assert.equal(JSON.parse(res.body).failed, 1);
  assert.equal(putCalls.length, 0);
});

test('ffprobe duration failure falls back to seek=1 and still succeeds', async () => {
  resetMocks();
  headObjectImpl = async () => ({ Metadata: {} });
  getObjectImpl = async () => ({
    ContentLength: 1024,
    Body: (async function* () { yield Buffer.from('fake-mp4'); })(),
  });
  execFileImpl = async (file, args) => {
    if (file.includes('ffprobe')) throw new Error('ffprobe missing');
    const out = args[args.length - 1];
    if (out.endsWith('poster.jpg') || out.endsWith('out.mp4')) return { stdout: '' };
    return { stdout: '' };
  };

  const res = await handler(s3Event('videos/content/noprobe.mp4'));
  assert.equal(JSON.parse(res.body).processed, 1);
  const posterCall = execFileCalls.find((c) => c.args?.includes('-vframes'));
  assert.ok(posterCall, 'poster extract ran');
  assert.ok(posterCall.args.includes('1'), 'seek fell back to 1');
});

test('URL-encoded S3 key is decoded', async () => {
  resetMocks();
  headObjectImpl = async () => ({ Metadata: {} });
  getObjectImpl = async (input) => {
    assert.equal(input.Key, 'videos/chat/room/1_a b.mp4');
    return {
      ContentLength: 1024,
      Body: (async function* () { yield Buffer.from('x'); })(),
    };
  };
  execFileImpl = async (file, args) => {
    if (file.includes('ffprobe')) return { stdout: '1\n' };
    return { stdout: '' };
  };
  await handler({ Records: [{ s3: { bucket: { name: 'hishumi-uploads' }, object: { key: 'videos/chat/room/1_a+b.mp4' } } }] });
  assert.ok(putCalls.some((p) => p.Key === 'videos/chat/room/1_a b.mp4'));
  assert.ok(putCalls.some((p) => p.Key === 'videos/chat/room/1_a b_poster.jpg'));
});

// Real-ffmpeg integration lives in test/integration.real.js (separate process,
// mocks S3 only — no child_process patching). Run:
//   FFMPEG_PATH=/opt/bin/ffmpeg node test/integration.real.js
