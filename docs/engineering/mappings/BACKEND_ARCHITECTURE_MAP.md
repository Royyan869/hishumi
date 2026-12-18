# Backend Architecture Map — Go (`backend/`)

**Status:** MAPPED (Phase 1, Backend). Factual inventory only — no assessment, no severity, no recommendations.
**Date / baseline:** 2026-12-16. Method: read-only inspection (no code, DB, migration, or config changes).
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`; governed by `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`.

---

## 1. Executive overview

- Single Go module `github.com/hishumi/backend` (`backend/go.mod:1`, go 1.25.5). No DI framework (no fx/wire); dependencies are constructed manually in one composition root.
- Production runtime is one binary, `cmd/core_server`: `config.Load()` → fail-fast guards → logger → infra (Postgres, Redis, Firebase, Midtrans) → schema-authority gate → finance bootstrap → `serverboot.InitServices` (builds the full service/handler graph) → `serverboot.StartWorkers` (starts ~40 poll-loop workers) → gin router + `SetupRoutes` → `http.Server` with SIGINT/SIGTERM graceful shutdown.
- HTTP surface is gin-only (`github.com/gin-gonic/gin v1.11.0`), ~366 route registrations in one file (`cmd/core_server/routes_core.go`), grouped under `/api/v1` plus public health/webhook/OG endpoints.
- Layering convention per domain: `entity/` (domain structs) → `application/` (services) → `infrastructure/repository/` (inline pgx SQL) behind `repository/` interfaces → `delivery/http/` (gin handlers). SQL lives inline in repository implementations; the only `.sql` files are the 3 forward-only migrations.
- Persistence is exclusively `pgxpool` (no GORM, no database/sql, no sqlc); Redis is used for presence/leases, rate limiting, and pub/sub — not as a general query cache; object storage is accessed via presigned S3 URLs (no AWS SDK); search reads go through Elasticsearch with PostgreSQL fallback/reconciliation.
- Tests: 1277 `*_test.go` files (901 co-located unit/contract, 301 in-package `integration` build-tagged, ~75 top-level `tests/`); DB-backed tests gate on `REQUIRE_TEST_DB` / test DB config.

---

## 2. Verified repository structure

```text
backend/
  cmd/                  11 binaries (see §3) + README.md
    core_server/        production server (main.go, middleware.go, routes_core.go,
                        webhook_drop_*.go, payment_*_health.go, 21 *_test.go)
    migrate/            schema migration runner
    corpus_driver/      HTTP/corpus scenario driver (NOT started in prod wiring)
    es_reindex/         Elasticsearch rebuild CLI
    recon_audit/        reconciliation audit CLI
    worker_sql_alignment/ worker SQL alignment proof runner
    promotion-legacy-dryrun/ legacy promotion dry-run CLI
    bootstrap-admin/    admin bootstrap CLI
    cleanup-posts/      post cleanup CLI (staging-guarded, --execute)
    dev-firebase-admin/ dev Firebase provisioning CLI
    midtrans_sandbox_validation/ Midtrans sandbox validation CLI
  internal/             22 top-level packages
    audit/              admin audit logging (AdminAuditLogger)
    commerce/           commerce domain root (15 sub-domains, no .go at root)
    config/             env/config structs + Load() + production guards
    core/escrow/        escrow service/entity/repository
    discovery/search/   search (application/entity/repository/infrastructure/delivery)
    finance/            ledger/withdraw/billing/refund/bankaccount + workers/delivery
    governance/         audit, moderation, support, verification, evaluator, viewercontext
    identity/           auth, user, address, username
    integration/payment/ Midtrans webhook/snap/finalization/recon
    interaction/        bidding, chat, notification, saved_item
    middleware/         24 gin middleware files
    monitoring/         read-only prod checks, prometheus, worker liveness
    pkg/                shared internal helpers (blockcheck, mediaref, publiccard, ...)
    platform/           22 cross-cutting subpackages (see §4)
    presence/           online-presence service (Redis + DB repositories)
    pricing/            discount, promotion, token
    projection/         CQRS read-model projection (outbox consumer)
    realtime/           websocket hub/dispatcher/rooms/subscribe gates (24 files)
    serverboot/         composition root: dependencies.go (~5700 lines) + payment
                        intent lifecycle + chat projection adapter (54 files)
    social/             feed, graph, like, post
    util/               email normalization
    worker/             181 files: ~40 poll workers + projection/outbox/recon
  pkg/                  10 shared packages
    database/           high-level DB facade (NewPostgresDB, BeginTx/WithTx, CloseDB)
    db/                 low-level pgx pool+Tx (BeginTx/WithTx, retry, error mapping)
    decimal/            Decimal type + rounding
    firebase/           FCM/Auth client + mock client
    midtrans/           Snap + Iris payout clients, signatures, webhooks, refunds
    migration/          sole migration executor (ResolveDir/Split/Load/Run)
    money/              Money type
    rate/               token-bucket/rate helpers
    redis/              Redis client wrapper (JSON helpers, retry, health)
    testdb/             test DB harness (migrate-once, truncate, WithTx)
  migrations/           000001_canonical_schema.up.sql (245422 B, baseline+seeds)
                        000003_terms_acceptance.up.sql (2468 B, current head)
                        + README.md. Forward-only, no down migrations by design.
                        Version 000002 retired (legacy columns absent from baseline).
  tests/                ~60 top-level integration/e2e/proof tests + load/ + idempotency/
  configs/              checked-in config samples (non-secret)
  Dockerfile, docker-entrypoint.sh, Makefile, README.md, .env.example
```

Module: `backend/go.mod:1-21`. Direct deps: firebase v4.18.0, gin v1.11.0, jwt/v4 v4.5.2, uuid v1.6.0, pgx/v5 v5.9.2, godotenv v1.5.1, prometheus client v1.19.1, go-redis/v9 v9.17.2, shopspring/decimal v1.4.0, testify v1.11.1, zap v1.27.1, x/image, x/net, x/time, google.golang.org/api. Notable indirect: validator/v10 (gin-driven), go-elasticsearch/v8, keyfunc, x/crypto, grpc/otel. Absent: gorm, sqlc, chi/echo/fiber/mux, fx/wire, robfig/cron, asynq, temporal, aws-sdk, minio.

---

## 3. Entry points and runtime lifecycle

### 3.1 Binaries (`package main` / `func main`)

| Binary | `func main` | Notes |
|---|---|---|
| `cmd/core_server` | `cmd/core_server/main.go:59` | Production server (only binary in Dockerfile runtime) |
| `cmd/migrate` | `cmd/migrate/main.go:30` | Flag-parsed migration + seed runner |
| `cmd/corpus_driver` | `cmd/corpus_driver/main.go:46` | Scenario driver; HTTP-only modes return early (`main.go:91-117`); explicitly does NOT start workers (`main.go:142-146`) |
| `cmd/es_reindex` | `cmd/es_reindex/main.go:34` | `-domain` ES rebuild |
| `cmd/recon_audit` | `cmd/recon_audit/main.go:60` | Reconciliation audit |
| `cmd/worker_sql_alignment` | `cmd/worker_sql_alignment/main.go:24` | Delegates to `run()` at `:31` |
| `cmd/promotion-legacy-dryrun` | `cmd/promotion-legacy-dryrun/main.go:34` | Legacy promotion dry-run |
| `cmd/bootstrap-admin` | `cmd/bootstrap-admin/main.go:21` | `--user-id/--email/--dry-run` admin bootstrap |
| `cmd/cleanup-posts` | `cmd/cleanup-posts/main.go:29` | `--execute` flag; staging guard at `:38` |
| `cmd/dev-firebase-admin` | `cmd/dev-firebase-admin/main.go:51` | Dev Firebase provisioning |
| `cmd/midtrans_sandbox_validation` | `cmd/midtrans_sandbox_validation/main.go:164` | Uses `godotenv.Load()` directly (`:167`) |

`cmd/README.md` documents the binaries. Docker builds only `core_server`, `migrate`, `cleanup-posts` (`Dockerfile:13-33`).

### 3.2 Production startup sequence (`cmd/core_server/main.go:59-214`)

1. `config.Load()` (`:61`; def `internal/config/config.go:340`).
2. Fail-fast guards, all fatal before infra is touched: `cfg.KYC.Validate()` (`:69`), `ValidatePayoutGatewayProvider()` (`:76`), `ValidateProductionSafety()` (`:80`), `ValidateIrisConfiguration()` (`:84`, warning-only in development), `IrisPayoutConfigWarning()` (`:97`), `ValidatePayoutCompletionPath()` (`:104`), `ValidateStagingActivation()` (`:111`), `validateMidtransConfig()` (`:119`, def `:592`), `validateProductionConfig()` (`:125`, def `:223`), `validateServerPort()` (`:136`, def `:629`).
3. Logger `logger.New(...)` (`:142`), infra `initInfrastructure(...)` (`:156`, def `:450`): `database.NewPostgresDB` (`:457`), `pkgRedis.NewRedisClient` (`:465`), `firebase.NewMockClient` (`:474`) or `NewFirebaseClient` (`:483`), `midtrans.NewClient` (`:491`). Defers: `database.CloseDB`, `redisClient.Close()` (`:157-158`).
4. `signal.NotifyContext(SIGINT, SIGTERM)` (`:160`).
5. Schema gate `assertSchemaCurrentOrFatal(db, log)` (`:171`, def `:421`; source loader `:369`, evaluator `:387`, probe `:408`) — boot refuses to serve when the DB is behind the migration chain head.
6. `bootstrapFinanceOrFatal(db, log)` (`:178`, def `:274`) — fatal on failure.
7. `ensurePaymentMethodCatalog(db, log)` (`:190`, def `cmd/core_server/payment_catalog_health.go:188`) — non-fatal; surfaced via `/health/ready`.
8. `serverboot.InitServices(...)` (`:203`) + `serverboot.StartWorkers(deps)` (`:204`).
9. `setupRouter(cfg, log)` (`:207`, def `:644`) + `SetupRoutes(...)` (`:210`, def `cmd/core_server/routes_core.go:43`).
10. `startServer(...)` (`:213`, def `:684`): `net.Listen` (`:694`), `http.Server` with `cfg.Server` read/write timeouts (`:700-705`), serve goroutine (`:708-712`), blocks on `<-appCtx.Done()` (`:715`).

### 3.3 Dependency construction — manual, no DI framework

- `internal/serverboot/dependencies.go:595` `func InitServices(appCtx, db, firebaseClient, midtransClient, redisClient, log, cfg, schemaReady) *Dependencies`. No fx/wire packages in `go.mod`.
- `type Dependencies` (`:220-383`): ~60 handler fields (`:222-296`), services `RoleChecker`, `CapabilityChecker`, `ActorResolver`, `OrderService` (`:299-311`; `OrderService` is exposed for sibling binaries such as `corpus_driver`, production handlers hold their own references), ~40 worker fields (`:323-374`), `workerStartups []func()` (`:382`).
- `Worker` interface (`:386-390`): `Start/Stop/IsRunning`. `StartWorkers` (`:3864`) invokes deferred closures in append order. Assembly return `:3680-3850`.
- Handler/service construction examples: auth `:630`, shipping `:668-713`, chat/realtime/OG/discount `:1022-1086`, seller/subscription/snap `:1203-1214` contiguous.
- Enable gating: `workerEnabled(name, defaultOn, log)` (`:429`, env `DISABLE_<name>`), dangerous-worker guard (`:474-488`), S3 reconciliation gate (`:464`).

### 3.4 HTTP server and middleware

- Router: `setupRouter` (`main.go:644`): `gin.SetMode(cfg.Server.GinMode)` (`:645`), `gin.New()` (`:647`). gin is the only router (no chi/echo/mux/fiber outside tests).
- Global chain (`main.go:655-678`): `gin.Recovery()` (`:655`), `middleware.RequestIDMiddleware` (`:656`; def `internal/middleware/request_id.go:32`), `LoggerMiddleware` (`:657`; def `cmd/core_server/middleware.go:16`), `CORSMiddleware` (`:658`; def `middleware.go:75`), conditional `RateLimitMiddlewareWithConfig` (`:667-672`; def `internal/middleware/rate_limiter.go:112`, `Middleware()` `:152`, `Stop()` `:101`, cleanup ticker `:132-146`).
- Per-group middleware (`routes_core.go`): `wsGroup` (`:138-143`) auth+lookup; `v1Browse` (`:167-223`) `ErrorHandler` + `StrictBrowseHiShumiAuthMiddleware` (`internal/middleware/hishumi_strict_browse.go:22`) + `UserLookupMiddleware` + `ActorContextInject` (`internal/middleware/actor_context.go:60`); canonical `v1` (`:238-243`) `ErrorHandler` (`internal/middleware/error_handler.go:19`) + `HiShumiAuthMiddleware` (`internal/middleware/hishumi_auth.go:13`) + `UserLookupMiddleware` (`internal/middleware/user_lookup.go:25`) + `ActorContextInject`.
- Route-level gates: `RequireActiveAccount` (`internal/middleware/active_account_middleware.go:23`), `RequireAdminMiddleware` (`role_middleware.go:52`), `RequireSellerMiddleware` (`:82`), `RequireSellerIdentityMiddleware` (`:122`), `RequireCapability` (`capability_middleware.go:62`) / `RequireAnyCapability` (`:116`), webhook drop filter (`cmd/core_server/webhook_drop_middleware.go:137`).

### 3.5 Background workers and shutdown

- No cron library. Every worker is a `time.Ticker` + `go func()` poll loop (e.g. `internal/worker/payment_expiry_worker.go:101,138`, `order_payment_timeout_worker.go:141`, `auction_start_worker.go:122`, `auction_end_worker.go:134`, `auction_settlement_worker.go:162`, `payment_discovery_worker.go:228`, `outbox_archival_worker.go:203`, `push_retry_worker.go:293,706`, `post_trash_purge_worker.go:144`, `media_orphan_reconciliation_worker.go:158`, `promotion_planned_finish_worker.go:124`, `idempotency_cleanup_worker.go:163`, `order_overdue_reminder_worker.go:192`).
- ~40 `workerStartups = append(...)` registrations in `dependencies.go` (`:1032`–`:3639`), each gated by `DISABLE_<NAME>` env. Worker fields wired `:3746-3789`; 3 search-reconcile workers are nil-able when Elasticsearch is disabled (`:396-415`).
- Realtime `Hub` (`internal/realtime/hub.go:72-435`) is synchronous broadcast with no `Run()` loop; per-connection `conn.WritePump` (`internal/realtime/websocket_handler.go:178`); presence sweeper uses the same ticker pattern.
- Graceful shutdown (`main.go:715-984`): sequential `IsRunning → Stop` per worker (`:719-968`), `rateLimiter.Stop()` (`:971-974`), `srv.Shutdown(30s ctx)` (`:977-980`).

---

## 4. Domain inventory

Conventions observed (factual): per domain, `entity/` (domain structs + invariants), `application/` (services), `repository/` (interfaces), `infrastructure/repository/` (pgx implementations with inline SQL), `delivery/http/` (gin handlers). ~212 entity files across 42 `entity/` dirs; ~164 `*service*.go` files; ~172 `*repository*.go` files; 41 `delivery/http/` dirs.

| Domain | Packages | Entities (examples) | Services (examples) |
|---|---|---|---|
| Identity — auth/session | `identity/auth/{application,entity,repository,infrastructure,delivery}` | session/token claims | `token_service.go: TokenService` (`ValidateToken:228`, `ValidateAccessToken:249`, `ValidateRefreshToken:267`); `AuthHandler` (`FirebaseExchange:150`, `RefreshToken:840`, `CompleteProfile:1004`, `AcceptTerms:1170`, `Logout:1237`, `LogoutAll:1282`) |
| Identity — user/address/username | `identity/user/domain`, `identity/address`, `identity/username` | user, address, username history | `UserHandler` (profile), `AddressHandler` (CRUD), geography read API |
| Commerce — for-sale | `commerce/forsale/...` | `for_sale.go`, `for_sale_status.go`, `for_sale_visibility.go` | `ForSaleService`; `ForSaleHandler` (`Create:276`, `Update:508`, `Publish:864`, `Relist:932`, `Delete:800`) |
| Commerce — auction | `commerce/auction/...` | `auction.go`, `auction_bid.go`, `auction_timing_policy.go` | `AuctionService`; `AuctionHandler` (`Create:217`, `Bid:1034`, `BidPreflight:975`, `Cancel:709`) |
| Commerce — order | `commerce/order/...` (+ `rating`, `resolution`) | `order.go`, `order_item.go`, `order_status.go`, `recipient_contact.go`, `shipping_proof.go` | `OrderCreationService`, `OrderCompletionService`, `OrderService`, `OrderQueryService`, `OrderPaymentService`, `OrderPreflightService`; `OrderHandler` (`PurchasePreflight:135`, `CreateOrder:1050`, `MarkShipped:649`, `CompleteOrder:1738`, `CancelOrder:1994`) |
| Commerce — negotiation | `commerce/negotiation/...` | `negotiation_session.go`, `negotiation_status.go` | `NegotiationService` (chat-mounted quote/negotiate routes) |
| Commerce — shipping/product/subscription/seller | `commerce/shipping(+quote)`, `product(+view)`, `subscription`, `seller`, `shared`, `paymentmethod`, `governance/commercegov`, `media` | shipping options, product, subscription config | `ShippingService`, `ShippingQuoteService`, `SubscriptionService`, `SellerService`; seller market + workspace route groups |
| Finance — ledger/withdraw/billing/refund | `finance/{application,entity,repository,infrastructure,bankaccount,billing,refund,verifier,worker,delivery}` | ledger entries, withdrawals, billing intents, refunds | `FinanceService`, `WithdrawService`, `BankAccountService`, `BillingService`, `RefundService`; admin payout/finance handlers |
| Escrow | `core/escrow/{application,entity,repository,infrastructure}` | `escrow.go` | `EscrowService`, `EscrowIntegrityChecker` |
| Payments integration | `integration/payment/{application,delivery,infrastructure}` | `infrastructure/db/models/payment.go` | `PaymentWebhookService` (`HandleWebhook`), `SnapService`, `CanonicalFinalizationService`; `PaymentWebhookHandler.HandleMidtransWebhook` |
| Discovery/search | `discovery/search/{application,entity,repository,infrastructure/delivery}` | `search_result.go`, `search_history.go` | `SearchService`; ES doc sources `auction_doc_source.go`, `user_doc_source.go`, `reconcile.go` |
| Social | `social/{feed,graph,like,post}` | feed/post/like/graph | `FeedService`; `PostHandler` (`CreatePost:603`, `Update:918`, `ShareToFeed:1668`), `LikeHandler.ToggleLike`, comment handlers |
| Interaction | `interaction/{bidding,chat,notification,saved_item}` | chat rooms/messages, notifications, saved items | `ChatHandler` (rooms/messages/negotiation/shipping-quote), `BiddingHandler`, `NotificationHandler`, `FCMTokenHandler` |
| Governance | `governance/{audit,moderation,support,verification,evaluator,viewercontext}` | cases, reports, appeals, KYC submissions | `CaseService`, `ReportService`, `AppealService`, `WarningService`, `DecisionService`, `SupportService`, `VerificationService`, `AuditService` |
| Pricing/promo | `pricing/{discount,promotion(+contract,+monitoring),token}` | discount, promotion contract, pricing token | `DiscountService`, `PromotionContractService`, measurement/qualification handlers |
| Platform (cross-cutting, 22 subpkgs) | `platform/{admin,alert,async,bootstrap,capability,config,event(s),geography,idempotency,logger,mediaresolve,mediastaging,mediaupload,og,outbox,rate_limit,response,s3presign,schemaguard,versioning}` | outbox events, idempotency keys, media staging, OG cards | `AdminHandler`, `CapabilityHandler`, `OutboxWorker`, `ProjectionWorker`, `MediaUploadHandler`, `OGHandler` |
| Presence / realtime / projection | `presence/`, `realtime/`, `projection/` | presence state, WS envelope, read models | `presence.Service` (`PersistLastSeen:82`, `EnqueueLastSeen:101`), realtime `Hub/Dispatcher/Handler`, `ProjectionWorker` (outbox → denormalized tables via `projection_tracker`) |
| Monitoring | `monitoring/` | health/liveness | `MonitoringService`, `SystemHealthHandler`, `WorkerLivenessProvider` (`dependencies.go:3802-3848`) |

Producers / consumers / decision and persistence locations per domain are recorded in §§6–8 (routes → handlers → services → repositories → tables). No authority is declared canonical here (see §5).

---

## 5. Business authority candidates and their evidence

Candidates are factual observations of "what claims ownership", NOT confirmed canonical authority. Confirmation belongs to Phase 2 assessment.

| Candidate | Evidence (existence only) | Status in this map |
|---|---|---|
| Migration chain as schema authority | `main.go:163-171` comments + `assertSchemaCurrentOrFatal` refusing boot behind chain head; `pkg/migration` is the sole executor; `migrations/README.md` | Candidate; factual |
| Finance ledger as accounting authority | `main.go:173-178` comments ("canonical accounting authority") + `bootstrapFinanceOrFatal` halting boot; `finance/…/ledger_repository` read/write paths | Candidate; quoted from code, not endorsed |
| Escrow service as escrow-state owner | `core/escrow/application/escrow_service.go` + `EscrowIntegrityChecker`; order service imports escrow application package | Candidate; factual import edge |
| Order services as order-lifecycle owners | 6 order services (`order_creation/completion/query/payment/preflight` + `OrderService`); handlers delegate to them | Candidate; factual |
| Capability checker + ActorResolver as authZ decision point | `RequireCapability/RequireAnyCapability` gates on admin routes; `ActorContextInject` on `v1`/`v1Browse`; `CapabilityChecker`/`ActorResolver` wired in `Dependencies` | Candidate; factual wiring |
| Outbox + projection as read-model authority | `platform/outbox` infra + `ProjectionWorker` consuming outbox into denormalized tables via `projection_tracker` (`projection/repository.go`) | Candidate; factual |
| Elasticsearch as search-read authority (auctions) | `dependencies.go:3161-3166` client/index construction; `search*reconcile_worker` sweeps; 503 `SEARCH_UNAVAILABLE` fallback path | Candidate; factual, slice-gated |
| Firebase as identity-proof authority (login exchange only) | `FirebaseExchange` (`auth_handler.go:150`) verifies Firebase ID token, then HiShumi issues its own JWT session | Candidate; bounded to exchange step |
| Midtrans as money-movement authority (gateway) | `pkg/midtrans` Snap + Iris payout clients; `CanonicalFinalizationService`; webhook handlers | Candidate; external authority |

---

## 6. API architecture

- Single registration authority: `SetupRoutes` (`routes_core.go:43-52`). 366 `.(GET|POST|PUT|PATCH|DELETE)(` registrations; 35 route groups (see group list below).
- Public (no auth): `GET /health`, `/health/live`, `/health/system`, `GET /metrics` (promhttp) (`:57-62`); OG/share `GET /og/:…` + `GET /for-sale/:id`, `/auction/:id`, `/profile/:id`, `/content/:id` (`:65-74`); webhooks `POST /webhooks/payment/midtrans`, `POST /webhooks/payout`, `GET /webhooks/payout/health` (`:84-93`, path consts `:35-39`); `GET /health/ready` (`:103-109`, probes `schemaProbeFor` `main.go:407`, callback health `payment_callback_health.go:266`, catalog health `payment_catalog_health.go:229`); dev-only `POST /dev/webhook-drop/arm` (`:118-121`).
- Auth entry: `POST /api/v1/auth/firebase/exchange`, `/auth/refresh`, `/auth/complete-profile` (`:127-129`, Firebase token verified inside handler); session routes `/api/v1/auth/*` (`:145-154`).
- Browse group `v1Browse` (`:167-223`, anonymous allowed, malformed token → 401): for-sale search/detail, auctions + bids, post/user search, users, posts, likes stats, feed.
- Canonical group `v1` (`:238-243` + subgroups to `:1690`): payments, users/me, pricing preview/validate, orders (+resolution-cases), auctions (+seller subgroup, bid + preflight), saved-items, bidding, seller for-sale CRUD, product shipping, shipping options/check, search history, chat (rooms/messages/media/read/negotiation/shipping-quote), seller onboarding/profile/subscription/market/workspace, verification, bank-accounts, addresses, geographies, withdraw, discounts, admin `/*` (dashboard/users/capabilities/SLA/alerts/outbox/appeals/warnings/support/blocks/payouts/finance/config/subscription/payment-methods/recovery/governance/promotion/reconciliation), feature-flag, likes, posts/trash/shares, comments, notifications, reports, appeals/warnings/support (user side), social follow/block/mute, ratings, promotions contracts/measurement/qualification.
- Group inventory (35): `/webhooks`, `/api/v1` (ws), `/api/v1/auth`, `/api/v1` (browse), `/api/v1` (canonical), `/payments`, `/users`, `/pricing`, `/orders`, `/resolution-cases`, `/auctions`, `/saved-items`, `/for-sale`, `/products`, `/shipping`, `/search`, `/chat`, `/seller` (market), `/seller` (workspace), `/verification`, `/bank-accounts`, `/addresses`, `/geographies`, `/withdraw`, `/discounts`, `/admin`, `/admin/governance`, `/likes`, `/posts`, `/shares`, `/notifications`, `/reports`, `/users/:id`, `/promotions`, `/promotions/contracts`.
- Handlers: 41 `delivery/http/` dirs, 55+ `*_handler.go` files. Request DTOs co-located (`dto/` subpackages or handler-local, e.g. `auth/delivery/http/dto/auth_dto.go:16,62`, `verification_dtos.go:21-133`, `post_handler.go:216 CreatePostRequest`, `CreateOrderRequest` at `order_handler.go:966`). Responses use envelope `platform/response/response.go:13` (`success/data/error/meta/timestamp`).
- Validation: gin tag-driven via `go-playground/validator/v10` (indirect dep); `c.ShouldBindJSON/Query/Uri` call sites (e.g. `middleware/error_handler.go:71,83,95`, `pricing_token_handler.go:108,343`).
- AuthN: `identity/auth/application/token_service.go:49 TokenService` (`NewTokenService:56`, claims `user_id/token_use/family_id/jti` at `:75`); `ValidateToken:228` / access / refresh / restricted-completion variants. AuthZ: DB-backed via `ActorResolver` + capability/role gates (see §3.4).
- Errors: central `platform/response/error_mapper.go:200 MapErrorToResponse` (checkers `:32-194`, DB mapping `:520-544` unique→409, check→400, serialization/deadlock→503 retryable, default 500); senders `RespondWithError:560`, `RespondWithErrorAndDetails:595`; global catcher `middleware/error_handler.go:19`.

---

## 7. Persistence architecture

- Access: exclusively `pgxpool`. Low-level `pkg/db` (`db.go:25 New`, `:74 BeginTx`, `:99 WithTx` with retry on 40001/40P01; `config.go`, `errors.go` violation mapping, `nulls.go`, `tx.go`); facade `pkg/database` (`postgres.go:21 NewPostgresDB` with 30s timeout + `max_connections` guard, `:104 BeginTx`, `:109 WithTx`, `HealthCheck`, `CloseDB`, `metrics.go`). No `database/sql`, no GORM, no sqlc.
- Initialization: `database.NewPostgresDB(*config.DatabaseConfig)` from `GetDSN()`; wired in `initInfrastructure` (`main.go:450-465`) and every CLI (`migrate:35`, `corpus_driver:135`, `cleanup-posts:46`, `bootstrap-admin:55`, `es_reindex` via `pgxpool.New` directly).
- Repositories: `.../repository/` interfaces vs `.../infrastructure/repository/` pgx implementations (example pair: `commerce/order/repository/order_repository.go` vs `commerce/order/infrastructure/repository/order_repository.go` + `order_repository_extensions.go`; same split for auction, forsale, escrow, finance ledger/withdraw/billing/refund, payment, search). ~172 `*repository*.go` files.
- SQL organization: inline `Exec/Query/QueryRow` strings inside `infrastructure/repository/*_impl.go` using `pkg/db.Tx` (`pgx.Rows`); zero `.sql` outside `migrations/`; `infrastructure/db/models/` exists in only 3 places (`finance/`, `integration/payment/`, `platform/outbox/`).
- Transactions: primitive `pkg/db.WithTx`; ~119 non-test `WithTx` call sites. Representative: `presence/service.go:82,101`, `realtime/room_authorizer_db.go:97,127`, `integration/payment/application/payment_webhook.go:269,337`, `serverboot/payment_billing_intent.go:97,116,213,275`, `serverboot/payment_intent_lifecycle.go:105`, `dependencies.go` handler-level wrappers (`:4078`–`:5672` range), `worker/auction_{start,end,settlement}_worker.go`, `alert_detection_worker.go:402`, `idempotency_cleanup_worker.go:215,258`, `search/.../elasticsearch/reconcile.go:59,120,193,231`.
- Migrations: `pkg/migration/executor.go` (`ResolveDir/Split/LoadMigrations/Run/CurrentVersion`); runner `cmd/migrate/main.go:30-142` (flag parse → `config.Load()` → `pgxpool.New` → `EnsureSchemaMigrationsTable` → `LoadMigrations` → `Run` → `geography.Seed`, `paymentmethodcatalog.Ensure`, `subscriptionbootstrap.EnsureActiveConfig`); boot guard `main.go:172`; test harness `pkg/testdb/testdb.go:692 runMigrationsRaw`.
- Workers on SQL: all workers poll PostgreSQL (outbox, projection, expiry, settlement, reconciliation, cleanup sweeps); three search-reconcile workers (`internal/worker/search_*_reconcile_worker.go`) sweep Postgres → Elasticsearch.
- Cache/Redis: `pkg/redis/redis.go:23 NewRedisClient`; used for presence leases/state (`presence/redis_repository.go:17`, Lua scripts, ZADD/ZREM/ZREVRANGE, pub/sub), gin rate limiting (`middleware/rate_limiter.go`), token-bucket helpers (`pkg/rate`, `platform/rate_limit`); realtime fan-out via `realtime/Hub/Dispatcher`. No general query-result cache observed.
- External storage: S3-compatible via `platform/s3presign` (`presign.go`: `PresignPUT/PUTIfNoneMatch/GET/DELETE/HEAD/LIST`, SigV4, no AWS SDK); consumers `platform/mediaupload` (`POST /media/upload-url`), `platform/mediaresolve`, `platform/mediastaging`, verification upload-URL flow; S3-gated test `s3_conditional_integration_test.go:39` (`HISHUMI_S3_INTEGRATION=1`).
- Search: Elasticsearch client built only in `dependencies.go:3161-3166`; infra `discovery/search/infrastructure/elasticsearch/`; 503 `SEARCH_UNAVAILABLE` fallback when disabled/unusable.

---

## 8. Worker/background architecture

See §3.5 for mechanics. Full worker field list (`dependencies.go:323-374`): PaymentExpiry, Reconciliation, OrderAutoComplete, Outbox, Projection, AuctionStart, 3× SearchReconcile (nil-able), AuctionEnd, SystemMonitoring, Payout, PayoutReconciliation, NegotiationExpire, OrderOverdueReminder, ResolutionTimeout, AlertDetection, SellerSubscriptionExpiry, OutboxArchival, OrderOverdueCancel, SubscriptionReconciliation, WithdrawalMonitoring, PushRetry, NotificationCleanup, ChatMediaCleanup, PostTrashPurge, MediaReadiness, EscrowIntegrity, TotalMoneyInvariant, SellerReputationRecompute, PresenceSweeper, PresenceSubscriber, PaymentDiscovery, SellerStoreImageReconciliation, Rec6RefundDispatch, AuctionSettlement, OrderPaymentTimeout, SLAEscalation, IdempotencyCleanup, MediaOrphanReconciliation, RatingInvalidation, PromotionFinalization.

- Liveness: `requiredWorkerSpecs` + `WorkerLivenessProvider` (`dependencies.go:3802-3848`); alert worker rule registration.
- Scheduled jobs: none via a scheduler library — cadence is per-worker ticker intervals in code.
- `corpus_driver` is the only binary that builds the service graph without starting workers.

---

## 9. Dependency map

- External (direct, `go.mod:5-21`): firebase, gin, jwt, uuid, pgx/v5, godotenv, prometheus, go-redis/v9, shopspring/decimal, testify, zap, x/image, x/net, x/time, google api. Indirect runtime-relevant: validator/v10, go-elasticsearch/v8, keyfunc, x/crypto, oauth2, grpc/otel.
- Internal direction (observed): `delivery/http` → `application` → `repository` (+ `entity`); `infrastructure/repository` implements `repository` interfaces; `serverboot` imports nearly all domains to wire them; application services import sibling domains directly where flows cross boundaries. Example — `commerce/order/application/order_service.go:15-28` imports: `commerce/governance/commercegov`, own entity/repo/impl, `commerce/shared`, `commerce/shipping` (app + repo impl), `core/escrow/application`, `governance/audit/application`, `identity/auth`, `identity/address/repository`, `platform/capability/entity`, `platform/config/application`, `platform/outbox/.../repository`.
- `go list ./...` (go1.25.5) resolves the full package graph; Go forbids package import cycles at compile time, and no tooling-reported cycle was found during mapping. No circular dependency is recorded (a cycle would fail the build/list; none observed).
- Initialization order: config → logger → DB/Redis/Firebase/Midtrans → schema gate → finance bootstrap → catalog ensure → `InitServices` → `StartWorkers` → router → routes → serve.

---

## 10. Test architecture

- Scale: 1277 `*_test.go` files = 901 co-located unit/contract/proof + 301 in-package `//go:build integration` + ~75 top-level `tests/`.
- Unit/contract: co-located `*_test.go` (e.g. `cmd/core_server/*_route_contract_test.go` — 21 files, `serverboot/payment_*_test.go`, `platform/response/error_mapper_*_test.go`, `post_media_resolver_test_helper_test.go`).
- Integration: `//go:build integration` in-package files + `tests/` (62+ `*_integration_test.go`: order/shipping/governance/auction-settlement/checkout/auth/social; `tests/load/`, `tests/idempotency/`).
- Worker/API: `internal/worker/*_integration_test.go`, `internal/identity/auth/delivery/http/*` (auth integration target), `internal/serverboot/*_http_integration_test.go`.
- Fixtures/helpers: `pkg/testdb/testdb.go:87 Setup`, `:210 SetupDB` (loads `.env` upward, advisory-locked migrate-once, `TruncateAll:322`), `WithTx:276`; `tests/*_fixture_test.go` (for-sale search, order recipient contact); `cmd/corpus_driver` scenario fixtures; in-package `test_helpers_test.go` / `test_mocks.go`.
- Commands (`Makefile`): `test` (`go test -v ./...`), `test-integration-auth` (`go test -tags integration -v -timeout 120s ./internal/identity/auth/delivery/http/...`), `test-worker-sql-alignment` (`go run ./cmd/worker_sql_alignment`), `coverage`, `lint` (`golangci-lint run`), `fmt`, `docker-up/down/logs/ps`, `dev` (air). `README.md:178-196` adds scoped runs (`./internal/finance/...`, `./internal/commerce/order/...` with `-count=1`).
- Gating: DB tests skip unless the test database is configured (`testdb.go:109,136`, `REQUIRE_TEST_DB`).
- Coverage observation (factual, not a defect): `tests/` concentrates on order/shipping/governance/auction/checkout; monitoring/realtime/presence/admin surface tests were not inventoried in depth (see §13).

---

## 11. Configuration and infrastructure

- Structs: `internal/config/config.go:18-38` `Config{Server, Database, Redis, Firebase, JWT, AWS, KYC, Logging, CORS, RateLimit, App, Midtrans, Dev, Pricing, Outbox, Payout, FeatureFlags, Elasticsearch}`, sub-structs `:52-337`. `Load():340` via `godotenv.Load` + typed getters (`:1153-1237`). Guards: `ValidateProductionSafety:789`, `ValidatePayoutGatewayProvider:908`, `ValidateIrisConfiguration:1054`, `ValidatePayoutCompletionPath:1132`, `ValidateStagingActivation:661`, KYC `Validate:146`.
- Env var names (from `.env.example` + `config.go:344-481`; values never printed): `ENV PORT GIN_MODE SERVER_READ_TIMEOUT SERVER_WRITE_TIMEOUT DB_HOST DB_PORT DB_USER DB_PASSWORD DB_NAME DB_SSLMODE DB_MAX_CONNECTIONS DB_MIN_CONNECTIONS DB_CONN_MAX_LIFETIME DB_CONN_MAX_IDLE_TIME DB_TEST_* DATABASE_URL REDIS_HOST PORT PASSWORD DB MAX_RETRIES POOL_SIZE TLS REDIS_URL ELASTICSEARCH_URL/USERNAME/PASSWORD FIREBASE_PROJECT_ID FIREBASE_SERVICE_ACCOUNT_JSON FIREBASE_SERVICE_ACCOUNT_KEY_PATH JWT_SECRET JWT_EXPIRATION DEV_SKIP_PAYMENT_GATEWAY DEV_MOCK_FIREBASE_AUTH MIDTRANS_* (SERVER_KEY/CLIENT_KEY/ENVIRONMENT/NOTIFICATION_URL/IRIS_*) PAYOUT_* (WEBHOOK_URL/ENABLE_WORKER/SECRET_KEY/GATEWAY_PROVIDER/ENVIRONMENT/ENABLE_PRODUCTION/RECONCILIATION/PILOT_MODE/PILOT_WHITELIST/STUCK_THRESHOLD_MINUTES/RECONCILIATION_INTERVAL_MINUTES) AWS_REGION/ACCESS_KEY_ID/SECRET_ACCESS_KEY S3_BUCKET_NAME S3_REGION S3_KYC_BUCKET_NAME CDN_BASE_URL CORS_* RATE_LIMIT_* LOG_* APP_NAME/VERSION FRONTEND_URL RUN_MIGRATIONS_AT_STARTUP EVALUATOR_SHADOW_* DISABLE_*_WORKER OUTBOX_* ESCROW_INTEGRITY_*/TOTAL_MONEY_INVARIANT_* USE_UNIFIED_WITHDRAWAL KYC_NIK_ENCRYPTION_KEY/FINGERPRINT_KEY`.
- Secrets boundary: secret material arrives via env/file paths only; `docker-entrypoint.sh:16-31` materializes `FIREBASE_SERVICE_ACCOUNT_JSON` into the key file; `RUN_MIGRATIONS_AT_STARTUP=true` triggers `hishumi-migrate` before exec (`:36-41`).
- Docker: multi-stage `Dockerfile:13-66` (builder golang:1.25.5 → runtime alpine:3.20, user `app`, `GIN_MODE=release`, `CMD ["./docker-entrypoint.sh"]`).
- External clients: Postgres/pgx, Redis, Firebase Admin (+mock behind `DEV_MOCK_FIREBASE_AUTH`), Midtrans Snap + Iris payout, Elasticsearch (optional slice), S3-compatible presign, Prometheus `/metrics`.

---

## 12. Important cross-domain connections

- Order creation path: `order_handler` → `OrderCreationService` → shipping (`shipping/application` + repo impl), escrow (`core/escrow/application`), commercegov, audit, address repo, capability entity, platform config, outbox repo (`order_service.go:15-28` imports).
- Payment finalization path: Midtrans webhook → `PaymentWebhookService` → `CanonicalFinalizationService` → order/payment state; reconciliation + discovery workers (`PaymentDiscovery`, `Reconciliation`, payout reconciliation) close the loop on missing webhooks.
- Chat-commerce path: `chatRoutes` → chat handler → negotiation service + shipping-quote handler; `serverboot/chat_resource_projection_adapter.go` bridges chat and resource projections.
- Billing/subscription path: `serverboot/payment_billing_intent.go` (`findActiveBillingPaymentHint:97`, `claimBillingPaymentWithActive:116`, `claimBillingPaymentWithoutActive:213`) + `payment_intent_lifecycle.go:105` — Tx-guarded claim flows used by subscription/payment handlers.
- Read-model path: domain writes → outbox → `OutboxWorker` → `ProjectionWorker` → denormalized tables (`projection_tracker`); search reconcile workers keep ES convergent with Postgres.
- AuthZ path: request → `HiShumiAuthMiddleware` (JWT) → `UserLookupMiddleware` (DB user) → `ActorContextInject` (capability actor) → route gates (`RequireActiveAccount`, role, `RequireCapability`) → handler → service.

---

## 13. Areas not yet understood

1. Per-worker ticker intervals, batch sizes, and retry/backoff policies (each worker file holds its own constants; not inventoried per worker).
2. Full Elasticsearch index mappings and which reads are ES-authoritative vs Postgres-fallback beyond the auction slice note.
3. `corpus_driver` scenario semantics (`scenario_d11`, `scenario_projection`, `scenario_governance_*`) beyond the bootstrapping role.
4. `promotion-legacy-dryrun`, `recon_audit`, and `midtrans_sandbox_validation` internal logic beyond their CLI entry points.
5. Exact table inventory per domain (the 244 KB canonical schema was not column-mapped; migration `000001` is the reference).
6. Test coverage depth for monitoring/realtime/presence/admin surfaces (file presence confirmed, assertion depth not reviewed).
7. `commerce/productview`, `interaction/bidding`, and `platform/async` runtime roles beyond package placement.
8. `FIREBASE_SERVICE_ACCOUNT_JSON` handling details beyond the entrypoint materialization step (secret values never inspected).

---

## 14. Evidence references

- Entry/runtime: `cmd/core_server/main.go:59-214,421-450,592-644,684-985`; `cmd/core_server/routes_core.go:35-243`; `cmd/core_server/middleware.go:16,75`; `cmd/core_server/webhook_drop_middleware.go:137`; `cmd/core_server/payment_callback_health.go:123-283`; `cmd/core_server/payment_catalog_health.go:87-282`; `cmd/*/main.go` (11 binaries); `internal/serverboot/dependencies.go:220-390,429-488,595-640,3680-3869`; `internal/middleware/*.go` (24 files).
- Domains: `internal/{commerce,core,discovery,finance,governance,identity,integration,interaction,monitoring,platform,presence,pricing,projection,realtime,social,worker}/`; `pkg/{database,db,decimal,firebase,midtrans,migration,money,rate,redis,testdb}/`; `backend/go.mod:1-111`.
- API: `routes_core.go` full file (366 registrations, 35 groups); `identity/auth/delivery/http/auth_handler.go:150,840,1004,1170,1237-1350`; `identity/auth/application/token_service.go:49-287`; `platform/response/{response.go,error_mapper.go}`; `platform/s3presign/presign.go`.
- Persistence: `pkg/db/{db,tx,config,retry,errors,nulls}.go`; `pkg/database/postgres.go`; `pkg/migration/executor.go`; `migrations/000001,000003*.up.sql`; `pkg/redis/redis.go`; `presence/{redis_repository,service}.go`.
- Tests/config: `Makefile` targets; `README.md:178-196`; `tests/*.go` (~60 files); `pkg/testdb/testdb.go:87-322,692`; `internal/config/config.go`; `.env.example`; `Dockerfile`; `docker-entrypoint.sh`.
- Commands run (read-only): `go version` (go1.25.5), `go list ./...` (package graph resolves), file/pattern counts via grep-style search. No tests executed, no migrations run, no config modified.
