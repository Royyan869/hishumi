/**
 * Hishumi Image Processor — AWS Lambda
 *
 * Canonical media pipeline (Hishumi from-zero stack):
 *   mobile → backend presigned PUT → S3 (hishumi-uploads, ap-southeast-1)
 *   → this function (S3 ObjectCreated on images/*)
 *   → variant objects → CloudFront reads via backend mediaresolve.
 *
 * Output contract (must stay identical to backend
 * internal/commerce/shared/media_wire.go VariantKey):
 *   {dir}/thumbnail/{file}  150px  jpeg q80 progressive
 *   {dir}/medium/{file}     600px  jpeg q85 progressive   ← list surfaces
 *   {dir}/large/{file}      1200px jpeg q90 progressive
 *   {dir}/webp/{file}.webp  full-size webp q85
 * All writes set CacheControl max-age=31536000 and object metadata
 * original-key / variant. Variants land in subfolders that this function
 * skips on re-entry (isVariantFile) — writes never target the source key,
 * so the S3→Lambda→S3 chain terminates after one hop (no idempotency
 * marker needed; the video processor's in-place remux is the pattern that
 * requires one). Do not add in-place writes here.
 *
 * Skips (never processed as sources):
 *   - non-image extensions (backend allowlists image/jpeg,png,webp,gif + video/mp4;
 *     mp4 is the video processor's domain)
 *   - variant subfolders: /thumbnail/ /medium/ /large/ /webp/
 *   - fixed identity keys: images/avatars/ images/stores/ images/profile-covers/
 *   - kyc/ namespace (KYC lives in the isolated hishumi-kyc bucket and is
 *     never a media-stack target; this skip is defense-in-depth only)
 *
 * Non-goals (dead outputs, purged): blurhash, S3 tagging, DynamoDB metadata.
 *
 * Lambda config (see package.json / DEPLOY.md):
 *   Handler: index.handler   Runtime: nodejs22.x   Arch: x86_64
 *   Role: hishumi-image-processor-role (s3:GetObject/PutObject on hishumi-uploads only)
 *   Trigger: S3 ObjectCreated, bucket hishumi-uploads, prefix images/
 *   Env vars: none
 */
const { S3Client, GetObjectCommand, PutObjectCommand } = require('@aws-sdk/client-s3');
const sharp = require('sharp');

const s3 = new S3Client({});

// Variant sizes — mirror backend ListVariantDir = "medium" (600px q85).
const IMAGE_SIZES = {
  thumbnail: { width: 150, height: 150, quality: 80 },
  medium: { width: 600, height: 600, quality: 85 },
  large: { width: 1200, height: 1200, quality: 90 },
};

const SUPPORTED_FORMATS = ['.jpg', '.jpeg', '.png', '.gif', '.webp'];

exports.handler = async (event) => {
  console.log('Lambda triggered:', JSON.stringify(event, null, 2));

  try {
    const promises = (event.Records || []).map((record) => processImage(record));
    const results = await Promise.allSettled(promises);

    results.forEach((result, index) => {
      if (result.status === 'rejected') {
        console.error(`Failed to process record ${index}:`, result.reason);
      }
    });

    return {
      statusCode: 200,
      body: JSON.stringify({
        message: 'Image processing completed',
        processed: results.filter((r) => r.status === 'fulfilled' && r.value?.success).length,
        skipped: results.filter((r) => r.status === 'fulfilled' && !r.value?.success).length,
        failed: results.filter((r) => r.status === 'rejected').length,
      }),
    };
  } catch (error) {
    console.error('Lambda error:', error);
    throw error;
  }
};

async function processImage(record) {
  const bucket = record.s3.bucket.name;
  const key = decodeURIComponent(record.s3.object.key.replace(/\+/g, ' '));

  console.log(`Processing image: ${bucket}/${key}`);

  if (!isImageFile(key) || isVariantFile(key) || isFixedIdentityFile(key) || isKYCKey(key)) {
    console.log(`Skipping: ${key}`);
    return { skipped: true, key };
  }

  try {
    const originalImage = await s3.send(new GetObjectCommand({ Bucket: bucket, Key: key }));
    const chunks = [];
    for await (const chunk of originalImage.Body) chunks.push(chunk);
    const imageBuffer = Buffer.concat(chunks);

    const image = sharp(imageBuffer);
    const metadata = await image.metadata();

    console.log('Image metadata:', metadata);

    const processingTasks = [
      ...generateSizeVariants(bucket, key, imageBuffer, metadata),
      generateWebPVersion(bucket, key, imageBuffer),
    ];

    await Promise.allSettled(processingTasks);

    console.log(`Successfully processed: ${key}`);
    return { success: true, key };
  } catch (error) {
    console.error(`Error processing ${key}:`, error);
    throw error;
  }
}

function generateSizeVariants(bucket, key, imageBuffer, metadata) {
  return Object.entries(IMAGE_SIZES).map(([size, config]) =>
    generateVariant(bucket, key, imageBuffer, size, config, metadata),
  );
}

async function generateVariant(bucket, key, imageBuffer, sizeName, config, metadata) {
  const variantKey = getVariantKey(key, sizeName);

  // Skip if variant is larger than original.
  if (config.width > metadata.width && config.height > metadata.height) {
    console.log(`Skipping ${sizeName} - original is smaller`);
    return;
  }

  const processedImage = await sharp(imageBuffer)
    .resize(config.width, config.height, {
      fit: 'inside',
      withoutEnlargement: true,
    })
    .jpeg({ quality: config.quality, progressive: true })
    .toBuffer();

  await s3.send(
    new PutObjectCommand({
      Bucket: bucket,
      Key: variantKey,
      Body: processedImage,
      ContentType: 'image/jpeg',
      CacheControl: 'max-age=31536000',
      Metadata: {
        'original-key': key,
        variant: sizeName,
      },
    }),
  );

  console.log(`Created variant: ${variantKey}`);
  return { variant: sizeName, key: variantKey };
}

async function generateWebPVersion(bucket, key, imageBuffer) {
  const webpKey = getWebPKey(key);

  const webpImage = await sharp(imageBuffer)
    .webp({ quality: 85 })
    .toBuffer();

  await s3.send(
    new PutObjectCommand({
      Bucket: bucket,
      Key: webpKey,
      Body: webpImage,
      ContentType: 'image/webp',
      CacheControl: 'max-age=31536000',
      Metadata: {
        'original-key': key,
        variant: 'webp',
      },
    }),
  );

  console.log(`Created WebP version: ${webpKey}`);
  return { variant: 'webp', key: webpKey };
}

function isImageFile(key) {
  const ext = key.toLowerCase().substr(key.lastIndexOf('.'));
  return SUPPORTED_FORMATS.includes(ext);
}

function isVariantFile(key) {
  return (
    key.includes('/thumbnail/') ||
    key.includes('/medium/') ||
    key.includes('/large/') ||
    key.includes('/webp/')
  );
}

// Fixed-key identity photos (avatars, stores, covers) never need variants:
// small, fixed-size, overwritten in place. Skipping them keeps the pipeline
// scoped to domain content (content/commerce/chat/evidence).
function isFixedIdentityFile(key) {
  return (
    key.startsWith('images/avatars/') ||
    key.startsWith('images/stores/') ||
    key.startsWith('images/profile-covers/')
  );
}

// KYC documents belong to the isolated hishumi-kyc bucket and must never
// enter the media variant pipeline. Defense-in-depth: skip even if an event
// ever carried a kyc/ key.
function isKYCKey(key) {
  return key.startsWith('kyc/');
}

function getVariantKey(originalKey, variant) {
  const parts = originalKey.split('/');
  const filename = parts.pop();
  const path = parts.join('/');
  return `${path}/${variant}/${filename}`;
}

function getWebPKey(originalKey) {
  const parts = originalKey.split('/');
  const filename = parts.pop();
  const nameWithoutExt = filename.substr(0, filename.lastIndexOf('.'));
  const path = parts.join('/');
  return `${path}/webp/${nameWithoutExt}.webp`;
}
