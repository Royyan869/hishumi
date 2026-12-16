# Hishumi Video Processor — Deployment Package

## Artifacts

| Artifact | Path | ZIP size | Extracted size | SHA-256 |
|---|---|---|---|---|
| Function ZIP | `dist/hishumi-video-processor.zip` | 2,945,167 B | 8,403,633 B | `2D3D6561A8D93E039901E547F27F2A4E32C5BA0C33BED4B7E7BD117521F1D45D` |
| FFmpeg Layer ZIP | `dist/ffmpeg-layer.zip` | 2,589,505 B | 6,404,768 B | `26A23ED39287A855ADC7A41155A5B1CF852FD30180696F6C925B4F1088B9DD53` |

**Combined extracted: 14,808,401 B — under Lambda's 262,144,000 B limit with 247,335,599 B margin (94.4%).**

Layer contents (Lambda extracts to `/opt/`):
- `bin/ffmpeg` — 3,264,240 B — minimal static ffmpeg n7.0.2 (custom AL2023 build)
- `bin/ffprobe` — 3,140,528 B — minimal static ffprobe n7.0.2

Minimal build enables only: mp4/mov demux+mux, h264 decode, mjpeg encode, faststart remux, format duration probe. No network, no unused codecs, no lavfi/x264 encoders (test fixtures are pre-generated).

After attach, binaries live at `/opt/bin/ffmpeg` and `/opt/bin/ffprobe` (handler default `FFMPEG_PATH`).

## Reproduce

```powershell
cd aws-lambda/video-processor

# Function ZIP (linux-x64 pure-JS SDK — no native deps)
npm install --omit=dev --os=linux --cpu=x64 --libc=glibc
node scripts/build-zip.js
# → dist/hishumi-video-processor.zip

# Layer: rebuild minimal ffmpeg on AL2023 (see build-minimal-al2023.sh in D:\Temp\opencode\ffmpeg-dl)
# or re-use pre-built min-out-al2023/{ffmpeg,ffprobe}, then:
# stage as bin/ffmpeg + bin/ffprobe → Compress-Archive → dist\ffmpeg-layer.zip
```

## Lambda Console configuration

| Field | Value |
|---|---|
| Function name | `hishumi-video-processor` |
| Runtime | `nodejs22.x` |
| Architecture | `x86_64` (must match layer binaries) |
| Handler | `index.handler` |
| Region | `ap-southeast-1` |
| Execution role | `hishumi-video-processor-role` (Owner-created) |
| Memory | `1024 MB` |
| Timeout | `300 seconds` (5 min — MAX_VIDEO_MB=100 contract) |
| Env vars | none required. `FFMPEG_PATH` defaults `/opt/bin/ffmpeg`. `S3_BUCKET_REGION` defaults `ap-southeast-1` — **do not use `AWS_REGION` for S3** (Lambda sets AWS_REGION to the function's deployment region; a mismatch with the bucket causes HTTP 301 PermanentRedirect). |
| Layers | attach `ffmpeg-layer` compatible with x86_64 |
| Recursive loop detection | **KEEP ENABLED** |

### IAM policy minimum (role trust: `lambda.amazonaws.com`)

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "MediaVideoObjects",
      "Effect": "Allow",
      "Action": ["s3:GetObject", "s3:PutObject"],
      "Resource": "arn:aws:s3:::hishumi-uploads/videos/*"
    }
  ]
}
```
Plus `AWSLambdaBasicExecutionRole` for logs. No `hishumi-kyc` access.

### S3 trigger (bucket `hishumi-uploads`)

| Field | Value |
|---|---|
| Event type | `ObjectCreated` (All) |
| Prefix | `videos/` |
| Suffix | (empty — handler filters `.mp4`) |
| Function | `hishumi-video-processor` |

## Contract implemented

1. Per ObjectCreated on `videos/**/*.mp4` (skip non-mp4, `kyc/`, variant subfolders).
2. **HEAD object** — if metadata `hishumi-processed=faststart` → SKIP (recursion guard).
3. GET object; reject if size > 150 MB (1.5× mobile 100 MB cap).
4. FFmpeg faststart remux (`-c copy -movflags +faststart`) to temp.
5. FFmpeg middle-frame poster → temp jpg.
6. **PUT poster first** to `{name}_poster.jpg` (backend `VideoPosterKey` rule).
7. **PUT remuxed mp4 in place** stamped `hishumi-processed=faststart`.
8. Self-PUT re-fires trigger → step 2 skips → loop terminates at depth 2.

Marker-before-poster failure window was fixed: poster is written first so a poster failure never leaves a falsely-marked source object.

## Proof status

| Claim | Status |
|---|---|
| Combined uncompressed function + layer under 262,144,000 B | **PROVEN: 14,807,823 B (94.4% margin)** |
| Unit tests 8/8 (skip rules, marker, poster-first, loop termination, failure, oversize, URL decode) | **PASS** (Docker nodejs22) |
| Integration: minimal binaries remux fixture (faststart moov-before-mdat OK), write JPEG poster (0xFFD8), stamp marker; re-invocation skips | **INTEGRATION_PASS** (Docker nodejs22 + shipped layer binaries at `/opt/bin`) |
| Minimal binaries: ELF x86-64, built on AL2023 (glibc match), ffmpeg/ffprobe n7.0.2 | **PROVEN** |
| ZIP structure: function roots `index.js`,`package.json`,`node_modules`; layer roots `bin/ffmpeg`,`bin/ffprobe`; no test/scripts/.env | **PROVEN** |
| Zero Labuda/old-CDN strings; `npm audit` 0 vulnerabilities | **PROVEN** |
| Handler on **actual AWS Lambda** with attached layer | **UNVERIFIED** — Owner deploy |
| IAM role/policy/trigger in AWS | **UNVERIFIED** — Owner Console |

## Owner upload checklist

1. Create layer from `dist/ffmpeg-layer.zip` (Console → Layers → Create → Zip file) → note layer ARN/version; architecture **x86_64**.
2. Create/update function `hishumi-video-processor` (nodejs22.x, x86_64, 1024 MB, 300 s, `index.handler`).
3. Attach role `hishumi-video-processor-role` (verify s3:Get/Put on `hishumi-uploads/videos/*` only).
4. Attach the FFmpeg layer.
5. Upload `dist/hishumi-video-processor.zip` as function code.
6. Add S3 trigger: `hishumi-uploads`, prefix `videos/`, ObjectCreated.
7. Keep recursive loop detection enabled.
8. Smoke test: upload a small MP4 to `hishumi-uploads/videos/test/…`; confirm `{name}_poster.jpg` appears; invoke function again on same key → invocation skips; CloudWatch `RecursiveInvocationsDropped` stays 0.

## Handoff — runtime integration & video testing

1. **Backend readiness worker** already probes `{poster}` via CDN HEAD (`MediaReadinessWorker`, grace 3 min, fail 30 min). No backend change needed once layer+function are live.
2. **Mobile** uploads via backend presign (`videos/content|commerce|chat|evidence/...`); poster URL is derived server-side (`VideoPosterKey`) — no client change.
3. Post-deploy integration script (Owner or next task):
   - Upload real 5–20 MB MP4 through `POST /media/upload-url` → PUT → wait ≤3 min.
   - Assert: product/content status flips `processing→ready`; `…_poster.jpg` CDN URL returns 200; player streams progressive MP4.
   - Negative: upload to `kyc/` prefix must never invoke this function (trigger prefix `videos/` + handler `kyc/` skip).
   - Recursion: CloudWatch metrics for the function — `Invocations` ≈ 2 per upload (process + skip), `RecursiveInvocationsDropped` = 0.
4. **Image processor** was not modified in this task.
5. Cost note: layer is ~56 MB unzipped (~within 250 MB layer limit); function ZIP is pure JS SDK (no native compile).
