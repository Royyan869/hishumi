# Hishumi Image Processor — Deployment Package

## Artifact

| Item | Value |
|---|---|
| ZIP | `dist/hishumi-image-processor.zip` (~11 MB, Console-upload safe) |
| Source | `index.js` (handler), `package.json` (manifest) |
| Build script | `scripts/build-zip.js` |
| Tests | `test/handler.test.js` (local; not included in ZIP) |

## Reproduce the ZIP

```powershell
cd aws-lambda/image-processor
# Linux-x64 sharp binaries for Lambda (cross-install from any OS):
npm install --omit=dev --os=linux --cpu=x64 --libc=glibc
node scripts/build-zip.js
# → dist/hishumi-image-processor.zip
```

Optional (when Docker daemon is running — matches Lambda AL2023 closest):

```powershell
Remove-Item -Recurse -Force node_modules
docker run --rm --entrypoint npm -v "${PWD}:/var/task" -w /var/task `
  public.ecr.aws/lambda/nodejs:22 install --omit=dev --os=linux --cpu=x64 --libc=glibc
node scripts/build-zip.js
```

Local logic tests (platform-native sharp; does not validate Linux `.node` load):

```powershell
npm install --omit=dev
npm test
```

## Lambda Console configuration

| Field | Value | Confidence |
|---|---|---|
| Function name | `hishumi-image-processor` | Owner canonical |
| Runtime | `nodejs22.x` | Chosen (matches engines >=20; 22 is current LTS on Lambda) |
| Architecture | `x86_64` | Chosen (ZIP ships `@img/sharp-linux-x64`; switch arch ⇒ rebuild ZIP with `--cpu=arm64`) |
| Handler | `index.handler` | Proven (`exports.handler` in index.js; ZIP root has index.js) |
| Region | `ap-southeast-1` | Owner canonical |
| Execution role | `hishumi-image-processor-role` | Owner canonical — **create before deploy** |
| Memory | `1024 MB` | Recommended (sharp 1200px variants); tune after load test |
| Timeout | `60 seconds` | Recommended for ≤10 MB images |
| Env vars | none | Handler reads bucket/key from the S3 event only |
| Ephemeral storage | default 512 MB | Adequate (temp files not used; buffers in memory) |
| Recursive loop detection | **keep ENABLED** | Do not disable |

### IAM (role trust + policy — Owner creates in Console)

Trust: `lambda.amazonaws.com`

Inline/attached policy minimum:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "MediaBucketObjects",
      "Effect": "Allow",
      "Action": ["s3:GetObject", "s3:PutObject"],
      "Resource": "arn:aws:s3:::hishumi-uploads/images/*"
    }
  ]
}
```

Notes:
- Trigger is restricted to prefix `images/`; object ARN above matches. Broaden to `arn:aws:s3:::hishumi-uploads/*` only if the trigger prefix is widened.
- No access to `hishumi-kyc` (KYC is isolated; handler also skips `kyc/` keys defense-in-depth).
- Basic logs: attach `AWSLambdaBasicExecutionRole` or equivalent `logs:CreateLogGroup/Stream/PutEvents`.

### S3 event trigger (Console → bucket `hishumi-uploads` → Properties → Event notifications, or Lambda → Add trigger)

| Field | Value |
|---|---|
| Event type | `ObjectCreated` (All object create events) |
| Prefix | `images/` |
| Suffix | (empty — handler filters extensions) |
| Function | `hishumi-image-processor` |

## Contract implemented (must not drift)

Outputs next to each source object (see `media_wire.go`):

- `images/…/{file}` → `…/thumbnail/{file}` (150px jpeg q80 progressive)
- → `…/medium/{file}` (600px jpeg q85 progressive) — backend list surfaces (`ListVariantDir = "medium"`)
- → `…/large/{file}` (1200px jpeg q90 progressive)
- → `…/webp/{file}.webp` (webp q85)
- `CacheControl: max-age=31536000`; metadata `original-key`, `variant`
- Skips: variant subfolders, fixed identity keys, `kyc/`, non-image extensions
- **Never writes the source key** — re-entrant events skip; no recursion

## Proof status

| Claim | Status |
|---|---|
| Handler loads; sharp + S3 client load (win32) | Proven (local) |
| Variant keys/bytes match contract | Proven (6/6 local tests, sharp 0.35.5) |
| Variant re-entry skipped (no loop) | Proven (local test) |
| ZIP: index.js at root, Linux sharp `.node` + `libvips-cpp.so` present | Proven (ZIP inspection) |
| No Labuda/old-CDN strings in ZIP | Proven (0 hits) |
| `npm audit --omit=dev` | 0 vulnerabilities (sharp upgraded to 0.35.5) |
| Linux sharp `.node` **executes** on Lambda | **UNVERIFIED** — Windows host cannot load Linux binaries; Docker daemon was down. Confirm after Owner deploy with a test upload |
| IAM/bucket/trigger exist in AWS | **UNVERIFIED** — Owner Console work |

## Known limitations

1. Cross-platform npm install (`--os=linux --cpu=x64`) was used because Docker Desktop engine was not running. The `@img/sharp-linux-x64` package contents were verified in the ZIP; runtime load on Amazon Linux is confirmed only after deploy.
2. `sharp@0.35.5` is a minor bump from 0.33 API used previously — resize/jpeg/webp surface is stable; local tests cover those paths.
3. GIF sources: sharp emits first-frame JPEG/WebP variants (same as prior 0.32 behavior for still extraction). Animated GIF output is not in contract.

## Handoff — next task: video processor deployment package

Mirror this layout under `aws-lambda/video-processor/`:

1. Package `index.js` (already has idempotency guard `hishumi-processed=faststart` — do not remove).
2. Dependencies: `@aws-sdk/client-s3` only in ZIP; **ffmpeg comes from a Lambda layer** at `/opt/bin/ffmpeg` (`FFMPEG_PATH` override available). Layer binary must be built for `x86_64` Amazon Linux + `nodejs22.x` pairing is irrelevant (layer is just ffmpeg binaries).
3. Role: separate `hishumi-video-processor-role` — `s3:GetObject`/`s3:PutObject` on `hishumi-uploads/videos/*` (in-place remux needs Get+Put on the **same** key; poster write under same prefix).
4. Trigger: `ObjectCreated` on `hishumi-uploads`, prefix `videos/`.
5. Memory 1024 MB, timeout 300 s (MAX_VIDEO_MB=100 contract in index.js header).
6. Build ZIP with the same `--os=linux --cpu=x64 --libc=glibc` flow (no native npm deps beyond SDK; ffmpeg is layer-provided — ZIP stays small).
7. Tests: local mock-S3 test proving (a) marker skip, (b) marker stamped on remux PUT, (c) poster key `{name}_poster.jpg`, (d) non-mp4 skip — adapt `image-processor/test/handler.test.js` pattern.
8. Post-deploy: upload a test mp4; confirm exactly one remux (+ one skipped follow-up invocation), poster appears, `RecursiveInvocationsDropped` stays 0.
