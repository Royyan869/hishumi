/**
 * AWS Lambda Function for Video Processing (Hishumi media pipeline).
 *
 * Trigger: S3 ObjectCreated on videos/* of the media bucket (hishumi-uploads).
 * NOT images/*, NOT the KYC bucket, NOT variant subfolders.
 * Runtime: Node.js 22.x, x86_64, Memory 1024 MB, Timeout 5 min.
 * S3 bucket region: ap-southeast-1 (S3_BUCKET_REGION; NOT AWS_REGION —
 *   see BUCKET_REGION comment below; prevents HTTP 301 PermanentRedirect).
 * Requires: ffmpeg Lambda layer providing /opt/bin/ffmpeg
 *   (attach at deploy time). S3 read/write scoped to the media bucket only.
 *
 * Does, per mp4 upload:
 *  1. Remux to faststart (moov atom front) IN PLACE — S3 PUT is atomic, so
 *     readers see the old or the new object, never a partial file. No DB
 *     change is needed: keys stay identical.
 *  2. Extract the middle frame as {name}_poster.jpg next to the video —
 *     the key the backend VideoPosterKey rule derives. Mobile tiles render
 *     it; the player streams the remuxed mp4 progressively.
 *
 * IDEMPOTENCY / RECURSION GUARD (mandatory):
 *  The remux writes the SAME object key, which re-fires this function's own
 *  S3 trigger. Without a guard that self-write is an unbounded
 *  S3 -> Lambda -> S3 loop (see AWS_LAMBDA_RUNAWAY_TERMINATION_NOTIFICATION,
 *  2026-09-30, account runaway termination). Guard: the remux PUT stamps
 *  object metadata hishumi-processed=faststart; every invocation HEAD-checks
 *  that marker BEFORE any work and skips when present. A user re-upload
 *  replaces the object without the marker and is processed once again.
 *  The self-PUT fires exactly one follow-up invocation, which skips — the
 *  loop terminates at depth 2 by design. Do NOT remove the HEAD guard. Do
 *  NOT disable Lambda recursive-loop detection to mask a regression here.
 *
 * Sizing contract: MAX_VIDEO_MB = 100 (== MediaUploadConfig.maxVideoSizeMb).
 * If the upload cap ever rises, raise Memory/Timeout here first.
 *
 * Skips: non-mp4, existing _poster.jpg, variant subfolders, already-processed
 * objects (metadata marker present).
 */
const { S3Client, GetObjectCommand, PutObjectCommand, HeadObjectCommand } = require('@aws-sdk/client-s3');
const { execFile } = require('node:child_process');
const { promisify } = require('node:util');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const execFileAsync = promisify(execFile);

// S3 client region MUST match the BUCKET's region, not the Lambda function's
// AWS_REGION. On Lambda, AWS_REGION is always set to the function's
// deployment region; if that differs from the bucket (e.g. function in
// us-east-1, bucket in ap-southeast-1), S3 returns HTTP 301
// PermanentRedirect. Hishumi media bucket region is fixed: ap-southeast-1.
// S3_BUCKET_REGION overrides only for non-default bucket placements —
// never fall back to AWS_REGION.
const BUCKET_REGION = process.env.S3_BUCKET_REGION || 'ap-southeast-1';
const FFMPEG = process.env.FFMPEG_PATH || '/opt/bin/ffmpeg';
// Must stay == mobile MediaUploadConfig.maxVideoSizeMb.
const MAX_VIDEO_MB = 100;
// Object-metadata marker stamped on the in-place remux PUT. S3 lowercases
// metadata keys; this name is already lowercase.
const PROCESSED_META_KEY = 'hishumi-processed';
const PROCESSED_META_VALUE = 'faststart';

const s3 = new S3Client({ region: BUCKET_REGION });

// Cold-start diagnostics (safe: no credentials, no signed URLs, no object content).
// S3_BUCKET_REGION must be the bucket's actual region; AWS_REGION is the
// function's deployment region and must never drive the S3 endpoint.
console.log(JSON.stringify({
  msg: 's3_client_init',
  bucketRegion: BUCKET_REGION,
  envS3BucketRegion: process.env.S3_BUCKET_REGION ?? null,
  envAwsRegion: process.env.AWS_REGION ?? null,
  envAwsEndpointUrl: process.env.AWS_ENDPOINT_URL ?? null,
  envAwsEndpointUrlS3: process.env.AWS_ENDPOINT_URL_S3 ?? null,
}));

// s3Send wraps every S3 call with diagnostics. On HTTP 301, the
// x-amz-bucket-region response header is the authoritative region of the
// bucket — log it so a region/endpoint mismatch is proven from runtime
// evidence, not inferred. Re-throws the original error unchanged.
async function s3Send(command, bucket, key) {
  try {
    return await s3.send(command);
  } catch (err) {
    const status = err.$metadata?.httpStatusCode ?? null;
    const headers = err.$response?.headers || {};
    const bucketRegionHeader = headers['x-amz-bucket-region'] ?? headers['X-Amz-Bucket-Region'] ?? null;
    const requestId = headers['x-amz-request-id'] ?? headers['X-Amz-Request-Id'] ?? null;
    console.error(JSON.stringify({
      msg: 's3_error',
      op: command.constructor.name,
      bucket,
      key,
      errName: err.name,
      httpStatus: status,
      xAmzBucketRegion: bucketRegionHeader,
      xAmzRequestId: requestId,
      clientRegion: BUCKET_REGION,
    }));
    if (status === 301) {
      console.error(JSON.stringify({
        msg: 's3_301_permanent_redirect',
        op: command.constructor.name,
        bucket,
        key,
        clientRegion: BUCKET_REGION,
        actualBucketRegion: bucketRegionHeader ?? 'unknown',
        hint: 'Bucket lives in x-amz-bucket-region. Set S3_BUCKET_REGION to that value (or fix the event bucket name if it is not hishumi-uploads).',
      }));
    }
    throw err;
  }
}

function isProcessableVideo(key) {
  const lower = key.toLowerCase();
  // Posters are .jpg — already excluded by the .mp4 gate below. Variant
  // subfolders never receive originals from the upload contract, but keep
  // the segment filter as defense-in-depth. KYC lives in the isolated
  // hishumi-kyc bucket and must never enter the media pipeline.
  if (lower.startsWith('kyc/')) return false;
  if (!lower.endsWith('.mp4')) return false;
  const segments = lower.split('/');
  if (segments.some((s) => ['thumbnail', 'medium', 'large', 'webp'].includes(s))) return false;
  return true;
}

function posterKey(key) {
  return key.replace(/\.mp4$/i, '') + '_poster.jpg';
}

async function isAlreadyProcessed(bucket, key) {
  try {
    const head = await s3Send(new HeadObjectCommand({ Bucket: bucket, Key: key }), bucket, key);
    return (head.Metadata || {})[PROCESSED_META_KEY] === PROCESSED_META_VALUE;
  } catch (err) {
    if (err.name === 'NotFound' || err.$metadata?.httpStatusCode === 404) return false;
    throw err;
  }
}

async function ffprobeDuration(input) {
  const ffprobe = FFMPEG.replace(/ffmpeg$/, 'ffprobe');
  try {
    const { stdout } = await execFileAsync(ffprobe, [
      '-v', 'error', '-show_entries', 'format=duration',
      '-of', 'default=noprint_wrappers=1:nokey=1', input,
    ]);
    const seconds = parseFloat(stdout.trim());
    return Number.isFinite(seconds) && seconds > 0 ? seconds : 0;
  } catch {
    return 0;
  }
}

async function processRecord(record) {
  const bucket = record.s3.bucket.name;
  const key = decodeURIComponent(record.s3.object.key.replace(/\+/g, ' '));

  if (!isProcessableVideo(key)) {
    console.log(`Skipping: ${key}`);
    return { skipped: true, key };
  }

  // Recursion guard: the in-place remux PUT re-triggers this function.
  // Already-processed objects (metadata marker present) must not be
  // remuxed again — see IDEMPOTENCY header above.
  if (await isAlreadyProcessed(bucket, key)) {
    console.log(`Skipping already-processed (idempotency guard): ${key}`);
    return { skipped: true, key };
  }

  const workdir = await fs.promises.mkdtemp(path.join(os.tmpdir(), 'vid-'));
  const input = path.join(workdir, 'in.mp4');
  const remuxed = path.join(workdir, 'out.mp4');
  const poster = path.join(workdir, 'poster.jpg');

  try {
    const obj = await s3Send(new GetObjectCommand({ Bucket: bucket, Key: key }), bucket, key);
    const sizeMb = (obj.ContentLength || 0) / (1024 * 1024);
    if (sizeMb > MAX_VIDEO_MB * 1.5) {
      throw new Error(`video ${sizeMb.toFixed(1)}MB exceeds processing ceiling`);
    }
    const chunks = [];
    for await (const chunk of obj.Body) chunks.push(chunk);
    await fs.promises.writeFile(input, Buffer.concat(chunks));

    // 1. Faststart remux (no re-encode: quality untouched).
    await execFileAsync(FFMPEG, [
      '-y', '-i', input, '-c', 'copy', '-movflags', '+faststart', remuxed,
    ]);

    // 2. Middle-frame poster.
    const duration = await ffprobeDuration(input);
    const seek = duration > 0 ? (duration / 2).toFixed(2) : '1';
    await execFileAsync(FFMPEG, [
      '-y', '-ss', String(seek), '-i', input, '-vframes', '1',
      '-q:v', '3', poster,
    ]);

    const [remuxedBytes, posterBytes] = await Promise.all([
      fs.promises.readFile(remuxed),
      fs.promises.readFile(poster),
    ]);

    // ORDER MATTERS for the idempotency contract:
    //  1) Poster first (key is *_poster.jpg — never re-enters this function).
    //  2) In-place remux LAST, stamped with the marker.
    // If we stamped the marker before the poster write, a poster failure
    // would leave an object the guard treats as done and never repaired
    // (readiness worker would only mark the row failed after 30 min).
    // With poster-first: remux failure leaves no marker → S3 async retry
    // or a clean re-upload can redo both; poster overwrite is idempotent.
    //
    // Race note: two concurrent first-hop events for the same unmarked key
    // can both pass the HEAD guard (TOCTOU). Both stamp the marker; their
    // self-PUT follow-ups skip. Termination is still bounded — there is no
    // unbounded S3→Lambda→S3 chain. Concurrent duplicate remuxes are
    // wasted work, not recursion.
    await s3Send(new PutObjectCommand({
      Bucket: bucket, Key: posterKey(key), Body: posterBytes,
      ContentType: 'image/jpeg', CacheControl: 'max-age=31536000',
    }), bucket, posterKey(key));
    await s3Send(new PutObjectCommand({
      Bucket: bucket, Key: key, Body: remuxedBytes,
      ContentType: 'video/mp4', CacheControl: 'max-age=31536000',
      Metadata: { [PROCESSED_META_KEY]: PROCESSED_META_VALUE },
    }), bucket, key);

    console.log(`Remuxed + poster done: ${key}`);
    return { success: true, key };
  } finally {
    await fs.promises.rm(workdir, { recursive: true, force: true });
  }
}

exports.handler = async (event) => {
  const results = await Promise.allSettled(
    (event.Records || []).map(processRecord),
  );
  const failed = results.filter((r) => r.status === 'rejected');
  failed.forEach((r) => console.error('Record failed:', r.reason));
  return {
    statusCode: failed.length > 0 ? 500 : 200,
    body: JSON.stringify({
      processed: results.filter((r) => r.status === 'fulfilled' && !r.value?.skipped).length,
      skipped: results.filter((r) => r.status === 'fulfilled' && r.value?.skipped).length,
      failed: failed.length,
    }),
  };
};
