# Phase 0.1 — Factual Baseline: Repository & System Inventory

> **Document nature:** Factual baseline inventory only. This document records what exists in the repository at the audited commit. It does not evaluate architecture quality, prescribe a target design, or recommend remediation.

**Labels used throughout:**
- **CONFIRMED** — directly observed in committed repository files or Git metadata.
- **PARTIALLY CONFIRMED** — source code/manifest evidence exists, but runtime behavior, external provisioning, or end-to-end state was not verified.
- **UNVERIFIED** — not verifiable in this read-only audit, unavailable during audit, or only claimed by documentation.

---

## 1. Scope and Method

- **Audit type:** Strictly read-only repository inventory.
- **Source of truth:** Committed repository state at HEAD `3c12aeefb4cee408a65d28eff5f64aa173267f01` on branch `main`.
- **What was inspected:** Git metadata, directory structure, application manifests, entry points, build/test scripts, environment variable **names** (values/secrets excluded), backend package/source structure, route registrations, worker/event wiring, migration source, schema DDL source, Docker/Compose/CI configuration, documentation files, and static cross-references.
- **What was NOT done:** No source/config/migration edits, no builds/tests executed, no migrations/seeds run, no database writes or resets, no dependency installation, no Git state mutation, no secret value extraction.
- **Runtime limitation:** During this audit the local Docker daemon was unavailable (`docker ps` failed with Docker Desktop Linux engine pipe error). Therefore no live database or container state was inspected; database facts in this report come from committed migration source/configuration only.
- **Only repository file created:** `docs/architecture/archive/discovery/PHASE_0_1_FACTUAL_BASELINE.md` (this report). No other file was created or modified.

---

## 2. Repository Attestation

**CONFIRMED** — observed via read-only Git commands before report creation.

| Field | Fact |
|---|---|
| Branch | `main` |
| HEAD SHA | `3c12aeefb4cee408a65d28eff5f64aa173267f01` |
| HEAD message | `Consolidate KYC and bank account convergence` |
| HEAD timestamp | `2026-12-18 09:15:40 +0700` |
| Upstream tracking | `origin/main`, ahead/behind `+0 -0` |
| Working tree status | Clean at audit start: no modified, deleted, staged, or untracked files (`git status --porcelain=v2 --branch`, `git diff`, `git diff --cached`, `git ls-files --others --exclude-standard`) |
| Local uncommitted changes | None observed at audit start |
| Recent visible history | `3c12aeef` → `3668fee9` → `2a299539` → `7948b0dc` → `2db3d2b9` |

**Note:** This report file itself is the only addition made during the task; no Git state was changed. Its creation makes it an untracked file until the owner reviews/commits it.

---

## 3. Application Inventory

### 3.1 Backend (Go)

| Item | Fact | Label |
|---|---|---|
| Location | `backend/` | CONFIRMED |
| Language/runtime | Go module `github.com/hishumi/backend`, Go `1.25.5` (`backend/go.mod:1-3`) | CONFIRMED |
| Production entry point | `backend/cmd/core_server/main.go` (`Makefile` `MAIN_PATH=./cmd/core_server`; `backend/README.md:161-168`) | CONFIRMED |
| Other command entry points | `cmd/bootstrap-admin`, `cleanup-posts`, `corpus_driver`, `dev-firebase-admin`, `es_reindex`, `midtrans_sandbox_validation`, `migrate`, `promotion-legacy-dryrun`, `recon_audit`, `worker_sql_alignment` — each has `main.go`; classification table in `backend/cmd/README.md` | CONFIRMED |
| Main Go dependencies | `gin-gonic/gin v1.11.0`, `jackc/pgx/v5 v5.9.2`, `redis/go-redis/v9 v9.17.2`, `firebase.google.com/go/v4 v4.18.0`, `elastic/go-elasticsearch/v8 v8.17.0`, `golang-jwt/jwt/v4 v4.5.2`, `google/uuid v1.6.0`, `joho/godotenv v1.5.1`, `prometheus/client_golang v1.19.1`, `shopspring/decimal v1.4.0`, `go.uber.org/zap v1.27.1` (`backend/go.mod:1-23`; Elasticsearch appears in indirect block in `go.mod` but is imported by `internal/discovery/search/infrastructure/elasticsearch/client.go:15`) | CONFIRMED |
| Build commands | `make run` → `go run ./cmd/core_server/main.go`; `make build` → `go build -o ./bin/hishumi-backend ./cmd/core_server/main.go` (`backend/Makefile:15-25`); Docker builds `hishumi-backend`, `hishumi-migrate`, `hishumi-cleanup-posts` (`backend/Dockerfile:25-33`) | CONFIRMED |
| Test commands | `make test` → `go test -v ./...`; `make test-integration-auth` → `go test -tags integration -v -timeout 120s ./internal/identity/auth/delivery/http/...`; `make test-worker-sql-alignment` → `go run ./cmd/worker_sql_alignment` (`backend/Makefile:27-38`); `make coverage`, `make lint`, `make fmt` (`Makefile:40-51`) | CONFIRMED |
| CI execution of backend tests | GitHub Actions runs guard scripts, `go build ./...`, `go test ./cmd/migrate/...`, migration smoke, selected integration suites (`internal/commerce/auction/...`, `internal/worker/...`, `tests/...`, `internal/finance/...`) and unit lanes for finance/order/worker (`.github/workflows/guardrail.yml:123-229`) | CONFIRMED |
| Environment configuration | `config.Load()` reads env vars and optionally `.env` via `godotenv.Load()` (`backend/internal/config/config.go:340-343`). Template: `backend/.env.example`; root also has `.env.example` and `.env.staging.example`. Variable names include DB/Redis/Elasticsearch/Firebase/JWT/Midtrans/payout/AWS-S3/CDN/KYC/CORS/rate-limit/logging/worker-disable and feature flags (`backend/.env.example`). Values not reproduced. | CONFIRMED |
| DB configuration authority | `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE`; `DATABASE_URL` overrides discrete DB fields when set (`config.go:358-380, 497-508`); default host localhost, port 5432, user hishumi; `DB_NAME` has no default and is required (`config.go:365, 486`). Test DB fields `DB_TEST_*`; default test name `hishumi_test` (`config.go:375`). | CONFIRMED |
| Integrations | PostgreSQL, Redis, Elasticsearch, Firebase Admin, Midtrans Snap/Iris payout, S3 presigning + CDN URL resolution, outbox/workers, REST + WebSocket server | CONFIRMED (source), PARTIALLY CONFIRMED (deployed infrastructure) |
| Documentation status | `backend/README.md` (setup, migrations, reference data, realtime/outbox architecture, troubleshooting); `backend/cmd/README.md` (command authority classification); `backend/migrations/README.md`; architecture mapping `docs/engineering/mappings/BACKEND_ARCHITECTURE_MAP.md`; handoffs/assessments under `docs/engineering/`. Root README lists `backend/`. | CONFIRMED |

### 3.2 Mobile (Flutter)

| Item | Fact | Label |
|---|---|---|
| Location | `apps/mobile/` | CONFIRMED |
| Framework manifest | Flutter app package `name: hishumi`, `version: 1.0.0+1`; Dart SDK `^3.9.2` (`apps/mobile/pubspec.yaml:1-8`) | CONFIRMED |
| Flutter tool version evidence | `.metadata` records stable channel revision `a402d9a4376add5bc2d6b1e33e53edaae58c07f8`; README states Flutter SDK `3.9.2 or higher` (`apps/mobile/README.md:7-11`); CI pins `flutter-version: '3.41.7'` (`.github/workflows/guardrail.yml:234-237`) | CONFIRMED for manifest/CI pins; exact local Flutter version UNVERIFIED |
| Entry point | `lib/main.dart` (`main()` initializes services, Firebase/auth/analytics/notifications/WebSocket, runs `HiShumiApp` via `ProviderScope`); app shell `lib/app.dart` referenced; generated localizations `lib/generated/app_localizations.dart` (`lib/main.dart:1-120`, `l10n.yaml`) | CONFIRMED |
| Source organization | Top-level `lib/core`, `lib/domains` (`chat`, `commerce`, `finance`, `social`, `system`, `user`), `lib/features` (`home`, `marketplace`, `search`), `lib/shared`, `lib/generated`, `lib/l10n` | CONFIRMED |
| Main dependencies | `flutter_riverpod ^3.0.0`, `dio ^5.7.0`, `web_socket_channel ^3.0.1`, Firebase packages (`firebase_core`, `firebase_auth`, `firebase_messaging`, `firebase_analytics`, `firebase_crashlytics`, `firebase_performance`), `google_sign_in`, `webview_flutter`, `flutter_secure_storage`, `shared_preferences`, `go_router`, `cached_network_image`, `camera`, `image_picker`, `file_picker`, `video_player`, `chewie`, `flutter_local_notifications`, `google_maps_flutter`, `google_places_flutter`, `wechat_assets_picker`, `geolocator`, `geocoding`, `share_plus`, `url_launcher`, `csv`, `pdf`, `qr_flutter`, `mobile_scanner`, `printing`, `timezone`, `intl` (`apps/mobile/pubspec.yaml:10-100`) | CONFIRMED |
| Build/run commands | README: `flutter pub get`, `flutter run` (Android/iOS/Web/device), `flutter build apk --debug/--release`, `flutter build appbundle --release`, `flutter build ios --debug --no-codesign`, `flutter build ios --release`, `flutter build web --release` (`apps/mobile/README.md:12-69`) | CONFIRMED |
| Test/analysis commands | README: `flutter test`, `flutter test --coverage`, targeted `flutter test ...`, `flutter analyze`, format/codegen commands (`apps/mobile/README.md:177-209`); CI runs `flutter test --no-pub` and guard/format/analyzer steps (`.github/workflows/guardrail.yml:240-330`) | CONFIRMED |
| Environment/configuration | No `.env`; README says build-time `--dart-define=API_BASE_URL=...` and `--dart-define=API_WS_URL=...`; Android Maps key via `android/local.properties` `MAPS_API_KEY`; Dart maps/places config in `lib/core/src/config/google_config.dart` (`README.md:251-275`). API config reads `API_BASE_URL`/`API_WS_URL` (`lib/core/api/config/api_config.dart:39-93`), with localhost debug defaults and `https://api-staging.hishumi.com` staging defaults. Firebase config in `lib/firebase_options.dart`. `l10n.yaml` points ARB source `lib/l10n` → generated `lib/generated`. | CONFIRMED (values/secrets not inspected) |
| Integrations | Backend REST under `/api/v1`, WebSocket `/api/v1/ws`, backend-issued S3 presigned upload URLs (`lib/core/services/s3_service.dart:30-70`), Firebase Auth/FCM/Analytics/Crashlytics/Performance, Midtrans payment flow via `webview_flutter` dependency/README payment notes, Google Maps/Places/Sign-In | PARTIALLY CONFIRMED (code/manifest) |
| Documentation status | `apps/mobile/README.md` (setup, builds, realtime architecture, testing, config, troubleshooting, platforms); mapping `docs/engineering/mappings/MOBILE_ARCHITECTURE_MAP.md`; handoff `docs/engineering/handoffs/2026-12-16-mobile-mapping.md` | CONFIRMED |

### 3.3 Admin (React/Vite)

| Item | Fact | Label |
|---|---|---|
| Location | `apps/admin/` | CONFIRMED |
| Framework manifest | `hishumi-admin-web` `0.0.0`, ESM; React `^19.2.0`, React DOM `^19.2.0`, Vite `^7.2.4`, TypeScript `~5.9.3`, React Router DOM `^7.1.3`, Zustand `^5.0.3`, Firebase `^11.1.0`, Tailwind CSS `^3.4.17`, Vitest `^4.1.8` (`apps/admin/package.json`; `vite.config.ts`) | CONFIRMED |
| Entry point | `apps/admin/index.html` → `src/main.tsx` (wraps `<App />` in `BrowserRouter`, applies stored theme); routing in `src/App.tsx`; pages under `src/pages/` | CONFIRMED |
| Source structure | `src/components`, `hooks`, `lib` (including `lib/api/`), `pages`, `store`, `test`, `types`; route/page modules include orders, resolution cases, governance, appeals, warnings, withdrawals, users, admins, audit logs, support, verifications, alerts, finance, payment methods, promotions, platform config, inbox | CONFIRMED |
| Build/test commands | `npm run dev` (vite), `npm run build` (`tsc -b && vite build`), `npm run lint`, `npm run test` (`vitest run`), `npm run test:watch`, `npm run preview`, `npm start` (`serve -s dist`) (`apps/admin/package.json` scripts; `README.md:102-116`) | CONFIRMED |
| CI coverage | `.github/workflows/guardrail.yml:230-232` runs admin `npm ci && npm run build`; no admin `npm test` step found in current workflow | CONFIRMED |
| Environment configuration | `.env.local.example` and `.env.local` exist; `VITE_FIREBASE_AUTH_DOMAIN`, `VITE_FIREBASE_PROJECT_ID`, `VITE_FIREBASE_STORAGE_BUCKET`, `VITE_FIREBASE_MESSAGING_SENDER_ID`, `VITE_FIREBASE_APP_ID`, `VITE_FIREBASE_API_KEY` (read in `src/lib/firebase.ts:5-10`), `VITE_API_BASE_URL` (default `http://localhost:8080` in `src/lib/api/client.ts:5`). Values not reproduced. | CONFIRMED (names), UNVERIFIED (actual configured values) |
| Integrations | Backend REST; Firebase Auth (email/password + Google popup); token stored in localStorage key `admin_token`; calls `/api/v1/auth/firebase/exchange` and `/api/v1/admin/me`; capability-gated routes via `RequireCapability`; per-domain API modules in `src/lib/api/` (alerts, auctions, finance, governance, notifications, orders, outbox, payment methods, platform, promotion monitoring/reviews, reconciliation, resolution cases, sellers, support, users) | CONFIRMED |
| Realtime transport | No WebSocket/SSE transport found in admin source; inbox update signaling uses browser `CustomEvent` + REST refetch (`src/lib/adminInboxEvents.ts`); comments explicitly say no polling/WebSocket/global state manager in inbox hook | PARTIALLY CONFIRMED (static source search) |
| Documentation status | `apps/admin/README.md` (tech stack, auth model/bootstrap, setup, commands, folder structure, API integration, capability model, production build); mapping `docs/engineering/mappings/ADMIN_ARCHITECTURE_MAP.md`; handoff `docs/engineering/handoffs/2026-12-16-admin-mapping.md`; root README lists `apps/admin/` | CONFIRMED |

### 3.4 Website (Next.js)

| Item | Fact | Label |
|---|---|---|
| Location | `apps/web/` | CONFIRMED |
| Framework manifest | `hishumi-web` `0.1.0`, ESM, Node engine `>=20.9.0`; `next ^16.4.6`, React `^19.2.0`, TypeScript `^5.9.3`, Tailwind `^3.4.17` (`apps/web/package.json`); Next config `next.config.mjs` | CONFIRMED |
| Entry point | Next App Router under `src/app/`: `layout.tsx`, `page.tsx`, `error.tsx`, `not-found.tsx`, `robots.ts`, `sitemap.ts`; route directories include `about`, `auction`, `auction-rules`, `buyer-policy`, `for-sale`, `post`, `privacy`, `profile`, `search`, `seller-policy`, `support`, `terms`, plus dynamic `[id]` routes under auction/for-sale/post/profile and internal `app/api/search` directory | CONFIRMED |
| Build/test commands | `npm run dev` (next dev), `npm run build` (next build), `npm start`, `npm run lint`, `npm run typecheck` (`tsc --noEmit`), `npm run test` (`node --test --test-concurrency=1 "test/**/*.test.mjs"`) (`apps/web/package.json`; README `:40-47`) | CONFIRMED |
| Test files | 50+ `test/*.test.mjs` files including API contract, index/detail integration, SEO/robots/sitemap, legal/status/projection tests (`apps/web/test/`) | CONFIRMED |
| CI coverage | No `apps/web` build/test step found in `.github/workflows/guardrail.yml` | CONFIRMED (absence in current workflow) |
| Environment configuration | `.env.example` defines `API_BASE_URL` (server-only backend host root), `NEXT_PUBLIC_SITE_URL` (public canonical origin), `ROBOTS_INDEXING_ENABLED` (server-only indexing switch) (`apps/web/.env.example`; `src/lib/api.ts:55-62`, `src/lib/page` refs `src/lib/indexing.ts:15`, `src/lib/site-url.ts:13-35`) | CONFIRMED |
| Integrations | Read-only public backend API via server-side `fetchPublic` with `cache: 'no-store'`, envelope parsing; public endpoints include `/api/v1/for-sale`, `/api/v1/auctions`, `/api/v1/feed`, `/api/v1/search/*`, `/api/v1/posts/:id` (+ comments), `/api/v1/users/:id` (+ posts/ratings), `/api/v1/posts/trending`, etc. (`src/lib/api.ts:140-430+`). No login/registration/mutations; no direct Firebase/S3/WebSocket integration found. | CONFIRMED (source) |
| Documentation status | `apps/web/README.md` (scope, setup, env, scripts, implemented routes); `apps/web/AGENTS.md`; mapping `docs/engineering/mappings/WEBSITE_ARCHITECTURE_MAP.md`; handoff `docs/engineering/handoffs/2026-12-16-website-mapping.md`; root `README.md` Active Areas lists backend/admin/mobile but does **not** list `apps/web` | CONFIRMED |

---

## 4. Infrastructure Inventory

| Component | Role (actual evidence) | Used by | Configuration locations | Direct dependencies | Status / Evidence |
|---|---|---|---|---|---|
| PostgreSQL | Primary relational database; schema baseline + migration ledger; backend repositories/workers | Backend directly; mobile/admin/web indirectly through backend | `docker-compose.yml:9-28` (`postgres:16-alpine`, database `hishumi`, local volume/healthcheck); CI service `postgres:16` (`.github/workflows/guardrail.yml:13-26`); backend `DB_*` / `DATABASE_URL` (`internal/config/config.go:358-380, 497-508`); migrations baseline generated with pg_dump 16.14 per header | Backend pgxpool; tests testdb; migrations | **CONFIRMED (source/config)**; live DB state UNVERIFIED (Docker unavailable) |
| Redis | Presence lease/state + pub/sub event distribution; server readiness/health check; backend initialization dependency | Backend only directly | `docker-compose.yml:30-48` (`redis:7-alpine`, volume/healthcheck); env `REDIS_*`/`REDIS_URL` (`config.go:382-389, 510-516`); usage `internal/presence/redis_repository.go`, `internal/realtime/presence_subscriber.go`, `cmd/core_server/main.go:462-466`, `routes_core.go:1783-1800` | Backend go-redis v9 | **CONFIRMED (source/config)**; runtime availability UNVERIFIED |
| Object storage / AWS S3 | Private media bucket + separate private KYC bucket; backend mints SigV4 presigned PUT/GET/DELETE URLs (custom implementation without AWS SDK); mobile uploads directly via presigned URL | Backend (signing/resolution); mobile (upload); admin (KYC presigned GET); web (reads resolved URLs via API); Lambda image processor reads/writes media bucket | `internal/platform/s3presign/presign.go:1-100`; env `AWS_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `S3_BUCKET_NAME`, `S3_BUCKET_REGION`, `S3_KYC_BUCKET_NAME`, `CDN_BASE_URL` (`config.go:400-406`); wiring `internal/serverboot/dependencies.go:2484-2600`; upload routes `routes_core.go:282-285`, `:675-681` | Backend; mobile S3Service; AWS Lambda `aws-lambda/image-processor/index.js`; CloudFront/CDN when configured | **CONFIRMED (source/config)**; deployed bucket/IAM/CloudFront state UNVERIFIED (lambda DEPLOY notes IAM/bucket/trigger not created by repo) |
| Search engine (Elasticsearch) | Search indexes for users, For Sale, auctions; search API queries and reconciliation workers | Backend directly; mobile/web consume search endpoints; admin has no direct ES config found | `docker-compose.yml:50-64` (`elasticsearch:8.15.3`, single node no security local); env `ELASTICSEARCH_URL`, `ELASTICSEARCH_USERNAME`, `ELASTICSEARCH_PASSWORD` (`config.go:46-50, 477-480`); client `internal/discovery/search/infrastructure/elasticsearch/client.go:15-40`; boot wiring `dependencies.go:3097-3122`; reconcile workers `internal/worker/search_*_reconcile_worker.go` | Backend go-elasticsearch v8; local Docker ES | **CONFIRMED (source/config)**; production ES deployment UNVERIFIED; boot comments indicate search endpoints return 503 if unavailable (`dependencies.go:3099,3106`) |
| Firebase | Authentication (ID token verification/exchange), push notifications, mobile analytics/crash/perf, admin sign-in | Backend Admin SDK (auth verification, FCM); mobile SDKs; admin Firebase Auth; website none found | Backend env `FIREBASE_PROJECT_ID`, `FIREBASE_SERVICE_ACCOUNT_KEY_PATH`, `DEV_MOCK_FIREBASE_AUTH` (`config.go:392-393, 208-210`); Docker entrypoint materializes `FIREBASE_SERVICE_ACCOUNT_JSON` to temp file (`docker-entrypoint.sh:16-20`); mobile `lib/firebase_options.dart`, pubspec Firebase packages; admin `src/lib/firebase.ts` and `VITE_FIREBASE_*` env names; `backend/pkg/firebase/firebase.go` | Backend; mobile; admin | **CONFIRMED (source/config)**; actual Firebase project credentials/provisioning NOT inspected |
| Payment provider (Midtrans Snap + Iris disbursement/payout) | Payment initiation/Snap token, webhook verification/finalization, payout submission/status/webhook, reconciliation | Backend directly; mobile payment UI via `webview_flutter` dependency/README payment notes; admin payment methods/withdrawals/finance pages; website none | `backend/pkg/midtrans/` (client, payout client, signatures, webhook, status, refund inquiry); env `MIDTRANS_SERVER_KEY`, `MIDTRANS_CLIENT_KEY`, `MIDTRANS_ENVIRONMENT`, `MIDTRANS_NOTIFICATION_URL`, `MIDTRANS_IRIS_*`, `PAYOUT_*` (`config.go:434-470`); routes `/webhooks/payment/midtrans`, `/webhooks/payout` (`routes_core.go:34-38,84-92`); config validation `core_server/main.go:586-615`; `infra/README.md` payment callback contract | Backend; mobile (payment flow); Midtrans external network | **CONFIRMED (source/config)**; local public callback ingress explicitly documented as missing/incomplete in `infra/README.md`; real sandbox delivery UNVERIFIED |
| Email | No outbound email provider/client found in backend/package manifests/env examples; `backend/internal/util/email.go` only normalizes email strings (`NormalizeEmail`) | None found in repository | No SMTP/SendGrid/SES/Mailgun config keys found in `backend/.env.example` or app manifests | None found | **UNVERIFIED / not implemented in repository source** (Firebase Auth external email behavior not implemented/verified here) |
| Push notification | FCM push delivery, notification persistence, retry queue; local notification display on mobile; no push config found for admin/web | Backend Firebase Admin SDK + notification/push workers; mobile `firebase_messaging` + `flutter_local_notifications` + notification services/streams; admin/web no push registration found | Backend `pkg/firebase`, `internal/interaction/notification`, `internal/worker/notification_worker*.go`, `push_retry_worker.go`; env FCM via Firebase; mobile pubspec/FCM service code | Firebase Cloud Messaging; mobile OS notification permissions | **CONFIRMED (source/config)**; actual delivery UNVERIFIED |
| Container / deployment | Backend multi-stage Docker image; runtime user `app`; binaries backend/migrate/cleanup-posts; copied migrations; entrypoint optionally runs migrations (`RUN_MIGRATIONS_AT_STARTUP` default true) then server; local Compose for PG/Redis/ES; AWS Lambda image processor package+zip+deployment doc; DB backup/restore scripts | Backend container; local dev stack; AWS Lambda media pipeline | `backend/Dockerfile`; `backend/docker-entrypoint.sh:1-42`; `docker-compose.yml`; `aws-lambda/image-processor/{index.js,package.json,DEPLOY.md,dist/hishumi-image-processor.zip}`; `scripts/db_backup.{sh,ps1}`, `db_restore.{sh,ps1}`; `infra/README.md` | Docker; AWS Lambda/S3/Sharp; no Dockerfile found for admin/mobile/web; no Kubernetes/IaC manifests found in repository | **PARTIALLY CONFIRMED (files present)**; production deployment topology UNVERIFIED |
| CI/CD | GitHub Actions workflow `Guardrail` on push/PR to `main`/`develop`; service Postgres 16; guard scripts, Go build/migration smoke/integration subsets, admin build, mobile test/guards/format/analyzer | Repository | `.github/workflows/guardrail.yml` (only workflow file in `.github/workflows/`) | GitHub Actions runner, Docker service container, Node/npm, Flutter action, Go | **CONFIRMED**; no deployment/release workflow found |
| Observability | Backend Prometheus `/metrics` endpoint + monitoring/realtime metrics; system health handler; worker liveness; Prometheus scrape config file exists | Backend | `cmd/core_server/routes_core.go:62-63`; `internal/monitoring/{prometheus_metrics.go,realtime_metrics.go,system_health_handler.go,worker_liveness.go}`; `ops/prometheus/prometheus.phase-c-search-shadow.yml` | Prometheus scrape external | **PARTIALLY CONFIRMED (code/config)**; running Prometheus deployment UNVERIFIED |

**Container image/runtime facts (CONFIRMED from files):**
- Docker Compose services: `postgres` (`postgres:16-alpine`), `redis` (`redis:7-alpine`), `elasticsearch` (`docker.elastic.co/elasticsearch/elasticsearch:8.15.3`) — `docker-compose.yml:9-64`.
- Backend Docker builder `golang:1.25.5`, runtime `alpine:3.20`, non-root user `app` (UID 10001), `WORKDIR /app/backend`, migration directory copied to `./migrations` — `backend/Dockerfile:12-62`.
- Entrypoint default `RUN_MIGRATIONS_AT_STARTUP:-true` runs `./bin/hishumi-migrate` before `./bin/hishumi-backend` (`docker-entrypoint.sh:35-41`); `.env.example:234` sets `RUN_MIGRATIONS_AT_STARTUP=false`; `backend/README.md:76,92-96` describes server not auto-applying migrations and container startup behavior.

---

## 5. Backend Domain Inventory

> Structure below reports actual package/folder layout and source files as-is. Folder names are not asserted to be correct domain boundaries. Static internal import scan is used for observed dependency edges; runtime dependency injection wiring is centered in `backend/internal/serverboot/dependencies.go`.

### 5.1 Domain map

| Domain group | Package locations | Main entities/models | Application services/use cases | Repository/persistence | HTTP handlers/routes | Workers / events | Observed internal dependencies (static imports) |
|---|---|---|---|---|---|---|---|
| Identity (`identity`) | `internal/identity/{auth,user,address,username}` | `identity/auth/entity/refresh_session.go`; `identity/user/domain/entity/{user,user_profile,locale,phone}.go`; `identity/address/entity/{address,public_origin}.go` | `auth/application/{token_service,logout_current_session_service}.go`; `user/application/user_profile_service.go`; `address/application/address_service.go` | `*/infrastructure/repository`, `identity/user/repository` | `identity/auth/delivery/http/auth_handler.go`; `identity/user/delivery/http/user_handler.go`; `identity/address/delivery/http/address_handler.go`; routes: `/api/v1/auth/firebase/exchange`, `/auth/refresh`, `/auth/complete-profile`, `/auth/logout`, `/auth/logout-all`, `/auth/terms/accept`, `/auth/sessions`; `/api/v1/users`, `/addresses` groups (`routes_core.go:127-154,167-...,238-...,267,707`) | Session eviction hooks via realtime/worker (`ws_eviction_handler.go`); auth outbox/terms acceptance in handler; no dedicated identity worker folder | platform(15), commerce(6), pkg(4), governance(3), middleware(3), interaction(2), util(2), audit(2) |
| Governance (`governance`) | `internal/governance/{audit,evaluator,moderation,support,verification,viewercontext}`; admin audit logger also `internal/audit/admin_audit_logger.go` | `governance/audit/entity/audit_event.go`; moderation entities `appeal, canonical_case, decision, enforcement, moderation_resource_type, report, warning`; support `event, sla, sla_order, template, ticket*, ...`; verification `kyc_required, user_verification, verification_document` | audit `audit_service`; moderation `appeal_service, case_service, decision_service, report_service, warning_service`; support `support_service, template_service`; verification `verification_service, verification_document_service` | `*/repository`, `*/infrastructure` directories; governance audit repository | `governance/moderation/delivery/http/{appeal_handler,governance_admin_handler,report_handler,warning_handler}.go`; `governance/support/delivery/http/support_handler.go`; `governance/verification/delivery/http/{admin_verification_handler,verification_handler}.go`; admin governance routes under `/api/v1/admin/governance` and other groups (`routes_core.go:678,884,1510`) | Cross-domain handlers in `internal/worker/`: `moderation_event_handler.go`, `moderation_ws_eviction_handler.go`, `support_user_reply_handler.go`, `resolution_alert_handler.go`, `refund_failed_alert_handler.go`, etc.; outbox/events via platform/outbox + event handlers; chat/consumer handlers | platform(14), middleware(7), social(7), audit(2), interaction(2), discovery(2), commerce(2), finance(1) |
| Finance (`finance`, `core/escrow`) | `internal/finance/{application,bankaccount,billing,delivery,entity,infrastructure,refund,repository,verifier,worker}`; `internal/core/escrow` | `finance/bankaccount/entity/bank_account.go`; `finance/billing/entity/billing_transaction.go`; `finance/entity/reconciliation_result.go`; `finance/infrastructure/db/models/{financial_account,ledger}.go`; `core/escrow/entity/escrow.go` | `finance/application/{finance_service,withdraw_service}.go`; `bankaccount/application/bank_account_service.go`; `billing/application/{billing_service,billing_payment_initiation_service}.go`; `refund/application/refund_service.go`; `core/escrow/application/escrow_service.go` | `finance/infrastructure/db`, `finance/infrastructure/repository`, `finance/repository`; subdomain `infrastructure`/`repository` | `finance/delivery/http/{admin_finance_handler,admin_payout_handler,admin_reconciliation_handler,payout_webhook_handler,withdrawal_handler_unified}.go`; `finance/bankaccount/delivery/http/{admin_bank_account_handler,bank_account_handler}.go`; `finance/worker/webhook_handler.go`; routes including `/api/v1/payments`, `/api/v1/bank-accounts`, `/api/v1/withdraw`, `/webhooks/payout`, admin finance/payout/reconciliation groups | `internal/finance/worker/webhook_handler.go`; cross-domain `internal/worker/{reconciliation_worker_v2.go,rec6_refund_dispatch_worker.go,total_money_invariant_worker.go,escrow_integrity_worker.go,withdrawal_monitoring_worker.go,payment_*_worker.go,refund_failed_alert_handler.go}`; outbox events for withdrawal/payout/refund | platform(21), identity(7), commerce(6), middleware(5), audit(5), core(4), integration(2), pricing(2) |
| Commerce (`commerce`) | `internal/commerce/{auction,forsale,governance,media,negotiation,order,paymentmethod,product,productview,promotion,response,seller,shared,shipping,subscription}` | auction `auction, auction_bid, timing_policy, cancel_reason`; forsale `for_sale, status, visibility, preparation_time`; negotiation `negotiation_session, negotiation_price_history, resource_type`; order `order, order_item, order_source_type, order_status, overdue, recipient_contact, shipping_proof`; order/rating `order_rating`; order/resolution `resolution_case`; paymentmethod `method`; product `product, validation`; productview `product_view_event`; seller `seller_profile, seller_reputation_state`; shipping `city_override, shipping_coverage, shipping_setup, transport_type`; shipping/quote `shipping_quote`; subscription `subscription` | auction `auction_service`; forsale `create_for_sale_usecase, for_sale_service`; negotiation `negotiation_service`; order `order_{completion,creation,payment,preflight,query}_service, order_service`; rating `rating_service`; resolution `resolution_service`; shipping services `for_sale_shipping_service, seller_shipping_service, shipping_service`; shipping quote `shipping_quote_service`; subscription `seller_onboarding_service, subscription_payment_service, subscription_service`; paymentmethod has catalog package `catalog.go` | Per-subdomain `infrastructure`/`repository`; `order/repository`, `order/infrastructure`, `forsale/repository`, `negotiation/repository`, `product/repository`, `seller/repository`, `subscription/repository`, `shipping/infrastructure` | Handlers: `auction/delivery/http/{auction_handler,admin_auction_handler}.go`; `forsale/delivery/http/for_sale_handler.go`; `negotiation/consumer/{for_sale_lifecycle_event_handler,negotiation_closed_message_handler}.go`; `order/delivery/http/{order_handler,admin_order_handler}.go`; `order/rating/delivery/http/rating_handler.go`; `order/resolution/delivery/http/{resolution_handler,admin_resolution_handler}.go`; `paymentmethod/delivery/http/admin_payment_method_handler.go`; `product/delivery/http/variety_handler.go`; `seller/delivery/http/seller_handler.go`; `shipping/delivery/http/{product_shipping_handler,seller_shipping_handler,shipping_handler}.go`; `shipping/quote/delivery/http/shipping_quote_handler.go`; `subscription/delivery/http/{admin_subscription_config_handler,admin_subscription_recovery_handler}.go`; routes groups `/for-sale`, `/auctions`, `/products`, `/orders`, `/seller`, `/shipping`, `/resolution-cases`, promotions/browse | `internal/worker`: auction start/end/settlement, order auto-complete/overdue cancel/overdue reminder/payment timeout, seller reputation recompute, seller store image reconciliation, seller subscription expiry/reconciliation, promotion planned finish; consumers in `commerce/negotiation/consumer`, `interaction/chat/consumer`; outbox events through `platform/outbox` | platform(61), identity(41), pkg(23), governance(17), pricing(9), interaction(7), integration(7), finance(7) |
| Payment integration (`integration/payment`) | `internal/integration/payment/{application,delivery,infrastructure}` | `infrastructure/db/models/payment.go` | `canonical_finalization_service, payment_initiation_service, payment_query_service, snap_service` | `infrastructure/db/models` + payment persistence used by finance/worker | `delivery/http/{payment_handler,payment_webhook_handler}.go`; payment routes `/api/v1/payments` (`routes_core.go:253`), Midtrans webhook `/webhooks/payment/midtrans` (`:86`) | Worker/handlers payment discovery/expiry/refund dispatch under `internal/worker`; outbox payment events via registry | commerce(16), finance(8), platform(7), pricing(5), identity(2), core(2), worker(1) |
| Pricing (`pricing`) | `internal/pricing/{discount,promotion,token}`; promotion has `contract`, `cutover`, `monitoring`, `delivery` subpackages | discount `discount`; token `pricing_token`; promotion contract `contract, contract_geography, contract_target, creative`; delivery `delivery_event, delivery_ticket, qualified_impression`; promotion `creative_validation, external_product_media_limits/type, stop_reason, target_type` | discount `discount_service`; promotion `promotion_service`; contract `contract_service, creative_service, pause_service, selection_service`; delivery `delivery_service, qualification_service`; token `pricing_token_service` | `*/infrastructure`, `*/repository`, promotion `repository/` | `discount/delivery/http/discount_handler.go`; `promotion/contract/delivery/http/contract_handler.go`; `promotion/delivery/http/{measurement_handler,qualification_handler}.go`; `promotion/monitoring/delivery/http/admin_monitoring_handler.go`; `token/delivery/http/pricing_token_handler.go`; routes `/api/v1/promotions`, `/promotions/contracts`, `/pricing`, `/discounts` (`routes_core.go:288,763,1628-1646`) | `internal/worker` promotion planned finish, monitoring/reconciliation workers; promotion delivery/outbox events; cutover ops docs/artifacts `ops/promotion-cutover/` | commerce(25), platform(16), finance(13), identity(6), middleware(3), pkg(1) |
| Interaction (`interaction`) | `internal/interaction/{bidding,chat,notification,saved_item}` | chat entities `attachment_projection, chat_media_asset, chat_message, chat_message_resource_occurrence, chat_read_state, chat_room, message_type, room_type, time`; notification entities `actor, audience, fcm_token, notification, notification_content, notification_types, push_delivery, settlement_failed_content`; saved_item `saved_item`; bidding depends on auction/entity elsewhere | `bidding/application/bidding_service.go`; `chat/application/chat_service.go`; `notification/service/push_service.go`; `saved_item/application/saved_item_service.go` | chat `infrastructure`, `repository`; notification `infrastructure`; saved_item `infrastructure`, `repository` | `bidding/delivery/http/bidding_handler.go`; `chat/delivery/http/chat_handler.go`; `notification/delivery/http/{admin_notification_handler,fcm_token_handler,notification_handler}.go`; `saved_item/delivery/http/saved_item_handler.go`; routes `/api/v1/chat`, `/notifications`, `/saved-items` (`routes_core.go:351,492,1470`) | `internal/worker` notification worker family (`notification_worker*.go`), push retry, chat media cleanup, outbox archival/worker, moderation event handlers; chat consumers in `chat/consumer`; realtime integration (`realtime(2)`); Redis presence via presence | commerce(21), platform(13), pkg(5), social(3), governance(3), realtime(2), identity(1), middleware(1) |
| Social (`social`) | `internal/social/{feed,graph,like,post}` | feed `feed_item`; graph `user_block, user_follow, user_mute`; like `like`; post `comment, comment_media, mention_occurrence, post, post_media, post_resource_occurrence, post_status, post_tagged_user, content_visibility, post_access, share_eligibility, share_reference, errors` | feed `feed_service`; graph `social_service`; like `like_service, comment_like_service`; post `post_service, comment_service` | `*/infrastructure`, post `repository` | `feed/delivery/http/feed_handler.go`; `graph/delivery/http/follow_handler.go`; `like/delivery/http/like_handler.go`; `post/delivery/http/{post_handler,comment_handler,post_trash_handler,resource_projection_handler}.go`; routes `/api/v1/feed`, `/api/v1/posts`, `/likes`, `/shares`, social routes under `/api/v1/users/:id` (`routes_core.go:167-235,1412-1559`) | `internal/worker` post trash purge, projection worker, search reconcile workers, notification worker social; outbox events (`post.engagement.changed`, `user.graph.changed`) via outbox/realtime catalog | governance(23), platform(22), commerce(19), pkg(17), identity(6), pricing(3), middleware(1) |
| Discovery/Search (`discovery/search`) | `internal/discovery/search/{application,delivery,entity,infrastructure/elasticsearch}` | `search_errors.go`, `search_history.go`, `search_result.go` | `search_service.go` | `infrastructure/elasticsearch` client/index/reconcile/doc sources for users, for-sale, auctions | `delivery/http/search_handler.go`; routes `/api/v1/search/{for-sale,auctions,posts,users}` (`routes_core.go:170-180,482`) | `internal/worker/search_{users,for_sale,auctions}_reconcile_worker.go` | commerce(9), governance(7), pkg(6), platform(4), pricing(3), identity(1), social(1) |
| Platform/Shared (`platform`) | `internal/platform/{admin,alert,async,bootstrap,capability,config,event,events,geography,idempotency,logger,masking,mediaresolve,mediastaging,mediaupload,og,outbox,rate_limit,response,s3presign,schemaguard,versioning}` | `capability/entity/{actor,user_capability}.go`; `config/entity/config.go`; `alert/entity/alert.go`; `outbox/infrastructure/db/models/outbox_message.go`; geography/versioning/rate-limit packages | admin `admin_service, sla_service`; alert `alert_service, escalation_service`; capability `capability_service`; config `config_service`; rate limit `rate_limit_service`; versioning `version_service`; async `async_action_service`; platform outbox application/infrastructure | `admin/infrastructure, repository`; `capability/infrastructure, repository`; `config/infrastructure`; `alert/infrastructure, repository`; `outbox/infrastructure`; `idempotency/repository`; embedded geography data `geography/data` | admin `delivery/http/{admin_handler,outbox_replay_handler,role_handler}.go`; alert `delivery/http/admin_alert_handler.go`; capability `delivery/http/capability_handler.go`; config `delivery/http/platform_config_handler.go`; geography `delivery/http/handler.go`; mediaupload `handler.go`; og `delivery/http/handler.go`; response/middleware; routes include `/og/*`, `/api/v1/admin/*`, `/api/v1/geographies`, `/api/v1/media/upload-url`, `/metrics`, health endpoints (`routes_core.go:53-108,282-285,720-730,781-890`) | Cross-domain workers in `internal/worker`: alert detection, media orphan/reconciliation/readiness, outbox worker/archival, system monitoring, projection; platform outbox/event model + event registry | audit(7), middleware(6), commerce(5), governance(3), interaction(2), integration(2), identity(2) |
| Realtime & Presence (`realtime`, `presence`) | `internal/realtime`, `internal/presence`, `internal/presence/delivery/http` | realtime connection/hub/envelope/room authorizer/event catalog; presence types | realtime handler dispatch/room authorization; presence `service.go` over `redis_repository.go`/`db_repository.go`/`sweeper.go` | Redis repository (`internal/presence/redis_repository.go` Lua scripts/leases/pubsub); DB repository | `realtime/websocket_handler.go`; `presence/delivery/http/presence_handler.go`; routes `/api/v1/ws`, `/api/v1/ws/stats`, `/api/v1/users/presence` (`routes_core.go:138-143,280`) | `internal/worker/ws_eviction_handler.go`, `moderation_ws_eviction_handler.go`, `presence_last_seen_handler.go`; Redis PubSub subscriber `realtime/presence_subscriber.go` | realtime: governance(4), identity(2), presence(2), interaction(1), commerce(1), platform(1); presence: platform(2), governance(1) |
| Cross-domain workers (`worker/`) | `backend/internal/worker/` (67 non-test Go files; includes rules/mocks) | Worker structs use entities/models from commerce/finance/interaction/etc. | — | DB repositories/tx via dependencies | No HTTP routes (background jobs; some also expose admin handlers via projection/admin handler files) | Worker files include outbox worker/archival/registry, notification workers, auction start/end/settlement, order auto-complete/overdue cancel/reminder/payment timeout, payment discovery/expiry, promotion planned finish, reconciliation v2, escrow integrity, total money invariant, alert detection, cleanup workers (chat media, post trash, idempotency, push retry), media orphan/readiness reconciliation, seller reputation/store image/subscription expiry, search reconcile, projection worker, SLA escalation, refund dispatch, withdrawal monitoring, system monitoring, support/moderation event handlers | platform(37), commerce(35), interaction(19), finance(10), identity(5), integration(4), discovery(3), social(3) |
| Supporting packages | `internal/config`, `internal/middleware`, `internal/monitoring`, `internal/projection`, `internal/serverboot`, `internal/util`, `internal/core/escrow`, `internal/audit` | `config` structs; middleware helpers; monitoring metrics/liveness; projection repository; `util/email.go` | middleware error/auth/capability/rate-limit/actor context; serverboot dependency wiring + worker start; monitoring metrics/liveness | `projection/repository.go` | middleware handlers (error handler, auth, capability, rate limiter, request ID, logger); `monitoring/system_health_handler.go`; serverboot wiring `dependencies.go` | `monitoring/worker_liveness.go` interfaces with worker liveness; serverboot `StartWorkers` (referenced in tests and `cmd/core_server/main.go:203-204`) | serverboot imports commerce(41), platform(25), interaction(19), governance(18), pricing(14), social(13), finance(11), identity(8); middleware imports platform(13), identity(4) |

### 5.2 HTTP route surface observed in `backend/cmd/core_server/routes_core.go`

- **CONFIRMED:** route file declares groups/handlers for:
  - Health/monitoring: `/health`, `/health/live`, `/health/system`, `/health/ready`, `/metrics` (`routes_core.go:53-63`, `:103`).
  - Public OG/share aliases: `/og/for-sale/:id`, `/og/auction/:id`, `/og/profile/:id`, `/og/content/:id`, plus `/for-sale/:id`, `/auction/:id`, `/profile/:id`, `/content/:id` (`:66-74`).
  - Webhooks: `POST /webhooks/payment/midtrans`, `POST /webhooks/payout`, `GET /webhooks/payout/health` (`:84-92`).
  - Auth public endpoints: `/api/v1/auth/firebase/exchange`, `/auth/refresh`, `/auth/complete-profile` (`:124-128`).
  - WebSocket: `/api/v1/ws`, `/api/v1/ws/stats` with `HiShumiAuthMiddleware` + `UserLookupMiddleware` (`:138-143`).
  - Authenticated auth routes: `/api/v1/auth/logout`, `/logout-all`, `/terms/accept`, `/sessions`, `/sessions/:family_id` (`:145-154`).
  - Strict public browse group (`/api/v1` with `StrictBrowseHiShumiAuthMiddleware`): For Sale list/detail/search, varieties, auctions list/detail/bids/search, search posts/users, public users/profile posts/ratings, posts/trending/detail/tagged/comments, like stats, feed (`:167-235`).
  - Authenticated `/api/v1` groups include: payments `/payments` (`:253`), users `/users` (`:267`), pricing `/pricing` (`:288`), orders `/orders` (`:294`), resolution cases `/resolution-cases` (`:319`), auctions `/auctions` + seller subgroup (`:325-330`), saved items `/saved-items` (`:351`), for-sale seller routes `/for-sale` (`:380`), products `/products` (`:422`), shipping `/shipping` (`:448`), search `/search` (`:482`), chat `/chat` (`:492`), seller `/seller` and workspace (`:598,649`), verification `/verification` (`:678`), bank accounts `/bank-accounts` (`:692`), addresses `/addresses` (`:707`), geography `/geographies` (`:724`), withdraw `/withdraw` (`:742`), discounts `/discounts` (`:763,772`), admin `/admin` + governance subgroup (`:781,884`), likes `/likes` (`:1412`), content/posts `/posts` (`:1424`), shares `/shares` (`:1440`), notifications `/notifications` (`:1470`), reports `/reports` (`:1510`), social user routes `/users/:id` (`:1559`), promotions `/promotions` + contracts (`:1628,1646`).
- **CONFIRMED:** route registrations count observed in file: GET 188, POST 128, PUT 24, PATCH 4, DELETE 24.
- Handlers are spread across domain `delivery/http` packages (see table above); common middleware files under `backend/internal/middleware/` (`auth.go`, `hishumi_auth.go`, `hishumi_strict_browse.go`, `capability_middleware.go`, `role_middleware.go`, `active_account_middleware.go`, `actor_context.go`, `error_handler.go`, `rate_limiter.go`, `request_id.go`, `logger.go`, `user_lookup.go`).

### 5.3 Event / outbox surfaces (CONFIRMED structure)

- Platform outbox package: `backend/internal/platform/outbox/application`, `infrastructure/db/models/outbox_message.go`, `infrastructure/repository/{outbox_repository,outbox_archive_repository}.go`.
- Event type/model: `internal/platform/event/outbox_event.go`; event metadata `internal/platform/events/events.go`; realtime event catalog `internal/realtime/event_catalog.go`.
- Worker outbox components: `internal/worker/outbox_worker.go`, `outbox_archival_worker.go`, `outbox_event_registry.go`, plus rule files (`outbox_stuck_rule.go`, `outbox_dlq_spike_rule.go`).
- Domain consumers found: `internal/commerce/negotiation/consumer/{for_sale_lifecycle_event_handler,negotiation_closed_message_handler}.go`; `internal/interaction/chat/consumer/{negotiation_event_handler,order_chat_link_handler}.go`.
- Outbox model referenced by docs: `/go run ./cmd/core_server` boot/worker wiring and README realtime/outbox architecture section (`backend/README.md:223-397`).

---

## 6. Database Inventory

> **Source-vs-live distinction:** All schema facts below are from committed migration/source files. The live database was **not** inspected because the Docker daemon was unavailable; no statement here asserts that local/staging database state matches the committed migration directory.

### 6.1 Database engine/config evidence

| Fact | Evidence | Label |
|---|---|---|
| Local/CI PostgreSQL family | `postgres:16-alpine` in `docker-compose.yml:9-10`; `postgres:16` service in `.github/workflows/guardrail.yml:13-15` | CONFIRMED |
| Baseline provenance | `000001_canonical_schema.up.sql:1-18` states generated 2026-12-16 from isolated replay on PostgreSQL 16.14 with pg_dump 16.14 | PARTIALLY CONFIRMED (documented provenance; replay not independently reproduced) |
| Backend DB connection config | `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE`, pool fields; `DATABASE_URL` override; test DSN fields `DB_TEST_*` (`internal/config/config.go:60-88, 358-380, 497-508, 702+`) | CONFIRMED |
| Local Compose DB identity | `POSTGRES_USER: hishumi`, `POSTGRES_DB: hishumi`, `POSTGRES_PASSWORD` present (value not reproduced); port 5432; named volume `postgres_data` (`docker-compose.yml:9-27`) | CONFIRMED (names), secrets not exposed |
| Live database read-only access | Attempted `docker ps`; Docker daemon unavailable (pipe error). No read-only live catalog query performed in this phase. | UNVERIFIED / unavailable |

### 6.2 Migration directory and active files

**Directory:** `backend/migrations/` (**CONFIRMED**)

| File | Lines | Role | Label |
|---|---:|---|---|
| `000001_canonical_schema.up.sql` | 3591 | Canonical baseline: schema from zero + seed rows + extensions; header still describes itself as `CANDIDATE ... NOT an active migration. Lives outside backend/migrations/` (`:1-2`) | CONFIRMED file/provenance text; artifact intent/accuracy not evaluated here |
| `000003_terms_acceptance.up.sql` | 45 | Forward migration: `terms_acceptances` table + `platform_configs` `terms_active_version` dormant seed | CONFIRMED |
| `README.md` | 55 | Documents executor authority, active files, intentional retired version 2 gap, adding migrations, seed ownership | CONFIRMED |

- Active migration versions in directory: **1** and **3**; version **2** is absent (`000002_drop_legacy_kyc_booleans.up.sql` not present). README states version 2 retired because legacy KYC columns never exist in baseline, gap intentional, versions not renumbered/reused (`backend/migrations/README.md:43-53`). **CONFIRMED.**
- Version chain ordered `000001` → `000003`; README states chain head `000003`. **CONFIRMED.**
- No `.down.sql` files in directory; README states runner is forward-only and down files never executed (`README.md:31-34,60-61`). **CONFIRMED.**

### 6.3 Migration runner, CLI and ledger

| Item | Fact | Evidence | Label |
|---|---|---|---|
| Migration CLI | `backend/cmd/migrate/main.go`: loads config, creates pgx pool, pings DB, logs database (host:port/name), calls `EnsureSchemaMigrationsTable`, resolves dir via flag or `ResolveDir(".")`, loads migrations, computes head from last sorted version, computes pending as local versions `> before`, logs chain stats, calls `migration.Run`, then `geography.Seed`, `paymentmethodcatalog.Ensure`, `subscriptionbootstrap.EnsureActiveConfig`, re-reads `CurrentVersion`, logs version transition, exits fatal if `after != head` | `cmd/migrate/main.go:30-142` | CONFIRMED |
| Executor package | `backend/pkg/migration/executor.go`: `Split` (`:58`), `cleanupStatement` (`:156`), `CurrentVersion` (`:182`), `canonicalBaselineFile = "000001_canonical_schema.up.sql"` (`:197`), `ResolveDir` (`:210`), `EnsureSchemaMigrationsTable` (`:261`), `isStandaloneTxControl` (`:314`), `LoadMigrations` (`:322`), `Run` (`:383`) | `executor.go` | CONFIRMED |
| Ledger table DDL | Creates `public.schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())` if absent; detects existing table without `name` column as `ErrLegacyMigrationTable` and fails closed without dropping | `executor.go:17-23,261-308` | CONFIRMED |
| Current applied version | `SELECT COALESCE(MAX(version), 0) FROM public.schema_migrations` | `executor.go:182-189` | CONFIRMED |
| Migration loading | Reads top-level `*.up.sql` files (ignores subdirectories), `sort.Strings`, version = `strings.Split(filename, "_")[0]` via `fmt.Sscanf("%d")`, name suffix `.up.sql` removed | `executor.go:322-367` | CONFIRMED |
| Execution semantics | For each migration: existence check by `version` only; skip if exists; otherwise `Split` SQL, filter exact `BEGIN;`/`COMMIT;`; if SQL text contains substring `ADD VALUE` execute each statement individually outside tx then insert ledger row; otherwise one tx wrapping statements + ledger insert; rollback on error | `executor.go:383-477` | CONFIRMED |
| Extension preamble | `Run` executes `CREATE EXTENSION IF NOT EXISTS pgcrypto` before migration loop | `executor.go:388-393` | CONFIRMED |
| Server schema boot/readiness | `cmd/core_server/main.go`: resolves dir/loads migrations, head = last version (`:369-382`); `schemaVersionGate` errors only if `current < expected` (`:329-340`); boot `assertSchemaCurrentOrFatal` (`:421-447`); `/health/ready` schema probe (`:405-415`, route `routes_core.go:103-108`); startup logs schema version. Server also runs finance bootstrap and payment catalog ensure at boot (`main.go:173-190`, `:315-326`, `payment_catalog_health.go:183-220`). | files cited | CONFIRMED |
| Test DB migration harness | `backend/pkg/testdb/testdb.go`: `Setup` acquires lifecycle advisory lock, `migrateOnce` runs `runMigrationsRaw`; raw path acquires lock, drops extensions `btree_gist`/`uuid-ossp`/`pgcrypto`, drops/recreates `public` schema, runs `migration.Run`, normalizes `promotion_cutover_freeze`, calls `geography.Seed`; cleanup truncates all tables / releases lock | `pkg/testdb/testdb.go:70-200, 581-687, 689-773` | CONFIRMED |

### 6.4 Seed / bootstrap mechanisms found

| Mechanism | Location | What it does | Invocation points | Label |
|---|---|---|---|---|
| Baseline migration seed rows | `migrations/000001_canonical_schema.up.sql` seed section (123 INSERTs total) | Inserts rows into `payment_methods` (8), `platform_configs` (6), `promotion_cutover_freeze` (1), `seller_subscription_configs` (1), `support_greeting_templates` (38), `support_quick_replies` (42), `varieties` (27) (counts by target from source scan) | Applied by migration runner when version 1 runs | CONFIRMED |
| Terms config seed | `migrations/000003_terms_acceptance.up.sql:43-45` | Inserts `platform_configs` key `terms_active_version` with null values/on conflict do nothing | Applied by migration runner when version 3 runs | CONFIRMED |
| Geography master seed | `internal/platform/geography/seed.go` (`//go:embed data/geography.tsv.gz`; CopyFrom levels province→regency→district→village; no-op if `COUNT(*) > 0`) | Populates `canonical_geographies` from embedded BPS dataset (header in baseline notes 91,143 rows excluded from baseline) | `cmd/migrate/main.go:98-103`; `pkg/testdb/testdb.go:763-767` | CONFIRMED |
| Payment method catalog ensure | `internal/commerce/paymentmethod/catalog/catalog.go:195-216` (`Ensure` inserts missing entries `ON CONFLICT DO NOTHING`; never updates existing rows) | Ensures canonical payment method rows exist | `cmd/migrate/main.go:105-116`; `cmd/core_server/payment_catalog_health.go:188-204` (called at boot) | CONFIRMED |
| Seller subscription config ensure | `internal/commerce/subscription/bootstrap/config.go:61-114` (`EnsureActiveConfig` inserts canonical 70000/365/7 config only if table completely empty) | Restores singleton seller subscription config | `cmd/migrate/main.go:118-131`; `cmd/core_server/payment_catalog_health.go:210-220` | CONFIRMED |
| Finance system account bootstrap | `internal/finance/application/system_account_bootstrap.go:118+` (`EnsureSystemAccounts`) | Ensures required finance system accounts | `cmd/core_server/main.go:173-178,315-326` (`bootstrapFinanceOrFatal`) | CONFIRMED |
| Test bootstrap normalization | `pkg/testdb/testdb.go:747-767` | Resets schema, runs migrations, normalizes `promotion_cutover_freeze` row, seeds geography | Test DB setup | CONFIRMED |
| Admin bootstrap CLI | `backend/cmd/bootstrap-admin` (README `cmd/README.md`) | Promotes existing verified active user to admin role + capability grants in one transaction; no HTTP endpoint | Operator CLI | CONFIRMED (docs/source presence; CLI not executed) |
| Dev Firebase admin CLI | `backend/cmd/dev-firebase-admin` (README `cmd/README.md`; source files `main.go`, `provision.go`) | Dev-only Firebase Auth user provisioning; refuses outside `ENV=development` | Development operator CLI | CONFIRMED (source/docs) |
| Seed CLIs removed | `backend/README.md:108-110` states legacy `cmd/seed`, `cmd/seed-demo`, `cmd/dev-reset-data` were purged and must not be recreated; no such directories in `backend/cmd` listing | — | CONFIRMED (absence in current `cmd` listing + README statement) |

### 6.5 Schema DDL inventory (from `000001_canonical_schema.up.sql` + `000003_terms_acceptance.up.sql`)

**Source counts (CONFIRMED via source scan):**

- `000001` object declarations: **118 `CREATE TABLE`**, **54 `CREATE TYPE ... AS ENUM`**, **17 `CREATE FUNCTION`**, **18 `CREATE TRIGGER`**, **4 `CREATE EXTENSION IF NOT EXISTS`** (`btree_gist`, `pg_trgm`, `pgcrypto`, `uuid-ossp`), **278 `CREATE INDEX` + 52 `CREATE UNIQUE INDEX`**, **123 `INSERT INTO public.*`**, **118 `PRIMARY KEY` declarations**, **213 `CONSTRAINT ... CHECK` lines**, **192 foreign-key constraints** parsed from `ALTER TABLE ... ADD CONSTRAINT ... FOREIGN KEY` statements, **1 `CREATE SEQUENCE` statement**, **0 views/materialized views/domains/explicit schemas**, **0 explicit `GRANT`/`OWNER` statements** in baseline.
- `000003` adds `terms_acceptances` table, PK, unique `(user_id, doc_type, doc_version)`, check constraints, user FK, user_id index, and terms config seed (`000003_terms_acceptance.up.sql:23-45`).
- Baseline header states exclusions/transformations: no `schema_migrations` DDL/rows, no `canonical_geographies` rows, stripped pg_dump comments/session SETs/meta-commands, normalized `promotion_cutover_freeze` seed (`000001:1-18`).

**Table inventory by working domain grouping (118 tables from baseline; all names CONFIRMED in source):**

- **Identity/access/account:** `users`, `user_profiles`, `seller_profiles`, `user_capabilities`, `user_blocks`, `user_follows`, `user_mutes`, `user_presence`, `auth_refresh_sessions`, `fcm_tokens`
- **KYC/verification:** `user_verifications`, `verification_documents`, `verified_nik_bindings`
- **Listings/commerce catalog/analytics:** `products`, `varieties`, `auctions`, `auction_bids`, `for_sales`, `product_shipping_options`, `external_products`, `external_product_media`, `external_product_review_history`, `pricing_tokens`, `product_view_events`
- **Chat/negotiation/saved/search:** `negotiation_sessions`, `negotiation_price_history`, `chat_rooms`, `chat_messages`, `chat_message_media_assets`, `chat_message_resource_occurrences`, `chat_media_assets`, `chat_read_states`, `saved_items`, `search_history`
- **Orders/shipping/address/geography:** `orders`, `order_items`, `order_summaries`, `order_ratings`, `order_overdue_reminders`, `order_shipping_proofs`, `addresses`, `canonical_geographies`, `shipping_options`, `shipping_coverages`, `shipping_city_overrides`, `shipping_quotes`, `escrows`
- **Payments/banking/withdrawals:** `payments`, `payment_attempts`, `payment_methods`, `payment_webhook_events`, `bank_accounts`, `withdrawals`, `billing_transactions`, `payout_whitelist_audit_logs`, `idempotency_records`
- **Finance/accounting/refunds/resolution:** `financial_accounts`, `ledger_entries`, `ledger_transactions`, `reconciliation_results`, `refunds`, `refund_evidence`, `resolution_cases`, `resolution_case_events`
- **Discounts/subscription/promotions/reputation:** `discounts`, `discount_usages`, `seller_subscription_configs`, `seller_subscriptions`, `seller_reputation_state`, `seller_monthly_metrics`, `promotion_contracts`, `promotion_contract_creatives`, `promotion_creative_media_assets`, `promotion_contract_creative_media`, `promotion_contract_targets`, `promotion_contract_geographies`, `promotion_contract_review_history`, `promotion_delivery_tickets`, `promotion_qualified_impressions`, `canonical_promotion_delivery_events`, `promotion_cutover_freeze`
- **Content/social/moderation/governance/support:** `posts`, `post_media`, `post_likes`, `post_hashtags`, `post_tagged_users`, `post_resource_occurrences`, `comments`, `comment_likes`, `comment_media`, `comment_commerce_references`, `mention_occurrences`, `reports`, `cases`, `decisions`, `appeals`, `enforcements`, `commerce_violations`, `commerce_restrictions`, `user_warnings`, `block_episodes`, `block_follow_snapshots`, `support_tickets`, `support_ticket_events`, `support_greeting_templates`, `support_quick_replies`
- **Notifications/outbox/audit/configuration/infrastructure:** `notifications`, `notification_delivery_log`, `outbox`, `outbox_archive`, `push_retry_queue`, `media_staging`, `projection_tracker`, `configs`, `platform_configs`, `admin_audit_logs`, `audit_events`, `system_alerts`
- **Added by `000003`:** `terms_acceptances` (total schema tables across active migration chain = 119 table creations; baseline itself 118).

**Enum inventory (54, baseline):**

`auction_status_enum`, `bank_account_status_enum`, `billing_status_enum`, `billing_type_enum`, `case_status_enum`, `chat_media_asset_status_enum`, `chat_media_asset_type_enum`, `chat_message_type_enum`, `chat_resource_occurrence_operation_enum`, `chat_room_type_enum`, `comment_media_type_enum`, `comment_target_type_enum`, `decision_outcome_enum`, `discount_applies_to_enum`, `discount_type_enum`, `document_type_enum`, `enforcement_status_enum`, `escrow_status_enum`, `for_sale_status_enum`, `ledger_entry_type_enum`, `media_type_enum`, `moderation_target_type_enum`, `negotiation_resource_enum`, `negotiation_status_enum`, `notification_actor_kind_enum`, `notification_audience_enum`, `order_source_enum`, `order_status_enum`, `outbox_status_enum`, `payment_status_enum`, `payment_webhook_status_enum`, `post_resource_occurrence_operation_enum`, `post_status_enum`, `post_visibility_enum`, `preparation_time_enum`, `promotion_contract_kind_enum`, `promotion_contract_status_enum`, `promotion_target_type_enum`, `promotion_ticket_status_enum`, `refund_reason_enum`, `refund_status_enum`, `report_reason_code_enum`, `sale_surface_type_enum`, `seller_tier_enum`, `seller_verification_status_enum`, `shipping_quote_status_enum`, `shipping_transport_type_enum`, `subscription_status_enum`, `ticket_category_enum`, `ticket_escalation_enum`, `ticket_priority_enum`, `ticket_status_enum`, `user_account_status_enum`, `withdrawal_status_enum`.

**Trigger function inventory (17):**

`auctions_bump_search_rev`, `enforce_permanent_selling_surface_exclusivity`, `enforce_selling_surface_immutability`, `enforce_single_for_sale_row_per_product`, `for_sales_bump_search_rev`, `notifications_demote_deleted_actor`, `prevent_audit_events_mutation`, `prevent_commerce_violations_mutation`, `prevent_decisions_update`, `prevent_post_resource_occurrences_update`, `prevent_reports_update`, `products_bump_auctions_search_rev`, `products_bump_for_sales_search_rev`, `sync_auctions_location`, `sync_for_sales_location`, `user_profiles_bump_users_search_rev`, `users_bump_search_rev`.

**Trigger inventory (18):**

`addresses_sync_auctions_location`, `addresses_sync_for_sales_location`, `auctions_search_rev_bump`, `for_sales_search_rev_bump`, `products_auctions_search_rev_bump`, `products_search_rev_bump`, `trg_auctions_permanent_exclusivity`, `trg_audit_events_immutable`, `trg_commerce_violations_immutable`, `trg_decisions_immutable`, `trg_for_sales_permanent_exclusivity`, `trg_for_sales_single_row_per_product`, `trg_notifications_demote_deleted_actor`, `trg_post_resource_occurrences_immutable`, `trg_products_selling_surface_immutability`, `trg_reports_immutable`, `user_profiles_search_rev_bump`, `users_search_rev_bump`.

**Selected schema constraints/relationships confirmed in source (not exhaustive):**
- `bank_accounts`: status enum default `pending_review`, user FK, unique `(user_id,id)`, partial unique default index, index `(user_id, deleted_at) WHERE deleted_at IS NULL`.
- `user_verifications`: one row per user unique constraint, full_name check, NIK cipher pair/last4 checks, user/reviewer FKs, review queue partial index.
- `withdrawals`: amount/fee checks, `seller_id`/`bank_account_id` NOT NULL, composite FK to `bank_accounts(user_id,id) ON DELETE RESTRICT`, index on `bank_account_id`, gateway reference partial index, unique idempotency key partial index.
- `terms_acceptances`: doc_type check `terms`, version check non-empty/length ≤64, unique `(user_id,doc_type,doc_version)`, user FK, user index.
- Extensions: `btree_gist`, `pg_trgm`, `pgcrypto`, `uuid-ossp` (schema `public`); no explicit schema/owner/grant DDL in baseline.

**Database role/privilege references:**
- Backend uses a single configured DB credential for runtime/CLI/migrations; local Compose defines only `POSTGRES_USER: hishumi` (single database role by default); baseline contains no `CREATE ROLE`/`GRANT`/`ALTER ... OWNER`; `pkg/testdb` uses same config with `DB_TEST_*` overrides. **CONFIRMED (source/config)**; actual role attributes/live grants **UNVERIFIED** (no live DB access).

---

## 7. Cross-Application Integration Map

### 7.1 API base URLs and configuration

| App | Base URL/config evidence | Label |
|---|---|---|
| Backend | Server listens on `PORT` default `8080` (`internal/config/config.go:346`); REST prefix `/api/v1`; WebSocket `/api/v1/ws`; webhooks `/webhooks/payment/midtrans`, `/webhooks/payout`; health `/health`, `/health/ready` etc (`cmd/core_server/routes_core.go:34-154`) | CONFIRMED |
| Mobile | Build-time `--dart-define=API_BASE_URL` and `API_WS_URL` read in `lib/core/api/config/api_config.dart:39-93`; debug default `http://localhost:8080/api/v1` and `ws://localhost:8080/api/v1/ws`; staging fallback `https://api-staging.hishumi.com/api/v1` and `wss://api-staging.hishumi.com/api/v1/ws`; README documents explicit staging override (`apps/mobile/README.md:287-307`) | CONFIRMED |
| Admin | `VITE_API_BASE_URL` with default `http://localhost:8080` (`apps/admin/src/lib/api/client.ts:5`); client concatenates `${API_BASE_URL}${endpoint}` (`client.ts:127`); `.env.local.example` template | CONFIRMED |
| Website | Server-only `API_BASE_URL` with default `http://localhost:8080`, trailing slash trimmed (`apps/web/src/lib/api.ts:55-65`); all fetches server-side to `${apiBaseUrl()}${path}` (`api.ts:79-109`); `.env.example` states host root without `/api/v1` suffix | CONFIRMED |

### 7.2 Authentication and session flow

- **Backend auth authority (CONFIRMED source):**
  - Public exchange route `POST /api/v1/auth/firebase/exchange`; refresh `POST /api/v1/auth/refresh`; profile completion `POST /api/v1/auth/complete-profile` (`routes_core.go:124-128`).
  - Access JWT authority `identity/auth/application/token_service.go`; protected routes use `middleware.HiShumiAuthMiddleware` + `UserLookupMiddleware` + actor context (`routes_core.go:138-167,238-...`); `middleware/hishumi_auth.go`, `hishumi_strict_browse.go`, `user_lookup.go`, `capability_middleware.go`, `role_middleware.go`, `active_account_middleware.go` exist under `internal/middleware/`.
  - Firebase Admin client initialized at boot unless `DEV_MOCK_FIREBASE_AUTH` (`cmd/core_server/main.go:468-488`); Auth handler holds `*firebase.Client` (`identity/auth/delivery/http/auth_handler.go:26-46`).
  - Session endpoints: `/auth/logout`, `/auth/logout-all`, `/auth/sessions`, `/auth/sessions/:family_id`; session evictor hooks wired in `auth_handler.go:60-70`; terms acceptance `POST /auth/terms/accept`.
- **Mobile flow (CONFIRMED source):**
  - Firebase SDK initialization in `lib/main.dart` (Firebase options, analytics/crashlytics/performance, FCM).
  - Auth API datasource calls `/auth/firebase/exchange` and `/auth/refresh` (`domains/user/identity/authentication/data/datasources/auth_api_datasource.dart:38,101-113`); tokens stored via `FlutterSecureStorage` (`shared/services/local_storage_service.dart:14`); Dio `AuthInterceptor` attaches `Authorization: Bearer $token` (`core/api/interceptors/auth_interceptor.dart:273`), handles refresh/retry on `/auth/refresh` (`:303-362,510+`); no Firebase fallback after token issuance (`:280`).
- **Admin flow (CONFIRMED source):**
  - Firebase JS SDK (`src/lib/firebase.ts`: `initializeApp`, `getAuth`, `GoogleAuthProvider`); `LoginPage.tsx:50-124` signs in via email/password or Google popup, gets Firebase ID token, calls `POST /api/v1/auth/firebase/exchange`, calls `setAuthToken(exchange.access_token)` (`:50-62,91-95,120-124`); `client.ts` sends `Authorization: Bearer <admin_token>` (`:135-139`); `useAuth.ts:71` validates via `GET /api/v1/admin/me`; `RequireCapability` in `App.tsx` gates routes by capabilities; 401 clears token/store and redirects `/login` (`client.ts:104-111,159-162`). README describes Firebase identity + backend-enforced capabilities.
- **Website flow (CONFIRMED source):**
  - README states public read-only with no login/registration/mutations; `fetchPublic` sends no Authorization header (`src/lib/api.ts:78-87`); no auth/Firebase imports found in website source/package manifest.

### 7.3 Authorization/capability consumption

- Backend capability package `internal/platform/capability/` with entities `actor`, `user_capability`, `application/capability_service.go`, HTTP handler, middleware `capability_middleware.go`/`role_middleware.go`; admin roles/capabilities bootstrapped by `cmd/bootstrap-admin` (`backend/cmd/README.md`).
- Admin frontend `src/lib/permissions.ts` checks `userCapabilities.includes(required)`; `src/App.tsx` wraps routes in `<RequireCapability cap="...">`; capability list comes from `/api/v1/admin/me` (`src/hooks/useAuth.ts:71`, README Capability Model). Domains include `governance.dashboard.view`, `order.read`, `finance.resolution.manage`, `finance.withdraw.read`, `moderation.case.read`, `moderation.appeal.read`, `governance.user.read`, `governance.audit.read`, `support.admin.read`, etc. (`App.tsx:51-...`).
- Mobile `core/src/auth/permission_helper.dart` and `core/src/auth/app_role.dart` exist alongside backend-projected authorization notes in `auth_interceptor.dart`; domain screens comment that backend projects viewer capabilities. No claim of full mobile capability parity made here (PARTIALLY CONFIRMED).
- Website consumes only anonymous public API endpoints; no authorization/capability UI.

### 7.4 Upload / download / media

- Backend general upload presign route `POST /api/v1/media/upload-url` (`routes_core.go:282-285`, handler `internal/platform/mediaupload/handler.go`) returns `storage_key`, presigned PUT `upload_url`, required headers, expiry, canonical `read_url`; TTL 15 min; allowlists content types/folders (`handler.go:30-100`). KYC upload route `POST /api/v1/verification/documents/upload-url` (`routes_core.go:675-681`) uses private KYC bucket; admin presigned GET route documented in routes comment `:874` and handler wiring `dependencies.go:2484-2502`.
- Mobile `S3Service` implements two-step backend presign → direct Dio PUT without AWS credentials (`lib/core/services/s3_service.dart:30-70`); KYC upload separate method no public URL.
- Backend S3 presigner is custom SigV4 implementation unaffected by AWS SDK (`internal/platform/s3presign/presign.go:1-100`); media read resolves CDN URL when `CDN_BASE_URL` configured else presigned GET (`mediaupload/handler.go` response docs; `dependencies.go` comments `:2484-2490,2545-2554`).
- AWS Lambda `aws-lambda/image-processor/index.js` triggered by S3 `ObjectCreated` under `images/` creates thumbnail/medium/large/webp variants; deployment doc says trigger/IAM/bucket setup is owner-side and Linux sharp runtime execution UNVERIFIED (`DEPLOY.md`).
- Website receives media URLs from backend API response fields and renders them; no upload path or direct S3 signing found.
- Admin receives media URLs/presigned GET for KYC documents via backend API handlers; no direct S3 client found in admin package dependencies.

### 7.5 Realtime / WebSocket

- Backend route `/api/v1/ws` and `/api/v1/ws/stats` (`routes_core.go:138-143`) authenticated with HiShumi access JWT (Authorization header) and user lookup; implementation `internal/realtime/` (hub/connection/envelope/dispatcher/room authorizer/event catalog) with Redis PubSub subscriber for presence (`presence_subscriber.go`); presence service uses Redis leases/version/events (`internal/presence/redis_repository.go`, `service.go`), plus HTTP presence endpoint `/api/v1/users/presence`.
- Mobile owns one `WebSocketService` connection (`lib/core/websocket/websocket_service.dart`; reconnect/ping, Authorization header Bearer, never token in URL), coordinated by `lib/core/realtime/realtime_coordinator.dart` per README realtime contract (`apps/mobile/README.md:70-175`); event contract lists notification, chat room, order, post, user graph, auction, presence events.
- Admin: no WebSocket/SSE found; `adminInboxEvents.ts` is local browser `CustomEvent` refresh signal only. Website: no WebSocket/EventSource found.

### 7.6 Push notifications

- Backend FCM via `pkg/firebase/firebase.go`; notification domain entities/service (`internal/interaction/notification`), notification worker family (`internal/worker/notification_worker*.go`), push retry worker, FCM token handler/routes (`/api/v1/notifications`, `/fcm-token` handlers; routes group `/notifications` `routes_core.go:1470`).
- Mobile: `firebase_messaging`, `flutter_local_notifications`, `lib/main.dart` FCM/local notification bootstrap, `domains/system/notification` and `core/messaging/fcm_service_impl.dart`; device token registration via system/notification code.
- Admin/website: no FCM registration or push handling found in source/manifests.

### 7.7 Error handling and API contracts

- Backend response helpers `internal/platform/response/`, middleware `internal/middleware/error_handler.go`, `request_id.go`; admin client comments backend error envelope `{ success: false, error: { code, message } }` (`apps/admin/src/lib/api/client.ts:48-86`); admin maps HTTP 401/403/404/network errors and domain codes (`client.ts:15-185`); mobile has `structured_api_exception.dart`, `api_error_codes.dart`, `api_failure.dart`, error interceptor; website `fetchPublic` validates `{success:true,data}` envelope and throws `ApiError`/`NotFoundError` (`apps/web/src/lib/api.ts:70-110`).
- **Shared types/contracts:** No shared cross-app package found. Mobile has Dart wire models under `lib/domains/**/data/models` and generated localization in `lib/generated`; admin has TypeScript interfaces under `src/types`; website has TypeScript wire types under `src/types` (`auction.ts`, `feed.ts`, `for-sale.ts`, `post.ts`, `public-card.ts`, `rating.ts`, `resource-projection.ts`, `user.ts`); backend has per-domain DTOs/handlers. All are separate implementations; no generated shared API client/types artifact found in repository manifest/source listings. **CONFIRMED (absence of shared package in current manifests/source layout).**

---

## 8. External Dependencies

| Dependency / provider | Purpose observed | Consuming apps | Evidence | Status |
|---|---|---|---|---|
| PostgreSQL 16 | Primary database | Backend (direct); mobile/admin/web indirectly | `docker-compose.yml:9-28`; `guardrail.yml:13-26`; `go.mod` pgx; env/config | CONFIRMED config/source |
| Redis 7 | Presence state/pubsub, readiness/health | Backend | `docker-compose.yml:30-48`; `internal/presence/redis_repository.go`; `go.mod` go-redis | CONFIRMED config/source |
| Elasticsearch 8.15.3 | Search indexes/queries/reconciliation | Backend directly; mobile/web via API | `docker-compose.yml:50-64`; `internal/discovery/search/infrastructure/elasticsearch`; env config | CONFIRMED config/source |
| Firebase (Auth, FCM, Analytics, Crashlytics, Performance) | User authentication exchange, push, mobile analytics/observability, admin login | Backend, mobile, admin; not website | `backend/pkg/firebase`, mobile pubspec/`firebase_options.dart`, admin `firebase.ts`/env names, `go.mod` firebase admin | CONFIRMED source/manifest; credentials/deployment UNVERIFIED |
| Google Sign-In | Mobile/Admin third-party sign-in | Mobile (`google_sign_in` pubspec), Admin (GoogleAuthProvider in `firebase.ts`) | manifests/source | CONFIRMED manifest/source |
| Midtrans Snap + Midtrans Iris payout | Payment initiation, webhook finalization, payout/disbursement | Backend, mobile payment UI, admin finance/withdrawals | `backend/pkg/midtrans/*`; env names; routes webhooks; mobile `webview_flutter`/README payment notes; `infra/README.md` | CONFIRMED source/config; external network/sandbox delivery UNVERIFIED |
| AWS S3 | Media and KYC private buckets | Backend (presign/resolve), mobile (upload), Lambda, admin/website read via resolved URLs | `s3presign/presign.go`; env AWS/S3; `mediaupload/handler.go`; `aws-lambda/image-processor` | CONFIRMED source/config; bucket/IAM state UNVERIFIED |
| AWS CloudFront / CDN | Media read URL resolution when `CDN_BASE_URL` configured | Backend media resolver; clients receive URL | `backend/internal/config/config.go:406`; `mediaupload/handler.go` response docs; `dependencies.go:2545-2554` | PARTIALLY CONFIRMED (code/config); deployed CDN UNVERIFIED |
| AWS Lambda (Node.js/Sharp/image processor) | Generate image variants from S3 events | AWS side; backend media contract expects variant keys | `aws-lambda/image-processor/{index.js,package.json,DEPLOY.md}`; zip in `dist/` | PARTIALLY CONFIRMED (artifact/doc present; deployment/IAM/trigger runtime UNVERIFIED per DEPLOY.md) |
| Google Maps / Places | Mobile map/location/places UI | Mobile | `apps/mobile/pubspec.yaml` (`google_maps_flutter`, `google_places_flutter`, `geolocator`, `geocoding`); README maps key config (`README.md:261-273`); `lib/core/src/config/google_config.dart` | PARTIALLY CONFIRMED (manifest/config references; external key/use not inspected) |
| GitHub Actions | CI guardrail/build/test pipeline | Repository CI | `.github/workflows/guardrail.yml` | CONFIRMED |
| Email provider | None found in repository source/configuration | — | No SMTP/SendGrid/SES/Mailgun deps or env keys; `internal/util/email.go` only normalization | UNVERIFIED / not present |
| Prometheus | Metrics scrape (backend `/metrics`) | Backend/external monitoring | `routes_core.go:62-63`; monitoring files; `ops/prometheus/prometheus.phase-c-search-shadow.yml` | PARTIALLY CONFIRMED |

---

## 9. Unknown / Unverified Items

1. **Live database state and read-only access — UNVERIFIED.** Docker daemon was unavailable (`docker ps` pipe error). It is not confirmed whether local/staging `hishumi` database is reachable, what ledger rows/version exist, or whether live schema matches committed migration source.
2. **Production/staging deployment topology — UNVERIFIED.** No Kubernetes/IaC/release workflow manifests found; only backend `Dockerfile`, local `docker-compose.yml`, Lambda deploy doc, and documentation/config templates. Actual hosting/proxying/DNS/secrets management not observable.
3. **Midtrans callback public ingress — UNVERIFIED / documented gap.** `infra/README.md` states local canonical public ingress for real Midtrans Sandbox delivery is missing/incomplete; runtime callback reachability/readiness not verified.
4. **AWS S3/Lambda/CloudFront actual provisioning — UNVERIFIED.** `aws-lambda/image-processor/DEPLOY.md` explicitly lists IAM/bucket/trigger existence and Linux sharp execution as unverified owner-side/deploy-time checks.
5. **External credentials/configured values — UNVERIFIED by design.** Only variable names recorded; `.env.local`, `.env`, Firebase options values, API keys, passwords, private keys were not reproduced or validated.
6. **Actual Flutter SDK/toolchain version — UNVERIFIED.** `pubspec.yaml` constrains Dart SDK `^3.9.2`; README says Flutter SDK 3.9.2+; CI pins Flutter 3.41.7; local installed version not checked.
7. **Email delivery behavior — UNVERIFIED.** No email provider code/config found in repository; whether external Firebase Auth sends verification emails or whether any out-of-repo service does so is not verifiable here.
8. **Runtime behavior of workers/outbox/seed/scheduler — UNVERIFIED.** Worker wiring exists in source (`internal/worker`, `serverboot`), but execution, scheduling, observability, and production liveness were not run/observed.
9. **Search/Redis runtime availability and index state — UNVERIFIED.** Local Compose definitions and boot wiring exist; actual service health/indices/pubsub connectivity not checked.
10. **Root env templates (`/.env.example`, `/.env.staging.example`) vs backend template purpose — PARTIALLY CONFIRMED.** Their variable sets differ (root includes staging/KYC/ES/Firebase JSON names but not DB_* keys; backend template includes DB_* and worker flags). Which templates are actively consumed by deployment tooling is not evident in repository files.
11. **Documentation mapping freshness — UNVERIFIED.** Mapping/handoff docs under `docs/engineering/mappings/` and `handoffs/` exist with dates; they were not cross-validated line-by-line against all source files.
12. **Default runtime admin/web hosting and build artifacts — UNVERIFIED.** `apps/admin/README.md` suggests static host/Firebase Hosting; no admin/web deployment configuration found. `apps/web` is absent from root `README.md` Active Areas though present at `apps/web/`.
13. **Production data/volume state — UNVERIFIED.** Permission states local/staging may be discarded; no data contents were inspected.
14. **Current pipeline pass/fail status — UNVERIFIED.** No CI run logs were inspected; only workflow definition facts were recorded.

---

## 10. Source References

### Repository / apps / manifests
- Git state: `git status --porcelain=v2 --branch`, `git rev-parse HEAD`, `git log -1`.
- `backend/go.mod`, `backend/Makefile`, `backend/Dockerfile`, `backend/docker-entrypoint.sh`
- `backend/cmd/README.md`, `backend/README.md`, `backend/.env.example`
- `backend/cmd/core_server/main.go`, `backend/cmd/core_server/routes_core.go`
- `backend/internal/config/config.go`
- `backend/cmd/core_server/main.go:450-504` (infrastructure init), `:155-214` (boot sequence)
- `backend/cmd/core_server/payment_catalog_health.go:17-270`
- `backend/internal/serverboot/dependencies.go` (DI/worker wiring; S3/media lines `:2484-2600`, ES `:3097-3122`)
- `apps/mobile/pubspec.yaml`, `apps/mobile/README.md`, `apps/mobile/lib/main.dart`, `apps/mobile/l10n.yaml`, `apps/mobile/.metadata`
- `apps/mobile/lib/core/api/config/api_config.dart:39-93`
- `apps/mobile/lib/core/api/api_client.dart`, `apps/mobile/lib/core/api/interceptors/auth_interceptor.dart`
- `apps/mobile/lib/core/services/s3_service.dart:1-120`
- `apps/mobile/lib/core/websocket/websocket_service.dart`
- `apps/mobile/lib/core/realtime/realtime_coordinator.dart`
- `apps/mobile/lib/core/messaging/fcm_service_impl.dart`
- `apps/mobile/lib/firebase_options.dart`, `apps/mobile/lib/core/src/config/google_config.dart`
- `apps/admin/package.json`, `apps/admin/vite.config.ts`, `apps/admin/README.md`, `apps/admin/src/main.tsx`, `apps/admin/src/App.tsx`
- `apps/admin/src/lib/api.ts`, `apps/admin/src/lib/api/client.ts`
- `apps/admin/src/lib/firebase.ts`, `apps/admin/src/lib/permissions.ts`, `apps/admin/src/store/authStore.ts`, `apps/admin/src/hooks/useAuth.ts`
- `apps/admin/src/lib/adminInboxEvents.ts`
- `apps/admin/.env.local.example`, `apps/admin/.env.local` (names only; values not reproduced)
- `apps/web/package.json`, `apps/web/next.config.mjs`, `apps/web/README.md`, `apps/web/AGENTS.md`
- `apps/web/src/app/layout.tsx`, `apps/web/src/app/page.tsx`, `apps/web/src/app/**/page.tsx`
- `apps/web/src/lib/api.ts`, `apps/web/src/lib/indexing.ts`, `apps/web/src/lib/site-url.ts`
- `apps/web/src/types/*.ts`, `apps/web/test/*.test.mjs`, `apps/web/.env.example`

### Infrastructure / deployment / CI
- `docker-compose.yml:1-80`
- `backend/Dockerfile:1-62`, `backend/docker-entrypoint.sh:1-42`
- `.github/workflows/guardrail.yml:1-445`
- `infra/README.md`
- `ops/prometheus/prometheus.phase-c-search-shadow.yml`, `ops/promotion-cutover/*`
- `aws-lambda/image-processor/{index.js,package.json,DEPLOY.md}` and `dist/hishumi-image-processor.zip`
- `scripts/{db_backup.sh,db_backup.ps1,db_restore.sh,db_restore.ps1}`
- `.env.example`, `.env.staging.example` (variable names only)
- `README.md`

### Backend domain source
- Top-level: `backend/internal/` directories (`audit`, `commerce`, `config`, `core`, `discovery`, `finance`, `governance`, `identity`, `integration`, `interaction`, `middleware`, `monitoring`, `pkg`, `platform`, `presence`, `pricing`, `projection`, `realtime`, `serverboot`, `social`, `util`, `worker`)
- Entities: `backend/internal/**/entity/*.go`, `backend/internal/identity/user/domain/entity/*.go`, `backend/internal/finance/infrastructure/db/models/{financial_account,ledger}.go`, `backend/internal/integration/payment/infrastructure/db/models/payment.go`, `backend/internal/platform/outbox/infrastructure/db/models/outbox_message.go`
- Services: `backend/internal/**/application/*.go`, `backend/internal/interaction/notification/service/push_service.go`, `backend/internal/platform/{capability,rate_limit,versioning}/*service*.go`
- Repositories/persistence: `backend/internal/**/infrastructure`, `backend/internal/**/repository`, `backend/internal/platform/idempotency/repository`, `backend/internal/projection/repository.go`
- HTTP handlers: all non-test `backend/internal/**/delivery/http/*.go`, `backend/internal/platform/mediaupload/handler.go`, `backend/internal/platform/og/delivery/http/handler.go`, `backend/internal/presence/delivery/http/presence_handler.go`
- Routes: `backend/cmd/core_server/routes_core.go`
- Workers: `backend/internal/worker/*.go`, `backend/internal/commerce/negotiation/worker` (directory present), `backend/internal/finance/worker/webhook_handler.go`
- Outbox/events: `backend/internal/platform/outbox/**`, `backend/internal/platform/event/outbox_event.go`, `backend/internal/platform/events/events.go`, `backend/internal/realtime/event_catalog.go`, `backend/internal/worker/outbox_event_registry.go`
- Presence/realtime: `backend/internal/presence/{redis_repository,db_repository,service,sweeper,types}.go`, `backend/internal/realtime/*.go`
- S3 presign/media: `backend/internal/platform/s3presign/presign.go`, `backend/internal/platform/mediaupload/handler.go`, `backend/internal/platform/mediaresolve/`
- Firebase/Midtrans/Redis packages: `backend/pkg/firebase/firebase.go`, `backend/pkg/midtrans/*.go`, `backend/pkg/redis/redis.go`

### Database / migrations / seed
- `backend/migrations/000001_canonical_schema.up.sql` (header `:1-18`; tables/enums/functions/triggers/constraints/indexes/seeds throughout)
- `backend/migrations/000003_terms_acceptance.up.sql:1-45`
- `backend/migrations/README.md:1-55`
- `backend/pkg/migration/executor.go:1-477`
- `backend/cmd/migrate/main.go:1-142`
- `backend/pkg/testdb/testdb.go:70-200, 581-773`
- `backend/internal/platform/geography/seed.go:1-120`
- `backend/internal/commerce/paymentmethod/catalog/catalog.go:1-260`
- `backend/internal/commerce/subscription/bootstrap/config.go:1-114`
- `backend/internal/finance/application/system_account_bootstrap.go:118+`
- `backend/internal/identity/auth/delivery/http/auth_handler.go:73-146` (terms handler/seed references)
- `docs/engineering/mappings/{BACKEND,ADMIN,MOBILE,WEBSITE}_ARCHITECTURE_MAP.md`
- `docs/engineering/handoffs/2026-12-16-{backend,admin,mobile,website}-mapping.md`
- `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`, `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md`

---

**End of Phase 0.1 factual baseline. No architecture decisions or implementation changes were made.**
